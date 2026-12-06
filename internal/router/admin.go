package router

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/GICS-Coding/armed/internal/auth"
	"github.com/GICS-Coding/armed/internal/httpx"
	"github.com/GICS-Coding/armed/internal/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (a *App) registerAdmin(r *gin.Engine) {
	reviewer := auth.Require(a.Auth, auth.RoleReviewer)
	adminOnly := auth.Require(a.Auth, auth.RoleAdmin)

	r.GET("/admin", reviewer, a.adminDashboard)
	r.GET("/admin/review", reviewer, a.adminReview)
	r.POST("/admin/photos/:id/review", reviewer, a.reviewPhotoSubmit)
	r.GET("/admin/photos", reviewer, a.adminPhotos)
	r.GET("/admin/items", reviewer, a.adminItems)
	r.GET("/admin/items/new", reviewer, a.adminItemNew)
	r.GET("/admin/items/:id/edit", reviewer, a.adminItemEdit)
	r.POST("/admin/items", reviewer, a.adminItemCreate)
	r.POST("/admin/items/:id", reviewer, a.adminItemUpdate)
	r.GET("/admin/sources", reviewer, a.adminSources)
	r.POST("/admin/sources", reviewer, a.adminSourceCreate)
	r.GET("/admin/revisions", reviewer, a.adminRevisions)
	r.POST("/admin/revisions/:id/review", reviewer, a.reviewRevisionSubmit)
	r.GET("/admin/reports", reviewer, a.adminReports)
	r.POST("/admin/reports/:id/status", reviewer, a.reportStatusSubmit)
	r.GET("/admin/downloads", reviewer, a.adminDownloads)
	r.GET("/admin/collections", reviewer, a.adminCollections)
	r.POST("/admin/collections", reviewer, a.adminCollectionCreate)
	r.GET("/admin/collections/:id", reviewer, a.adminCollectionEdit)
	r.POST("/admin/collections/:id", reviewer, a.adminCollectionUpdate)
	r.POST("/admin/collections/:id/photos", reviewer, a.adminCollectionPhotoAdd)
	r.POST("/admin/collections/:id/photos/remove", reviewer, a.adminCollectionPhotoRemove)
	r.POST("/admin/collections/:id/delete", reviewer, a.adminCollectionDelete)
	r.POST("/admin/photos/:id/feature", reviewer, a.adminPhotoFeature)
	r.GET("/admin/users", adminOnly, a.adminUsers)
	r.POST("/admin/users", adminOnly, a.adminUserCreate)
	r.POST("/admin/users/:id", adminOnly, a.adminUserUpdate)
	r.GET("/admin/ads", adminOnly, a.adminAds)
	r.POST("/admin/ads", adminOnly, a.adminAdCreate)
	r.POST("/admin/ads/:id/status", adminOnly, a.adminAdStatus)
}

func (a *App) adminData(c *gin.Context, title, section string) *httpx.PageData {
	d := a.pageData(c, title, section)
	d.Error = truncateRunes(c.Query("error"), 200)
	d.Notice = truncateRunes(c.Query("notice"), 200)
	return d
}

// adminRedirect 带提示跳转。
func adminRedirect(c *gin.Context, target, key, message string) {
	if message != "" {
		sep := "?"
		if strings.Contains(target, "?") {
			sep = "&"
		}
		target += sep + key + "=" + url.QueryEscape(truncateRunes(message, 200))
	}
	c.Redirect(http.StatusFound, target)
}

type adminPhotoRow struct {
	ID            int64
	Title         string
	ReviewStatus  string
	SourceTitle   string
	UploaderEmail string
	Country       string
	ServiceBranch string
	Era           string
	TrustLevel    string
	Featured      bool
	ThumbURL      string
	ThumbPath     string
	MediumPath    string
	BoxCount      int64
	CreatedAt     time.Time
	PublishedAt   *time.Time
}

func (a *App) adminPhotoRows(c *gin.Context, status string, limit int) ([]adminPhotoRow, error) {
	if a.DB == nil {
		return nil, nil
	}
	q := a.DB.WithContext(c.Request.Context()).
		Table("photos").
		Select(`photos.id, photos.title, photos.review_status, s.title AS source_title,
			coalesce(u.email, '') AS uploader_email, photos.country, photos.service_branch,
			photos.era, photos.trust_level, photos.featured, photos.thumb_path, photos.medium_path,
			photos.created_at, photos.published_at,
			(SELECT count(*) FROM photo_item_boxes b WHERE b.photo_id = photos.id) AS box_count`).
		Joins("JOIN sources s ON s.id = photos.source_id").
		Joins("LEFT JOIN users u ON u.id = photos.uploader_id")
	if status != "" {
		q = q.Where("photos.review_status = ?", status)
	}
	var rows []adminPhotoRow
	if err := q.Order("photos.created_at DESC, photos.id DESC").Limit(limit).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if a.Media != nil {
		for i := range rows {
			rows[i].ThumbURL = a.Media.PublicURL(rows[i].ThumbPath)
			if rows[i].ThumbURL == "" {
				rows[i].ThumbURL = a.Media.PublicURL(rows[i].MediumPath)
			}
		}
	}
	return rows, nil
}

