//go:build unit

package service

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type syncedRecoveryRepo struct {
	rateLimitAccountRepoStub
	until time.Time
}

func (r *syncedRecoveryRepo) SetTempUnschedulable(ctx context.Context, id int64, until time.Time, reason string) error {
	r.until = until
	return r.rateLimitAccountRepoStub.SetTempUnschedulable(ctx, id, until, reason)
}

func recoveryTestKey(t *testing.T) *Account {
	t.Helper()
	a := syncedProfitTestAccount(t, time.Now())
	a.Platform, a.Type, a.Status, a.Schedulable = PlatformOpenAI, AccountTypeAPIKey, StatusActive, true
	a.Credentials = map[string]any{"pool_mode": true, "pool_mode_retry_status_codes": []any{float64(400), float64(402), float64(403), float64(429), float64(503)}}
	return a
}

func TestSyncedKeyBalanceRecovery(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
	}{
		{400, `{"error":{"code":"insufficient_balance","message":"private detail"}}`},
		{400, upstreamUsageLimitExhaustedBody},
		{402, `{"error":{"message":"余额不足 private detail"}}`},
		{403, `{"code":"insufficient_funds"}`},
		{429, `{"error":{"type":"insufficient_credits"}}`},
	} {
		t.Run(fmt.Sprint(tc.status), func(t *testing.T) {
			a := recoveryTestKey(t)
			repo := &syncedRecoveryRepo{}
			svc := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
			ctx := context.Background()
			body := []byte(tc.body)
			require.Equal(t, ErrorPolicyMatched, svc.CheckErrorPolicy(ctx, a, tc.status, body))
			require.False(t, PoolModeSameAccountRetry(a, tc.status, nil, body))
			gateway := &OpenAIGatewayService{accountRepo: repo, rateLimitService: svc}
			require.True(t, gateway.shouldFailoverOpenAIUpstreamResponse(a, tc.status, "", body))
			require.True(t, shouldFailoverOpenAIPassthroughResponse(a, tc.status, body))
			start := time.Now()
			require.True(t, gateway.handleOpenAIAccountUpstreamError(ctx, a, tc.status, nil, body, "gpt-4o"))
			require.Equal(t, 1, repo.tempCalls)
			require.Equal(t, a.ID, repo.lastTempID)
			require.NotContains(t, repo.lastTempReason, "private detail")
			require.Zero(t, repo.setErrorCalls)
			require.False(t, repo.until.Before(start.Add(syncedKeyBalanceCooldown)))
			require.False(t, repo.until.After(time.Now().Add(syncedKeyBalanceCooldown)))
			require.True(t, a.IsSchedulable(), "do not mutate the shared snapshot")
			a.TempUnschedulableUntil = &repo.until
			require.False(t, a.IsSchedulable())
			require.True(t, svc.HandleUpstreamError(ctx, a, tc.status, nil, body))
			require.Equal(t, 1, repo.tempCalls, "existing pause must not be overwritten")
			expired := time.Now().Add(-time.Second)
			a.TempUnschedulableUntil = &expired
			require.True(t, a.IsSchedulable())
			a.Schedulable = false
			require.False(t, a.IsSchedulable(), "never reactivate an admin-disabled key")
			require.Equal(t, .15, a.BillingRateMultiplier())
		})
	}
}

func TestSyncedKeyBalanceScope(t *testing.T) {
	a := recoveryTestKey(t)
	for _, tc := range []struct {
		status int
		body   string
	}{
		{401, `{"error":{"code":"insufficient_balance"}}`},
		{400, `{"error":{"message":"invalid param: 余额不足"}}`},
		{402, `{"detail":{"code":"deactivated_workspace"},"error":{"message":"insufficient balance"}}`},
		{402, `{"error":{"message":"payment method required"}}`},
		{403, `{"error":{"message":"insufficient balance"}}`},
		{429, `{"error":{"type":"insufficient_quota"}}`},
		{429, `{"error":{"type":"rate_limit_error","message":"余额不足"}}`},
		{503, `{"error":{"code":"insufficient_balance"}}`},
	} {
		require.False(t, syncedKeyBalanceExhausted(a, tc.status, []byte(tc.body)), tc.body)
	}
	body := []byte(`{"error":{"code":"insufficient_balance"}}`)
	for name, change := range map[string]func(*Account){
		"self":           func(a *Account) { a.Type = AccountTypeOAuth },
		"manual":         func(a *Account) { a.Extra[UpstreamBillingRateSyncEnabledExtraKey] = false },
		"probe off":      func(a *Account) { a.Extra[UpstreamBillingProbeEnabledExtraKey] = false },
		"missing":        func(a *Account) { a.RateMultiplier = nil },
		"free":           func(a *Account) { *a.RateMultiplier = 0 },
		"custom":         func(a *Account) { a.Credentials["custom_error_codes_enabled"] = true },
		"other platform": func(a *Account) { a.Platform = PlatformDeepseek },
	} {
		t.Run(name, func(t *testing.T) {
			key := recoveryTestKey(t)
			change(key)
			require.False(t, syncedKeyBalanceExhausted(key, 402, body))
			require.False(t, shouldRecordSyncedPoolFailure(key, &UpstreamFailoverError{StatusCode: 503, RetryableOnSameAccount: true}))
		})
	}
	a.Credentials["temp_unschedulable_enabled"] = true
	a.Credentials["temp_unschedulable_rules"] = []any{map[string]any{"error_code": 402, "keywords": []any{"insufficient_balance"}, "duration_minutes": 30}}
	require.False(t, syncedKeyBalanceExhausted(a, 402, body))
	repo := &syncedRecoveryRepo{}
	repo.tempErr = errors.New("unavailable")
	svc := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	require.True(t, svc.HandleUpstreamError(context.Background(), recoveryTestKey(t), 402, nil, body))
	require.Equal(t, 1, repo.tempCalls)
	require.Zero(t, repo.setErrorCalls)
}

