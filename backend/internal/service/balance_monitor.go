package service

import (
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// UpstreamMonitorAccount is an allowlist. The account credentials, raw probe,
// private wallet identity and request URLs must never reach the monitoring API.
type UpstreamMonitorAccount struct {
	AccountID       int64      `json:"account_id"`
	Name            string     `json:"name"`
	Host            string     `json:"host"`
	Platform        string     `json:"platform"`
	Type            string     `json:"type"`
	Status          string     `json:"status"`
	Kind            string     `json:"upstream_kind"`
	Balance         *float64   `json:"balance"`
	WalletBalance   *float64   `json:"wallet_balance"`
	BalanceScope    string     `json:"balance_scope"`
	Unit            string     `json:"unit"`
	Unlimited       bool       `json:"unlimited"`
	BalanceStatus   string     `json:"balance_status"`
	BalanceReadAt   *time.Time `json:"balance_read_at"`
	FreshUntil      *time.Time `json:"balance_fresh_until"`
	BalanceError    string     `json:"balance_error,omitempty"`
	Rate            *float64   `json:"rate"`
	RateSynced      *float64   `json:"rate_synced"`
	RateReadAt      *time.Time `json:"rate_read_at"`
	RateStatus      string     `json:"rate_status,omitempty"`
	RateSyncEnabled bool       `json:"rate_sync_enabled"`

	AlertEnabled       bool     `json:"alert_enabled"`
	AutoRefreshEnabled bool     `json:"auto_refresh_enabled"`
	LowBalance         bool     `json:"low_balance"`
	AlertThreshold     *float64 `json:"alert_threshold,omitempty"`
	walletID           string
	site               string
}

type MonitorCurrency struct {
	Unit          string  `json:"unit"`
	Total         float64 `json:"total"`
	Accounts      int     `json:"accounts"`
	UniqueWallets int     `json:"unique_wallets"`
	UniqueSites   int     `json:"unique_sites"`
	Collapsed     int     `json:"collapsed_accounts"`
	Mode          string  `json:"dedup_mode"`
}

type UpstreamOverview struct {
	GeneratedAt time.Time                `json:"generated_at"`
	Total       int                      `json:"total_accounts"`
	WithBalance int                      `json:"with_balance"`
	Healthy     int                      `json:"healthy"`
	Failed      int                      `json:"failed"`
	Stale       int                      `json:"stale"`
	Unknown     int                      `json:"unknown"`
	Unsupported int                      `json:"unsupported"`
	Pending     int                      `json:"pending"`
	Known       int                      `json:"rate_known"`
	Alerts      int                      `json:"open_alerts"`
	AlertCounts map[string]int           `json:"open_alerts_by_kind"`
	Wallets     int                      `json:"unique_wallets"`
	Sites       int                      `json:"unique_sites"`
	Mode        string                   `json:"dedup_mode"`
	Last        *time.Time               `json:"last_sample_at"`
	Currencies  []MonitorCurrency        `json:"currencies"`
	Attention   []UpstreamMonitorAccount `json:"attention"`
}

func monitorAmount(n *float64) *float64 {
	if n == nil || math.IsNaN(*n) || math.IsInf(*n, 0) || *n < 0 {
		return nil
	}
	return n
}

func monitorSite(a *Account) (string, string) {
	c, _, _ := readCustomUsage(a)
	raw := strings.TrimSpace(c.BaseURL)
	if raw == "" {
		raw = strings.TrimSpace(a.GetCredential("base_url"))
	}
	if c.Request.URL != "" && !strings.Contains(c.Request.URL, "{{") {
		raw = c.Request.URL
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return "", ""
	}
	host := NormalizeAccountUpstreamHostDisplay(raw)
	if host == "" {
		return "", ""
	}
	// The path distinguishes tenants on a shared host. Never serialize it.
	path := strings.TrimSuffix(strings.TrimRight(u.EscapedPath(), "/"), "/v1")
	return host, u.Scheme + "://" + host + path
}

// ProjectMonitorBalance only projects a previously validated snapshot. No rate
// synchronization, scheduling, user balance or account updates happen here.
func ProjectMonitorBalance(a *Account, result CustomUsageResult, now time.Time) UpstreamMonitorAccount {
	host, site := monitorSite(a)
	row := UpstreamMonitorAccount{AccountID: a.ID, Name: a.Name, Host: host, site: site, Platform: a.Platform, Type: a.Type, Status: a.Status,
		Kind: result.Source, BalanceStatus: "unknown", BalanceScope: result.BalanceScope, Unit: strings.ToUpper(strings.TrimSpace(result.Unit)),
		Unlimited: result.Unlimited, BalanceReadAt: result.UpdatedAt, walletID: result.WalletID}
	if row.BalanceScope == "" {
		row.BalanceScope = "unknown"
	}
	if row.Unit == "RMB" {
		row.Unit = "CNY"
	}
	if row.Unit == "" {
		row.Unit = "—"
	}
	if row.Kind == "" {
		row.Kind = "custom"
	}
	row.RateSyncEnabled, _ = a.Extra[UpstreamBillingRateSyncEnabledExtraKey].(bool)
	if snap := decodeUpstreamBillingProbeSnapshot(a.Extra); snap != nil {
		row.RateStatus = snap.Status
		row.RateReadAt = snap.ReceivedAt
		row.RateSynced = monitorAmount(snap.SyncedRateMultiplier)
		if value, ok := resolveAccountExtraNumber(snap.Data, "resolved_rate_multiplier"); ok {
			row.Rate = monitorAmount(&value)
		}
	}
	if !result.Enabled && result.Configured || result.Error == "unsupported_account" {
		row.BalanceStatus = "unsupported"
		return row
	}
	row.AutoRefreshEnabled = result.Enabled && result.IntervalMinutes > 0
	row.WalletBalance = monitorAmount(result.WalletBalance)
	if !result.Unlimited {
		row.Balance = monitorAmount(result.Remaining)
	}
	if row.BalanceScope == "wallet" && row.WalletBalance == nil {
		row.WalletBalance = row.Balance
	}
	if row.BalanceReadAt != nil {
		age := customUsageInterval(result.IntervalMinutes)
		if age <= 0 || age > customUsageCacheLifetime {
			age = customUsageCacheLifetime
		}
		until := row.BalanceReadAt.Add(age)
		row.FreshUntil = &until
	}
	switch {
	case result.Error == "busy" || result.Error == "cooldown":
		row.BalanceStatus = "pending"
	case result.Error != "":
		row.BalanceStatus = "failed"
		row.BalanceError = result.Error
	case row.BalanceReadAt == nil:
		if !result.Configured {
			row.BalanceStatus = "unsupported"
		}
	case result.Stale || !now.Before(*row.FreshUntil):
		row.BalanceStatus = "stale"
	case result.Remaining != nil && row.Balance == nil && !result.Unlimited:
		row.BalanceStatus = "failed"
		row.BalanceError = "invalid_balance"
	case row.amount() != nil || row.Unlimited || row.BalanceScope == "subscription":
		row.BalanceStatus = "ok"
	default:
		row.BalanceStatus = "unsupported"
	}
	// Zero is actionable for any currency. The default USD advisory threshold
	// never triggers a schedule change and is not applied to tokens or credits.
	if n := row.amount(); n != nil && row.BalanceStatus == "ok" {
		threshold := 0.0
		if row.Unit == "USD" {
			threshold = 5
		}
		row.AlertEnabled = true
		row.AlertThreshold = &threshold
		row.LowBalance = *n <= threshold
	}
	return row
}

// A capped key's spendable amount takes precedence on its individual row.
// Never add a wallet and its own remaining key quota together.
func (a UpstreamMonitorAccount) amount() *float64 {
	if a.BalanceScope == "subscription" {
		return nil
	}
	if a.Balance != nil && !a.Unlimited {
		return a.Balance
	}
	return a.WalletBalance
}

type monitorBucket struct {
	site, wallet string
	id           int64
}

// Site mode treats unverified wallet mirrors on one installation as a
// single source. Wallet mode combines only proven identities. Standalone
// capped keys are independent in both modes, even when their limit is zero.
func (a UpstreamMonitorAccount) bucket(mode string) monitorBucket {
	if mode == "account" || a.site == "" || a.WalletBalance == nil {
		return monitorBucket{id: a.AccountID}
	}
	if mode == "site" || a.walletID != "" {
		return monitorBucket{site: a.site, wallet: a.walletID}
	}
	return monitorBucket{id: a.AccountID}
}

func (a UpstreamMonitorAccount) summaryAmount(mode string) *float64 {
	if mode != "account" && a.WalletBalance != nil {
		return a.WalletBalance
	}
	return a.amount()
}

func newerBalance(a, prev UpstreamMonitorAccount) bool {
	return a.BalanceReadAt.After(*prev.BalanceReadAt) ||
		a.BalanceReadAt.Equal(*prev.BalanceReadAt) && a.AccountID < prev.AccountID
}

func BuildUpstreamOverview(rows []UpstreamMonitorAccount, mode string, now time.Time) UpstreamOverview {
	out := UpstreamOverview{GeneratedAt: now, Total: len(rows), Mode: mode, Currencies: []MonitorCurrency{}, Attention: []UpstreamMonitorAccount{}, AlertCounts: map[string]int{}}
	units := map[string][]UpstreamMonitorAccount{}
	hosts := map[string]struct{}{}
	wallets := map[monitorBucket]struct{}{}
	for _, a := range rows {
		if a.BalanceReadAt != nil && (out.Last == nil || out.Last.Before(*a.BalanceReadAt)) {
			out.Last = a.BalanceReadAt
		}
		if a.Rate != nil {
			out.Known++
		}
		switch a.BalanceStatus {
		case "ok":
			out.Healthy++
		case "stale":
			out.Stale++
		case "unsupported":
			out.Unsupported++
		case "failed":
			out.Failed++
		case "pending":
			out.Pending++
		default:
			out.Unknown++
		}
		if a.LowBalance || a.BalanceStatus != "ok" && a.BalanceStatus != "unsupported" {
			out.Attention = append(out.Attention, a)
		}
		if a.BalanceStatus != "ok" || a.amount() == nil {
			continue
		}
		out.WithBalance++
		units[a.Unit] = append(units[a.Unit], a)
		if a.Host != "" {
			hosts[a.Host] = struct{}{}
		}
		if a.WalletBalance != nil && a.walletID != "" {
			wallets[a.bucket("wallet")] = struct{}{}
		}
		// Alerts describe spendable limits on individual keys. They must not
		// disappear or change when switching the summary's grouping mode.
		if a.LowBalance {
			out.Alerts++
			kind := "balance_low"
			if *a.amount() == 0 {
				kind = "balance_depleted"
			}
			out.AlertCounts[kind]++
		}
	}
	out.Sites = len(hosts)
	out.Wallets = len(wallets)
	for unit, accounts := range units {
		current := map[monitorBucket]UpstreamMonitorAccount{}
		unique := map[string]struct{}{}
		total := MonitorCurrency{Unit: unit, Accounts: len(accounts), Mode: mode}
		for _, a := range accounts {
			key := a.bucket(mode)
			if a.Host != "" {
				unique[a.Host] = struct{}{}
			}
			if mode == "wallet" && key.id != 0 && a.WalletBalance != nil {
				total.Mode = "partial"
			}
			prev, ok := current[key]
			if !ok || newerBalance(a, prev) {
				current[key] = a
			}
		}
		total.UniqueSites = len(unique)
		total.UniqueWallets = len(current)
		total.Collapsed = total.Accounts - len(current)
		for _, a := range current {
			total.Total += *a.summaryAmount(mode)
		}
		total.Total = math.Round(total.Total*1e8) / 1e8
		out.Currencies = append(out.Currencies, total)
	}
	sort.Slice(out.Currencies, func(i, j int) bool { return out.Currencies[i].Unit < out.Currencies[j].Unit })
	sort.SliceStable(out.Attention, func(i, j int) bool {
		a, b := out.Attention[i], out.Attention[j]
		if a.LowBalance != b.LowBalance {
			return a.LowBalance
		}
		if a.BalanceStatus != b.BalanceStatus {
			return a.BalanceStatus < b.BalanceStatus
		}
		return a.AccountID < b.AccountID
	})
	if len(out.Attention) > 50 {
		out.Attention = out.Attention[:50]
	}
	return out
}

type MonitorFilter struct {
	Search, Status, Platform, Sort string
	AccountID                      int64
	HasBalance                     bool
}

func FilterUpstreamMonitor(rows []UpstreamMonitorAccount, f MonitorFilter) []UpstreamMonitorAccount {
	out := make([]UpstreamMonitorAccount, 0, len(rows))
	term := strings.ToLower(strings.TrimSpace(f.Search))
	for _, a := range rows {
		if f.AccountID > 0 && a.AccountID != f.AccountID || f.Platform != "" && a.Platform != f.Platform {
			continue
		}
		if f.Status != "" && f.Status != a.BalanceStatus && (f.Status != "low" || !a.LowBalance) {
			continue
		}
		if f.HasBalance && (a.BalanceStatus != "ok" || a.amount() == nil) {
			continue
		}
		if term != "" && !strings.Contains(strings.ToLower(a.Name+" "+a.Host+" "+strconv.FormatInt(a.AccountID, 10)), term) {
			continue
		}
		out = append(out, a)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if f.Sort == "balance_asc" || f.Sort == "balance_desc" {
			l, r := a.amount(), b.amount()
			if (l == nil) != (r == nil) {
				return l != nil
			}
			if l != nil && *l != *r {
				if f.Sort == "balance_asc" {
					return *l < *r
				}
				return *l > *r
			}
		}
		return a.AccountID < b.AccountID
	})
	return out
}