type dashboardView struct {
	TotalPhotos      int64
	PendingPhotos    int64
	TotalItems       int64
	TotalSources     int64
	TotalUsers       int64
	PendingRevisions int64
	PendingReports   int64
	Recent           []adminPhotoRow
}

func (a *App) adminDashboard(c *gin.Context) {
	view := dashboardView{}
	if a.DB != nil {
		ctx := c.Request.Context()
		a.DB.WithContext(ctx).Model(&model.Photo{}).Count(&view.TotalPhotos)
		a.DB.WithContext(ctx).Model(&model.Photo{}).Where("review_status = ?", "pending").Count(&view.PendingPhotos)
		a.DB.WithContext(ctx).Model(&model.Item{}).Count(&view.TotalItems)
		a.DB.WithContext(ctx).Model(&model.Source{}).Count(&view.TotalSources)
		a.DB.WithContext(ctx).Model(&model.User{}).Count(&view.TotalUsers)
		a.DB.WithContext(ctx).Model(&model.Revision{}).Where("review_status = ?", "pending").Count(&view.PendingRevisions)
		a.DB.WithContext(ctx).Model(&model.Report{}).Where("status = ?", "pending").Count(&view.PendingReports)
		view.Recent, _ = a.adminPhotoRows(c, "", 6)
	}
	data := a.adminData(c, "概览", "admin/dashboard")
	data.Data = map[string]any{"View": view}
	a.Renderer.Render(c, "admin/dashboard", http.StatusOK, data)
}

func (a *App) adminReview(c *gin.Context) {
	rows, err := a.adminPhotoRows(c, "pending", 100)
	if err != nil {
		a.renderFailure(c, "审核队列不可用", err)
		return
	}
	data := a.adminData(c, "审核队列", "admin/review")
	data.Data = map[string]any{"Rows": rows}
	a.Renderer.Render(c, "admin/review", http.StatusOK, data)
}

func (a *App) adminPhotos(c *gin.Context) {
	status := strings.TrimSpace(c.Query("status"))
	switch status {
	case "pending", "approved", "rejected":
	default:
		status = ""
	}
	rows, err := a.adminPhotoRows(c, status, 200)
	if err != nil {
		a.renderFailure(c, "照片库不可用", err)
		return
	}
	data := a.adminData(c, "照片库", "admin/photos")
	data.Data = map[string]any{"Rows": rows, "Status": status}
	a.Renderer.Render(c, "admin/photos", http.StatusOK, data)
}

func (a *App) reviewPhotoSubmit(c *gin.Context) {
	id, ok := parseID(c.Param("id"))
	if !ok {
		a.notFound(c)
		return
	}
	if a.DB == nil {
		a.renderFailure(c, "审核不可用", errors.New("数据库未就绪"))
		return
	}
	target := safeNext(c.PostForm("next"))
	if target == "/" {
		target = "/admin/review"
	}
	claims := auth.ClaimsFrom(c)
	reviewerID, err := claims.UserID()
	if err != nil {
		c.Redirect(http.StatusFound, "/login")
		return
	}
	var photo model.Photo
	if err := a.DB.WithContext(c.Request.Context()).First(&photo, id).Error; err != nil {
		a.notFound(c)
		return
	}
	action := strings.TrimSpace(c.PostForm("action"))
	if action != "approve" && action != "reject" {
		adminRedirect(c, target, "error", "审核操作无效")
		return
	}
	if photo.UploaderID != nil && *photo.UploaderID == reviewerID && claims.Role != "admin" {
		adminRedirect(c, target, "error", "不能审核自己上传的照片")
		return
	}
	updates := map[string]any{}
	if action == "approve" {
		now := time.Now()
		updates["review_status"] = "approved"
		updates["published_at"] = &now
	} else {
		updates["review_status"] = "rejected"
		updates["published_at"] = nil
	}
	if err := a.DB.WithContext(c.Request.Context()).Model(&photo).Updates(updates).Error; err != nil {
		a.renderFailure(c, "审核失败", err)
		return
	}
	adminRedirect(c, target, "notice", "审核已提交")
}

