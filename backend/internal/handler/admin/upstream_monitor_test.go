package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestUpstreamMonitorScopedProjectionAndValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := newStubAdminService()
	shadowOf := int64(41)
	svc.accounts = []service.Account{
		{ID: 1, Name: "Relay A", Type: service.AccountTypeAPIKey, Platform: "openai", Status: "active", Credentials: map[string]any{"base_url": "https://relay.example/internal-tenant/v1", "api_key": "hidden-monitor-credential"}},
		{ID: 2, Name: "Personal OAuth", Type: service.AccountTypeOAuth, Status: "active"},
		{ID: 3, Name: "Relay B", Type: service.AccountTypeAPIKey, Platform: "anthropic", Status: "active", Credentials: map[string]any{"base_url": "https://other.example/v1"}},
		{ID: 4, Name: "Disabled account", Type: service.AccountTypeAPIKey, Status: "disabled"},
		{ID: 5, Name: "Shadow", ParentAccountID: &shadowOf, Type: service.AccountTypeAPIKey, Status: "active"},
	}
	h := &CustomUsageHandler{usage: service.NewCustomUsageService(nil), admin: svc}
	r := gin.New()
	r.GET("/overview", h.MonitorOverview)
	r.GET("/accounts", h.MonitorAccounts)
	r.POST("/accounts/:id/refresh", h.RefreshMonitorAccount)
	read := func(path string) map[string]any {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		require.Equal(t, http.StatusOK, w.Code)
		require.Contains(t, w.Header().Get("Cache-Control"), "no-store")
		for _, private := range []string{"hidden-monitor-credential", "internal-tenant", "Personal OAuth", "Shadow", "Disabled account", "credentials"} {
			require.NotContains(t, w.Body.String(), private)
		}
		var body struct {
			Data map[string]any `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		return body.Data
	}
	require.Equal(t, 2., read("/overview?dedup_mode=site")["total_accounts"])
	require.Equal(t, 1., read("/accounts?search=relay.example")["total"])
	rows := read("/accounts?page_size=1&page=2")
	require.Equal(t, 2., rows["total"])
	items, ok := rows["items"].([]any)
	require.True(t, ok)
	require.Len(t, items, 1)
	item, ok := items[0].(map[string]any)
	require.True(t, ok)
	require.Equal(t, 3., item["account_id"])
	require.Equal(t, 0., read("/accounts?has_balance=true")["total"])
	for _, path := range []string{"/accounts?page_size=0", "/accounts?page=-1", "/accounts?account_id=-2", "/overview?dedup_mode=invalid"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		require.Equal(t, http.StatusBadRequest, w.Code)
	}
	svc.getAccountResult = &svc.accounts[1]
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/accounts/2/refresh", nil))
	require.Equal(t, http.StatusBadRequest, rec.Code)
}
