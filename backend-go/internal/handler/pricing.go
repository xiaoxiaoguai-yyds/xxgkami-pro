package handler

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"xxgkami/backend/internal/model"
)

func (h *Handler) ListPricing(c *gin.Context) {
	var timeCards, countCards []model.CardPricing
	h.Core.DB.Where("type = ?", "time").Order("value ASC").Find(&timeCards)
	h.Core.DB.Where("type = ?", "count").Order("value ASC").Find(&countCards)
	Success(c, gin.H{"timeCards": timeCards, "countCards": countCards})
}

func (h *Handler) CreatePricing(c *gin.Context) {
	var req model.PricingRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	if req.Type != "time" && req.Type != "count" {
		Fail(c, 400, "卡密类型必须为 time 或 count")
		return
	}
	p := model.CardPricing{Type: req.Type, Value: req.Value, Price: req.Price, Description: req.Description}
	if err := h.Core.DB.Create(&p).Error; err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "添加成功", p)
}

func (h *Handler) UpdatePricing(c *gin.Context) {
	var req model.PricingRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	var p model.CardPricing
	if err := h.Core.DB.First(&p, paramUint(c, "id")).Error; err != nil {
		Fail(c, 404, "规格不存在")
		return
	}
	err := h.Core.DB.Model(&p).Updates(map[string]any{"type": req.Type, "value": req.Value, "price": req.Price, "description": req.Description}).Error
	if err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "更新成功", nil)
}

func (h *Handler) DeletePricing(c *gin.Context) {
	err := h.Core.DB.Delete(&model.CardPricing{}, paramUint(c, "id")).Error
	if err != nil && err != gorm.ErrRecordNotFound {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "删除成功", nil)
}
