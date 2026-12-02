package handler

import (
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/gin-gonic/gin"
)

type usageCursorPageResponse struct {
	Items      []dto.UsageLog `json:"items"`
	PageSize   int            `json:"page_size"`
	HasMore    bool           `json:"has_more"`
	NextCursor string         `json:"next_cursor,omitempty"`
}

// Cursor mode is opt-in; existing offset pagination and live rows remain unchanged.
func parseUsageExportCursor(c *gin.Context, params *pagination.PaginationParams, filters *usagestats.UsageLogFilters) bool {
	explicitFalse := false
	if raw := strings.TrimSpace(c.Query("cursor_mode")); raw != "" {
		value, err := strconv.ParseBool(raw)
		if err != nil {
			response.BadRequest(c, "Invalid cursor_mode value, use true or false")
			return false
		}
		filters.CursorMode = value
		explicitFalse = !value
	}
	raw := strings.TrimSpace(c.Query("cursor"))
	if raw != "" {
		if explicitFalse {
			response.BadRequest(c, "cursor cannot be combined with cursor_mode=false")
			return false
		}
		filters.CursorMode = true
	}
	if !filters.CursorMode {
		return true
	}
	if page := strings.TrimSpace(c.Query("page")); page != "" && page != "1" {
		response.BadRequest(c, "cursor cannot be combined with page")
		return false
	}
	if queryInflightOnly(c) {
		response.BadRequest(c, "cursor cannot be combined with inflight_only")
		return false
	}
	sortBy := strings.ToLower(strings.TrimSpace(params.SortBy))
	switch sortBy {
	case "created_at", "model", "id":
	default:
		sortBy = "id" // Match the existing repository's sort fallback.
	}
	params.SortBy = sortBy
	params.SortOrder = params.NormalizedSortOrder(pagination.SortOrderDesc)
	if raw != "" {
		cursor, err := usagestats.ParseUsageLogCursor(raw, sortBy, params.SortOrder)
		if err != nil {
			response.BadRequest(c, "Invalid cursor")
			return false
		}
		filters.Cursor = cursor
	}
	return true
}
