package router

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/GICS-Coding/armed/internal/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// editView 是照片编辑页的数据。
type editView struct {
	Photo     model.Photo
	Source    model.Source
	Boxes     []BoxView
	BoxesJSON string
	Items     []model.Item
	MediumURL string
	History   []revisionHistoryRow
}

type revisionHistoryRow struct {
	ID         int64
	ObjectType string
	Field      string
	Status     string
	Submitter  string
	OldValue   []byte
	NewValue   []byte
	OldText    string
	NewText    string
	CreatedAt  time.Time
	ReviewedAt *time.Time
}

func (a *App) loadRevisionHistory(ctx context.Context, photoID, sourceID int64) ([]revisionHistoryRow, error) {
	var rows []revisionHistoryRow
	err := a.DB.WithContext(ctx).Table("revisions r").
		Select(`r.id, r.object_type, r.field, r.review_status AS status, r.old_value, r.new_value,
			r.created_at, r.reviewed_at, coalesce(u.email, '') AS submitter`).
		Joins("LEFT JOIN users u ON u.id = r.submitted_by").
		Where("(r.object_type = ? AND r.object_id = ?) OR (r.object_type = ? AND r.object_id = ?)",
			"photo", photoID, "source", sourceID).
		Order("r.created_at DESC, r.id DESC").Limit(100).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("查询修订历史失败：%w", err)
	}
	for i := range rows {
		rows[i].OldText = prettyRevisionValue(rows[i].OldValue)
		rows[i].NewText = prettyRevisionValue(rows[i].NewValue)
	}
	return rows, nil
}

type editListView struct {
	Photos []PhotoCard
}

func (a *App) editHome(c *gin.Context) {
	if a.DB == nil {
		a.renderFailure(c, "编辑不可用", errors.New("数据库未就绪"))
		return
	}
	user := currentUser(c)
	if user == nil {
		c.Redirect(http.StatusFound, "/login?next=%2Fedit")
		return
	}
	var photos []model.Photo
	if err := a.DB.WithContext(c.Request.Context()).
		Where("uploader_id = ?", user.ID).
		Order("id DESC").Limit(100).Find(&photos).Error; err != nil {
		a.renderFailure(c, "编辑不可用", err)
		return
	}
	data := a.pageData(c, "编辑", "edit")
	if c.Query("uploaded") == "1" {
		data.Notice = "上传成功，请补充方框后等待审核"
	}
	data.Data = map[string]any{"View": editListView{Photos: a.toPhotoCards(photos)}}
	a.Renderer.Render(c, "edit", http.StatusOK, data)
}

func (a *App) editPhoto(c *gin.Context) {
	id, ok := parseID(c.Param("id"))
	if !ok {
		a.notFound(c)
		return
	}
	a.renderEditView(c, id, http.StatusOK, "", editNotice(c))
}

func editNotice(c *gin.Context) string {
	switch {
	case c.Query("uploaded") == "1":
		return "上传成功，请补充方框后等待审核"
	case c.Query("saved") == "1":
		return "已保存，等待审核"
	case c.Query("revised") == "1":
		return "修订已提交，等待审核"
	case c.Query("unchanged") == "1":
		return "没有检测到改动"
	case c.Query("boxes") == "1":
		return "方框已更新"
	}
	return ""
}

func (a *App) renderEditView(c *gin.Context, id int64, status int, errMsg, notice string) {
	if a.DB == nil {
		a.renderFailure(c, "编辑不可用", errors.New("数据库未就绪"))
		return
	}
	user := currentUser(c)
	if user == nil {
		c.Redirect(http.StatusFound, "/login?next=%2Fedit")
		return
	}
	var photo model.Photo
	if err := a.DB.WithContext(c.Request.Context()).First(&photo, id).Error; err != nil {
		a.notFound(c)
		return
	}
	isOwner := photo.UploaderID != nil && *photo.UploaderID == user.ID
	if !isOwner && user.Role != "admin" {
		c.String(http.StatusForbidden, "403 只能编辑自己的照片")
		return
	}
	var source model.Source
	if err := a.DB.WithContext(c.Request.Context()).First(&source, photo.SourceID).Error; err != nil {
		a.renderFailure(c, "读取来源卡失败", err)
		return
	}
	boxes, err := a.loadBoxes(c.Request.Context(), photo.ID)
	if err != nil {
		a.renderFailure(c, "读取方框失败", err)
		return
	}
	var items []model.Item
	if err := a.DB.WithContext(c.Request.Context()).Order("name").Limit(500).Find(&items).Error; err != nil {
		a.renderFailure(c, "读取单品失败", err)
		return
	}
	history, err := a.loadRevisionHistory(c.Request.Context(), photo.ID, source.ID)
	if err != nil {
		a.renderFailure(c, "读取修订历史失败", err)
		return
	}
	boxesJSON, err := snapshotJSON(boxes)
	if err != nil {
		a.renderFailure(c, "生成方框快照失败", err)
		return
	}
	mediumURL := ""
	if a.Media != nil {
		mediumURL = a.Media.PublicURL(photo.MediumPath)
		if mediumURL == "" {
			mediumURL = a.Media.PublicURL(photo.ThumbPath)
		}
	}
	data := a.pageData(c, "编辑照片", "edit")
	data.Error = errMsg
	data.Notice = notice
	data.Data = map[string]any{
		"View": editView{Photo: photo, Source: source, Boxes: boxes, BoxesJSON: boxesJSON, Items: items, MediumURL: mediumURL, History: history},
	}
	a.Renderer.Render(c, "edit_detail", status, data)
}

