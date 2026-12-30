package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"net"
	"net/url"
	"strings"
)

const (
	BalanceScopeWallet       = "wallet"
	BalanceScopeKeyQuota     = "key_quota"
	BalanceScopeKeyAndWallet = "key_and_wallet"
	BalanceScopeSubscription = "subscription"
	BalanceScopeUnknown      = "unknown"
)

type customUsageBalanceMode uint8

const (
	customUsageLegacyBalance customUsageBalanceMode = iota
	customUsageConfiguredBalance
	customUsageDefaultBalance
)

// MonitorBalance reads the current account's saved balance from memory.
func (s *CustomUsageService) MonitorBalance(a *Account) CustomUsageResult {
	if s == nil {
		return CustomUsageResult{Error: "unavailable"}
	}
	p, state := prepareMonitorBalance(a)
	if state.Error != "" || p.request == nil {
		return state
	}
	fingerprint := customUsageFingerprint(p)
	s.mu.Lock()
	cached, ok := s.cachedLocked(s.cache[a.ID], p, fingerprint, false)
	s.mu.Unlock()
	if !ok {
		cached.Stale = true
	}
	// The account table may already have a more recent valid snapshot.
	// Compare only matching fingerprints; the default read and an explicit
	// monitor request keep separate HTTP caches and cooldown semantics.
	if p.balanceMode == customUsageDefaultBalance {
		if legacy, err := prepareCustomUsage(a, p.config, customUsageSecrets{}); err == nil {
			key := customUsageFingerprint(legacy)
			s.mu.Lock()
			ordinary, found := s.cachedLocked(s.cache[a.ID], legacy, key, false)
			s.mu.Unlock()
			if found && ordinary.UpdatedAt != nil && (cached.UpdatedAt == nil && cached.Error == "" ||
				cached.UpdatedAt != nil && ordinary.UpdatedAt.After(*cached.UpdatedAt)) {
				return ordinary
			}
		}
	}
	return cached
}

// RefreshMonitorBalance performs a balance-only refresh using the same limits
// as custom usage. The default endpoint is exclusive to this explicit operation.
func (s *CustomUsageService) RefreshMonitorBalance(ctx context.Context, id int64) (CustomUsageResult, error) {
	a, err := s.account(ctx, id)
	if err != nil {
		return CustomUsageResult{}, err
	}
	p, state := prepareMonitorBalance(a)
	if state.Error != "" || p.request == nil {
		return state, nil
	}
	return s.queryPrepared(ctx, id, true, nil, p)
}

func prepareMonitorBalance(a *Account) (customUsagePrepared, CustomUsageResult) {
	if a == nil || a.Type != AccountTypeAPIKey || a.IsCredentialShadow() {
		return customUsagePrepared{}, CustomUsageResult{Error: "unsupported_account"}
	}
	if _, explicit := a.Extra[CustomUsageExtraKey]; explicit {
		c, secrets, _ := readCustomUsage(a)
		state := customUsageEmpty(c, true)
		if !c.Enabled {
			return customUsagePrepared{config: c}, state
		}
		p, err := prepareCustomUsage(a, c, secrets)
		if err != nil {
			state.Error = "invalid_config"
		}
		return p, state
	}

	c, configured := customUsageAccountDefaults(a)
	if !configured || strings.TrimSpace(a.GetCredential("api_key")) == "" {
		return customUsagePrepared{}, CustomUsageResult{}
	}
	// Credential-bearing discovery requires a configured HTTPS relay, including
	// when the account's legacy usage settings allow plain HTTP.
	base, err := customUsageValidateURL(c.BaseURL)
	if err != nil || base.Scheme != "https" || base.ForceQuery || base.RawQuery != "" ||
		upstreamBillingProbeTargetIsOfficialAPI(c.BaseURL) {
		return customUsagePrepared{}, CustomUsageResult{}
	}
	p, err := prepareCustomUsage(a, c, customUsageSecrets{})
	state := customUsageEmpty(c, true)
	if err != nil || p.request == nil ||
		p.request.URL.Scheme != base.Scheme || p.request.URL.Host != base.Host ||
		!strings.HasSuffix(p.request.URL.Path, "/v1/usage") {
		state.Error = "invalid_config"
		return customUsagePrepared{}, state
	}
	p.balanceMode = customUsageDefaultBalance
	query := p.request.URL.Query()
	query.Set("days", "1")
	p.request.URL.RawQuery = query.Encode()
	return p, state
}

