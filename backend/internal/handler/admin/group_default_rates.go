package admin

import (
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// UpdateAccountGroupDefaultRates changes the default token rates of the
// specified account's groups, without touching any individual overrides.
func (h *GroupHandler) UpdateAccountGroupDefaultRates(c *gin.Context) {
	if err := service.ValidateSimpleModeGroupOperation(h.cfg, service.AdminGroupOperationMultiplier); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	var req service.AccountGroupRateUpdate
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid group rate update")
		return
	}
	updater, ok := h.adminService.(service.AccountGroupRateUpdater)
	if !ok {
		response.Error(c, http.StatusNotImplemented, "Group rate updates unavailable")
		return
	}
	if err := updater.UpdateAccountGroupDefaultRates(c.Request.Context(), req); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"updated": len(req.Changes)})
}
