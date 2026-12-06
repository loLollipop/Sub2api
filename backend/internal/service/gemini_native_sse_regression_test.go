//go:build unit

package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGeminiNativeSDKSafeFramingRetainsUsage(t *testing.T) {
	for _, protocol := range []string{"native", "oauth", "antigravity"} {
		for _, newline := range []string{"\n", "\r\n"} {
			t.Run(protocol+"/"+strings.ReplaceAll(newline, "\n", "LF"), func(t *testing.T) {
				data := `{"candidates":[{"content":{"parts":[{"text":"hello"}],"role":"model"}}]}`
				final := `{"candidates":[{"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":20,"candidatesTokenCount":7,"thoughtsTokenCount":3}}`
				if protocol == "oauth" || protocol == "antigravity" {
					data = `{"response":` + data + `}`
					final = `{"response":` + final + `}`
				}
				upstream := strings.Join([]string{
					": pre", "", "id: 1", "retry: 3000", "data: " + data,
					": within event", "", ": middle", "", "data: " + final, "",
					": after finish", "", "data: {}", "", "",
				}, newline)
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/models/gemini:streamGenerateContent", nil)
				resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(upstream))}
				var usage *ClaudeUsage
				if protocol == "antigravity" {
					svc := newAntigravityTestService(&config.Config{})
					result, err := svc.handleGeminiStreamingResponse(c, resp, time.Now())
					require.NoError(t, err)
					usage = result.usage
				} else {
					result, err := (&GeminiMessagesCompatService{}).handleNativeStreamingResponse(c, resp, time.Now(), protocol == "oauth", nil, "")
					require.NoError(t, err)
					usage = result.usage
					require.True(t, result.finished)
				}
				require.Equal(t, 20, usage.InputTokens)
				require.Equal(t, 10, usage.OutputTokens)
				wire := rec.Body.String()
				require.NotContains(t, wire, "\r")
				require.NotContains(t, wire, "\n\n\n")
				require.NotContains(t, wire, "id:")
				require.NotContains(t, wire, "retry:")
				wantKeepalives := 2
				if protocol != "native" {
					// Unwrapping emits a complete data frame immediately, so the
					// following comment is safely translated outside that frame.
					wantKeepalives = 3
				}
				require.Equal(t, wantKeepalives, strings.Count(wire, geminiNativeSSEKeepaliveFrame))
				assertAllFourGoogleSDKsParseCleanly(t, wire, "hello", "STOP", 20, 7)
				require.True(t, strings.HasSuffix(wire, "\n\n"))
			})
		}
	}
}

func TestGeminiNativeSSEFramerTerminalAndMidEvent(t *testing.T) {
	f := geminiNativeSSEFramer{appendNewline: true, translateCommentToPing: true}
	kind, _, _ := f.Classify("event: error")
	require.Equal(t, geminiSSELineSkip, kind)
	require.True(t, f.MidEvent())
	kind, _, _ = f.Classify(": mid-error")
	require.Equal(t, geminiSSELineSkip, kind)
	f.Classify("id: 7")
	require.True(t, f.IsErrorEvent())
	require.Equal(t, "event: error\ndata: {}\n\n", string(f.FrameDataTerminated([]byte("{}"))))
	f.Classify("")
	require.False(t, f.MidEvent())
	f.ObserveTerminal([]byte(`{"nested":{"promptFeedback":{"blockReason":"SAFETY"}}}`), false)
	require.False(t, f.SuppressKeepalive())
	f.ObserveTerminal([]byte(`{"promptFeedback":{"blockReason":"BLOCKED_REASON_UNSPECIFIED"}}`), false)
	require.False(t, f.SuppressKeepalive())
	f.ObserveTerminal([]byte(`{"promptFeedback":{"blockReason":"SAFETY"}}`), false)
	require.True(t, f.SuppressKeepalive())
	kind, _, _ = f.Classify(": terminal")
	require.Equal(t, geminiSSELineSkip, kind)
}

