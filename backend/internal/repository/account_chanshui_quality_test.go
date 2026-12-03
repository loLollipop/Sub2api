package repository

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestChanshuiAccountStateSQLGuardsAndAtomicOutbox(t *testing.T) {
	for _, paused := range []bool{true, false} {
		t.Run(map[bool]string{true: "pause", false: "recover"}[paused], func(t *testing.T) {
			exec := &recordingSQLExecutor{result: rowsAffectedResult(1)}
			repo := newAccountRepositoryWithSQL(nil, exec, nil)
			now := time.Now().UTC()
			changed, err := repo.ApplyChanshuiQualityState(context.Background(), 2, 3, now, paused)
			require.NoError(t, err)
			require.True(t, changed)
			require.Len(t, exec.execQueries, 1, "state and outbox must be one atomic statement")
			q := normalizeSQLWhitespace(exec.execQueries[0])
			require.Contains(t, q, "WITH changed AS ( UPDATE accounts")
			require.Contains(t, q, "INSERT INTO scheduler_outbox")
			require.Contains(t, q, "deleted_at IS NULL AND status='active'")
			require.Contains(t, q, "p.account_id=$1")
			require.Contains(t, q, "p.enabled=TRUE AND p.quality_check_enabled=TRUE")
			require.Contains(t, q, "p.quality_provider IN ('chanshui','codex_candy') AND p.updated_at=$4")
			require.Contains(t, q, "jsonb_typeof(extra->'chanshui_quality_pauses')='object'")
			require.Equal(t, []any{int64(2), int64(3), service.SchedulerOutboxEventAccountChanged, now}, exec.execArgs[0])
			if paused {
				require.Contains(t, q, "schedulable IS TRUE OR")
				require.Contains(t, q, "AND NOT ((")
				require.Contains(t, q, "|| jsonb_build_object($2::bigint::text,true)")
			} else {
				require.Contains(t, q, "? $2::bigint::text")
				require.Contains(t, q, "- $2::bigint::text")
				require.Contains(t, q, "='{}'::jsonb")
				require.Contains(t, q, "THEN TRUE ELSE schedulable END")
				require.Contains(t, q, "auto_pause_on_expired IS NOT TRUE OR expires_at IS NULL OR expires_at>NOW()")
				require.Contains(t, q, "LIKE 'scheduled_quality_check:%' AND temp_unschedulable_until IS NULL")
			}
		})
	}
}

