package handler

import (
	"github.com/gin-gonic/gin"

	"xxgkami/backend/internal/model"
	"xxgkami/backend/internal/service"
)

func (h *Handler) CreateOrder(c *gin.Context) {
	var req model.CreateOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	if req.UserID == 0 {
		req.UserID = h.currentUserID(c)
	}
	if req.Username == "" {
		if v, ok := c.Get("username"); ok {
			req.Username, _ = v.(string)
		}
	}
	order, err := service.NewOrderService(h.Core).CreateOrder(req)
	if err != nil {
		HandleError(c, err)
		return
	}
	paymentURL := ""
	if order.Status == "pending" && service.NewPaymentService(h.Core).IsEnabled() {
		u, err := service.NewPaymentService(h.Core).CreatePaymentURL(order, req.PaymentMethod)
		if err != nil {
			// Payment is enabled but the gateway is not usable. Do not tell the
			// buyer the purchase succeeded while leaving an unpayable order.
			h.Core.DB.Model(order).Update("status", "failed")
			HandleError(c, err)
			return
		}
		paymentURL = u
	}
	c.JSON(200, gin.H{"success": true, "message": "下单成功", "data": order, "paymentUrl": paymentURL})
}

func (h *Handler) ListOrders(c *gin.Context) {
	userID := uint(queryInt(c, "userId", 0))
	role, _ := c.Get("role")
	if role != "admin" && role != "super_admin" {
		own := h.currentUserID(c)
		if own == 0 {
			Fail(c, 401, "请先登录")
			return
		}
		userID = own
	}
	if userID == 0 {
		Fail(c, 400, "缺少 userId 参数")
		return
	}
	c.JSON(200, service.NewOrderService(h.Core).ByUser(userID))
}

func (h *Handler) AdminListOrders(c *gin.Context) {
	rows := service.NewOrderService(h.Core).Search(c.Query("orderId"), c.Query("username"), c.Query("status"), c.Query("cardType"), c.Query("startTime"), c.Query("endTime"))
	Success(c, rows)
}

func (h *Handler) AdminUpdateOrderStatus(c *gin.Context) {
	var req struct {
		OrderNo string `json:"orderNo"`
		Status  string `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	if err := service.NewOrderService(h.Core).UpdateStatus(req.OrderNo, req.Status); err != nil {
		HandleError(c, err)
		return
	}
	h.audit(c, "order.status", "更新订单状态 "+req.OrderNo)
	SuccessMsg(c, "状态更新成功", nil)
}
