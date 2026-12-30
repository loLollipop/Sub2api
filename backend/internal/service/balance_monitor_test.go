package service

import (
	"encoding/json"
	"github.com/stretchr/testify/require"
	"math"
	"strings"
	"testing"
	"time"
)

func TestMonitorWalletIsolationAndDedup(t *testing.T) {
	now := time.Now()
	snapshot := func(id int64, host, owner, scope, unit string, n float64, age time.Duration) UpstreamMonitorAccount {
		at := now.Add(-age)
		a := &Account{ID: id, Type: AccountTypeAPIKey, Name: "Relay", Platform: "openai", Status: "active", Credentials: map[string]any{"base_url": "https://" + host + "/v1", "api_key": "secret-not-for-client"}}
		return ProjectMonitorBalance(a, CustomUsageResult{Configured: true, Enabled: true, Unit: unit, WalletID: owner, BalanceScope: scope, Remaining: &n, IntervalMinutes: 30, UpdatedAt: &at}, now)
	}
	rows := []UpstreamMonitorAccount{
		snapshot(1, "EXAMPLE.org:443", "private-1", "wallet", "usd", 30, 2*time.Minute),
		snapshot(2, "example.org", "private-1", "wallet", "USD", 20, time.Minute),
		snapshot(3, "example.org", "private-2", "wallet", "USD", 15, time.Minute),
		snapshot(4, "other.example", "private-1", "wallet", "USD", 10, time.Minute),
		snapshot(5, "example.org", "private-1", "key_quota", "USD", 5, time.Minute),
		snapshot(6, "example.org", "private-1", "key_quota", "USD", 0, time.Minute),
		snapshot(7, "example.org", "private-1", "wallet", "RMB", 90, time.Minute),
		snapshot(8, "example.org", "private-3", "wallet", "USD", 500, time.Hour),
		snapshot(9, "example.org", "private-3", "wallet", "USD", -2, time.Minute),
	}
	o := BuildUpstreamOverview(rows, "wallet", now)
	require.Equal(t, 7, o.WithBalance)
	require.Equal(t, 1, o.Failed)
	require.Equal(t, 1, o.Stale)
	require.Equal(t, 2, o.Alerts)
	require.Len(t, o.Currencies, 2)
	require.Equal(t, "CNY", o.Currencies[0].Unit)
	require.Equal(t, 90., o.Currencies[0].Total)
	require.Equal(t, 50., o.Currencies[1].Total)
	require.Equal(t, 1, o.Currencies[1].Collapsed)
	require.Equal(t, 80., BuildUpstreamOverview(rows, "account", now).Currencies[1].Total)
	require.Equal(t, 50., BuildUpstreamOverview(rows, "site", now).Currencies[1].Total)
	data, err := json.Marshal(rows)
	require.NoError(t, err)
	for _, private := range []string{"private-", "api_key", "secret-not-for-client", "/v1"} {
		require.NotContains(t, string(data), private)
	}
	filtered := FilterUpstreamMonitor(rows, MonitorFilter{Status: "low", Search: "EXAMPLE.ORG", HasBalance: true, Sort: "balance_asc"})
	require.Len(t, filtered, 2)
	require.Equal(t, int64(6), filtered[0].AccountID)
	require.Len(t, FilterUpstreamMonitor(rows, MonitorFilter{AccountID: 2, Platform: "openai"}), 1)
}

func TestMonitorEffectiveBalanceAndMissingData(t *testing.T) {
	now := time.Now()
	rate := .15
	account := &Account{ID: 71, Type: AccountTypeAPIKey, RateMultiplier: &rate, Schedulable: true, Credentials: map[string]any{"base_url": "https://example.org/tenant-one/v1?token=hidden"}}
	before, _ := json.Marshal(account)
	r := CustomUsageResult{Enabled: true, Configured: true, Unit: "USD", UpdatedAt: &now, BalanceScope: "key_and_wallet"}
	key, wallet := 3., 89.
	r.Remaining = &key
	r.WalletBalance = &wallet
	project := func() UpstreamMonitorAccount { return ProjectMonitorBalance(account, r, now) }
	require.Equal(t, key, *project().amount())
	r.Unlimited = true
	require.Equal(t, wallet, *project().amount())
	r.WalletBalance = nil
	require.Nil(t, project().amount())
	r.Unlimited = false
	r.Error = "bad_response"
	require.Equal(t, 0, BuildUpstreamOverview([]UpstreamMonitorAccount{project()}, "wallet", now).WithBalance)
	r.Error = ""
	r.Stale = true
	require.Equal(t, "stale", project().BalanceStatus)
	r.Stale = false
	key = math.Inf(1)
	require.Equal(t, "failed", project().BalanceStatus)
	r.UpdatedAt = nil
	require.Equal(t, "unknown", project().BalanceStatus)
	r.Enabled = false
	require.Equal(t, "unsupported", project().BalanceStatus)
	payload, err := json.Marshal(project())
	require.NoError(t, err)
	require.False(t, strings.Contains(string(payload), "hidden"))
	after, _ := json.Marshal(account)
	require.Equal(t, before, after)
}

func TestMonitorBalanceNewerKeyNeverReplacesSharedWalletWithItsLimit(t *testing.T) {
	now := time.Now()
	old := now.Add(-time.Minute)
	wallet, key, zero := 165.42, 4.6, 0.
	relay := UpstreamMonitorAccount{AccountID: 101, Host: "a.example", site: "https://a.example", walletID: "one", Unit: "USD", BalanceStatus: "ok", BalanceScope: "wallet", BalanceReadAt: &old, Balance: &wallet, WalletBalance: &wallet}
	limited := relay
	limited.AccountID, limited.Balance, limited.BalanceReadAt, limited.BalanceScope, limited.LowBalance = 102, &key, &now, "key_and_wallet", true
	empty := relay
	empty.AccountID, empty.Balance, empty.BalanceReadAt, empty.BalanceScope, empty.LowBalance = 103, &zero, &now, "key_and_wallet", true
	for _, rows := range [][]UpstreamMonitorAccount{{relay, limited, empty}, {empty, limited, relay}} {
		for _, mode := range []string{"wallet", "site", "account"} {
			o := BuildUpstreamOverview(rows, mode, now)
			require.Equal(t, 2, o.Alerts)
			require.Equal(t, 1, o.AlertCounts["balance_depleted"])
			require.Equal(t, 1, o.Wallets)
			if mode == "account" {
				require.Equal(t, 170.02, o.Currencies[0].Total)
			} else {
				require.Equal(t, 165.42, o.Currencies[0].Total)
			}
		}
	}
	limited.walletID = ""
	empty.walletID = ""
	rows := []UpstreamMonitorAccount{limited, empty}
	require.Equal(t, 165.42, BuildUpstreamOverview(rows, "site", now).Currencies[0].Total)
	w := BuildUpstreamOverview(rows, "wallet", now)
	require.Equal(t, "partial", w.Currencies[0].Mode)
	require.Equal(t, 0, w.Wallets)
}
