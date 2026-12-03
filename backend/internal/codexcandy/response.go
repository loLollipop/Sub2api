package codexcandy

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

const maxResponseBytes = 2 << 20

type responseItem struct {
	Type    string `json:"type"`
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
}

type responseBody struct {
	Status string          `json:"status"`
	Error  json.RawMessage `json:"error"`
	Output []responseItem  `json:"output"`
	Usage  struct {
		InputTokens         int64 `json:"input_tokens"`
		OutputTokens        int64 `json:"output_tokens"`
		OutputTokensDetails struct {
			ReasoningTokens int64 `json:"reasoning_tokens"`
		} `json:"output_tokens_details"`
	} `json:"usage"`
}

func (r responseBody) answer() (Answer, error) {
	out := Answer{Usage: Usage{r.Usage.InputTokens, r.Usage.OutputTokens, r.Usage.OutputTokensDetails.ReasoningTokens}}
	if r.Status != "completed" || (len(r.Error) > 0 && string(r.Error) != "null") {
		return out, fmt.Errorf("incomplete model response")
	}
	var text strings.Builder
	for _, item := range r.Output {
		if item.Type != "message" {
			continue
		}
		for _, part := range item.Content {
			if part.Type == "output_text" || part.Type == "text" {
				_, _ = text.WriteString(part.Text)
			}
		}
	}
	out.Text = text.String()
	if strings.TrimSpace(out.Text) == "" {
		return out, fmt.Errorf("model did not answer in text")
	}
	return out, nil
}

// ReadAnswer grades only terminal, completed assistant output, never reasoning,
// partial deltas, a tool call, error text or a bare [DONE] marker.
func ReadAnswer(body io.Reader, chat bool) (Answer, error) {
	raw, err := io.ReadAll(io.LimitReader(body, maxResponseBytes+1))
	if err != nil || len(raw) > maxResponseBytes {
		return Answer{}, fmt.Errorf("interrupted or oversized model response")
	}
	if chat {
		return readChat(raw)
	}
	var final responseBody
	if bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) {
		if json.Unmarshal(raw, &final) != nil {
			return Answer{}, fmt.Errorf("invalid model response")
		}
		return final.answer()
	}
	var items []responseItem
	completed := false
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 4096), maxResponseBytes)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		data, ok := bytes.CutPrefix(line, []byte("data:"))
		if !ok {
			continue
		}
		data = bytes.TrimSpace(data)
		if bytes.Equal(data, []byte("[DONE]")) {
			continue
		}
		var event struct {
			Type     string          `json:"type"`
			Response json.RawMessage `json:"response"`
			Item     responseItem    `json:"item"`
		}
		if json.Unmarshal(data, &event) != nil {
			return Answer{}, fmt.Errorf("invalid model event")
		}
		switch event.Type {
		case "response.output_item.done":
			items = append(items, event.Item)
		case "response.completed", "response.incomplete", "response.failed":
			if len(event.Response) == 0 || event.Response[0] != '{' || json.Unmarshal(event.Response, &final) != nil {
				return Answer{}, fmt.Errorf("invalid completion event")
			}
			status := strings.TrimPrefix(event.Type, "response.")
			if final.Status != "" && final.Status != status {
				return Answer{}, fmt.Errorf("inconsistent completion event")
			}
			final.Status, completed = status, true
		case "error":
			return Answer{}, fmt.Errorf("model returned an error")
		}
	}
	if scanner.Err() != nil || !completed {
		return Answer{}, fmt.Errorf("model stream ended before completion")
	}
	if len(final.Output) == 0 {
		final.Output = items
	}
	return final.answer()
}

func readChat(raw []byte) (Answer, error) {
	type choice struct {
		Index        int     `json:"index"`
		FinishReason *string `json:"finish_reason"`
		Delta        struct {
			Content string `json:"content"`
		} `json:"delta"`
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	type chunk struct {
		Choices []choice        `json:"choices"`
		Error   json.RawMessage `json:"error"`
		Usage   struct {
			PromptTokens            int64 `json:"prompt_tokens"`
			CompletionTokens        int64 `json:"completion_tokens"`
			CompletionTokensDetails struct {
				ReasoningTokens int64 `json:"reasoning_tokens"`
			} `json:"completion_tokens_details"`
		} `json:"usage"`
	}
	var out Answer
	var text strings.Builder
	finished := false
	consume := func(raw []byte, stream bool) error {
		var c chunk
		if json.Unmarshal(raw, &c) != nil || (len(c.Error) > 0 && string(c.Error) != "null") {
			return fmt.Errorf("invalid chat completion")
		}
		if c.Usage.PromptTokens > 0 || c.Usage.CompletionTokens > 0 {
			out.Usage = Usage{c.Usage.PromptTokens, c.Usage.CompletionTokens, c.Usage.CompletionTokensDetails.ReasoningTokens}
		}
		for _, choice := range c.Choices {
			if choice.Index != 0 {
				continue
			}
			if stream {
				_, _ = text.WriteString(choice.Delta.Content)
			} else {
				_, _ = text.WriteString(choice.Message.Content)
			}
			if choice.FinishReason != nil {
				if *choice.FinishReason != "stop" {
					return fmt.Errorf("chat answer did not finish normally")
				}
				finished = true
			}
		}
		return nil
	}
	if bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) {
		if err := consume(raw, false); err != nil {
			return out, err
		}
	} else {
		for _, line := range bytes.Split(raw, []byte("\n")) {
			data, ok := bytes.CutPrefix(bytes.TrimSpace(line), []byte("data:"))
			if !ok || bytes.Equal(bytes.TrimSpace(data), []byte("[DONE]")) {
				continue
			}
			if err := consume(bytes.TrimSpace(data), true); err != nil {
				return out, err
			}
		}
	}
	out.Text = text.String()
	if !finished || strings.TrimSpace(out.Text) == "" {
		return out, fmt.Errorf("chat stream ended without a complete text answer")
	}
	return out, nil
}
