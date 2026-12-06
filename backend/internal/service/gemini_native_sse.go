package service

import (
	"bytes"
	"strings"

	"github.com/tidwall/gjson"
)

// geminiNativeSSEKeepaliveFrame is an empty JSON object SSE event used as a
// keepalive ping on Gemini native streaming endpoints. Standard SSE comments
// (":\n\n") crash Google's official Go (google.golang.org/genai), Python
// (google-genai), and legacy JS (@google/generative-ai) SDKs, while bare blank
// lines ("\n\n") break legacy @google/generative-ai's /^data: (.*)\n\n/ parser.
// An empty JSON object ("data: {}\n\n") is accepted cleanly by all four official
// Google SDKs as an empty GenerateContentResponse with no candidates or usage.
const geminiNativeSSEKeepaliveFrame = "data: {}\n\n"

var (
	geminiNativeSSEKeepaliveBytes  = []byte(geminiNativeSSEKeepaliveFrame)
	geminiNativeSSEDataPrefixBytes = []byte("data: ")
	geminiNativeSSEDoubleLFBytes   = []byte("\n\n")
	geminiPromptFeedbackNeedle     = []byte(`"promptFeedback"`)
	geminiBlockReasonNeedle        = []byte(`"blockReason"`)
)

func isGeminiSSEMetadataLine(trimmed string) bool {
	return strings.HasPrefix(trimmed, "id:") || strings.HasPrefix(trimmed, "retry:")
}

// isGeminiEmptyKeepalivePayload reports whether raw is an empty JSON object
// ("{}") used as an SDK-compatible Gemini SSE keepalive frame.
func isGeminiEmptyKeepalivePayload(raw []byte) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) < 2 || trimmed[0] != '{' || trimmed[len(trimmed)-1] != '}' {
		return false
	}
	return len(bytes.TrimSpace(trimmed[1:len(trimmed)-1])) == 0
}

type geminiNativeSSELineKind uint8

const (
	geminiSSELineSkip  geminiNativeSSELineKind = iota // stripped comment, buffered event:error, or suppressed stray blank line
	geminiSSELineEmit                                 // emit out in a single Write (event header, blank terminator, or empty/[DONE] data)
	geminiSSELineData                                 // non-empty, non-[DONE] data payload to observe & emit
	geminiSSELineOther                                // non-SSE fallback line (trimmed in payload; framed bytes in out)
)

// geminiNativeSSEFramer owns the SSE comment/metadata handling, event-block
// framing, error-event state, terminal keepalive suppression, and reusable
// single-Write scratch buffer shared across Gemini native streaming handlers.
type geminiNativeSSEFramer struct {
	appendNewline          bool // true for bufio.Scanner lines (\r?\n stripped); false for raw \n-terminated lines
	translateCommentToPing bool // true when no local keepalive timer runs (translate standalone comments to data: {}\n\n)
	suppressKeepalive      bool // true after terminal finishReason or promptFeedback.blockReason
	eventType              string
	pendingErrorHeader     string
	inEventBlock           bool
	scratch                []byte
}

// MidEvent reports whether an SSE event block or buffered error header is open;
// keepalive timers skip while true so a keepalive frame never splits an event.
func (f *geminiNativeSSEFramer) MidEvent() bool {
	return f.inEventBlock || f.pendingErrorHeader != ""
}

// SuppressKeepalive reports whether terminal Gemini output (finishReason or
// promptFeedback.blockReason) has already been observed, so synthetic keepalive
// frames must no longer be emitted (preserving legacy SDK last-chunk semantics).
func (f *geminiNativeSSEFramer) SuppressKeepalive() bool {
	return f.suppressKeepalive
}

// ObserveTerminal marks the stream as having emitted a terminal finishReason or
// top-level promptFeedback.blockReason chunk so no trailing synthetic data: {}
// is emitted (preserving legacy @google/generative-ai last-chunk semantics).
func (f *geminiNativeSSEFramer) ObserveTerminal(raw []byte, hasFinishReason bool) {
	if f.suppressKeepalive {
		return
	}
	if hasFinishReason {
		f.suppressKeepalive = true
		return
	}
	if bytes.Contains(raw, geminiPromptFeedbackNeedle) && bytes.Contains(raw, geminiBlockReasonNeedle) {
		reason := strings.ToUpper(strings.TrimSpace(gjson.GetBytes(raw, "promptFeedback.blockReason").String()))
		if reason != "" && reason != "BLOCKED_REASON_UNSPECIFIED" {
			f.suppressKeepalive = true
		}
	}
}

// IsErrorEvent reports whether the current event block is a named "error" event.
func (f *geminiNativeSSEFramer) IsErrorEvent() bool {
	return f.eventType == "error" || f.pendingErrorHeader != ""
}

// EventType returns the active SSE event type for the current block ("" if none).
func (f *geminiNativeSSEFramer) EventType() string {
	return f.eventType
}

