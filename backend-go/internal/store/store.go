package store

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	gomysql "github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"xxgkami/backend/internal/config"
	"xxgkami/backend/internal/model"
)

// Init opens the configured database and runs migrations.
func Init(cfg *config.Config) (*gorm.DB, error) {
	var dialector gorm.Dialector
	if cfg.DBDriver == "sqlite" {
		dsn := cfg.DBDSN
		if dsn == "" {
			dsn = "data/kami.db"
		}
		if dir := filepath.Dir(dsn); dir != "." && dir != "" {
			_ = os.MkdirAll(dir, 0o755)
		}
		dialector = sqlite.Open(dsn)
	} else {
		if err := ensureMySQLDatabase(cfg.DBDSN); err != nil {
			return nil, fmt.Errorf("create database: %w", err)
		}
		dialector = mysql.Open(cfg.DBDSN)
	}

	db, err := gorm.Open(dialector, &gorm.Config{
		Logger:  logger.Default.LogMode(logger.Warn),
		NowFunc: func() time.Time { return time.Now().Local() },
	})
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	if cfg.RunMigrations {
		if err := db.AutoMigrate(allModels()...); err != nil {
			return nil, fmt.Errorf("auto migrate: %w", err)
		}
		ensureIndexes(db)
	}
	if cfg.Seed {
		if err := Seed(db); err != nil {
			return nil, fmt.Errorf("seed: %w", err)
		}
	}
	return db, nil
}

