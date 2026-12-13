package admin

import (
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// QueryUpstreamRemaining is an explicit admin action. It never starts model inference.
func (h *AccountHandler) QueryUpstreamRemaining(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid account ID")
		return
	}
	c.Header("Cache-Control", "no-store")
	ctx := c.Request.Context()
	account, err := h.adminService.GetAccount(ctx, id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	balance, err := h.accountTestService.QueryUpstreamRemaining(ctx, account)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, balance)
}
