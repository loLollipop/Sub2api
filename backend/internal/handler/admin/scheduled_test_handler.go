package admin

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/codexcandy"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// ScheduledTestHandler handles admin scheduled-test-plan management.
type ScheduledTestHandler struct {
	scheduledTestSvc *service.ScheduledTestService
	adminSvc         service.AdminService
}

// NewScheduledTestHandler creates a new ScheduledTestHandler.
func NewScheduledTestHandler(scheduledTestSvc *service.ScheduledTestService, adminSvc service.AdminService) *ScheduledTestHandler {
	return &ScheduledTestHandler{scheduledTestSvc: scheduledTestSvc, adminSvc: adminSvc}
}

func (h *ScheduledTestHandler) authorizeAccount(c *gin.Context, id int64) bool {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 || h.adminSvc == nil {
		response.Forbidden(c, "administrator account access required")
		return false
	}
	ctx := service.EnsureAccountOwnerScope(c.Request.Context(), subject.UserID)
	if _, err := h.adminSvc.GetAccount(ctx, id); err != nil {
		response.NotFound(c, "account not found")
		return false
	}
	c.Request = c.Request.WithContext(ctx)
	return true
}

type createScheduledTestPlanRequest struct {
	AccountID           int64                   `json:"account_id" binding:"required"`
	ModelID             string                  `json:"model_id"`
	PromptText          string                  `json:"prompt_text"`
	CronExpression      string                  `json:"cron_expression" binding:"required"`
	Enabled             *bool                   `json:"enabled"`
	MaxResults          int                     `json:"max_results"`
	AutoRecover         *bool                   `json:"auto_recover"`
	QualityCheckEnabled *bool                   `json:"quality_check_enabled"`
	QualityProvider     string                  `json:"quality_provider"`
	QualityConfig       *service.ChanshuiConfig `json:"quality_config"`
	CodexConfig         *codexcandy.Config      `json:"codex_config"`
}

type updateScheduledTestPlanRequest struct {
	ModelID             string                  `json:"model_id"`
	PromptText          *string                 `json:"prompt_text"`
	CronExpression      *string                 `json:"cron_expression"`
	Enabled             *bool                   `json:"enabled"`
	MaxResults          *int                    `json:"max_results"`
	AutoRecover         *bool                   `json:"auto_recover"`
	QualityCheckEnabled *bool                   `json:"quality_check_enabled"`
	QualityProvider     *string                 `json:"quality_provider"`
	QualityConfig       *service.ChanshuiConfig `json:"quality_config"`
	CodexConfig         *codexcandy.Config      `json:"codex_config"`
}

type createGroupCodexPlansRequest struct {
	ModelID        string            `json:"model_id" binding:"required"`
	CronExpression string            `json:"cron_expression"`
	CodexConfig    codexcandy.Config `json:"codex_config"`
	Effort         string            `json:"effort"`
	UpdateExisting bool              `json:"update_existing"`
	Preview        *bool             `json:"preview"`
	Confirmation   string            `json:"confirmation"`
}

func (h *ScheduledTestHandler) authorizeGroup(c *gin.Context) (int64, bool) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 || h.adminSvc == nil {
		response.Forbidden(c, "administrator account access required")
		return 0, false
	}
	groupID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || groupID <= 0 {
		response.BadRequest(c, "invalid group id")
		return 0, false
	}
	ctx := service.EnsureAccountOwnerScope(c.Request.Context(), subject.UserID)
	if _, err := h.adminSvc.GetGroup(ctx, groupID); err != nil {
		response.ErrorFrom(c, err)
		return 0, false
	}
	c.Request = c.Request.WithContext(ctx)
	return groupID, true
}

// ListGroupCodexSchedules GET /admin/scheduled-test-plans/groups/:id/codex
func (h *ScheduledTestHandler) ListGroupCodexSchedules(c *gin.Context) {
	groupID, ok := h.authorizeGroup(c)
	if !ok {
		return
	}
	schedules, err := h.scheduledTestSvc.ListGroupCodexSchedules(c.Request.Context(), groupID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	c.JSON(http.StatusOK, schedules)
}

// CreateGroupCodexPlans POST /admin/scheduled-test-plans/groups/:id/codex
func (h *ScheduledTestHandler) CreateGroupCodexPlans(c *gin.Context) {
	groupID, ok := h.authorizeGroup(c)
	if !ok {
		return
	}
	var req createGroupCodexPlansRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	confirmation := ""
	if req.Preview != nil && !*req.Preview {
		confirmation = strings.TrimSpace(req.Confirmation)
		if len(confirmation) != 64 {
			response.BadRequest(c, "preview the group plan scope before applying changes")
			return
		}
	}
	var plan *service.ScheduledTestPlan
	var err error
	if req.UpdateExisting {
		plan, err = service.NewGroupCodexPlanEdit(req.ModelID, req.CronExpression, req.Effort)
	} else {
		plan, err = service.NewGroupCodexPlan(req.ModelID, req.CronExpression, req.CodexConfig)
	}
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	ctx := c.Request.Context()
	const pageSize = 200
	var accounts []service.Account
	for page := 1; ; page++ {
		items, total, err := h.adminSvc.ListAccounts(ctx, page, pageSize, "", "", "", "", groupID, "", "id", "asc")
		if err != nil {
			response.ErrorFrom(c, err)
			return
		}
		accounts = append(accounts, items...)
		if len(items) < pageSize || int64(page*pageSize) >= total {
			break
		}
	}
	counts, err := h.scheduledTestSvc.CreateGroupCodexPlans(ctx, groupID, accounts, plan, req.UpdateExisting, confirmation)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	c.JSON(http.StatusOK, counts)
}

// ListByAccount GET /admin/accounts/:id/scheduled-test-plans
func (h *ScheduledTestHandler) ListByAccount(c *gin.Context) {
	accountID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "invalid account id")
		return
	}

	if !h.authorizeAccount(c, accountID) {
		return
	}
	plans, err := h.scheduledTestSvc.ListPlansByAccount(c.Request.Context(), accountID)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, plans)
}

