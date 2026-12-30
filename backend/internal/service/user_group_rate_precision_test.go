//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestValidateUserGroupRateMultiplierAcceptsDecimalScale(t *testing.T) {
	for _, rate := range []float64{0.0001, 0.01, 0.15, 0.25, 999999.9999} {
		t.Run("valid", func(t *testing.T) {
			require.NoError(t, validateUserGroupRateMultiplier(rate))
		})
	}
}

func TestValidateUserGroupRateMultiplierRejectsImplicitRounding(t *testing.T) {
	for _, rate := range []float64{0.00001, 0.00009, 1.23456, 999999.9998 + 0.00001} {
		t.Run("too many decimal places", func(t *testing.T) {
			err := validateUserGroupRateMultiplier(rate)
			require.EqualError(t, err, "rate_multiplier must have at most 4 decimal places")
		})
	}
}

func TestUserGroupRateIndependentOfAccountCost(t *testing.T) {
	personal := 0.01
	for _, tc := range []struct {
		name     string
		base     float64
		personal *float64
		upstream float64
		balance  float64
		quota    float64
	}{
		{"stable", 0.15, nil, 0, 15, 0},
		{"personal", 0.15, &personal, 0, 1, 0},
		{"pro self-operated", 0.25, nil, 0, 25, 0},
		{"pro paid upstream", 0.25, nil, 0.15, 25, 15},
	} {
		t.Run(tc.name, func(t *testing.T) {
			userRates := &userGroupRateResolverRepoStub{rate: tc.personal}
			resolver := newUserGroupRateResolver(userRates, nil, 0, nil, "test")
			key := &APIKey{ID: 12, Group: &Group{ID: 2, RateMultiplier: tc.base, Platform: PlatformOpenAI}}
			account := &Account{ID: 23, Type: AccountTypeOAuth, RateMultiplier: &tc.upstream}
			if tc.upstream > 0 {
				account.Type = AccountTypeAPIKey
				account.Extra = map[string]any{"quota_limit": 1000.0}
			}
			rate := resolver.Resolve(context.Background(), 1, 2, key.Group.RateMultiplier)
			require.Equal(t, rate, resolver.ResolveSnapshotOnly(1, 2, key.Group.RateMultiplier))
			effective, _ := computePeakAwareMultipliers(key, rate, time.Now())
			cost := (&BillingService{}).computeTokenBreakdown(&ModelPricing{InputPricePerToken: 0.001}, UsageTokens{InputTokens: 100000}, effective, "", false)
			cmd := buildUsageBillingCommand("regression", nil, &postUsageBillingParams{
				Cost: cost, Account: account, User: &User{ID: 1}, APIKey: key, AccountRateMultiplier: account.BillingRateMultiplier(),
			})
			require.NotNil(t, cmd)
			require.Equal(t, tc.upstream, account.BillingRateMultiplier())
			require.InDelta(t, tc.balance, cmd.BalanceCost, 1e-9)
			require.InDelta(t, tc.quota, cmd.AccountQuotaCost, 1e-9)
		})
	}
}