// ensureMySQLDatabase makes a fresh MySQL install work without a manual
// `CREATE DATABASE`: it connects to the server without a database selected
// and creates the configured schema (utf8mb4) when missing.
func ensureMySQLDatabase(dsn string) error {
	cfg, err := gomysql.ParseDSN(dsn)
	if err != nil {
		return err
	}
	dbName := cfg.DBName
	if dbName == "" {
		return nil
	}
	cfg.DBName = ""
	conn, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = conn.Exec("CREATE DATABASE IF NOT EXISTS `" + strings.ReplaceAll(dbName, "`", "``") + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci")
	return err
}

func allModels() []any {
	return []any{
		&model.Admin{}, &model.User{}, &model.ApiKey{}, &model.UserAPIKey{},
		&model.Card{}, &model.CardCipher{}, &model.CardStatus{}, &model.CardPricing{},
		&model.Order{}, &model.Setting{}, &model.Feature{}, &model.Slide{},
		&model.SocialUser{}, &model.VerificationCode{}, &model.UserSession{},
		&model.OperationLog{}, &model.MaintenanceSettings{}, &model.ApiKeyMachineSpecRedemption{},
		&model.Plugin{}, &model.BlockchainBlock{}, &model.Tenant{}, &model.OAuthClient{},
		&model.ApiRequestLog{},
	}
}

func ensureIndexes(db *gorm.DB) {
	// Best-effort indexes that older installations may lack. Check first so
	// repeated startups stay quiet on both MySQL and SQLite.
	indexes := []struct {
		table, name, stmt string
	}{
		{"cards", "idx_cards_machine_code", "CREATE INDEX idx_cards_machine_code ON cards(machine_code)"},
		{"cards", "idx_cards_api_key_id", "CREATE INDEX idx_cards_api_key_id ON cards(api_key_id)"},
		{"orders", "idx_orders_user_id", "CREATE INDEX idx_orders_user_id ON orders(user_id)"},
		{"operation_logs", "idx_operation_logs_create_time", "CREATE INDEX idx_operation_logs_create_time ON operation_logs(create_time)"},
	}
	for _, idx := range indexes {
		if db.Migrator().HasIndex(idx.table, idx.name) {
			continue
		}
		_ = db.Exec(idx.stmt).Error
	}
}

// Seed inserts the default settings and demo data on a fresh installation.
func Seed(db *gorm.DB) error {
	now := time.Now()

	defaults := map[string]string{
		"site_title": "小小怪卡密验证系统", "site_subtitle": "专业的卡密验证解决方案",
		"copyright_text": "小小怪卡密系统 - All Rights Reserved", "contact_qq_group": "123456789",
		"contact_wechat_qr": "assets/images/wechat-qr.jpg", "contact_email": "support@example.com",
		"api_enabled": "1", "api_key": "", "smtp_server": "smtp.qq.com", "smtp_port": "465",
		"smtp_email": "", "smtp_password": "", "smtp_ssl": "true", "sender_name": "XXG卡密系统",
		"notify_user_reg": "true", "notify_order_create": "true", "notify_key_used": "false",
		"notify_sys_maint": "true", "notify_sec_alert": "true",
		"tpl_user_reg":     "欢迎注册XXG卡密系统！您的账户已成功创建。",
		"tpl_order_notify": "您的订单已创建成功，订单号：{orderNumber}，请及时查看。",
		"tpl_sys_maint":    "系统将于{time}进行维护，预计维护时间{duration}，请提前做好准备。",
		"systemName":       "XXG卡密系统", "systemDescription": "专业的卡密管理系统",
		"defaultLanguage": "zh-CN", "timezone": "Asia/Shanghai", "autoBackup": "true",
		"backupFrequency": "daily", "backupRetention": "8", "dataCompression": "true",
		"payment_enabled": "true", "epay_api_url": "https://www.ezfpy.cn/", "epay_pid": "F2338",
		"epay_key": "", "epay_notify_url": "", "epay_return_url": "", "site_url": "http://localhost:5173",
		"oauth_url": "https://baoxian18.com", "oauth_appid": "", "oauth_appkey": "",
		"oauth_login_types": "qq,wx,alipay", "oauth_callback_domain": "",
		"qqLogin": "false", "authenticatorLogin": "false", "aggregatedLogin": "false",
		"wechat_appid": "", "wechat_secret": "", "plugin_enabled": "true",
		"ai_enabled": "true", "blockchain_enabled": "true", "tenant_enabled": "true",
		"jwt_access_ttl_min": "60", "jwt_refresh_ttl_min": "10080",
	}
	for name, value := range defaults {
		var count int64
		db.Model(&model.Setting{}).Where("name = ?", name).Count(&count)
		if count == 0 {
			if err := db.Create(&model.Setting{Name: name, Value: value}).Error; err != nil {
				return err
			}
		}
	}

	// Default tenant.
	var tenantCount int64
	db.Model(&model.Tenant{}).Count(&tenantCount)
	if tenantCount == 0 {
		db.Create(&model.Tenant{Name: "XXG 卡密", Code: "default", Plan: "enterprise", Status: 1, CreateTime: &now})
	}

	// Default administrator: admin / admin123 (change after first login).
	var adminCount int64
	db.Model(&model.Admin{}).Count(&adminCount)
	if adminCount == 0 {
		hash, _ := bcrypt.GenerateFromPassword([]byte("admin123"), bcrypt.DefaultCost)
		db.Create(&model.Admin{Username: "admin", Password: string(hash), Email: "admin@example.com", Role: "super_admin", TenantID: 1, CreateTime: &now})
		log.Println("[seed] created default administrator: admin / admin123")
	}

	// Pricing.
	var pricingCount int64
	db.Model(&model.CardPricing{}).Count(&pricingCount)
	if pricingCount == 0 {
		prices := []model.CardPricing{
			{Type: "time", Value: 7, Price: 0.01, Description: "7天时间卡"},
			{Type: "time", Value: 15, Price: 0.02, Description: "15天时间卡"},
			{Type: "time", Value: 30, Price: 35, Description: "30天时间卡"},
			{Type: "time", Value: 60, Price: 65, Description: "60天时间卡"},
			{Type: "time", Value: 90, Price: 90, Description: "90天时间卡"},
			{Type: "time", Value: 180, Price: 168, Description: "180天时间卡"},
			{Type: "count", Value: 50, Price: 12, Description: "50次使用卡"},
			{Type: "count", Value: 100, Price: 22, Description: "100次使用卡"},
			{Type: "count", Value: 200, Price: 40, Description: "200次使用卡"},
			{Type: "count", Value: 500, Price: 95, Description: "500次使用卡"},
			{Type: "count", Value: 1000, Price: 180, Description: "1000次使用卡"},
		}
		for i := range prices {
			prices[i].CreateTime = &now
			prices[i].UpdateTime = &now
			db.Create(&prices[i])
		}
	}

	// Features.
	var featureCount int64
	db.Model(&model.Feature{}).Count(&featureCount)
	if featureCount == 0 {
		features := []model.Feature{
			{Icon: "fas fa-shield-alt", Title: "安全可靠", Description: "采用先进的加密技术，确保卡密数据安全\n数据加密存储\n防暴力破解\n安全性验证", SortOrder: 1, Status: 1},
			{Icon: "fas fa-code", Title: "API接口", Description: "提供完整的API接口，方便快速接入\nRESTful API\n多种验证方式\n详细文档支持", SortOrder: 2, Status: 1},
			{Icon: "fas fa-tachometer-alt", Title: "高效稳定", Description: "高性能架构设计，确保系统稳定运行\n毫秒级响应\n高并发支持\n99.9%可用性", SortOrder: 3, Status: 1},
			{Icon: "fas fa-chart-line", Title: "数据统计", Description: "实时数据统计和分析，掌握运营情况\n实时监控\n趋势分析\n数据导出", SortOrder: 4, Status: 1},
		}
		for i := range features {
			db.Create(&features[i])
		}
	}

	// Slides.
	var slideCount int64
	db.Model(&model.Slide{}).Count(&slideCount)
	if slideCount == 0 {
		slides := []model.Slide{
			{Title: "安全可靠的验证系统", Description: "采用先进加密技术保障数据安全", ImageURL: "assets/images/slide1.jpg", SortOrder: 1, Status: 1, CreateTime: &now},
			{Title: "便捷高效的验证流程", Description: "简单几步即可完成卡密验证", ImageURL: "assets/images/slide2.jpg", SortOrder: 2, Status: 1, CreateTime: &now},
			{Title: "完整的API接口", Description: "提供完善的开发接口支持", ImageURL: "assets/images/slide3.jpg", SortOrder: 3, Status: 1, CreateTime: &now},
		}
		for i := range slides {
			db.Create(&slides[i])
		}
	}

	// Maintenance settings singleton.
	var maintCount int64
	db.Model(&model.MaintenanceSettings{}).Count(&maintCount)
	if maintCount == 0 {
		db.Create(&model.MaintenanceSettings{ID: 1, Enabled: false, Content: "系统正在维护中，请稍后访问。", MaintenanceTime: "8小时", EmailSubject: "小小怪卡密系统维护通知", EmailTemplate: ""})
	}

	// Demo API key.
	var keyCount int64
	db.Model(&model.ApiKey{}).Count(&keyCount)
	if keyCount == 0 {
		db.Create(&model.ApiKey{
			KeyName: "默认密钥", APIKey: randomHex(16), KeyValue: newUUID(), Name: "API Key",
			Description: "系统初始化自动创建", Status: 1, CreateTime: &now, UpdateTime: &now,
		})
	}
	return nil
}