func (a *App) editablePhoto(c *gin.Context, id int64) (*model.Photo, *model.User, bool) {
	user := currentUser(c)
	if user == nil || a.DB == nil {
		return nil, nil, false
	}
	var photo model.Photo
	if err := a.DB.WithContext(c.Request.Context()).First(&photo, id).Error; err != nil {
		return nil, nil, false
	}
	isOwner := photo.UploaderID != nil && *photo.UploaderID == user.ID
	if !isOwner && user.Role != "admin" {
		return nil, nil, false
	}
	return &photo, user, true
}

func (a *App) editPhotoSubmit(c *gin.Context) {
	id, ok := parseID(c.Param("id"))
	if !ok {
		a.notFound(c)
		return
	}
	photo, user, ok := a.editablePhoto(c, id)
	if !ok {
		a.notFound(c)
		return
	}
	form := uploadFormFrom(c)
	if err := form.normalize(); err != nil {
		a.renderEditView(c, id, http.StatusBadRequest, err.Error(), "")
		return
	}
	var source model.Source
	if err := a.DB.WithContext(c.Request.Context()).First(&source, photo.SourceID).Error; err != nil {
		a.renderFailure(c, "读取来源卡失败", err)
		return
	}

	if photo.ReviewStatus == "approved" && user.Role == "admin" {
		if err := a.applyEditsDirect(c.Request.Context(), photo, &source, form); err != nil {
			a.renderFailure(c, "保存修改失败", err)
			return
		}
		if err := a.recordAdminEdits(c.Request.Context(), photo, &source, form, user.ID); err != nil {
			a.Log.Error("记录管理员修订失败", "err", err)
		}
		c.Redirect(http.StatusFound, fmt.Sprintf("/edit/%d?saved=1", photo.ID))
		return
	}
	if photo.ReviewStatus == "approved" {
		changed, err := a.createPhotoRevisions(c, photo, &source, form, user.ID)
		if err != nil {
			a.renderFailure(c, "提交修订失败", err)
			return
		}
		if changed == 0 {
			c.Redirect(http.StatusFound, fmt.Sprintf("/edit/%d?unchanged=1", photo.ID))
			return
		}
		c.Redirect(http.StatusFound, fmt.Sprintf("/edit/%d?revised=1", photo.ID))
		return
	}

	if err := a.applyEditsDirect(c.Request.Context(), photo, &source, form); err != nil {
		a.renderFailure(c, "保存修改失败", err)
		return
	}
	c.Redirect(http.StatusFound, fmt.Sprintf("/edit/%d?saved=1", photo.ID))
}

func (a *App) applyEditsDirect(ctx context.Context, photo *model.Photo, source *model.Source, form UploadForm) error {
	return a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		photoUpdates := map[string]any{
			"title":          form.Title,
			"description":    form.Description,
			"country":        form.Country,
			"service_branch": form.ServiceBranch,
			"era":            form.Era,
			"scene":          form.Scene,
			"trust_level":    form.TrustLevel,
		}
		if photo.ReviewStatus != "approved" {
			photoUpdates["review_status"] = "pending"
			photoUpdates["published_at"] = nil
		}
		if err := tx.Model(photo).Updates(photoUpdates).Error; err != nil {
			return fmt.Errorf("保存照片信息失败：%w", err)
		}
		sourceUpdates := map[string]any{
			"source_type": form.SourceType,
			"title":       form.SourceTitle,
			"url":         form.SourceURL,
			"statement":   form.SourceStatement,
		}
		if err := tx.Model(source).Updates(sourceUpdates).Error; err != nil {
			return fmt.Errorf("保存来源卡失败：%w", err)
		}
		return nil
	})
}

