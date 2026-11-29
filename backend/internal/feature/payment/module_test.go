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
			token: "ops-secret",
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
					WebhookSecret:   "webhook-secret",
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
