package service

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// Exact replicas of the 4 official Google Gemini SDK SSE stream parsers:
//   1. google.golang.org/genai       (googleapis/go-genai api_client.go)
//   2. google-genai                  (googleapis/python-genai _api_client.py)
//   3. @google/genai                 (googleapis/js-genai src/_api_client.ts)
//   4. @google/generative-ai (legacy)(google-gemini/generative-ai-js stream-reader.ts)
// ---------------------------------------------------------------------------

type parsedGeminiSDKStream struct {
	chunks       []map[string]any
	text         string
	finishReason string
	promptTokens int
	candTokens   int
}

func summarizeGeminiSDKChunks(chunks []map[string]any) parsedGeminiSDKStream {
	out := parsedGeminiSDKStream{chunks: chunks}
	var sb strings.Builder
	for _, chunk := range chunks {
		if cands, ok := chunk["candidates"].([]any); ok && len(cands) > 0 {
			if cand, ok := cands[0].(map[string]any); ok {
				if fr, ok := cand["finishReason"].(string); ok && fr != "" {
					out.finishReason = fr
				}
				if content, ok := cand["content"].(map[string]any); ok {
					if parts, ok := content["parts"].([]any); ok {
						for _, p := range parts {
							if part, ok := p.(map[string]any); ok {
								if thought, _ := part["thought"].(bool); thought {
									continue
								}
								if txt, ok := part["text"].(string); ok {
									_, _ = sb.WriteString(txt)
								}
							}
						}
					}
				}
			}
		}
		if um, ok := chunk["usageMetadata"].(map[string]any); ok {
			if v, ok := um["promptTokenCount"].(float64); ok {
				out.promptTokens = int(v)
			}
			if v, ok := um["candidatesTokenCount"].(float64); ok {
				out.candTokens = int(v)
			}
		}
	}
	out.text = sb.String()
	return out
}

// 1. Replica of googleapis/go-genai api_client.go: scan() + iterateResponseStream().
func goGenAIDropCR(data []byte) []byte {
	if len(data) > 0 && data[len(data)-1] == '\r' {
		return data[0 : len(data)-1]
	}
	return data
}

func goGenAIScan(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}
	if i := bytes.Index(data, []byte("\n\n")); i >= 0 {
		return i + 2, goGenAIDropCR(data[0:i]), nil
	}
	if i := bytes.Index(data, []byte("\r\n\r\n")); i >= 0 {
		return i + 4, goGenAIDropCR(data[0:i]), nil
	}
	if atEOF {
		return len(data), goGenAIDropCR(data), nil
	}
	return 0, nil, nil
}

func parseWithGoGenAISDK(raw string) (parsedGeminiSDKStream, error) {
	scanner := bufio.NewScanner(strings.NewReader(raw))
	scanner.Split(goGenAIScan)
	var chunks []map[string]any
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		prefix, data, _ := bytes.Cut(line, []byte(":"))
		switch string(prefix) {
		case "data":
			respRaw := make(map[string]any)
			if err := json.Unmarshal(data, &respRaw); err != nil {
				return parsedGeminiSDKStream{}, fmt.Errorf("iterateResponseStream: error unmarshalling data %s:%s. error: %w", string(prefix), string(data), err)
			}
			if respRaw["error"] != nil {
				return parsedGeminiSDKStream{}, fmt.Errorf("iterateResponseStream: api error: %v", respRaw["error"])
			}
			chunks = append(chunks, respRaw)
		default:
			var respWithError struct {
				ErrorInfo map[string]any `json:"error,omitempty"`
			}
			if err := json.Unmarshal(line, &respWithError); err != nil || respWithError.ErrorInfo == nil {
				return parsedGeminiSDKStream{}, fmt.Errorf("iterateResponseStream: invalid stream chunk: %s:%s", string(prefix), string(data))
			}
			return parsedGeminiSDKStream{}, fmt.Errorf("iterateResponseStream: api error: %v", respWithError.ErrorInfo)
		}
	}
	if err := scanner.Err(); err != nil {
		return parsedGeminiSDKStream{}, err
	}
	return summarizeGeminiSDKChunks(chunks), nil
}

