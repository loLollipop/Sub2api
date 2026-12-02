//go:build unit

package service

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestSelectiveStreamAnthropicTerminalIntegrity(t *testing.T) {
	const prefix = "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":11,\"output_tokens\":2}}}\n\n"
	for _, native := range []bool{false, true} {
		for _, ending := range []string{
			"event: message_stop\ndata: {\"type\":\"message_stop\",\"usage\":{\"output_tokens\":999}",
			"event: message_stop\n",
		} {
			t.Run(map[bool]string{false: "passthrough", true: "native"}[native]+ending, func(t *testing.T) {
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
				resp := &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(prefix + ending))}
				account := &Account{ID: 1, Platform: PlatformKimi, Type: AccountTypeAPIKey}
				if native {
					res, err := (&OpenAIGatewayService{}).handleNativeAnthropicStreamingResponse(t.Context(), resp, c, account, "model", "model", "model", nil, time.Now())
					require.Error(t, err)
					require.Equal(t, 11, res.Usage.InputTokens)
					require.Equal(t, 2, res.Usage.OutputTokens)
				} else {
					res, err := (&GatewayService{}).handleStreamingResponseAnthropicAPIKeyPassthrough(t.Context(), resp, c, account, time.Now(), "model")
					require.Error(t, err)
					require.Equal(t, 11, res.usage.InputTokens)
					require.Equal(t, 2, res.usage.OutputTokens)
				}
				require.Equal(t, prefix, rec.Body.String())
			})
		}
	}
}

func TestSelectiveStreamRawUsageIntegrity(t *testing.T) {
	const prefix = "data: {\"choices\":[{\"delta\":{\"content\":\"hello\"}}]}\n\n"
	for _, tc := range []struct {
		name, trailer         string
		wantInput, wantOutput int
		wantError             bool
	}{
		{"incomplete_usage_is_not_terminal", `data: {"choices":[],"usage":{"prompt_tokens":999,"completion_tokens":999}`, 0, 0, true},
		{"multiline_usage_is_observed", "data: {\"choices\":[],\n" + "data: \"usage\":{\"prompt_tokens\":11,\"completion_tokens\":2}}\n\ndata: [DONE]\n\n", 11, 2, false},
		{"failure_retains_observed_usage", "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":11,\"completion_tokens\":2}}\n\nevent: error\n: diagnostic\n\n", 11, 2, true},
		{"error_payload_usage_is_ignored", "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":11,\"completion_tokens\":2}}\n\nevent: error\ndata: {\"error\":{\"type\":\"upstream_error\",\"message\":\"provider stopped\"},\"usage\":{\"prompt_tokens\":998,\"completion_tokens\":998}}\n\n", 11, 2, true},
		{"duplicate_type_error_usage_is_ignored", "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":11,\"completion_tokens\":2}}\n\ndata: {\"type\":\"message_delta\",\"type\":\"error\",\"usage\":{\"prompt_tokens\":998,\"completion_tokens\":998}}\n\n", 11, 2, true},
		{"duplicate_error_usage_is_ignored", "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":11,\"completion_tokens\":2}}\n\ndata: {\"error\":null,\"error\":{\"type\":\"upstream_error\"},\"usage\":{\"prompt_tokens\":998,\"completion_tokens\":998}}\n\n", 11, 2, true},
		{"nested_duplicate_status_usage_is_ignored", "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":11,\"completion_tokens\":2}}\n\ndata: {\"response\":{\"status\":\"completed\",\"status\":\"failed\"},\"usage\":{\"prompt_tokens\":998,\"completion_tokens\":998}}\n\n", 11, 2, true},
		{"malformed_frame_after_usage_remains_failure", "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":11,\"completion_tokens\":2}}\n\ndata: {\"broken\":\n\ndata: [DONE]\n\n", 11, 2, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
			resp := &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(prefix + tc.trailer))}
			res, err := (&OpenAIGatewayService{}).streamRawChatCompletions(c, resp, rawChatCompletionsTestAccount(), "model", "model", "model", nil, nil, time.Now(), 0)
			if tc.wantError {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			require.NotNil(t, res)
			require.Equal(t, tc.wantInput, res.Usage.InputTokens)
			require.Equal(t, tc.wantOutput, res.Usage.OutputTokens)
			require.False(t, res.NonBillableUpstreamError)
			require.NotContains(t, rec.Body.String(), "999")
			require.NotContains(t, rec.Body.String(), "broken")
		})
	}
}

