package service

import (
	"context"
	"net"
	"net/netip"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/net/idna"
)

// AccountListUpstreamHostDefaultFilter selects accounts that have no custom
// upstream base URL (for example OAuth/Bedrock accounts or unset API-key URLs).
const AccountListUpstreamHostDefaultFilter = "__default__"

// AccountUpstreamHostSummary describes one canonical upstream host bucket for
// the admin accounts upstream-grouping quick-locate selector. It exposes only
// the canonical host key (never raw URLs with userinfo/query or credentials)
// and aggregate account count.
type AccountUpstreamHostSummary struct {
	Key          string `json:"key"`
	Host         string `json:"host"`
	IsDefault    bool   `json:"is_default"`
	AccountCount int64  `json:"account_count"`
}

// AccountUpstreamHostsRepository is a read-only repository capability for
// aggregating distinct canonical upstream host buckets across matching accounts
// without loading full account rows or decrypting credentials.
type AccountUpstreamHostsRepository interface {
	ListUpstreamHostsWithFilters(ctx context.Context, platform, accountType, status, search string, groupID int64, privacyMode string) ([]AccountUpstreamHostSummary, error)
}

// BuildAccountUpstreamHostSummaries normalizes raw count keys into sorted
// canonical upstream host summaries: custom upstreams first (account_count desc,
// host asc), followed by the __default__ bucket last.
func BuildAccountUpstreamHostSummaries(counts map[string]int64) []AccountUpstreamHostSummary {
	if len(counts) == 0 {
		return []AccountUpstreamHostSummary{}
	}
	merged := make(map[string]int64, len(counts))
	for rawKey, count := range counts {
		if count <= 0 {
			continue
		}
		trimmed := strings.TrimSpace(rawKey)
		if trimmed == "" || strings.EqualFold(trimmed, AccountListUpstreamHostDefaultFilter) {
			merged[AccountListUpstreamHostDefaultFilter] += count
			continue
		}
		canonical := NormalizeAccountUpstreamHostDisplay(trimmed)
		if canonical == "" {
			merged[AccountListUpstreamHostDefaultFilter] += count
			continue
		}
		merged[canonical] += count
	}
	items := make([]AccountUpstreamHostSummary, 0, len(merged))
	for key, count := range merged {
		if key == AccountListUpstreamHostDefaultFilter {
			items = append(items, AccountUpstreamHostSummary{
				Key:          AccountListUpstreamHostDefaultFilter,
				Host:         "",
				IsDefault:    true,
				AccountCount: count,
			})
			continue
		}
		items = append(items, AccountUpstreamHostSummary{
			Key:          key,
			Host:         key,
			IsDefault:    false,
			AccountCount: count,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].IsDefault != items[j].IsDefault {
			return !items[i].IsDefault
		}
		if items[i].AccountCount != items[j].AccountCount {
			return items[i].AccountCount > items[j].AccountCount
		}
		return items[i].Host < items[j].Host
	})
	return items
}

type accountListUpstreamHostContextKey struct{}
type accountListHasUpstreamBalanceContextKey struct{}

// NormalizeAccountUpstreamHostFilter canonicalizes an admin account-list
// upstream_host filter into a lowercase host (with non-default port if any),
// AccountListUpstreamHostDefaultFilter, or empty string when blank/invalid.
func NormalizeAccountUpstreamHostFilter(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 255 {
		return ""
	}
	if strings.EqualFold(trimmed, AccountListUpstreamHostDefaultFilter) {
		return AccountListUpstreamHostDefaultFilter
	}
	if strings.ContainsAny(trimmed, "\\") || strings.ContainsFunc(trimmed, unicode.IsSpace) {
		return ""
	}

	if strings.Contains(trimmed, "://") {
		parsed, err := url.Parse(trimmed)
		if err != nil || parsed.Hostname() == "" {
			return ""
		}
		scheme := strings.ToLower(strings.TrimSpace(parsed.Scheme))
		if scheme != "http" && scheme != "https" {
			return ""
		}
		return formatCanonicalUpstreamHost(parsed.Hostname(), parsed.Port(), scheme)
	}

	// A bare host key may include the explicit port from a non-default scheme.
	if strings.ContainsAny(trimmed, "/?#\\@") {
		return ""
	}
	parsed, err := url.Parse("https://" + trimmed)
	if err != nil || parsed.Hostname() == "" {
		return ""
	}
	return formatCanonicalUpstreamHost(parsed.Hostname(), parsed.Port(), "")
}

