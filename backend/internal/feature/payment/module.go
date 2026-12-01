package payment

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	cancelport "pinshaoshao/internal/coordination/cancellation/port"
	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/order/application/paymentport"
	"pinshaoshao/internal/feature/payment/application"
	"pinshaoshao/internal/feature/payment/infrastructure"
	"pinshaoshao/internal/feature/payment/interface"
	"pinshaoshao/internal/outbox"
	"pinshaoshao/internal/webhooksig"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultPublicBaseURL          = "http://localhost:8080"
	defaultWebhookTolerance       = 5 * time.Minute
	defaultReconciliationInterval = time.Minute
	defaultReconciliationBatch    = 100
	defaultRefundInterval         = 2 * time.Second
	defaultRefundBatch            = 50
)

var (
	errMissingWebhookSecret = errors.New("MOCKPAY_WEBHOOK_SECRET is required")
	errWeakWebhookSecret    = errors.New("MOCKPAY_WEBHOOK_SECRET must be at least 32 bytes")
	errWeakOpsToken         = errors.New("PAYMENT_OPS_TOKEN must be at least 32 bytes")
	errInvalidNotifyURL     = errors.New("PAYMENT_NOTIFY_URL must be an absolute HTTP URL")
	errInvalidReturnURL     = errors.New("PAYMENT_RETURN_URL_BASE must be an absolute HTTP URL")
)

type Config struct {
	GatewayBaseURL         string
	WebhookSecret          string
	NotifyURL              string
	ReturnURLBase          string
	WebhookTolerance       time.Duration
	HTTPClient             *http.Client
	GatewayUsername        string
	GatewayPassword        string
	ReconciliationInterval time.Duration
	ReconciliationBatch    int
	RefundInterval         time.Duration
	RefundBatch            int
	OpsToken               string
}

func ConfigFromEnv() Config {
	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}
	publicBaseURL := strings.TrimSpace(os.Getenv("PAYMENT_PUBLIC_BASE_URL"))
	if publicBaseURL == "" {
		publicBaseURL = "http://localhost:" + port
	}
	notifyURL := strings.TrimSpace(os.Getenv("PAYMENT_NOTIFY_URL"))
	if notifyURL == "" {
		notifyURL = strings.TrimRight(publicBaseURL, "/") + "/api/v1/payment/webhook"
	}
	gatewayBaseURL := strings.TrimSpace(os.Getenv("PAYMENT_GATEWAY_BASE_URL"))
	if gatewayBaseURL == "" {
		gatewayBaseURL = publicBaseURL
	}
	returnURLBase := strings.TrimSpace(os.Getenv("PAYMENT_RETURN_URL_BASE"))
	if returnURLBase == "" {
		returnURLBase = "http://localhost:5173"
	}
	return Config{
		GatewayBaseURL:  gatewayBaseURL,
		WebhookSecret:   strings.TrimSpace(os.Getenv("MOCKPAY_WEBHOOK_SECRET")),
		NotifyURL:       notifyURL,
		ReturnURLBase:   returnURLBase,
		GatewayUsername: strings.TrimSpace(os.Getenv("MOCKPAY_AUTH_USERNAME")),
		GatewayPassword: os.Getenv("MOCKPAY_AUTH_PASSWORD"),
		OpsToken:        strings.TrimSpace(os.Getenv("PAYMENT_OPS_TOKEN")),
	}
}

type Module struct {
	paymentController      *interfaces.PaymentController
	opsController          *interfaces.OperationsController
	webhookHandler         *interfaces.WebhookHandler
	paymentService         *application.PaymentService
	reconcileWorker        *interfaces.ReconciliationWorker
	refundWorker           *interfaces.RefundWorker
	closeHandler           outbox.Handler
	duplicateRefundHandler outbox.Handler
	opsToken               string
}

