package router

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/GICS-Coding/armed/internal/auth"
	"github.com/GICS-Coding/armed/internal/httpx"
	"github.com/GICS-Coding/armed/internal/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func (a *App) registerPublic(r *gin.Engine) {
	r.GET("/", a.home)
	r.GET("/search", a.search)
	r.GET("/plaza", a.plaza)
	r.GET("/photos/:id", a.photoDetail)
	r.GET("/login", a.loginPage)
	r.POST("/login", a.loginSubmit)
	r.POST("/logout", a.logout)

	authed := r.Group("/", auth.Require(a.Auth, auth.RoleRegistered))
	authed.GET("/favorites", a.favorites)
	authed.GET("/upload", a.upload)
	authed.GET("/edit", a.edit)
	authed.GET("/profile", a.profile)
}

func (a *App) pageData(c *gin.Context, title, section string) *httpx.PageData {
	return &httpx.PageData{
		Title:   title,
		Section: section,
		User:    auth.ClaimsFrom(c),
	}
}

func (a *App) home(c *gin.Context) {
	a.Renderer.Render(c, "home", http.StatusOK, a.pageData(c, "", "home"))
}

func (a *App) search(c *gin.Context) {
	query := strings.TrimSpace(c.Query("q"))
	photos, err := a.approvedPhotos(c.Request.Context(), query)
	if err != nil {
		a.renderFailure(c, "搜索不可用", err)
		return
	}
	data := a.pageData(c, "搜索", "search")
	data.Data = map[string]any{"Query": query, "Photos": photos}
	a.Renderer.Render(c, "search", http.StatusOK, data)
}

func (a *App) plaza(c *gin.Context) {
	photos, err := a.approvedPhotos(c.Request.Context(), "")
	if err != nil {
		a.renderFailure(c, "广场不可用", err)
		return
	}
	data := a.pageData(c, "广场", "plaza")
	data.Data = map[string]any{"Photos": photos}
	a.Renderer.Render(c, "plaza", http.StatusOK, data)
}

func (a *App) photoDetail(c *gin.Context) {
	raw := c.Param("id")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		a.notFound(c)
		return
	}
	data := a.pageData(c, "照片", "photo")
	data.Data = map[string]any{"PhotoID": id}
	a.Renderer.Render(c, "photo_detail", http.StatusOK, data)
}

func (a *App) loginPage(c *gin.Context) {
	if raw := auth.TokenFromRequest(c); raw != "" {
		if _, err := a.Auth.Parse(raw); err == nil {
			c.Redirect(http.StatusFound, "/")
			return
		}
	}
	data := a.pageData(c, "登录", "login")
	data.Data = map[string]any{"Next": safeNext(c.Query("next"))}
	a.Renderer.Render(c, "login", http.StatusOK, data)
}

func (a *App) favorites(c *gin.Context) {
	a.Renderer.Render(c, "favorites", http.StatusOK, a.pageData(c, "收藏夹", "favorites"))
}

func (a *App) upload(c *gin.Context) {
	a.Renderer.Render(c, "upload", http.StatusOK, a.pageData(c, "上传", "upload"))
}

func (a *App) edit(c *gin.Context) {
	a.Renderer.Render(c, "edit", http.StatusOK, a.pageData(c, "编辑", "edit"))
}

func (a *App) profile(c *gin.Context) {
	claims := auth.ClaimsFrom(c)
	if claims == nil {
		c.Redirect(http.StatusFound, "/login?next=%2Fprofile")
		return
	}
	userID, err := claims.UserID()
	if err != nil {
		a.clearSessionCookie(c)
		c.Redirect(http.StatusFound, "/login")
		return
	}
	if a.DB == nil {
		a.renderFailure(c, "用户信息不可用", errors.New("数据库未就绪"))
		return
	}

	var user model.User
	if err := a.DB.WithContext(c.Request.Context()).First(&user, userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			a.clearSessionCookie(c)
			c.Redirect(http.StatusFound, "/login")
			return
		}
		a.renderFailure(c, "用户信息不可用", err)
		return
	}
	if !user.IsActive {
		a.clearSessionCookie(c)
		c.Redirect(http.StatusFound, "/login")
		return
	}

	data := a.pageData(c, "用户信息", "profile")
	data.Data = map[string]any{
		"Email":       user.Email,
		"DisplayName": user.DisplayName,
		"Role":        user.Role,
	}
	a.Renderer.Render(c, "profile", http.StatusOK, data)
}

func (a *App) renderFailure(c *gin.Context, title string, err error) {
	a.Log.Error(title, "err", err)
	a.Renderer.Render(c, "error", http.StatusInternalServerError, &httpx.PageData{
		Title: title,
		Error: "服务暂不可用",
		User:  auth.ClaimsFrom(c),
	})
}
