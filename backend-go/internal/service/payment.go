package service

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"xxgkami/backend/internal/model"
)

// PaymentService integrates the Epay (易支付) gateway used by the original PHP
// system and completes orders on verified callbacks.
type PaymentService struct{ Core *Core }

func NewPaymentService(core *Core) *PaymentService { return &PaymentService{Core: core} }

func (p *PaymentService) IsEnabled() bool {
	return (&SettingsService{Core: p.Core}).Get("payment_enabled", "false") == "true"
}

func (p *PaymentService) CreatePaymentURL(order *model.Order, paymentMethod string) (string, error) {
	settings := &SettingsService{Core: p.Core}
	apiURL := strings.TrimRight(settings.Get("epay_api_url", ""), "/")
	pid := settings.Get("epay_pid", "")
	key := settings.Get("epay_key", "")
	if apiURL == "" || pid == "" || key == "" {
		return "", NewAppError(400, "支付系统未配置")
	}
	if paymentMethod == "" {
		paymentMethod = order.PaymentMethod
	}
	if paymentMethod == "" {
		paymentMethod = "alipay"
	}
	siteURL := strings.TrimRight(settings.Get("site_url", p.Core.Cfg.SiteURL), "/")
	notifyURL := settings.Get("epay_notify_url", "")
	if notifyURL == "" {
		notifyURL = siteURL + "/api/payment/notify"
	}
	returnURL := settings.Get("epay_return_url", "")
	if returnURL == "" {
		returnURL = siteURL + "/api/payment/return"
	}
	params := map[string]string{
		"pid": pid, "type": paymentMethod, "out_trade_no": order.OrderNo,
		"notify_url": notifyURL, "return_url": returnURL, "name": order.CardSpec,
		"money": fmt.Sprintf("%.2f", order.TotalPrice), "clientip": "127.0.0.1",
		"device": "pc", "sign_type": "MD5",
	}
	params["sign"] = generateEpaySign(params, key)
	q := url.Values{}
	for k, v := range params {
		q.Set(k, v)
	}
	return apiURL + "/submit.php?" + q.Encode(), nil
}

func generateEpaySign(params map[string]string, key string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		if k == "sign" || k == "sign_type" || params[k] == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+params[k])
	}
	raw := strings.Join(parts, "&") + key
	sum := md5.Sum([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (p *PaymentService) VerifyNotify(params map[string]string) bool {
	key := (&SettingsService{Core: p.Core}).Get("epay_key", "")
	if key == "" {
		return false
	}
	sign := params["sign"]
	if sign == "" {
		return false
	}
	return strings.EqualFold(sign, generateEpaySign(params, key))
}

func (p *PaymentService) HandleNotify(params map[string]string) error {
	if !p.VerifyNotify(params) {
		return NewAppError(400, "签名验证失败")
	}
	if params["trade_status"] != "TRADE_SUCCESS" {
		return NewAppError(400, "支付未成功")
	}
	orderNo := params["out_trade_no"]
	if orderNo == "" {
		return NewAppError(400, "缺少订单号")
	}
	var order model.Order
	if err := p.Core.DB.Where("order_no = ?", orderNo).First(&order).Error; err != nil {
		return NewAppError(404, "订单不存在")
	}
	if params["money"] != "" {
		amount, err := strconv.ParseFloat(params["money"], 64)
		if err != nil || math.Abs(amount-order.TotalPrice) > 0.009 {
			return NewAppError(400, "支付金额与订单不一致")
		}
	}
	if err := NewOrderService(p.Core).CompleteOrder(orderNo); err != nil {
		return err
	}
	p.Core.Hooks.Dispatch("payment.notify", map[string]any{"orderNo": orderNo, "tradeNo": params["trade_no"], "amount": params["money"]})
	p.Core.Chain.Append("payment.success order=" + orderNo + " trade=" + params["trade_no"])
	return nil
}
