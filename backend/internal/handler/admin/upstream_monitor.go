package admin

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// The repository applies account ownership before we read any cache entries.
// Ignore query-supplied owner IDs and never serialize an Account directly.
func (h *CustomUsageHandler) monitorRows(c *gin.Context) ([]service.UpstreamMonitorAccount, bool) {
	if h.admin == nil || h.usage == nil {
		response.ErrorFrom(c, service.ErrUpstreamBillingProbeUnavailable)
		return nil, false
	}
	accounts, err := h.admin.ListAccountsForSchedulerScoreFilter(c.Request.Context(), "", service.AccountTypeAPIKey, "", "", 0, "")
	if err != nil {
		response.ErrorFrom(c, err)
		return nil, false
	}
	now := time.Now()
	rows := make([]service.UpstreamMonitorAccount, 0, len(accounts))
	for i := range accounts {
		a := &accounts[i]
		if a.Type != service.AccountTypeAPIKey || a.IsCredentialShadow() || a.Status == "disabled" {
			continue
		}
		rows = append(rows, service.ProjectMonitorBalance(a, h.usage.MonitorBalance(a), now))
	}
	c.Header("Cache-Control", "private, no-store")
	return rows, true
}

func (h *CustomUsageHandler) MonitorOverview(c *gin.Context) {
	mode := c.DefaultQuery("dedup_mode", "wallet")
	if mode != "wallet" && mode != "site" && mode != "account" {
		response.BadRequest(c, "Invalid dedup_mode")
		return
	}
	rows, ok := h.monitorRows(c)
	if !ok {
		return
	}
	response.Success(c, service.BuildUpstreamOverview(rows, mode, time.Now()))
}

func (h *CustomUsageHandler) MonitorAccounts(c *gin.Context) {
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil || page < 1 || page > 10000000 {
		response.BadRequest(c, "Invalid page")
		return
	}
	size, err := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if err != nil || size < 1 || size > 500 {
		response.BadRequest(c, "Invalid page_size")
		return
	}
	f := service.MonitorFilter{Platform: c.Query("platform"), Search: strings.TrimSpace(c.Query("search")), Status: c.Query("balance_status"), Sort: c.Query("sort"), HasBalance: c.Query("has_balance") == "true"}
	if id := c.Query("account_id"); id != "" {
		f.AccountID, err = strconv.ParseInt(id, 10, 64)
		if err != nil || f.AccountID <= 0 {
			response.BadRequest(c, "Invalid account_id")
			return
		}
	}
	rows, ok := h.monitorRows(c)
	if !ok {
		return
	}
	filtered := service.FilterUpstreamMonitor(rows, f)
	total := len(filtered)
	start := min((page-1)*size, total)
	response.Success(c, gin.H{"items": filtered[start:min(start+size, total)], "total": total, "page": page, "page_size": size, "pages": (total + size - 1) / size})
}

func (h *CustomUsageHandler) RefreshMonitorAccount(c *gin.Context) {
	id, ok := customUsageID(c)
	if !ok {
		return
	}
	if h.admin == nil || h.usage == nil {
		response.ErrorFrom(c, service.ErrUpstreamBillingProbeUnavailable)
		return
	}
	ctx := c.Request.Context()
	a, err := h.admin.GetAccount(ctx, id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if a == nil || a.Type != service.AccountTypeAPIKey || a.IsCredentialShadow() || a.Status == "disabled" {
		response.BadRequest(c, "Only enabled API key accounts can be queried")
		return
	}
	result, err := h.usage.RefreshMonitorBalance(ctx, id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	if result.Error == "busy" || result.Error == "cooldown" {
		response.Error(c, http.StatusTooManyRequests, "Balance query is cooling down")
		return
	}
	response.Success(c, service.ProjectMonitorBalance(a, result, time.Now()))
}
