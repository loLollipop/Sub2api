package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAPIKeyAuthAnthropicMissingCredentialsEnvelope(t *testing.T) {
	for _, path := range []string{"/v1/messages", "/v1/messages/count_tokens", "/messages", "/anthropic/v1/messages", "/antigravity/messages"} {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, path, nil)
			apiKeyAuthWithSubscription(nil, nil, &config.Config{})(c)
			require.Equal(t, http.StatusUnauthorized, rec.Code)
			require.Contains(t, rec.Body.String(), `"type":"authentication_error"`)
			require.Contains(t, rec.Body.String(), `"type":"error"`)
			require.True(t, c.IsAborted())
		})
	}
	for _, path := range []string{"/v1/chat/completions", "/v1/responses", "/v1/messages-invalid", "/v1/usage"} {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, path, nil)
			apiKeyAuthWithSubscription(nil, nil, &config.Config{})(c)
			require.Equal(t, http.StatusUnauthorized, rec.Code)
			require.Contains(t, rec.Body.String(), "API_KEY_REQUIRED")
			require.NotContains(t, rec.Body.String(), "authentication_error")
		})
	}
}
