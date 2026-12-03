package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestV2424AnthropicFailoverMetadataRetainsFinancialPrivacy(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	failure := &service.UpstreamFailoverError{AnthropicPassthrough: true, StatusCode: 429,
		ResponseBody:    []byte(`{"error":{"code":"usage_limit_reached","message":"balance exhausted at internal.example"}}`),
		ResponseHeaders: http.Header{"Request-Id": {"req-anthropic"}, "Anthropic-Ratelimit-Requests-Remaining": {"0"}, "Anthropic-Organization-Id": {"org-private"}},
	}
	(&GatewayHandler{}).handleFailoverExhausted(c, failure, service.PlatformAnthropic, false)
	require.Equal(t, http.StatusBadGateway, rec.Code)
	require.Empty(t, rec.Header().Get("Request-Id"), "financial guard retains its stronger metadata boundary")
	require.Empty(t, rec.Header().Get("Anthropic-Ratelimit-Requests-Remaining"))
	require.Empty(t, rec.Header().Get("Anthropic-Organization-Id"))
	require.NotContains(t, rec.Body.String(), "internal.example")
	require.Contains(t, rec.Body.String(), service.UpstreamUnavailableMessage)
	rec = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	failure.StatusCode = 400
	failure.ResponseBody = []byte(`{"error":{"type":"invalid_request_error","message":"invalid input"}}`)
	(&GatewayHandler{}).handleFailoverExhausted(c, failure, service.PlatformAnthropic, false)
	require.Equal(t, "req-anthropic", rec.Header().Get("Request-Id"))
	require.Equal(t, "0", rec.Header().Get("Anthropic-Ratelimit-Requests-Remaining"))
}
