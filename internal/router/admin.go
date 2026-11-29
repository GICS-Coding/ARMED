package router

import (
	"net/http"

	"github.com/GICS-Coding/armed/internal/auth"
	"github.com/gin-gonic/gin"
)

func (a *App) registerAdmin(r *gin.Engine) {
	reviewer := auth.Require(a.Auth, auth.RoleReviewer)
	adminOnly := auth.Require(a.Auth, auth.RoleAdmin)

	r.GET("/admin", reviewer, a.adminDashboard)
	r.GET("/admin/review", reviewer, a.adminReview)
	r.GET("/admin/photos", reviewer, a.adminPhotos)
	r.GET("/admin/items", reviewer, a.adminItems)
	r.GET("/admin/sources", reviewer, a.adminSources)
	r.GET("/admin/users", adminOnly, a.adminUsers)
	r.GET("/admin/ads", adminOnly, a.adminAds)
}

func (a *App) adminDashboard(c *gin.Context) {
	a.Renderer.Render(c, "admin/dashboard", http.StatusOK, a.pageData(c, "概览", "admin/dashboard"))
}

func (a *App) adminReview(c *gin.Context) {
	a.Renderer.Render(c, "admin/review", http.StatusOK, a.pageData(c, "审核队列", "admin/review"))
}

func (a *App) adminPhotos(c *gin.Context) {
	a.Renderer.Render(c, "admin/photos", http.StatusOK, a.pageData(c, "照片库", "admin/photos"))
}

func (a *App) adminItems(c *gin.Context) {
	a.Renderer.Render(c, "admin/items", http.StatusOK, a.pageData(c, "单品库", "admin/items"))
}

func (a *App) adminSources(c *gin.Context) {
	a.Renderer.Render(c, "admin/sources", http.StatusOK, a.pageData(c, "来源卡", "admin/sources"))
}

func (a *App) adminUsers(c *gin.Context) {
	a.Renderer.Render(c, "admin/users", http.StatusOK, a.pageData(c, "用户管理", "admin/users"))
}

func (a *App) adminAds(c *gin.Context) {
	a.Renderer.Render(c, "admin/ads", http.StatusOK, a.pageData(c, "广告管理", "admin/ads"))
}
