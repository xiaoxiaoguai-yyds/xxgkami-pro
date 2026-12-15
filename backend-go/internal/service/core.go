package service

import (
	"errors"
	"log"
	"sync/atomic"
	"time"

	"gorm.io/gorm"

	"xxgkami/backend/internal/config"
	"xxgkami/backend/internal/i18n"
	"xxgkami/backend/internal/model"
	"xxgkami/backend/internal/util"
)

// Core wires shared dependencies into all service implementations.
type Core struct {
	DB    *gorm.DB
	Cfg   *config.Config
	JWT   *util.JWTManager
	Keys  *util.KeyManager
	I18n  *i18n.Translator
	Mail  *EmailService
	Hooks *PluginService
	Chain *BlockchainService
	Audit *AuditService
}

func NewCore(db *gorm.DB, cfg *config.Config, jwt *util.JWTManager, keys *util.KeyManager, tr *i18n.Translator) *Core {
	c := &Core{DB: db, Cfg: cfg, JWT: jwt, Keys: keys, I18n: tr}
	c.Audit = &AuditService{Core: c}
	c.Hooks = &PluginService{Core: c}
	c.Chain = &BlockchainService{Core: c}
	c.Mail = &EmailService{Core: c}
	return c
}

// SettingsService handles the key/value settings table.
type SettingsService struct{ Core *Core }

func (s *SettingsService) All() map[string]string {
	var rows []model.Setting
	s.Core.DB.Find(&rows)
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.Name] = r.Value
	}
	return out
}

func (s *SettingsService) Get(name, def string) string {
	var row model.Setting
	if err := s.Core.DB.Where("name = ?", name).First(&row).Error; err == nil {
		return row.Value
	}
	return def
}

func (s *SettingsService) Set(name, value string) error {
	var row model.Setting
	err := s.Core.DB.Where("name = ?", name).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return s.Core.DB.Create(&model.Setting{Name: name, Value: value}).Error
	}
	if err != nil {
		return err
	}
	return s.Core.DB.Model(&row).Update("value", value).Error
}

func (s *SettingsService) Save(values map[string]string) error {
	return s.Core.DB.Transaction(func(tx *gorm.DB) error {
		for k, v := range values {
			var row model.Setting
			err := tx.Where("name = ?", k).First(&row).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				if err := tx.Create(&model.Setting{Name: k, Value: v}).Error; err != nil {
					return err
				}
				continue
			}
			if err != nil {
				return err
			}
			if err := tx.Model(&row).Update("value", v).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *SettingsService) Bool(name string, def bool) bool {
	v := s.Get(name, "")
	if v == "" {
		return def
	}
	return v == "true" || v == "1"
}

// AuditService writes operation logs used by enterprise audit features.
type AuditService struct{ Core *Core }

func (a *AuditService) Log(adminID uint, adminName, opType, content, ip string) {
	entry := model.OperationLog{
		AdminID: adminID, AdminUsername: adminName, OperationType: opType,
		OperationContent: content, IPAddress: ip, CreateTime: time.Now(),
	}
	if err := a.Core.DB.Create(&entry).Error; err != nil {
		log.Printf("[audit] %s %s: %v", opType, content, err)
	}
}

// SystemMonitorService gathers runtime statistics.
type MonitorService struct {
	Core         *Core
	startedAt    time.Time
	requestCount int64
	errorCount   int64
	totalNanos   int64
}

func NewMonitorService(core *Core) *MonitorService {
	return &MonitorService{Core: core, startedAt: time.Now()}
}

func (m *MonitorService) Record(d ...time.Duration) {
	atomic.AddInt64(&m.requestCount, 1)
	for _, v := range d {
		atomic.AddInt64(&m.totalNanos, int64(v))
	}
}
func (m *MonitorService) RecordError()          { atomic.AddInt64(&m.errorCount, 1) }
func (m *MonitorService) Uptime() time.Duration { return time.Since(m.startedAt) }
func (m *MonitorService) RequestCount() int64   { return atomic.LoadInt64(&m.requestCount) }
func (m *MonitorService) ErrorCount() int64     { return atomic.LoadInt64(&m.errorCount) }
func (m *MonitorService) AvgResponseMS() float64 {
	n := atomic.LoadInt64(&m.requestCount)
	if n == 0 {
		return 0
	}
	return float64(atomic.LoadInt64(&m.totalNanos)) / float64(n) / float64(time.Millisecond)
}

// helper functions shared by services
func nowPtr() *time.Time { t := time.Now(); return &t }

func parseBoolString(v string, def bool) bool {
	if v == "" {
		return def
	}
	return v == "true" || v == "1"
}