// createPhotoRevisions 为已发布照片生成字段级修订记录。
func (a *App) createPhotoRevisions(c *gin.Context, photo *model.Photo, source *model.Source, form UploadForm, userID int64) (int, error) {
	ctx := c.Request.Context()
	photoFields := []struct {
		field string
		old   string
		new   string
	}{
		{"title", photo.Title, form.Title},
		{"description", photo.Description, form.Description},
		{"country", photo.Country, form.Country},
		{"service_branch", photo.ServiceBranch, form.ServiceBranch},
		{"era", photo.Era, form.Era},
		{"scene", photo.Scene, form.Scene},
		{"trust_level", photo.TrustLevel, form.TrustLevel},
	}
	sourceFields := []struct {
		field string
		old   string
		new   string
	}{
		{"source_type", source.SourceType, form.SourceType},
		{"title", source.Title, form.SourceTitle},
		{"url", source.URL, form.SourceURL},
		{"statement", source.Statement, form.SourceStatement},
	}
	changed := 0
	err := a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, f := range photoFields {
			if f.old == f.new {
				continue
			}
			changed++
			if err := upsertRevision(tx, "photo", photo.ID, f.field, f.old, f.new, userID); err != nil {
				return err
			}
		}
		for _, f := range sourceFields {
			if f.old == f.new {
				continue
			}
			changed++
			if err := upsertRevision(tx, "source", source.ID, f.field, f.old, f.new, userID); err != nil {
				return err
			}
		}
		return nil
	})
	return changed, err
}