func validItemForm(c *gin.Context) (model.Item, error) {
	var item model.Item
	item.Name = strings.TrimSpace(c.PostForm("name"))
	item.Category = strings.TrimSpace(c.PostForm("category"))
	item.ModelName = strings.TrimSpace(c.PostForm("model"))
	item.Manufacturer = strings.TrimSpace(c.PostForm("manufacturer"))
	item.Purchaser = strings.TrimSpace(c.PostForm("purchaser"))
	item.Country = strings.TrimSpace(c.PostForm("country"))
	item.Era = strings.TrimSpace(c.PostForm("era"))
	item.IssueType = strings.TrimSpace(c.PostForm("issue_type"))
	item.Authenticity = defaultString(strings.TrimSpace(c.PostForm("authenticity")), "unknown")
	item.ResearchStatus = defaultString(strings.TrimSpace(c.PostForm("research_status")), "pending")
	item.Metadata = json.RawMessage("{}")
	if item.Name == "" {
		return item, errors.New("单品名称不能为空")
	}
	if item.Category == "" {
		return item, errors.New("单品类别不能为空")
	}
	if item.IssueType != "issue" && item.IssueType != "commercial" {
		return item, errors.New("公发/商业属性无效")
	}
	if !validAuthenticity[item.Authenticity] {
		return item, errors.New("真伪属性无效")
	}
	if item.ResearchStatus != "pending" && item.ResearchStatus != "confirmed" {
		return item, errors.New("考据状态无效")
	}
	if len([]rune(item.Name)) > maxTitleLen || len([]rune(item.Category)) > maxShortLen {
		return item, errors.New("单品名称或类别过长")
	}
	return item, nil
}

var validAuthenticity = map[string]bool{
	"genuine": true, "commercial_version": true, "replica": true, "prop": true, "unknown": true,
}

func (a *App) adminItems(c *gin.Context) {
	var items []model.Item
	if a.DB != nil {
		if err := a.DB.WithContext(c.Request.Context()).Order("id DESC").Limit(300).Find(&items).Error; err != nil {
			a.renderFailure(c, "单品库不可用", err)
			return
		}
	}
	data := a.adminData(c, "单品库", "admin/items")
	data.Data = map[string]any{"Items": items}
	a.Renderer.Render(c, "admin/items", http.StatusOK, data)
}

func (a *App) adminItemNew(c *gin.Context) {
	data := a.adminData(c, "新增单品", "admin/items")
	data.Data = map[string]any{"Item": model.Item{IssueType: "issue", Authenticity: "unknown", ResearchStatus: "pending"}, "IsNew": true}
	a.Renderer.Render(c, "admin/item_form", http.StatusOK, data)
}

func (a *App) adminItemEdit(c *gin.Context) {
	id, ok := parseID(c.Param("id"))
	if !ok || a.DB == nil {
		a.notFound(c)
		return
	}
	var item model.Item
	if err := a.DB.WithContext(c.Request.Context()).First(&item, id).Error; err != nil {
		a.notFound(c)
		return
	}
	data := a.adminData(c, "编辑单品", "admin/items")
	data.Data = map[string]any{"Item": item, "IsNew": false}
	a.Renderer.Render(c, "admin/item_form", http.StatusOK, data)
}

func (a *App) adminItemCreate(c *gin.Context) {
	item, err := validItemForm(c)
	if err != nil {
		adminRedirect(c, "/admin/items/new", "error", err.Error())
		return
	}
	if a.DB == nil {
		a.renderFailure(c, "单品库不可用", errors.New("数据库未就绪"))
		return
	}
	if u := currentUser(c); u != nil {
		item.CreatedBy = &u.ID
	}
	if err := a.DB.WithContext(c.Request.Context()).Omit("Metadata").Create(&item).Error; err != nil {
		adminRedirect(c, "/admin/items/new", "error", "保存单品失败")
		return
	}
	adminRedirect(c, "/admin/items", "notice", "单品已创建")
}

func (a *App) adminItemUpdate(c *gin.Context) {
	id, ok := parseID(c.Param("id"))
	if !ok || a.DB == nil {
		a.notFound(c)
		return
	}
	var item model.Item
	if err := a.DB.WithContext(c.Request.Context()).First(&item, id).Error; err != nil {
		a.notFound(c)
		return
	}
	form, err := validItemForm(c)
	if err != nil {
		adminRedirect(c, fmt.Sprintf("/admin/items/%d/edit", id), "error", err.Error())
		return
	}
	if err := a.DB.WithContext(c.Request.Context()).Model(&item).Updates(map[string]any{
		"name": form.Name, "category": form.Category, "model": form.ModelName,
		"manufacturer": form.Manufacturer, "purchaser": form.Purchaser,
		"country": form.Country, "era": form.Era, "issue_type": form.IssueType,
		"authenticity": form.Authenticity, "research_status": form.ResearchStatus,
	}).Error; err != nil {
		adminRedirect(c, fmt.Sprintf("/admin/items/%d/edit", id), "error", "保存单品失败")
		return
	}
	adminRedirect(c, "/admin/items", "notice", "单品已更新")
}