func parseMonitorBalanceResponse(body []byte, p customUsagePrepared) (CustomUsageResult, error) {
	c := p.config
	sub2api := (c.Template == "sub2api" || c.Template == "general") &&
		strings.HasSuffix(p.request.URL.Path, "/v1/usage")
	root, err := decodeCustomUsageResponse(body, c, sub2api)
	if err != nil {
		return CustomUsageResult{}, err
	}
	if sub2api {
		balance, recognized := parseSub2APIMonitorBalance(root, p)
		if p.balanceMode == customUsageDefaultBalance {
			if !recognized {
				return CustomUsageResult{}, errCustomUsageResponse
			}
			return balance, nil
		}
		if recognized {
			return extractSub2APIMonitorBalance(root, p, balance)
		}
		if root["isValid"] == false {
			return CustomUsageResult{}, errCustomUsageResponse
		}
	}

	// The New API token contract explicitly distinguishes an unlimited key
	// from a key with zero remaining quota.
	if unlimited, _ := customUsageLookup(root, "data.unlimited_quota"); unlimited == true {
		result := CustomUsageResult{BalanceScope: BalanceScopeUnknown, Unlimited: true, Source: "custom_usage"}
		if strings.HasSuffix(strings.TrimSuffix(p.request.URL.Path, "/"), "/api/usage/token") && root["success"] == true {
			result.BalanceScope = BalanceScopeKeyQuota
			result.Source = "newapi"
		}
		return result, nil
	}

	result, err := extractCustomUsage(root, c, p.sensitive, false)
	if err != nil {
		return CustomUsageResult{}, err
	}
	result.BalanceScope = BalanceScopeUnknown
	result.Source = "custom_usage"
	if c.Template == "newapi" && root["success"] == true &&
		strings.HasSuffix(p.request.URL.Path, "/api/user/self") &&
		c.Extractor.Remaining != nil && monitorBalancePath(c.Extractor.Remaining.Path) == "data.quota" {
		result.Source = "newapi"
		result.BalanceScope = BalanceScopeWallet
		result.WalletBalance = result.Remaining
		id, _ := customUsageLookup(root, "data.id")
		result.WalletID = monitorWalletID(p.request.URL, result.Source, id)
	}
	if strings.HasSuffix(strings.TrimSuffix(p.request.URL.Path, "/"), "/api/usage/token") && root["success"] == true {
		if unlimited, _ := customUsageLookup(root, "data.unlimited_quota"); unlimited == false &&
			c.Extractor.Remaining != nil && monitorBalancePath(c.Extractor.Remaining.Path) == "data.total_available" {
			result.Source = "newapi"
			result.BalanceScope = BalanceScopeKeyQuota
		}
	}
	return result, nil
}

func parseSub2APIMonitorBalance(root map[string]any, p customUsagePrepared) (CustomUsageResult, bool) {
	var result CustomUsageResult
	if _, valid := root["isValid"].(bool); !valid {
		return result, false
	}
	mode, _ := root["mode"].(string)
	quota, _ := root["quota"].(map[string]any)
	subscription, _ := root["subscription"].(map[string]any)
	result.Remaining = monitorBalanceNumber(root["remaining"])
	result.WalletBalance = monitorBalanceNumber(root["balance"])
	if result.Remaining == nil {
		result.Remaining = monitorBalanceNumber(quota["remaining"])
	}
	result.Used = monitorBalanceNumber(quota["used"])
	result.Total = monitorBalanceNumber(quota["limit"])
	result.Source = "sub2api"
	result.BalanceScope = BalanceScopeUnknown
	switch {
	case mode == "quota_limited" || quota != nil:
		result.BalanceScope = BalanceScopeKeyQuota
		if result.WalletBalance != nil {
			result.BalanceScope = BalanceScopeKeyAndWallet
		}
	case subscription != nil:
		result.BalanceScope = BalanceScopeSubscription
		if result.Remaining != nil && *result.Remaining == -1 {
			result.Remaining = nil
			result.Unlimited = true
		}
	case result.WalletBalance != nil:
		result.BalanceScope = BalanceScopeWallet
		if result.Remaining == nil {
			result.Remaining = result.WalletBalance
		} else if math.Abs(*result.Remaining-*result.WalletBalance) > 1e-6 {
			result.BalanceScope = BalanceScopeKeyAndWallet
		}
	case mode != "unrestricted":
		return CustomUsageResult{}, false
	}
	if result.Remaining == nil && result.WalletBalance == nil && !result.Unlimited &&
		result.Used == nil && result.Total == nil {
		return CustomUsageResult{}, false
	}
	result.Unit = monitorBalanceText(root["unit"], 24, p.sensitive)
	if result.Unit == "" {
		result.Unit = "USD"
	}
	result.PlanName = monitorBalanceText(root["planName"], 128, p.sensitive)
	if result.WalletBalance != nil {
		result.WalletID = monitorWalletID(p.request.URL, result.Source, root["user_id"])
	}
	return result, true
}

