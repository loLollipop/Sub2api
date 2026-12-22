package service

import (
	"context"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/codexcandy"
)

// ScheduledTestPlan represents a scheduled test plan domain model.
type ScheduledTestPlan struct {
	ID             int64  `json:"id"`
	AccountID      int64  `json:"account_id"`
	ModelID        string `json:"model_id"`
	PromptText     string `json:"prompt_text"`
	CronExpression string `json:"cron_expression"`
	Enabled        bool   `json:"enabled"`
	MaxResults     int    `json:"max_results"`
	AutoRecover    bool   `json:"auto_recover"`
	// QualityCheckEnabled opts the plan into the selected quality evaluator.
	// Plain plans keep the upstream scheduled-test behavior.
	QualityCheckEnabled bool               `json:"quality_check_enabled"`
	QualityProvider     string             `json:"quality_provider"`
	QualityConfig       ChanshuiConfig     `json:"quality_config"`
	CodexConfig         codexcandy.Config  `json:"codex_config"`
	ActiveAudit         *ChanshuiAuditView `json:"active_audit,omitempty"`
	LastRunAt           *time.Time         `json:"last_run_at"`
	NextRunAt           *time.Time         `json:"next_run_at"`
	CreatedAt           time.Time          `json:"created_at"`
	UpdatedAt           time.Time          `json:"updated_at"`
}

// ScheduledTestResult represents a single test execution result.
type ScheduledTestResult struct {
	ID           int64     `json:"id"`
	PlanID       int64     `json:"plan_id"`
	Status       string    `json:"status"`
	ResponseText string    `json:"response_text"`
	ErrorMessage string    `json:"error_message"`
	LatencyMs    int64     `json:"latency_ms"`
	StartedAt    time.Time `json:"started_at"`
	FinishedAt   time.Time `json:"finished_at"`
	CreatedAt    time.Time `json:"created_at"`
}

// ScheduledTestPlanRepository defines the data access interface for test plans.
type ScheduledTestPlanRepository interface {
	Create(ctx context.Context, plan *ScheduledTestPlan) (*ScheduledTestPlan, error)
	CreateGroupCodexPlans(ctx context.Context, groupID int64, accountIDs []int64, plan *ScheduledTestPlan, updateExisting bool, confirmation string) (GroupCodexPlanCounts, error)
	ListGroupCodexSchedules(ctx context.Context, groupID int64) ([]GroupCodexSchedule, error)
	GetByID(ctx context.Context, id int64) (*ScheduledTestPlan, error)
	ListByAccountID(ctx context.Context, accountID int64) ([]*ScheduledTestPlan, error)
	ListDue(ctx context.Context, now time.Time) ([]*ScheduledTestPlan, error)
	Update(ctx context.Context, plan *ScheduledTestPlan) (*ScheduledTestPlan, error)
	Delete(ctx context.Context, id int64) error
	UpdateAfterRun(ctx context.Context, id int64, lastRunAt time.Time, nextRunAt time.Time) error
}

type GroupCodexPlanCounts struct {
	Eligible          int    `json:"eligible"`
	Existing          int    `json:"existing"`
	Created           int    `json:"created"`
	Updatable         int    `json:"updatable,omitempty"`
	Updated           int    `json:"updated,omitempty"`
	IntervalUpdatable int    `json:"interval_updatable,omitempty"`
	EffortUpdatable   int    `json:"effort_updatable,omitempty"`
	EffortSkipped     int    `json:"effort_skipped,omitempty"`
	Unsupported       int    `json:"unsupported"`
	Confirmation      string `json:"confirmation,omitempty"`
}

type GroupCodexSchedule struct {
	ModelID        string `json:"model_id"`
	CronExpression string `json:"cron_expression"`
	PlanCount      int    `json:"plan_count"`
	CandyPlanCount int    `json:"candy_plan_count"`
	CandyEffort    string `json:"candy_effort,omitempty"`
}

// ScheduledCodexRunRepository keeps progress and completion tied to the exact
// configuration evaluated, so an old run cannot overwrite an admin's edit.
type ScheduledCodexRunRepository interface {
	SetCodexAudit(ctx context.Context, id int64, updatedAt time.Time, state *ChanshuiAuditState) (bool, error)
	CompleteCodexRun(ctx context.Context, id int64, updatedAt, lastRunAt, nextRunAt time.Time) (bool, error)
}

// ScheduledTestResultRepository defines the data access interface for test results.
type ScheduledTestResultRepository interface {
	Create(ctx context.Context, result *ScheduledTestResult) (*ScheduledTestResult, error)
	ListByPlanID(ctx context.Context, planID int64, limit int) ([]*ScheduledTestResult, error)
	PruneOldResults(ctx context.Context, planID int64, keepCount int) error
}
