package repository

import (
	"context"
	"encoding/json"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

func (r *scheduledTestPlanRepository) SetCodexAudit(ctx context.Context, id int64, updatedAt time.Time, state *service.ChanshuiAuditState) (bool, error) {
	raw, err := json.Marshal(state)
	if err != nil {
		return false, err
	}
	result, err := r.db.ExecContext(ctx, `UPDATE scheduled_test_plans SET quality_audit_state=$3
		WHERE id=$1 AND updated_at=$2 AND enabled=TRUE AND quality_check_enabled=TRUE AND quality_provider='codex_candy'`, id, updatedAt, string(raw))
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}

func (r *scheduledTestPlanRepository) CompleteCodexRun(ctx context.Context, id int64, updatedAt, lastRunAt, nextRunAt time.Time) (bool, error) {
	result, err := r.db.ExecContext(ctx, `UPDATE scheduled_test_plans
		SET last_run_at=$3, next_run_at=$4, quality_audit_state='{}'::jsonb, updated_at=NOW()
		WHERE id=$1 AND updated_at=$2 AND enabled=TRUE AND quality_check_enabled=TRUE AND quality_provider='codex_candy'`, id, updatedAt, lastRunAt, nextRunAt)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}
