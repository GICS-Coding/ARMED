package httpx

import (
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/GICS-Coding/armed/internal/auth"
	"github.com/gin-gonic/gin"
)

const contentSecurityPolicy = "default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"

// SecurityHeaders 设置基础安全响应头。
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Cache-Control", "no-store")
		c.Next()
	}
}

// BodyLimit 限制请求体大小。
func BodyLimit(maxBytes int64) gin.HandlerFunc {
	return BodyLimitWithUpload(maxBytes, maxBytes)
}

// BodyLimitWithUpload 对上传接口使用更大的请求体上限。
func BodyLimitWithUpload(maxBytes, uploadMaxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Body != nil {
			limit := maxBytes
			if c.Request.URL.Path == "/upload" {
				limit = uploadMaxBytes
			}
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		}
		c.Next()
	}
}

// OriginCheck 对非安全方法做同源校验，作为轻量 CSRF 防护。
func OriginCheck(base *url.URL) gin.HandlerFunc {
	allowedHosts := map[string]struct{}{}
	if base != nil && base.Host != "" {
		allowedHosts[hostOnly(base.Host)] = struct{}{}
	}
	return func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
			c.Next()
			return
		}
		origin := c.GetHeader("Origin")
		if origin == "" {
			origin = c.GetHeader("Referer")
		}
		if origin != "" {
			u, err := url.Parse(origin)
			if err != nil || u.Host == "" {
				rejectCrossSite(c)
				return
			}
			host := hostOnly(u.Host)
			_, baseAllowed := allowedHosts[host]
			if !baseAllowed && host != hostOnly(c.Request.Host) {
				rejectCrossSite(c)
				return
			}
		}
		c.Next()
	}
}

// AccessLog 记录结构化访问日志。
func AccessLog(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		attrs := []any{
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"duration_ms", time.Since(start).Milliseconds(),
			"ip", c.ClientIP(),
		}
		if claims := auth.ClaimsFrom(c); claims != nil {
			if uid, err := claims.UserID(); err == nil {
				attrs = append(attrs, "user_id", uid)
			}
		}
		log.Info("http_request", attrs...)
	}
}

func rejectCrossSite(c *gin.Context) {
	if strings.HasPrefix(c.Request.URL.Path, "/api/") {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "跨站请求被拒绝"})
		return
	}
	c.String(http.StatusForbidden, "403 跨站请求被拒绝")
	c.Abort()
}

func hostOnly(hostport string) string {
	host := strings.ToLower(strings.TrimSpace(hostport))
	if h, _, err := net.SplitHostPort(host); err == nil {
		return h
	}
	return host
}
