package handler

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"xxgkami/backend/internal/model"
)

// ---- public site content (PHP index.php / slides / features) ----

func (h *Handler) PublicSlides(c *gin.Context) {
	var rows []model.Slide
	h.Core.DB.Where("status = 1").Order("sort_order ASC, id ASC").Find(&rows)
	Success(c, rows)
}

func (h *Handler) PublicFeatures(c *gin.Context) {
	var rows []model.Feature
	h.Core.DB.Where("status = 1").Order("sort_order ASC, id ASC").Find(&rows)
	Success(c, rows)
}

// PublicStats powers the public landing page counters without exposing the
// detailed admin dashboard.
func (h *Handler) PublicStats(c *gin.Context) {
	var totalKeys, usedKeys, activeKeys, totalUsers int64
	h.Core.DB.Model(&model.Card{}).Count(&totalKeys)
	h.Core.DB.Model(&model.Card{}).Where("status IN (1,4)").Count(&usedKeys)
	h.Core.DB.Model(&model.Card{}).Where("status = 0").Count(&activeKeys)
	h.Core.DB.Model(&model.User{}).Count(&totalUsers)
	usageRate := 0.0
	if totalKeys > 0 {
		usageRate = float64(usedKeys) / float64(totalKeys) * 100
	}
	c.JSON(200, gin.H{
		"totalKeys": totalKeys, "usedKeys": usedKeys, "activeKeys": activeKeys,
		"totalUsers": totalUsers, "usageRate": usageRate,
	})
}

// ---- admin content management ----

type slideRequest struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	ImageURL    string `json:"imageUrl"`
	ImageURLAlt string `json:"image_url"`
	SortOrder   int    `json:"sortOrder"`
	Status      *int   `json:"status"`
}

func (h *Handler) AdminListSlides(c *gin.Context) {
	var rows []model.Slide
	h.Core.DB.Order("sort_order ASC, id ASC").Find(&rows)
	Success(c, rows)
}

func (h *Handler) AdminCreateSlide(c *gin.Context) {
	var req slideRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	now := time.Now()
	status := 1
	if req.Status != nil {
		status = *req.Status
	}
	imageURL := req.ImageURL
	if imageURL == "" {
		imageURL = req.ImageURLAlt
	}
	row := model.Slide{Title: req.Title, Description: req.Description, ImageURL: imageURL, SortOrder: req.SortOrder, Status: status, CreateTime: &now}
	if err := h.Core.DB.Create(&row).Error; err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "轮播创建成功", row)
}

func (h *Handler) AdminUpdateSlide(c *gin.Context) {
	var req slideRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	updates := map[string]any{}
	if req.Title != "" {
		updates["title"] = req.Title
	}
	if req.Description != "" {
		updates["description"] = req.Description
	}
	imageURL := req.ImageURL
	if imageURL == "" {
		imageURL = req.ImageURLAlt
	}
	if imageURL != "" {
		updates["image_url"] = imageURL
	}
	updates["sort_order"] = req.SortOrder
	if req.Status != nil {
		updates["status"] = *req.Status
	}
	if err := h.Core.DB.Model(&model.Slide{}).Where("id = ?", paramUint(c, "id")).Updates(updates).Error; err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "轮播更新成功", nil)
}

func (h *Handler) AdminDeleteSlide(c *gin.Context) {
	if err := h.Core.DB.Delete(&model.Slide{}, paramUint(c, "id")).Error; err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "轮播删除成功", nil)
}

type featureRequest struct {
	Icon        string `json:"icon"`
	Title       string `json:"title"`
	Description string `json:"description"`
	SortOrder   int    `json:"sortOrder"`
	Status      *int   `json:"status"`
}

func (h *Handler) AdminListFeatures(c *gin.Context) {
	var rows []model.Feature
	h.Core.DB.Order("sort_order ASC, id ASC").Find(&rows)
	Success(c, rows)
}

func (h *Handler) AdminCreateFeature(c *gin.Context) {
	var req featureRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	status := 1
	if req.Status != nil {
		status = *req.Status
	}
	row := model.Feature{Icon: req.Icon, Title: req.Title, Description: req.Description, SortOrder: req.SortOrder, Status: status}
	if err := h.Core.DB.Create(&row).Error; err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "功能创建成功", row)
}

func (h *Handler) AdminUpdateFeature(c *gin.Context) {
	var req featureRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	updates := map[string]any{}
	if req.Icon != "" {
		updates["icon"] = req.Icon
	}
	if req.Title != "" {
		updates["title"] = req.Title
	}
	if req.Description != "" {
		updates["description"] = req.Description
	}
	updates["sort_order"] = req.SortOrder
	if req.Status != nil {
		updates["status"] = *req.Status
	}
	if err := h.Core.DB.Model(&model.Feature{}).Where("id = ?", paramUint(c, "id")).Updates(updates).Error; err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "功能更新成功", nil)
}

func (h *Handler) AdminDeleteFeature(c *gin.Context) {
	if err := h.Core.DB.Delete(&model.Feature{}, paramUint(c, "id")).Error; err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "功能删除成功", nil)
}

// AdminUploadImage handles slide/feature image uploads (PHP home/settings.php).
func (h *Handler) AdminUploadImage(c *gin.Context) {
	file, err := c.FormFile("file")
	if err != nil {
		Fail(c, 400, "请选择要上传的图片")
		return
	}
	if file.Size > 5*1024*1024 {
		Fail(c, 400, "图片大小不能超过 5MB")
		return
	}
	ext := strings.ToLower(filepath.Ext(file.Filename))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp":
	default:
		Fail(c, 400, "只支持 jpg/png/gif/webp 图片")
		return
	}
	dir := filepath.Join(h.Core.Cfg.UploadDir, "images")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		HandleError(c, err)
		return
	}
	base := filepath.Base(file.Filename)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	name := fmt.Sprintf("%d_%s%s", time.Now().UnixNano(), strings.ReplaceAll(stem, " ", "_"), ext)
	if err := c.SaveUploadedFile(file, filepath.Join(dir, name)); err != nil {
		HandleError(c, err)
		return
	}
	Success(c, gin.H{"url": "/uploads/images/" + name})
}
