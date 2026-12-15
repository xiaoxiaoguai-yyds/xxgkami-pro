package service

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"xxgkami/backend/internal/model"
)

type MaintenanceService struct{ Core *Core }

func (s *MaintenanceService) Get() model.MaintenanceSettings {
	var row model.MaintenanceSettings
	if err := s.Core.DB.First(&row, 1).Error; err != nil {
		return model.MaintenanceSettings{ID: 1, Enabled: false, Content: "系统正在维护中，请稍后访问。"}
	}
	return row
}

func (s *MaintenanceService) Update(settings model.MaintenanceSettings) error {
	settings.ID = 1
	var existing model.MaintenanceSettings
	err := s.Core.DB.First(&existing, 1).Error
	wasEnabled := existing.Enabled
	if err != nil {
		if err := s.Core.DB.Create(&settings).Error; err != nil {
			return err
		}
	} else {
		if err := s.Core.DB.Save(&settings).Error; err != nil {
			return err
		}
	}
	if !wasEnabled && settings.Enabled {
		go s.notifyUsers(settings)
		s.Core.Hooks.Dispatch("maintenance.start", map[string]any{"content": settings.Content, "time": settings.MaintenanceTime, "startTime": settings.StartTime})
	}
	return nil
}

func (s *MaintenanceService) notifyUsers(settings model.MaintenanceSettings) {
	var users []model.User
	s.Core.DB.Where("status = 1 AND email <> ''").Find(&users)
	settingsSvc := &SettingsService{Core: s.Core}
	systemName := settingsSvc.Get("systemName", "XXG卡密系统")
	subject := settings.EmailSubject
	if subject == "" {
		subject = "系统维护通知"
	}
	tpl := settings.EmailTemplate
	if tpl == "" {
		tpl = "系统将于 {time} 进行维护，请提前做好准备。"
	}
	for _, user := range users {
		content := strings.NewReplacer(
			"{username}", user.Username,
			"{time}", settings.MaintenanceTime,
			"{startTime}", settings.StartTime,
			"{duration}", settings.MaintenanceTime,
			"{systemName}", systemName,
		).Replace(tpl)
		html := fmt.Sprintf("<p>%s，%s 你好，</p><p>%s</p><p>请等待系统维护完成后继续使用！</p>", systemName, user.Username, content)
		s.Core.Mail.SendMaintenanceEmail(user.Email, subject, html)
		time.Sleep(2 * time.Second)
	}
}

func (s *MaintenanceService) ClearCache() error {
	dir := filepath.Join(s.Core.Cfg.UploadDir, "temp")
	return removeDirContents(dir)
}

func (s *MaintenanceService) ClearLogs() error {
	dir := s.Core.Cfg.LogDir
	return removeDirContentsExcept(dir, "backend.log")
}

func removeDirContents(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		if entry.IsDir() {
			_ = os.RemoveAll(path)
		} else {
			_ = os.Remove(path)
		}
	}
	return nil
}

func removeDirContentsExcept(dir, keep string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		if entry.Name() == keep {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if entry.IsDir() {
			_ = os.RemoveAll(path)
		} else {
			_ = os.Remove(path)
		}
	}
	return nil
}

type BackupService struct{ Core *Core }

func (s *BackupService) CreateBackup() (string, error) {
	dir := s.Core.Cfg.BackupDir
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := "backup_" + time.Now().Format("20060102150405") + ".sql"
	path := filepath.Join(dir, name)
	if err := s.portableDump(path); err != nil {
		return "", err
	}
	s.retention()
	return path, nil
}

