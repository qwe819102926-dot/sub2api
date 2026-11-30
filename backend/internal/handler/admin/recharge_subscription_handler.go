package admin

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"strconv"
)

func (h *PaymentHandler) ListRechargeSubscriptionCampaigns(c *gin.Context) {
	items, err := h.paymentService.ListRechargeSubscriptionCampaigns(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"items": items})
}
func (h *PaymentHandler) SaveRechargeSubscriptionCampaign(c *gin.Context) {
	var req service.RechargeSubscriptionCampaign
	if err := c.ShouldBindJSON(&req); err != nil {
		response.InvalidRequest(c)
		return
	}
	result, err := h.paymentService.SaveRechargeSubscriptionCampaign(c.Request.Context(), req)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}
func (h *PaymentHandler) GetRechargeSubscriptionReport(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid campaign ID")
		return
	}
	page, size := response.ParsePagination(c)
	result, err := h.paymentService.GetRechargeSubscriptionReport(c.Request.Context(), id, page, size)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}