// NormalizeAccountUpstreamHostDisplay canonicalizes a raw upstream URL/host into a safe
// lowercase host[:port] suitable for admin/subsite-self-operated display. It strips
// scheme, userinfo, path, query, fragment, and default ports, and never returns the
// sentinel AccountListUpstreamHostDefaultFilter.
func NormalizeAccountUpstreamHostDisplay(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, AccountListUpstreamHostDefaultFilter) {
		return ""
	}
	if i := strings.Index(trimmed, "://"); i >= 0 {
		// The URL path or query can contain long opaque values. Only the authority
		// is needed for grouping.
		if end := strings.IndexAny(trimmed[i+3:], "/?#"); end >= 0 {
			trimmed = trimmed[:i+3+end]
		}
	}
	normalized := NormalizeAccountUpstreamHostFilter(trimmed)
	if normalized == "" || normalized == AccountListUpstreamHostDefaultFilter {
		return ""
	}
	return normalized
}

// FirstAccountUpstreamHost returns the first valid canonical host from candidate
// account URLs in precedence order.
func FirstAccountUpstreamHost(candidates ...string) string {
	for _, raw := range candidates {
		if host := NormalizeAccountUpstreamHostDisplay(raw); host != "" {
			return host
		}
	}
	return ""
}

// ExtractAccountUpstreamHostDisplay reads the allowlisted account URL fields
// in the same order as the account-list projection.
func ExtractAccountUpstreamHostDisplay(acc *Account) string {
	if acc == nil {
		return ""
	}
	baseURL, _ := acc.Credentials["base_url"].(string)
	billingSite, _ := acc.Extra["upstream_billing_site"].(string)
	var chat, responses string
	switch candidates := acc.Credentials["api_base_urls"].(type) {
	case map[string]any:
		chat, _ = candidates["chat_completions"].(string)
		responses, _ = candidates["responses"].(string)
	case map[string]string:
		chat, responses = candidates["chat_completions"], candidates["responses"]
	}
	return FirstAccountUpstreamHost(baseURL, chat, responses, billingSite)
}

func formatCanonicalUpstreamHost(hostname, port, scheme string) string {
	host := strings.TrimRight(strings.ToLower(hostname), ".")
	if address, err := netip.ParseAddr(host); err == nil && address.Zone() == "" {
		host = address.String()
	} else {
		ascii, err := idna.Lookup.ToASCII(host)
		if err != nil || ascii == "" || len(ascii) > 253 || strings.ContainsFunc(ascii, func(r rune) bool {
			valid := r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '.'
			return !valid
		}) {
			return ""
		}
		host = ascii
		for _, label := range strings.Split(host, ".") {
			if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
				return ""
			}
		}
	}
	if port != "" {
		number, err := strconv.ParseUint(port, 10, 16)
		if err != nil || number == 0 {
			return ""
		}
		if (scheme != "https" || number != 443) && (scheme != "http" || number != 80) {
			return net.JoinHostPort(host, strconv.FormatUint(number, 10))
		}
	}
	if strings.Contains(host, ":") {
		return "[" + host + "]"
	}
	return host
}

// WithAccountListUpstreamHost attaches a normalized upstream_host filter to ctx
// for read-only account list queries.
func WithAccountListUpstreamHost(ctx context.Context, host string) context.Context {
	normalized := NormalizeAccountUpstreamHostFilter(host)
	if normalized == "" {
		return ctx
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, accountListUpstreamHostContextKey{}, normalized)
}

// AccountListUpstreamHostFromContext returns the normalized upstream_host
// filter attached to ctx, or empty string if none is set.
func AccountListUpstreamHostFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	host, _ := ctx.Value(accountListUpstreamHostContextKey{}).(string)
	return host
}

// WithoutAccountListUpstreamHost clears any upstream_host filter from ctx so
// upstream-host catalog queries list all sibling upstreams within the remaining
// active filters.
func WithoutAccountListUpstreamHost(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	if AccountListUpstreamHostFromContext(ctx) == "" {
		return ctx
	}
	return context.WithValue(ctx, accountListUpstreamHostContextKey{}, "")
}

// WithAccountListHasUpstreamBalance attaches a filter restricting account-list,
// query results to API-key accounts that have a
// valid numeric upstream balance snapshot.
func WithAccountListHasUpstreamBalance(ctx context.Context, hasBalance bool) context.Context {
	if !hasBalance {
		return ctx
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, accountListHasUpstreamBalanceContextKey{}, true)
}

// AccountListHasUpstreamBalanceFromContext reports whether ctx restricts account
// list queries to accounts with a numeric upstream balance.
func AccountListHasUpstreamBalanceFromContext(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	hasBalance, _ := ctx.Value(accountListHasUpstreamBalanceContextKey{}).(bool)
	return hasBalance
}
