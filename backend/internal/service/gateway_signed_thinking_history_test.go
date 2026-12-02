//go:build unit

package service

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestFilterThinkingBlocks_MixedSignedHistory(t *testing.T) {
	for _, model := range []string{"claude-opus-5", "claude-opus-5-5"} {
		for _, setting := range []string{"", `,"thinking":{"type":"disabled"}`, `,"thinking":{"type":"adaptive"}`} {
			t.Run(model+setting, func(t *testing.T) {
				body := []byte(`{"messages":[{"role":"assistant","content":[{"type":"thinking","thinking":"signed history","signature":"historical-signature"},{"type":"thinking","thinking":"unsigned history"},{"type":"text","text":"answer"}]}]` + setting + `}`)
				out := FilterThinkingBlocks(body, model)
				require.True(t, gjson.ValidBytes(out))
				content := gjson.GetBytes(out, "messages.0.content").Array()
				require.Len(t, content, 2)
				require.Equal(t, "historical-signature", content[0].Get("signature").String())
				require.Equal(t, "answer", content[1].Get("text").String())
			})
		}
	}
}

func TestFilterThinkingBlocks_Claude55RedactedAndEmptyHistory(t *testing.T) {
	body := []byte(`{"messages":[{"role":"assistant","content":[{"type":"redacted_thinking","data":"opaque-history"},{"type":"thinking","thinking":"unsigned"}]},{"role":"assistant","content":[{"type":"thinking","thinking":"unsigned"}]}]}`)
	out := FilterThinkingBlocks(body, "claude-opus-5-5")
	require.True(t, gjson.ValidBytes(out))
	require.Equal(t, "opaque-history", gjson.GetBytes(out, "messages.0.content.0.data").String())
	require.Equal(t, int64(1), gjson.GetBytes(out, "messages.0.content.#").Int())
	require.Equal(t, "(assistant content removed)", gjson.GetBytes(out, "messages.1.content.0.text").String())
}

func TestFilterThinkingBlocks_RedactedHistoryAcrossModels(t *testing.T) {
	for _, model := range []string{"claude-sonnet-4-5", "claude-opus-5", "claude-opus-5-5"} {
		for _, setting := range []string{"", `,"thinking":{"type":"disabled"}`, `,"thinking":{"type":"adaptive"}`} {
			body := []byte(`{"messages":[{"role":"assistant","content":[{"type":"redacted_thinking","data":"encrypted-history"},{"type":"thinking","thinking":"signed","signature":"foreign-signature"},{"type":"text","text":"answer"}]}]` + setting + `}`)
			require.Equal(t, body, FilterThinkingBlocks(body, model), "valid history must preserve its prefix for %s", model)
		}
		for _, invalid := range []string{
			`{"type":"redacted_thinking"}`, `{"type":"redacted_thinking","data":""}`,
			`{"type":"redacted_thinking","data":42,"signature":"foreign-signature"}`,
		} {
			body := []byte(`{"messages":[{"role":"assistant","content":[` + invalid + `,{"type":"text","text":"answer"}]}]}`)
			out := FilterThinkingBlocks(body, model)
			require.NotContains(t, string(out), "redacted_thinking")
			require.Equal(t, "answer", gjson.GetBytes(out, "messages.0.content.0.text").String())
		}
		body := []byte(`{"messages":[{"role":"user","content":[{"type":"redacted_thinking","data":"encrypted-history"},{"type":"text","text":"question"}]}]}`)
		require.NotContains(t, string(FilterThinkingBlocks(body, model)), "redacted_thinking")
	}
}
