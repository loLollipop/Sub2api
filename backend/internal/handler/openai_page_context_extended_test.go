package handler

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
)

func TestNormalizeCodexExtendedContext(t *testing.T) {
	names := []string{
		"browser_tabs", "codex_git_state", "latex_document", "selected_capabilities",
		"codex_code_review_current_pull_request", "codex_code_review_merge_conflict",
		"codex_apps_page_task_chat_reference", "codex_apps_artifact_outline",
		"codex_apps_artifact_platform", "codex_apps_writing_block_edits",
		"codex_apps_writing_block_edits_part_1_of_2", "codex_apps_writing_block_edits_part_2_of_2",
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			output := "Context: <literal>\n中文 and $characters"
			body := pageContextRequest(t, pageContextItem(name, output))
			got, changed := normalizeCodexUntrustedContext(body)
			require.True(t, changed)
			require.Equal(t, "message", gjson.GetBytes(got, "input.0.type").String())
			require.Equal(t, "user", gjson.GetBytes(got, "input.0.role").String())
			require.Equal(t, "<external_"+name+">"+output+"</external_"+name+">", gjson.GetBytes(got, "input.0.content.0.text").String())
			h := &OpenAIGatewayHandler{}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			require.True(t, h.validateFunctionCallOutputRequest(c, got, zap.NewNop()))
			again, changed := normalizeCodexUntrustedContext(got)
			require.False(t, changed)
			require.Equal(t, got, again)
		})
	}
}

func TestNormalizeCodexExtendedContextKeepsValidation(t *testing.T) {
	for _, name := range []string{
		"unknown_context", "browser_tabs_extra", "codex_git_state<script>",
		"codex_apps_writing_block_edits_part_0_of_2", "codex_apps_writing_block_edits_part_3_of_2",
		"codex_apps_writing_block_edits_part_01_of_2", "codex_apps_writing_block_edits_part_1_of_02",
		"codex_apps_writing_block_edits_part_1_of_2_extra", "codex_apps_writing_block_edits_part_9999999999999999999999_of_9999999999999999999999",
	} {
		t.Run(name, func(t *testing.T) {
			body := pageContextRequest(t, pageContextItem(name, "context"))
			got, changed := normalizeCodexUntrustedContext(body)
			require.False(t, changed)
			require.Equal(t, body, got)
		})
	}
	for _, tc := range []struct {
		name, key string
		value     any
	}{
		{"real call", "call_id", "call_real"}, {"null call id", "call_id", nil},
		{"invalid call id", "call_id", 9}, {"other namespace", "namespace", "other"},
		{"non-string output", "output", map[string]any{"text": "context"}},
		{"null output", "output", nil}, {"empty output", "output", ""},
		{"blank output", "output", " \n\t"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			item := pageContextItem("browser_tabs", "context")
			item[tc.key] = tc.value
			body := pageContextRequest(t, item)
			got, changed := normalizeCodexUntrustedContext(body)
			require.False(t, changed)
			require.Equal(t, body, got)
		})
	}
}

func TestNormalizeCodexExtendedContextPreservesReplayAndNumbers(t *testing.T) {
	body := []byte(`{"model":"gpt-5","previous_response_id":"resp_history","metadata":{"n":9007199254740993},"input":[{"type":"function_call","call_id":"call_real","name":"read","arguments":"{}"},{"type":"function_call_output","call_id":"call_real","output":"ok"},{"type":"function_call_output","namespace":"agent","name":"codex_git_state","output":"changes"}]}`)
	got, changed := normalizeCodexUntrustedContext(body)
	require.True(t, changed)
	require.Equal(t, "9007199254740993", gjson.GetBytes(got, "metadata.n").Raw)
	require.Equal(t, "resp_history", gjson.GetBytes(got, "previous_response_id").String())
	for i := range 2 {
		path := fmt.Sprintf("input.%d", i)
		require.Equal(t, gjson.GetBytes(body, path).Raw, gjson.GetBytes(got, path).Raw)
	}
	var request map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(got, &request))
}

func TestNormalizeCodexExtendedContextEscapesAndDuplicates(t *testing.T) {
	body := []byte(`{"input":[{"type":"function_call_outp\u0075t","namespace":"ag\u0065nt","name":"browser_t\u0061bs","output":"tabs"}]}`)
	got, changed := normalizeCodexUntrustedContext(body)
	require.True(t, changed)
	require.Equal(t, "<external_browser_tabs>tabs</external_browser_tabs>", gjson.GetBytes(got, "input.0.content.0.text").String())
	for _, body := range []string{
		`{"input":[],"input":[{"type":"function_call_output","namespace":"agent","name":"browser_tabs","output":"tabs"}]}`,
		`{"input":[{"type":"function_call_output","namespace":"agent","name":"browser_tabs","name":"unknown","output":"tabs"}]}`,
		`{"input":[{"type":"function_call_output","namespace":"agent","name":"browser_tabs","output":"tabs"}]} trailing`,
	} {
		t.Run(strings.ReplaceAll(body, "\"", ""), func(t *testing.T) {
			got, changed := normalizeCodexUntrustedContext([]byte(body))
			require.False(t, changed)
			require.Equal(t, body, string(got))
		})
	}
}
