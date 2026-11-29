package payment

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/order/paymentport"
	paymentcontroller "pinshaoshao/internal/feature/payment/controller"
	"pinshaoshao/internal/feature/payment/gateway/mockpay"
	paymentrepository "pinshaoshao/internal/feature/payment/repository"
	paymentservice "pinshaoshao/internal/feature/payment/service"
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
	paymentController      *paymentcontroller.PaymentController
	opsController          *paymentcontroller.OperationsController
	webhookHandler         *paymentcontroller.WebhookHandler
	paymentRepository      *paymentrepository.PaymentRepository
	paymentService         *paymentservice.PaymentService
	reconcileWorker        *paymentservice.ReconciliationWorker
	refundWorker           *paymentservice.RefundWorker
	closeHandler           outbox.Handler
	duplicateRefundHandler outbox.Handler
	opsToken               string
}

type PaymentCloser interface {
	CloseForOrder(ctx context.Context, db database.DBTX, orderID int, providerConfirmed bool) (*paymentport.CloseResult, error)
}

type PaymentProviderCloser interface {
	CloseProviderForUserOrder(ctx context.Context, userID int, orderID int) (paymentport.ProviderCloseOutcome, error)
	CloseProviderForOrder(ctx context.Context, orderID int) (paymentport.ProviderCloseOutcome, error)
}

type PaymentReconciler interface {
	ReconcileOrder(ctx context.Context, userID int, orderID int) (bool, error)
}

func NewModule(
	pool *pgxpool.Pool,
	orders paymentport.Lifecycle,
	config Config,
	outboxWriter paymentrepository.PaymentOutboxWriter,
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
	gateway, err := mockpay.NewClient(
		config.GatewayBaseURL,
		config.GatewayUsername,
		config.GatewayPassword,
		config.HTTPClient,
	)
	if err != nil {
		return nil, err
	}

	refundRepository := paymentrepository.NewRefundRepository(pool)
	paymentRepository := paymentrepository.NewPaymentRepository(pool, refundRepository, outboxWriter)
	paymentService := paymentservice.NewPaymentService(
		paymentRepository,
		database.NewTransactor(pool),
		paymentservice.Config{
			NotifyURL:     config.NotifyURL,
			ReturnURLBase: config.ReturnURLBase,
			Gateway:       gateway,
			Orders:        orders,
		},
	)
	refundProcessor := paymentservice.NewRefundProcessor(refundRepository, gateway)
	operationsService := paymentservice.NewOperationsService(paymentRepository)
	return &Module{
		paymentController: paymentcontroller.NewPaymentController(paymentService),
		opsController:     paymentcontroller.NewOperationsController(operationsService),
		webhookHandler: paymentcontroller.NewWebhookHandler(
			paymentService,
			config.WebhookSecret,
			config.WebhookTolerance,
		),
		paymentRepository: paymentRepository,
		paymentService:    paymentService,
		reconcileWorker: paymentservice.NewReconciliationWorker(
			paymentService,
			config.ReconciliationInterval,
			config.ReconciliationBatch,
		),
		refundWorker: paymentservice.NewRefundWorker(
			refundProcessor,
			config.RefundInterval,
			config.RefundBatch,
		),
		closeHandler:           &providerCloseHandler{gateway: gateway},
		duplicateRefundHandler: &duplicateRefundHandler{gateway: gateway},
		opsToken:               config.OpsToken,
	}, nil
}

func (m *Module) PaymentCloser() PaymentCloser {
	return m.paymentService
}

func (m *Module) PaymentProviderCloser() PaymentProviderCloser {
	return m.paymentService
}

func (m *Module) PaymentReconciler() PaymentReconciler {
	return m.paymentService
}

func (m *Module) SetOrderLifecycle(lifecycle paymentservice.OrderLifecycle) {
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
	protected := r.Group("/api/v1")
	protected.Use(authMiddleware)
	protected.POST("/payments", m.paymentController.Create)
	protected.GET("/payments/:paymentNo", m.paymentController.Get)
	protected.POST("/payments/:paymentNo/pay", m.paymentController.Pay)
	protected.POST("/payments/:paymentNo/close", m.paymentController.Close)
	protected.GET("/orders/:orderID/payment", m.paymentController.GetForOrder)

	r.POST("/api/v1/payment/webhook", m.webhookHandler.Handle)

	if m.opsToken != "" {
		internal := r.Group("/internal/payments")
		internal.Use(paymentcontroller.OpsAuthMiddleware(m.opsToken))
		internal.POST("/:paymentNo/reconciliation-retry", m.opsController.RetryReconciliation)
		internal.POST("/:paymentNo/refund-retry", m.opsController.RetryRefund)
	}
}
