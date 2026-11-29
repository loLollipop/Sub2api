//go:build unit

package service

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/stretchr/testify/require"
)

func TestResponsesChatBackportIncompleteEventPreservesUsage(t *testing.T) {
	wire := "data: " + `{"choices":[{"delta":{"content":"partial"},"finish_reason":"length"}],"usage":{"prompt_tokens":7,"completion_tokens":3,"total_tokens":10}}` + "\n\ndata: [DONE]\n\n"
	result, err, rec, _ := forwardResponsesChatFallbackStream(t, wire)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, 7, result.Usage.InputTokens)
	require.Equal(t, 3, result.Usage.OutputTokens)
	require.Contains(t, rec.Body.String(), "event: response.incomplete\n")
	require.Contains(t, rec.Body.String(), `"status":"incomplete"`)
	require.Contains(t, rec.Body.String(), `"reason":"max_output_tokens"`)
	require.NotContains(t, rec.Body.String(), "event: response.completed\n")
	require.Contains(t, rec.Body.String(), "data: [DONE]")
}

func TestResponsesChatBackportIndexlessParallelToolsComplete(t *testing.T) {
	wire := strings.Join([]string{
		"data: " + `{"choices":[{"delta":{"tool_calls":[{"id":"a","type":"function","function":{"name":"exec_command","arguments":"{\"cmd\":\"ls\"}"}}]}}]}`,
		"",
		"data: " + `{"choices":[{"delta":{"tool_calls":[{"id":"b","type":"function","function":{"name":"exec_command","arguments":"{\"cmd\":\"date\"}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":7,"completion_tokens":3,"total_tokens":10}}`,
		"",
		"data: [DONE]",
		"",
	}, "\n")
	result, err, rec, _ := forwardResponsesChatFallbackStream(t, wire)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, 7, result.Usage.InputTokens)
	require.Equal(t, 3, result.Usage.OutputTokens)
	var terminal *apicompat.ResponsesResponse
	var doneCalls []string
	for _, line := range strings.Split(rec.Body.String(), "\n") {
		data, ok := strings.CutPrefix(line, "data: ")
		if !ok || data == "[DONE]" {
			continue
		}
		var event apicompat.ResponsesStreamEvent
		require.NoError(t, json.Unmarshal([]byte(data), &event))
		if event.Type == "response.output_item.done" && event.Item.Type == "function_call" {
			doneCalls = append(doneCalls, event.Item.CallID)
		}
		if event.Type == "response.completed" {
			terminal = event.Response
		}
	}
	require.Equal(t, []string{"a", "b"}, doneCalls)
	require.NotNil(t, terminal)
	require.Len(t, terminal.Output, 2)
	require.Equal(t, `{"cmd":"ls"}`, terminal.Output[0].Arguments)
	require.Equal(t, `{"cmd":"date"}`, terminal.Output[1].Arguments)
	require.Contains(t, rec.Body.String(), "data: [DONE]")
}
