package service

import (
	"fmt"
	"math/rand"
	"strings"
	"time"

	"xxgkami/backend/internal/model"
)

type OrderService struct{ Core *Core }

func NewOrderService(core *Core) *OrderService { return &OrderService{Core: core} }

func (s *OrderService) CreateOrder(req model.CreateOrderRequest) (*model.Order, error) {
	if req.Quantity <= 0 {
		req.Quantity = 1
	}
	if req.CardType == "" {
		req.CardType = "time"
	}
	if req.PaymentMethod == "" {
		req.PaymentMethod = "wechat"
	}
	// Price always comes from the pricing table or the server-side fallback
	// table; a client-supplied unit price must never be trusted.
	unitPrice := 0.0
	duration, totalCount := 0, 0
	if req.PricingID > 0 {
		var pricing model.CardPricing
		if err := s.Core.DB.First(&pricing, req.PricingID).Error; err != nil {
			return nil, NewAppError(400, "卡密规格不存在")
		}
		unitPrice = pricing.Price
		req.CardType = pricing.Type
		if pricing.Type == "time" {
			duration = pricing.Value
		} else {
			totalCount = pricing.Value
		}
		if req.CardSpec == "" {
			req.CardSpec = pricing.Description
		}
	} else {
		if unitPrice <= 0 {
			unitPrice = fallbackPrice(req.CardType, req.CardSpec)
		}
		if req.CardType == "time" {
			duration = parseSpecValue(req.CardSpec)
		} else {
			totalCount = parseSpecValue(req.CardSpec)
		}
	}
	if unitPrice <= 0 {
		return nil, NewAppError(400, "无法确定卡密价格")
	}
	now := time.Now()
	order := model.Order{
		OrderNo: fmt.Sprintf("ORD%s%03d", now.Format("20060102150405"), rand.Intn(1000)),
		UserID:  req.UserID, Username: req.Username, CardType: req.CardType, CardSpec: req.CardSpec,
		Quantity: req.Quantity, UnitPrice: unitPrice, TotalPrice: unitPrice * float64(req.Quantity),
		PaymentMethod: req.PaymentMethod, CreateTime: &now, UpdateTime: &now,
	}
	paymentEnabled := (&SettingsService{Core: s.Core}).Get("payment_enabled", "false") == "true"
	// Persist the order before issuing cards. If card generation fails the
	// order is marked failed instead of leaving orphaned cards behind.
	order.Status = "pending"
	if err := s.Core.DB.Create(&order).Error; err != nil {
		return nil, err
	}
	if !paymentEnabled {
		cards, err := NewCardService(s.Core).CreateCards(model.CreateCardsRequest{
			Count: req.Quantity, CardType: req.CardType, Duration: duration, TotalCount: totalCount,
			VerifyMethod: "web", EncryptionType: "advanced", AllowReverify: 1,
		}, "user", req.UserID, req.Username)
		if err != nil {
			s.Core.DB.Model(&order).Update("status", "failed")
			return nil, err
		}
		keys := make([]string, len(cards))
		for i, c := range cards {
			keys[i] = c.CardKey
		}
		order.CardKeys = strings.Join(keys, ",")
		order.Status = "completed"
		order.PayTime = &now
		if err := s.Core.DB.Model(&order).Updates(map[string]any{
			"status": "completed", "pay_time": now, "card_keys": order.CardKeys, "update_time": now,
		}).Error; err != nil {
			return nil, err
		}
	}
	if req.Email != "" {
		go s.Core.Mail.SendOrderNotification(req.Email, order.OrderNo)
	}
	if order.Status == "completed" {
		s.Core.Hooks.Dispatch("order.completed", map[string]any{"orderNo": order.OrderNo, "userId": order.UserID, "amount": order.TotalPrice})
	}
	s.Core.Chain.Append(fmt.Sprintf("order.created no=%s user=%d amount=%.2f status=%s", order.OrderNo, order.UserID, order.TotalPrice, order.Status))
	return &order, nil
}

func fallbackPrice(cardType, spec string) float64 {
	value := parseSpecValue(spec)
	if cardType == "time" {
		switch value {
		case 7:
			return 0.01
		case 15:
			return 0.02
		case 30:
			return 35
		case 60:
			return 65
		case 90:
			return 90
		case 180:
			return 168
		}
	} else {
		switch value {
		case 50:
			return 12
		case 100:
			return 22
		case 200:
			return 40
		case 500:
			return 95
		case 1000:
			return 180
		}
	}
	return 0
}

