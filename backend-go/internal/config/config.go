package config

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

// Config holds all runtime configuration, loaded from environment variables.
// The defaults are production-friendly except DB password, which must be set
// through DB_DSN or the install wizard.
type Config struct {
	Port          string
	ContextPath   string
	DBDriver      string // mysql | sqlite
	DBDSN         string
	JWTSecret     string
	JWTIssuer     string
	AccessTTLMin  int
	RefreshTTLMin int
	UploadDir     string
	BackupDir     string
	LogDir        string
	KeyDir        string
	SiteURL       string
	CORSOrigins   []string
	RedisAddr     string
	RedisPassword string
	RedisDB       int
	RunMigrations bool
	Seed          bool
	GinMode       string
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v, ok := os.LookupEnv(key); ok {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return n
		}
	}
	return def
}

func envBool(key string, def bool) bool {
	if v, ok := os.LookupEnv(key); ok {
		b, err := strconv.ParseBool(strings.TrimSpace(v))
		if err == nil {
			return b
		}
	}
	return def
}

func Load() *Config {
	loadDotEnv()
	return &Config{
		Port:          env("PORT", "8080"),
		ContextPath:   env("CONTEXT_PATH", "/api"),
		DBDriver:      env("DB_DRIVER", "mysql"),
		DBDSN:         env("DB_DSN", "root:password@tcp(127.0.0.1:3306)/kami?charset=utf8mb4&parseTime=True&loc=Local"),
		JWTSecret:     env("JWT_SECRET", "xxg_kami_secure_access_token_secret_key_2025_must_be_long_enough"),
		JWTIssuer:     env("JWT_ISSUER", "xxgkami"),
		AccessTTLMin:  envInt("ACCESS_TTL_MIN", 60),
		RefreshTTLMin: envInt("REFRESH_TTL_MIN", 7*24*60),
		UploadDir:     env("UPLOAD_DIR", "uploads"),
		BackupDir:     env("BACKUP_DIR", "backups"),
		LogDir:        env("LOG_DIR", "logs"),
		KeyDir:        env("KEY_DIR", "keys"),
		SiteURL:       env("SITE_URL", "http://localhost:5173"),
		CORSOrigins:   strings.Split(env("CORS_ORIGINS", "*"), ","),
		RedisAddr:     env("REDIS_ADDR", ""),
		RedisPassword: env("REDIS_PASSWORD", ""),
		RedisDB:       envInt("REDIS_DB", 0),
		RunMigrations: envBool("RUN_MIGRATIONS", true),
		Seed:          envBool("SEED", true),
		GinMode:       env("GIN_MODE", "release"),
	}
}

// loadDotEnv reads a local .env file written by `cmd/install` (or Docker
// users) without requiring any third-party dependency. Existing environment
// variables always take precedence over file values.
func loadDotEnv() {
	for _, path := range []string{".env", "../.env"} {
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			line = strings.TrimPrefix(line, "export ")
			key, value, ok := strings.Cut(line, "=")
			if !ok {
				continue
			}
			key = strings.TrimSpace(key)
			value = strings.TrimSpace(value)
			value = strings.Trim(value, `"'`)
			if key == "" {
				continue
			}
			if _, exists := os.LookupEnv(key); !exists {
				_ = os.Setenv(key, value)
			}
		}
		_ = f.Close()
		return
	}
}
