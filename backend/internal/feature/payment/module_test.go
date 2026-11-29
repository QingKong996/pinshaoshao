package payment_test

import (
	"net/http"
	"strings"
	"testing"

	paymentmodule "pinshaoshao/internal/feature/payment"
	"pinshaoshao/internal/outbox"

	"github.com/gin-gonic/gin"
)

func TestOpsRoutesAreRegisteredOnlyWithToken(t *testing.T) {
	for _, testCase := range []struct {
		name      string
		token     string
		wantPaths []string
	}{
		{
			name:      "disabled without token",
			wantPaths: nil,
		},
		{
			name:  "enabled with token",
			token: strings.Repeat("t", 32),
			wantPaths: []string{
				"/internal/payments/:paymentNo/reconciliation-retry",
				"/internal/payments/:paymentNo/refund-retry",
			},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			module, err := paymentmodule.NewModule(
				nil,
				nil,
				nil,
				paymentmodule.Config{
					WebhookSecret:   strings.Repeat("s", 32),
					GatewayUsername: "mockpay-test",
					GatewayPassword: "test-password",
					OpsToken:        testCase.token,
				},
				outbox.NewWriter(),
			)
			if err != nil {
				t.Fatalf("create payment module: %v", err)
			}

			gin.SetMode(gin.TestMode)
			router := gin.New()
			module.Register(router, func(ctx *gin.Context) {
				ctx.Next()
			})

			var gotPaths []string
			for _, route := range router.Routes() {
				if route.Method == http.MethodPost && strings.HasPrefix(route.Path, "/internal/") {
					gotPaths = append(gotPaths, route.Path)
				}
			}
			if len(gotPaths) != len(testCase.wantPaths) {
				t.Fatalf("ops routes = %v, want %v", gotPaths, testCase.wantPaths)
			}
			for index := range testCase.wantPaths {
				if gotPaths[index] != testCase.wantPaths[index] {
					t.Fatalf("ops routes = %v, want %v", gotPaths, testCase.wantPaths)
				}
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
				nil,
				paymentmodule.Config{
					WebhookSecret: tt.secret,
					OpsToken:      tt.token,
				},
				outbox.NewWriter(),
			)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %v, want %q", err, tt.wantErr)
			}
		})
	}
}
