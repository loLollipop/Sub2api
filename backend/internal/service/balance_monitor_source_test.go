package service

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestMonitorBalanceDefaultRefreshKeepsLegacyCacheSeparate(t *testing.T) {
	s, repo, _ := customUsageFixture(t)
	account := repo.accounts[1]
	now := time.Now()
	s.now = func() time.Time { return now }
	calls := 0
	s.client.Transport = customUsageRoundTrip(func(req *http.Request) (*http.Response, error) {
		calls++
		require.Equal(t, "https", req.URL.Scheme)
		require.Equal(t, "billing.example.com", req.URL.Host)
		require.Equal(t, "/v1/usage", req.URL.Path)
		require.Equal(t, "Bearer sk-inherited-credential", req.Header.Get("Authorization"))
		if calls == 1 {
			require.Equal(t, "1", req.URL.Query().Get("days"))
			return customUsageResponse(`{"mode":"unrestricted","isValid":true,"user_id":13,"remaining":0,"balance":0}`, 200), nil
		}
		require.Empty(t, req.URL.RawQuery)
		return customUsageResponse(`{"remaining":3}`, 200), nil
	})

	initial := s.MonitorBalance(account)
	require.True(t, initial.Stale)
	require.Nil(t, initial.Remaining)
	require.Zero(t, calls)
	require.Zero(t, repo.reads)

	refreshed, err := s.RefreshMonitorBalance(t.Context(), account.ID)
	require.NoError(t, err)
	require.Empty(t, refreshed.Error)
	require.Equal(t, BalanceScopeWallet, refreshed.BalanceScope)
	require.Equal(t, "sub2api", refreshed.Source)
	require.NotNil(t, refreshed.Remaining)
	require.Zero(t, *refreshed.Remaining)
	require.NotNil(t, refreshed.WalletBalance)
	require.Zero(t, *refreshed.WalletBalance)
	require.NotEmpty(t, refreshed.WalletID)
	require.Equal(t, refreshed, s.MonitorBalance(account))

	refreshed, err = s.RefreshMonitorBalance(t.Context(), account.ID)
	require.NoError(t, err)
	require.NotNil(t, refreshed.UpdatedAt)
	require.Equal(t, 1, calls)
	batch, err := s.Batch(t.Context(), []int64{account.ID})
	require.NoError(t, err)
	require.Nil(t, batch[account.ID].Remaining)
	display, err := s.BalanceDisplayBatch(t.Context(), []int64{account.ID})
	require.NoError(t, err)
	require.NotNil(t, display[account.ID].Remaining)
	require.Zero(t, *display[account.ID].Remaining)
	require.Equal(t, 1, calls)

	now = now.Add(customUsageCooldown)
	ordinary, err := s.Query(t.Context(), account.ID, true, nil)
	require.NoError(t, err)
	require.Empty(t, ordinary.Source)
	require.NotNil(t, ordinary.Remaining)
	require.Equal(t, 3.0, *ordinary.Remaining)
	latest := s.MonitorBalance(account)
	require.NotNil(t, latest.Remaining)
	require.Equal(t, 3.0, *latest.Remaining)
	require.Equal(t, 2, calls)
	require.Zero(t, repo.writes)

	account.Credentials["api_key"] = "sk-rotated-credential"
	require.Nil(t, s.MonitorBalance(account).Remaining)
}

func TestMonitorBalanceDefaultSkipsIneligibleEndpointsAndDisabledConfig(t *testing.T) {
	for _, base := range []string{"", "http://billing.example.com", "https://api.openai.com", "https://127.0.0.1", "https://billing.example.com/v1?token=secret"} {
		t.Run(base, func(t *testing.T) {
			s, repo, _ := customUsageFixture(t)
			repo.accounts[1].Credentials["base_url"] = base
			s.client.Transport = customUsageRoundTrip(func(_ *http.Request) (*http.Response, error) {
				t.Fatal("ineligible monitor issued an upstream request")
				return nil, nil
			})
			result, err := s.RefreshMonitorBalance(t.Context(), 1)
			require.NoError(t, err)
			require.False(t, result.Enabled)
			require.Nil(t, result.UpdatedAt)
		})
	}
	s, repo, config := customUsageFixture(t)
	config.Enabled = false
	_, err := s.PutConfig(t.Context(), 1, config)
	require.NoError(t, err)
	s.client.Transport = customUsageRoundTrip(func(_ *http.Request) (*http.Response, error) {
		t.Fatal("disabled monitor issued an upstream request")
		return nil, nil
	})
	result, err := s.RefreshMonitorBalance(t.Context(), 1)
	require.NoError(t, err)
	require.True(t, result.Configured)
	require.False(t, result.Enabled)
	require.Equal(t, result, s.MonitorBalance(repo.accounts[1]))
}

