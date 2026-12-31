//go:build unit && billing_audit_deferred

package service

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGeminiStreamReadError_PreservesObservedUsage(t *testing.T) {
	for _, protocol := range []string{"native", "messages", "chat"} {
		for _, tc := range []struct {
			name  string
			chunk string
			want  *ClaudeUsage
		}{
			{"midstream usage", geminiAbortUsageChunk, &ClaudeUsage{InputTokens: 10, OutputTokens: 2}},
			{"finished usage", geminiAbortFinalChunk, &ClaudeUsage{InputTokens: 10, OutputTokens: 5}},
			{"cache only", "data: {\"usageMetadata\":{\"promptTokenCount\":900,\"cachedContentTokenCount\":900}}\n\n", &ClaudeUsage{CacheReadInputTokens: 900}},
			{"no observed usage", geminiAbortTextChunk, nil},
			{"zero usage", "data: {\"usageMetadata\":{}}\n\n", nil},
			{"truncated trailing usage", geminiAbortUsageChunk + `data: {"usageMetadata":{"promptTokenCount":999}}`, &ClaudeUsage{InputTokens: 10, OutputTokens: 2}},
		} {
			t.Run(protocol+"/"+tc.name, func(t *testing.T) {
				path := "/v1/messages"
				reqBody := []byte(`{"model":"gemini-3-flash-preview","max_tokens":16,"stream":true,"messages":[{"role":"user","content":"hi"}]}`)
				if protocol == "native" {
					path = "/v1beta/models/gemini-3-flash-preview:streamGenerateContent"
					reqBody = []byte(`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`)
				} else if protocol == "chat" {
					path = "/v1/chat/completions"
				}
				svc, c, _ := newGeminiAbortingStreamService(t, path, reqBody, tc.chunk, false)
				var result *ForwardResult
				var err error
				switch protocol {
				case "native":
					result, err = svc.ForwardNative(context.Background(), c, geminiVertexAPIKeyTestAccount(""), "gemini-3-flash-preview", "streamGenerateContent", true, reqBody)
				case "messages":
					result, err = svc.Forward(context.Background(), c, geminiVertexAPIKeyTestAccount(""), reqBody)
				case "chat":
					result, err = svc.ForwardAsChatCompletions(context.Background(), c, geminiVertexAPIKeyTestAccount(""), reqBody)
				}
				require.ErrorIs(t, err, io.ErrUnexpectedEOF)
				var failover *UpstreamFailoverError
				require.False(t, errors.As(err, &failover), "committed upstream read errors must not trigger replay")
				if tc.want == nil {
					require.Nil(t, result)
					return
				}
				require.True(t, c.Writer.Written())
				require.NotNil(t, result, "already reported upstream usage must reach the handler with the original error")
				require.Equal(t, *tc.want, result.Usage)
				require.False(t, result.ClientDisconnect, "a live client must not be classified as disconnected")
				require.True(t, result.Stream)
			})
		}
	}
}
