package admin

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// AccountUpstreamHostsResponse lists canonical upstream host buckets matching
// the active account filters (deliberately excluding upstream_host itself).
type AccountUpstreamHostsResponse struct {
	Items []service.AccountUpstreamHostSummary `json:"items"`
	Total int64                                `json:"total"`
}

// ListUpstreamHosts returns distinct canonical upstream host buckets and
// account counts for the admin accounts upstream-grouping quick-locate bar.
//
// GET /api/v1/admin/accounts/upstream-hosts
func (h *AccountHandler) ListUpstreamHosts(c *gin.Context) {
	if h.adminService == nil {
		response.Error(c, http.StatusServiceUnavailable, "account service unavailable")
		return
	}

	platform := c.Query("platform")
	accountType := c.Query("type")
	status := c.Query("status")
	search := normalizeAccountListSearch(c.Query("search"))
	privacyMode := strings.TrimSpace(c.Query("privacy_mode"))

	var groupID int64
	if groupIDStr := c.Query("group"); groupIDStr != "" {
		if groupIDStr == accountListGroupUngroupedQueryValue {
			groupID = service.AccountListGroupUngrouped
		} else {
			parsedGroupID, parseErr := strconv.ParseInt(groupIDStr, 10, 64)
			if parseErr != nil || parsedGroupID < 0 {
				response.ErrorFrom(c, infraerrors.BadRequest("INVALID_GROUP_FILTER", "invalid group filter"))
				return
			}
			groupID = parsedGroupID
		}
	}

	listCtx := service.WithoutAccountListUpstreamHost(c.Request.Context())
	if parseBoolQueryWithDefault(c.Query("has_upstream_balance"), false) {
		listCtx = service.WithAccountListHasUpstreamBalance(listCtx, true)
	}

	items, err := h.adminService.ListAccountUpstreamHosts(
		listCtx,
		platform,
		accountType,
		status,
		search,
		groupID,
		privacyMode,
	)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if items == nil {
		items = []service.AccountUpstreamHostSummary{}
	}

	var total int64
	for _, item := range items {
		total += item.AccountCount
	}

	c.Header("Cache-Control", "private, no-cache")
	response.Success(c, AccountUpstreamHostsResponse{
		Items: items,
		Total: total,
	})
}

// normalizeAccountListSearch keeps the catalog, list and export on the same search.
func normalizeAccountListSearch(raw string) string {
	search := []rune(strings.TrimSpace(raw))
	if len(search) > 100 {
		search = search[:100]
	}
	return string(search)
}

func accountListUpstreamFilterContext(c *gin.Context, ctx context.Context) (context.Context, error) {
	raw := strings.TrimSpace(c.Query("upstream_host"))
	if raw != "" {
		host := service.NormalizeAccountUpstreamHostFilter(raw)
		if host == "" {
			return ctx, infraerrors.BadRequest("INVALID_UPSTREAM_HOST_FILTER", "invalid upstream host filter")
		}
		ctx = service.WithAccountListUpstreamHost(ctx, host)
	}
	return service.WithAccountListHasUpstreamBalance(ctx, parseBoolQueryWithDefault(c.Query("has_upstream_balance"), false)), nil
}
