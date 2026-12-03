package service

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/util/responseheaders"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestV2424AnthropicResponseMetadataAcrossSuccessAndErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, mode := range []string{"success", "client-error", "retry-exhausted", "force-remove"} {
		t.Run(mode, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
			c.Header("X-Request-Id", "gateway-request")
			header := http.Header{
				"Content-Type":                           {"application/problem+json; charset=utf-8"},
				"X-Request-Id":                           {"upstream-request", "duplicate"},
				"Request-Id":                             {"anthropic-request", "duplicate"},
				"Anthropic-Ratelimit-Requests-Remaining": {"9"},
				"Anthropic-Organization-Id":              {"private-org"},
				"Set-Cookie":                             {"secret=value"},
				"Cache-Control":                          {"private"},
				"Retry-After":                            {"untrusted"},
			}
			svc := &GatewayService{cfg: &config.Config{}}
			if mode == "force-remove" {
				svc.responseHeaderFilter = responseheaders.CompileHeaderFilter(config.ResponseHeaderConfig{Enabled: true, ForceRemove: []string{"x-request-id", "request-id"}})
			}
			resp := &http.Response{StatusCode: 200, Header: header, Body: io.NopCloser(strings.NewReader(`{"type":"message","content":[],"usage":{"input_tokens":3,"output_tokens":1}}`))}
			if mode == "success" || mode == "force-remove" {
				usage, err := svc.handleNonStreamingResponseAnthropicAPIKeyPassthrough(t.Context(), resp, c, newAnthropicAPIKeyAccountForTest())
				require.NoError(t, err)
				require.Equal(t, 3, usage.InputTokens)
				require.Equal(t, "application/problem+json; charset=utf-8", rec.Header().Get("Content-Type"))
			} else {
				resp.StatusCode = http.StatusBadRequest
				resp.Body = io.NopCloser(strings.NewReader(`{"error":{"type":"invalid_request_error","message":"bad input at https://10.0.0.1/private","misalignment":{"secret":"hidden"}}}`))
				var err error
				if mode == "client-error" {
					_, err = svc.handleErrorResponse(t.Context(), resp, c, newAnthropicAPIKeyAccountForTest())
				} else {
					_, err = svc.handleRetryExhaustedError(t.Context(), resp, c, newAnthropicAPIKeyAccountForTest())
				}
				require.Error(t, err)
				require.NotContains(t, rec.Body.String(), "10.0.0.1")
				require.NotContains(t, rec.Body.String(), "misalignment")
				require.Empty(t, rec.Header().Get("Cache-Control"))
				require.Empty(t, rec.Header().Get("Retry-After"))
			}
			if mode == "force-remove" {
				require.Equal(t, []string{"gateway-request"}, rec.Header().Values("X-Request-Id"))
				require.Empty(t, rec.Header().Get("Request-Id"))
			} else {
				require.Equal(t, []string{"upstream-request"}, rec.Header().Values("X-Request-Id"))
				require.Equal(t, []string{"anthropic-request"}, rec.Header().Values("Request-Id"))
			}
			require.Equal(t, "9", rec.Header().Get("Anthropic-Ratelimit-Requests-Remaining"))
			require.Empty(t, rec.Header().Get("Anthropic-Organization-Id"))
			require.Empty(t, rec.Header().Get("Set-Cookie"))
		})
	}
}
