package router

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/GICS-Coding/armed/internal/auth"
	"github.com/GICS-Coding/armed/internal/buildinfo"
	"github.com/GICS-Coding/armed/internal/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type healthResponse struct {
	Status           string `json:"status"`
	Version          string `json:"version"`
	DB               string `json:"db"`
	MigrationVersion uint   `json:"migration_version"`
	MigrationDirty   bool   `json:"migration_dirty"`
}

func (a *App) registerAPI(r *gin.Engine) {
	r.GET("/healthz", a.health)

	v1 := r.Group("/api/v1")
	v1.POST("/auth/login", a.apiLogin)
	v1.POST("/auth/logout", a.apiLogout)

	authed := v1.Group("", auth.Require(a.Auth, auth.RoleRegistered))
	authed.GET("/auth/me", a.apiMe)
}

func (a *App) health(c *gin.Context) {
	resp := healthResponse{
		Status:  "ok",
		Version: buildinfo.Version,
		DB:      "ok",
	}
	status := http.StatusOK

	if a.DB == nil {
		resp.Status = "degraded"
		resp.DB = "unavailable"
		status = http.StatusServiceUnavailable
	} else {
		sqlDB, err := a.DB.DB()
		if err != nil {
			resp.Status = "degraded"
			resp.DB = "unavailable"
			status = http.StatusServiceUnavailable
		} else {
			pingCtx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
			defer cancel()
			if err := sqlDB.PingContext(pingCtx); err != nil {
				resp.Status = "degraded"
				resp.DB = "unavailable"
				status = http.StatusServiceUnavailable
			}
		}
		if status == http.StatusOK {
			var version int64
			var dirty bool
			row := a.DB.Raw("SELECT version, dirty FROM schema_migrations LIMIT 1").Row()
			if err := row.Scan(&version, &dirty); err == nil {
				if version > 0 {
					resp.MigrationVersion = uint(version)
				}
				resp.MigrationDirty = dirty
			}
		}
	}
	c.JSON(status, resp)
}

func (a *App) apiLogin(c *gin.Context) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if strings.Contains(c.GetHeader("Content-Type"), "application/json") {
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式错误"})
			return
		}
	} else {
		req.Email = c.PostForm("email")
		req.Password = c.PostForm("password")
	}

	user, err := a.authenticate(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		if errors.Is(err, errInvalidCredentials) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "邮箱或密码错误"})
			return
		}
		a.Log.Error("API 登录失败", "err", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "登录失败，请稍后重试"})
		return
	}

	token, expires, err := a.Auth.Issue(user.ID, auth.Role(user.Role))
	if err != nil {
		a.Log.Error("API 签发登录凭证失败", "err", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "登录失败，请稍后重试"})
		return
	}
	a.setSessionCookie(c, token, expires)
	c.JSON(http.StatusOK, gin.H{
		"user": gin.H{
			"id":           user.ID,
			"email":        user.Email,
			"display_name": user.DisplayName,
			"role":         user.Role,
			"role_label":   auth.Role(user.Role).Label(),
		},
	})
}

func (a *App) apiLogout(c *gin.Context) {
	a.clearSessionCookie(c)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (a *App) apiMe(c *gin.Context) {
	claims := auth.ClaimsFrom(c)
	if claims == nil || a.DB == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "未登录"})
		return
	}
	userID, err := claims.UserID()
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "未登录"})
		return
	}
	var user model.User
	if err := a.DB.WithContext(c.Request.Context()).First(&user, userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "未登录"})
			return
		}
		a.Log.Error("查询当前用户失败", "err", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "服务器内部错误"})
		return
	}
	if !user.IsActive {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "账号已停用"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"id":           user.ID,
		"email":        user.Email,
		"display_name": user.DisplayName,
		"role":         user.Role,
		"role_label":   auth.Role(user.Role).Label(),
	})
}
