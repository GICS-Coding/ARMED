package router

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/GICS-Coding/armed/internal/auth"
	"github.com/GICS-Coding/armed/internal/httpx"
	"github.com/GICS-Coding/armed/internal/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var errInvalidCredentials = errors.New("邮箱或密码错误")

// authenticate 校验邮箱与密码，返回有效用户。
func (a *App) authenticate(ctx context.Context, email, password string) (*model.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || password == "" {
		return nil, errInvalidCredentials
	}
	if a.DB == nil {
		return nil, errors.New("数据库未就绪")
	}
	var user model.User
	err := a.DB.WithContext(ctx).Where("lower(email) = ?", email).First(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errInvalidCredentials
		}
		return nil, fmt.Errorf("查询用户失败：%w", err)
	}
	if !user.IsActive || !auth.CheckPassword(user.PasswordHash, password) {
		return nil, errInvalidCredentials
	}
	return &user, nil
}

func (a *App) loginSubmit(c *gin.Context) {
	next := safeNext(c.PostForm("next"))
	user, err := a.authenticate(c.Request.Context(), c.PostForm("email"), c.PostForm("password"))
	if err != nil {
		status := http.StatusUnauthorized
		message := "邮箱或密码错误"
		if !errors.Is(err, errInvalidCredentials) {
			a.Log.Error("登录失败", "err", err)
			status = http.StatusInternalServerError
			message = "登录失败，请稍后重试"
		}
		a.Renderer.Render(c, "login", status, &httpx.PageData{
			Title:   "登录",
			Section: "login",
			Error:   message,
			Data:    map[string]any{"Next": next},
		})
		return
	}

	token, expires, err := a.Auth.Issue(user.ID, auth.Role(user.Role))
	if err != nil {
		a.Log.Error("签发登录凭证失败", "err", err)
		a.Renderer.Render(c, "login", http.StatusInternalServerError, &httpx.PageData{
			Title:   "登录",
			Section: "login",
			Error:   "登录失败，请稍后重试",
			Data:    map[string]any{"Next": next},
		})
		return
	}
	a.setSessionCookie(c, token, expires)
	c.Redirect(http.StatusFound, next)
}

func (a *App) logout(c *gin.Context) {
	a.clearSessionCookie(c)
	c.Redirect(http.StatusFound, "/")
}

func (a *App) setSessionCookie(c *gin.Context, token string, expires time.Time) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     auth.SessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   a.Config.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		Expires:  expires,
		MaxAge:   int(a.Auth.TTL().Seconds()),
	})
}

func (a *App) clearSessionCookie(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     auth.SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   a.Config.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(1, 0),
	})
}

// safeNext 只允许站内相对路径，避免开放重定向。
func safeNext(next string) string {
	next = strings.TrimSpace(next)
	if next == "" || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.ContainsAny(next, "\\\r\n") {
		return "/"
	}
	return next
}