func (a *App) adminSources(c *gin.Context) {
	var sources []model.Source
	if a.DB != nil {
		if err := a.DB.WithContext(c.Request.Context()).Order("id DESC").Limit(300).Find(&sources).Error; err != nil {
			a.renderFailure(c, "来源卡不可用", err)
			return
		}
	}
	data := a.adminData(c, "来源卡", "admin/sources")
	data.Data = map[string]any{"Sources": sources}
	a.Renderer.Render(c, "admin/sources", http.StatusOK, data)
}

func (a *App) adminSourceCreate(c *gin.Context) {
	if a.DB == nil {
		a.renderFailure(c, "来源卡不可用", errors.New("数据库未就绪"))
		return
	}
	sourceType := strings.TrimSpace(c.PostForm("source_type"))
	title := strings.TrimSpace(c.PostForm("title"))
	link := strings.TrimSpace(c.PostForm("url"))
	statement := strings.TrimSpace(c.PostForm("statement"))
	if !validSourceType[sourceType] {
		adminRedirect(c, "/admin/sources", "error", "来源类型无效")
		return
	}
	if title == "" {
		adminRedirect(c, "/admin/sources", "error", "来源标题不能为空")
		return
	}
	if link != "" {
		u, err := url.Parse(link)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			adminRedirect(c, "/admin/sources", "error", "来源链接必须是 http/https 地址")
			return
		}
	}
	source := model.Source{SourceType: sourceType, Title: title, URL: link, Statement: statement}
	if u := currentUser(c); u != nil {
		source.CreatedBy = &u.ID
	}
	if err := a.DB.WithContext(c.Request.Context()).Create(&source).Error; err != nil {
		adminRedirect(c, "/admin/sources", "error", "保存来源卡失败")
		return
	}
	adminRedirect(c, "/admin/sources", "notice", "来源卡已创建")
}

type revisionRow struct {
	ID          int64
	ObjectType  string
	ObjectID    int64
	Field       string
	OldValue    []byte
	NewValue    []byte
	Status      string
	Submitter   string
	SubmittedBy *int64
	CreatedAt   time.Time
	OldText     string
	NewText     string
}

func prettyRevisionValue(raw []byte) string {
	if len(raw) == 0 {
		return "—"
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return string(raw)
	}
	if s, ok := v.(string); ok {
		return s
	}
	buf, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return string(raw)
	}
	return string(buf)
}

func (a *App) adminRevisions(c *gin.Context) {
	rows := []revisionRow{}
	if a.DB != nil {
		if err := a.DB.WithContext(c.Request.Context()).Table("revisions r").
			Select("r.id, r.object_type, r.object_id, r.field, r.old_value, r.new_value, r.review_status AS status, r.submitted_by, r.created_at, coalesce(u.email, '') AS submitter").
			Joins("LEFT JOIN users u ON u.id = r.submitted_by").
			Where("r.review_status = ?", "pending").
			Order("r.created_at ASC").Limit(200).Scan(&rows).Error; err != nil {
			a.renderFailure(c, "修订队列不可用", err)
			return
		}
		for i := range rows {
			rows[i].OldText = prettyRevisionValue(rows[i].OldValue)
			rows[i].NewText = prettyRevisionValue(rows[i].NewValue)
		}
	}
	data := a.adminData(c, "修订队列", "admin/revisions")
	data.Data = map[string]any{"Rows": rows}
	a.Renderer.Render(c, "admin/revisions", http.StatusOK, data)
}

func (a *App) reviewRevisionSubmit(c *gin.Context) {
	id, ok := parseID(c.Param("id"))
	if !ok || a.DB == nil {
		a.notFound(c)
		return
	}
	claims := auth.ClaimsFrom(c)
	reviewerID, err := claims.UserID()
	if err != nil {
		c.Redirect(http.StatusFound, "/login")
		return
	}
	var rev model.Revision
	if err := a.DB.WithContext(c.Request.Context()).First(&rev, id).Error; err != nil {
		a.notFound(c)
		return
	}
	if rev.ReviewStatus != "pending" {
		adminRedirect(c, "/admin/revisions", "error", "该修订已处理")
		return
	}
	if rev.SubmittedBy != nil && *rev.SubmittedBy == reviewerID && claims.Role != "admin" {
		adminRedirect(c, "/admin/revisions", "error", "不能审核自己提交的修订")
		return
	}
	action := strings.TrimSpace(c.PostForm("action"))
	if action != "approve" && action != "reject" {
		adminRedirect(c, "/admin/revisions", "error", "操作无效")
		return
	}
	ctx := c.Request.Context()
	err = a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if action == "approve" {
			if err := a.applyRevision(ctx, tx, &rev); err != nil {
				return err
			}
			return markRevisionReviewed(tx, &rev, "approved", reviewerID)
		}
		return markRevisionReviewed(tx, &rev, "rejected", reviewerID)
	})
	if err != nil {
		a.Log.Error("处理修订失败", "err", err)
		adminRedirect(c, "/admin/revisions", "error", "处理修订失败："+err.Error())
		return
	}
	adminRedirect(c, "/admin/revisions", "notice", "修订已处理")
}

