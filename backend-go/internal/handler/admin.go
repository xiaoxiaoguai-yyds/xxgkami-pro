package handler

import (
	"github.com/gin-gonic/gin"

	"xxgkami/backend/internal/model"
	"xxgkami/backend/internal/service"
)

// ---- users ----

func (h *Handler) AdminListUsers(c *gin.Context) {
	page := queryInt(c, "page", 1)
	size := queryInt(c, "size", 10)
	if size > 9999 {
		size = 9999
	}
	users, total := service.NewUserService(h.Core).GetUserList(page, size, c.Query("keyword"))
	for i := range users {
		users[i].Password = ""
		users[i].AccessToken = ""
		users[i].RefreshToken = ""
	}
	// Java-compatible raw object (the Vue admin page reads res.users/res.total).
	c.JSON(200, gin.H{"users": users, "total": total, "page": page, "size": size})
}

func (h *Handler) AdminCreateUser(c *gin.Context) {
	var req model.AdminUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	user, err := service.NewUserService(h.Core).CreateUser(req)
	if err != nil {
		HandleError(c, err)
		return
	}
	user.Password = ""
	h.audit(c, "user.create", "创建用户 "+user.Username)
	SuccessMsg(c, "用户创建成功", user)
}

func (h *Handler) AdminUpdateUser(c *gin.Context) {
	var req model.AdminUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	if err := service.NewUserService(h.Core).UpdateUser(paramUint(c, "id"), req); err != nil {
		HandleError(c, err)
		return
	}
	h.audit(c, "user.update", "更新用户 ID="+c.Param("id"))
	SuccessMsg(c, "用户更新成功", nil)
}

func (h *Handler) AdminDeleteUser(c *gin.Context) {
	if err := service.NewUserService(h.Core).DeleteUser(paramUint(c, "id")); err != nil {
		HandleError(c, err)
		return
	}
	h.audit(c, "user.delete", "删除用户 ID="+c.Param("id"))
	SuccessMsg(c, "用户删除成功", nil)
}

func (h *Handler) AdminUpdateUserStatus(c *gin.Context) {
	var req struct {
		Status int `json:"status"`
	}
	_ = c.ShouldBindJSON(&req)
	if err := service.NewUserService(h.Core).UpdateStatus(paramUint(c, "id"), req.Status); err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "状态更新成功", nil)
}

// ---- api keys ----

func (h *Handler) ApiKeyList(c *gin.Context) {
	keys, err := service.NewApiKeyService(h.Core).List()
	if err != nil {
		HandleError(c, err)
		return
	}
	c.JSON(200, keys)
}

func (h *Handler) ApiKeyCreate(c *gin.Context) {
	var req model.ApiKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	key, err := service.NewApiKeyService(h.Core).Create(req)
	if err != nil {
		HandleError(c, err)
		return
	}
	h.audit(c, "apikey.create", "创建API密钥 "+key.KeyName)
	c.JSON(200, key)
}

func (h *Handler) ApiKeyUpdate(c *gin.Context) {
	var req model.ApiKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	if err := service.NewApiKeyService(h.Core).Update(paramUint(c, "id"), req); err != nil {
		HandleError(c, err)
		return
	}
	h.audit(c, "apikey.update", "更新API密钥 ID="+c.Param("id"))
	c.Status(200)
}

func (h *Handler) ApiKeyDelete(c *gin.Context) {
	if err := service.NewApiKeyService(h.Core).Delete(paramUint(c, "id")); err != nil {
		HandleError(c, err)
		return
	}
	h.audit(c, "apikey.delete", "删除API密钥 ID="+c.Param("id"))
	c.Status(200)
}

func (h *Handler) ApiKeyAssignUser(c *gin.Context) {
	var req struct {
		UserID uint `json:"userId"`
	}
	_ = c.ShouldBindJSON(&req)
	if err := service.NewApiKeyService(h.Core).AssignUser(paramUint(c, "id"), req.UserID); err != nil {
		HandleError(c, err)
		return
	}
	c.Status(200)
}

func (h *Handler) ApiKeyUnassignUser(c *gin.Context) {
	if err := service.NewApiKeyService(h.Core).UnassignUser(paramUint(c, "id"), paramUint(c, "userId")); err != nil {
		HandleError(c, err)
		return
	}
	c.Status(200)
}

// ---- audit & sessions ----

func (h *Handler) AuditLogs(c *gin.Context) {
	page := queryInt(c, "page", 1)
	size := queryInt(c, "size", 20)
	var rows []model.OperationLog
	var total int64
	q := h.Core.DB.Model(&model.OperationLog{})
	if t := c.Query("type"); t != "" {
		q = q.Where("operation_type = ?", t)
	}
	q.Count(&total)
	q.Order("create_time DESC").Offset((page - 1) * size).Limit(size).Find(&rows)
	Success(c, gin.H{"logs": rows, "total": total, "page": page, "size": size})
}

func (h *Handler) AllSessions(c *gin.Context) {
	var rows []model.UserSession
	h.Core.DB.Order("last_activity DESC").Limit(200).Find(&rows)
	Success(c, rows)
}

func (h *Handler) audit(c *gin.Context, opType, content string) {
	id := 0
	name := ""
	if v, ok := c.Get("userID"); ok {
		id, _ = v.(int)
	}
	if v, ok := c.Get("username"); ok {
		name, _ = v.(string)
	}
	h.Core.Audit.Log(uint(id), name, opType, content, c.ClientIP())
}
