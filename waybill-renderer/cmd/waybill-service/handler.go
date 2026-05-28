package main

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"waybill-renderer/pkg/common"
	"waybill-renderer/pkg/renderer"
	"waybill-renderer/pkg/template"
)

type WaybillHandler struct {
	renderService *renderer.RenderService
}

func NewWaybillHandler(rs *renderer.RenderService) *WaybillHandler {
	return &WaybillHandler{
		renderService: rs,
	}
}

type RenderWaybillRequest struct {
	OrderNo   string                 `json:"order_no" binding:"required"`
	Carrier   string                 `json:"carrier" binding:"required"`
	Format    string                 `json:"format" binding:"required,oneof=pdf zpl"`
	OrderData map[string]interface{} `json:"order_data" binding:"required"`
	SkipCache bool                   `json:"skip_cache"`
}

type ErrorDetail struct {
	Code    int                    `json:"code"`
	Message string                 `json:"message"`
	Details map[string]interface{} `json:"details,omitempty"`
}

func (h *WaybillHandler) RenderWaybill(c *gin.Context) {
	var req RenderWaybillRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, ErrorDetail{
			Code:    http.StatusBadRequest,
			Message: "invalid request: " + err.Error(),
		})
		return
	}

	renderReq := &renderer.RenderRequest{
		OrderNo:   req.OrderNo,
		Carrier:   req.Carrier,
		Format:    req.Format,
		OrderData: req.OrderData,
		SkipCache: req.SkipCache,
	}

	result, err := h.renderService.Render(renderReq)
	if err != nil {
		h.handleRenderError(c, err, req.Carrier)
		return
	}

	c.Header("X-From-Cache", boolToString(result.FromCache))
	c.Header("X-Order-No", req.OrderNo)
	c.Header("X-Weight-Unit", result.WeightUnit)
	c.Header("X-Weight-Converted", boolToString(result.WeightConverted))

	if req.Format == "pdf" {
		c.Header("Content-Disposition", "attachment; filename=waybill_"+req.OrderNo+".pdf")
	} else {
		c.Header("Content-Disposition", "attachment; filename=waybill_"+req.OrderNo+".zpl")
	}

	c.Data(http.StatusOK, result.ContentType, result.Content)
}

func (h *WaybillHandler) handleRenderError(c *gin.Context, err error, carrier string) {
	var notFoundErr *template.TemplateNotFoundError
	if errors.As(err, &notFoundErr) {
		c.JSON(http.StatusNotFound, ErrorDetail{
			Code:    http.StatusNotFound,
			Message: notFoundErr.Error(),
			Details: map[string]interface{}{
				"carrier":   notFoundErr.Carrier,
				"path":      notFoundErr.Path,
				"base_path": notFoundErr.BasePath,
			},
		})
		return
	}

	switch {
	case errors.Is(err, renderer.ErrMissingOrderNo):
		c.JSON(http.StatusBadRequest, ErrorDetail{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
	case errors.Is(err, renderer.ErrInvalidFormat):
		c.JSON(http.StatusBadRequest, ErrorDetail{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
	case errors.Is(err, renderer.ErrInvalidCarrier):
		c.JSON(http.StatusBadRequest, ErrorDetail{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
	case errors.Is(err, template.ErrInvalidTemplate):
		c.JSON(http.StatusUnprocessableEntity, ErrorDetail{
			Code:    http.StatusUnprocessableEntity,
			Message: "template file is invalid: " + err.Error(),
			Details: map[string]interface{}{
				"carrier": carrier,
			},
		})
	case errors.Is(err, template.ErrNilTemplate):
		c.JSON(http.StatusInternalServerError, ErrorDetail{
			Code:    http.StatusInternalServerError,
			Message: "internal error: template is nil after loading",
			Details: map[string]interface{}{
				"carrier": carrier,
			},
		})
	default:
		c.JSON(http.StatusInternalServerError, ErrorDetail{
			Code:    http.StatusInternalServerError,
			Message: "render failed: " + err.Error(),
		})
	}
}

func (h *WaybillHandler) InvalidateCache(c *gin.Context) {
	orderNo := c.Query("order_no")
	if orderNo == "" {
		c.JSON(http.StatusBadRequest, ErrorDetail{
			Code:    http.StatusBadRequest,
			Message: "missing order_no parameter",
		})
		return
	}

	if err := h.renderService.InvalidateCache(orderNo); err != nil {
		c.JSON(http.StatusInternalServerError, ErrorDetail{
			Code:    http.StatusInternalServerError,
			Message: "failed to invalidate cache: " + err.Error(),
		})
		return
	}

	common.SuccessResponse(c, gin.H{
		"order_no": orderNo,
		"status":   "cache invalidated",
	})
}

func (h *WaybillHandler) HealthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":  "ok",
		"service": "waybill-renderer",
	})
}

func (h *WaybillHandler) GetCarriers(c *gin.Context) {
	carriers := h.renderService.GetCarriers()
	common.SuccessResponse(c, gin.H{
		"carriers": carriers,
	})
}

func boolToString(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func (h *WaybillHandler) RegisterRoutes(r *gin.Engine) {
	api := r.Group("/api/v1/waybill")
	{
		api.POST("/render", h.RenderWaybill)
		api.DELETE("/cache", h.InvalidateCache)
		api.GET("/carriers", h.GetCarriers)
	}
	r.GET("/health", h.HealthCheck)
}