// 2. Replica of googleapis/python-genai _api_client.py: _SseLineDecoder +
// _RawJsonLineBuffer + _iter_response_stream + _load_json_from_response.
func pythonGenAISplitSSELines(raw string) []string {
	var lines []string
	var cur strings.Builder
	for i := 0; i < len(raw); i++ {
		switch raw[i] {
		case '\r':
			lines = append(lines, cur.String())
			cur.Reset()
			if i+1 < len(raw) && raw[i+1] == '\n' {
				i++
			}
		case '\n':
			lines = append(lines, cur.String())
			cur.Reset()
		default:
			_ = cur.WriteByte(raw[i])
		}
	}
	if cur.Len() > 0 {
		lines = append(lines, cur.String())
	}
	return lines
}

type pythonRawJSONLineBuffer struct {
	lines    []string
	depth    int
	inString bool
	escaped  bool
}

func (b *pythonRawJSONLineBuffer) addLine(line string) (string, bool) {
	for i := 0; i < len(line); i++ {
		c := line[i]
		if b.inString {
			if b.escaped {
				b.escaped = false
			} else if c == '\\' {
				b.escaped = true
			} else if c == '"' {
				b.inString = false
			}
		} else {
			switch c {
			case '"':
				b.inString = true
			case '{':
				b.depth++
			case '}':
				b.depth--
			}
		}
	}
	b.lines = append(b.lines, line)
	if b.depth == 0 {
		return b.flush(), true
	}
	return "", false
}

func (b *pythonRawJSONLineBuffer) flush() string {
	chunk := strings.Join(b.lines, "")
	b.lines = nil
	b.depth = 0
	b.inString = false
	b.escaped = false
	return chunk
}

func parseWithPythonGenAISDK(raw string) (parsedGeminiSDKStream, error) {
	var rawBuf pythonRawJSONLineBuffer
	var dataBuf []string
	var rawChunks []string

	for _, line := range pythonGenAISplitSSELines(raw) {
		if line == "" {
			if len(dataBuf) > 0 {
				rawChunks = append(rawChunks, strings.Join(dataBuf, "\n"))
				dataBuf = nil
			}
			continue
		}
		if strings.HasPrefix(line, "data: ") {
			dataBuf = append(dataBuf, line[len("data: "):])
			continue
		}
		if chunk, ok := rawBuf.addLine(line); ok {
			rawChunks = append(rawChunks, chunk)
		}
	}
	if rem := rawBuf.flush(); rem != "" {
		rawChunks = append(rawChunks, rem)
	}
	if len(dataBuf) > 0 {
		rawChunks = append(rawChunks, strings.Join(dataBuf, "\n"))
	}

	chunks := make([]map[string]any, 0, len(rawChunks))
	for _, c := range rawChunks {
		var parsed map[string]any
		if err := json.Unmarshal([]byte(c), &parsed); err != nil {
			return parsedGeminiSDKStream{}, fmt.Errorf("UnknownApiResponseError: Failed to parse response as JSON. Raw response: %s", c)
		}
		chunks = append(chunks, parsed)
	}
	return summarizeGeminiSDKChunks(chunks), nil
}

// 3. Replica of googleapis/js-genai src/_api_client.ts: processStreamResponse().
func parseWithJSGenAISDK(raw string) (parsedGeminiSDKStream, error) {
	const dataPrefix = "data:"
	delimiters := []string{"\n\n", "\r\r", "\r\n\r\n"}
	buffer := raw
	var chunks []map[string]any

	for {
		delimIdx := -1
		delimLen := 0
		for _, d := range delimiters {
			idx := strings.Index(buffer, d)
			if idx != -1 && (delimIdx == -1 || idx < delimIdx) {
				delimIdx = idx
				delimLen = len(d)
			}
		}
		if delimIdx == -1 {
			break
		}
		eventString := buffer[:delimIdx]
		buffer = buffer[delimIdx+delimLen:]
		trimmedEvent := strings.TrimSpace(eventString)
		if strings.HasPrefix(trimmedEvent, dataPrefix) {
			processed := strings.TrimSpace(trimmedEvent[len(dataPrefix):])
			var parsed map[string]any
			if err := json.Unmarshal([]byte(processed), &parsed); err != nil {
				return parsedGeminiSDKStream{}, fmt.Errorf("js-genai JSON.parse failed on %q: %w", processed, err)
			}
			chunks = append(chunks, parsed)
		}
	}
	if strings.TrimSpace(buffer) != "" {
		return parsedGeminiSDKStream{}, fmt.Errorf("Incomplete JSON segment at the end: %q", buffer)
	}
	return summarizeGeminiSDKChunks(chunks), nil
}

