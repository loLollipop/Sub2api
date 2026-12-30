package repository

import (
	"context"
	"encoding/json"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	dbaccount "github.com/Wei-Shaw/sub2api/ent/account"
	dbpredicate "github.com/Wei-Shaw/sub2api/ent/predicate"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

type accountUpstreamListRow struct {
	ID                int64  `json:"id"`
	BaseURL           string `json:"base_url"`
	ChatCompletions   string `json:"chat_completions"`
	Responses         string `json:"responses"`
	BillingSite       string `json:"billing_site"`
	Balance           string `json:"balance"`
	LegacyBalanceData string `json:"legacy_balance_data"`
}

func (row accountUpstreamListRow) upstreamHost() string {
	var candidates [4]string
	for i, value := range [...]string{row.BaseURL, row.ChatCompletions, row.Responses, row.BillingSite} {
		// Keep the JSON type to distinguish a URL string from other values.
		_ = json.Unmarshal([]byte(value), &candidates[i])
	}
	return service.FirstAccountUpstreamHost(candidates[:]...)
}

type accountUpstreamBalanceData struct {
	Unlimited     json.RawMessage `json:"unlimited"`
	Remaining     json.RawMessage `json:"remaining"`
	WalletBalance json.RawMessage `json:"wallet_balance"`
}

func (row accountUpstreamListRow) hasUpstreamBalance() bool {
	var balance struct {
		Status string                     `json:"status"`
		Data   accountUpstreamBalanceData `json:"data"`
	}
	if row.Balance != "" && row.Balance != "null" {
		if err := json.Unmarshal([]byte(row.Balance), &balance); err != nil {
			return false
		}
	} else if err := json.Unmarshal([]byte(row.LegacyBalanceData), &balance.Data); err != nil {
		return false
	}
	if balance.Status == "unsupported" {
		return false
	}
	isNumber := func(value json.RawMessage) bool {
		var number *float64
		return json.Unmarshal(value, &number) == nil && number != nil
	}
	unlimited := string(balance.Data.Unlimited)
	return isNumber(balance.Data.WalletBalance) ||
		(unlimited != "true" && unlimited != `"true"` && isNumber(balance.Data.Remaining))
}

// readAccountUpstreamListRows projects only the URL and balance fields needed
// for grouping. The same scoped Ent query is used for the catalog and list.
func readAccountUpstreamListRows(ctx context.Context, query *dbent.AccountQuery, includeHost, includeBalance bool) ([]accountUpstreamListRow, error) {
	project := query.Clone().Select(dbaccount.FieldID)
	if includeHost {
		project.Aggregate(func(s *entsql.Selector) string {
			credentials := s.C(dbaccount.FieldCredentials)
			extra := s.C(dbaccount.FieldExtra)
			return accountUpstreamProjection(credentials+" -> 'base_url'", "base_url") + ", " +
				accountUpstreamProjection(credentials+" -> 'api_base_urls' -> 'chat_completions'", "chat_completions") + ", " +
				accountUpstreamProjection(credentials+" -> 'api_base_urls' -> 'responses'", "responses") + ", " +
				accountUpstreamProjection(extra+" -> 'upstream_billing_site'", "billing_site")
		})
	}
	if includeBalance {
		project.Aggregate(func(s *entsql.Selector) string {
			extra := s.C(dbaccount.FieldExtra)
			return accountUpstreamProjection(extra+" -> 'upstream_billing_probe' -> 'balance'", "balance") + ", " +
				accountUpstreamProjection(extra+" -> 'upstream_billing_probe' -> 'data'", "legacy_balance_data")
		})
	}
	var rows []accountUpstreamListRow
	if err := project.Scan(ctx, &rows); err != nil {
		return nil, err
	}
	return rows, nil
}

func accountUpstreamProjection(jsonExpr, alias string) string {
	return "COALESCE(CAST(" + jsonExpr + " AS TEXT), '') AS " + alias
}

func applyAccountUpstreamListFilters(ctx context.Context, query *dbent.AccountQuery) (*dbent.AccountQuery, error) {
	upstreamHost := service.AccountListUpstreamHostFromContext(ctx)
	hasBalance := service.AccountListHasUpstreamBalanceFromContext(ctx)
	if upstreamHost == "" && !hasBalance {
		return query, nil
	}
	if hasBalance {
		query.Where(dbaccount.TypeEQ(service.AccountTypeAPIKey))
	}
	rows, err := readAccountUpstreamListRows(ctx, query, upstreamHost != "", hasBalance)
	if err != nil {
		return nil, err
	}
	applyHost := upstreamHost != ""
	if upstreamHost == service.AccountListUpstreamHostDefaultFilter {
		upstreamHost = ""
	}
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		if applyHost && row.upstreamHost() != upstreamHost || hasBalance && !row.hasUpstreamBalance() {
			continue
		}
		ids = append(ids, row.ID)
	}
	return query.Where(accountUpstreamListIDs(ids)), nil
}

func accountUpstreamListIDs(ids []int64) dbpredicate.Account {
	if len(ids) == 0 {
		return dbaccount.IDIn()
	}
	return func(s *entsql.Selector) {
		s.Where(entsql.P(func(b *entsql.Builder) {
			b.Ident(s.C(dbaccount.FieldID))
			if s.Dialect() == dialect.Postgres {
				b.WriteString(" = ANY(").Arg(pq.Array(ids)).WriteString(")")
			} else {
				// SQLite is used in repository tests. One JSON parameter also
				// avoids hitting SQLite's bind-variable count with many rows.
				encoded, _ := json.Marshal(ids)
				b.WriteString(" IN (SELECT value FROM json_each(").Arg(string(encoded)).WriteString("))")
			}
		}))
	}
}

func (r *accountRepository) ListUpstreamHostsWithFilters(ctx context.Context, platform, accountType, status, search string, groupID int64, privacyMode string) ([]service.AccountUpstreamHostSummary, error) {
	query := r.applyAccountOwnerScope(ctx, r.accountListFilteredQuery(platform, accountType, status, search, groupID, privacyMode))
	hasBalance := service.AccountListHasUpstreamBalanceFromContext(ctx)
	if hasBalance {
		query.Where(dbaccount.TypeEQ(service.AccountTypeAPIKey))
	}
	rows, err := readAccountUpstreamListRows(ctx, query, true, hasBalance)
	if err != nil {
		return nil, err
	}
	counts := make(map[string]int64)
	for _, row := range rows {
		if !hasBalance || row.hasUpstreamBalance() {
			counts[row.upstreamHost()]++
		}
	}
	return service.BuildAccountUpstreamHostSummaries(counts), nil
}
