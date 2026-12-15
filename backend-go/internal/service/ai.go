package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"xxgkami/backend/internal/model"
)

// AIService implements the roadmap "AI智能推荐". It supports an
// OpenAI-compatible external endpoint configured in settings and always has a
// deterministic local fallback so the feature works out of the box.
type AIService struct{ Core *Core }

func (s *AIService) Recommend(userID uint) map[string]any {
	var orders []model.Order
	if userID > 0 {
		s.Core.DB.Where("user_id = ?", userID).Order("create_time DESC").Limit(10).Find(&orders)
	}
	preferred := "time"
	for _, o := range orders {
		if o.CardType != "" {
			preferred = o.CardType
			break
		}
	}
	var prices []model.CardPricing
	s.Core.DB.Where("type = ?", preferred).Order("value ASC").Find(&prices)
	if len(prices) == 0 {
		s.Core.DB.Order("price ASC").Limit(3).Find(&prices)
	}
	limit := len(prices)
	if limit > 3 {
		limit = 3
	}
	recommendations := make([]map[string]any, 0, limit)
	for _, p := range prices[:limit] {
		reason := "高性价比之选"
		if p.Value >= 180 || p.Value >= 500 {
			reason = "长期使用更划算"
		} else if p.Value <= 7 || p.Value <= 50 {
			reason = "适合初次体验"
		}
		recommendations = append(recommendations, map[string]any{
			"pricingId": p.ID, "type": p.Type, "value": p.Value, "price": p.Price,
			"description": p.Description, "reason": reason,
		})
	}
	return map[string]any{"preferredType": preferred, "recommendations": recommendations,
		"message": "根据您的购买历史为您推荐"}
}

func (s *AIService) Chat(message string) map[string]any {
	settings := &SettingsService{Core: s.Core}
	apiURL := strings.TrimRight(settings.Get("ai_api_url", ""), "/")
	apiKey := settings.Get("ai_api_key", "")
	if apiURL != "" && apiKey != "" {
		if answer, err := s.callLLM(apiURL, apiKey, settings.Get("ai_model", "gpt-4o-mini"), message); err == nil {
			return map[string]any{"reply": answer, "source": "llm"}
		}
	}
	return map[string]any{"reply": s.localAnswer(message), "source": "local"}
}

func (s *AIService) localAnswer(message string) string {
	msg := strings.ToLower(message)
	switch {
	case strings.Contains(message, "卡密") && (strings.Contains(message, "多少") || strings.Contains(msg, "count")):
		var total, active, used int64
		s.Core.DB.Model(&model.Card{}).Count(&total)
		s.Core.DB.Model(&model.Card{}).Where("status = 0").Count(&active)
		s.Core.DB.Model(&model.Card{}).Where("status IN (1,4)").Count(&used)
		return fmt.Sprintf("当前共 %d 张卡密：未使用 %d 张，已使用 %d 张。", total, active, used)
	case strings.Contains(message, "用户") || strings.Contains(msg, "user"):
		var total int64
		s.Core.DB.Model(&model.User{}).Count(&total)
		return fmt.Sprintf("当前系统共有 %d 个用户。", total)
	case strings.Contains(message, "收入") || strings.Contains(message, "销售") || strings.Contains(msg, "revenue"):
		var revenue float64
		var count int64
		s.Core.DB.Model(&model.Order{}).Select("IFNULL(SUM(total_price),0)").Where("status = 'completed'").Scan(&revenue)
		s.Core.DB.Model(&model.Order{}).Where("status = 'completed'").Count(&count)
		return fmt.Sprintf("已完成订单 %d 笔，累计收入 %.2f 元。", count, revenue)
	case strings.Contains(message, "帮助") || strings.Contains(msg, "help"):
		return "我可以回答卡密数量、用户数量、销售数据等问题，也可以根据设置接入外部 AI 大模型。"
	default:
		return "您好，我是 XXG 卡密系统智能助手。您可以问我：当前卡密数量、用户数量、销售情况等。"
	}
}

func (s *AIService) callLLM(apiURL, apiKey, modelName, message string) (string, error) {
	body, _ := json.Marshal(map[string]any{
		"model": modelName,
		"messages": []map[string]string{
			{"role": "system", "content": "你是XXG卡密系统的智能助手，请用中文简洁回答用户问题。"},
			{"role": "user", "content": message},
		},
	})
	req, err := http.NewRequest(http.MethodPost, apiURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed.Choices) == 0 {
		return "", fmt.Errorf("invalid llm response")
	}
	return parsed.Choices[0].Message.Content, nil
}

func (s *AIService) Analyze() map[string]any {
	analytics := &AnalyticsService{Core: s.Core}
	overview := analytics.Overview(30)
	trend := analytics.Trend(30)
	insights := []string{}
	if rate, ok := overview["usageRate"].(string); ok {
		insights = append(insights, "近30天卡密使用率 "+rate+"%")
	}
	if len(trend) >= 7 {
		last7, prev7 := 0.0, 0.0
		for i := len(trend) - 7; i < len(trend); i++ {
			last7 += trend[i].Revenue
		}
		for i := len(trend) - 14; i < len(trend)-7; i++ {
			if i >= 0 {
				prev7 += trend[i].Revenue
			}
		}
		if prev7 > 0 {
			growth := (last7 - prev7) / prev7 * 100
			insights = append(insights, fmt.Sprintf("最近7天收入环比 %.1f%%", growth))
		}
	}
	insights = append(insights, "建议关注高价值套餐并优化低频卡密规格")
	return map[string]any{"overview": overview, "insights": insights, "generatedAt": time.Now().Format("2006-01-02 15:04:05")}
}
