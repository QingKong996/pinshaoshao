package payment_test

import (
	"slices"
	"strings"
	"testing"

	paymentmodule "pinshaoshao/internal/feature/payment"
	"pinshaoshao/internal/outbox"

	"github.com/gin-gonic/gin"
)

func TestOpsRoutesAreRegisteredOnlyWithToken(t *testing.T) {
	for _, testCase := range []struct {
		name       string
		token      string
		wantRoutes []string
	}{
		{
			name:       "disabled without token",
			wantRoutes: nil,
		},
		{
			name:  "enabled with token",
			token: strings.Repeat("t", 32),
			wantRoutes: []string{
				"GET /internal/payments/duplicate-refunds/dead",
				"POST /internal/payments/:paymentNo/reconciliation-retry",
				"POST /internal/payments/:paymentNo/refund-retry",
				"POST /internal/payments/:paymentNo/duplicate-refunds/:eventID/retry",
			},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			module, err := paymentmodule.NewModule(
				nil,
				nil,
				paymentmodule.Config{
					WebhookSecret:   strings.Repeat("s", 32),
					GatewayUsername: "mockpay-test",
					GatewayPassword: "test-password",
					OpsToken:        testCase.token,
				},
				outbox.NewWriter(nil),
			)
			if err != nil {
				t.Fatalf("create payment module: %v", err)
			}

			gin.SetMode(gin.TestMode)
			router := gin.New()
			module.Register(router, func(ctx *gin.Context) {
				ctx.Next()
			})

			var gotRoutes []string
			for _, route := range router.Routes() {
				if strings.HasPrefix(route.Path, "/internal/") {
					gotRoutes = append(gotRoutes, route.Method+" "+route.Path)
				}
			}
			slices.Sort(gotRoutes)
			slices.Sort(testCase.wantRoutes)
			if !slices.Equal(gotRoutes, testCase.wantRoutes) {
				t.Fatalf("ops routes = %v, want %v", gotRoutes, testCase.wantRoutes)
			}
		})
	}
}

func TestModuleRejectsWeakPaymentCredentials(t *testing.T) {
	tests := []struct {
		name    string
		secret  string
		token   string
		wantErr string
	}{
		{
			name:    "short webhook secret",
			secret:  strings.Repeat("s", 31),
			wantErr: "MOCKPAY_WEBHOOK_SECRET must be at least 32 bytes",
		},
		{
			name:    "short operations token",
			secret:  strings.Repeat("s", 32),
			token:   strings.Repeat("t", 31),
			wantErr: "PAYMENT_OPS_TOKEN must be at least 32 bytes",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := paymentmodule.NewModule(
				nil,
				nil,
				paymentmodule.Config{
					WebhookSecret: tt.secret,
					OpsToken:      tt.token,
				},
				outbox.NewWriter(nil),
			)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %v, want %q", err, tt.wantErr)
			}
		})
	}
}