// recordAdminEdits 为管理员的直接修改补一条已通过的审计记录。
func (a *App) recordAdminEdits(ctx context.Context, photo *model.Photo, source *model.Source, form UploadForm, userID int64) error {
	entries := []struct {
		objectType string
		objectID   int64
		field      string
		oldValue   string
		newValue   string
	}{
		{"photo", photo.ID, "title", photo.Title, form.Title},
		{"photo", photo.ID, "description", photo.Description, form.Description},
		{"photo", photo.ID, "country", photo.Country, form.Country},
		{"photo", photo.ID, "service_branch", photo.ServiceBranch, form.ServiceBranch},
		{"photo", photo.ID, "era", photo.Era, form.Era},
		{"photo", photo.ID, "scene", photo.Scene, form.Scene},
		{"photo", photo.ID, "trust_level", photo.TrustLevel, form.TrustLevel},
		{"source", source.ID, "source_type", source.SourceType, form.SourceType},
		{"source", source.ID, "title", source.Title, form.SourceTitle},
		{"source", source.ID, "url", source.URL, form.SourceURL},
		{"source", source.ID, "statement", source.Statement, form.SourceStatement},
	}
	return a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, e := range entries {
			if e.oldValue == e.newValue {
				continue
			}
			oldRaw, _ := json.Marshal(e.oldValue)
			newRaw, _ := json.Marshal(e.newValue)
			if err := tx.Exec(`INSERT INTO revisions
				(object_type, object_id, field, old_value, new_value, submitted_by, review_status, reviewer_id, reviewed_at)
				VALUES (?, ?, ?, ?::jsonb, ?::jsonb, ?, 'approved', ?, now())`,
				e.objectType, e.objectID, e.field, string(oldRaw), string(newRaw), userID, userID).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func upsertRevision(tx *gorm.DB, objectType string, objectID int64, field, oldVal, newVal string, userID int64) error {
	oldRaw, _ := json.Marshal(oldVal)
	newRaw, _ := json.Marshal(newVal)
	if err := tx.Where("object_type = ? AND object_id = ? AND field = ? AND review_status = ? AND submitted_by = ?",
		objectType, objectID, field, "pending", userID).Delete(&model.Revision{}).Error; err != nil {
		return fmt.Errorf("清理旧修订失败：%w", err)
	}
	if err := tx.Exec(`INSERT INTO revisions (object_type, object_id, field, old_value, new_value, submitted_by, review_status)
		VALUES (?, ?, ?, ?::jsonb, ?::jsonb, ?, ?)`,
		objectType, objectID, field, string(oldRaw), string(newRaw), userID, "pending").Error; err != nil {
		return fmt.Errorf("保存修订失败：%w", err)
	}
	return nil
}

// boxRevision 是方框修订中保存的坐标数据。
type boxRevision struct {
	ItemID int64   `json:"item_id"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	W      float64 `json:"w"`
	H      float64 `json:"h"`
	Note   string  `json:"note"`
	Status string  `json:"status"`
}

func (a *App) editBoxSave(c *gin.Context) {
	id, ok := parseID(c.Param("id"))
	if !ok {
		a.notFound(c)
		return
	}
	photo, user, ok := a.editablePhoto(c, id)
	if !ok {
		a.notFound(c)
		return
	}
	action := strings.TrimSpace(c.PostForm("action"))
	direct := photo.ReviewStatus != "approved" || user.Role == "admin"
	next := fmt.Sprintf("/edit/%d?boxes=1", photo.ID)

	if action == "delete" {
		boxID, err := strconv.ParseInt(c.PostForm("box_id"), 10, 64)
		if err != nil || boxID <= 0 {
			a.renderEditView(c, id, http.StatusBadRequest, "方框编号无效", "")
			return
		}
		if direct {
			if err := a.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
				if err := tx.Where("id = ? AND photo_id = ?", boxID, photo.ID).Delete(&model.PhotoItemBox{}).Error; err != nil {
					return err
				}
				return a.syncPhotoBoxes(c.Request.Context(), tx, photo.ID)
			}); err != nil {
				a.renderFailure(c, "删除方框失败", err)
				return
			}
		} else {
			current, err := a.loadBoxes(c.Request.Context(), photo.ID)
			if err != nil {
				a.renderFailure(c, "读取方框失败", err)
				return
			}
			kept := make([]BoxView, 0, len(current))
			for _, b := range current {
				if b.ID != boxID {
					kept = append(kept, b)
				}
			}
			if len(kept) == len(current) {
				a.renderEditView(c, id, http.StatusBadRequest, "方框不存在", "")
				return
			}
			if err := a.queueBoxRevision(c.Request.Context(), photo, user.ID, kept); err != nil {
				a.renderFailure(c, "提交方框修订失败", err)
				return
			}
			c.Redirect(http.StatusFound, fmt.Sprintf("/edit/%d?revised=1", photo.ID))
			return
		}
		c.Redirect(http.StatusFound, next)
		return
	}

	itemID, err := strconv.ParseInt(c.PostForm("item_id"), 10, 64)
	if err != nil || itemID <= 0 {
		a.renderEditView(c, id, http.StatusBadRequest, "请选择单品", "")
		return
	}
	x, err1 := parsePercent(c.PostForm("x"))
	y, err2 := parsePercent(c.PostForm("y"))
	w, err3 := parsePercent(c.PostForm("w"))
	h, err4 := parsePercent(c.PostForm("h"))
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
		a.renderEditView(c, id, http.StatusBadRequest, "坐标必须是 0–100 的数字", "")
		return
	}
	if w <= 0 || h <= 0 || x+w > 100.001 || y+h > 100.001 {
		a.renderEditView(c, id, http.StatusBadRequest, "方框范围无效", "")
		return
	}
	note := strings.TrimSpace(c.PostForm("note"))
	if len([]rune(note)) > 500 {
		a.renderEditView(c, id, http.StatusBadRequest, "方框注释不能超过 500 个字符", "")
		return
	}
	status := strings.TrimSpace(c.PostForm("status"))
	if status != "confirmed" {
		status = "pending_research"
	}
	var item model.Item
	if err := a.DB.WithContext(c.Request.Context()).First(&item, itemID).Error; err != nil {
		a.renderEditView(c, id, http.StatusBadRequest, "单品不存在", "")
		return
	}

	if direct {
		if err := a.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
			box := model.PhotoItemBox{
				PhotoID: photo.ID, ItemID: itemID,
				X: x, Y: y, W: w, H: h,
				Note: note, Status: status,
				Meta: json.RawMessage("{}"), CreatedBy: &user.ID,
			}
			if err := tx.Create(&box).Error; err != nil {
				return err
			}
			return a.syncPhotoBoxes(c.Request.Context(), tx, photo.ID)
		}); err != nil {
			a.renderFailure(c, "保存方框失败", err)
			return
		}
	} else {
		current, err := a.loadBoxes(c.Request.Context(), photo.ID)
		if err != nil {
			a.renderFailure(c, "读取方框失败", err)
			return
		}
		withNew := append(append([]BoxView{}, current...), BoxView{
			ItemID: itemID, X: x, Y: y, W: w, H: h,
			Note: note, Status: status, ItemName: item.Name,
		})
		if err := a.queueBoxRevision(c.Request.Context(), photo, user.ID, withNew); err != nil {
			a.renderFailure(c, "提交方框修订失败", err)
			return
		}
		c.Redirect(http.StatusFound, fmt.Sprintf("/edit/%d?revised=1", photo.ID))
		return
	}
	c.Redirect(http.StatusFound, next)
}

func (a *App) queueBoxRevision(ctx context.Context, photo *model.Photo, userID int64, boxes []BoxView) error {
	oldRaw := photo.Boxes
	if len(oldRaw) == 0 {
		oldRaw = json.RawMessage("[]")
	}
	newRaw, err := json.Marshal(boxesToRevisionSpecs(boxes))
	if err != nil {
		return err
	}
	return a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("object_type = ? AND object_id = ? AND field = ? AND review_status = ? AND submitted_by = ?",
			"photo", photo.ID, "boxes", "pending", userID).Delete(&model.Revision{}).Error; err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO revisions (object_type, object_id, field, old_value, new_value, submitted_by, review_status)
			VALUES ('photo', ?, 'boxes', ?::jsonb, ?::jsonb, ?, 'pending')`,
			photo.ID, string(oldRaw), string(newRaw), userID).Error
	})
}

