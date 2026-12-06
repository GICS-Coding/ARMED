package router

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/GICS-Coding/armed/internal/model"
	"gorm.io/gorm"
)

// PhotoCard 是图库展示所需的精简字段。
type PhotoCard struct {
	ID             int64
	Title          string
	Country        string
	ServiceBranch  string
	Era            string
	Scene          string
	TrustLevel     string
	ReviewStatus   string
	Featured       bool
	ThumbURL       string
	MediumURL      string
	PublishedAt    *time.Time
	OriginalWidth  int
	OriginalHeight int
}

// PhotoFilter 是搜索页支持的多标签筛选条件。
type PhotoFilter struct {
	Query          string
	Country        string
	ServiceBranch  string
	Era            string
	Scene          string
	Category       string
	Model          string
	Manufacturer   string
	IssueType      string
	Authenticity   string
	SourceType     string
	TrustLevel     string
	HasPendingBox  bool
	IncludeAllStat bool
	FeaturedOnly   bool
	UploaderID     int64
	ReviewStatus   string
}

const (
	maxSearchTerms   = 8
	maxSearchTermLen = 64
	maxCards         = 60
)

func (f PhotoFilter) HasFilters() bool {
	return f.Query != "" || f.Country != "" || f.ServiceBranch != "" || f.Era != "" ||
		f.Scene != "" || f.Category != "" || f.Model != "" || f.Manufacturer != "" ||
		f.IssueType != "" || f.Authenticity != "" || f.SourceType != "" ||
		f.TrustLevel != "" || f.HasPendingBox
}

// parsePhotoFilter 从请求中读取筛选条件并做长度限制。
func parsePhotoFilter(get func(string) string) PhotoFilter {
	trim := func(key string) string {
		return truncateRunes(strings.TrimSpace(get(key)), maxSearchTermLen)
	}
	return PhotoFilter{
		Query:         truncateRunes(strings.TrimSpace(get("q")), maxSearchTermLen*maxSearchTerms),
		Country:       trim("country"),
		ServiceBranch: trim("service_branch"),
		Era:           trim("era"),
		Scene:         trim("scene"),
		Category:      trim("category"),
		Model:         trim("model"),
		Manufacturer:  trim("manufacturer"),
		IssueType:     trim("issue_type"),
		Authenticity:  trim("authenticity"),
		SourceType:    trim("source_type"),
		TrustLevel:    trim("trust_level"),
		HasPendingBox: get("has_pending") == "1" || get("has_pending") == "true",
	}
}

