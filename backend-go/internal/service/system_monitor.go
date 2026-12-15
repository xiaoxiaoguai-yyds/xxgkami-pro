package service

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"xxgkami/backend/internal/model"
)

type SystemMonitorService struct {
	Core    *Core
	Monitor *MonitorService
	dbCalls int64
}

func NewSystemMonitorService(core *Core, monitor *MonitorService) *SystemMonitorService {
	return &SystemMonitorService{Core: core, Monitor: monitor}
}

func (s *SystemMonitorService) Database() map[string]any {
	start := time.Now()
	sqlDB, err := s.Core.DB.DB()
	if err != nil {
		return map[string]any{"status": "offline", "error": err.Error()}
	}
	if err := sqlDB.Ping(); err != nil {
		return map[string]any{"status": "offline", "responseTime": time.Since(start).Milliseconds(), "error": err.Error()}
	}
	if s.Core.Cfg.DBDriver == "sqlite" {
		var version string
		_ = s.Core.DB.Raw("SELECT sqlite_version()").Scan(&version).Error
		var tableCount int64
		_ = s.Core.DB.Raw("SELECT COUNT(*) FROM sqlite_master WHERE type='table'").Scan(&tableCount).Error
		sizeMB := float64(0)
		if fi, statErr := os.Stat(s.Core.Cfg.DBDSN); statErr == nil {
			sizeMB = float64(fi.Size()) / 1024 / 1024
		}
		return map[string]any{
			"status": "online", "responseTime": time.Since(start).Milliseconds(), "databaseName": filepath.Base(s.Core.Cfg.DBDSN),
			"databaseVersion": version, "driverName": "SQLite", "driverVersion": "3.x", "url": s.Core.Cfg.DBDSN,
			"activeConnections": 1, "maxConnections": 1, "databaseSize": fmt.Sprintf("%.2f MB", sizeMB),
			"tableCount": tableCount, "lastCheck": time.Now().Format("2006-01-02 15:04:05"),
		}
	}
	var version string
	_ = s.Core.DB.Raw("SELECT VERSION()").Scan(&version).Error
	var threads, maxConn int
	s.Core.DB.Raw("SHOW STATUS LIKE 'Threads_connected'").Row().Scan(new(string), &threads)
	s.Core.DB.Raw("SHOW VARIABLES LIKE 'max_connections'").Row().Scan(new(string), &maxConn)
	var tableCount int64
	s.Core.DB.Raw("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE()").Scan(&tableCount)
	var sizeMB float64
	s.Core.DB.Raw("SELECT IFNULL(SUM(data_length+index_length)/1024/1024,0) FROM information_schema.tables WHERE table_schema = DATABASE()").Scan(&sizeMB)
	return map[string]any{
		"status": "online", "responseTime": time.Since(start).Milliseconds(), "databaseName": mysqlDatabaseName(s.Core.Cfg.DBDSN),
		"databaseVersion": version, "driverName": "MySQL", "driverVersion": "8.0", "url": s.Core.Cfg.DBDSN,
		"activeConnections": threads, "maxConnections": maxConn, "databaseSize": fmt.Sprintf("%.2f MB", sizeMB),
		"tableCount": tableCount, "lastCheck": time.Now().Format("2006-01-02 15:04:05"),
	}
}