type reportRow struct {
	ID          int64
	TargetType  string
	TargetID    int64
	Reason      string
	Detail      string
	Status      string
	Reporter    string
	CreatedAt   time.Time
	HandledAt   *time.Time
	PhotoTitle  string
	TargetLabel string
}

func (a *App) adminReports(c *gin.Context) {
	rows := []reportRow{}
	if a.DB != nil {
		if err := a.DB.WithContext(c.Request.Context()).Table("reports r").
			Select(`r.id, r.target_type, r.target_id, r.reason, r.detail, r.status, r.created_at, r.handled_at,
				coalesce(u.email, '') AS reporter, coalesce(p.title, '') AS photo_title`).
			Joins("LEFT JOIN users u ON u.id = r.reporter_id").
			Joins("LEFT JOIN photos p ON r.target_type = 'photo' AND p.id = r.target_id").
			Order("CASE WHEN r.status = 'pending' THEN 0 ELSE 1 END, r.created_at DESC").
			Limit(200).Scan(&rows).Error; err != nil {
			a.renderFailure(c, "举报队列不可用", err)
			return
		}
		for i := range rows {
			rows[i].TargetLabel = rows[i].PhotoTitle
			if rows[i].TargetLabel == "" {
				rows[i].TargetLabel = fmt.Sprintf("#%d", rows[i].TargetID)
			}
		}
	}
	data := a.adminData(c, "举报处理", "admin/reports")
	data.Data = map[string]any{"Rows": rows}
	a.Renderer.Render(c, "admin/reports", http.StatusOK, data)
}

func (a *App) reportStatusSubmit(c *gin.Context) {
	id, ok := parseID(c.Param("id"))
	if !ok || a.DB == nil {
		a.notFound(c)
		return
	}
	status := strings.TrimSpace(c.PostForm("status"))
	if status != "handled" && status != "dismissed" {
		adminRedirect(c, "/admin/reports", "error", "处理状态无效")
		return
	}
	claims := auth.ClaimsFrom(c)
	handler, _ := claims.UserID()
	now := time.Now()
	if err := a.DB.WithContext(c.Request.Context()).Model(&model.Report{}).Where("id = ?", id).
		Updates(map[string]any{"status": status, "handled_by": handler, "handled_at": &now}).Error; err != nil {
		a.renderFailure(c, "更新举报失败", err)
		return
	}
	adminRedirect(c, "/admin/reports", "notice", "举报已处理")
}

type downloadRow struct {
	ID         int64
	PhotoID    int64
	PhotoTitle string
	UserEmail  string
	Kind       string
	IP         string
	CreatedAt  time.Time
}

func (a *App) adminDownloads(c *gin.Context) {
	rows := []downloadRow{}
	if a.DB != nil {
		if err := a.DB.WithContext(c.Request.Context()).Table("download_logs d").
			Select(`d.id, d.photo_id, coalesce(p.title, '') AS photo_title,
				coalesce(u.email, '') AS user_email, d.kind, d.ip, d.created_at`).
			Joins("LEFT JOIN photos p ON p.id = d.photo_id").
			Joins("LEFT JOIN users u ON u.id = d.user_id").
			Order("d.created_at DESC, d.id DESC").Limit(300).Scan(&rows).Error; err != nil {
			a.renderFailure(c, "下载记录不可用", err)
			return
		}
	}
	data := a.adminData(c, "下载记录", "admin/downloads")
	data.Data = map[string]any{"Rows": rows}
	a.Renderer.Render(c, "admin/downloads", http.StatusOK, data)
}

func (a *App) adminCollections(c *gin.Context) {
	collections, err := a.collectionCards(c.Request.Context(), 200)
	if err != nil {
		a.renderFailure(c, "专题管理不可用", err)
		return
	}
	data := a.adminData(c, "专题管理", "admin/collections")
	data.Data = map[string]any{"Collections": collections}
	a.Renderer.Render(c, "admin/collections", http.StatusOK, data)
}

