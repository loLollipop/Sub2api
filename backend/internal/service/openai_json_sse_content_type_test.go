package service

import (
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

func TestOpenAIJSONWithSSEHeaderPreservesUsageAndValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, body    string
		input, output int
	}{
		{"reported usage", `{"id":"resp_json","object":"response","created_at":1700000000,"output":[],"usage":{"input_tokens":11,"output_tokens":22}}`, 11, 22},
		{"explicit zero", `{"id":"resp_json","object":"response","created_at":1700000000,"output":[],"usage":{"input_tokens":0,"output_tokens":0}}`, 0, 0},
		{"no usage", `{"id":"resp_json","object":"response","created_at":1700000000,"output":[{"type":"message","content":[{"type":"output_text","text":"hello"}]}]}`, 0, 0},
		{"SSE-like content", `{"id":"resp_json","object":"response","created_at":1700000000,"output":[{"type":"message","content":[{"type":"output_text","text":"data: quoted event: content"}]}],"usage":{"input_tokens":7,"output_tokens":9}}`, 7, 9},
		{"genuine SSE", "event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_json\",\"status\":\"completed\",\"output\":[],\"usage\":{\"input_tokens\":3,\"output_tokens\":4}}}\n\n", 3, 4},
	} {
		for _, passthrough := range []bool{false, true} {
			path := "normal"
			if passthrough {
				path = "passthrough"
			}
			t.Run(tc.name+"/"+path, func(t *testing.T) {
				svc := &OpenAIGatewayService{cfg: &config.Config{}}
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
				resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(tc.body))}
				account := &Account{ID: 1, Type: AccountTypeAPIKey, Platform: PlatformOpenAI}
				var usage *OpenAIUsage
				if passthrough {
					result, err := svc.handleNonStreamingResponsePassthrough(c.Request.Context(), resp, c, account, "model", "model")
					require.NoError(t, err)
					require.NotNil(t, result)
					usage = result.OpenAIUsage
				} else {
					result, err := svc.handleNonStreamingResponse(c.Request.Context(), resp, c, account, "model", "model")
					if tc.name == "no usage" {
						// The normal path requires reported usage; the passthrough
						// path accepts missing usage. Preserve both existing contracts.
						var failover *UpstreamFailoverError
						require.ErrorAs(t, err, &failover)
						require.Nil(t, result)
						require.False(t, c.Writer.Written())
						return
					}
					require.NoError(t, err)
					require.NotNil(t, result)
					usage = result.OpenAIUsage
				}
				require.Equal(t, tc.input, usage.InputTokens)
				require.Equal(t, tc.output, usage.OutputTokens)
				require.Contains(t, rec.Header().Get("Content-Type"), "application/json")
				require.Equal(t, "resp_json", gjson.Get(rec.Body.String(), "id").String())
				if gjson.Valid(tc.body) {
					require.JSONEq(t, tc.body, rec.Body.String())
				}
			})
		}
	}
}
