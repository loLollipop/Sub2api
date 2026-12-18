package service

import (
	"context"
	"encoding/json"
	"fmt"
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

// Only the preamble is the real marker; the rest of the prompt is placeholder text.
const testCompactPrompt = claudeCodeCompactPreamble + "placeholder compact instructions"

// compactionTestBody builds a request with three breakpoints (two system blocks and
// the assistant message before the last user message) and a trailing role:system
// message. lastUser is the JSON content of the last user message; a non-empty
// cacheTTL is written into every breakpoint.
func compactionTestBody(t *testing.T, lastUser string, cacheTTL string) []byte {
	t.Helper()
	cc := `{"type":"ephemeral"}`
	if cacheTTL != "" {
		cc = fmt.Sprintf(`{"type":"ephemeral","ttl":%q}`, cacheTTL)
	}
	body := fmt.Sprintf(`{"model":"claude-test","messages":[`+
		`{"role":"user","content":[{"type":"text","text":"first question"}]},`+
		`{"role":"assistant","content":[{"type":"tool_use","id":"toolu_1","name":"Bash","input":{"command":"ls"},"cache_control":%[1]s}]},`+
		`{"role":"user","content":%[2]s},`+
		`{"role":"system","content":"placeholder trailing system message"}],`+
		`"system":[{"type":"text","text":"billing block"},`+
		`{"type":"text","text":"system block one","cache_control":%[1]s},`+
		`{"type":"text","text":"system block two","cache_control":%[1]s}],`+
		`"tools":[{"name":"Bash","input_schema":{}}],"max_tokens":1024,"stream":true}`, cc, lastUser)
	require.True(t, json.Valid([]byte(body)))
	return []byte(body)
}

func compactionTestJSONString(t *testing.T, s string) string {
	t.Helper()
	b, err := json.Marshal(s)
	require.NoError(t, err)
	return string(b)
}

func requireCompactionTestTTLs(t *testing.T, body []byte, want string) {
	t.Helper()
	for _, path := range []string{"system.1.cache_control", "system.2.cache_control", "messages.1.content.0.cache_control"} {
		require.Equal(t, want, gjson.GetBytes(body, path+".ttl").String(), path)
	}
}

func TestInjectAnthropicCacheControlTTL1h_CompactionUses5m(t *testing.T) {
	prompt := compactionTestJSONString(t, testCompactPrompt)
	cases := map[string]string{
		"merged_with_tool_result": `[{"type":"tool_result","tool_use_id":"toolu_1","content":"ok"},{"type":"text","text":` + prompt + `}]`,
		"own_message":             prompt,
	}
	for name, lastUser := range cases {
		for _, clientTTL := range []string{"", "1h"} {
			t.Run(name+"/client_ttl="+clientTTL, func(t *testing.T) {
				out := injectAnthropicCacheControlTTL1h(compactionTestBody(t, lastUser, clientTTL))
				require.NotContains(t, string(out), `"1h"`)
				requireCompactionTestTTLs(t, out, "5m")
			})
		}
	}
}

func TestInjectAnthropicCacheControlTTL1h_NonCompactionStill1h(t *testing.T) {
	cases := map[string]string{
		"tool_result_and_reminder": `[{"type":"tool_result","tool_use_id":"toolu_1","content":"ok"},{"type":"text","text":"keep going"}]`,
		"preamble_not_at_start":    compactionTestJSONString(t, "note: "+testCompactPrompt),
	}
	for name, lastUser := range cases {
		t.Run(name, func(t *testing.T) {
			out := injectAnthropicCacheControlTTL1h(compactionTestBody(t, lastUser, ""))
			requireCompactionTestTTLs(t, out, "1h")
		})
	}
}

func TestInjectAnthropicCacheControlTTL1h_TrailingSystem(t *testing.T) {
	prompt := compactionTestJSONString(t, testCompactPrompt)
	user := `{"role":"user","content":"question"}`
	toolUse := `{"role":"assistant","content":[{"type":"tool_use","id":"toolu_1","name":"Bash","input":{}}]}`
	toolResult := `{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_1","content":"ok"}]}`
	toolLoop := user + "," + toolUse + "," + toolResult
	system := `{"role":"system","content":` + prompt + `}`
	blocks := `{"role":"system","content":[{"type":"text","text":"reminder"},{"type":"text","text":` + prompt + `}]}`
	reminder := `{"role":"system","content":"reminder"}`
	for _, tc := range []struct {
		name     string
		messages string
		wantTTL  string
	}{
		{"string", user + "," + system, "5m"},
		{"after_tool_result", toolLoop + "," + blocks, "5m"},
		{"multiple_system_messages", toolLoop + "," + system + "," + reminder, "5m"},
		{"before_last_user", user + "," + system + "," + toolUse + "," + toolResult, "1h"},
		{"no_user", blocks, "1h"},
		{"object_content", user + `,{"role":"system","content":{"item":{"type":"text","text":` + prompt + `}}}`, "1h"},
		{"ordinary_request", toolLoop + "," + reminder, "1h"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(`{"messages":[` + tc.messages + `],"system":[{"type":"text","text":"instructions","cache_control":{"type":"ephemeral"}}]}`)
			out := injectAnthropicCacheControlTTL1h(body)
			require.Equal(t, tc.wantTTL, gjson.GetBytes(out, "system.0.cache_control.ttl").String())
		})
	}
}

