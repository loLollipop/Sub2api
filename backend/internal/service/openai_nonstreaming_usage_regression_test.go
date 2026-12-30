//go:build unit

package service

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestNonStreamingSSEToJSON_PreservesProgressiveUsageAcrossEmptyTerminal(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		terminal string
		want     OpenAIUsage
	}{
		{
			name:     "missing terminal usage",
			terminal: "",
			want:     OpenAIUsage{InputTokens: 1000000, OutputTokens: 100, CacheReadInputTokens: 900000},
		},
		{
			name:     "empty terminal usage",
			terminal: ",\"usage\":{}",
			want:     OpenAIUsage{InputTokens: 1000000, OutputTokens: 100, CacheReadInputTokens: 900000},
		},
		{
			name:     "zero terminal usage",
			terminal: ",\"usage\":{\"input_tokens\":0,\"output_tokens\":0,\"input_tokens_details\":{\"cached_tokens\":0}}",
			want:     OpenAIUsage{InputTokens: 1000000, OutputTokens: 100, CacheReadInputTokens: 900000},
		},
		{
			name:     "nonzero terminal usage remains authoritative",
			terminal: ",\"usage\":{\"input_tokens\":7,\"output_tokens\":9}",
			want:     OpenAIUsage{InputTokens: 7, OutputTokens: 9},
		},
	}

	for _, passthrough := range []bool{false, true} {
		for _, tt := range tests {
			t.Run(testModeName(passthrough, tt.name), func(t *testing.T) {
				t.Parallel()
				body := []byte("event: response.in_progress\ndata: {\"type\":\"response.in_progress\",\"response\":{\"id\":\"resp_usage_regression\",\"usage\":{\"input_tokens\":1000000,\"output_tokens\":100,\"input_tokens_details\":{\"cached_tokens\":900000}}}}\n\n" +
					"event: response.completed\n" + "data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_usage_regression\",\"model\":\"model\",\"output\":[]" + tt.terminal + "}}\n\n")
				svc := &OpenAIGatewayService{cfg: &config.Config{}}
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
				resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}}

				var usage *OpenAIUsage
				if passthrough {
					result, err := svc.handlePassthroughSSEToJSON(resp, c, nil, body, "model", "model")
					require.NoError(t, err)
					require.NotNil(t, result)
					usage = result.usage
				} else {
					result, err := svc.handleSSEToJSON(resp, c, nil, body, "model", "model")
					require.NoError(t, err)
					require.NotNil(t, result)
					usage = result.usage
				}
				require.Equal(t, tt.want, *usage)
			})
		}
	}
}

func testModeName(passthrough bool, name string) string {
	if passthrough {
		return "passthrough/" + name
	}
	return "gateway/" + name
}
