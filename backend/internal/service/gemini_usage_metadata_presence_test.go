package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGeminiUsageMetadataPresenceAcrossStreams(t *testing.T) {
	const measured = `data: {"candidates":[{"content":{"parts":[{"text":"ok"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":13,"cachedContentTokenCount":3,"candidatesTokenCount":4,"thoughtsTokenCount":1}}` + "\n\n"
	for _, tc := range []struct {
		name, trailer string
		want          ClaudeUsage
	}{
		{"empty", `{"usageMetadata":{}}`, ClaudeUsage{InputTokens: 10, OutputTokens: 5, CacheReadInputTokens: 3}},
		{"null", `{"usageMetadata":null}`, ClaudeUsage{InputTokens: 10, OutputTokens: 5, CacheReadInputTokens: 3}},
		{"auxiliary only", `{"usageMetadata":{"promptTokenCount":null,"trafficType":"ON_DEMAND"}}`, ClaudeUsage{InputTokens: 10, OutputTokens: 5, CacheReadInputTokens: 3}},
		{"explicit zero", `{"usageMetadata":{"promptTokenCount":0,"candidatesTokenCount":0}}`, ClaudeUsage{}},
		{"cache only", `{"usageMetadata":{"cachedContentTokenCount":7}}`, ClaudeUsage{CacheReadInputTokens: 7}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stream := measured + "data: " + tc.trailer + "\n\ndata: [DONE]\n\n"
			newResponse := func() *http.Response {
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(stream))}
			}
			newContext := func() *gin.Context {
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
				return c
			}
			svc := &GeminiMessagesCompatService{}
			t.Run("chat", func(t *testing.T) {
				result, err := svc.handleChatCompletionsStreamingResponseFromGemini(newContext(), newResponse(), time.Now(), "gemini-2.5-flash", false, true)
				require.NoError(t, err)
				require.Equal(t, &tc.want, result.usage)
			})
			t.Run("messages", func(t *testing.T) {
				result, err := svc.handleStreamingResponse(newContext(), newResponse(), time.Now(), "gemini-2.5-flash")
				require.NoError(t, err)
				require.Equal(t, &tc.want, result.usage)
			})
			t.Run("native", func(t *testing.T) {
				result, err := svc.handleNativeStreamingResponse(newContext(), newResponse(), time.Now(), false, nil, "")
				require.NoError(t, err)
				require.Equal(t, &tc.want, result.usage)
			})
			t.Run("collected", func(t *testing.T) {
				collected, usage, err := collectGeminiSSE(nil, strings.NewReader(stream), false)
				require.NoError(t, err)
				require.Equal(t, &tc.want, usage)
				body, err := json.Marshal(collected)
				require.NoError(t, err)
				require.Equal(t, &tc.want, extractGeminiUsage(body))
			})
		})
	}
}

func TestExtractContentModerationInputAnthropicURLSource(t *testing.T) {
	input := ExtractContentModerationInput(ContentModerationProtocolAnthropicMessages, []byte(`{"messages":[{"role":"user","content":[{"type":"image","source":{"type":"url","url":"https://images.example.test/image.png"}}]}]}`))
	require.Equal(t, []string{"https://images.example.test/image.png"}, input.Images)
	require.Empty(t, input.Text)
}

func TestGeminiForwardCollectedUsageMatchesWire(t *testing.T) {
	for _, metadata := range []string{`{}`, `null`, `{"promptTokenCount":0,"candidatesTokenCount":0}`} {
		t.Run(metadata, func(t *testing.T) {
			stream := `data: {"response":{"candidates":[{"content":{"parts":[{"text":"hello"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":13,"candidatesTokenCount":4}}}` + "\n\n" +
				`data: {"response":{"usageMetadata":` + metadata + `}}` + "\n\ndata: [DONE]\n\n"
			stub := &geminiCompatHTTPUpstreamStub{response: &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(stream))}}
			svc := &GeminiMessagesCompatService{tokenProvider: &GeminiTokenProvider{}, httpUpstream: stub, cfg: &config.Config{}}
			account := &Account{ID: 101, Platform: PlatformGemini, Type: AccountTypeOAuth, Credentials: map[string]any{"access_token": "synthetic-token", "project_id": "test-project"}, Concurrency: 1}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			body := []byte(`{"model":"gemini-2.5-flash","max_tokens":100,"messages":[{"role":"user","content":"hi"}]}`)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", bytes.NewReader(body))
			result, err := svc.Forward(context.Background(), c, account, body)
			require.NoError(t, err)
			require.NotNil(t, result)
			require.Equal(t, http.StatusOK, rec.Code)
			input, output := 13, 4
			if metadata != `{}` && metadata != `null` {
				input, output = 0, 0
			}
			require.Equal(t, input, result.Usage.InputTokens)
			require.Equal(t, output, result.Usage.OutputTokens)
			require.EqualValues(t, input, gjson.Get(rec.Body.String(), "usage.input_tokens").Int())
			require.EqualValues(t, output, gjson.Get(rec.Body.String(), "usage.output_tokens").Int())
			require.Contains(t, rec.Body.String(), "hello")
		})
	}
}
