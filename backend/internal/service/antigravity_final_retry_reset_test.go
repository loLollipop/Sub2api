//go:build unit

package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestHandleSmartRetry_FinalResponseSetsModelCooldown(t *testing.T) {
	const model = "claude-sonnet-4-5"
	structured := func(model, reason, delay string) string {
		status := "RESOURCE_EXHAUSTED"
		if reason == "MODEL_CAPACITY_EXHAUSTED" {
			status = "UNAVAILABLE"
		}
		return fmt.Sprintf(`{"error":{"status":%q,"details":[{"@type":"type.googleapis.com/google.rpc.ErrorInfo","metadata":{"model":%q},"reason":%q},{"@type":"type.googleapis.com/google.rpc.RetryInfo","retryDelay":%q}]}}`, status, model, reason, delay)
	}
	for _, tt := range []struct {
		name  string
		final string
		want  time.Duration
	}{
		{"updated short reset", structured(model, "RATE_LIMIT_EXCEEDED", "4s"), 4 * time.Second},
		{"updated long reset", structured(model, "RATE_LIMIT_EXCEEDED", "30s"), 30 * time.Second},
		{"unrelated model", structured("claude-opus-4-6-thinking", "RATE_LIMIT_EXCEEDED", "4s"), antigravitySmartRetryMinWait},
		{"capacity response", structured(model, "MODEL_CAPACITY_EXHAUSTED", "30s"), antigravitySmartRetryMinWait},
		{"unstructured response", `{"error":{"message":"rate limited"}}`, antigravitySmartRetryMinWait},
	} {
		t.Run(tt.name, func(t *testing.T) {
			initial := structured(model, "RATE_LIMIT_EXCEEDED", "0.1s")
			upstream := &mockSmartRetryUpstream{
				responses: []*http.Response{{StatusCode: http.StatusTooManyRequests, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(tt.final))}},
				errors:    []error{nil},
			}
			repo := &stubAntigravityAccountRepo{}
			cache := &stubSmartRetryCache{}
			account := &Account{ID: 42, Platform: PlatformAntigravity, Type: AccountTypeOAuth}
			params := antigravityRetryLoopParams{
				ctx: context.Background(), account: account, accessToken: "test-token", action: "generateContent",
				body: []byte(`{"model":"claude-sonnet-4-5"}`), httpUpstream: upstream, accountRepo: repo,
				groupID: 7, sessionHash: "sticky-session", isStickySession: true,
				handleError: func(context.Context, string, *Account, int, http.Header, []byte, string, int64, string, bool) *handleModelRateLimitResult {
					t.Fatal("structured model retry must use model cooldown handling")
					return nil
				},
			}
			initialResp := &http.Response{StatusCode: http.StatusTooManyRequests, Header: make(http.Header)}
			result := (&AntigravityGatewayService{cache: cache}).handleSmartRetry(params, initialResp, []byte(initial), "https://ag.example", 0, []string{"https://ag.example"})
			after := time.Now()
			require.Nil(t, result.err)
			require.NotNil(t, result.switchError)
			require.Equal(t, model, result.switchError.RateLimitedModel)
			require.Len(t, upstream.calls, 1, "the final reset must not expand the in-place retry budget")
			require.Len(t, cache.deleteCalls, 1)
			require.Len(t, repo.modelRateLimitCalls, 1)
			require.Equal(t, model, repo.modelRateLimitCalls[0].modelKey)
			require.WithinDuration(t, after.Add(tt.want), repo.modelRateLimitCalls[0].resetAt, time.Second)
		})
	}
}
