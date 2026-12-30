package service

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/tidwall/gjson"
)

const syncedKeyBalanceCooldown = 5 * time.Minute

// Limit automatic recovery to opted-in paid relay keys. A missing cost is
// not proof of a paid key. Explicit account error policies keep precedence.
func isSyncedPaidKey(a *Account) bool {
	return isUpstreamBillingProbeAccount(a) && a.ID > 0 && profitControlPlatformSupported(a.Platform) &&
		upstreamBillingRateSyncEnabled(a) && a.RateMultiplier != nil && *a.RateMultiplier > 0 &&
		!math.IsInf(*a.RateMultiplier, 0) && !a.IsCustomErrorCodesEnabled()
}

// Recognize account balance errors, not generic quota, auth, or rate-limit
// text. A 400 can echo arbitrary request content, so require a structured
// signal there. Never persist the upstream payload as a pause reason.
func syncedKeyBalanceExhausted(a *Account, status int, body []byte) bool {
	switch status {
	case http.StatusBadRequest, http.StatusPaymentRequired, http.StatusForbidden, http.StatusTooManyRequests:
	default:
		return false
	}
	if !isSyncedPaidKey(a) || len(body) == 0 || isUpstreamBillingAccountFrozen(body) ||
		len(matchTempUnschedulableRules(a, status, body)) > 0 {
		return false
	}
	if isUpstreamUsageLimitExhausted(body) {
		return true
	}
	root := gjson.ParseBytes(body)
	balanceCode := false
	for _, path := range []string{"error.code", "error.type", "code", "detail.code"} {
		switch strings.ToLower(strings.TrimSpace(root.Get(path).String())) {
		case "deactivated_workspace", "account_deactivated", "invalid_api_key", "authentication_error", "organization_disabled":
			return false
		case "insufficient_balance", "insufficient_funds", "insufficient_credits", "balance_not_enough", "credit_balance_too_low":
			balanceCode = true
		}
	}
	if balanceCode {
		return true
	}
	if status != http.StatusPaymentRequired {
		return false
	}
	msg := strings.ToLower(strings.TrimSpace(extractUpstreamErrorMessage(body)))
	return strings.Contains(msg, "余额不足") || strings.Contains(msg, "insufficient balance") ||
		strings.Contains(msg, "credit balance is too low") || strings.Contains(msg, "not enough balance")
}

// Expiry is evaluated by the normal scheduler. Do not clear any other
// restriction on recharge, or overwrite a longer administrative pause.
func (s *RateLimitService) pauseSyncedKeyForBalance(ctx context.Context, a *Account) {
	now := time.Now()
	if s == nil || s.accountRepo == nil || !a.IsActive() || !a.Schedulable ||
		(a.TempUnschedulableUntil != nil && a.TempUnschedulableUntil.After(now)) {
		return
	}
	stateCtx, cancel := openAIAccountStateContext(ctx)
	defer cancel()
	until := now.Add(syncedKeyBalanceCooldown)
	const reason = "Upstream balance exhausted (temporary)"
	if err := s.accountRepo.SetTempUnschedulable(stateCtx, a.ID, until, reason); err != nil {
		slog.Warn("synced_key_balance_cooldown_failed", "account_id", a.ID)
		return
	}
	s.notifyAccountSchedulingBlocked(a, until, "upstream_balance")
}

// The HTTP fast path already counts non-retryable failures. Pool retries
// must finish before recording one failure for this account and model.
func shouldRecordSyncedPoolFailure(a *Account, err error) bool {
	if !isSyncedPaidKey(a) || a.Platform != PlatformOpenAI || !a.IsPoolMode() {
		return false
	}
	var failure *UpstreamFailoverError
	if !errors.As(err, &failure) || !failure.ShouldReportAccountScheduleFailure() ||
		failure.IsCredentialFailure() || failure.RequestScopedTransient || !failure.RetryableOnSameAccount ||
		failure.Scope == GatewayFailureScopeProvider || failure.Scope == GatewayFailureScopeRequest ||
		errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	status, headers, body := failure.StatusCode, failure.ResponseHeaders, failure.ResponseBody
	if status < 500 || !shouldCooldownOpenAITransientUpstreamError(status, body) ||
		!a.IsPoolModeRetryableStatus(status) || len(matchTempUnschedulableRules(a, status, body)) > 0 {
		return false
	}
	class := ClassifyUpstreamFailure(status, headers, body, nil)
	return class.Kind == UpstreamFailureServer && class.SameAccountRetry &&
		!isUpstreamBillingAccountFrozen(body) && !isUpstreamUsageLimitExhausted(body)
}
