package repository

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	dbaccount "github.com/Wei-Shaw/sub2api/ent/account"
	"github.com/Wei-Shaw/sub2api/ent/enttest"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

func TestAccountRepositoryUpstreamHostScopeAndPagination(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", "file:account_upstream_hosts?mode=memory&cache=shared")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	db.SetMaxOpenConns(1)
	_, err = db.Exec("PRAGMA foreign_keys = ON")
	require.NoError(t, err)
	client := enttest.NewClient(t, enttest.WithOptions(dbent.Driver(entsql.OpenDB(dialect.SQLite, db))))
	t.Cleanup(func() { require.NoError(t, client.Close()) })
	_, err = db.Exec("ALTER TABLE accounts ADD COLUMN created_by BIGINT")
	require.NoError(t, err)

	create := func(name, accountType string, owner int64, credentials, extra map[string]any, deleted bool) int64 {
		t.Helper()
		builder := client.Account.Create().
			SetName(name).SetPlatform(service.PlatformOpenAI).SetType(accountType).
			SetCredentials(credentials).SetExtra(extra)
		if deleted {
			builder.SetDeletedAt(time.Now())
		}
		account, err := builder.Save(ctx)
		require.NoError(t, err)
		_, err = db.Exec("UPDATE accounts SET created_by = ? WHERE id = ?", owner, account.ID)
		require.NoError(t, err)
		return account.ID
	}
	relay := map[string]any{"base_url": "https://user:pass@RELAY.example.com.:443/v1?secret=x"}
	fallback := map[string]any{
		"base_url":      "not a valid URL",
		"api_base_urls": map[string]any{"responses": "https://relay.example.com/v1"},
	}
	balance := map[string]any{"upstream_billing_probe": map[string]any{
		"balance": map[string]any{"data": map[string]any{"remaining": 0}},
	}}
	first := create("first", service.AccountTypeAPIKey, 2, relay, balance, false)
	second := create("second", service.AccountTypeAPIKey, 2, fallback, nil, false)
	defaultID := create("default", service.AccountTypeOAuth, 2, nil, balance, false)
	create("another owner", service.AccountTypeAPIKey, 3, relay, nil, false)
	create("deleted fixture", service.AccountTypeAPIKey, 2, relay, nil, true)

	ctx = service.WithAccountOwnerScope(ctx, 2, 1)
	repo := &accountRepository{client: client}
	list := func(ctx context.Context) *dbent.AccountQuery {
		t.Helper()
		query := repo.applyAccountOwnerScope(ctx, repo.accountListFilteredQuery(service.PlatformOpenAI, "", "", "", 0, ""))
		filtered, err := applyAccountUpstreamListFilters(ctx, query)
		require.NoError(t, err)
		return filtered
	}
	relayCtx := service.WithAccountListUpstreamHost(ctx, "relay.example.com")
	query := list(relayCtx).Order(dbent.Asc(dbaccount.FieldID))
	require.Equal(t, 2, query.Clone().CountX(relayCtx))
	require.Equal(t, []int64{first}, query.Clone().Limit(1).IDsX(relayCtx))
	require.Equal(t, []int64{second}, query.Clone().Offset(1).Limit(1).IDsX(relayCtx))
	defaultCtx := service.WithAccountListUpstreamHost(ctx, service.AccountListUpstreamHostDefaultFilter)
	require.Equal(t, []int64{defaultID}, list(defaultCtx).IDsX(defaultCtx))

	items, err := repo.ListUpstreamHostsWithFilters(relayCtx, service.PlatformOpenAI, "", "", "", 0, "")
	require.NoError(t, err)
	require.Equal(t, []service.AccountUpstreamHostSummary{
		{Key: "relay.example.com", Host: "relay.example.com", AccountCount: 2},
		{Key: service.AccountListUpstreamHostDefaultFilter, IsDefault: true, AccountCount: 1},
	}, items)
	balanceCtx := service.WithAccountListHasUpstreamBalance(ctx, true)
	require.Equal(t, []int64{first}, list(balanceCtx).IDsX(balanceCtx))
	items, err = repo.ListUpstreamHostsWithFilters(balanceCtx, service.PlatformOpenAI, "", "", "", 0, "")
	require.NoError(t, err)
	require.Equal(t, []service.AccountUpstreamHostSummary{
		{Key: "relay.example.com", Host: "relay.example.com", AccountCount: 1},
	}, items)
}
