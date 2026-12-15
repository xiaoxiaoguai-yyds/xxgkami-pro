package service

import (
	"fmt"
	"strings"
	"time"

	"xxgkami/backend/internal/model"
)

// AnalyticsService implements the roadmap "高级数据分析".
type AnalyticsService struct{ Core *Core }

type DailyPoint struct {
	Date      string  `json:"date"`
	NewUsers  int64   `json:"newUsers"`
	NewCards  int64   `json:"newCards"`
	UsedCards int64   `json:"usedCards"`
	Revenue   float64 `json:"revenue"`
}

func (s *AnalyticsService) Overview(days int) map[string]any {
	if days <= 0 {
		days = 30
	}
	since := time.Now().AddDate(0, 0, -days)
	var totalCards, usedCards, activeCards, totalUsers, newUsers, orderCount int64
	var revenue float64
	s.Core.DB.Model(&model.Card{}).Count(&totalCards)
	s.Core.DB.Model(&model.Card{}).Where("status IN (1,4)").Count(&usedCards)
	s.Core.DB.Model(&model.Card{}).Where("status = 0").Count(&activeCards)
	s.Core.DB.Model(&model.User{}).Count(&totalUsers)
	s.Core.DB.Model(&model.User{}).Where("create_time >= ?", since).Count(&newUsers)
	s.Core.DB.Model(&model.Order{}).Where("create_time >= ? AND status = 'completed'", since).Count(&orderCount)
	s.Core.DB.Model(&model.Order{}).Select("IFNULL(SUM(total_price),0)").Where("create_time >= ? AND status = 'completed'", since).Scan(&revenue)
	usageRate := 0.0
	if totalCards > 0 {
		usageRate = float64(usedCards) / float64(totalCards) * 100
	}
	avgOrder := 0.0
	if orderCount > 0 {
		avgOrder = revenue / float64(orderCount)
	}
	return map[string]any{
		"totalCards": totalCards, "usedCards": usedCards, "activeCards": activeCards, "totalUsers": totalUsers,
		"newUsers": newUsers, "orderCount": orderCount, "revenue": revenue, "totalRevenue": revenue,
		"usageRate":     fmt.Sprintf("%.2f", usageRate),
		"avgOrderValue": fmt.Sprintf("%.2f", avgOrder), "days": days,
	}
}

func (s *AnalyticsService) Trend(days int) []DailyPoint {
	if days <= 0 {
		days = 30
	}
	if days > 365 {
		days = 365
	}
	points := make([]DailyPoint, 0, days)
	byDate := map[string]*DailyPoint{}
	for i := days - 1; i >= 0; i-- {
		d := time.Now().AddDate(0, 0, -i).Format("2006-01-02")
		p := DailyPoint{Date: d}
		points = append(points, p)
		byDate[d] = &points[len(points)-1]
	}
	type row struct {
		Date  string
		Count int64
		Sum   float64
	}
	var userRows, cardRows, usedRows, orderRows []row
	s.Core.DB.Model(&model.User{}).Select("DATE(create_time) as date, COUNT(*) as count").
		Where("create_time >= ?", time.Now().AddDate(0, 0, -days)).Group("DATE(create_time)").Scan(&userRows)
	s.Core.DB.Model(&model.Card{}).Select("DATE(create_time) as date, COUNT(*) as count").
		Where("create_time >= ?", time.Now().AddDate(0, 0, -days)).Group("DATE(create_time)").Scan(&cardRows)
	s.Core.DB.Model(&model.Card{}).Select("DATE(use_time) as date, COUNT(*) as count").
		Where("use_time >= ? AND status IN (1,4)", time.Now().AddDate(0, 0, -days)).Group("DATE(use_time)").Scan(&usedRows)
	s.Core.DB.Model(&model.Order{}).Select("DATE(create_time) as date, COUNT(*) as count, IFNULL(SUM(total_price),0) as sum").
		Where("create_time >= ? AND status = 'completed'", time.Now().AddDate(0, 0, -days)).Group("DATE(create_time)").Scan(&orderRows)
	apply := func(rows []row, field string) {
		for _, r := range rows {
			if p, ok := byDate[normDate(r.Date)]; ok {
				switch field {
				case "users":
					p.NewUsers = r.Count
				case "cards":
					p.NewCards = r.Count
				case "used":
					p.UsedCards = r.Count
				case "revenue":
					p.Revenue = r.Sum
				}
			}
		}
	}
	apply(userRows, "users")
	apply(cardRows, "cards")
	apply(usedRows, "used")
	apply(orderRows, "revenue")
	return points
}

func normDate(d string) string {
	if len(d) >= 10 {
		return d[:10]
	}
	return d
}

func (s *AnalyticsService) Retention() map[string]any {
	var total, active7, active30 int64
	s.Core.DB.Model(&model.User{}).Count(&total)
	s.Core.DB.Model(&model.User{}).Where("last_login_time >= ?", time.Now().AddDate(0, 0, -7)).Count(&active7)
	s.Core.DB.Model(&model.User{}).Where("last_login_time >= ?", time.Now().AddDate(0, 0, -30)).Count(&active30)
	pct := func(n int64) float64 {
		if total == 0 {
			return 0
		}
		return float64(n) / float64(total) * 100
	}
	// card repurchase: users with >=2 orders
	type userCount struct {
		UserID uint
		Count  int64
	}
	var repeat int64
	var rows []userCount
	s.Core.DB.Model(&model.Order{}).Select("user_id, COUNT(*) as count").Where("status = 'completed'").
		Group("user_id").Having("COUNT(*) >= 2").Scan(&rows)
	repeat = int64(len(rows))
	return map[string]any{"totalUsers": total, "active7d": active7, "active30d": active30,
		"retention7d": fmt.Sprintf("%.1f", pct(active7)), "retention30d": fmt.Sprintf("%.1f", pct(active30)),
		"repurchaseUsers": repeat}
}

func (s *AnalyticsService) ExportCSV(days int) string {
	points := s.Trend(days)
	var sb strings.Builder
	sb.WriteString("date,newUsers,newCards,usedCards,revenue\n")
	for _, p := range points {
		fmt.Fprintf(&sb, "%s,%d,%d,%d,%.2f\n", p.Date, p.NewUsers, p.NewCards, p.UsedCards, p.Revenue)
	}
	return sb.String()
}