func TestSyncedPoolFailureAfterRetries(t *testing.T) {
	ctx := context.Background()
	a := recoveryTestKey(t)
	svc := NewRateLimitService(&syncedRecoveryRepo{}, nil, &config.Config{}, nil, nil)
	gateway := &OpenAIGatewayService{rateLimitService: svc}
	state := gateway.getOpenAIAccountModelTransientState()
	body := []byte(`{"error":{"message":"server unavailable"}}`)
	const model = "gpt-4o"
	require.True(t, PoolModeSameAccountRetry(a, 503, nil, body))
	for i := 0; i < 3; i++ {
		require.False(t, gateway.handleOpenAIAccountUpstreamError(ctx, a, 503, nil, body, model))
	}
	require.Zero(t, state.size(), "in-request retries are not separate failures")
	failure := newOpenAIUpstreamFailoverError(503, nil, body, "", true)
	report := func() {
		gateway.ReportOpenAIAccountScheduleResult(a, model, false, nil, fmt.Errorf("relay: %w", failure))
	}
	report()
	require.Equal(t, 1, state.size())
	require.False(t, state.isBlocked(a.ID, model, time.Now()))
	report()
	now := time.Now()
	require.True(t, state.isBlocked(a.ID, model, now))
	require.False(t, state.isBlocked(a.ID+1, model, now))
	require.False(t, state.isBlocked(a.ID, "other", now))
	require.False(t, state.isBlocked(a.ID, model, now.Add(11*time.Second)))
	report()
	now = time.Now()
	require.True(t, state.isBlocked(a.ID, model, now.Add(12*time.Second)))
	require.False(t, state.isBlocked(a.ID, model, now.Add(46*time.Second)))
	gateway.ReportOpenAIAccountScheduleResult(a, model, true, nil)
	require.Zero(t, state.size())
	a.Credentials["pool_mode"] = false
	require.False(t, gateway.handleOpenAIAccountUpstreamError(ctx, a, 503, nil, body, model))
	report()
	require.Equal(t, 1, state.size())
	require.False(t, state.isBlocked(a.ID, model, time.Now()), "the fast path must not double count")
}

func TestSyncedPoolFailureExclusions(t *testing.T) {
	a := recoveryTestKey(t)
	for _, err := range []error{
		context.Canceled, context.DeadlineExceeded, errors.New("client error"),
		&UpstreamFailoverError{StatusCode: 503, RetryableOnSameAccount: true, RequestScopedTransient: true},
		&UpstreamFailoverError{StatusCode: 503, RetryableOnSameAccount: true, Scope: GatewayFailureScopeRequest},
		&UpstreamFailoverError{StatusCode: 503, RetryableOnSameAccount: true, Scope: GatewayFailureScopeProvider},
		&UpstreamFailoverError{StatusCode: 503, RetryableOnSameAccount: true, Stage: GatewayFailureStageAccountAuth},
		&UpstreamFailoverError{StatusCode: 503, RetryableOnSameAccount: true, Stage: GatewayFailureStageRequestCompatibility},
		&UpstreamFailoverError{StatusCode: 503, RetryableOnSameAccount: false},
		&UpstreamFailoverError{StatusCode: 429, RetryableOnSameAccount: true},
		&UpstreamFailoverError{StatusCode: 502, RetryableOnSameAccount: true},
	} {
		require.False(t, shouldRecordSyncedPoolFailure(a, err))
	}
}
