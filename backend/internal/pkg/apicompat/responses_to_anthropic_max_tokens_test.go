package apicompat

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResponsesToAnthropicModelDefaultWithMappedTarget(t *testing.T) {
	for _, tc := range []struct {
		model, target string
		want          int
	}{
		{"alias", "MiniMax-M4", 131072},
		{"MiniMax-M4", "ep-20261205-abc", 131072},
		{"kimi-k3", "123456", 131072},
		{"kimi-k3", "39d962bb-038d-4cd8-9ccf-7b774fe2f393", 131072},
		{"kimi-k3", "gemini-3-flash-preview", 8192},
		{"MiniMax-M4", "claude-opus-4-6", 8192},
		{"MiniMax-M4", "MiniMax-M1", 8192},
		{"kimi-k2.7-code", "", 32768},
	} {
		t.Run(tc.model+"/"+tc.target, func(t *testing.T) {
			req := &ResponsesRequest{Model: tc.model, Input: json.RawMessage(`"hi"`)}
			opts := &ResponsesToAnthropicOptions{TargetModel: tc.target}
			out, err := ResponsesToAnthropicRequestWithOptions(req, opts)
			require.NoError(t, err)
			require.Equal(t, tc.want, out.MaxTokens)
			require.Equal(t, tc.model, out.Model, "mapping remains the caller's responsibility")
			limit := 2048
			req.MaxOutputTokens = &limit
			out, err = ResponsesToAnthropicRequestWithOptions(req, opts)
			require.NoError(t, err)
			require.Equal(t, limit, out.MaxTokens)
		})
	}
}

func TestResponsesToAnthropicModelDefaultThinkingHeadroom(t *testing.T) {
	for _, tc := range []struct {
		model               string
		wantMax, wantBudget int
	}{
		{"kimi-k2.7-code", 32768, 28672},
		{"MiniMax-M4", 131072, 32768},
		{"claude-opus-4-6", 33768, 32768},
	} {
		t.Run(tc.model, func(t *testing.T) {
			req := &ResponsesRequest{Model: "alias", Input: json.RawMessage(`"hi"`), Reasoning: &ResponsesReasoning{Effort: "xhigh"}}
			opts := &ResponsesToAnthropicOptions{TargetModel: tc.model}
			out, err := ResponsesToAnthropicRequestWithOptions(req, opts)
			require.NoError(t, err)
			require.Equal(t, tc.wantMax, out.MaxTokens)
			require.Equal(t, tc.wantBudget, out.Thinking.BudgetTokens)
			limit := 8192
			req.MaxOutputTokens = &limit
			_, err = ResponsesToAnthropicRequestWithOptions(req, opts)
			require.ErrorIs(t, err, ErrThinkingBudgetExceedsOutputLimit)
		})
	}
	// TargetModel must also drive adaptive Claude conversion for opaque client aliases.
	out, err := ResponsesToAnthropicRequestWithOptions(&ResponsesRequest{Model: "alias", Input: json.RawMessage(`"hi"`)}, &ResponsesToAnthropicOptions{TargetModel: "claude-opus-5-5"})
	require.NoError(t, err)
	require.Equal(t, "adaptive", out.Thinking.Type)
}

func TestDefaultAnthropicMaxTokens_MiniMaxAndKimi(t *testing.T) {
	t.Parallel()

	cases := []struct {
		model string
		want  int
	}{
		// MiniMax 1M-context flagship text models → 131072
		{model: "MiniMax-M4", want: 131072},
		{model: "minimax-m4", want: 131072},
		{model: "MiniMax-M4-highspeed", want: 131072},
		{model: "MiniMaxAI/MiniMax-M4", want: 131072},
		{model: "MiniMax-M3", want: 131072},
		{model: "MiniMax-M3.1-Flash", want: 131072},
		{model: "MiniMaxAI/MiniMax-M3", want: 131072},
		{model: "MiniMax-M5", want: 131072},

		// MiniMax M2 series (200K context, M2.5 cap 131000) → 65536
		{model: "MiniMax-M2.7", want: 65536},
		{model: "MiniMax-M2.7-highspeed", want: 65536},
		{model: "MiniMaxAI/MiniMax-M2.5", want: 65536},

		// MiniMax legacy M1, audio, and video models stay on fallback
		{model: "MiniMax-M1", want: 8192},
		{model: "MiniMax-M1-40k", want: 8192},
		{model: "minimax-music-01", want: 8192},
		{model: "MiniMax-H3", want: 8192},
		{model: "minimax-hailuo-02", want: 8192},

		// Kimi 1M-context flagships → 131072
		{model: "k3", want: 131072},
		{model: "kimi-k3", want: 131072},
		{model: "Kimi-K3", want: 131072},
		{model: "kimi-k3-1", want: 131072},
		{model: "kimi-k3.1-pro", want: 131072},
		{model: "kimi-k3.1-pro-highspeed", want: 131072},
		{model: "k3.1-pro-highspeed", want: 131072},
		{model: "[量]kimi-k3.1-pro", want: 131072},
		{model: "moonshotai/Kimi-K3", want: 131072},
		{model: "kimi-k2.8", want: 131072},
		{model: "kimi-k2.8-preview", want: 131072},
		{model: "kimi-k2.9", want: 131072},
		{model: "kimi-k2.9-turbo", want: 131072},
		{model: "kimi-k4", want: 131072},
		{model: "kimi-k5-pro", want: 131072},

		// Kimi K2 / 256K-context coding series → 32768
		{model: "k3-256k", want: 32768},
		{model: "kimi-k3-256k", want: 32768},
		{model: "kimi-k2", want: 32768},
		{model: "kimi-k2.5", want: 32768},
		{model: "moonshotai/Kimi-K2.5", want: 32768},
		{model: "kimi-k2.6", want: 32768},
		{model: "kimi-k2.7-code", want: 32768},
		{model: "kimi-k2.7-code-highspeed", want: 32768},
		{model: "kimi-for-coding", want: 32768},
		{model: "kimi-thinking-preview", want: 32768},
		{model: "kimi-latest", want: 32768},

		// Legacy/unknown kimi-* (non-flagship), moonshot-v1-*, and non-Kimi/MiniMax models remain on 8192
		{model: "kimi-k1", want: 8192},
		{model: "kimi-k1.5", want: 8192},
		{model: "kimi-vl-a3b-thinking", want: 8192},
		{model: "kimi-audio-7b", want: 8192},
		{model: "kimi-unknown", want: 8192},
		{model: "moonshot-v1-8k", want: 8192},
		{model: "moonshot-v1-128k", want: 8192},
		{model: "claude-sonnet-4-5", want: 8192},
		{model: "gpt-5.4", want: 8192},
		{model: "deepseek-v4-pro", want: 8192},
		{model: "", want: 8192},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.model, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, DefaultAnthropicMaxTokens(tc.model))
		})
	}
}
