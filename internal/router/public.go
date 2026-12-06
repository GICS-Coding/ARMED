package router

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/GICS-Coding/armed/internal/auth"
	"github.com/GICS-Coding/armed/internal/httpx"
	"github.com/GICS-Coding/armed/internal/imageproc"
	"github.com/GICS-Coding/armed/internal/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func (a *App) registerPublic(r *gin.Engine) {
	r.GET("/", a.home)
	r.GET("/search", a.search)
	r.GET("/plaza", a.plaza)
	r.GET("/collections", a.collectionsPage)
	r.GET("/collections/:id", a.collectionDetail)
	r.GET("/photos/:id", a.photoDetail)
	r.GET("/photos/:id/download", a.photoDownload)
	r.GET("/photos/:id/export", a.photoExport)
	r.GET("/photos/:id/boxes.json", a.photoBoxesJSON)
	r.GET("/login", a.loginPage)
	r.POST("/login", a.loginSubmit)
	r.POST("/logout", a.logout)

	authed := r.Group("/", auth.Require(a.Auth, auth.RoleRegistered))
	authed.GET("/favorites", a.favorites)
	authed.POST("/favorites", a.favoriteToggle)
	authed.GET("/upload", a.upload)
	authed.POST("/upload", a.uploadSubmit)
	authed.GET("/edit", a.editHome)
	authed.GET("/edit/:id", a.editPhoto)
	authed.POST("/edit/:id", a.editPhotoSubmit)
	authed.POST("/edit/:id/boxes", a.editBoxSave)
	authed.POST("/photos/:id/report", a.reportSubmit)
	authed.GET("/profile", a.profile)
}

func (a *App) pageData(c *gin.Context, title, section string) *httpx.PageData {
	return &httpx.PageData{
		Title:   title,
		Section: section,
		User:    auth.ClaimsFrom(c),
	}
}

func currentUser(c *gin.Context) *model.User {
	claims := auth.ClaimsFrom(c)
	if claims == nil {
		return nil
	}
	userID, err := claims.UserID()
	if err != nil {
		return nil
	}
	return &model.User{ID: userID, Role: claims.Role}
}

func (a *App) home(c *gin.Context) {
	a.Renderer.Render(c, "home", http.StatusOK, a.pageData(c, "", "home"))
}

func (a *App) search(c *gin.Context) {
	filter := parsePhotoFilter(c.Query)
	photos, err := a.findPhotos(c.Request.Context(), filter)
	if err != nil {
		a.renderFailure(c, "搜索不可用", err)
		return
	}
	data := a.pageData(c, "搜索", "search")
	data.Data = map[string]any{
		"Filter": filter,
		"Photos": a.toPhotoCards(photos),
	}
	a.Renderer.Render(c, "search", http.StatusOK, data)
}

func (a *App) plaza(c *gin.Context) {
	ctx := c.Request.Context()
	photos, err := a.findPhotos(ctx, PhotoFilter{})
	if err != nil {
		a.renderFailure(c, "广场不可用", err)
		return
	}
	ads, err := a.activeAds(ctx, "plaza")
	if err != nil {
		a.renderFailure(c, "广场不可用", err)
		return
	}
	featured, err := a.featuredPhotos(ctx)
	if err != nil {
		a.renderFailure(c, "广场不可用", err)
		return
	}
	hot, err := a.hotResearchPhotos(ctx)
	if err != nil {
		a.renderFailure(c, "广场不可用", err)
		return
	}
	collections, err := a.collectionCards(ctx, 6)
	if err != nil {
		a.renderFailure(c, "广场不可用", err)
		return
	}
	data := a.pageData(c, "广场", "plaza")
	data.Data = map[string]any{
		"Photos": a.toPhotoCards(photos), "Ads": ads,
		"Featured": featured, "Hot": hot, "Collections": collections,
	}
	a.Renderer.Render(c, "plaza", http.StatusOK, data)
}

// photoDetailData 是照片详情页的根数据。
type photoDetailData struct {
	View    *PhotoView
	PhotoID int64
}