// photoQuery 按条件构造照片查询。
func (a *App) photoQuery(ctx context.Context, filter PhotoFilter) *gorm.DB {
	db := a.DB.WithContext(ctx).Model(&model.Photo{})
	if filter.ReviewStatus != "" {
		db = db.Where("photos.review_status = ?", filter.ReviewStatus)
	} else if !filter.IncludeAllStat {
		db = db.Where("photos.review_status = ?", "approved")
	}
	if filter.UploaderID > 0 {
		db = db.Where("photos.uploader_id = ?", filter.UploaderID)
	}
	if filter.Country != "" {
		db = db.Where("photos.country = ?", filter.Country)
	}
	if filter.ServiceBranch != "" {
		db = db.Where("photos.service_branch = ?", filter.ServiceBranch)
	}
	if filter.Era != "" {
		db = db.Where("photos.era = ?", filter.Era)
	}
	if filter.Scene != "" {
		db = db.Where("photos.scene = ?", filter.Scene)
	}
	if filter.TrustLevel != "" {
		db = db.Where("photos.trust_level = ?", filter.TrustLevel)
	}
	if filter.FeaturedOnly {
		db = db.Where("photos.featured = ?", true)
	}
	if filter.SourceType != "" {
		db = db.Where("EXISTS (SELECT 1 FROM sources s WHERE s.id = photos.source_id AND s.source_type = ?)", filter.SourceType)
	}
	for _, term := range searchTerms(filter.Query) {
		like := "%" + escapeLike(term) + "%"
		db = db.Where(
			`(photos.title ILIKE ? ESCAPE '\' OR photos.description ILIKE ? ESCAPE '\' OR photos.country ILIKE ? ESCAPE '\' `+
				`OR photos.service_branch ILIKE ? ESCAPE '\' OR photos.era ILIKE ? ESCAPE '\' OR photos.scene ILIKE ? ESCAPE '\' `+
				`OR EXISTS (SELECT 1 FROM photo_item_boxes b JOIN items i ON i.id = b.item_id `+
				`WHERE b.photo_id = photos.id AND (i.name ILIKE ? ESCAPE '\' OR i.model ILIKE ? ESCAPE '\' `+
				`OR i.manufacturer ILIKE ? ESCAPE '\' OR i.purchaser ILIKE ? ESCAPE '\' OR i.category ILIKE ? ESCAPE '\')))`,
			like, like, like, like, like, like, like, like, like, like, like,
		)
	}
	if filter.Category != "" || filter.Model != "" || filter.Manufacturer != "" ||
		filter.IssueType != "" || filter.Authenticity != "" || filter.HasPendingBox {
		clauses := []string{"b.photo_id = photos.id"}
		args := []any{}
		if filter.Category != "" {
			clauses = append(clauses, "i.category = ?")
			args = append(args, filter.Category)
		}
		if filter.Model != "" {
			clauses = append(clauses, "i.model = ?")
			args = append(args, filter.Model)
		}
		if filter.Manufacturer != "" {
			clauses = append(clauses, "i.manufacturer = ?")
			args = append(args, filter.Manufacturer)
		}
		if filter.IssueType != "" {
			clauses = append(clauses, "i.issue_type = ?")
			args = append(args, filter.IssueType)
		}
		if filter.Authenticity != "" {
			clauses = append(clauses, "i.authenticity = ?")
			args = append(args, filter.Authenticity)
		}
		if filter.HasPendingBox {
			clauses = append(clauses, "b.status = ?")
			args = append(args, "pending_research")
		}
		db = db.Where(
			"EXISTS (SELECT 1 FROM photo_item_boxes b JOIN items i ON i.id = b.item_id WHERE "+
				strings.Join(clauses, " AND ")+")", args...)
	}
	return db
}

// findPhotos 返回符合条件的照片记录。
func (a *App) findPhotos(ctx context.Context, filter PhotoFilter) ([]model.Photo, error) {
	if a.DB == nil {
		return nil, nil
	}
	var photos []model.Photo
	if err := a.photoQuery(ctx, filter).
		Order("photos.published_at DESC NULLS LAST, photos.id DESC").
		Limit(maxCards).Find(&photos).Error; err != nil {
		return nil, fmt.Errorf("查询照片失败：%w", err)
	}
	return photos, nil
}

// approvedPhotos 保留旧调用点，查询已发布照片。
func (a *App) approvedPhotos(ctx context.Context, query string) ([]PhotoCard, error) {
	photos, err := a.findPhotos(ctx, PhotoFilter{Query: query})
	if err != nil {
		return nil, err
	}
	return a.toPhotoCards(photos), nil
}

func (a *App) toPhotoCards(photos []model.Photo) []PhotoCard {
	cards := make([]PhotoCard, 0, len(photos))
	for _, p := range photos {
		cards = append(cards, a.toPhotoCard(p))
	}
	return cards
}

func (a *App) toPhotoCard(p model.Photo) PhotoCard {
	card := PhotoCard{
		ID:             p.ID,
		Title:          p.Title,
		Country:        p.Country,
		ServiceBranch:  p.ServiceBranch,
		Era:            p.Era,
		Scene:          p.Scene,
		TrustLevel:     p.TrustLevel,
		ReviewStatus:   p.ReviewStatus,
		Featured:       p.Featured,
		PublishedAt:    p.PublishedAt,
		OriginalWidth:  p.OriginalWidth,
		OriginalHeight: p.OriginalHeight,
	}
	if a.Media != nil {
		card.ThumbURL = a.Media.PublicURL(p.ThumbPath)
		card.MediumURL = a.Media.PublicURL(p.MediumPath)
	}
	if card.ThumbURL == "" {
		card.ThumbURL = card.MediumURL
	}
	return card
}

