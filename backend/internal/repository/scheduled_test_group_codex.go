package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

const groupCodexPlanExists = `EXISTS (
	SELECT 1 FROM scheduled_test_plans p
	WHERE p.account_id = candidate.account_id AND p.model_id = $2::varchar AND p.quality_check_enabled
)`

const groupCodexQualityPlans = `p.quality_check_enabled AND p.quality_provider = 'codex_candy'`
const groupCodexCandyEffort = `CASE
	WHEN COALESCE(NULLIF(p.quality_config->>'mode', ''), 'candy') IN ('candy', 'both')
	THEN COALESCE(NULLIF(p.quality_config->>'effort', ''), 'low')
	ELSE NULL END`

func (r *scheduledTestPlanRepository) ListGroupCodexSchedules(ctx context.Context, groupID int64) ([]service.GroupCodexSchedule, error) {
	ownerID, fullPool, scoped := service.AccountOwnerScopeDetail(ctx)
	if !scoped || fullPool {
		ownerID = 0
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT p.model_id, p.cron_expression, COUNT(*), COUNT(`+groupCodexCandyEffort+`),
		       CASE WHEN COUNT(DISTINCT `+groupCodexCandyEffort+`) = 1 THEN MIN(`+groupCodexCandyEffort+`) ELSE '' END
		FROM scheduled_test_plans p
		JOIN accounts a ON a.id = p.account_id
		JOIN account_groups ag ON ag.account_id = a.id AND ag.group_id = $1
		JOIN groups g ON g.id = ag.group_id AND g.deleted_at IS NULL
		WHERE a.deleted_at IS NULL AND ($2::bigint = 0 OR a.created_by = $2)
		  AND (a.extra->'synthetic_ui_test') IS DISTINCT FROM 'true'::jsonb
		  AND `+groupCodexQualityPlans+`
		GROUP BY p.model_id, p.cron_expression
		ORDER BY p.model_id, p.cron_expression`, groupID, ownerID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	schedules := make([]service.GroupCodexSchedule, 0)
	for rows.Next() {
		var schedule service.GroupCodexSchedule
		if err := rows.Scan(&schedule.ModelID, &schedule.CronExpression, &schedule.PlanCount, &schedule.CandyPlanCount, &schedule.CandyEffort); err != nil {
			return nil, err
		}
		schedules = append(schedules, schedule)
	}
	return schedules, rows.Err()
}

func (r *scheduledTestPlanRepository) CreateGroupCodexPlans(ctx context.Context, groupID int64, accountIDs []int64, plan *service.ScheduledTestPlan, updateExisting bool, confirmation string) (service.GroupCodexPlanCounts, error) {
	var counts service.GroupCodexPlanCounts
	preview := confirmation == ""
	var db sqlExecutor = r.db
	var tx *sql.Tx
	if !preview {
		var err error
		tx, err = r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
		if err != nil {
			return counts, err
		}
		defer func() { _ = tx.Rollback() }()
		if err := lockLiveGroups(ctx, tx, []int64{groupID}); err != nil {
			return counts, err
		}
		db = tx
	}

	ids, err := groupCodexCandidates(ctx, db, groupID, accountIDs, updateExisting, !preview)
	if err != nil {
		return counts, err
	}
	if updateExisting {
		return updateGroupCodexPlans(ctx, db, tx, groupID, ids, plan, confirmation)
	}
	missing, err := readGroupCodexAccountIDs(ctx, db, `
		SELECT candidate.account_id FROM unnest($1::bigint[]) AS candidate(account_id)
		WHERE NOT `+groupCodexPlanExists+` ORDER BY candidate.account_id`, pq.Array(ids), plan.ModelID)
	if err != nil {
		return counts, err
	}
	config, err := marshalScheduledQualityConfig(plan)
	if err != nil {
		return counts, err
	}
	scope, err := groupCodexConfirmation(groupID, missing, plan, config)
	if err != nil {
		return counts, err
	}
	counts.Eligible = len(ids)
	counts.Existing = len(ids) - len(missing)
	if preview {
		counts.Confirmation = scope
		return counts, nil
	}
	if scope != confirmation {
		return counts, groupCodexPreviewChanged()
	}
	tag, err := db.ExecContext(ctx, `
		INSERT INTO scheduled_test_plans
			(account_id, model_id, prompt_text, cron_expression, enabled, max_results,
			 auto_recover, quality_check_enabled, quality_provider, quality_config, next_run_at, created_at, updated_at)
		SELECT candidate.account_id, $2::varchar, $3, $4, $5, $6, $7, $8, $9, $10, $11, NOW(), NOW()
		FROM unnest($1::bigint[]) AS candidate(account_id)
		WHERE NOT `+groupCodexPlanExists,
		pq.Array(missing), plan.ModelID, plan.PromptText, plan.CronExpression, plan.Enabled, plan.MaxResults,
		plan.AutoRecover, plan.QualityCheckEnabled, plan.QualityProvider, string(config), plan.NextRunAt)
	if err != nil {
		return counts, err
	}
	created, err := tag.RowsAffected()
	if err != nil {
		return counts, err
	}
	if err := tx.Commit(); err != nil {
		return service.GroupCodexPlanCounts{}, err
	}
	counts.Created = int(created)
	counts.Existing = counts.Eligible - counts.Created
	return counts, nil
}

func groupCodexConfirmation(groupID int64, accountIDs []int64, plan *service.ScheduledTestPlan, config []byte) (string, error) {
	return hashGroupCodexScope(struct {
		GroupID    int64
		AccountIDs []int64
		Model      string
		Cron       string
		Config     json.RawMessage
	}{groupID, accountIDs, plan.ModelID, plan.CronExpression, config})
}

func hashGroupCodexScope(scope any) (string, error) {
	payload, err := json.Marshal(scope)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:]), nil
}

func groupCodexPreviewChanged() error {
	return infraerrors.Conflict("GROUP_CODEX_PREVIEW_CHANGED", "Group plans changed. Preview the scope again before applying changes.")
}

type groupCodexEditTarget struct {
	ID       int64
	Schedule string
	Effort   string
}

func updateGroupCodexPlans(ctx context.Context, db sqlExecutor, tx *sql.Tx, groupID int64, accountIDs []int64, plan *service.ScheduledTestPlan, confirmation string) (service.GroupCodexPlanCounts, error) {
	counts := service.GroupCodexPlanCounts{Eligible: len(accountIDs)}
	schedule, effort := plan.CronExpression, plan.CodexConfig.Effort
	query := `SELECT p.id, p.cron_expression, COALESCE(` + groupCodexCandyEffort + `, '') FROM scheduled_test_plans p
		WHERE p.account_id = ANY($1) AND p.model_id = $2
		  AND ` + groupCodexQualityPlans + `
		ORDER BY p.id`
	if tx != nil {
		query += ` FOR UPDATE OF p`
	}
	rows, err := db.QueryContext(ctx, query, pq.Array(accountIDs), plan.ModelID)
	if err != nil {
		return counts, err
	}
	defer func() { _ = rows.Close() }()
	var targets []groupCodexEditTarget
	var ids, effortIDs []int64
	for rows.Next() {
		var target groupCodexEditTarget
		if err := rows.Scan(&target.ID, &target.Schedule, &target.Effort); err != nil {
			return counts, err
		}
		counts.Existing++
		intervalChanged := schedule != "" && target.Schedule != schedule
		effortChanged := effort != "" && target.Effort != "" && target.Effort != effort
		if intervalChanged {
			counts.IntervalUpdatable++
		}
		if effortChanged {
			effortIDs = append(effortIDs, target.ID)
		}
		if effort != "" && target.Effort == "" {
			counts.EffortSkipped++
		}
		if intervalChanged || effortChanged {
			targets = append(targets, target)
			ids = append(ids, target.ID)
		}
	}
	if err := rows.Err(); err != nil {
		return counts, err
	}
	counts.Updatable = len(ids)
	counts.EffortUpdatable = len(effortIDs)
	scope, err := hashGroupCodexScope(struct {
		GroupID         int64
		Model           string
		UpdatedInterval string
		UpdatedEffort   string
		Targets         []groupCodexEditTarget
	}{groupID, plan.ModelID, schedule, effort, targets})
	if err != nil {
		return counts, err
	}
	if tx == nil {
		counts.Confirmation = scope
		return counts, nil
	}
	if scope != confirmation {
		return counts, groupCodexPreviewChanged()
	}
	if len(ids) > 0 {
		// In-place edits retain plan IDs, history, settings and pause ownership.
		// Changing the version prevents an in-flight run from restoring the old schedule.
		result, err := tx.ExecContext(ctx, `UPDATE scheduled_test_plans
			SET cron_expression = COALESCE(NULLIF($2::text, ''), cron_expression),
			    next_run_at = CASE WHEN $2::text <> '' AND cron_expression <> $2 THEN $3 ELSE next_run_at END,
			    quality_config = CASE WHEN id = ANY($4::bigint[]) THEN
			        jsonb_set(CASE WHEN jsonb_typeof(quality_config) = 'object' THEN quality_config ELSE '{}'::jsonb END,
			                  '{effort}', to_jsonb($5::text))
			        ELSE quality_config END,
			    quality_audit_state = '{}'::jsonb, updated_at = clock_timestamp()
			WHERE id = ANY($1)`, pq.Array(ids), schedule, plan.NextRunAt, pq.Array(effortIDs), effort)
		if err != nil {
			return counts, err
		}
		updated, err := result.RowsAffected()
		if err != nil {
			return counts, err
		}
		if updated != int64(len(ids)) {
			return counts, groupCodexPreviewChanged()
		}
		counts.Updated = int(updated)
	}
	return counts, tx.Commit()
}

func groupCodexCandidates(ctx context.Context, db sqlQueryer, groupID int64, accountIDs []int64, includeInactive, lock bool) ([]int64, error) {
	ownerID, fullPool, scoped := service.AccountOwnerScopeDetail(ctx)
	if !scoped || fullPool {
		ownerID = 0
	}
	statusFilter := ` AND a.status = 'active'`
	if includeInactive {
		statusFilter = ""
	}
	query := `
		SELECT a.id
		FROM accounts a
		JOIN account_groups ag ON ag.account_id = a.id
		WHERE a.id = ANY($1) AND ag.group_id = $2
		  AND a.deleted_at IS NULL` + statusFilter + `
		  AND ($3::bigint = 0 OR a.created_by = $3)
		ORDER BY a.id`
	if lock {
		// Lock in account order so simultaneous bulk operations, including
		// overlapping groups, see each other's plans before checking for duplicates.
		query += ` FOR UPDATE OF a FOR SHARE OF ag`
	}
	return readGroupCodexAccountIDs(ctx, db, query, pq.Array(accountIDs), groupID, ownerID)
}

func readGroupCodexAccountIDs(ctx context.Context, db sqlQueryer, query string, args ...any) ([]int64, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