func TestGeminiNativeSSEErrorMetadataKeepsPrivacy(t *testing.T) {
	for _, protocol := range []string{"native", "antigravity"} {
		t.Run(protocol, func(t *testing.T) {
			upstream := "event: error\nid: 1\nretry: 3000\n: ping\nx-trace: 1\n" +
				"data: {\"error\":{\"code\":500,\"status\":\"INTERNAL\",\"message\":\"upstream https://relay.internal.example/v1 failed (request id: 20261205120000999888)\"}}\n\n"
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/models/gemini:streamGenerateContent", nil)
			resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(upstream))}
			if protocol == "native" {
				_, err := (&GeminiMessagesCompatService{}).handleNativeStreamingResponse(c, resp, time.Now(), false, nil, "")
				require.NoError(t, err)
			} else {
				_, err := newAntigravityTestService(&config.Config{}).handleGeminiStreamingResponse(c, resp, time.Now())
				require.NoError(t, err)
			}
			wire := rec.Body.String()
			require.True(t, strings.HasPrefix(wire, "event: error\nx-trace: 1\ndata: "))
			require.NotContains(t, wire, "relay.internal.example")
			require.NotContains(t, wire, "20261205120000999888")
			require.NotContains(t, wire, "id: 1")
			require.NotContains(t, wire, "retry:")
			require.NotContains(t, wire, geminiNativeSSEKeepaliveFrame)
		})
	}
}

func TestAntigravityGeminiIdleSDKSafeKeepaliveStopsAfterTerminal(t *testing.T) {
	pr, pw := io.Pipe()
	defer func() { _ = pr.Close(); _ = pw.Close() }()
	c, rec := newFlushObservingGinContext()
	svc := newAntigravityTestService(&config.Config{Gateway: config.GatewayConfig{StreamKeepaliveInterval: 1}})
	done := make(chan error, 1)
	go func() {
		_, err := svc.handleGeminiStreamingResponse(c, &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: pr}, time.Now())
		done <- err
	}()
	select {
	case chunk := <-rec.chunks:
		require.Equal(t, geminiNativeSSEKeepaliveFrame, chunk)
	case <-time.After(3 * time.Second):
		t.Fatal("missing idle keepalive")
	}
	_, err := io.WriteString(pw, "data: {\"response\":{\"candidates\":[{\"finishReason\":\"STOP\"}],\"usageMetadata\":{\"promptTokenCount\":5,\"candidatesTokenCount\":2}}}\n\n")
	require.NoError(t, err)
	select {
	case chunk := <-rec.chunks:
		require.Contains(t, chunk, `"finishReason":"STOP"`)
	case <-time.After(time.Second):
		t.Fatal("missing terminal response")
	}
	select {
	case chunk := <-rec.chunks:
		t.Fatalf("unexpected post-terminal output: %s", chunk)
	case <-time.After(1100 * time.Millisecond):
	}
	require.NoError(t, pw.Close())
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("stream did not finish after EOF")
	}
}

func TestGeminiBridgeKeepaliveStopsAfterChatFinish(t *testing.T) {
	pr, pw := io.Pipe()
	defer pr.Close()
	defer pw.Close()
	c, rec := newFlushObservingGinContext()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := (&GeminiMessagesCompatService{}).pipeOpenAIStreamAsGemini(ctx, c, pr, "gemini", APIProtocolChatCompletions, time.Now(), 15*time.Millisecond)
		done <- err
	}()
	_, err := io.WriteString(pw, "data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n")
	require.NoError(t, err)
	select {
	case chunk := <-rec.chunks:
		t.Fatalf("unexpected post-finish heartbeat: %s", chunk)
	case <-time.After(80 * time.Millisecond):
	}
	_, err = io.WriteString(pw, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":5,\"completion_tokens\":2}}\n\ndata: [DONE]\n\n")
	require.NoError(t, err)
	require.NoError(t, <-done)
	require.NotContains(t, rec.bodyString(), geminiNativeSSEKeepaliveFrame)
}

func TestAntigravitySynthesizedDefaultRetainsNativeLimit(t *testing.T) {
	request := &apicompat.AnthropicRequest{MaxTokens: 131072, Thinking: &apicompat.AnthropicThinking{Type: "enabled", BudgetTokens: 131000}}
	preserveChatCompletionTokenLimit(&apicompat.ChatCompletionsRequest{}, request)
	require.Equal(t, antigravityCompatMaxTokens, request.MaxTokens)
	require.Less(t, request.Thinking.BudgetTokens, request.MaxTokens)
	limit := 2048
	request = &apicompat.AnthropicRequest{MaxTokens: 131072}
	preserveChatCompletionTokenLimit(&apicompat.ChatCompletionsRequest{MaxTokens: &limit}, request)
	require.Equal(t, limit, request.MaxTokens)
}
