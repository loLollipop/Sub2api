//go:build unit

package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// TestBuildUpstreamRequests_PreservesSystemRoleInMessagesForUpstreamValidation
// locks in Anthropic Messages API protocol fidelity: an illegal role="system"
// entry inside messages[] must be forwarded untouched so the upstream can
// reject it with 400 instead of silently hoisting and executing it as a 200
// top-level system prompt.
func TestBuildUpstreamRequests_PreservesSystemRoleInMessagesForUpstreamValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const illegalSystemPayload = `{"model":"claude-opus-4-6","max_tokens":64,"messages":[{"role":"system","content":"ILLEGAL_SYSTEM_EXECUTED"},{"role":"user","content":"USER_MESSAGE_EXECUTED"}]}`

	assertPreserved := func(t *testing.T, outBody []byte) {
		t.Helper()
		msgs := gjson.GetBytes(outBody, "messages").Array()
		require.Len(t, msgs, 2, "messages[] must keep both system and user entries untouched")
		require.Equal(t, "system", msgs[0].Get("role").String())
		require.Equal(t, "ILLEGAL_SYSTEM_EXECUTED", msgs[0].Get("content").String())
		require.Equal(t, "user", msgs[1].Get("role").String())
		require.False(t, gjson.GetBytes(outBody, "system").Exists(), "must not hoist messages[].role=system into top-level system")
	}

	t.Run("direct Anthropic APIKey buildUpstreamRequest", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)

		account := &Account{
			ID:       701,
			Platform: PlatformAnthropic,
			Type:     AccountTypeAPIKey,
			Credentials: map[string]any{
				"api_key":  "test-anthropic-key",
				"base_url": "https://api.anthropic.com",
			},
			Status:      StatusActive,
			Schedulable: true,
		}
		svc := &GatewayService{cfg: &config.Config{}}
		req, wireBody, err := svc.buildUpstreamRequest(
			context.Background(), c, account, []byte(illegalSystemPayload),
			"test-anthropic-key", "apikey", "claude-opus-4-6", false, false,
		)
		require.NoError(t, err)
		outBody := readUpstreamBodyForTest(t, req)
		require.Equal(t, outBody, wireBody)
		assertPreserved(t, outBody)
	})

	t.Run("Anthropic APIKey passthrough", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)

		svc := &GatewayService{cfg: &config.Config{}}
		req, _, err := svc.buildUpstreamRequestAnthropicAPIKeyPassthrough(
			context.Background(), c, newAnthropicAPIKeyPassthroughAccountForBetaTest(),
			[]byte(illegalSystemPayload), "test-token",
		)
		require.NoError(t, err)
		assertPreserved(t, readUpstreamBodyForTest(t, req))
	})

	t.Run("count_tokens direct and passthrough", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages/count_tokens", nil)

		account := &Account{
			ID:       702,
			Platform: PlatformAnthropic,
			Type:     AccountTypeAPIKey,
			Credentials: map[string]any{
				"api_key":  "test-anthropic-key",
				"base_url": "https://api.anthropic.com",
			},
			Status:      StatusActive,
			Schedulable: true,
		}
		svc := &GatewayService{cfg: &config.Config{}}
		req, _, err := svc.buildCountTokensRequest(
			context.Background(), c, account, []byte(illegalSystemPayload),
			"test-anthropic-key", "apikey", "claude-opus-4-6", false,
		)
		require.NoError(t, err)
		assertPreserved(t, readUpstreamBodyForTest(t, req))

		reqPass, err := svc.buildCountTokensRequestAnthropicAPIKeyPassthrough(
			context.Background(), c, newAnthropicAPIKeyPassthroughAccountForBetaTest(),
			[]byte(illegalSystemPayload), "test-token",
		)
		require.NoError(t, err)
		assertPreserved(t, readUpstreamBodyForTest(t, reqPass))
	})

	t.Run("Bedrock PrepareBedrockRequestBody", func(t *testing.T) {
		out, err := PrepareBedrockRequestBody([]byte(illegalSystemPayload), "claude-opus-4-6", "")
		require.NoError(t, err)
		assertPreserved(t, out)
	})

	t.Run("native Anthropic outbound path", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)

		account := &Account{
			ID:       901,
			Platform: PlatformOpenAI,
			Type:     AccountTypeAPIKey,
			Credentials: map[string]any{
				"api_key": "test-native-key",
			},
			Status:      StatusActive,
			Schedulable: true,
		}
		svc := &OpenAIGatewayService{}
		req, _, err := svc.buildNativeAnthropicUpstreamRequest(
			context.Background(), c, account, []byte(illegalSystemPayload),
			"test-native-key", "https://api.example.com/v1/messages",
		)
		require.NoError(t, err)
		assertPreserved(t, readUpstreamBodyForTest(t, req))
	})
}

func TestBuildUpstreamRequests_PreserveSystemRoleAdditionalRoutes(t *testing.T) {
	const body = `{"model":"claude-sonnet-4-5","system":[{"type":"text","text":"cached prefix","cache_control":{"type":"ephemeral"}}],"messages":[{"role":"system","content":"route rule"},{"role":"user","content":"hi"}]}`
	check := func(t *testing.T, out []byte) {
		t.Helper()
		require.Equal(t, "cached prefix", gjson.GetBytes(out, "system.0.text").String())
		require.False(t, gjson.GetBytes(out, "system.1").Exists())
		require.Equal(t, "route rule", gjson.GetBytes(out, "messages.0.content").String())
		require.Len(t, gjson.GetBytes(out, "messages").Array(), 2)
		require.Equal(t, "system", gjson.GetBytes(out, "messages.0.role").String())
		require.Equal(t, "user", gjson.GetBytes(out, "messages.1.role").String())
	}
	t.Run("count_tokens_passthrough", func(t *testing.T) {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages/count_tokens", nil)
		svc := &GatewayService{cfg: &config.Config{}}
		req, err := svc.buildCountTokensRequestAnthropicAPIKeyPassthrough(t.Context(), c, newAnthropicAPIKeyPassthroughAccountForBetaTest(), []byte(body), "synthetic")
		require.NoError(t, err)
		check(t, readUpstreamBodyForTest(t, req))
	})
	t.Run("vertex", func(t *testing.T) {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
		account := &Account{ID: 703, Platform: PlatformAnthropic, Type: AccountTypeServiceAccount,
			Credentials: map[string]any{"project_id": "test-project", "location": "us-east5"}}
		svc := &GatewayService{cfg: &config.Config{}}
		req, err := svc.buildUpstreamRequestAnthropicVertex(t.Context(), c, account, []byte(body), "synthetic", "claude-sonnet-4-5", false)
		require.NoError(t, err)
		check(t, readUpstreamBodyForTest(t, req))
	})
	t.Run("antigravity", func(t *testing.T) {
		upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"usage":{"input_tokens":2,"output_tokens":3}}`))}}
		svc := &AntigravityGatewayService{httpUpstream: upstream, settingService: &SettingService{cfg: &config.Config{}}}
		account := &Account{ID: 704, Credentials: map[string]any{"base_url": "https://relay.example", "api_key": "synthetic"}}
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
		_, err := svc.ForwardUpstream(t.Context(), c, account, []byte(body))
		require.NoError(t, err)
		check(t, upstream.lastBody)
	})
}