func (a *App) adminCollectionCreate(c *gin.Context) {
	if a.DB == nil {
		a.renderFailure(c, "专题管理不可用", errors.New("数据库未就绪"))
		return
	}
	title := strings.TrimSpace(c.PostForm("title"))
	description := strings.TrimSpace(c.PostForm("description"))
	if title == "" {
		adminRedirect(c, "/admin/collections", "error", "专题标题不能为空")
		return
	}
	collection := model.Collection{Title: title, Description: description}
	if u := currentUser(c); u != nil {
		collection.CreatedBy = &u.ID
	}
	if err := a.DB.WithContext(c.Request.Context()).Create(&collection).Error; err != nil {
		adminRedirect(c, "/admin/collections", "error", "创建专题失败")
		return
	}
	adminRedirect(c, fmt.Sprintf("/admin/collections/%d", collection.ID), "notice", "专题已创建")
}

func (a *App) adminCollectionEdit(c *gin.Context) {
	id, ok := parseID(c.Param("id"))
	if !ok || a.DB == nil {
		a.notFound(c)
		return
	}
	var collection model.Collection
	if err := a.DB.WithContext(c.Request.Context()).First(&collection, id).Error; err != nil {
		a.notFound(c)
		return
	}
	photos, err := a.collectionPhotos(c.Request.Context(), id)
	if err != nil {
		a.renderFailure(c, "读取专题失败", err)
		return
	}
	data := a.adminData(c, "编辑专题", "admin/collections")
	data.Data = map[string]any{"Collection": collection, "Photos": photos}
	a.Renderer.Render(c, "admin/collection_form", http.StatusOK, data)
}

func (a *App) adminCollectionUpdate(c *gin.Context) {
	id, ok := parseID(c.Param("id"))
	if !ok || a.DB == nil {
		a.notFound(c)
		return
	}
	title := strings.TrimSpace(c.PostForm("title"))
	if title == "" {
		adminRedirect(c, fmt.Sprintf("/admin/collections/%d", id), "error", "专题标题不能为空")
		return
	}
	if err := a.DB.WithContext(c.Request.Context()).Model(&model.Collection{}).Where("id = ?", id).
		Updates(map[string]any{"title": title, "description": strings.TrimSpace(c.PostForm("description"))}).Error; err != nil {
		adminRedirect(c, fmt.Sprintf("/admin/collections/%d", id), "error", "保存专题失败")
		return
	}
	adminRedirect(c, fmt.Sprintf("/admin/collections/%d", id), "notice", "专题已保存")
}

func (a *App) adminCollectionPhotoAdd(c *gin.Context) {
	id, ok := parseID(c.Param("id"))
	if !ok || a.DB == nil {
		a.notFound(c)
		return
	}
	photoID, err := strconv.ParseInt(c.PostForm("photo_id"), 10, 64)
	if err != nil || photoID <= 0 {
		adminRedirect(c, fmt.Sprintf("/admin/collections/%d", id), "error", "照片编号无效")
		return
	}
	ctx := c.Request.Context()
	var photo model.Photo
	if err := a.DB.WithContext(ctx).First(&photo, photoID).Error; err != nil {
		adminRedirect(c, fmt.Sprintf("/admin/collections/%d", id), "error", "照片不存在")
		return
	}
	if photo.ReviewStatus != "approved" {
		adminRedirect(c, fmt.Sprintf("/admin/collections/%d", id), "error", "只能收录已发布照片")
		return
	}
	err = a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var position int
		if err := tx.Raw("SELECT COALESCE(MAX(position), 0) + 1 FROM collection_photos WHERE collection_id = ?", id).
			Row().Scan(&position); err != nil {
			return err
		}
		link := model.CollectionPhoto{CollectionID: id, PhotoID: photoID, Position: position}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&link).Error; err != nil {
			return err
		}
		var collection model.Collection
		if err := tx.First(&collection, id).Error; err != nil {
			return err
		}
		if collection.CoverPhotoID == nil {
			return tx.Model(&collection).Update("cover_photo_id", photoID).Error
		}
		return nil
	})
	if err != nil {
		adminRedirect(c, fmt.Sprintf("/admin/collections/%d", id), "error", "收录照片失败")
		return
	}
	adminRedirect(c, fmt.Sprintf("/admin/collections/%d", id), "notice", "照片已收录")
}