// portableDump writes a complete logical SQL backup that works for both MySQL
// and SQLite. mysqldump is used first when available because it preserves
// views/triggers; otherwise a generic row-level dump is produced.
func (s *BackupService) portableDump(path string) error {
	if s.Core.Cfg.DBDriver == "mysql" {
		if _, err := exec.LookPath("mysqldump"); err == nil {
			args := []string{"--single-transaction", "--skip-lock-tables", "--routines", "--triggers"}
			if user, pass, addr, db, ok := parseMySQLDSN(s.Core.Cfg.DBDSN); ok {
				host, port := addr, "3306"
				if i := strings.LastIndex(addr, ":"); i > 0 {
					host, port = addr[:i], addr[i+1:]
				}
				args = append(args, "-h", host, "-P", port, "-u", user, "-p"+pass, db)
				cmd := exec.Command("mysqldump", args...)
				out, err := os.Create(path)
				if err == nil {
					cmd.Stdout = out
					runErr := cmd.Run()
					out.Close()
					if runErr == nil {
						return nil
					}
				}
			}
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	defer w.Flush()
	fmt.Fprintf(w, "-- XXG KAMI backup %s\n-- driver: %s\n", time.Now().Format(time.RFC3339), s.Core.Cfg.DBDriver)
	tables, err := s.Core.DB.Migrator().GetTables()
	if err != nil {
		return err
	}
	for _, table := range tables {
		rows, err := s.Core.DB.Raw("SELECT * FROM " + quoteIdent(table)).Rows()
		if err != nil {
			continue
		}
		cols, _ := rows.Columns()
		fmt.Fprintf(w, "\n-- table: %s\n", table)
		if ddl := s.tableDDL(table); ddl != "" {
			fmt.Fprintf(w, "DROP TABLE IF EXISTS %s;\n%s;\n", quoteIdent(table), ddl)
		}
		for rows.Next() {
			values := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range values {
				ptrs[i] = &values[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				continue
			}
			parts := make([]string, len(values))
			for i, v := range values {
				parts[i] = sqlLiteral(v)
			}
			fmt.Fprintf(w, "INSERT INTO %s (%s) VALUES (%s);\n", quoteIdent(table), quoteColumns(cols), strings.Join(parts, ", "))
		}
		rows.Close()
	}
	return nil
}

// tableDDL returns a portable CREATE TABLE statement for the current driver.
func (s *BackupService) tableDDL(table string) string {
	if s.Core.Cfg.DBDriver == "sqlite" {
		var sql string
		s.Core.DB.Raw("SELECT sql FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&sql)
		return sql
	}
	var name, ddl string
	if err := s.Core.DB.Raw("SHOW CREATE TABLE "+quoteIdent(table)).Row().Scan(&name, &ddl); err == nil {
		ddl = strings.ReplaceAll(ddl, "CREATE TABLE `", "CREATE TABLE IF NOT EXISTS `")
		return ddl
	}
	return ""
}

func quoteIdent(s string) string { return "`" + strings.ReplaceAll(s, "`", "``") + "`" }

func quoteColumns(cols []string) string {
	out := make([]string, len(cols))
	for i, c := range cols {
		out[i] = quoteIdent(c)
	}
	return strings.Join(out, ", ")
}

func sqlLiteral(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case []byte:
		return sqlLiteral(string(x))
	case string:
		return "'" + strings.NewReplacer("\\", "\\\\", "'", "''", "\x00", "\\0", "\n", "\\n", "\r", "\\r").Replace(x) + "'"
	case time.Time:
		return "'" + x.Format("2006-01-02 15:04:05") + "'"
	case bool:
		if x {
			return "1"
		}
		return "0"
	default:
		return fmt.Sprintf("%v", x)
	}
}

// parseMySQLDSN extracts user/password/address/database from a go-sql-driver
// style DSN such as root:pass@tcp(127.0.0.1:3306)/kami?charset=utf8mb4.
func parseMySQLDSN(dsn string) (user, pass, addr, db string, ok bool) {
	at := strings.LastIndex(dsn, "@")
	if at < 0 {
		return "", "", "", "", false
	}
	cred := dsn[:at]
	rest := dsn[at+1:]
	user, pass = cred, ""
	if i := strings.Index(cred, ":"); i >= 0 {
		user, pass = cred[:i], cred[i+1:]
	}
	if !strings.HasPrefix(rest, "tcp(") {
		return "", "", "", "", false
	}
	rest = strings.TrimPrefix(rest, "tcp(")
	end := strings.Index(rest, ")")
	if end < 0 {
		return "", "", "", "", false
	}
	addr = rest[:end]
	rest = rest[end+1:]
	rest = strings.TrimPrefix(rest, "/")
	if i := strings.Index(rest, "?"); i >= 0 {
		rest = rest[:i]
	}
	db = rest
	return user, pass, addr, db, db != ""
}

func (s *BackupService) retention() {
	keep := 8
	var setting model.Setting
	if err := s.Core.DB.Where("name = ?", "backupRetention").First(&setting).Error; err == nil {
		if n := parseSpecValue(setting.Value); n > 0 {
			keep = n
		}
	}
	entries, err := os.ReadDir(s.Core.Cfg.BackupDir)
	if err != nil {
		return
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "backup_") && strings.HasSuffix(e.Name(), ".sql") {
			files = append(files, e.Name())
		}
	}
	if len(files) <= keep {
		return
	}
	// names embed the timestamp, so lexical order == chronological order
	for i := 0; i < len(files)-keep; i++ {
		if err := os.Remove(filepath.Join(s.Core.Cfg.BackupDir, files[i])); err != nil {
			log.Printf("[backup] cleanup %s: %v", files[i], err)
		}
	}
}

func NewMaintenanceService(core *Core) *MaintenanceService { return &MaintenanceService{Core: core} }
func NewBackupService(core *Core) *BackupService           { return &BackupService{Core: core} }
