package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"xxgkami/backend/internal/config"
	"xxgkami/backend/internal/handler"
	"xxgkami/backend/internal/i18n"
	"xxgkami/backend/internal/service"
	"xxgkami/backend/internal/store"
	"xxgkami/backend/internal/util"
)

func main() {
	cfg := config.Load()
	if cfg.GinMode == "" {
		cfg.GinMode = gin.ReleaseMode
	}
	gin.SetMode(cfg.GinMode)

	db, err := store.Init(cfg)
	if err != nil {
		log.Fatalf("database init failed: %v", err)
	}
	keys, err := util.LoadOrCreateKeyManager(cfg.KeyDir)
	if err != nil {
		log.Fatalf("load keys failed: %v", err)
	}
	jwt := util.NewJWTManager(cfg.JWTSecret, cfg.JWTIssuer, time.Duration(cfg.AccessTTLMin)*time.Minute, time.Duration(cfg.RefreshTTLMin)*time.Minute)
	translator := i18n.New()
	core := service.NewCore(db, cfg, jwt, keys, translator)
	monitor := service.NewMonitorService(core)
	online := service.NewOnlineUserService()
	h := handler.New(core, monitor, online)

	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery())
	h.RegisterRoutes(r)
	r.Static("/uploads", cfg.UploadDir)
	publicDir := firstDir("public", "../public")
	dist := firstDir("dist", "../dist")
	if dist != "" {
		// Vite emits hashed JS/CSS under dist/assets; public files (images)
		// are copied into the same directory during `npm run build`.
		r.Static("/assets", filepath.Join(dist, "assets"))
		if publicDir != "" {
			r.StaticFile("/favicon.ico", filepath.Join(publicDir, "favicon.ico"))
		}
	} else if publicDir != "" {
		r.Static("/assets", filepath.Join(publicDir, "assets"))
		r.StaticFile("/favicon.ico", filepath.Join(publicDir, "favicon.ico"))
	}

	// Serve the built Vue SPA when available (production single-binary mode).
	if dist != "" {
		r.Static("/dist", dist)
		r.NoRoute(func(c *gin.Context) {
			path := c.Request.URL.Path
			if strings.HasPrefix(path, cfg.ContextPath) {
				c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "API not found"})
				return
			}
			file := filepath.Clean(filepath.Join(dist, strings.TrimPrefix(path, "/")))
			root := filepath.Clean(dist) + string(os.PathSeparator)
			if strings.HasPrefix(file, root) {
				if stat, err := os.Stat(file); err == nil && !stat.IsDir() {
					c.File(file)
					return
				}
			}
			c.File(filepath.Join(dist, "index.html"))
		})
	}

	addr := ":" + cfg.Port
	srv := &http.Server{Addr: addr, Handler: r, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		log.Printf("XXG KAMI Go backend listening on %s (context=%s, driver=%s)", addr, cfg.ContextPath, cfg.DBDriver)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("shutdown error: %v", err)
	}
	fmt.Println("server stopped")
}

// firstDir returns the first existing directory from candidates.
func firstDir(candidates ...string) string {
	for _, dir := range candidates {
		if stat, err := os.Stat(dir); err == nil && stat.IsDir() {
			return dir
		}
	}
	return ""
}
