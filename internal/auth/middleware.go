package auth

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
)

// SessionCookieName 是存放 JWT 的 HttpOnly Cookie 名称。
const SessionCookieName = "armed_session"

const claimsContextKey = "armed.claims"

// SetClaims 将已认证的用户凭证写入请求上下文。
func SetClaims(c *gin.Context, claims *Claims) {
	c.Set(claimsContextKey, claims)
}

// ClaimsFrom 返回请求上下文中的用户凭证；未登录返回 nil。
func ClaimsFrom(c *gin.Context) *Claims {
	v, ok := c.Get(claimsContextKey)
	if !ok {
		return nil
	}
	claims, _ := v.(*Claims)
	return claims
}

// TokenFromRequest 依次从 Cookie 与 Authorization: Bearer 中取 token。
func TokenFromRequest(c *gin.Context) string {
	if cookie, err := c.Cookie(SessionCookieName); err == nil && cookie != "" {
		return cookie
	}
	authz := c.GetHeader("Authorization")
	if len(authz) > len("Bearer ") && strings.EqualFold(authz[:len("Bearer ")], "Bearer ") {
		return strings.TrimSpace(authz[len("Bearer "):])
	}
	return ""
}

// Optional 在存在有效凭证时写入上下文，但不拒绝游客请求。
func Optional(m *Manager) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := TokenFromRequest(c)
		if raw == "" {
			c.Next()
			return
		}
		claims, err := m.Parse(raw)
		if err != nil {
			c.Next()
			return
		}
		SetClaims(c, claims)
		c.Next()
	}
}

// Require 要求请求已登录且角色不低于 min。
func Require(m *Manager, min Role) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := TokenFromRequest(c)
		if raw == "" {
			denyUnauthenticated(c)
			return
		}
		claims, err := m.Parse(raw)
		if err != nil {
			denyUnauthenticated(c)
			return
		}
		if !AtLeast(Role(claims.Role), min) {
			denyForbidden(c)
			return
		}
		SetClaims(c, claims)
		c.Next()
	}
}

func denyUnauthenticated(c *gin.Context) {
	if isAPI(c) {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "未登录"})
		return
	}
	next := c.Request.URL.RequestURI()
	c.Redirect(http.StatusFound, "/login?next="+url.QueryEscape(next))
	c.Abort()
}

func denyForbidden(c *gin.Context) {
	if isAPI(c) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "权限不足"})
		return
	}
	c.String(http.StatusForbidden, "403 权限不足")
	c.Abort()
}

func isAPI(c *gin.Context) bool {
	return strings.HasPrefix(c.Request.URL.Path, "/api/")
}