func (a *App) photoDetail(c *gin.Context) {
	id, ok := parseID(c.Param("id"))
	if !ok {
		a.notFound(c)
		return
	}
	if a.DB == nil {
		data := a.pageData(c, "照片", "photo")
		data.Data = map[string]any{"PhotoID": id}
		a.Renderer.Render(c, "photo_detail", http.StatusOK, data)
		return
	}
	view, err := a.loadAccessiblePhoto(c, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			a.notFound(c)
			return
		}
		a.renderFailure(c, "照片不可用", err)
		return
	}
	data := a.pageData(c, view.Photo.Title, "photo")
	switch c.Query("saved") {
	case "1":
		data.Notice = "已加入收藏"
	case "removed":
		data.Notice = "已移出收藏"
	case "report":
		data.Notice = "举报已提交，等待处理"
	case "report_error":
		data.Error = "举报内容过长，请精简后重试"
	}
	data.Data = map[string]any{"View": view, "PhotoID": id}
	a.Renderer.Render(c, "photo_detail", http.StatusOK, data)
}

func (a *App) loadAccessiblePhoto(c *gin.Context, id int64) (*PhotoView, error) {
	user := currentUser(c)
	view, err := a.loadPhotoView(c.Request.Context(), id, user)
	if err != nil {
		return nil, err
	}
	owner := view.Photo.UploaderID != nil && user != nil && *view.Photo.UploaderID == user.ID
	if view.Photo.ReviewStatus != "approved" && !owner && !isReviewer(auth.ClaimsFrom(c)) {
		return nil, gorm.ErrRecordNotFound
	}
	return view, nil
}

func (a *App) photoDownload(c *gin.Context) {
	id, ok := parseID(c.Param("id"))
	if !ok {
		a.notFound(c)
		return
	}
	view, err := a.loadAccessiblePhoto(c, id)
	if err != nil {
		a.notFound(c)
		return
	}
	if a.Media == nil {
		a.renderFailure(c, "下载不可用", errors.New("媒体存储未就绪"))
		return
	}
	f, err := a.Media.Open(c.Request.Context(), view.Photo.OriginalPath)
	if err != nil {
		a.renderFailure(c, "下载失败", err)
		return
	}
	defer f.Close()
	var raw bytes.Buffer
	if _, err := raw.ReadFrom(f); err != nil {
		a.renderFailure(c, "下载失败", err)
		return
	}
	out, err := imageproc.Watermark(raw.Bytes(), "ARMED ARCHIVE")
	if err != nil {
		a.renderFailure(c, "生成水印失败", err)
		return
	}
	a.recordDownload(c, view.Photo.ID, "watermark")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"armed-%d.jpg\"", view.Photo.ID))
	c.Data(http.StatusOK, "image/jpeg", out)
}

func (a *App) photoExport(c *gin.Context) {
	id, ok := parseID(c.Param("id"))
	if !ok {
		a.notFound(c)
		return
	}
	view, err := a.loadAccessiblePhoto(c, id)
	if err != nil {
		a.notFound(c)
		return
	}
	if a.Media == nil {
		a.renderFailure(c, "导出不可用", errors.New("媒体存储未就绪"))
		return
	}
	f, err := a.Media.Open(c.Request.Context(), view.Photo.OriginalPath)
	if err != nil {
		a.renderFailure(c, "导出失败", err)
		return
	}
	defer f.Close()
	var raw bytes.Buffer
	if _, err := raw.ReadFrom(f); err != nil {
		a.renderFailure(c, "导出失败", err)
		return
	}
	boxes := make([]imageproc.ExportBox, 0, len(view.Boxes))
	for i, b := range view.Boxes {
		boxes = append(boxes, imageproc.ExportBox{
			X: b.X, Y: b.Y, W: b.W, H: b.H,
			Label:   fmt.Sprintf("#%d", i+1),
			Pending: b.Status == "pending_research",
		})
	}
	out, err := imageproc.RenderBoxes(raw.Bytes(), boxes)
	if err != nil {
		a.renderFailure(c, "导出失败", err)
		return
	}
	a.recordDownload(c, view.Photo.ID, "boxes")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"armed-%d-boxes.jpg\"", view.Photo.ID))
	c.Data(http.StatusOK, "image/jpeg", out)
}

