package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
)

var codexSelectedPageName = regexp.MustCompile(`^codex_apps_selected_page_part_([1-9][0-9]*)_of_([1-9][0-9]*)$`)
var codexWritingBlockEditsName = regexp.MustCompile(`^codex_apps_writing_block_edits_part_([1-9][0-9]*)_of_([1-9][0-9]*)$`)

// Desktop and IDE inject external context as standalone outputs, without a model
// tool call. Keep it as untrusted user text, including on history replay and
// mixed bootstrap turns; real tools and unknown outputs retain normal validation.
func normalizeCodexUntrustedContext(body []byte) ([]byte, bool) {
	if !codexUntrustedInputLooksRelevant(body) || !hasUniqueJSONMembers(body) {
		return body, false
	}
	var request map[string]json.RawMessage
	if json.Unmarshal(body, &request) != nil {
		return body, false
	}
	var input []json.RawMessage
	if json.Unmarshal(request["input"], &input) != nil {
		return body, false
	}
	changed := false
	for i, raw := range input {
		var item map[string]json.RawMessage
		if json.Unmarshal(raw, &item) != nil {
			continue
		}
		readString := func(key string) string {
			var value string
			_ = json.Unmarshal(item[key], &value)
			return value
		}
		if readString("type") != "function_call_output" || readString("namespace") != "agent" {
			continue
		}
		if callID, exists := item["call_id"]; exists {
			var value string
			if bytes.Equal(bytes.TrimSpace(callID), []byte("null")) || json.Unmarshal(callID, &value) != nil || strings.TrimSpace(value) != "" {
				continue
			}
		}
		name := readString("name")
		var output *string
		if json.Unmarshal(item["output"], &output) != nil || output == nil || !validCodexUntrustedContext(name, *output) {
			continue
		}
		text := "<external_" + name + ">" + *output + "</external_" + name + ">"
		if name == "codex_apps_open_page" || strings.HasPrefix(name, "codex_apps_selected_page_part_") {
			text = "<external_" + name + ">\n" + *output + "\n</external_" + name + ">"
		}
		message := map[string]any{
			"type": "message",
			"role": "user",
			"content": []map[string]string{{
				"type": "input_text",
				"text": text,
			}},
		}
		encoded, err := json.Marshal(message)
		if err != nil {
			return body, false
		}
		input[i] = encoded
		changed = true
	}
	if !changed {
		return body, false
	}
	encodedInput, err := json.Marshal(input)
	if err != nil {
		return body, false
	}
	request["input"] = encodedInput
	encoded, err := json.Marshal(request)
	if err != nil {
		return body, false
	}
	return encoded, true
}

func codexUntrustedInputLooksRelevant(body []byte) bool {
	input := gjson.GetBytes(body, "input")
	if !input.IsArray() {
		return false
	}
	found := false
	input.ForEach(func(_, item gjson.Result) bool {
		if item.Get("type").String() != "function_call_output" || item.Get("namespace").String() != "agent" {
			return true
		}
		name := item.Get("name").String()
		found = name == "codex_apps_open_page" || strings.HasPrefix(name, "codex_apps_selected_page_part_") || isCodexTextContextName(name)
		switch name {
		case "untrusted_content", "proposed_plan":
			found = true
		}
		return !found
	})
	return found
}

func validCodexUntrustedContext(name, output string) bool {
	if isCodexTextContextName(name) {
		return strings.TrimSpace(output) != ""
	}
	switch name {
	case "untrusted_content":
		return true
	case "proposed_plan":
		// Codex splits approved plans by byte length, so chunks can be whitespace.
		return output != ""
	default:
		return validCodexPageContext(name, output)
	}
}

// Keep the formal-release allowlist explicit. Unknown agent outputs and real
// tool results retain the existing call-context validation.
func isCodexTextContextName(name string) bool {
	switch name {
	case "browser_info", "goal_objective", "untrusted_context", "ide_context",
		"browser_tabs", "codex_git_state", "latex_document", "selected_capabilities",
		"codex_code_review_current_pull_request", "codex_code_review_merge_conflict",
		"codex_apps_page_task_chat_reference", "codex_apps_artifact_outline",
		"codex_apps_artifact_platform", "codex_apps_writing_block_edits":
		return true
	}
	parts := codexWritingBlockEditsName.FindStringSubmatch(name)
	if len(parts) != 3 {
		return false
	}
	part, err := strconv.Atoi(parts[1])
	if err != nil {
		return false
	}
	total, err := strconv.Atoi(parts[2])
	return err == nil && part <= total
}

func validCodexPageContext(name, output string) bool {
	if name == "codex_apps_open_page" {
		return validCodexPageSnapshot(output)
	}
	parts := codexSelectedPageName.FindStringSubmatch(name)
	if len(parts) != 3 {
		return false
	}
	part, err := strconv.Atoi(parts[1])
	if err != nil {
		return false
	}
	total, err := strconv.Atoi(parts[2])
	if err != nil || part > total {
		return false
	}
	header, snapshot, ok := strings.Cut(output, "\n")
	if !ok || strings.TrimSuffix(header, "\r") != fmt.Sprintf("Companion Page snapshot part %d of %d:", part, total) || strings.TrimSpace(snapshot) == "" {
		return false
	}
	// A multi-part snapshot may split inside a JSON string; preserve each chunk verbatim.
	return total > 1 || validCodexPageSnapshot(snapshot)
}

func validCodexPageSnapshot(text string) bool {
	if !hasUniqueJSONMembers([]byte(text)) {
		return false
	}
	var snapshot map[string]json.RawMessage
	if json.Unmarshal([]byte(text), &snapshot) != nil {
		return false
	}
	id, exists := snapshot["page_id"]
	if !exists {
		return false
	}
	if bytes.Equal(bytes.TrimSpace(id), []byte("null")) {
		return true
	}
	var value string
	return json.Unmarshal(id, &value) == nil && strings.TrimSpace(value) != ""
}
