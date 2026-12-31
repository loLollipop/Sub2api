//go:build unit && billing_audit_deferred

package service

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGeminiCompatUsageOutput_PreservesCacheAndThinking(t *testing.T) {
	for _, cache := range []int{900, 0, 1000} {
		for _, protocol := range []string{"messages JSON", "messages SSE", "chat JSON", "chat SSE"} {
			t.Run(fmt.Sprintf("cache=%d/%s", cache, protocol), func(t *testing.T) {
				gin.SetMode(gin.TestMode)
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
				payload := fmt.Sprintf(`{"candidates":[{"content":{"parts":[{"thought":true,"text":"reasoning"},{"text":"hello"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":1000,"cachedContentTokenCount":%d,"candidatesTokenCount":10,"thoughtsTokenCount":3}}`, cache)
				body := payload
				if strings.HasSuffix(protocol, "SSE") {
					body = "data: " + payload + "\n\n"
				}
				resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
				svc := &GeminiMessagesCompatService{}
				var usage *ClaudeUsage
				switch protocol {
				case "messages JSON":
					var err error
					usage, err = svc.handleNonStreamingResponse(c, resp, "gemini-test")
					require.NoError(t, err)
				case "messages SSE":
					result, err := svc.handleStreamingResponse(c, resp, time.Now(), "gemini-test")
					require.NoError(t, err)
					usage = result.usage
				case "chat JSON":
					var err error
					usage, err = svc.handleChatCompletionsNonStreamingResponseFromGemini(c, resp, "gemini-test", false)
					require.NoError(t, err)
				case "chat SSE":
					result, err := svc.handleChatCompletionsStreamingResponseFromGemini(c, resp, time.Now(), "gemini-test", false, true)
					require.NoError(t, err)
					usage = result.usage
				}
				require.Equal(t, 1000-cache, usage.InputTokens)
				require.Equal(t, cache, usage.CacheReadInputTokens)
				require.Equal(t, 13, usage.OutputTokens, "candidate and thinking tokens are each counted once")
				var wireUsage gjson.Result
				if strings.HasSuffix(protocol, "JSON") {
					wireUsage = gjson.Get(rec.Body.String(), "usage")
				} else {
					for _, line := range strings.Split(rec.Body.String(), "\n") {
						if strings.HasPrefix(line, "data: ") {
							if u := gjson.Get(strings.TrimPrefix(line, "data: "), "usage"); u.IsObject() {
								wireUsage = u
							}
						}
					}
				}
				require.True(t, wireUsage.IsObject(), rec.Body.String())
				if strings.HasPrefix(protocol, "messages") {
					require.EqualValues(t, 1000-cache, wireUsage.Get("input_tokens").Int())
					require.True(t, wireUsage.Get("cache_read_input_tokens").Exists())
					require.EqualValues(t, cache, wireUsage.Get("cache_read_input_tokens").Int())
					require.EqualValues(t, 13, wireUsage.Get("output_tokens").Int())
				} else {
					require.EqualValues(t, 1000, wireUsage.Get("prompt_tokens").Int(), "OpenAI prompt total includes cache")
					require.EqualValues(t, cache, wireUsage.Get("prompt_tokens_details.cached_tokens").Int())
					require.EqualValues(t, 13, wireUsage.Get("completion_tokens").Int())
					require.EqualValues(t, 1013, wireUsage.Get("total_tokens").Int())
				}
			})
		}
	}
}
