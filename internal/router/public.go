package router

import (
	"net/http"
	"strconv"

	"github.com/GICS-Coding/armed/internal/auth"
	"github.com/GICS-Coding/armed/internal/httpx"
	"github.com/gin-gonic/gin"
)

func (a *App) registerPublic(r *gin.Engine) {
	r.GET("/", a.home)
	r.GET("/search", a.search)
	r.GET("/photos/:id", a.photoDetail)
	r.GET("/login", a.loginPage)
	r.POST("/login", a.loginSubmit)
	r.POST("/logout", a.logout)

	authed := r.Group("/", auth.Require(a.Auth, auth.RoleRegistered))
	authed.GET("/favorites", a.favorites)
	authed.GET("/upload", a.upload)
}

func (a *App) pageData(c *gin.Context, title, section string) *httpx.PageData {
	return &httpx.PageData{
		Title:   title,
		Section: section,
		User:    auth.ClaimsFrom(c),
	}
}

func (a *App) home(c *gin.Context) {
	a.Renderer.Render(c, "home", http.StatusOK, a.pageData(c, "广场", "home"))
}

func (a *App) search(c *gin.Context) {
	a.Renderer.Render(c, "search", http.StatusOK, a.pageData(c, "搜索", "search"))
}

func (a *App) photoDetail(c *gin.Context) {
	raw := c.Param("id")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		a.notFound(c)
		return
	}
	data := a.pageData(c, "照片详情", "photo")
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
	a.Renderer.Render(c, "favorites", http.StatusOK, a.pageData(c, "我的收藏", "favorites"))
}

func (a *App) upload(c *gin.Context) {
	a.Renderer.Render(c, "upload", http.StatusOK, a.pageData(c, "上传照片", "upload"))
}