func (a *App) adminCollectionPhotoRemove(c *gin.Context) {
	id, ok := parseID(c.Param("id"))
	if !ok || a.DB == nil {
		a.notFound(c)
		return
	}
	photoID, err := strconv.ParseInt(c.PostForm("photo_id"), 10, 64)
	if err != nil || photoID <= 0 {
		adminRedirect(c, fmt.Sprintf("/admin/collections/%d", id), "error", "照片编号无效")
		return
	}
	ctx := c.Request.Context()
	err = a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("collection_id = ? AND photo_id = ?", id, photoID).
			Delete(&model.CollectionPhoto{}).Error; err != nil {
			return err
		}
		var collection model.Collection
		if err := tx.First(&collection, id).Error; err != nil {
			return err
		}
		if collection.CoverPhotoID != nil && *collection.CoverPhotoID == photoID {
			var first struct{ PhotoID int64 }
			_ = tx.Table("collection_photos").Select("photo_id").
				Where("collection_id = ?", id).Order("position, photo_id").Limit(1).Scan(&first).Error
			if first.PhotoID > 0 {
				return tx.Model(&collection).Update("cover_photo_id", first.PhotoID).Error
			}
			return tx.Model(&collection).Update("cover_photo_id", nil).Error
		}
		return nil
	})
	if err != nil {
		adminRedirect(c, fmt.Sprintf("/admin/collections/%d", id), "error", "移出照片失败")
		return
	}
	adminRedirect(c, fmt.Sprintf("/admin/collections/%d", id), "notice", "照片已移出")
}

func (a *App) adminCollectionDelete(c *gin.Context) {
	id, ok := parseID(c.Param("id"))
	if !ok || a.DB == nil {
		a.notFound(c)
		return
	}
	if err := a.DB.WithContext(c.Request.Context()).Delete(&model.Collection{}, id).Error; err != nil {
		adminRedirect(c, "/admin/collections", "error", "删除专题失败")
		return
	}
	adminRedirect(c, "/admin/collections", "notice", "专题已删除")
}

func (a *App) adminPhotoFeature(c *gin.Context) {
	id, ok := parseID(c.Param("id"))
	if !ok || a.DB == nil {
		a.notFound(c)
		return
	}
	var photo model.Photo
	if err := a.DB.WithContext(c.Request.Context()).First(&photo, id).Error; err != nil {
		a.notFound(c)
		return
	}
	if err := a.DB.WithContext(c.Request.Context()).Model(&photo).Update("featured", !photo.Featured).Error; err != nil {
		a.renderFailure(c, "更新精选状态失败", err)
		return
	}
	target := safeNext(c.PostForm("next"))
	if target == "/" {
		target = "/admin/photos"
	}
	if photo.Featured {
		adminRedirect(c, target, "notice", "已取消精选")
	} else {
		adminRedirect(c, target, "notice", "已设为精选")
	}
}

func (a *App) adminUsers(c *gin.Context) {
	var users []model.User
	if a.DB != nil {
		if err := a.DB.WithContext(c.Request.Context()).Order("id").Limit(500).Find(&users).Error; err != nil {
			a.renderFailure(c, "用户管理不可用", err)
			return
		}
	}
	data := a.adminData(c, "用户管理", "admin/users")
	data.Data = map[string]any{"Users": users}
	a.Renderer.Render(c, "admin/users", http.StatusOK, data)
}

func (a *App) adminUserCreate(c *gin.Context) {
	if a.DB == nil {
		a.renderFailure(c, "用户管理不可用", errors.New("数据库未就绪"))
		return
	}
	email := strings.ToLower(strings.TrimSpace(c.PostForm("email")))
	displayName := strings.TrimSpace(c.PostForm("display_name"))
	password := c.PostForm("password")
	role := strings.TrimSpace(c.PostForm("role"))
	if !strings.Contains(email, "@") || len(email) > 254 {
		adminRedirect(c, "/admin/users", "error", "邮箱格式无效")
		return
	}
	if !auth.Role(role).Valid() || role == "visitor" {
		adminRedirect(c, "/admin/users", "error", "角色无效")
		return
	}
	if len(password) < 8 {
		adminRedirect(c, "/admin/users", "error", "密码至少需要 8 个字符")
		return
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		adminRedirect(c, "/admin/users", "error", "生成密码失败")
		return
	}
	var exists int64
	a.DB.WithContext(c.Request.Context()).Model(&model.User{}).Where("lower(email) = ?", email).Count(&exists)
	if exists > 0 {
		adminRedirect(c, "/admin/users", "error", "该邮箱已存在")
		return
	}
	user := model.User{Email: email, DisplayName: displayName, PasswordHash: hash, Role: role, IsActive: true}
	if err := a.DB.WithContext(c.Request.Context()).Create(&user).Error; err != nil {
		adminRedirect(c, "/admin/users", "error", "创建用户失败")
		return
	}
	adminRedirect(c, "/admin/users", "notice", "用户已创建")
}

