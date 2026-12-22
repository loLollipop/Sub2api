package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/codexcandy"
	"github.com/robfig/cron/v3"
)

const (
	DefaultScheduledTestPrompt = "请生成可直接运行的单文件HTML，使用内联SVG绘制鹈鹕骑自行车的二维循环动画。画面以鹈鹕和自行车为主体，展示清晰的身体结构、踩踏动作和车轮转动，配合协调的背景、配色与层次。动画应流畅自然、衔接连续，并适配不同屏幕尺寸。动画必须用 CSS @keyframes 或 SMIL（animate/animateTransform）实现，不要使用 JavaScript 或 <script> 标签。禁止依赖外部资源，只输出完整HTML，不要代码围栏或解释文字。"
	DefaultScheduledTestCron   = "*/5 * * * *"
	maxScheduledTestPromptSize = 32 * 1024
)

var scheduledTestCronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

// ScheduledTestService provides CRUD operations for scheduled test plans and results.
type ScheduledTestService struct {
	planRepo   ScheduledTestPlanRepository
	resultRepo ScheduledTestResultRepository
}

// NewScheduledTestService creates a new ScheduledTestService.
func NewScheduledTestService(
	planRepo ScheduledTestPlanRepository,
	resultRepo ScheduledTestResultRepository,
) *ScheduledTestService {
	return &ScheduledTestService{
		planRepo:   planRepo,
		resultRepo: resultRepo,
	}
}

// CreatePlan validates the cron expression, computes next_run_at, and persists the plan.
func (s *ScheduledTestService) CreatePlan(ctx context.Context, plan *ScheduledTestPlan) (*ScheduledTestPlan, error) {
	if err := prepareScheduledTestPlan(plan); err != nil {
		return nil, err
	}
	return s.planRepo.Create(ctx, plan)
}

func prepareScheduledTestPlan(plan *ScheduledTestPlan) error {
	if err := normalizeScheduledTestPlan(plan); err != nil {
		return err
	}
	nextRun, err := computeNextRun(plan.CronExpression, time.Now())
	if err != nil {
		return fmt.Errorf("invalid cron expression: %w", err)
	}
	plan.NextRunAt = &nextRun
	if plan.MaxResults <= 0 {
		plan.MaxResults = 50
	}
	return nil
}

func NewGroupCodexPlan(model, schedule string, config codexcandy.Config) (*ScheduledTestPlan, error) {
	model = strings.TrimSpace(model)
	schedule = strings.TrimSpace(schedule)
	if schedule == "" || len(schedule) > 100 {
		return nil, fmt.Errorf("a cron expression of at most 100 characters is required")
	}
	if utf8.RuneCountInString(model) > 100 {
		return nil, fmt.Errorf("quality test model must be at most 100 characters")
	}
	plan := &ScheduledTestPlan{
		ModelID:             model,
		CronExpression:      schedule,
		Enabled:             true,
		QualityCheckEnabled: true,
		QualityProvider:     codexcandy.Provider,
		CodexConfig:         config,
	}
	if err := prepareScheduledTestPlan(plan); err != nil {
		return nil, err
	}
	return plan, nil
}

// NewGroupCodexPlanEdit validates the requested fields for an existing plan.
// Empty schedule and effort values preserve those fields on the stored plan.
func NewGroupCodexPlanEdit(model, schedule, effort string) (*ScheduledTestPlan, error) {
	model = strings.TrimSpace(model)
	schedule = strings.TrimSpace(schedule)
	if utf8.RuneCountInString(model) > 100 {
		return nil, fmt.Errorf("quality test model must be at most 100 characters")
	}
	config := codexcandy.Config{Effort: effort}
	if err := config.Normalize(model); err != nil {
		return nil, err
	}
	if schedule == "" && effort == "" {
		return nil, fmt.Errorf("a test interval or reasoning effort is required")
	}
	plan := &ScheduledTestPlan{
		ModelID:             model,
		CronExpression:      schedule,
		Enabled:             true,
		QualityCheckEnabled: true,
		QualityProvider:     codexcandy.Provider,
		CodexConfig:         codexcandy.Config{Effort: effort},
	}
	if schedule != "" {
		if len(schedule) > 100 || !strings.HasPrefix(schedule, "@every ") {
			return nil, fmt.Errorf("a fixed test interval is required")
		}
		nextRun, err := computeNextRun(schedule, time.Now())
		if err != nil {
			return nil, err
		}
		plan.NextRunAt = &nextRun
	}
	return plan, nil
}

func (s *ScheduledTestService) CreateGroupCodexPlans(ctx context.Context, groupID int64, accounts []Account, plan *ScheduledTestPlan, updateExisting bool, confirmation string) (GroupCodexPlanCounts, error) {
	ids := make([]int64, 0, len(accounts))
	seen := make(map[int64]struct{}, len(accounts))
	unsupported := 0
	for i := range accounts {
		account := &accounts[i]
		if _, duplicate := seen[account.ID]; duplicate {
			continue
		}
		seen[account.ID] = struct{}{}
		if account.IsSyntheticUITest() {
			unsupported++
			continue
		}
		if !updateExisting && (account.Status != StatusActive ||
			!supportsCodexQualityProtocol(account) || !account.IsModelSupported(plan.ModelID) ||
			(!account.IsOAuth() && account.Type != AccountTypeAPIKey && !account.IsCredentialShadow())) {
			unsupported++
			continue
		}
		ids = append(ids, account.ID)
	}
	counts, err := s.planRepo.CreateGroupCodexPlans(ctx, groupID, ids, plan, updateExisting, confirmation)
	counts.Unsupported = unsupported
	return counts, err
}