type boxJSON struct {
	ID       int64   `json:"id"`
	ItemID   int64   `json:"item_id"`
	ItemName string  `json:"item_name"`
	Category string  `json:"category"`
	Model    string  `json:"model"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	W        float64 `json:"w"`
	H        float64 `json:"h"`
	Note     string  `json:"note"`
	Status   string  `json:"status"`
}

func (a *App) photoBoxesJSON(c *gin.Context) {
	id, ok := parseID(c.Param("id"))
	if !ok {
		a.notFound(c)
		return
	}
	view, err := a.loadAccessiblePhoto(c, id)
	if err != nil {
		a.notFound(c)
		return
	}
	out := make([]boxJSON, 0, len(view.Boxes))
	for _, b := range view.Boxes {
		out = append(out, boxJSON{
			ID: b.ID, ItemID: b.ItemID, ItemName: b.ItemName,
			Category: b.ItemCategory, Model: b.ItemModel,
			X: b.X, Y: b.Y, W: b.W, H: b.H,
			Note: b.Note, Status: b.Status,
		})
	}
	c.JSON(http.StatusOK, gin.H{
		"photo": gin.H{
			"id": view.Photo.ID, "title": view.Photo.Title,
			"width": view.Photo.OriginalWidth, "height": view.Photo.OriginalHeight,
		},
		"boxes": out,
	})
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

func (a *App) upload(c *gin.Context) {
	data := a.pageData(c, "上传", "upload")
	data.Data = map[string]any{"Form": UploadForm{TrustLevel: "unknown", SourceType: "original"}}
	a.Renderer.Render(c, "upload", http.StatusOK, data)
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

	var photoCount int64
	_ = a.DB.WithContext(c.Request.Context()).Model(&model.Photo{}).Where("uploader_id = ?", user.ID).Count(&photoCount).Error
	var favCount int64
	_ = a.DB.WithContext(c.Request.Context()).Model(&model.Favorite{}).Where("user_id = ?", user.ID).Count(&favCount).Error

	data := a.pageData(c, "用户信息", "profile")
	data.Data = map[string]any{
		"Email":       user.Email,
		"DisplayName": user.DisplayName,
		"Role":        user.Role,
		"CreatedAt":   user.CreatedAt,
		"PhotoCount":  photoCount,
		"FavCount":    favCount,
	}
	a.Renderer.Render(c, "profile", http.StatusOK, data)
}

func (a *App) reportSubmit(c *gin.Context) {
	id, ok := parseID(c.Param("id"))
	if !ok || a.DB == nil {
		a.notFound(c)
		return
	}
	user := currentUser(c)
	if user == nil {
		c.Redirect(http.StatusFound, "/login")
		return
	}
	view, err := a.loadAccessiblePhoto(c, id)
	if err != nil {
		a.notFound(c)
		return
	}
	reason := strings.TrimSpace(c.PostForm("reason"))
	detail := strings.TrimSpace(c.PostForm("detail"))
	if reason == "" {
		reason = "其他"
	}
	if len([]rune(reason)) > 100 || len([]rune(detail)) > 1000 {
		redirectWithSeparator(c, fmt.Sprintf("/photos/%d", view.Photo.ID), "report_error=1")
		return
	}
	report := model.Report{
		TargetType: "photo", TargetID: view.Photo.ID,
		Reason: reason, Detail: detail, ReporterID: &user.ID,
	}
	if err := a.DB.WithContext(c.Request.Context()).Create(&report).Error; err != nil {
		a.renderFailure(c, "提交举报失败", err)
		return
	}
	redirectWithSeparator(c, fmt.Sprintf("/photos/%d", view.Photo.ID), "report=1")
}

func (a *App) renderFailure(c *gin.Context, title string, err error) {
	a.Log.Error(title, "err", err)
	a.Renderer.Render(c, "error", http.StatusInternalServerError, &httpx.PageData{
		Title: title,
		Error: "服务暂不可用",
		User:  auth.ClaimsFrom(c),
	})
}

func parseID(raw string) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

// recordDownload 记录下载行为；表不存在时忽略，避免影响下载。
func (a *App) recordDownload(c *gin.Context, photoID int64, kind string) {
	if a.DB == nil {
		return
	}
	userID := int64(0)
	if user := currentUser(c); user != nil {
		userID = user.ID
	}
	a.DB.Exec(
		"INSERT INTO download_logs (photo_id, user_id, kind, ip) VALUES (?, NULLIF(?, 0), ?, ?)",
		photoID, userID, kind, c.ClientIP(),
	)
}