func parseSpecValue(spec string) int {
	digits := ""
	for _, r := range spec {
		if r >= '0' && r <= '9' {
			digits += string(r)
		} else if digits != "" {
			break
		}
	}
	var n int
	fmt.Sscanf(digits, "%d", &n)
	return n
}

// CompleteOrder fulfils a pending order after a payment callback.
func (s *OrderService) CompleteOrder(orderNo string) error {
	var order model.Order
	if err := s.Core.DB.Where("order_no = ?", orderNo).First(&order).Error; err != nil {
		return NewAppError(404, "订单不存在")
	}
	if order.Status != "pending" {
		return nil
	}
	duration, totalCount := 0, 0
	if order.CardType == "time" {
		duration = parseSpecValue(order.CardSpec)
	} else {
		totalCount = parseSpecValue(order.CardSpec)
	}
	cards, err := NewCardService(s.Core).CreateCards(model.CreateCardsRequest{
		Count: order.Quantity, CardType: order.CardType, Duration: duration, TotalCount: totalCount,
		VerifyMethod: "web", EncryptionType: "advanced", AllowReverify: 1,
	}, "user", order.UserID, order.Username)
	if err != nil {
		return err
	}
	keys := make([]string, len(cards))
	for i, c := range cards {
		keys[i] = c.CardKey
	}
	now := time.Now()
	err = s.Core.DB.Model(&order).Updates(map[string]any{
		"status": "completed", "pay_time": now, "update_time": now, "card_keys": strings.Join(keys, ","),
	}).Error
	if err == nil {
		s.Core.Hooks.Dispatch("order.completed", map[string]any{"orderNo": order.OrderNo, "userId": order.UserID, "amount": order.TotalPrice})
		s.Core.Chain.Append(fmt.Sprintf("order.completed no=%s user=%d amount=%.2f", order.OrderNo, order.UserID, order.TotalPrice))
	}
	return err
}

func (s *OrderService) Search(orderID, username, status, cardType, startTime, endTime string) []model.Order {
	q := s.Core.DB.Model(&model.Order{})
	if orderID != "" {
		q = q.Where("order_no LIKE ?", "%"+orderID+"%")
	}
	if username != "" {
		q = q.Where("username LIKE ?", "%"+username+"%")
	}
	if status != "" && status != "all" {
		q = q.Where("status = ?", status)
	}
	if cardType != "" && cardType != "all" {
		q = q.Where("card_type = ?", cardType)
	}
	if startTime != "" {
		q = q.Where("create_time >= ?", startTime+" 00:00:00")
	}
	if endTime != "" {
		q = q.Where("create_time <= ?", endTime+" 23:59:59")
	}
	var rows []model.Order
	q.Order("create_time DESC").Find(&rows)
	return rows
}

func (s *OrderService) ByUser(userID uint) []model.Order {
	var rows []model.Order
	s.Core.DB.Where("user_id = ?", userID).Order("create_time DESC").Find(&rows)
	return rows
}

func (s *OrderService) UpdateStatus(orderNo, status string) error {
	// Marking a pending order completed must also issue its cards. Doing a
	// bare status UPDATE here would silently produce a paid order with no
	// card_keys, which is exactly what an admin "完成" action must avoid.
	if status == "completed" {
		return s.CompleteOrder(orderNo)
	}
	now := time.Now()
	res := s.Core.DB.Model(&model.Order{}).Where("order_no = ?", orderNo).
		Updates(map[string]any{"status": status, "update_time": now})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return NewAppError(404, "订单不存在")
	}
	return nil
}

func (s *OrderService) RevenueStats(days int) []map[string]any {
	type row struct {
		Date   string
		Amount float64
		Count  int
	}
	var rows []row
	s.Core.DB.Model(&model.Order{}).Select("DATE(create_time) as date, SUM(total_price) as amount, COUNT(*) as count").
		Where("create_time >= ? AND status = 'completed'", time.Now().AddDate(0, 0, -days)).
		Group("DATE(create_time)").Order("date ASC").Scan(&rows)
	out := make([]map[string]any, len(rows))
	for i, r := range rows {
		out[i] = map[string]any{"date": r.Date, "amount": r.Amount, "count": r.Count}
	}
	return out
}