func (a *App) adminUserUpdate(c *gin.Context) {
	id, ok := parseID(c.Param("id"))
	if !ok || a.DB == nil {
		a.notFound(c)
		return
	}
	claims := auth.ClaimsFrom(c)
	operatorID, _ := claims.UserID()
	if id == operatorID {
		adminRedirect(c, "/admin/users", "error", "不能修改自己的角色或状态")
		return
	}
	var user model.User
	if err := a.DB.WithContext(c.Request.Context()).First(&user, id).Error; err != nil {
		a.notFound(c)
		return
	}
	role := strings.TrimSpace(c.PostForm("role"))
	active := c.PostForm("is_active") == "1"
	if !auth.Role(role).Valid() {
		adminRedirect(c, "/admin/users", "error", "角色无效")
		return
	}
	if user.Role == "admin" && (role != "admin" || !active) {
		var admins int64
		a.DB.WithContext(c.Request.Context()).Model(&model.User{}).
			Where("role = ? AND is_active = ?", "admin", true).Count(&admins)
		if admins <= 1 {
			adminRedirect(c, "/admin/users", "error", "至少保留一个启用的管理员")
			return
		}
	}
	if err := a.DB.WithContext(c.Request.Context()).Model(&user).Updates(map[string]any{
		"role": role, "is_active": active,
	}).Error; err != nil {
		adminRedirect(c, "/admin/users", "error", "更新用户失败")
		return
	}
	adminRedirect(c, "/admin/users", "notice", "用户已更新")
}

func (a *App) adminAds(c *gin.Context) {
	var ads []model.Ad
	if a.DB != nil {
		if err := a.DB.WithContext(c.Request.Context()).Order("id DESC").Limit(200).Find(&ads).Error; err != nil {
			a.renderFailure(c, "广告管理不可用", err)
			return
		}
	}
	data := a.adminData(c, "广告管理", "admin/ads")
	data.Data = map[string]any{"Ads": ads}
	a.Renderer.Render(c, "admin/ads", http.StatusOK, data)
}

func parseOptionalTime(raw string) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, raw, time.Local); err == nil {
			return &t, nil
		}
	}
	return nil, errors.New("时间格式无效")
}

func (a *App) adminAdCreate(c *gin.Context) {
	if a.DB == nil {
		a.renderFailure(c, "广告管理不可用", errors.New("数据库未就绪"))
		return
	}
	advertiser := strings.TrimSpace(c.PostForm("advertiser"))
	landing := strings.TrimSpace(c.PostForm("landing_url"))
	placement := defaultString(strings.TrimSpace(c.PostForm("placement")), "plaza")
	if advertiser == "" {
		adminRedirect(c, "/admin/ads", "error", "广告主不能为空")
		return
	}
	u, err := url.Parse(landing)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		adminRedirect(c, "/admin/ads", "error", "落地页必须是 http/https 地址")
		return
	}
	starts, err := parseOptionalTime(c.PostForm("starts_at"))
	if err != nil {
		adminRedirect(c, "/admin/ads", "error", "开始时间无效")
		return
	}
	ends, err := parseOptionalTime(c.PostForm("ends_at"))
	if err != nil {
		adminRedirect(c, "/admin/ads", "error", "结束时间无效")
		return
	}
	if starts != nil && ends != nil && !ends.After(*starts) {
		adminRedirect(c, "/admin/ads", "error", "结束时间必须晚于开始时间")
		return
	}
	ad := model.Ad{
		Advertiser: advertiser, Qualification: strings.TrimSpace(c.PostForm("qualification")),
		LandingURL: landing, Placement: placement, StartsAt: starts, EndsAt: ends,
		Status: "pending",
	}
	if err := a.DB.WithContext(c.Request.Context()).Create(&ad).Error; err != nil {
		adminRedirect(c, "/admin/ads", "error", "创建广告失败")
		return
	}
	adminRedirect(c, "/admin/ads", "notice", "广告已创建，等待审核")
}

func (a *App) adminAdStatus(c *gin.Context) {
	id, ok := parseID(c.Param("id"))
	if !ok || a.DB == nil {
		a.notFound(c)
		return
	}
	status := strings.TrimSpace(c.PostForm("status"))
	if status != "approved" && status != "rejected" && status != "expired" {
		adminRedirect(c, "/admin/ads", "error", "广告状态无效")
		return
	}
	claims := auth.ClaimsFrom(c)
	reviewer, _ := claims.UserID()
	updates := map[string]any{"status": status}
	if status == "approved" || status == "rejected" {
		updates["reviewed_by"] = reviewer
	}
	if err := a.DB.WithContext(c.Request.Context()).Model(&model.Ad{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		a.renderFailure(c, "更新广告失败", err)
		return
	}
	adminRedirect(c, "/admin/ads", "notice", "广告状态已更新")
}
