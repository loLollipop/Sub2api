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

// 端到端：非透传 Anthropic apikey 账号绝不自动吞掉空签名或缺失签名的 thinking 块，
// 必须原样转发给上游并返回上游 400 错误。
func TestForwardAnthropicAPIKeyPreservesEmptyAndMissingSignatureThinkingBlocks(t *testing.T) {
	cases := []struct {
		name      string
		body      string
		expectSig bool
		errMsg    string
	}{
		{
			name:      "empty signature preserved and upstream 400 returned",
			body:      `{"model":"claude-opus-4-6","max_tokens":64,"stream":false,"messages":[{"role":"user","content":[{"type":"text","text":"q"}]},{"role":"assistant","content":[{"type":"thinking","thinking":"t","signature":""},{"type":"text","text":"a"}]},{"role":"user","content":[{"type":"text","text":"q2"}]}]}`,
			expectSig: true,
			errMsg:    `{"type":"error","error":{"type":"invalid_request_error","message":"messages.1.content.0: Invalid signature in thinking block"}}`,
		},
		{
			name:      "missing signature field preserved and upstream 400 returned",
			body:      `{"model":"claude-opus-4-6","max_tokens":64,"stream":false,"messages":[{"role":"user","content":[{"type":"text","text":"q"}]},{"role":"assistant","content":[{"type":"thinking","thinking":"t"},{"type":"text","text":"a"}]},{"role":"user","content":[{"type":"text","text":"q2"}]}]}`,
			expectSig: false,
			errMsg:    `{"type":"error","error":{"type":"invalid_request_error","message":"messages.1.content.0.thinking.signature: Field required"}}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
			c.Request.Header.Set("Content-Type", "application/json")

			upstream := &anthropicHTTPUpstreamRecorder{
				resp: &http.Response{
					StatusCode: http.StatusBadRequest,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(tc.errMsg)),
				},
			}
			cfg := &config.Config{Gateway: config.GatewayConfig{MaxLineSize: defaultMaxLineSize}}
			svc := &GatewayService{
				cfg:                  cfg,
				responseHeaderFilter: compileResponseHeaderFilter(cfg),
				httpUpstream:         upstream,
				rateLimitService:     &RateLimitService{},
				deferredService:      &DeferredService{},
				settingService: NewSettingService(&contentModerationTestSettingRepo{values: map[string]string{
					SettingKeyRectifierSettings: `{"enabled":true,"thinking_signature_enabled":true,"apikey_signature_enabled":true}`,
				}}, cfg),
			}
			account := &Account{
				ID: 8, Name: "anthropic-non-passthrough", Platform: PlatformAnthropic, Type: AccountTypeAPIKey,
				Concurrency: 1,
				Credentials: map[string]any{"api_key": "k", "base_url": "https://api.anthropic.com"},
				Status:      StatusActive, Schedulable: true,
			}

			parsed := &ParsedRequest{Body: NewRequestBodyRef([]byte(tc.body)), Model: "claude-opus-4-6"}
			_, err := svc.Forward(context.Background(), c, account, parsed)
			require.Error(t, err)
			require.Equal(t, http.StatusBadRequest, rec.Code)
			require.Equal(t, 1, upstream.calls)
			require.Contains(t, rec.Body.String(), gjson.Get(tc.errMsg, "error.message").String())

			wire := upstream.lastBody
			require.NotEmpty(t, wire)
			require.Equal(t, "thinking", gjson.GetBytes(wire, "messages.1.content.0.type").String(),
				"empty/missing-signature thinking block must NOT be stripped before forwarding on Anthropic accounts")
			require.Equal(t, tc.expectSig, gjson.GetBytes(wire, "messages.1.content.0.signature").Exists())
		})
	}
}

// 端到端：OAuth Anthropic 账号即使默认开启签名整流，收到空签名 400 也不能降级 thinking 后重试成 200。
func TestForwardOAuthAnthropicPreservesSignature400WithoutDowngradeRetry(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	c.Request.Header.Set("Content-Type", "application/json")

	upstream := &anthropicHTTPUpstreamRecorder{
		respQueue: []*http.Response{
			{
				StatusCode: http.StatusBadRequest,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"type":"error","error":{"type":"invalid_request_error","message":"messages.1.content.0: Invalid signature in thinking block"}}`)),
			},
			{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-4-6","content":[{"type":"text","text":"ok"}],"usage":{"input_tokens":10,"output_tokens":2}}`)),
			},
		},
	}
	cfg := &config.Config{Gateway: config.GatewayConfig{MaxLineSize: defaultMaxLineSize}}
	svc := &GatewayService{
		cfg:                  cfg,
		responseHeaderFilter: compileResponseHeaderFilter(cfg),
		httpUpstream:         upstream,
		rateLimitService:     &RateLimitService{},
		deferredService:      &DeferredService{},
		settingService: NewSettingService(&contentModerationTestSettingRepo{values: map[string]string{
			SettingKeyRectifierSettings: `{"enabled":true,"thinking_signature_enabled":true,"apikey_signature_enabled":true}`,
		}}, cfg),
	}
	account := &Account{
		ID: 9, Name: "anthropic-oauth", Platform: PlatformAnthropic, Type: AccountTypeOAuth,
		Concurrency: 1,
		Credentials: map[string]any{"access_token": "test-oauth-token"},
		Status:      StatusActive, Schedulable: true,
	}
	body := `{"model":"claude-opus-4-6","max_tokens":64,"stream":false,"messages":[{"role":"user","content":[{"type":"text","text":"q"}]},{"role":"assistant","content":[{"type":"thinking","thinking":"t","signature":""},{"type":"text","text":"a"}]},{"role":"user","content":[{"type":"text","text":"q2"}]}]}`
	parsed := &ParsedRequest{Body: NewRequestBodyRef([]byte(body)), Model: "claude-opus-4-6"}

	ctx := SetClaudeCodeClient(context.Background(), true)
	_, err := svc.Forward(ctx, c, account, parsed)
	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Equal(t, 1, upstream.calls, "Anthropic signature 400 must not trigger a downgrade retry")
	require.Equal(t, "thinking", gjson.GetBytes(upstream.lastBody, "messages.1.content.0.type").String(),
		"OAuth Anthropic account wire body must keep the unsigned thinking block")
}