func (f *geminiNativeSSEFramer) frameRawLine(line string) []byte {
	f.scratch = f.scratch[:0]
	if f.pendingErrorHeader != "" {
		f.scratch = append(f.scratch, f.pendingErrorHeader...)
		f.pendingErrorHeader = ""
	}
	if f.appendNewline {
		f.scratch = append(f.scratch, strings.TrimRight(line, "\r\n")...)
		f.scratch = append(f.scratch, '\n')
		return f.scratch
	}
	// Normalize CRLF ("\r\n") framing terminators to LF ("\n") while preserving
	// payload bytes verbatim so downstream SSE delimiters stay consistent with
	// geminiNativeSSEKeepaliveBytes ("\n\n") — preventing go-genai's scan()
	// ("\n\n" checked before "\r\n\r\n") from concatenating a CRLF data event
	// with a subsequent LF keepalive frame.
	if strings.HasSuffix(line, "\r\n") {
		f.scratch = append(f.scratch, line[:len(line)-2]...)
		f.scratch = append(f.scratch, '\n')
	} else {
		f.scratch = append(f.scratch, line...)
	}
	return f.scratch
}

// Classify parses one upstream SSE line and updates framing state. Every
// returned []byte slice reuses f.scratch for a single downstream Write call.
func (f *geminiNativeSSEFramer) Classify(line string) (kind geminiNativeSSELineKind, payload string, out []byte) {
	trimmed := strings.TrimRight(line, "\r\n")
	if eventType, ok := extractOpenAISSEEventLine(trimmed); ok {
		f.eventType = eventType
		if eventType == "error" {
			if f.appendNewline {
				f.pendingErrorHeader = trimmed + "\n"
			} else if strings.HasSuffix(line, "\r\n") {
				f.pendingErrorHeader = line[:len(line)-2] + "\n"
			} else {
				f.pendingErrorHeader = line
			}
			return geminiSSELineSkip, "", nil
		}
		// Preserve field order: the last event field in this frame wins.
		out = f.frameRawLine(line)
		f.inEventBlock = true
		return geminiSSELineEmit, "", out
	}
	if strings.HasPrefix(trimmed, ":") {
		// Official Google Go (google.golang.org/genai), Python (google-genai), and
		// legacy JS (@google/generative-ai) SDKs crash on SSE comment lines.
		// When no local keepalive timer is active, translate standalone upstream
		// comment heartbeats (outside active events and before terminal output)
		// to SDK-safe "data: {}\n\n" so downstream proxies do not idle-timeout.
		if f.translateCommentToPing && !f.MidEvent() && !f.suppressKeepalive {
			return geminiSSELineEmit, "", geminiNativeSSEKeepaliveBytes
		}
		return geminiSSELineSkip, "", nil
	}
	if isGeminiSSEMetadataLine(trimmed) {
		// Official Google SDKs reject or drop frames prefixed with id:/retry:;
		// strip them without polluting fallback empty-stream detection or active event state.
		return geminiSSELineSkip, "", nil
	}
	if trimmed == "" {
		f.eventType = ""
		if f.pendingErrorHeader != "" || f.inEventBlock {
			out = f.frameRawLine(line)
			f.inEventBlock = false
			return geminiSSELineEmit, "", out
		}
		return geminiSSELineSkip, "", nil
	}
	if strings.HasPrefix(trimmed, "data:") {
		p := strings.TrimSpace(strings.TrimPrefix(trimmed, "data:"))
		if p == "" || p == "[DONE]" {
			out = f.frameRawLine(line)
			f.inEventBlock = true
			return geminiSSELineEmit, "", out
		}
		return geminiSSELineData, p, nil
	}
	out = f.frameRawLine(line)
	f.inEventBlock = true
	return geminiSSELineOther, trimmed, out
}

// FrameDataTerminated builds "<pendingErrorHeader>data: <data>\n\n" into
// f.scratch for a single downstream Write and marks the event block closed.
func (f *geminiNativeSSEFramer) FrameDataTerminated(data []byte) []byte {
	f.scratch = f.scratch[:0]
	if f.pendingErrorHeader != "" {
		f.scratch = append(f.scratch, f.pendingErrorHeader...)
		f.pendingErrorHeader = ""
	}
	f.scratch = append(f.scratch, geminiNativeSSEDataPrefixBytes...)
	f.scratch = append(f.scratch, data...)
	f.scratch = append(f.scratch, geminiNativeSSEDoubleLFBytes...)
	f.inEventBlock = false
	return f.scratch
}

// FrameDataPassthrough builds "<pendingErrorHeader><line>" (plus "\n" when
// appendNewline is set) into f.scratch for a single downstream Write and keeps
// the event block open awaiting its terminating blank line.
func (f *geminiNativeSSEFramer) FrameDataPassthrough(line string) []byte {
	f.inEventBlock = true
	return f.frameRawLine(line)
}

// geminiChunkHasFinishReason examines all candidates without interpreting usage.
func geminiChunkHasFinishReason(raw []byte) bool {
	for _, candidate := range gjson.GetBytes(raw, "candidates").Array() {
		if strings.TrimSpace(candidate.Get("finishReason").String()) != "" {
			return true
		}
	}
	return false
}
