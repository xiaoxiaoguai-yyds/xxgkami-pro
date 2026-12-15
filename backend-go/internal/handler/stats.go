package handler

import (
	"time"

	"github.com/gin-gonic/gin"

	"xxgkami/backend/internal/model"
)

func (h *Handler) DashboardStats(c *gin.Context) {
	var totalKeys, usedKeys, activeKeys, totalUsers int64
	h.Core.DB.Model(&model.Card{}).Count(&totalKeys)
	h.Core.DB.Model(&model.Card{}).Where("status IN (1,4)").Count(&usedKeys)
	h.Core.DB.Model(&model.Card{}).Where("status = 0").Count(&activeKeys)
	h.Core.DB.Model(&model.User{}).Count(&totalUsers)
	// The Vue overview reads these keys directly (no envelope), like the Java controller.
	c.JSON(200, gin.H{"totalKeys": totalKeys, "usedKeys": usedKeys, "activeKeys": activeKeys, "totalUsers": totalUsers})
}

func (h *Handler) UserActivityStats(c *gin.Context) {
	days := queryInt(c, "days", 7)
	var active, inactive int64
	h.Core.DB.Model(&model.User{}).Where("last_login_time >= ?", time.Now().AddDate(0, 0, -days)).Count(&active)
	h.Core.DB.Model(&model.User{}).Where("last_login_time < ? OR last_login_time IS NULL", time.Now().AddDate(0, 0, -days)).Count(&inactive)
	c.JSON(200, gin.H{"active": active, "inactive": inactive})
}
