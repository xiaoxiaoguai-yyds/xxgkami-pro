package handler

import (
	"io"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"

	"xxgkami/backend/internal/model"
	"xxgkami/backend/internal/service"
)

func (h *Handler) currentUserID(c *gin.Context) uint {
	if v, ok := c.Get("userID"); ok {
		if id, ok := v.(int); ok && id > 0 {
			return uint(id)
		}
	}
	return 0
}

func (h *Handler) GetProfile(c *gin.Context) {
	id := h.currentUserID(c)
	if id == 0 {
		Fail(c, 401, "请先登录")
		return
	}
	profile, err := service.NewUserService(h.Core).GetProfile(id)
	if err != nil {
		HandleError(c, err)
		return
	}
	c.JSON(200, profile)
}

func (h *Handler) UpdateProfile(c *gin.Context) {
	id := h.currentUserID(c)
	if id == 0 {
		Fail(c, 401, "请先登录")
		return
	}
	var req model.UpdateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	if err := service.NewUserService(h.Core).UpdateProfile(id, req); err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "个人信息更新成功", nil)
}

func (h *Handler) UploadAvatar(c *gin.Context) {
	id := h.currentUserID(c)
	if id == 0 {
		Fail(c, 401, "请先登录")
		return
	}
	file, err := c.FormFile("file")
	if err != nil {
		Fail(c, 400, "请选择要上传的头像文件")
		return
	}
	if file.Size > 2*1024*1024 {
		Fail(c, 400, "头像大小不能超过 2MB")
		return
	}
	f, err := file.Open()
	if err != nil {
		HandleError(c, err)
		return
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		HandleError(c, err)
		return
	}
	ext := strings.ToLower(filepath.Ext(file.Filename))
	if ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".gif" && ext != ".webp" {
		Fail(c, 400, "仅支持 JPG/PNG/GIF/WEBP 格式")
		return
	}
	url, err := service.NewUserService(h.Core).SaveAvatar(id, file.Filename, data)
	if err != nil {
		HandleError(c, err)
		return
	}
	c.JSON(200, gin.H{"success": true, "url": url, "message": "头像上传成功"})
}

func (h *Handler) ChangePassword(c *gin.Context) {
	id := h.currentUserID(c)
	if id == 0 {
		Fail(c, 401, "请先登录")
		return
	}
	var req model.ChangePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	if err := service.NewUserService(h.Core).ChangePassword(id, req.OldPassword, req.NewPassword); err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "密码修改成功", nil)
}

func (h *Handler) GetSocialBindings(c *gin.Context) {
	id := h.currentUserID(c)
	if id == 0 {
		Fail(c, 401, "请先登录")
		return
	}
	Success(c, service.NewUserService(h.Core).SocialBindings(id))
}

func (h *Handler) BindSocial(c *gin.Context) {
	id := h.currentUserID(c)
	if id == 0 {
		Fail(c, 401, "请先登录")
		return
	}
	var req struct {
		Token string `json:"token"`
	}
	_ = c.ShouldBindJSON(&req)
	if err := service.NewUserService(h.Core).BindSocial(id, req.Token); err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "绑定成功", nil)
}

func (h *Handler) UnbindSocial(c *gin.Context) {
	id := h.currentUserID(c)
	if id == 0 {
		Fail(c, 401, "请先登录")
		return
	}
	var req struct {
		Type string `json:"type"`
	}
	_ = c.ShouldBindJSON(&req)
	if err := service.NewUserService(h.Core).UnbindSocial(id, req.Type); err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "解绑成功", nil)
}
