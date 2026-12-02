package clientprivacy

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestSafetyReviewRemovedFromErrorDocuments(t *testing.T) {
	for _, input := range []string{
		`{"type":"error","error":{"code":"misalignment_policy_violation","message":"blocked","misalignment":{"detailed_explanation":"another user's private session"}}}`,
		`{"type":"response.failed","response":{"id":"resp_safe","status":"failed","error":{"code":"misalignment_policy_violation","message":"blocked","misalignment":"another user's private session"},"usage":{"input_tokens":13,"output_tokens":3}}}`,
		`{"status":"failed","error":{"code":"misalignment_policy_violation","message":"blocked","misalignment":["another user's private session"]}}`,
		`{"error":{"misalignment":"another user's private session","misalignment":null,"message":"blocked"}}`,
		`{"error":{"misali\u0067nment":{"text":"another user's private session"},"message":"blocked"}}`,
	} {
		original := []byte(input)
		out := JSON(original)
		require.True(t, gjson.ValidBytes(out))
		require.NotContains(t, string(out), "another user's private session")
		require.False(t, gjson.GetBytes(out, "error.misalignment").Exists())
		require.False(t, gjson.GetBytes(out, "response.error.misalignment").Exists())
		require.Contains(t, string(out), `"message":"blocked"`)
		require.Equal(t, input, string(original), "internal evidence must remain untouched")
	}
}

func TestSafetyReviewSSEUsesEventNameAndPreservesSuccess(t *testing.T) {
	const success = "event: response.output_text.delta\r\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"misalignment: another user's private session\"}\r\n\r\n"
	for _, event := range []string{"error", "response.failed"} {
		for _, data := range []string{
			`{"error":{"code":"misalignment_policy_violation","message":"blocked","misalignment":{"text":"private review"}}}`,
			"{\n\"response\":{\"error\":{\"message\":\"blocked\",\"misalignment\":\"private review\"}}}",
		} {
			frame := "event: " + event + "\ndata: " + strings.ReplaceAll(data, "\n", "\ndata: ") + "\n\n"
			out := SSE(success + frame)
			require.True(t, strings.HasPrefix(out, success))
			require.Contains(t, out, "event: "+event+"\n")
			require.NotContains(t, out, "private review")
			require.NotContains(t, out[len(success):], "misalignment\"")
			require.Contains(t, out, `"message":"blocked"`)
		}
	}
}