func extractSub2APIMonitorBalance(root map[string]any, p customUsagePrepared, balance CustomUsageResult) (CustomUsageResult, error) {
	c := p.config
	remaining := c.Extractor.Remaining
	path := ""
	if remaining != nil {
		path = monitorBalancePath(remaining.Path)
	}
	if path == "remaining" {
		if balance.Unlimited {
			c.Extractor.Remaining = nil
		} else if root["remaining"] == nil && balance.Remaining != nil {
			// Older compatible responses may only contain quota.remaining or balance.
			root = shallowCopyMap(root)
			root["remaining"] = *balance.Remaining
		}
	}
	result, err := extractCustomUsage(root, c, p.sensitive, balance.Unlimited)
	if err != nil {
		return CustomUsageResult{}, err
	}
	result.Source = balance.Source
	result.BalanceScope = BalanceScopeUnknown
	if result.Unit == "" {
		result.Unit = balance.Unit
	}
	if path != "remaining" && path != "quota.remaining" && path != "balance" && path != "" {
		return result, nil
	}
	if !strings.EqualFold(result.Unit, balance.Unit) {
		return result, nil
	}
	result.BalanceScope = balance.BalanceScope
	result.WalletBalance = balance.WalletBalance
	result.WalletID = balance.WalletID
	result.Unlimited = balance.Unlimited
	if result.WalletBalance != nil && remaining != nil && remaining.Divisor != nil {
		value := *result.WalletBalance / *remaining.Divisor
		if math.IsInf(value, 0) {
			return CustomUsageResult{}, errCustomUsageResponse
		}
		result.WalletBalance = &value
	}
	// A mapping directly to balance exposes the wallet as Remaining.
	if path == "balance" && result.WalletBalance != nil {
		result.BalanceScope = BalanceScopeWallet
	}
	return result, nil
}

func monitorBalancePath(path string) string {
	return strings.TrimPrefix(path, "$.")
}

func monitorBalanceNumber(raw any) *float64 {
	number, ok := raw.(json.Number)
	if !ok {
		return nil
	}
	value, err := number.Float64()
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return nil
	}
	return &value
}

func monitorBalanceText(raw any, max int, sensitive []string) string {
	value, _ := raw.(string)
	if !customUsageSafeText(value, max) {
		return ""
	}
	for _, secret := range sensitive {
		if secret != "" && strings.Contains(value, secret) {
			return ""
		}
	}
	return value
}

func monitorWalletID(endpoint *url.URL, source string, raw any) string {
	number, ok := raw.(json.Number)
	if !ok {
		return ""
	}
	if id, err := number.Int64(); err != nil || id <= 0 {
		return ""
	}
	host := strings.TrimSuffix(strings.ToLower(endpoint.Hostname()), ".")
	port := endpoint.Port()
	defaultPort := endpoint.Scheme == "https" && port == "443" || endpoint.Scheme == "http" && port == "80"
	if port != "" && !defaultPort {
		host = net.JoinHostPort(host, port)
	}
	// Namespace the identifier to the exact upstream installation and discard
	// query values, headers, and credentials before constructing it.
	digest := sha256.Sum256([]byte(source + "\n" + endpoint.Scheme + "\n" + host + "\n" + endpoint.EscapedPath() + "\n" + string(number)))
	return hex.EncodeToString(digest[:])
}
