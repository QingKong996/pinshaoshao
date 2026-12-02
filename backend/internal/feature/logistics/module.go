package logistics

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/logistics/application"
	"pinshaoshao/internal/feature/logistics/infrastructure"
	"pinshaoshao/internal/feature/logistics/interface"
	"pinshaoshao/internal/feature/order/application/shippingport"
	"pinshaoshao/internal/worker"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultPublicBaseURL    = "http://localhost:8080"
	defaultWebhookTolerance = 5 * time.Minute
	dispatchPollInterval    = 15 * time.Second
	dispatchBatchSize       = 10
)

var (
	errMissingWebhookSecret = errors.New("MOCKLOGISTICS_WEBHOOK_SECRET is required")
	errInvalidGatewayURL    = errors.New("LOGISTICS_GATEWAY_BASE_URL must be an absolute HTTP URL")
	errInvalidNotifyURL     = errors.New("LOGISTICS_NOTIFY_URL must be an absolute HTTP URL")
)

type Config struct {
	GatewayBaseURL   string
	WebhookSecret    string
	NotifyURL        string
	WebhookTolerance time.Duration
	HTTPClient       *http.Client
	GatewayUsername  string
	GatewayPassword  string
	DispatchInterval time.Duration
}

func ConfigFromEnv() Config {
	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}
	publicBaseURL := strings.TrimSpace(os.Getenv("LOGISTICS_PUBLIC_BASE_URL"))
	if publicBaseURL == "" {
		publicBaseURL = strings.TrimSpace(os.Getenv("PAYMENT_PUBLIC_BASE_URL"))
	}
	if publicBaseURL == "" {
		publicBaseURL = "http://localhost:" + port
	}
	gatewayBaseURL := strings.TrimSpace(os.Getenv("LOGISTICS_GATEWAY_BASE_URL"))
	if gatewayBaseURL == "" {
		gatewayBaseURL = publicBaseURL
	}
	notifyURL := strings.TrimSpace(os.Getenv("LOGISTICS_NOTIFY_URL"))
	if notifyURL == "" {
		notifyURL = strings.TrimRight(publicBaseURL, "/") + "/api/v1/logistics/webhook"
	}
	return Config{
		GatewayBaseURL:  gatewayBaseURL,
		WebhookSecret:   strings.TrimSpace(os.Getenv("MOCKLOGISTICS_WEBHOOK_SECRET")),
		NotifyURL:       notifyURL,
		GatewayUsername: strings.TrimSpace(os.Getenv("MOCKLOGISTICS_AUTH_USERNAME")),
		GatewayPassword: os.Getenv("MOCKLOGISTICS_AUTH_PASSWORD"),
	}
}

type Module struct {
	shipments      *interfaces.ShipmentController
	webhook        *interfaces.WebhookHandler
	dispatch       *worker.Poller
	reconciliation *worker.Poller
}

func NewModule(
	pool *pgxpool.Pool,
	orders shippingport.Lifecycle,
	config Config,
) (*Module, error) {
	config = config.withDefaults()
	if config.WebhookSecret == "" {
		return nil, errMissingWebhookSecret
	}
	if !isAbsoluteHTTPURL(config.GatewayBaseURL) {
		return nil, errInvalidGatewayURL
	}
	if !isAbsoluteHTTPURL(config.NotifyURL) {
		return nil, errInvalidNotifyURL
	}

	gateway, err := infrastructure.NewMockLogisticsClient(
		config.GatewayBaseURL,
		config.GatewayUsername,
		config.GatewayPassword,
		config.HTTPClient,
	)
	if err != nil {
		return nil, err
	}
	shipmentRepository := infrastructure.NewShipmentRepository(pool)
	shipmentService := application.NewShipmentService(
		shipmentRepository,
		orders,
		database.NewTransactor(pool),
		application.Config{
			NotifyURL: config.NotifyURL,
			Gateway:   gateway,
		},
	)
	return &Module{
		shipments: interfaces.NewShipmentController(shipmentService),
		webhook: interfaces.NewWebhookHandler(
			shipmentService,
			config.WebhookSecret,
			config.WebhookTolerance,
		),
		dispatch: worker.New(config.DispatchInterval, func(ctx context.Context) {
			shipmentService.ProcessDueDispatches(ctx, dispatchBatchSize)
		}),
		reconciliation: worker.New(config.DispatchInterval, func(ctx context.Context) {
			shipmentService.ReconcileShipments(ctx, dispatchBatchSize)
		}),
	}, nil
}

func (m *Module) StartBackgroundWorkers(ctx context.Context) {
	m.dispatch.Start(ctx)
	m.reconciliation.Start(ctx)
}

func (m *Module) StopBackgroundWorkers() {
	m.dispatch.Stop()
	m.reconciliation.Stop()
}

func (c Config) withDefaults() Config {
	c.GatewayBaseURL = strings.TrimRight(strings.TrimSpace(c.GatewayBaseURL), "/")
	if c.GatewayBaseURL == "" {
		c.GatewayBaseURL = defaultPublicBaseURL
	}
	c.WebhookSecret = strings.TrimSpace(c.WebhookSecret)
	c.NotifyURL = strings.TrimSpace(c.NotifyURL)
	if c.NotifyURL == "" {
		c.NotifyURL = defaultPublicBaseURL + "/api/v1/logistics/webhook"
	}
	if c.WebhookTolerance <= 0 {
		c.WebhookTolerance = defaultWebhookTolerance
	}
	if c.DispatchInterval <= 0 {
		c.DispatchInterval = dispatchPollInterval
	}
	return c
}

func (m *Module) Register(r *gin.Engine, authMiddleware gin.HandlerFunc) {
	interfaces.Register(r, authMiddleware, m.shipments, m.webhook)
}

func (m *Module) RegisterMerchant(r *gin.Engine, authMiddleware gin.HandlerFunc) {
	interfaces.RegisterMerchant(r, authMiddleware, m.shipments)
}

func isAbsoluteHTTPURL(value string) bool {
	parsed, err := url.ParseRequestURI(value)
	return err == nil &&
		parsed.Host != "" &&
		(parsed.Scheme == "http" || parsed.Scheme == "https")
}