// 4. Replica of google-gemini/generative-ai-js src/requests/stream-reader.ts:
// responseLineRE = /^data\: (.*)(?:\n\n|\r\r|\r\n\r\n)/ + getResponseStream() + aggregateResponses().
var legacyGeminiResponseLineRE = regexp.MustCompile(`^data: ([^\r\n]*)(?:\n\n|\r\r|\r\n\r\n)`)

func parseWithLegacyGenerativeAISDK(raw string) (parsedGeminiSDKStream, error) {
	currentText := raw
	var chunks []map[string]any
	for {
		loc := legacyGeminiResponseLineRE.FindStringSubmatchIndex(currentText)
		if loc == nil {
			break
		}
		jsonPayload := currentText[loc[2]:loc[3]]
		var parsed map[string]any
		if err := json.Unmarshal([]byte(jsonPayload), &parsed); err != nil {
			return parsedGeminiSDKStream{}, fmt.Errorf("Error parsing JSON response: %q: %w", jsonPayload, err)
		}
		chunks = append(chunks, parsed)
		currentText = currentText[loc[1]:]
	}
	if strings.TrimSpace(currentText) != "" {
		return parsedGeminiSDKStream{}, fmt.Errorf("Failed to parse stream: leftover=%q", currentText)
	}
	return summarizeGeminiSDKChunks(chunks), nil
}

func assertAllFourGoogleSDKsParseCleanly(t *testing.T, wire string, wantText, wantFinish string, wantPrompt, wantCand int) {
	t.Helper()
	parsers := []struct {
		name string
		fn   func(string) (parsedGeminiSDKStream, error)
	}{
		{"go-genai", parseWithGoGenAISDK},
		{"python-genai", parseWithPythonGenAISDK},
		{"js-genai", parseWithJSGenAISDK},
		{"legacy-generative-ai-js", parseWithLegacyGenerativeAISDK},
	}
	for _, p := range parsers {
		got, err := p.fn(wire)
		require.NoErrorf(t, err, "SDK %s failed to parse wire:\n%q", p.name, wire)
		require.Equalf(t, wantText, got.text, "SDK %s text mismatch", p.name)
		require.Equalf(t, wantFinish, got.finishReason, "SDK %s finishReason mismatch", p.name)
		require.Equalf(t, wantPrompt, got.promptTokens, "SDK %s promptTokenCount mismatch", p.name)
		require.Equalf(t, wantCand, got.candTokens, "SDK %s candidatesTokenCount mismatch", p.name)
	}
}

// Positive control: prove our SDK replicas reproduce the exact production bugs
// for comment lines (":\n\n") and bare blank lines ("\n\n"), while accepting
// geminiNativeSSEKeepaliveFrame ("data: {}\n\n").
func TestGeminiSDKParserReplicas_RejectCommentsAndBareBlankLinesAcceptEmptyObject(t *testing.T) {
	const realChunk = `data: {"candidates":[{"content":{"parts":[{"text":"ok"}],"role":"model"},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":5,"candidatesTokenCount":2}}` + "\n\n"

	// SSE comment ":\n\n" crashes Go, Python, and legacy JS SDKs.
	commentStream := ":\n\n" + realChunk
	_, err := parseWithGoGenAISDK(commentStream)
	require.ErrorContains(t, err, "iterateResponseStream: invalid stream chunk: :")
	_, err = parseWithPythonGenAISDK(commentStream)
	require.ErrorContains(t, err, "UnknownApiResponseError")
	_, err = parseWithLegacyGenerativeAISDK(commentStream)
	require.ErrorContains(t, err, "Failed to parse stream")

	// Bare blank line "\n\n" breaks legacy @google/generative-ai because of ^data: anchor.
	blankLineStream := "\n\n" + realChunk
	_, err = parseWithLegacyGenerativeAISDK(blankLineStream)
	require.ErrorContains(t, err, "Failed to parse stream")

	// Empty JSON object "data: {}\n\n" passes ALL 4 official Google SDKs.
	keepaliveStream := geminiNativeSSEKeepaliveFrame + realChunk
	assertAllFourGoogleSDKsParseCleanly(t, keepaliveStream, "ok", "STOP", 5, 2)
}
