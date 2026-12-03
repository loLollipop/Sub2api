package repository_test

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/codexcandy"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestScheduledCodexConfigRoundTripUsesExistingJSONColumn(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repo := repository.NewScheduledTestPlanRepository(db)
	now := time.Now().UTC()
	config := codexcandy.Config{Mode: "both", Effort: "high", ExpectedModel: "gpt-6-astra"}
	raw, err := json.Marshal(config)
	require.NoError(t, err)
	columns := []string{"id", "account_id", "model_id", "prompt_text", "cron_expression", "enabled", "max_results", "auto_recover", "quality_check_enabled", "quality_provider", "quality_config", "quality_audit_state", "last_run_at", "next_run_at", "created_at", "updated_at"}
	rows := func() *sqlmock.Rows {
		return sqlmock.NewRows(columns).AddRow(1, 2, "alias", "", "*/30 * * * *", true, 20, false, true, codexcandy.Provider, string(raw), `{}`, nil, now, now, now)
	}
	plan := &service.ScheduledTestPlan{AccountID: 2, ModelID: "alias", CronExpression: "*/30 * * * *", Enabled: true, MaxResults: 20, QualityCheckEnabled: true, QualityProvider: codexcandy.Provider, CodexConfig: config, NextRunAt: &now}
	mock.ExpectQuery("INSERT INTO scheduled_test_plans").WithArgs(int64(2), "alias", "", "*/30 * * * *", true, 20, false, true, codexcandy.Provider, string(raw), now).WillReturnRows(rows())
	saved, err := repo.Create(context.Background(), plan)
	require.NoError(t, err)
	require.Equal(t, config, saved.CodexConfig)
	require.True(t, saved.QualityCheckEnabled)
	mock.ExpectQuery("SELECT.*FROM scheduled_test_plans WHERE id").WithArgs(int64(1)).WillReturnRows(rows())
	saved, err = repo.GetByID(context.Background(), 1)
	require.NoError(t, err)
	require.Equal(t, config, saved.CodexConfig)
	require.Empty(t, saved.QualityConfig.BaseURL)
	mock.ExpectQuery("UPDATE scheduled_test_plans").WithArgs(int64(1), "alias", "", "*/30 * * * *", true, 20, false, true, codexcandy.Provider, string(raw), now).WillReturnRows(rows())
	updated, err := repo.Update(context.Background(), saved)
	require.NoError(t, err)
	require.Equal(t, config, updated.CodexConfig)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestScheduledCodexProgressAndCompletionComparePlanVersion(t *testing.T) {
	for _, changed := range []bool{true, false} {
		t.Run(map[bool]string{true: "current version", false: "stale version"}[changed], func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			repo, ok := repository.NewScheduledTestPlanRepository(db).(service.ScheduledCodexRunRepository)
			require.True(t, ok)
			version := time.Now().Add(-time.Minute)
			finished := time.Now()
			next := finished.Add(time.Hour)
			rows := int64(0)
			if changed {
				rows = 1
			}
			state := &service.ChanshuiAuditState{ID: "local-fixture", Status: "running"}
			raw, err := json.Marshal(state)
			require.NoError(t, err)
			guard := regexp.QuoteMeta("WHERE id=$1 AND updated_at=$2 AND enabled=TRUE AND quality_check_enabled=TRUE AND quality_provider='codex_candy'")
			mock.ExpectExec(`UPDATE scheduled_test_plans SET quality_audit_state=\$3\s+`+guard).
				WithArgs(int64(1), version, string(raw)).WillReturnResult(sqlmock.NewResult(0, rows))
			applied, err := repo.SetCodexAudit(context.Background(), 1, version, state)
			require.NoError(t, err)
			require.Equal(t, changed, applied)
			mock.ExpectExec(`UPDATE scheduled_test_plans\s+SET last_run_at=\$3, next_run_at=\$4, quality_audit_state='\{\}'::jsonb, updated_at=NOW\(\)\s+`+guard).
				WithArgs(int64(1), version, finished, next).WillReturnResult(sqlmock.NewResult(0, rows))
			applied, err = repo.CompleteCodexRun(context.Background(), 1, version, finished, next)
			require.NoError(t, err)
			require.Equal(t, changed, applied)
			mock.ExpectExec("UPDATE scheduled_test_plans").WillReturnError(errors.New("database unavailable"))
			applied, err = repo.CompleteCodexRun(context.Background(), 1, version, finished, next)
			require.Error(t, err)
			require.False(t, applied)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
