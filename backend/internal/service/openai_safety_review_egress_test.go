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
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestSafetyReviewHTTPStreamKeepsOriginalUsage(t *testing.T) {
	const success = "data: {\"type\":\"response.output_text.delta\",\"delta\":\"public answer\"}\n\n"
	for _, passthrough := range []bool{false, true} {
		for _, withType := range []bool{false, true} {
			payload := `{"response":{"id":"resp_safety","status":"failed","error":{"code":"misalignment_policy_violation","message":"blocked","misalignment":{"detailed_explanation":"private session review"}},"usage":{"input_tokens":11,"output_tokens":3},"usage":{"input_tokens":999,"output_tokens":999}}}`
			if withType {
				payload = `{"type":"response.failed",` + payload[1:]
			}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			resp := &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(success + "event: response.failed\ndata: " + payload + "\n\n"))}
			svc := &OpenAIGatewayService{cfg: &config.Config{}, toolCorrector: NewCodexToolCorrector()}
			account := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
			var usage *OpenAIUsage
			if passthrough {
				result, err := svc.handleStreamingResponsePassthrough(context.Background(), resp, c, account, time.Now(), "fixture", "fixture")
				require.ErrorContains(t, err, "blocked")
				require.NotNil(t, result)
				usage = result.usage
			} else {
				result, err := svc.handleStreamingResponse(context.Background(), resp, c, account, time.Now(), "fixture", "fixture")
				require.ErrorContains(t, err, "blocked")
				require.NotNil(t, result)
				usage = result.usage
			}
			require.Equal(t, 11, usage.InputTokens)
			require.Equal(t, 3, usage.OutputTokens)
			require.Contains(t, rec.Body.String(), "public answer")
			require.Contains(t, rec.Body.String(), "misalignment_policy_violation")
			require.NotContains(t, rec.Body.String(), "private session review")
			require.NotContains(t, rec.Body.String(), `"misalignment"`)
		}
	}
}

func TestSafetyReviewNonStreamingAndErrorBoundaries(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusBadRequest} {
		body := []byte(`{"id":"resp_safety","status":"failed","error":{"code":"misalignment_policy_violation","message":"blocked","misalignment":{"detailed_explanation":"private session review"}},"usage":{"input_tokens":11,"output_tokens":3}}`)
		out := sanitizeClientUpstreamErrorBody(status, body)
		require.False(t, gjson.GetBytes(out, "error.misalignment").Exists())
		require.Equal(t, "blocked", gjson.GetBytes(out, "error.message").String())
		require.Equal(t, "misalignment_policy_violation", gjson.GetBytes(out, "error.code").String())
		require.Equal(t, int64(11), gjson.GetBytes(out, "usage.input_tokens").Int())
		require.Contains(t, string(body), "private session review")
	}
	for _, event := range []string{"error", "response.failed"} {
		body := []byte(`{"error":{"message":"blocked","misalignment":{"text":"private session review"}},"response":{"error":{"message":"blocked","misalignment":false}}}`)
		out, changed := sanitizeOpenAIResponseFailedEventForClient(body, event, true)
		require.True(t, changed)
		require.NotContains(t, string(out), "private session review")
		require.False(t, gjson.GetBytes(out, "error.misalignment").Exists())
		require.False(t, gjson.GetBytes(out, "response.error.misalignment").Exists())
	}
	const success = `{"status":"completed","output":[{"type":"function_call","arguments":"{\"misalignment\":\"keep\"}"}]}`
	input := []byte(success)
	require.Equal(t, input, sanitizeClientUpstreamErrorBody(http.StatusOK, input))
}