func TestChanshuiAccountStateNoopAndFailure(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &accountRepository{sql: db}
	now := time.Now().UTC()
	mock.ExpectExec("WITH changed AS").WithArgs(int64(2), int64(3), service.SchedulerOutboxEventAccountChanged, now).WillReturnResult(sqlmock.NewResult(0, 0))
	changed, err := repo.ApplyChanshuiQualityState(context.Background(), 2, 3, now, false)
	require.NoError(t, err)
	require.False(t, changed)
	mock.ExpectExec("WITH changed AS").WillReturnError(errors.New("outbox unavailable"))
	changed, err = repo.ApplyChanshuiQualityState(context.Background(), 2, 3, now, true)
	require.Error(t, err)
	require.False(t, changed)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestChanshuiBulkUpdateManualOverrideAndBackgroundRecovery(t *testing.T) {
	for _, manual := range []bool{true, false} {
		for _, enabled := range []bool{true, false} {
			exec := &recordingSQLExecutor{result: rowsAffectedResult(0)}
			repo := newAccountRepositoryWithSQL(nil, exec, nil)
			ctx := context.Background()
			if manual {
				ctx = service.WithAccountSchedulingOverride(ctx)
			}
			require.NoError(t, repo.SetSchedulable(ctx, 2, enabled))
			require.Len(t, exec.execQueries, 1)
			q := normalizeSQLWhitespace(exec.execQueries[0])
			if manual {
				require.Contains(t, q, "- 'chanshui_quality_pauses'")
			} else {
				require.NotContains(t, q, "- 'chanshui_quality_pauses'")
				if enabled {
					require.Contains(t, q, "schedulable = CASE WHEN jsonb_typeof(extra->'chanshui_quality_pauses')='object'")
					require.Contains(t, q, "THEN FALSE ELSE $1 END")
				}
			}
		}
	}
}

func TestChanshuiClearErrorPreservesOwnedPause(t *testing.T) {
	exec := &recordingSQLExecutor{result: rowsAffectedResult(1)}
	repo := newAccountRepositoryWithSQL(nil, exec, nil)
	require.NoError(t, repo.ClearError(context.Background(), 2))
	require.Len(t, exec.execQueries, 1)
	q := normalizeSQLWhitespace(exec.execQueries[0])
	require.Contains(t, q, "status='active',error_message=''")
	require.Contains(t, q, "extra->'chanshui_quality_pauses'<>'{}'::jsonb THEN FALSE ELSE TRUE END")
	require.Contains(t, q, "status='error' AND deleted_at IS NULL")
	require.Contains(t, q, "INSERT INTO scheduler_outbox")
}

func TestChanshuiOwnerScopeDoesNotGrantManualSchedulingIntent(t *testing.T) {
	exec := &recordingSQLExecutor{result: rowsAffectedResult(0)}
	repo := newAccountRepositoryWithSQL(nil, exec, nil)
	require.NoError(t, repo.SetSchedulable(service.WithAccountOwnerScope(context.Background(), 7, 0), 2, true))
	require.Contains(t, exec.execQueries[0], "THEN FALSE ELSE $1 END")
	require.NotContains(t, exec.execQueries[0], "- 'chanshui_quality_pauses'")
}

func TestChanshuiManualStatusOverrideClearsQualityOwners(t *testing.T) {
	exec := &recordingSQLExecutor{result: rowsAffectedResult(0)}
	repo := newAccountRepositoryWithSQL(nil, exec, nil)
	status := service.StatusDisabled
	_, err := repo.BulkUpdate(service.WithAccountSchedulingOverride(context.Background()), []int64{2}, service.AccountBulkUpdate{Status: &status})
	require.NoError(t, err)
	require.Contains(t, exec.execQueries[0], "- 'chanshui_quality_pauses'")
}

func TestChanshuiLockedEditPreservesLatestQualityState(t *testing.T) {
	for _, tc := range []struct {
		name                string
		currentExtra        string
		currentSchedulable  bool
		incomingOwners      bool
		incomingSchedulable bool
		manual              bool
		preserve            bool
		wantOwners          bool
		wantSchedulable     bool
		currentStatus       string
		incomingStatus      string
		wantStatus          string
	}{
		{name: "pause committed after edit loaded", currentExtra: `{"chanshui_quality_pauses":{"3":true}}`, currentSchedulable: false, incomingSchedulable: true, wantOwners: true, wantSchedulable: false},
		{name: "recovery committed after edit loaded", currentExtra: `{}`, currentSchedulable: true, incomingOwners: true, incomingSchedulable: false, wantSchedulable: true},
		{name: "another owner remains", currentExtra: `{"chanshui_quality_pauses":{"4":true}}`, currentSchedulable: false, incomingOwners: true, wantOwners: true, wantSchedulable: false},
		{name: "manual enable clears owners", currentExtra: `{"chanshui_quality_pauses":{"3":true}}`, currentSchedulable: false, incomingOwners: true, incomingSchedulable: true, manual: true, wantSchedulable: true},
		{name: "manual disable clears owners", currentExtra: `{"chanshui_quality_pauses":{"3":true}}`, currentSchedulable: false, incomingOwners: true, manual: true, wantSchedulable: false},
		{name: "unrelated internal update keeps scheduling contract", currentExtra: `{}`, currentSchedulable: true, incomingSchedulable: false, wantSchedulable: false},
		{name: "ordinary edit preserves concurrent manual status disable", currentExtra: `{}`, currentStatus: service.StatusDisabled, incomingStatus: service.StatusActive, wantStatus: service.StatusDisabled, preserve: true, currentSchedulable: true, incomingSchedulable: true, wantSchedulable: true},
		{name: "ordinary edit preserves concurrent manual status enable", currentExtra: `{}`, currentStatus: service.StatusActive, incomingStatus: service.StatusDisabled, wantStatus: service.StatusActive, preserve: true, currentSchedulable: true, incomingSchedulable: true, wantSchedulable: true},
		{name: "explicit status disable keeps requested value", currentExtra: `{}`, currentStatus: service.StatusActive, incomingStatus: service.StatusDisabled, wantStatus: service.StatusDisabled, manual: true},
		{name: "explicit status enable keeps requested value", currentExtra: `{}`, currentStatus: service.StatusDisabled, incomingStatus: service.StatusActive, wantStatus: service.StatusActive, manual: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.currentStatus == "" {
				tc.currentStatus = service.StatusActive
			}
			if tc.incomingStatus == "" {
				tc.incomingStatus = service.StatusActive
			}
			if tc.wantStatus == "" {
				tc.wantStatus = service.StatusActive
			}
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
			t.Cleanup(func() { _ = client.Close() })
			mock.ExpectQuery(`(?s)SELECT.*schedulable.*FOR NO KEY UPDATE`).
				WithArgs(int64(2), service.PlatformOpenAI, service.AccountTypeAPIKey, `{"api_key":"fixture"}`, nil).
				WillReturnRows(sqlmock.NewRows([]string{"identity", "ollama_identity", "proxy", "enabled", "rate_sync", "snapshot", "session", "auto", "ollama_snapshot", "current_extra", "custom_usage_secrets", "schedulable", "status"}).
					AddRow(true, false, true, nil, nil, nil, nil, nil, nil, []byte(tc.currentExtra), nil, tc.currentSchedulable, tc.currentStatus))
			account := &service.Account{ID: 2, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "fixture"}, Extra: map[string]any{"edited_setting": true}, Schedulable: tc.incomingSchedulable, Status: tc.incomingStatus}
			if tc.incomingOwners {
				account.Extra[service.ChanshuiQualityPausesExtraKey] = map[string]any{"3": true}
			}
			ctx := context.Background()
			if tc.manual {
				ctx = service.WithAccountSchedulingOverride(ctx)
			} else if tc.preserve {
				ctx = service.WithAccountSchedulingPreserved(ctx)
			}
			extra, err := lockAndMergeAccountProbeExtra(ctx, client, account, nil, nil)
			require.NoError(t, err)
			require.Equal(t, tc.wantSchedulable, account.Schedulable)
			require.Equal(t, tc.wantStatus, account.Status)
			_, hasOwners := extra[service.ChanshuiQualityPausesExtraKey]
			require.Equal(t, tc.wantOwners, hasOwners)
			if tc.wantOwners {
				var current map[string]any
				require.NoError(t, json.Unmarshal([]byte(tc.currentExtra), &current))
				require.Equal(t, current[service.ChanshuiQualityPausesExtraKey], extra[service.ChanshuiQualityPausesExtraKey])
			}
			require.Equal(t, true, extra["edited_setting"])
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
