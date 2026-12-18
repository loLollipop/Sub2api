//go:build unit

package service

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestGeminiSubsecondRetryDeadline(t *testing.T) {
	for _, hint := range []string{"1234ms", "500us", "500µs", "500μs", "100ns", "3600000ms"} {
		t.Run(hint, func(t *testing.T) {
			dur, err := time.ParseDuration(hint)
			require.NoError(t, err)
			body, err := json.Marshal(map[string]any{"error": map[string]string{"message": "Please retry in " + hint + "."}})
			require.NoError(t, err)
			repo := &rateLimit429AccountRepoStub{}
			svc := &GeminiMessagesCompatService{accountRepo: repo}
			account := &Account{ID: 618, Platform: PlatformGemini, Type: AccountTypeAPIKey}
			before := time.Now()
			svc.handleGeminiUpstreamError(context.Background(), account, http.StatusTooManyRequests, nil, body)
			after := time.Now()
			require.Equal(t, 1, repo.rateLimitCalls)
			require.Equal(t, account.ID, repo.lastRateLimitID)
			require.False(t, repo.lastRateLimitReset.Before(before.Add(min(dur, 15*time.Minute))))
			require.True(t, repo.lastRateLimitReset.Before(after.Add(min(dur, 15*time.Minute)+time.Second)))
		})
	}
}

func TestGeminiSubsecondRetryPreservesPolicyPriority(t *testing.T) {
	for _, tt := range []struct {
		name        string
		credentials map[string]any
		body        string
		delay       time.Duration
		daily       bool
	}{
		{"structured reset wins", nil, `{"error":{"message":"Please retry in 200ms.","details":[{"retryDelay":"30s"}]}}`, 30 * time.Second, false},
		{"daily quota wins", nil, `{"error":{"message":"Quota exceeded per day. Please retry in 200ms."}}`, 0, true},
		{"third party keeps provider fallback", map[string]any{"base_url": "https://gemini.example.test"}, `{"error":{"message":"Please retry in 200ms."}}`, defaultRateLimit429CooldownSeconds * time.Second, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := &rateLimit429AccountRepoStub{}
			svc := &GeminiMessagesCompatService{accountRepo: repo}
			account := &Account{ID: 619, Platform: PlatformGemini, Type: AccountTypeAPIKey, Credentials: tt.credentials}
			before := time.Now()
			svc.handleGeminiUpstreamError(context.Background(), account, http.StatusTooManyRequests, nil, []byte(tt.body))
			require.Equal(t, 1, repo.rateLimitCalls)
			want := before.Add(tt.delay)
			if tt.daily {
				want = geminiDailyResetTime(before)
			}
			require.WithinDuration(t, want, repo.lastRateLimitReset, 2*time.Second)
		})
	}
}

func TestGeminiSubsecondRetryRejectsInvalidHints(t *testing.T) {
	for _, body := range []string{
		`{"error":{"message":"Please retry in 0ms."}}`,
		`{"error":{"message":"Please retry in -2ms."}}`,
		`{"error":{"message":"Please retry in 1.2.3ms."}}`,
		`{"error":{"message":"Please retry in 200msomething."}}`,
		`{"error":{"message":"Please retry in 999999999999999999999ms."}}`,
		`{"unrelated":"Please retry in 200ms."}`,
	} {
		require.Nil(t, parseGeminiSubsecondRetryResetTime([]byte(body)), body)
	}
}
