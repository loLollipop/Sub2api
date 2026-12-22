package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type groupCodexAdminStub struct {
	service.AdminService
	t *testing.T
}

func (s groupCodexAdminStub) GetGroup(_ context.Context, id int64) (*service.Group, error) {
	require.Equal(s.t, int64(43), id)
	return &service.Group{ID: id}, nil
}

func (s groupCodexAdminStub) ListAccounts(ctx context.Context, page, limit int, _, _, _, _ string, groupID int64, _, sortBy, order string) ([]service.Account, int64, error) {
	id, full, scoped := service.AccountOwnerScopeDetail(ctx)
	require.True(s.t, scoped)
	require.False(s.t, full)
	require.Equal(s.t, int64(7), id)
	require.Equal(s.t, int64(43), groupID)
	require.Equal(s.t, "id", sortBy)
	require.Equal(s.t, "asc", order)
	if page == 1 {
		accounts := make([]service.Account, limit)
		for i := range accounts {
			accounts[i] = service.Account{ID: int64(i + 1), Status: service.StatusDisabled}
		}
		return accounts, int64(limit + 3), nil
	}
	return []service.Account{
		{ID: 201, Status: service.StatusActive, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey},
		{ID: 202, Status: service.StatusActive, Platform: service.PlatformAnthropic, Type: service.AccountTypeAPIKey},
		{ID: 203, Status: service.StatusActive, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey,
			Credentials: map[string]any{"model_mapping": map[string]any{"other-model": "other-model"}}},
	}, 203, nil
}

type groupCodexPlanRepoStub struct {
	service.ScheduledTestPlanRepository
	t       *testing.T
	preview bool
	update  bool
	effort  string
	calls   int
}

func (s *groupCodexPlanRepoStub) ListGroupCodexSchedules(ctx context.Context, groupID int64) ([]service.GroupCodexSchedule, error) {
	id, full, scoped := service.AccountOwnerScopeDetail(ctx)
	require.True(s.t, scoped)
	require.False(s.t, full)
	require.Equal(s.t, int64(7), id)
	require.Equal(s.t, int64(43), groupID)
	return []service.GroupCodexSchedule{{ModelID: "gpt-6.1-sol", CronExpression: "@every 2h", PlanCount: 127, CandyPlanCount: 125, CandyEffort: "low"}}, nil
}

func TestScheduledGroupCodexListsSavedSchedules(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &groupCodexPlanRepoStub{t: t}
	h := NewScheduledTestHandler(service.NewScheduledTestService(repo, nil), groupCodexAdminStub{t: t})
	router := gin.New()
	router.GET("/groups/:id/codex", func(c *gin.Context) {
		if c.Query("authorized") == "1" {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
			c.Request = c.Request.WithContext(service.WithAccountOwnerScope(c.Request.Context(), 7, 9))
		}
		h.ListGroupCodexSchedules(c)
	})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/groups/43/codex", nil))
	require.Equal(t, http.StatusForbidden, rec.Code)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/groups/43/codex?authorized=1", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.JSONEq(t, `[{"model_id":"gpt-6.1-sol","cron_expression":"@every 2h","plan_count":127,"candy_plan_count":125,"candy_effort":"low"}]`, rec.Body.String())
}

func (s *groupCodexPlanRepoStub) CreateGroupCodexPlans(ctx context.Context, groupID int64, ids []int64, plan *service.ScheduledTestPlan, updateExisting bool, confirmation string) (service.GroupCodexPlanCounts, error) {
	s.calls++
	require.Equal(s.t, s.preview, confirmation == "")
	id, full, scoped := service.AccountOwnerScopeDetail(ctx)
	require.True(s.t, scoped)
	require.False(s.t, full)
	require.Equal(s.t, int64(7), id)
	require.Equal(s.t, int64(43), groupID)
	require.Equal(s.t, s.update, updateExisting)
	require.Equal(s.t, "gpt-6.3-astra", plan.ModelID)
	require.True(s.t, plan.Enabled && plan.QualityCheckEnabled)
	if s.effort != "" {
		require.Equal(s.t, s.effort, plan.CodexConfig.Effort)
		require.Empty(s.t, plan.CronExpression)
		require.Nil(s.t, plan.NextRunAt)
	} else {
		require.Equal(s.t, "@every 2h", plan.CronExpression)
		require.NotNil(s.t, plan.NextRunAt)
	}
	if updateExisting {
		require.Len(s.t, ids, 203)
		return service.GroupCodexPlanCounts{Eligible: 203, Existing: 127, Updatable: 127}, nil
	}
	require.Equal(s.t, []int64{201}, ids)
	return service.GroupCodexPlanCounts{Eligible: 1}, nil
}

func TestScheduledGroupCodexPlansPreserveScopeAndFilterAccounts(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &groupCodexPlanRepoStub{t: t, preview: true}
	h := NewScheduledTestHandler(service.NewScheduledTestService(repo, nil), groupCodexAdminStub{t: t})
	router := gin.New()
	router.POST("/groups/:id/codex", func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
		c.Request = c.Request.WithContext(service.WithAccountOwnerScope(c.Request.Context(), 7, 9))
		h.CreateGroupCodexPlans(c)
	})

	for _, tc := range []struct {
		body    string
		preview bool
		status  int
		calls   int
		update  bool
		effort  string
	}{
		{`{"model_id":"gpt-6.3-astra","cron_expression":"invalid"}`, false, http.StatusBadRequest, 0, false, ""},
		{`{"model_id":"gpt-6.3-astra","cron_expression":"@every 2h","preview":false}`, false, http.StatusBadRequest, 0, false, ""},
		{`{"model_id":"gpt-6.3-astra","cron_expression":"@every 2h"}`, true, http.StatusOK, 1, false, ""},
		{`{"model_id":"gpt-6.3-astra","cron_expression":"@every 2h","preview":false,"confirmation":"` + strings.Repeat("a", 64) + `"}`, false, http.StatusOK, 2, false, ""},
		{`{"model_id":"gpt-6.3-astra","cron_expression":"*/30 * * * *","update_existing":true}`, true, http.StatusBadRequest, 2, true, ""},
		{`{"model_id":"gpt-6.3-astra","cron_expression":"@every 2h","update_existing":true}`, true, http.StatusOK, 3, true, ""},
		{`{"model_id":"gpt-6.3-astra","update_existing":true}`, true, http.StatusBadRequest, 3, true, ""},
		{`{"model_id":"gpt-6.3-astra","effort":"invalid","update_existing":true}`, true, http.StatusBadRequest, 3, true, ""},
		{`{"model_id":"gpt-6.3-astra","effort":"high","update_existing":true}`, true, http.StatusOK, 4, true, "high"},
	} {
		repo.preview = tc.preview
		repo.update = tc.update
		repo.effort = tc.effort
		req := httptest.NewRequest(http.MethodPost, "/groups/43/codex", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		require.Equal(t, tc.status, rec.Code, rec.Body.String())
		require.Equal(t, tc.calls, repo.calls)
		if tc.status == http.StatusOK && tc.update {
			require.JSONEq(t, `{"eligible":203,"existing":127,"created":0,"updatable":127,"unsupported":0}`, rec.Body.String())
		} else if tc.status == http.StatusOK {
			require.JSONEq(t, `{"eligible":1,"existing":0,"created":0,"unsupported":202}`, rec.Body.String())
		}
	}
}