// PhotoView 是照片详情页所需的完整数据。
type PhotoView struct {
	Photo        model.Photo
	Source       model.Source
	Uploader     *model.User
	ThumbURL     string
	MediumURL    string
	Boxes        []BoxView
	BoxesJSON    string
	Favorites    map[string]bool
	CanEdit      bool
	CanReview    bool
	IsOwner      bool
	PendingBoxes int
	ConfirmedBox int
}

// BoxView 是方框与单品信息的组合视图。
type BoxView struct {
	ID                 int64
	ItemID             int64
	X                  float64
	Y                  float64
	W                  float64
	H                  float64
	Note               string
	Status             string
	ItemName           string
	ItemCategory       string
	ItemModel          string
	ItemManufacturer   string
	ItemAuthenticity   string
	ItemResearchStatus string
}

type boxSnapshot struct {
	ID                 int64   `json:"id"`
	ItemID             int64   `json:"item_id"`
	ItemName           string  `json:"item_name"`
	ItemCategory       string  `json:"item_category"`
	ItemModel          string  `json:"item_model"`
	ItemAuthenticity   string  `json:"item_authenticity"`
	ItemResearchStatus string  `json:"item_research_status"`
	X                  float64 `json:"x"`
	Y                  float64 `json:"y"`
	W                  float64 `json:"w"`
	H                  float64 `json:"h"`
	Note               string  `json:"note"`
	Status             string  `json:"status"`
	Label              string  `json:"label"`
}

// loadBoxes 查询照片的方框并关联单品。
func (a *App) loadBoxes(ctx context.Context, photoID int64) ([]BoxView, error) {
	var boxes []BoxView
	err := a.DB.WithContext(ctx).
		Table("photo_item_boxes AS b").
		Select(`b.id, b.item_id, b.x, b.y, b.w, b.h, b.note, b.status,
			i.name AS item_name, i.category AS item_category, i.model AS item_model,
			i.manufacturer AS item_manufacturer, i.authenticity AS item_authenticity,
			i.research_status AS item_research_status`).
		Joins("JOIN items i ON i.id = b.item_id").
		Where("b.photo_id = ?", photoID).
		Order("b.id").
		Scan(&boxes).Error
	if err != nil {
		return nil, fmt.Errorf("查询方框失败：%w", err)
	}
	return boxes, nil
}

func boxesToSnapshot(boxes []BoxView) ([]boxSnapshot, error) {
	out := make([]boxSnapshot, 0, len(boxes))
	for _, b := range boxes {
		label := b.ItemName
		if b.Note != "" {
			if label != "" {
				label += " · "
			}
			label += b.Note
		}
		out = append(out, boxSnapshot{
			ID: b.ID, ItemID: b.ItemID, ItemName: b.ItemName,
			ItemCategory: b.ItemCategory, ItemModel: b.ItemModel,
			ItemAuthenticity: b.ItemAuthenticity, ItemResearchStatus: b.ItemResearchStatus,
			X: b.X, Y: b.Y, W: b.W, H: b.H,
			Note: b.Note, Status: b.Status, Label: label,
		})
	}
	return out, nil
}

