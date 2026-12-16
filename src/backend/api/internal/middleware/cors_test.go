package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestCORSOnboardingPreflight(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(CORS([]string{"http://localhost:4300"}))
	router.POST("/api/v1/ops/organizations/onboard", func(c *gin.Context) { c.Status(http.StatusCreated) })

	for _, tc := range []struct {
		name, origin string
		allowed      bool
	}{
		{name: "operations portal", origin: "http://localhost:4300", allowed: true},
		{name: "untrusted origin", origin: "http://untrusted.example", allowed: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodOptions, "/api/v1/ops/organizations/onboard", nil)
			req.Header.Set("Origin", tc.origin)
			req.Header.Set("Access-Control-Request-Method", "POST")
			req.Header.Set("Access-Control-Request-Headers", "authorization,content-type,idempotency-key")
			result := httptest.NewRecorder()
			router.ServeHTTP(result, req)
			if result.Code != http.StatusNoContent {
				t.Fatalf("status = %d, want %d", result.Code, http.StatusNoContent)
			}
			allowOrigin := result.Header().Get("Access-Control-Allow-Origin")
			headers := strings.ToLower(result.Header().Get("Access-Control-Allow-Headers"))
			if tc.allowed {
				if allowOrigin != tc.origin || !strings.Contains(headers, "content-type") || !strings.Contains(headers, "idempotency-key") {
					t.Errorf("allowed origin = %q, allowed headers = %q", allowOrigin, headers)
				}
			} else if allowOrigin != "" || headers != "" {
				t.Errorf("untrusted origin received CORS headers: origin %q, headers %q", allowOrigin, headers)
			}
		})
	}
}
