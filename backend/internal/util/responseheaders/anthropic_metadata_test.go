package responseheaders

import (
	"net/http"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestAnthropicMetadataPreservesSingleSafeCorrelationAndRateLimits(t *testing.T) {
	src := http.Header{
		"Request-Id":   {"", "req-upstream", "req-duplicate"},
		"X-Request-Id": {"req-x-upstream", "req-x-duplicate"},
		"Anthropic-Ratelimit-Input-Tokens-Remaining": {"1234"},
		"Anthropic-Organization-Id":                  {"org-private"},
		"Set-Cookie":                                 {"secret=value"},
	}
	dst := http.Header{"X-Request-Id": {"req-gateway"}}
	WriteFilteredHeaders(dst, src, nil)
	require.Equal(t, []string{"req-upstream"}, dst.Values("Request-Id"))
	require.Equal(t, []string{"req-x-upstream"}, dst.Values("X-Request-Id"))
	require.Equal(t, "1234", dst.Get("Anthropic-Ratelimit-Input-Tokens-Remaining"))
	require.Empty(t, dst.Get("Anthropic-Organization-Id"))
	require.Empty(t, dst.Get("Set-Cookie"))
	filter := CompileHeaderFilter(config.ResponseHeaderConfig{Enabled: true, ForceRemove: []string{"request-id", "x-request-id"}, AdditionalAllowed: []string{"Authorization"}})
	src.Set("Authorization", "Bearer secret")
	dst = make(http.Header)
	WriteFilteredHeaders(dst, src, filter)
	require.Empty(t, dst.Get("Request-Id"))
	require.Empty(t, dst.Get("X-Request-Id"))
	require.Empty(t, dst.Get("Authorization"))
}

func TestJSONContentTypeKeepsMediaSyntaxAndRejectsPrivateParameters(t *testing.T) {
	for _, value := range []string{"application/json", "application/problem+json; charset=utf-8"} {
		require.Equal(t, value, JSONContentType(value))
	}
	for _, value := range []string{"", "text/html", "application/json\r\nx-secret: value", "application/json; api_key=hidden", "application/json; report=\"http://10.0.0.1/private\""} {
		require.Equal(t, "application/json", JSONContentType(value))
	}
}