func snapshotJSON(boxes []BoxView) (string, error) {
	snaps, err := boxesToSnapshot(boxes)
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(snaps)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// syncPhotoBoxes 将关系表方框同步为 photos.boxes 只读快照。
func (a *App) syncPhotoBoxes(ctx context.Context, tx *gorm.DB, photoID int64) error {
	boxes, err := a.loadBoxesWith(ctx, tx, photoID)
	if err != nil {
		return err
	}
	raw, err := snapshotJSON(boxes)
	if err != nil {
		return fmt.Errorf("生成方框快照失败：%w", err)
	}
	if err := tx.WithContext(ctx).Model(&model.Photo{}).Where("id = ?", photoID).
		UpdateColumn("boxes", gorm.Expr("?::jsonb", raw)).Error; err != nil {
		return fmt.Errorf("更新方框快照失败：%w", err)
	}
	return nil
}

func (a *App) loadBoxesWith(ctx context.Context, tx *gorm.DB, photoID int64) ([]BoxView, error) {
	var boxes []BoxView
	err := tx.WithContext(ctx).
		Table("photo_item_boxes AS b").
		Select(`b.id, b.item_id, b.x, b.y, b.w, b.h, b.note, b.status,
			i.name AS item_name, i.category AS item_category, i.model AS item_model,
			i.manufacturer AS item_manufacturer, i.authenticity AS item_authenticity,
			i.research_status AS item_research_status`).
		Joins("JOIN items i ON i.id = b.item_id").
		Where("b.photo_id = ?", photoID).
		Order("b.id").
		Scan(&boxes).Error
	if err != nil {
		return nil, fmt.Errorf("查询方框失败：%w", err)
	}
	return boxes, nil
}

// loadPhotoView 组装详情页数据；调用方负责权限判断。
func (a *App) loadPhotoView(ctx context.Context, id int64, user *model.User) (*PhotoView, error) {
	var photo model.Photo
	if err := a.DB.WithContext(ctx).First(&photo, id).Error; err != nil {
		return nil, err
	}
	view := &PhotoView{Photo: photo}
	if err := a.DB.WithContext(ctx).First(&view.Source, photo.SourceID).Error; err != nil {
		return nil, fmt.Errorf("查询来源卡失败：%w", err)
	}
	if photo.UploaderID != nil {
		var uploader model.User
		if err := a.DB.WithContext(ctx).First(&uploader, *photo.UploaderID).Error; err == nil {
			view.Uploader = &uploader
		}
	}
	if a.Media != nil {
		view.ThumbURL = a.Media.PublicURL(photo.ThumbPath)
		view.MediumURL = a.Media.PublicURL(photo.MediumPath)
	}
	boxes, err := a.loadBoxes(ctx, photo.ID)
	if err != nil {
		return nil, err
	}
	view.Boxes = boxes
	if view.BoxesJSON, err = snapshotJSON(boxes); err != nil {
		return nil, err
	}
	for _, b := range boxes {
		if b.Status == "pending_research" {
			view.PendingBoxes++
		} else {
			view.ConfirmedBox++
		}
	}
	view.Favorites = map[string]bool{}
	if user != nil {
		var lists []string
		if err := a.DB.WithContext(ctx).Model(&model.Favorite{}).
			Where("user_id = ? AND target_type = ? AND target_id = ?", user.ID, "photo", photo.ID).
			Pluck("list_name", &lists).Error; err != nil {
			return nil, fmt.Errorf("查询收藏失败：%w", err)
		}
		for _, l := range lists {
			view.Favorites[l] = true
		}
		view.IsOwner = photo.UploaderID != nil && *photo.UploaderID == user.ID
	}
	if user != nil {
		view.CanEdit = view.IsOwner || user.Role == "admin"
		view.CanReview = user.Role == "reviewer" || user.Role == "admin"
	}
	return view, nil
}

// activeAds 返回指定位置当前有效的广告。
func (a *App) activeAds(ctx context.Context, placement string) ([]model.Ad, error) {
	if a.DB == nil {
		return nil, nil
	}
	var ads []model.Ad
	err := a.DB.WithContext(ctx).
		Where("placement = ? AND status = ? AND (starts_at IS NULL OR starts_at <= now()) AND (ends_at IS NULL OR ends_at >= now())",
			placement, "approved").
		Order("id DESC").Limit(4).Find(&ads).Error
	if err != nil {
		return nil, fmt.Errorf("查询广告失败：%w", err)
	}
	return ads, nil
}

func (a *App) featuredPhotos(ctx context.Context) ([]PhotoCard, error) {
	photos, err := a.findPhotos(ctx, PhotoFilter{FeaturedOnly: true})
	if err != nil {
		return nil, err
	}
	return a.toPhotoCards(photos), nil
}

// hotResearchPhotos 返回近 7 天新增方框最多的已发布照片。
func (a *App) hotResearchPhotos(ctx context.Context) ([]PhotoCard, error) {
	if a.DB == nil {
		return nil, nil
	}
	var photos []model.Photo
	err := a.DB.WithContext(ctx).Model(&model.Photo{}).Select("photos.*").
		Joins("JOIN photo_item_boxes b ON b.photo_id = photos.id AND b.created_at >= now() - interval '7 days'").
		Where("photos.review_status = ?", "approved").
		Group("photos.id").
		Order("count(b.id) DESC, photos.published_at DESC NULLS LAST").
		Limit(6).Find(&photos).Error
	if err != nil {
		return nil, fmt.Errorf("查询考据热榜失败：%w", err)
	}
	return a.toPhotoCards(photos), nil
}

// CollectionCard 是专题列表项。
type CollectionCard struct {
	ID           int64
	Title        string
	Description  string
	CoverPhotoID *int64
	PhotoCount   int64
	CoverURL     string
	CreatedAt    time.Time
}

func (a *App) collectionCards(ctx context.Context, limit int) ([]CollectionCard, error) {
	if a.DB == nil {
		return nil, nil
	}
	var cards []CollectionCard
	err := a.DB.WithContext(ctx).Table("collections").
		Select(`collections.id, collections.title, collections.description,
			collections.cover_photo_id, collections.created_at,
			(SELECT count(*) FROM collection_photos cp JOIN photos p ON p.id = cp.photo_id
			 WHERE cp.collection_id = collections.id AND p.review_status = 'approved') AS photo_count`).
		Order("collections.updated_at DESC, collections.id DESC").Limit(limit).Scan(&cards).Error
	if err != nil {
		return nil, fmt.Errorf("查询专题失败：%w", err)
	}
	for i := range cards {
		if a.Media == nil {
			continue
		}
		coverID := cards[i].CoverPhotoID
		if coverID == nil {
			var first struct{ PhotoID int64 }
			_ = a.DB.WithContext(ctx).Table("collection_photos cp").
				Select("cp.photo_id").
				Joins("JOIN photos p ON p.id = cp.photo_id").
				Where("cp.collection_id = ? AND p.review_status = ?", cards[i].ID, "approved").
				Order("cp.position, cp.photo_id").Limit(1).Scan(&first).Error
			if first.PhotoID > 0 {
				coverID = &first.PhotoID
			}
		}
		if coverID != nil {
			var p model.Photo
			if err := a.DB.WithContext(ctx).Select("thumb_path, medium_path").First(&p, *coverID).Error; err == nil {
				cards[i].CoverURL = a.Media.PublicURL(p.ThumbPath)
				if cards[i].CoverURL == "" {
					cards[i].CoverURL = a.Media.PublicURL(p.MediumPath)
				}
			}
		}
	}
	return cards, nil
}

func (a *App) collectionPhotos(ctx context.Context, collectionID int64) ([]PhotoCard, error) {
	if a.DB == nil {
		return nil, nil
	}
	var photos []model.Photo
	err := a.DB.WithContext(ctx).Model(&model.Photo{}).Select("photos.*").
		Joins("JOIN collection_photos cp ON cp.photo_id = photos.id").
		Where("cp.collection_id = ? AND photos.review_status = ?", collectionID, "approved").
		Order("cp.position, cp.photo_id").Find(&photos).Error
	if err != nil {
		return nil, fmt.Errorf("查询专题照片失败：%w", err)
	}
	return a.toPhotoCards(photos), nil
}

func searchTerms(query string) []string {
	fields := strings.Fields(query)
	if len(fields) > maxSearchTerms {
		fields = fields[:maxSearchTerms]
	}
	terms := make([]string, 0, len(fields))
	for _, field := range fields {
		if field = strings.TrimSpace(field); field != "" {
			terms = append(terms, truncateRunes(field, maxSearchTermLen))
		}
	}
	return terms
}

func truncateRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max])
}

func escapeLike(term string) string {
	term = strings.ReplaceAll(term, `\`, `\\`)
	term = strings.ReplaceAll(term, "%", `\%`)
	term = strings.ReplaceAll(term, "_", `\_`)
	return term
}