func (s *SystemMonitorService) System() map[string]any {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	usedMB := float64(mem.Alloc) / 1024 / 1024
	maxMB := float64(mem.Sys) / 1024 / 1024
	memPercent := 0.0
	if maxMB > 0 {
		memPercent = usedMB / maxMB * 100
	}
	// Prefer real host gauges (Linux); fall back to Go runtime heap numbers on
	// development hosts.
	cpuUsage := hostCPUUsage()
	if hostUsed, hostTotal, hostPct := hostMemory(); hostTotal > 0 {
		usedMB, maxMB, memPercent = hostUsed, hostTotal, hostPct
	}
	diskUsed, diskTotal, diskPct := hostDiskUsage()
	formatGB := func(mb float64) string {
		if mb >= 1024 {
			return fmt.Sprintf("%.2f GB", mb/1024)
		}
		return fmt.Sprintf("%.2f MB", mb)
	}
	return map[string]any{
		"osName": runtime.GOOS, "osVersion": runtime.GOOS, "osArch": runtime.GOARCH,
		"availableProcessors": runtime.NumCPU(), "cpuUsage": fmt.Sprintf("%.2f", cpuUsage),
		"memoryUsage": fmt.Sprintf("%.2f", memPercent), "usedMemory": formatGB(usedMB),
		"maxMemory": formatGB(maxMB), "diskUsage": fmt.Sprintf("%.2f", diskPct),
		"diskUsed": fmt.Sprintf("%.2f GB", diskUsed), "diskTotal": fmt.Sprintf("%.2f GB", diskTotal),
		"javaVersion": "Go " + runtime.Version(), "jvmName": "Go Runtime",
		"goroutines": runtime.NumGoroutine(), "lastCheck": time.Now().Format("2006-01-02 15:04:05"),
	}
}

func (s *SystemMonitorService) API() map[string]any {
	requests := int64(0)
	errorsCount := int64(0)
	if s.Monitor != nil {
		requests = s.Monitor.RequestCount()
		errorsCount = s.Monitor.ErrorCount()
	}
	successRate := 100.0
	if requests > 0 {
		successRate = float64(requests-errorsCount) / float64(requests) * 100
	}
	avgResponse := 0.0
	if s.Monitor != nil {
		avgResponse = s.Monitor.AvgResponseMS()
	}
	return map[string]any{
		"status": "online", "uptime": formatUptime(s.Monitor), "requestCount": requests,
		"successRate": fmt.Sprintf("%.2f", successRate), "errorRate": fmt.Sprintf("%.2f", 100-successRate),
		"errorCount": errorsCount, "avgResponseTime": fmt.Sprintf("%.2f", avgResponse), "lastCheck": time.Now().Format("2006-01-02 15:04:05"),
	}
}

func formatUptime(m *MonitorService) string {
	if m == nil {
		return "0分钟"
	}
	d := m.Uptime()
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	if days > 0 {
		return fmt.Sprintf("%d天 %d小时", days, hours)
	}
	if hours > 0 {
		return fmt.Sprintf("%d小时 %d分钟", hours, int(d.Minutes())%60)
	}
	return fmt.Sprintf("%d分钟", int(d.Minutes()))
}

func (s *SystemMonitorService) Users(online *OnlineUserService) map[string]any {
	onlineUsers := online.List()
	var total int64
	s.Core.DB.Model(&model.User{}).Where("status = 1").Count(&total)
	var recent []model.User
	s.Core.DB.Where("last_login_time >= ?", time.Now().Add(-2*time.Hour)).Order("last_login_time DESC").Limit(10).Find(&recent)
	return map[string]any{"onlineCount": len(onlineUsers), "onlineUsers": onlineUsers, "totalUsers": total,
		"recentUsers": recent, "lastCheck": time.Now().Format("2006-01-02 15:04:05")}
}

func (s *SystemMonitorService) All(online *OnlineUserService) map[string]any {
	return map[string]any{"database": s.Database(), "system": s.System(), "api": s.API(), "users": s.Users(online),
		"timestamp": time.Now().UnixMilli()}
}

// mysqlDatabaseName extracts the schema name from a go-sql-driver DSN such as
// root:pass@tcp(127.0.0.1:3306)/kami?charset=utf8mb4.
func mysqlDatabaseName(dsn string) string {
	if i := strings.LastIndex(dsn, "/"); i >= 0 {
		name := dsn[i+1:]
		if j := strings.Index(name, "?"); j >= 0 {
			name = name[:j]
		}
		if name != "" {
			return name
		}
	}
	return "kami"
}
