package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/codexcandy"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestGroupCodexPlansListsSavedSchedulesByModelAndOwner(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	repo := NewScheduledTestPlanRepository(db)
	ctx := service.WithAccountOwnerScope(context.Background(), 7, 9)

	mock.ExpectQuery(`SELECT p.model_id, p.cron_expression, COUNT\(\*\).*ag.group_id = \$1.*a.created_by = \$2.*synthetic_ui_test.*p.quality_check_enabled AND p.quality_provider = 'codex_candy'.*GROUP BY p.model_id, p.cron_expression`).
		WithArgs(int64(43), int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"model_id", "cron_expression", "count", "candy_count", "effort"}).
			AddRow("gpt-6.1-sol", "@every 2h", 127, 125, "medium").
			AddRow("other-model", "*/30 * * * *", 2, 0, ""))

	schedules, err := repo.ListGroupCodexSchedules(ctx, 43)
	require.NoError(t, err)
	require.Equal(t, []service.GroupCodexSchedule{
		{ModelID: "gpt-6.1-sol", CronExpression: "@every 2h", PlanCount: 127, CandyPlanCount: 125, CandyEffort: "medium"},
		{ModelID: "other-model", CronExpression: "*/30 * * * *", PlanCount: 2},
	}, schedules)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGroupCodexPlansPreviewDoesNotWrite(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	repo := NewScheduledTestPlanRepository(db)
	plan, err := service.NewGroupCodexPlan("gpt-6.3-astra", "*/30 * * * *", codexcandy.Config{})
	require.NoError(t, err)
	ctx := service.WithAccountOwnerScope(context.Background(), 7, 9)

	mock.ExpectQuery(`SELECT a.id .*a.created_by = \$3\) ORDER BY a.id$`).
		WithArgs(pq.Array([]int64{11, 12, 18}), int64(43), int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(11).AddRow(12))
	mock.ExpectQuery(`SELECT candidate.account_id.*p.quality_check_enabled`).
		WithArgs(pq.Array([]int64{11, 12}), plan.ModelID).
		WillReturnRows(sqlmock.NewRows([]string{"account_id"}).AddRow(12))

	counts, err := repo.CreateGroupCodexPlans(ctx, 43, []int64{11, 12, 18}, plan, false, "")
	require.NoError(t, err)
	require.Len(t, counts.Confirmation, 64)
	require.Equal(t, service.GroupCodexPlanCounts{Eligible: 2, Existing: 1, Confirmation: counts.Confirmation}, counts)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGroupCodexPlansApplyIsAtomicAndSkipsExistingPlans(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	repo := NewScheduledTestPlanRepository(db)
	plan, err := service.NewGroupCodexPlan("gpt-6.3-astra", "*/30 * * * *", codexcandy.Config{})
	require.NoError(t, err)
	ids := []int64{11, 12}
	config, err := marshalScheduledQualityConfig(plan)
	require.NoError(t, err)
	confirmation, err := groupCodexConfirmation(43, []int64{12}, plan, config)
	require.NoError(t, err)
	expectScope := func(missing int64) {
		mock.ExpectBegin()
		mock.ExpectQuery("account_group_live_group_lock").
			WithArgs(pq.Array([]int64{43})).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(43))
		mock.ExpectQuery("ORDER BY a.id FOR UPDATE OF a FOR SHARE OF ag").
			WithArgs(pq.Array(ids), int64(43), int64(0)).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(11).AddRow(12))
		mock.ExpectQuery(`SELECT candidate.account_id.*WHERE NOT EXISTS`).
			WithArgs(pq.Array(ids), plan.ModelID).
			WillReturnRows(sqlmock.NewRows([]string{"account_id"}).AddRow(missing))
	}
	expectInsert := func() *sqlmock.ExpectedExec {
		expectScope(12)
		return mock.ExpectExec(`INSERT INTO scheduled_test_plans .*WHERE NOT EXISTS .*p.model_id = \$2::varchar AND p.quality_check_enabled`).
			WithArgs(pq.Array([]int64{12}), plan.ModelID, plan.PromptText, plan.CronExpression, true, 50,
				false, true, "codex_candy", `{"mode":"candy","effort":"low","expected_model":""}`, plan.NextRunAt)
	}
	expectInsert().WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	counts, err := repo.CreateGroupCodexPlans(context.Background(), 43, ids, plan, false, confirmation)
	require.NoError(t, err)
	require.Equal(t, service.GroupCodexPlanCounts{Eligible: 2, Existing: 1, Created: 1}, counts)

	// The number of new plans is unchanged, but the previewed account changed.
	expectScope(11)
	mock.ExpectRollback()
	_, err = repo.CreateGroupCodexPlans(context.Background(), 43, ids, plan, false, confirmation)
	require.Equal(t, "GROUP_CODEX_PREVIEW_CHANGED", infraerrors.Reason(err))

	insertErr := errors.New("insert failed")
	expectInsert().WillReturnError(insertErr)
	mock.ExpectRollback()
	_, err = repo.CreateGroupCodexPlans(context.Background(), 43, ids, plan, false, confirmation)
	require.ErrorIs(t, err, insertErr)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGroupCodexPlansUpdateIntervalInPlace(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	repo := NewScheduledTestPlanRepository(db)
	plan, err := service.NewGroupCodexPlanEdit("gpt-6.1-sol", "@every 2h", "")
	require.NoError(t, err)
	ctx := service.WithAccountOwnerScope(context.Background(), 7, 9)
	ids := []int64{11, 12, 13}

	expectScope := func(apply bool, oldSchedule string) {
		accountQuery := `a.deleted_at IS NULL AND \(\$3::bigint = 0 OR a.created_by = \$3\) ORDER BY a.id`
		planQuery := `SELECT p.id, p.cron_expression, .*p.quality_check_enabled AND p.quality_provider = 'codex_candy' ORDER BY p.id`
		if apply {
			mock.ExpectBegin()
			mock.ExpectQuery(`account_group_live_group_lock`).WithArgs(pq.Array([]int64{43})).
				WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(43))
			accountQuery += ` FOR UPDATE OF a FOR SHARE OF ag`
			planQuery += ` FOR UPDATE OF p`
		}
		mock.ExpectQuery(accountQuery+`$`).WithArgs(pq.Array(ids), int64(43), int64(7)).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(11).AddRow(12))
		mock.ExpectQuery(planQuery+`$`).WithArgs(pq.Array(ids[:2]), plan.ModelID).
			WillReturnRows(sqlmock.NewRows([]string{"id", "cron_expression", "effort"}).
				AddRow(54, oldSchedule, "").AddRow(55, plan.CronExpression, "low"))
	}

	expectScope(false, "*/30 * * * *")
	preview, err := repo.CreateGroupCodexPlans(ctx, 43, ids, plan, true, "")
	require.NoError(t, err)
	require.Len(t, preview.Confirmation, 64)
	require.Equal(t, service.GroupCodexPlanCounts{Eligible: 2, Existing: 2, Updatable: 1, IntervalUpdatable: 1, Confirmation: preview.Confirmation}, preview)

	expectScope(true, "@every 45m")
	mock.ExpectRollback()
	_, err = repo.CreateGroupCodexPlans(ctx, 43, ids, plan, true, preview.Confirmation)
	require.Equal(t, "GROUP_CODEX_PREVIEW_CHANGED", infraerrors.Reason(err))

	expectScope(true, "*/30 * * * *")
	mock.ExpectExec(`UPDATE scheduled_test_plans SET cron_expression = COALESCE.*quality_audit_state = '\{\}'::jsonb, updated_at = clock_timestamp\(\) WHERE id = ANY\(\$1\)$`).
		WithArgs(pq.Array([]int64{54}), plan.CronExpression, plan.NextRunAt, pq.Array([]int64(nil)), "").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	result, err := repo.CreateGroupCodexPlans(ctx, 43, ids, plan, true, preview.Confirmation)
	require.NoError(t, err)
	require.Equal(t, service.GroupCodexPlanCounts{Eligible: 2, Existing: 2, Updatable: 1, Updated: 1, IntervalUpdatable: 1}, result)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGroupCodexPlansUpdateEffortWithoutChangingSchedules(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	repo := NewScheduledTestPlanRepository(db)
	plan, err := service.NewGroupCodexPlanEdit("gpt-6.1-sol", "", "high")
	require.NoError(t, err)
	ctx := context.Background()
	ids := []int64{11, 12, 13}

	expectScope := func(apply bool, oldEffort string) {
		accountQuery := "ORDER BY a.id"
		planQuery := "ORDER BY p.id"
		if apply {
			mock.ExpectBegin()
			mock.ExpectQuery(`account_group_live_group_lock`).WithArgs(pq.Array([]int64{43})).
				WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(43))
			accountQuery += " FOR UPDATE OF a FOR SHARE OF ag"
			planQuery += " FOR UPDATE OF p"
		}
		mock.ExpectQuery(accountQuery+`$`).WithArgs(pq.Array(ids), int64(43), int64(0)).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(11).AddRow(12).AddRow(13))
		mock.ExpectQuery(planQuery+`$`).WithArgs(pq.Array(ids), plan.ModelID).
			WillReturnRows(sqlmock.NewRows([]string{"id", "cron_expression", "effort"}).
				AddRow(54, "35 9 * * *", oldEffort).AddRow(55, "@every 2h", "").AddRow(56, "@every 30m", "high"))
	}

	expectScope(false, "low")
	preview, err := repo.CreateGroupCodexPlans(ctx, 43, ids, plan, true, "")
	require.NoError(t, err)
	require.Equal(t, service.GroupCodexPlanCounts{
		Eligible: 3, Existing: 3, Updatable: 1, EffortUpdatable: 1, EffortSkipped: 1, Confirmation: preview.Confirmation,
	}, preview)

	expectScope(true, "medium")
	mock.ExpectRollback()
	_, err = repo.CreateGroupCodexPlans(ctx, 43, ids, plan, true, preview.Confirmation)
	require.Equal(t, "GROUP_CODEX_PREVIEW_CHANGED", infraerrors.Reason(err))

	expectScope(true, "low")
	mock.ExpectExec(`UPDATE scheduled_test_plans SET cron_expression = COALESCE.*next_run_at = CASE.*ELSE next_run_at END.*jsonb_set.*'\{effort\}', to_jsonb\(\$5::text\).*WHERE id = ANY\(\$1\)$`).
		WithArgs(pq.Array([]int64{54}), "", nil, pq.Array([]int64{54}), "high").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	result, err := repo.CreateGroupCodexPlans(ctx, 43, ids, plan, true, preview.Confirmation)
	require.NoError(t, err)
	require.Equal(t, 1, result.Updated)
	require.NoError(t, mock.ExpectationsWereMet())
}
