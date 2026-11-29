//go:build unit

package service

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGeminiChatThoughtSignaturesRunAtSharedOutboundBoundary(t *testing.T) {
	body := []byte(`{"model":"gemini-test","messages":[{"role":"assistant","tool_calls":[{"id":"a","type":"function","function":{"name":"f","arguments":"{}"}}]},{"role":"tool","tool_call_id":"a","content":"ok"}]}`)
	upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{}`))}}
	svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
	c := newOpenCodeSessionTestContext(t, "")
	account := &Account{ID: 7, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{
		"base_url": "https://generativelanguage.googleapis.com/v1beta/openai",
	}}
	response, err := svc.sendCCUpstreamRequest(context.Background(), c, account, "https://generativelanguage.googleapis.com/v1beta/openai/chat/completions", body, false, "test-key", "", "")
	require.NoError(t, err)
	defer response.Body.Close()
	require.Len(t, upstream.requests, 1)
	require.Equal(t, geminiDummyThoughtSignature, gjson.GetBytes(upstream.lastBody, "messages.0.tool_calls.0.extra_content.google.thought_signature").String())
	require.Equal(t, "a", gjson.GetBytes(upstream.lastBody, "messages.0.tool_calls.0.id").String())
	require.Equal(t, "a", gjson.GetBytes(upstream.lastBody, "messages.1.tool_call_id").String())
}

func aiStudioOpenAIAccount() *Account {
	return &Account{
		Platform: PlatformOpenAI,
		Type:     AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key":  "sk-test",
			"base_url": "https://generativelanguage.googleapis.com/v1beta/openai/chat/completions",
		},
	}
}

// Codex history comes back through the Responses bridge without Gemini's
// extra_content.google.thought_signature, and AI Studio rejects any replayed
// function call that has none with 400 "Function call is missing a
// thought_signature in functionCall parts".
func TestEnsureGeminiChatThoughtSignatures_FillsMissing(t *testing.T) {
	body := []byte(`{"model":"gemini-4-neon","messages":[` +
		`{"role":"user","content":"run"},` +
		`{"role":"assistant","tool_calls":[` +
		`{"id":"call_a","type":"function","function":{"name":"exec_command","arguments":"{}"}},` +
		`{"id":"call_b","type":"function","function":{"name":"exec_command","arguments":"{}"}}]},` +
		`{"role":"tool","tool_call_id":"call_a","content":"ok"},` +
		`{"role":"tool","tool_call_id":"call_b","content":"ok"}]}`)

	out := ensureGeminiChatThoughtSignatures(aiStudioOpenAIAccount(), body)

	calls := gjson.GetBytes(out, "messages.1.tool_calls")
	require.Len(t, calls.Array(), 2)
	for _, call := range calls.Array() {
		require.Equal(t, geminiDummyThoughtSignature, call.Get("extra_content.google.thought_signature").String())
	}
	require.Equal(t, "call_a", calls.Get("0.id").String())
	require.Equal(t, "call_a", gjson.GetBytes(out, "messages.2.tool_call_id").String())
}

// Unity's LiteLLM carries a signature in the call id, but it was issued by a
// different Google backend: AI Studio rejects it with 400 "Corrupted thought
// signature" (INVALID_THOUGHT_SIGNATURE). Such a call gets the placeholder and
// keeps the id it was answered under.
func TestEnsureGeminiChatThoughtSignatures_IgnoresLiteLLMIDSuffix(t *testing.T) {
	body := []byte(`{"model":"gemini-4-neon","messages":[` +
		`{"role":"assistant","tool_calls":[{"id":"call_a__thought__REALSIG","type":"function","function":{"name":"x","arguments":"{}"}}]},` +
		`{"role":"tool","tool_call_id":"call_a__thought__REALSIG","content":"ok"}]}`)

	out := ensureGeminiChatThoughtSignatures(aiStudioOpenAIAccount(), body)

	require.Equal(t, geminiDummyThoughtSignature, gjson.GetBytes(out, "messages.0.tool_calls.0.extra_content.google.thought_signature").String())
	require.Equal(t, "call_a__thought__REALSIG", gjson.GetBytes(out, "messages.0.tool_calls.0.id").String())
}

func TestEnsureGeminiChatThoughtSignatures_KeepsExistingAndOtherUpstreams(t *testing.T) {
	withSig := []byte(`{"model":"gemini-4-neon","messages":[{"role":"assistant","tool_calls":[{"id":"call_a","type":"function","function":{"name":"x","arguments":"{}"},"extra_content":{"google":{"thought_signature":"REAL"}}}]}]}`)
	require.Equal(t, string(withSig), string(ensureGeminiChatThoughtSignatures(aiStudioOpenAIAccount(), withSig)))

	noCalls := []byte(`{"model":"gemini-4-neon","messages":[{"role":"user","content":"hi"}]}`)
	require.Equal(t, string(noCalls), string(ensureGeminiChatThoughtSignatures(aiStudioOpenAIAccount(), noCalls)))

	other := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{
		"api_key": "sk-test", "base_url": "https://uai-litellm.internal.unity.com:8443",
	}}
	missing := []byte(`{"model":"gemini-4-neon","messages":[{"role":"assistant","tool_calls":[{"id":"call_a","type":"function","function":{"name":"x","arguments":"{}"}}]}]}`)
	require.Equal(t, string(missing), string(ensureGeminiChatThoughtSignatures(other, missing)))
}

func TestEnsureGeminiChatThoughtSignatures_ExactHostAndPreservation(t *testing.T) {
	// Formatting, large integers, escaped text, and unrelated vendor fields must
	// survive adding a signature to a neighboring call.
	body := []byte(`{ "metadata":9007199254740993, "messages":[
		{"role":"assistant","tool_calls":[
			{"id":"a","function":{"name":"f","arguments":"{}"},"extra_content":{"google":{"thought_signature":"REAL","vendor":9007199254740993}}},
			{"id":"b__thought__FOREIGN","function":{"name":"f","arguments":"{}"},"extra_content":{"google":{"vendor":"\u0061"},"other":true}}
		]},
		{"role":"tool","tool_call_id":"b__thought__FOREIGN","content":"ok"},
		{"role":"user","tool_calls":[{"id":"leave-user-data"}]}
	] }`)
	for _, baseURL := range []string{
		"https://generativelanguage.googleapis.com/v1beta/openai",
		"https://GENERATIVELANGUAGE.GOOGLEAPIS.COM:443/v1beta/openai",
	} {
		t.Run(baseURL, func(t *testing.T) {
			account := aiStudioOpenAIAccount()
			account.Credentials["base_url"] = baseURL
			out := ensureGeminiChatThoughtSignatures(account, body)
			require.Equal(t, "REAL", gjson.GetBytes(out, "messages.0.tool_calls.0.extra_content.google.thought_signature").String())
			require.Equal(t, geminiDummyThoughtSignature, gjson.GetBytes(out, "messages.0.tool_calls.1.extra_content.google.thought_signature").String())
			require.Equal(t, gjson.GetBytes(body, "messages.0.tool_calls.0").Raw, gjson.GetBytes(out, "messages.0.tool_calls.0").Raw)
			require.Contains(t, string(out), `"metadata":9007199254740993`)
			require.Contains(t, string(out), `"vendor":"\u0061"`)
			require.Equal(t, "b__thought__FOREIGN", gjson.GetBytes(out, "messages.1.tool_call_id").String())
			require.False(t, gjson.GetBytes(out, "messages.2.tool_calls.0.extra_content").Exists())
			require.Equal(t, out, ensureGeminiChatThoughtSignatures(account, out))
		})
	}
	for _, baseURL := range []string{
		"https://generativelanguage.googleapis.com.evil.example/v1beta/openai",
		"https://relay.example/generativelanguage.googleapis.com",
		"https://generativelanguage.googleapis.com@relay.example/v1beta/openai",
		"https://api.openai.com/v1",
	} {
		t.Run(baseURL, func(t *testing.T) {
			account := aiStudioOpenAIAccount()
			account.Credentials["base_url"] = baseURL
			require.Equal(t, body, ensureGeminiChatThoughtSignatures(account, body))
		})
	}
}