func NewModule(
	pool *pgxpool.Pool,
	orders paymentport.Lifecycle,
	config Config,
	outboxWriter infrastructure.PaymentOutboxWriter,
) (*Module, error) {
	config = config.withDefaults()
	if strings.TrimSpace(config.WebhookSecret) == "" {
		return nil, errMissingWebhookSecret
	}
	if len(config.WebhookSecret) < webhooksig.MinSecretBytes {
		return nil, errWeakWebhookSecret
	}
	if config.OpsToken != "" && len(config.OpsToken) < webhooksig.MinSecretBytes {
		return nil, errWeakOpsToken
	}
	if err := config.validate(); err != nil {
		return nil, err
	}
	gateway, err := infrastructure.NewMockPayClient(
		config.GatewayBaseURL,
		config.GatewayUsername,
		config.GatewayPassword,
		config.HTTPClient,
	)
	if err != nil {
		return nil, err
	}

	refundRepository := infrastructure.NewRefundRepository(pool)
	paymentRepository := infrastructure.NewPaymentRepository(pool, refundRepository, outboxWriter)
	paymentService := application.NewPaymentService(
		paymentRepository,
		database.NewTransactor(pool),
		application.Config{
			NotifyURL:     config.NotifyURL,
			ReturnURLBase: config.ReturnURLBase,
			Gateway:       gateway,
			Orders:        orders,
		},
	)
	refundProcessor := application.NewRefundProcessor(refundRepository, gateway)
	operationsService := application.NewOperationsService(paymentRepository)
	return &Module{
		paymentController: interfaces.NewPaymentController(paymentService),
		opsController:     interfaces.NewOperationsController(operationsService),
		webhookHandler: interfaces.NewWebhookHandler(
			paymentService,
			config.WebhookSecret,
			config.WebhookTolerance,
		),
		paymentService: paymentService,
		reconcileWorker: interfaces.NewReconciliationWorker(
			paymentService,
			config.ReconciliationInterval,
			config.ReconciliationBatch,
		),
		refundWorker: interfaces.NewRefundWorker(
			refundProcessor,
			config.RefundInterval,
			config.RefundBatch,
		),
		closeHandler:           infrastructure.NewProviderCloseHandler(gateway),
		duplicateRefundHandler: infrastructure.NewDuplicateRefundHandler(gateway),
		opsToken:               config.OpsToken,
	}, nil
}

func (m *Module) PaymentCloser() cancelport.PaymentCloser {
	return m.paymentService
}

func (m *Module) PaymentProviderCloser() cancelport.PaymentProviderCloser {
	return m.paymentService
}

func (m *Module) SetOrderLifecycle(lifecycle application.OrderLifecycle) {
	m.paymentService.SetOrderLifecycle(lifecycle)
}

func (m *Module) StartBackgroundWorkers(ctx context.Context) {
	m.reconcileWorker.Start(ctx)
	m.refundWorker.Start(ctx)
}

func (m *Module) StopBackgroundWorkers() {
	m.reconcileWorker.Stop()
	m.refundWorker.Stop()
}

func (m *Module) OutboxHandlers() map[string]outbox.Handler {
	return map[string]outbox.Handler{
		outbox.TopicPaymentCloseProvider:   m.closeHandler,
		outbox.TopicPaymentRefundDuplicate: m.duplicateRefundHandler,
	}
}

func (c Config) withDefaults() Config {
	c.GatewayBaseURL = strings.TrimSpace(c.GatewayBaseURL)
	if c.GatewayBaseURL == "" {
		c.GatewayBaseURL = defaultPublicBaseURL
	}
	c.WebhookSecret = strings.TrimSpace(c.WebhookSecret)
	c.OpsToken = strings.TrimSpace(c.OpsToken)
	c.NotifyURL = strings.TrimSpace(c.NotifyURL)
	if c.NotifyURL == "" {
		c.NotifyURL = defaultPublicBaseURL + "/api/v1/payment/webhook"
	}
	c.ReturnURLBase = strings.TrimRight(strings.TrimSpace(c.ReturnURLBase), "/")
	if c.WebhookTolerance <= 0 {
		c.WebhookTolerance = defaultWebhookTolerance
	}
	if c.ReconciliationInterval <= 0 {
		c.ReconciliationInterval = defaultReconciliationInterval
	}
	if c.ReconciliationBatch <= 0 {
		c.ReconciliationBatch = defaultReconciliationBatch
	}
	if c.RefundInterval <= 0 {
		c.RefundInterval = defaultRefundInterval
	}
	if c.RefundBatch <= 0 {
		c.RefundBatch = defaultRefundBatch
	}
	return c
}

func (c Config) validate() error {
	if !isAbsoluteHTTPURL(c.NotifyURL) {
		return errInvalidNotifyURL
	}
	if c.ReturnURLBase != "" && !isAbsoluteHTTPURL(c.ReturnURLBase) {
		return errInvalidReturnURL
	}
	return nil
}

func isAbsoluteHTTPURL(value string) bool {
	parsed, err := url.ParseRequestURI(value)
	return err == nil &&
		parsed.Host != "" &&
		(parsed.Scheme == "http" || parsed.Scheme == "https")
}

func (m *Module) Register(r *gin.Engine, authMiddleware gin.HandlerFunc) {
	interfaces.Register(r, authMiddleware, m.paymentController, m.webhookHandler, m.opsToken, m.opsController)
}
