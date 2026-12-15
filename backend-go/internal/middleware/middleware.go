package middleware

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"xxgkami/backend/internal/i18n"
	"xxgkami/backend/internal/service"
	"xxgkami/backend/internal/util"
)

// CORS mirrors the Java WebConfig: allow any origin pattern with credentials.
func CORS() gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Access-Control-Allow-Credentials", "true")
			c.Header("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS,HEAD")
			c.Header("Access-Control-Allow-Headers", "Authorization,Content-Type,X-API-KEY,X-Requested-With")
			c.Header("Access-Control-Expose-Headers", "Content-Length,Content-Type")
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

// OptionalAuth parses a Bearer token when present and stores identity in the
// context. It never rejects the request; individual routes require auth.
func OptionalAuth(core *service.Core) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if strings.HasPrefix(header, "Bearer ") {
			if claims, err := core.JWT.Parse(strings.TrimPrefix(header, "Bearer ")); err == nil && util.ClaimString(claims, "type") == "access" {
				c.Set("claims", claims)
				c.Set("userID", util.ClaimInt(claims, "id"))
				c.Set("username", util.ClaimString(claims, "sub"))
				c.Set("role", util.ClaimString(claims, "role"))
			}
		}
		c.Next()
	}
}

// RequireRole rejects requests without a valid access token of the given role.
func RequireRole(core *service.Core, roles ...string) gin.HandlerFunc {
	allowed := make(map[string]bool, len(roles))
	for _, r := range roles {
		allowed[r] = true
	}
	return func(c *gin.Context) {
		claims, ok := c.Get("claims")
		if !ok {
			unauthorized(c)
			return
		}
		cm, ok := claims.(util.JWTClaims)
		if !ok {
			unauthorized(c)
			return
		}
		if util.ClaimString(cm, "type") != "access" {
			unauthorized(c)
			return
		}
		role := util.ClaimString(cm, "role")
		if len(allowed) > 0 && !allowed[role] {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"code": 403, "message": "无权限执行此操作", "success": false})
			return
		}
		c.Next()
	}
}

func unauthorized(c *gin.Context) {
	c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"code": 401, "message": "Unauthorized: Login required or token expired", "success": false})
}

// RateLimit is a lightweight fixed-window limiter for public API endpoints.
type bucket struct {
	count int
	reset time.Time
}

func RateLimit(limit int, window time.Duration) gin.HandlerFunc {
	var mu sync.Mutex
	buckets := map[string]*bucket{}
	return func(c *gin.Context) {
		key := c.ClientIP()
		mu.Lock()
		now := time.Now()
		if len(buckets) > 4096 {
			for k, v := range buckets {
				if now.After(v.reset) {
					delete(buckets, k)
				}
			}
		}
		b, exists := buckets[key]
		if !exists || now.After(b.reset) {
			b = &bucket{count: 0, reset: now.Add(window)}
			buckets[key] = b
		}
		b.count++
		limited := b.count > limit
		mu.Unlock()
		if limited {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"success": false, "message": "请求过于频繁，请稍后再试", "code": 429})
			return
		}
		c.Next()
	}
}

// Metrics records request counts for the system monitor.
func Metrics(monitor *service.MonitorService) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		if monitor != nil {
			monitor.Record(time.Since(start))
			if c.Writer.Status() >= 500 {
				monitor.RecordError()
			}
		}
	}
}

// I18n sets the response language from ?lang or Accept-Language.
func I18n(core *service.Core) gin.HandlerFunc {
	return func(c *gin.Context) {
		lang := c.Query("lang")
		if lang == "" {
			lang = c.GetHeader("X-Lang")
		}
		if lang == "" {
			lang = c.GetHeader("Accept-Language")
		}
		c.Set("lang", i18n.Normalize(lang))
		c.Next()
	}
}
