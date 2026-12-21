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
	calls   int
}

func (s *groupCodexPlanRepoStub) CreateGroupCodexPlans(ctx context.Context, groupID int64, ids []int64, plan *service.ScheduledTestPlan, confirmation string) (service.GroupCodexPlanCounts, error) {
	s.calls++
	require.Equal(s.t, s.preview, confirmation == "")
	id, full, scoped := service.AccountOwnerScopeDetail(ctx)
	require.True(s.t, scoped)
	require.False(s.t, full)
	require.Equal(s.t, int64(7), id)
	require.Equal(s.t, int64(43), groupID)
	require.Equal(s.t, []int64{201}, ids)
	require.Equal(s.t, "gpt-6.3-astra", plan.ModelID)
	require.True(s.t, plan.Enabled && plan.QualityCheckEnabled)
	require.Equal(s.t, "*/30 * * * *", plan.CronExpression)
	require.NotNil(s.t, plan.NextRunAt)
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
	}{
		{`{"model_id":"gpt-6.3-astra","cron_expression":"invalid"}`, false, http.StatusBadRequest, 0},
		{`{"model_id":"gpt-6.3-astra","cron_expression":"*/30 * * * *","preview":false}`, false, http.StatusBadRequest, 0},
		{`{"model_id":"gpt-6.3-astra","cron_expression":"*/30 * * * *"}`, true, http.StatusOK, 1},
		{`{"model_id":"gpt-6.3-astra","cron_expression":"*/30 * * * *","preview":false,"confirmation":"` + strings.Repeat("a", 64) + `"}`, false, http.StatusOK, 2},
	} {
		repo.preview = tc.preview
		req := httptest.NewRequest(http.MethodPost, "/groups/43/codex", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		require.Equal(t, tc.status, rec.Code, rec.Body.String())
		require.Equal(t, tc.calls, repo.calls)
		if tc.status == http.StatusOK {
			require.JSONEq(t, `{"eligible":1,"existing":0,"created":0,"unsupported":202}`, rec.Body.String())
		}
	}
}
