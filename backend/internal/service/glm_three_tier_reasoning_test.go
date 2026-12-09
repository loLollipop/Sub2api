package service

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGLMThreeTierReasoningPreservesClientLimits(t *testing.T) {
	for _, model := range []string{"glm-5.3", "glm-5.3-flash", "glm-5.3-flashx", "glm-5.3-preview", "glm-5.4", "glm-5.4-preview", "z-ai/glm-5.4", " ZHIPUAI/GLM-5.3-FLASH "} {
		t.Run(model, func(t *testing.T) {
			for _, input := range []string{`{"reasoning_effort":"low","max_tokens":123}`, `{"reasoning":{"effort":"low"},"max_completion_tokens":456}`} {
				got, changed := NormalizeGLMOpenAIReasoningEffort([]byte(input), model)
				require.False(t, changed)
				require.Equal(t, input, string(got))
			}
			got, changed := NormalizeGLM53AnthropicThinking([]byte(`{"thinking":{"type":"disabled","budget_tokens":1024},"max_tokens":4096}`), model)
			require.True(t, changed)
			require.Equal(t, "enabled", gjson.GetBytes(got, "thinking.type").String())
			require.Equal(t, "low", gjson.GetBytes(got, "output_config.effort").String())
			require.Equal(t, int64(1024), gjson.GetBytes(got, "thinking.budget_tokens").Int())
			require.Equal(t, int64(4096), gjson.GetBytes(got, "max_tokens").Int())
			noPreference := []byte(`{"max_tokens":17}`)
			got, changed = NormalizeGLM53AnthropicThinking(noPreference, model)
			require.False(t, changed)
			require.Equal(t, noPreference, got)
		})
	}
	for _, model := range []string{"glm-5.2", "glm-5.30", "glm-5.40", "other/glm-5.4", "gpt-5.4"} {
		input := []byte(`{"thinking":{"type":"disabled"},"max_tokens":13}`)
		got, changed := NormalizeGLM53AnthropicThinking(input, model)
		require.False(t, changed, model)
		require.Equal(t, input, got, model)
	}
}