// Create POST /admin/scheduled-test-plans
func (h *ScheduledTestHandler) Create(c *gin.Context) {
	var req createScheduledTestPlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	if !h.authorizeAccount(c, req.AccountID) {
		return
	}
	plan := &service.ScheduledTestPlan{
		AccountID:      req.AccountID,
		ModelID:        req.ModelID,
		PromptText:     req.PromptText,
		CronExpression: req.CronExpression,
		Enabled:        true,
		MaxResults:     req.MaxResults,
	}
	if req.Enabled != nil {
		plan.Enabled = *req.Enabled
	}
	if req.AutoRecover != nil {
		plan.AutoRecover = *req.AutoRecover
	}
	if req.QualityCheckEnabled != nil {
		plan.QualityCheckEnabled = *req.QualityCheckEnabled
	}
	plan.QualityProvider = req.QualityProvider
	if req.CodexConfig != nil {
		plan.CodexConfig = *req.CodexConfig
	}
	if req.QualityConfig != nil {
		plan.QualityConfig = *req.QualityConfig
	}

	created, err := h.scheduledTestSvc.CreatePlan(c.Request.Context(), plan)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, created)
}

// Update PUT /admin/scheduled-test-plans/:id
func (h *ScheduledTestHandler) Update(c *gin.Context) {
	planID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "invalid plan id")
		return
	}

	existing, err := h.scheduledTestSvc.GetPlan(c.Request.Context(), planID)
	if err != nil {
		response.NotFound(c, "plan not found")
		return
	}

	var req updateScheduledTestPlanRequest
	if !h.authorizeAccount(c, existing.AccountID) {
		return
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	if req.ModelID != "" {
		existing.ModelID = req.ModelID
	}
	if req.PromptText != nil {
		existing.PromptText = *req.PromptText
	}
	if req.CronExpression != nil {
		existing.CronExpression = *req.CronExpression
	}
	if req.Enabled != nil {
		existing.Enabled = *req.Enabled
	}
	if req.MaxResults != nil {
		existing.MaxResults = *req.MaxResults
	}
	if req.AutoRecover != nil {
		existing.AutoRecover = *req.AutoRecover
	}
	if req.QualityCheckEnabled != nil {
		existing.QualityCheckEnabled = *req.QualityCheckEnabled
	}
	if req.QualityProvider != nil {
		existing.QualityProvider = *req.QualityProvider
	}
	if req.QualityConfig != nil {
		existing.QualityConfig = *req.QualityConfig
	}
	if req.CodexConfig != nil {
		existing.CodexConfig = *req.CodexConfig
	}

	updated, err := h.scheduledTestSvc.UpdatePlan(c.Request.Context(), existing)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, updated)
}

// Delete DELETE /admin/scheduled-test-plans/:id
func (h *ScheduledTestHandler) Delete(c *gin.Context) {
	planID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "invalid plan id")
		return
	}

	existing, err := h.scheduledTestSvc.GetPlan(c.Request.Context(), planID)
	if err != nil {
		response.NotFound(c, "plan not found")
		return
	}
	if !h.authorizeAccount(c, existing.AccountID) {
		return
	}
	if err := h.scheduledTestSvc.DeletePlan(c.Request.Context(), planID); err != nil {
		response.InternalError(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "deleted"})
}

// ListResults GET /admin/scheduled-test-plans/:id/results
func (h *ScheduledTestHandler) ListResults(c *gin.Context) {
	planID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "invalid plan id")
		return
	}

	existing, err := h.scheduledTestSvc.GetPlan(c.Request.Context(), planID)
	if err != nil {
		response.NotFound(c, "plan not found")
		return
	}
	if !h.authorizeAccount(c, existing.AccountID) {
		return
	}
	limit := 50
	if l, err := strconv.Atoi(c.Query("limit")); err == nil && l > 0 {
		limit = l
	}

	afterID := int64(0)
	if raw := c.Query("after_id"); raw != "" {
		afterID, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || afterID < 0 {
			response.BadRequest(c, "invalid result cursor")
			return
		}
	}
	results, err := h.scheduledTestSvc.ListResultsAfter(c.Request.Context(), planID, limit, afterID)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, results)
}
