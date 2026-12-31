//go:build unit && billing_audit_deferred

package service

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNonStreamingSSEToJSON_UsageUsesStreamAuthority(t *testing.T) {
	tests := []struct {
		name     string
		terminal string
		want     OpenAIUsage
	}{
		{"empty terminal usage", `,"usage":{}`, OpenAIUsage{InputTokens: 1000000, OutputTokens: 100, CacheReadInputTokens: 900000}},
		{"zero terminal usage", `,"usage":{"input_tokens":0,"output_tokens":0,"input_tokens_details":{"cached_tokens":0}}`, OpenAIUsage{InputTokens: 1000000, OutputTokens: 100, CacheReadInputTokens: 900000}},
		{"missing terminal usage", ``, OpenAIUsage{InputTokens: 1000000, OutputTokens: 100, CacheReadInputTokens: 900000}},
		{"nonzero terminal replaces all fields", `,"usage":{"input_tokens":7,"output_tokens":9}`, OpenAIUsage{InputTokens: 7, OutputTokens: 9}},
		{"nonzero terminal includes cache", `,"usage":{"input_tokens":20,"output_tokens":8,"input_tokens_details":{"cached_tokens":12}}`, OpenAIUsage{InputTokens: 20, OutputTokens: 8, CacheReadInputTokens: 12}},
	}
	for _, passthrough := range []bool{false, true} {
		for _, tt := range tests {
			t.Run(fmt.Sprintf("passthrough=%v/%s", passthrough, tt.name), func(t *testing.T) {
				c, rec := newNonStreamingFailoverContext(t)
				svc := newNonStreamingFailoverService()
				body := []byte("event: response.in_progress\ndata: {\"type\":\"response.in_progress\",\"response\":{\"id\":\"resp_usage\",\"usage\":{\"input_tokens\":1000000,\"output_tokens\":100,\"input_tokens_details\":{\"cached_tokens\":900000}}}}\n\n" +
					`event: response.completed` + "\n" + `data: {"type":"response.completed","response":{"id":"resp_usage","model":"model","output":[]` + tt.terminal + "}}\n\n")
				// The same stream parser must govern streaming and buffered paths.
				require.Equal(t, tt.want, *svc.parseSSEUsageFromBody(string(body)))
				var usage *OpenAIUsage
				if passthrough {
					result, err := svc.handlePassthroughSSEToJSON(newNonStreamingSSEResponse(), c, nil, body, "model", "model")
					require.NoError(t, err)
					require.NotNil(t, result)
					usage = result.usage
				} else {
					result, err := svc.handleSSEToJSON(newNonStreamingSSEResponse(), c, nil, body, "model", "model")
					require.NoError(t, err)
					require.NotNil(t, result)
					usage = result.usage
				}
				require.Equal(t, tt.want, *usage)
				require.Contains(t, rec.Body.String(), `"id":"resp_usage"`)
				require.NotContains(t, rec.Body.String(), "data:")
			})
		}
	}
}