func TestIsClaudeCodeCompactionRequest_OnlyLastUserMessageCounts(t *testing.T) {
	earlier := `{"messages":[{"role":"user","content":` + compactionTestJSONString(t, testCompactPrompt) + `},{"role":"assistant","content":"summary"},{"role":"user","content":"next question"}]}`
	require.False(t, isClaudeCodeCompactionRequest([]byte(earlier)))
	require.False(t, isClaudeCodeCompactionRequest([]byte(`{"messages":[]}`)))
	require.False(t, isClaudeCodeCompactionRequest([]byte(`{}`)))
}

func TestCompactionTTLPolicyAtUpstream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	metadataUserID := "user_" + strings.Repeat("a", 64) + "_account__session_123e4567-e89b-12d3-a456-426614174000"
	for _, tc := range []struct {
		name, mode, global, prompt, want string
	}{
		{"global compact", "inherit", "true", testCompactPrompt, "5m"},
		{"global ordinary", "inherit", "true", "ordinary reminder", "1h"},
		{"global disabled", "inherit", "false", testCompactPrompt, "1h"},
		{"explicit 1h", "1h", "true", testCompactPrompt, "1h"},
		{"explicit 5m", "5m", "false", testCompactPrompt, "5m"},
		{"explicit off", "off", "true", testCompactPrompt, "1h"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gatewayForwardingCache.Store(&cachedGatewayForwardingSettings{})
			t.Cleanup(func() { gatewayForwardingCache.Store(&cachedGatewayForwardingSettings{}) })
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
			c.Request.Header.Set("User-Agent", "claude-cli/2.1.282 (external, cli)")
			c.Set("api_key", &APIKey{AnthropicCacheTTLMode: tc.mode})
			upstream := &anthropicHTTPUpstreamRecorder{resp: &http.Response{
				StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}},
				Body: io.NopCloser(strings.NewReader(`{"id":"msg_compact","type":"message","role":"assistant","model":"claude-sonnet-4-6","content":[{"type":"text","text":"ok"}],"usage":{"input_tokens":1,"output_tokens":1}}`)),
			}}
			svc := &GatewayService{cfg: &config.Config{}, httpUpstream: upstream,
				rateLimitService: &RateLimitService{}, deferredService: &DeferredService{},
				settingService: NewSettingService(&gatewayTTLSettingRepo{data: map[string]string{
					SettingKeyEnableAnthropicCacheTTL1hInjection: tc.global,
				}}, &config.Config{}),
			}
			account := &Account{ID: 618, Platform: PlatformAnthropic, Type: AccountTypeOAuth,
				Credentials: map[string]any{"access_token": "test-oauth-token"}, Status: StatusActive, Schedulable: true}
			body := []byte(`{"model":"claude-sonnet-4-6","max_tokens":32,"stream":false,"metadata":{"user_id":` + compactionTestJSONString(t, metadataUserID) + `},"system":[{"type":"text","text":"cache marker","cache_control":{"type":"ephemeral","ttl":"1h"}}],"messages":[{"role":"user","content":"question"},{"role":"system","content":` + compactionTestJSONString(t, tc.prompt) + `}]}`)
			parsed, err := ParseGatewayRequest(NewRequestBodyRef(body), PlatformAnthropic)
			require.NoError(t, err)
			require.True(t, isClaudeCodeClient(c.GetHeader("User-Agent"), parsed.MetadataUserID))
			_, err = svc.Forward(context.Background(), c, account, parsed)
			require.NoError(t, err)
			require.NotEmpty(t, upstream.lastBody)
			require.Equal(t, tc.want, gjson.GetBytes(upstream.lastBody, `system.#(text=="cache marker").cache_control.ttl`).String(), "wire=%s", upstream.lastBody)
			assertNoTTLOrderViolation(t, upstream.lastBody)
		})
	}
}