// GetPlan retrieves a plan by ID.
func (s *ScheduledTestService) GetPlan(ctx context.Context, id int64) (*ScheduledTestPlan, error) {
	return s.planRepo.GetByID(ctx, id)
}

func (s *ScheduledTestService) ListGroupCodexSchedules(ctx context.Context, groupID int64) ([]GroupCodexSchedule, error) {
	return s.planRepo.ListGroupCodexSchedules(ctx, groupID)
}

// ListPlansByAccount returns all plans for a given account.
func (s *ScheduledTestService) ListPlansByAccount(ctx context.Context, accountID int64) ([]*ScheduledTestPlan, error) {
	return s.planRepo.ListByAccountID(ctx, accountID)
}

// UpdatePlan validates cron and updates the plan.
func (s *ScheduledTestService) UpdatePlan(ctx context.Context, plan *ScheduledTestPlan) (*ScheduledTestPlan, error) {
	if err := normalizeScheduledTestPlan(plan); err != nil {
		return nil, err
	}
	if plan.MaxResults <= 0 {
		plan.MaxResults = 50
	}
	nextRun, err := computeNextRun(plan.CronExpression, time.Now())
	if err != nil {
		return nil, fmt.Errorf("invalid cron expression: %w", err)
	}
	plan.NextRunAt = &nextRun

	return s.planRepo.Update(ctx, plan)
}

func normalizeScheduledTestPlan(plan *ScheduledTestPlan) error {
	if plan == nil {
		return fmt.Errorf("scheduled test plan is required")
	}
	if err := normalizeScheduledQualityProvider(plan); err != nil {
		return err
	}
	plan.PromptText = strings.TrimSpace(plan.PromptText)
	if plan.PromptText == "" {
		plan.PromptText = DefaultScheduledTestPrompt
	}
	if len([]byte(plan.PromptText)) > maxScheduledTestPromptSize {
		return fmt.Errorf("scheduled test prompt is too long")
	}
	plan.CronExpression = strings.TrimSpace(plan.CronExpression)
	if plan.CronExpression == "" {
		plan.CronExpression = DefaultScheduledTestCron
	}
	return nil
}

// DeletePlan removes a plan and its results (via CASCADE).
func (s *ScheduledTestService) DeletePlan(ctx context.Context, id int64) error {
	return s.planRepo.Delete(ctx, id)
}

// ListResults returns the most recent results for a plan.
func (s *ScheduledTestService) ListResults(ctx context.Context, planID int64, limit int) ([]*ScheduledTestResult, error) {
	if limit <= 0 {
		limit = 50
	}
	return s.resultRepo.ListByPlanID(ctx, planID, min(limit, 200))
}

// Polling reads only newly persisted results, avoiding repeated transfer of
// large HTML/artwork and audit evidence. Authorization remains in the handler.
func (s *ScheduledTestService) ListResultsAfter(ctx context.Context, planID int64, limit int, afterID int64) ([]*ScheduledTestResult, error) {
	if afterID <= 0 {
		return s.ListResults(ctx, planID, limit)
	}
	if limit <= 0 {
		limit = 50
	}
	if repo, ok := s.resultRepo.(interface {
		ListByPlanIDAfter(context.Context, int64, int, int64) ([]*ScheduledTestResult, error)
	}); ok {
		return repo.ListByPlanIDAfter(ctx, planID, min(limit, 200), afterID)
	}
	results, err := s.ListResults(ctx, planID, limit)
	if err != nil {
		return nil, err
	}
	out := make([]*ScheduledTestResult, 0, len(results))
	for _, result := range results {
		if result != nil && result.ID > afterID {
			out = append(out, result)
		}
	}
	return out, nil
}

// SaveResult inserts a result and keeps at least the two records needed for
// consecutive-quality decisions, even when the display retention is one.
func (s *ScheduledTestService) SaveResult(ctx context.Context, planID int64, maxResults int, result *ScheduledTestResult) error {
	if result == nil {
		return fmt.Errorf("scheduled test result is required")
	}
	result.ID = 0
	result.PlanID = planID
	saved, err := s.resultRepo.Create(ctx, result)
	if err != nil {
		return err
	}
	if saved == nil || saved.ID <= 0 || saved.PlanID != planID {
		return fmt.Errorf("scheduled test result was not persisted")
	}
	*result = *saved
	return s.resultRepo.PruneOldResults(ctx, planID, max(maxResults, 2))
}

func computeNextRun(cronExpr string, from time.Time) (time.Time, error) {
	if interval, ok := strings.CutPrefix(cronExpr, "@every "); ok {
		var amount string
		unit := time.Minute
		switch {
		case strings.HasSuffix(interval, "m"):
			amount = strings.TrimSuffix(interval, "m")
		case strings.HasSuffix(interval, "h"):
			amount = strings.TrimSuffix(interval, "h")
			unit = time.Hour
		default:
			return time.Time{}, fmt.Errorf("test interval requires a whole number of minutes or hours")
		}
		count, err := strconv.ParseUint(amount, 10, 64)
		if err != nil || count == 0 || count > uint64((1<<63-1)/unit) {
			return time.Time{}, fmt.Errorf("test interval is out of range")
		}
		return from.Add(time.Duration(count) * unit), nil
	}
	sched, err := scheduledTestCronParser.Parse(cronExpr)
	if err != nil {
		return time.Time{}, err
	}
	return sched.Next(from), nil
}
