package middleware

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestSecurityHeadersNonceFailureKeepsScriptRestrictions(t *testing.T) {
	original := generateNonceFunc
	generateNonceFunc = func() (string, error) { return "", errors.New("nonce unavailable") }
	t.Cleanup(func() { generateNonceFunc = original })

	for _, policy := range []string{
		"default-src 'self'; script-src 'self' " + NonceTemplate + "; frame-ancestors 'none'",
		"default-src 'self'; script-src " + NonceTemplate,
	} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
		SecurityHeaders(config.CSPConfig{Enabled: true, Policy: policy}, nil)(c)
		csp := w.Header().Get("Content-Security-Policy")
		require.NotEmpty(t, csp)
		require.NotContains(t, csp, "'unsafe-inline'")
		require.NotContains(t, csp, NonceTemplate)
		require.NotContains(t, csp, "'nonce-")
		require.Contains(t, csp, "default-src 'self'")
		require.Contains(t, csp, CloudflareInsightsDomain)
		require.Empty(t, GetNonceFromContext(c))
	}
	require.Equal(t, "script-src 'none'; frame-ancestors 'none'",
		stripCSPNoncePlaceholder("script-src "+NonceTemplate+"; frame-ancestors 'none'"))
	require.Equal(t, "upgrade-insecure-requests", stripCSPNoncePlaceholder("upgrade-insecure-requests"))
}