func TestMonitorBalanceSub2APIScopes(t *testing.T) {
	_, repo, _ := customUsageFixture(t)
	p, state := prepareMonitorBalance(repo.accounts[1])
	require.Empty(t, state.Error)
	for _, tc := range []struct {
		name, body, scope                      string
		remaining, wallet, unlimited, identity bool
	}{
		{"wallet", `{"isValid":true,"mode":"unrestricted","balance":0,"user_id":123}`, BalanceScopeWallet, true, true, false, true},
		{"quota exhausted", `{"isValid":false,"mode":"quota_limited","quota":{"remaining":0,"limit":3,"used":3},"user_id":123}`, BalanceScopeKeyQuota, true, false, false, false},
		{"quota and wallet", `{"isValid":true,"mode":"quota_limited","quota":{"remaining":0},"balance":0,"user_id":123}`, BalanceScopeKeyAndWallet, true, true, false, true},
		{"subscription", `{"isValid":true,"mode":"unrestricted","remaining":0,"subscription":{"daily_limit_usd":1}}`, BalanceScopeSubscription, true, false, false, false},
		{"unlimited subscription", `{"isValid":true,"mode":"unrestricted","remaining":-1,"subscription":{}}`, BalanceScopeSubscription, false, false, true, false},
		{"untrusted identity", `{"isValid":true,"mode":"unrestricted","balance":0,"user_id":"sk-upstream-token"}`, BalanceScopeWallet, true, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := parseMonitorBalanceResponse([]byte(tc.body), p)
			require.NoError(t, err)
			require.Equal(t, tc.scope, result.BalanceScope)
			require.Equal(t, tc.remaining, result.Remaining != nil)
			require.Equal(t, tc.wallet, result.WalletBalance != nil)
			require.Equal(t, tc.unlimited, result.Unlimited)
			require.Equal(t, tc.identity, result.WalletID != "")
		})
	}
	_, err := parseMonitorBalanceResponse([]byte(`{"remaining":99,"balance_scope":"wallet"}`), p)
	require.Error(t, err)
}

func TestMonitorBalanceConfiguredNewAPISharesCacheAndUsesExtractorDivisor(t *testing.T) {
	s, repo, _ := customUsageFixture(t)
	account := repo.accounts[1]
	config := customUsageDefaults()
	config.Enabled = true
	config.Template = "newapi"
	config.AccessToken = "fixture-access-token"
	config.UserID = "17"
	divisor := 1000.0
	config.Extractor = CustomUsageExtractor{
		Remaining: &CustomUsageNumber{Path: "data.quota", Divisor: &divisor},
		Unit:      &CustomUsageText{Value: "USD"},
	}
	_, err := s.PutConfig(t.Context(), account.ID, config)
	require.NoError(t, err)
	s.client.Transport = customUsageRoundTrip(func(req *http.Request) (*http.Response, error) {
		require.Equal(t, "/api/user/self", req.URL.Path)
		require.Equal(t, "Bearer fixture-access-token", req.Header.Get("Authorization"))
		require.Equal(t, "17", req.Header.Get("New-Api-User"))
		return customUsageResponse(`{"success":true,"data":{"id":17,"quota":1234}}`, 200), nil
	})

	result, err := s.Query(t.Context(), account.ID, true, nil)
	require.NoError(t, err)
	require.Empty(t, result.Error)
	require.Equal(t, "newapi", result.Source)
	require.Equal(t, BalanceScopeWallet, result.BalanceScope)
	require.NotNil(t, result.WalletBalance)
	require.Equal(t, 1.234, *result.WalletBalance)
	require.NotEmpty(t, result.WalletID)
	require.Equal(t, result, s.MonitorBalance(account))
	wire, err := json.Marshal(result)
	require.NoError(t, err)
	require.NotContains(t, string(wire), "wallet_id")
	require.NotContains(t, string(wire), result.WalletID)
	require.NotContains(t, string(wire), config.AccessToken)
}

func TestMonitorBalanceSkipsChangedCredentialsInFlight(t *testing.T) {
	s, repo, _ := customUsageFixture(t)
	s.client.Transport = customUsageRoundTrip(func(_ *http.Request) (*http.Response, error) {
		repo.accounts[1].Credentials["api_key"] = "sk-rotated-credential"
		return customUsageResponse(`{"mode":"unrestricted","isValid":true,"user_id":13,"balance":12}`, 200), nil
	})
	result, err := s.RefreshMonitorBalance(t.Context(), 1)
	require.NoError(t, err)
	require.Equal(t, "config_changed", result.Error)
	require.Nil(t, result.WalletBalance)
	require.Nil(t, s.MonitorBalance(repo.accounts[1]).WalletBalance)
	require.Zero(t, repo.writes)
}