func boxesToRevisionSpecs(boxes []BoxView) []boxRevision {
	out := make([]boxRevision, 0, len(boxes))
	for _, b := range boxes {
		out = append(out, boxRevision{
			ItemID: b.ItemID, X: b.X, Y: b.Y, W: b.W, H: b.H,
			Note: b.Note, Status: b.Status,
		})
	}
	return out
}

func parsePercent(raw string) (float64, error) {
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || v < 0 || v > 100 {
		return 0, errors.New("坐标无效")
	}
	return v, nil
}

var revisionFieldColumns = map[string]map[string]string{
	"photo": {
		"title": "title", "description": "description", "country": "country",
		"service_branch": "service_branch", "era": "era", "scene": "scene",
		"trust_level": "trust_level",
	},
	"source": {
		"source_type": "source_type", "title": "title", "url": "url", "statement": "statement",
	},
	"item": {
		"name": "name", "category": "category", "model": "model",
		"manufacturer": "manufacturer", "purchaser": "purchaser", "country": "country",
		"era": "era", "issue_type": "issue_type", "authenticity": "authenticity",
		"research_status": "research_status",
	},
}

// applyRevision 在事务内应用一条已通过的修订。
func (a *App) applyRevision(ctx context.Context, tx *gorm.DB, rev *model.Revision) error {
	if rev.ObjectType == "photo" && rev.Field == "boxes" {
		var specs []boxRevision
		if err := json.Unmarshal(rev.NewValue, &specs); err != nil {
			return fmt.Errorf("解析方框修订失败：%w", err)
		}
		if err := tx.Where("photo_id = ?", rev.ObjectID).Delete(&model.PhotoItemBox{}).Error; err != nil {
			return err
		}
		creator := rev.SubmittedBy
		for _, spec := range specs {
			box := model.PhotoItemBox{
				PhotoID: rev.ObjectID, ItemID: spec.ItemID,
				X: spec.X, Y: spec.Y, W: spec.W, H: spec.H,
				Note: spec.Note, Status: spec.Status,
				Meta: json.RawMessage("{}"), CreatedBy: creator,
			}
			if err := tx.Create(&box).Error; err != nil {
				return err
			}
		}
		return a.syncPhotoBoxes(ctx, tx, rev.ObjectID)
	}
	columns, ok := revisionFieldColumns[rev.ObjectType]
	if !ok {
		return fmt.Errorf("不支持的修订对象：%s", rev.ObjectType)
	}
	column, ok := columns[rev.Field]
	if !ok {
		return fmt.Errorf("不支持的修订字段：%s.%s", rev.ObjectType, rev.Field)
	}
	var value string
	if err := json.Unmarshal(rev.NewValue, &value); err != nil {
		return fmt.Errorf("解析修订值失败：%w", err)
	}
	var table any
	switch rev.ObjectType {
	case "photo":
		table = &model.Photo{}
	case "source":
		table = &model.Source{}
	case "item":
		table = &model.Item{}
	default:
		return fmt.Errorf("不支持的修订对象：%s", rev.ObjectType)
	}
	return tx.Model(table).Where("id = ?", rev.ObjectID).UpdateColumn(column, value).Error
}

// markRevisionReviewed 更新修订状态。
func markRevisionReviewed(tx *gorm.DB, rev *model.Revision, status string, reviewerID int64) error {
	now := time.Now()
	return tx.Model(rev).Updates(map[string]any{
		"review_status": status,
		"reviewer_id":   reviewerID,
		"reviewed_at":   &now,
	}).Error
}