func TestSelectiveStreamAnthropicErrorUsagePreserved(t *testing.T) {
	const prefix = "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":11,\"output_tokens\":2}}}\n\n" +
		"event: message_delta\ndata: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":7}}\n\n"
	for _, native := range []bool{false, true} {
		for _, tc := range []struct{ name, payload string }{
			{"complete_error", `{"type":"message_delta","usage":{"output_tokens":998},"error":{"type":"upstream_error","message":"provider stopped"}}`},
			{"partial_error", `{"type":"message_delta","usage":{"output_tokens":998},"error":{"type":"upstream_error","message":"provider stopped"}`},
			{"error_header_with_usage", `{"type":"message_delta","usage":{"output_tokens":998}}`},
			{"duplicate_type", `{"type":"message_delta","type":"error","usage":{"output_tokens":998}}`},
			{"duplicate_error", `{"type":"message_delta","error":null,"error":{"type":"upstream_error"},"usage":{"output_tokens":998}}`},
			{"nested_duplicate_status", `{"type":"message_delta","response":{"status":"completed","status":"failed"},"usage":{"output_tokens":998}}`},
		} {
			t.Run(map[bool]string{false: "passthrough", true: "native"}[native]+"/"+tc.name, func(t *testing.T) {
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
				resp := &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(prefix + "event: error\ndata: " + tc.payload + "\n\n"))}
				account := &Account{ID: 1, Platform: PlatformKimi, Type: AccountTypeAPIKey}
				if native {
					res, err := (&OpenAIGatewayService{}).handleNativeAnthropicStreamingResponse(t.Context(), resp, c, account, "model", "model", "model", nil, time.Now())
					require.Error(t, err)
					require.Equal(t, 11, res.Usage.InputTokens)
					require.Equal(t, 7, res.Usage.OutputTokens)
					require.False(t, res.NonBillableUpstreamError)
				} else {
					res, err := (&GatewayService{}).handleStreamingResponseAnthropicAPIKeyPassthrough(t.Context(), resp, c, account, time.Now(), "model")
					require.Error(t, err)
					require.Equal(t, 11, res.usage.InputTokens)
					require.Equal(t, 7, res.usage.OutputTokens)
				}
				require.Equal(t, 1, strings.Count(rec.Body.String(), "event: error"))
			})
		}
	}
}

func TestSelectiveStreamRawByteActivityAndKeepaliveTimeout(t *testing.T) {
	t.Run("slow_complete_line_is_active", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		pr, pw := io.Pipe()
		t.Cleanup(func() { _ = pr.Close(); _ = pw.Close() })
		cfg := rawChatCompletionsTestConfig()
		cfg.Gateway.StreamDataIntervalTimeout = 1
		writeDone := make(chan error, 1)
		go func() {
			for _, part := range []string{"data: {", `"choices":[`, `{"delta":{`, `"content":"hello"}`, `,"finish_reason":"stop"}]}`, "\n\ndata: [DONE]\n\n"} {
				if _, err := io.WriteString(pw, part); err != nil {
					writeDone <- err
					return
				}
				time.Sleep(250 * time.Millisecond)
			}
			writeDone <- pw.Close()
		}()
		res, err := (&OpenAIGatewayService{cfg: cfg}).streamRawChatCompletions(c, &http.Response{StatusCode: 200, Header: make(http.Header), Body: pr}, rawChatCompletionsTestAccount(), "model", "model", "model", nil, nil, time.Now(), 0)
		require.NoError(t, err)
		require.NoError(t, <-writeDone)
		require.NotNil(t, res)
		require.Contains(t, rec.Body.String(), "hello")
	})
	t.Run("keepalive_does_not_reset_upstream_idle", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		pr, pw := io.Pipe()
		t.Cleanup(func() { _ = pr.Close(); _ = pw.Close() })
		cfg := rawChatCompletionsTestConfig()
		cfg.Gateway.StreamDataIntervalTimeout, cfg.Gateway.StreamKeepaliveInterval = 3, 1
		writeDone := make(chan error, 1)
		go func() {
			_, err := io.WriteString(pw, "data: {\"choices\":[{\"delta\":{\"content\":\"hello\"}}]}\n\n")
			writeDone <- err
		}()
		res, err := (&OpenAIGatewayService{cfg: cfg}).streamRawChatCompletions(c, &http.Response{StatusCode: 200, Header: make(http.Header), Body: pr}, rawChatCompletionsTestAccount(), "model", "model", "model", nil, nil, time.Now(), 0)
		require.NoError(t, <-writeDone)
		require.Error(t, err)
		require.NotNil(t, res)
		_, _, typed := OpenAIUpstreamStreamReadErrorDetails(err)
		require.True(t, typed)
		require.Contains(t, rec.Body.String(), ": keepalive\n\n")
	})
}
