package apicompat

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestChatResponsesNonStreamingRefusal(t *testing.T) {
	for _, tt := range []struct {
		name    string
		message string
		want    []ResponsesContentPart
	}{
		{"refusal only", `{"role":"assistant","content":null,"refusal":"I cannot help."}`, []ResponsesContentPart{{Type: "refusal", Refusal: "I cannot help."}}},
		{"text and refusal", `{"role":"assistant","content":"answer","refusal":"I cannot help."}`, []ResponsesContentPart{{Type: "output_text", Text: "answer"}, {Type: "refusal", Refusal: "I cannot help."}}},
		{"reasoning and refusal", `{"role":"assistant","reasoning_content":"private reasoning","refusal":"I cannot help."}`, []ResponsesContentPart{{Type: "refusal", Refusal: "I cannot help."}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var chat ChatCompletionsResponse
			require.NoError(t, json.Unmarshal([]byte(`{"choices":[{"message":`+tt.message+`,"finish_reason":"stop"}]}`), &chat))
			out := ChatCompletionsResponseToResponses(&chat, "model", nil, nil, false, nil)
			require.Equal(t, "completed", out.Status)
			var messages []ResponsesOutput
			for _, item := range out.Output {
				if item.Type == "message" {
					messages = append(messages, item)
				}
			}
			require.Len(t, messages, 1)
			require.Equal(t, tt.want, messages[0].Content)
			wire, err := json.Marshal(out)
			require.NoError(t, err)
			var decoded struct {
				Output []struct {
					Content []map[string]any `json:"content"`
				} `json:"output"`
			}
			require.NoError(t, json.Unmarshal(wire, &decoded))
			var refusals []any
			for _, item := range decoded.Output {
				for _, part := range item.Content {
					if part["type"] == "refusal" {
						refusals = append(refusals, part)
					}
				}
			}
			require.Equal(t, []any{map[string]any{"type": "refusal", "refusal": "I cannot help."}}, refusals)
		})
	}
}

func TestChatResponsesContentFilterFinishReason(t *testing.T) {
	for _, tt := range []struct {
		name       string
		message    string
		delta      string
		wantText   string
		wantRefuse bool
	}{
		{"reasoning only", `{"role":"assistant","reasoning_content":"private reasoning"}`, `{"reasoning_content":"private reasoning"}`, "", false},
		{"partial text", `{"role":"assistant","content":"partial"}`, `{"content":"partial"}`, "partial", false},
		{"refusal", `{"role":"assistant","refusal":"I cannot help."}`, `{"refusal":"I cannot help."}`, "", true},
	} {
		for _, mode := range []string{"buffered", "stream"} {
			t.Run(tt.name+"/"+mode, func(t *testing.T) {
				var out *ResponsesResponse
				const usage = `{"prompt_tokens":7,"completion_tokens":3,"total_tokens":10}`
				if mode == "buffered" {
					var chat ChatCompletionsResponse
					require.NoError(t, json.Unmarshal([]byte(`{"choices":[{"message":`+tt.message+`,"finish_reason":"content_filter"}],"usage":`+usage+`}`), &chat))
					out = ChatCompletionsResponseToResponses(&chat, "model", nil, nil, false, nil)
				} else {
					events := collectStreamEvents(t, []string{
						`{"choices":[{"delta":` + tt.delta + `,"finish_reason":"content_filter"}],"usage":` + usage + `}`,
					})
					terminalCount := 0
					for _, event := range events {
						if event.Type == "response.output_text.delta" {
							require.Equal(t, tt.wantText, event.Delta)
						}
						if event.Type == "response.incomplete" {
							terminalCount++
							out = event.Response
							wire := marshalEvent(t, event)
							require.Contains(t, wire, "response")
						}
						require.NotEqual(t, "response.completed", event.Type)
					}
					require.Equal(t, 1, terminalCount)
				}
				require.NotNil(t, out)
				require.Equal(t, "incomplete", out.Status)
				require.Equal(t, &ResponsesIncompleteDetails{Reason: "content_filter"}, out.IncompleteDetails)
				require.NotNil(t, out.Usage)
				require.Equal(t, 7, out.Usage.InputTokens)
				require.Equal(t, 3, out.Usage.OutputTokens)
				var text, refusal string
				for _, item := range out.Output {
					if item.Type == "message" {
						for _, part := range item.Content {
							text += part.Text
							refusal += part.Refusal
						}
					}
				}
				require.Equal(t, tt.wantText, text)
				require.Equal(t, tt.wantRefuse, refusal != "")
			})
		}
	}
}
