package codexcandy

import (
	"strings"
	"testing"
)

func TestAnswerRequiresCompletedAssistantText(t *testing.T) {
	for _, tc := range []struct {
		name, body  string
		chat, valid bool
	}{
		{"completed", `data: {"type":"response.completed","response":{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"21"}]}]}}` + "\n", false, true},
		{"delta_only", `data: {"type":"response.output_text.delta","delta":"21"}` + "\ndata: [DONE]\n", false, false},
		{"incomplete", `data: {"type":"response.incomplete","response":{"status":"incomplete","output":[{"type":"message","content":[{"type":"output_text","text":"21"}]}]}}`, false, false},
		{"mismatched", `data: {"type":"response.completed","response":{"status":"failed"}}`, false, false},
		{"reasoning_only", `{"status":"completed","output":[{"type":"reasoning","content":[{"type":"text","text":"21"}]}]}`, false, false},
		{"tool_only", `{"status":"completed","output":[{"type":"function_call","content":[{"type":"text","text":"21"}]}]}`, false, false},
		{"json", `{"status":"completed","output":[{"type":"message","content":[{"type":"text","text":"21"}]}]}`, false, true},
		{"chat", `data: {"choices":[{"index":0,"delta":{"content":"21"},"finish_reason":"stop"}]}` + "\ndata: [DONE]\n", true, true},
		{"chat_truncated", `data: {"choices":[{"index":0,"delta":{"content":"21"},"finish_reason":"length"}]}`, true, false},
		{"chat_done_only", `data: {"choices":[{"index":0,"delta":{"content":"21"}}]}` + "\ndata: [DONE]\n", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := ReadAnswer(strings.NewReader(tc.body), tc.chat)
			if (err == nil) != tc.valid {
				t.Fatalf("answer=%+v err=%v", out, err)
			}
			if tc.valid && out.Text != "21" {
				t.Fatal(out)
			}
		})
	}
}
