package admin

import (
	"net/http"
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// ScheduledTestHandler handles admin scheduled-test-plan management.
type ScheduledTestHandler struct {
	scheduledTestSvc *service.ScheduledTestService
	runner           *service.ScheduledTestRunnerService
}

// NewScheduledTestHandler creates a new ScheduledTestHandler.
func NewScheduledTestHandler(scheduledTestSvc *service.ScheduledTestService, runner *service.ScheduledTestRunnerService) *ScheduledTestHandler {
	return &ScheduledTestHandler{scheduledTestSvc: scheduledTestSvc, runner: runner}
}

type createScheduledTestPlanRequest struct {
	AccountID      int64  `json:"account_id" binding:"required"`
	ModelID        string `json:"model_id"`
	CronExpression string `json:"cron_expression" binding:"required"`
	Enabled        *bool  `json:"enabled"`
	MaxResults     int    `json:"max_results"`
	AutoRecover    *bool  `json:"auto_recover"`
	Prompt         string `json:"prompt"`
	ExpectedAnswer string `json:"expected_answer"`
	ManxueCandy    bool   `json:"manxue_candy"`
}

type updateScheduledTestPlanRequest struct {
	ModelID        string  `json:"model_id"`
	CronExpression string  `json:"cron_expression"`
	Enabled        *bool   `json:"enabled"`
	MaxResults     int     `json:"max_results"`
	AutoRecover    *bool   `json:"auto_recover"`
	Prompt         *string `json:"prompt"`
	ExpectedAnswer *string `json:"expected_answer"`
	ManxueCandy    *bool   `json:"manxue_candy"`
}

// ListByAccount GET /admin/accounts/:id/scheduled-test-plans
func (h *ScheduledTestHandler) ListByAccount(c *gin.Context) {
	accountID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "invalid account id")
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

	plan := &service.ScheduledTestPlan{
		AccountID:      req.AccountID,
		ModelID:        req.ModelID,
		CronExpression: req.CronExpression,
		Enabled:        true,
		MaxResults:     req.MaxResults,
		Prompt:         req.Prompt,
		ExpectedAnswer: req.ExpectedAnswer,
		ManxueCandy:    req.ManxueCandy,
	}
	if req.Enabled != nil {
		plan.Enabled = *req.Enabled
	}
	if req.AutoRecover != nil {
		plan.AutoRecover = *req.AutoRecover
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
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	if req.ModelID != "" {
		existing.ModelID = req.ModelID
	}
	if req.CronExpression != "" {
		existing.CronExpression = req.CronExpression
	}
	if req.Enabled != nil {
		existing.Enabled = *req.Enabled
	}
	if req.MaxResults > 0 {
		existing.MaxResults = req.MaxResults
	}
	if req.AutoRecover != nil {
		existing.AutoRecover = *req.AutoRecover
	}
	if req.Prompt != nil {
		existing.Prompt = *req.Prompt
	}
	if req.ExpectedAnswer != nil {
		existing.ExpectedAnswer = *req.ExpectedAnswer
	}
	if req.ManxueCandy != nil {
		existing.ManxueCandy = *req.ManxueCandy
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

	limit := 50
	if l, err := strconv.Atoi(c.Query("limit")); err == nil && l > 0 {
		limit = l
	}

	results, err := h.scheduledTestSvc.ListResults(c.Request.Context(), planID, limit)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, results)
}

func (h *ScheduledTestHandler) ListCandyPlans(c *gin.Context) {
	page, pageSize := response.ParsePagination(c)
	pageSize = min(pageSize, 100)
	if page > 1_000_000 {
		response.BadRequest(c, "page out of range")
		return
	}
	items, total, err := h.scheduledTestSvc.ListCandyPlans(c.Request.Context(),
		c.Query("search"), c.Query("result"), int64(pageSize), int64(page-1)*int64(pageSize))
	if response.ErrorFrom(c, err) {
		return
	}
	response.Paginated(c, items, total, page, pageSize)
}

func (h *ScheduledTestHandler) RunCandyPlan(c *gin.Context) {
	planID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || planID <= 0 {
		response.BadRequest(c, "invalid plan id")
		return
	}
	id, err := h.runner.RunCandyPlan(c.Request.Context(), planID)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Accepted(c, gin.H{"result_id": id})
}

func (h *ScheduledTestHandler) CreateCandyPlans(c *gin.Context) {
	var req struct {
		service.CandyPlanSettings
		Targets []service.CandyPlanTarget `json:"targets" binding:"required,min=1,max=100,dive"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.InvalidRequest(c)
		return
	}
	created, err := h.scheduledTestSvc.CreateCandyPlans(c.Request.Context(), req.Targets, req.CandyPlanSettings)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, gin.H{"created": created, "skipped": int64(len(req.Targets)) - created})
}

func (h *ScheduledTestHandler) UpdateCandyPlans(c *gin.Context) {
	var req struct {
		service.CandyPlanSettings
		PlanIDs []int64 `json:"plan_ids" binding:"required,min=1,max=100,unique,dive,gt=0"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.InvalidRequest(c)
		return
	}
	if response.ErrorFrom(c, h.scheduledTestSvc.UpdateCandyPlans(c.Request.Context(), req.PlanIDs, req.CandyPlanSettings)) {
		return
	}
	response.Success(c, nil)
}
