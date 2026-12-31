//go:build unit

package service

import (
	"encoding/json"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"testing"
)

func TestGPT63PersistentReasoningWirePolicy(t *testing.T) {
	const target = "gpt-6.3-astra"
	for _, tc := range []struct{ name, body, path string }{
		{"disabled", `{"reasoning":{"effort":"disabled"}}`, "reasoning.effort"},
		{"scalar", `{"reasoning":{"effort":"persistent"}}`, "reasoning.effort"},
		{"flat", `{"reasoning_effort":"disabled"}`, "reasoning_effort"},
		{"object", `{"reasoning":{"experimental":{"persistent":{}}}}`, "reasoning.effort"},
		{"boolean", `{"reasoning":{"experimental":{"persistent":true}}}`, "reasoning.effort"},
		{"configuration", `{"input":[{"type":"configuration_update","reasoning":{"effort":"disabled"}},{"type":"configuration_update","reasoning":{"effort":"unknown"}}]}`, "input.0.reasoning.effort"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := []byte(tc.body)
			var obj map[string]any
			require.NoError(t, json.Unmarshal(raw, &obj))
			for _, v := range []*string{CanonicalRequestedReasoningEffort(raw, target), CanonicalRequestedReasoningEffortFromReqBody(obj, target), extractOpenAIReasoningEffortFromBody(raw, target), extractOpenAIReasoningEffort(obj, target)} {
				require.NotNil(t, v)
				require.Equal(t, ReasoningEffortPersistent, *v)
			}
			for _, hooks := range []*OpenAIWSIngressHooks{nil, {}} {
				kept, err := applyOpenAIWSReasoningEffortPolicyForModels(raw, hooks, "my-alias", target)
				require.NoError(t, err)
				require.Equal(t, raw, kept)
			}
			hooks := &OpenAIWSIngressHooks{MaxReasoningEffort: "high"}
			got, err := applyOpenAIWSReasoningEffortPolicyForModels(raw, hooks, "my-alias", target)
			require.NoError(t, err)
			require.Equal(t, "high", gjson.GetBytes(got, tc.path).String())
			require.False(t, gjson.GetBytes(got, "reasoning.experimental.persistent").Exists())
			hooks.MaxReasoningEffortOverLimit = ReasoningEffortOverLimitDeny
			_, err = applyOpenAIWSReasoningEffortPolicyForModels(raw, hooks, "my-alias", target)
			require.True(t, IsReasoningEffortPolicyDenied(err))
			other, err := applyOpenAIWSReasoningEffortPolicyForModels(raw, hooks, "my-alias", "gpt-6.2-sol")
			require.NoError(t, err)
			require.Equal(t, raw, other)
			require.Equal(t, tc.body, string(raw))
		})
	}
}

func TestGPT63PersistentReasoningPolicyAliasAndHistory(t *testing.T) {
	mappings, err := NormalizeReasoningEffortMappings(PlatformOpenAI, []ReasoningEffortMapping{{Model: "my-alias", From: "persistent", To: "deny"}})
	require.NoError(t, err)
	hooks := &OpenAIWSIngressHooks{ReasoningEffortMappings: mappings}
	for _, frame := range []string{
		`{"type":"response.create","model":"my-alias","reasoning":{"effort":"disabled"}}`,
		`{"type":"response.create","input":[],"reasoning":{"experimental":{"persistent":{}}}}`,
	} {
		_, err := applyOpenAIWSReasoningEffortPolicyForModels([]byte(frame), hooks, "my-alias", "gpt-6.3-astra-2026-12-01")
		require.True(t, IsReasoningEffortPolicyDenied(err))
		kept, err := applyOpenAIWSReasoningEffortPolicyForModels([]byte(frame), hooks, "other-alias", "gpt-6.3-astra")
		require.NoError(t, err)
		require.Equal(t, frame, string(kept))
	}
	body := []byte(`{"model":"gpt-6.3-astra","input":[{"type":"configuration_update","reasoning":{"effort":"disabled"}},{"type":"configuration_update","reasoning":{"effort":"low"}}]}`)
	got, changed, err := ApplyOpenAIReasoningEffortPolicy(body, "low", nil, "deny")
	require.NoError(t, err)
	require.False(t, changed)
	require.Equal(t, body, got)
	body = []byte(`{"model":"gpt-6.3-astra","reasoning":{"experimental":{"persistent":false},"effort":"max"}}`)
	got, _, err = ApplyOpenAIReasoningEffortPolicy(body, "high", nil, "downgrade")
	require.NoError(t, err)
	require.Equal(t, "high", gjson.GetBytes(got, "reasoning.effort").String())
	require.Equal(t, "false", gjson.GetBytes(got, "reasoning.experimental.persistent").Raw)
}

func TestGPT63PersistentHTTPPolicyUsesSelectedAliasOnce(t *testing.T) {
	body := []byte(`{"model":"channel-alias","reasoning":{"experimental":{"persistent":true,"keep":7}}}`)
	account := &Account{Type: AccountTypeAPIKey, Platform: PlatformOpenAI, Credentials: map[string]any{"model_mapping": map[string]any{"channel-alias": "gpt-6.3-astra"}}}
	require.True(t, HasOpenAIPersistentEffort(body))
	mappings := []ReasoningEffortMapping{{Model: "public", From: "persistent", To: "high"}, {From: "high", To: "deny"}}
	got, requested, err := ApplyOpenAIEffortForAccount(body, account, "public", false, "", mappings, "")
	require.NoError(t, err)
	require.NotNil(t, requested)
	require.Equal(t, "persistent", *requested)
	require.Equal(t, "high", gjson.GetBytes(got, "reasoning.effort").String())
	require.Equal(t, int64(7), gjson.GetBytes(got, "reasoning.experimental.keep").Int())
	require.True(t, gjson.GetBytes(body, "reasoning.experimental.persistent").Bool())
	other := &Account{Type: AccountTypeAPIKey, Platform: PlatformOpenAI, Credentials: map[string]any{"model_mapping": map[string]any{"channel-alias": "gpt-6.2-sol"}}}
	got, requested, err = ApplyOpenAIEffortForAccount(body, other, "public", false, "high", nil, "deny")
	require.NoError(t, err)
	require.Nil(t, requested)
	require.Equal(t, body, got)
}
