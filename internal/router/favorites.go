package router

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/GICS-Coding/armed/internal/auth"
	"github.com/GICS-Coding/armed/internal/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm/clause"
)

var favoriteListSet = map[string]bool{
	"look_reference": true, "pending_research": true, "comparison": true,
}

type favoritesView struct {
	List   string
	Photos []PhotoCard
	Items  []model.Item
}

func validFavoriteList(v string) string {
	v = strings.TrimSpace(v)
	if favoriteListSet[v] {
		return v
	}
	return "look_reference"
}

func (a *App) favorites(c *gin.Context) {
	claims := auth.ClaimsFrom(c)
	if claims == nil || a.DB == nil {
		c.Redirect(http.StatusFound, "/login?next=%2Ffavorites")
		return
	}
	userID, err := claims.UserID()
	if err != nil {
		c.Redirect(http.StatusFound, "/login")
		return
	}
	list := validFavoriteList(c.Query("list"))
	ctx := c.Request.Context()

	var photos []model.Photo
	if err := a.DB.WithContext(ctx).Model(&model.Photo{}).
		Select("photos.*").
		Joins("JOIN favorites f ON f.target_id = photos.id AND f.target_type = 'photo'").
		Where("f.user_id = ? AND f.list_name = ? AND photos.review_status = ?", userID, list, "approved").
		Order("f.created_at DESC").Find(&photos).Error; err != nil {
		a.renderFailure(c, "收藏夹不可用", err)
		return
	}
	var items []model.Item
	if err := a.DB.WithContext(ctx).Model(&model.Item{}).
		Select("items.*").
		Joins("JOIN favorites f ON f.target_id = items.id AND f.target_type = 'item'").
		Where("f.user_id = ? AND f.list_name = ?", userID, list).
		Order("f.created_at DESC").Find(&items).Error; err != nil {
		a.renderFailure(c, "收藏夹不可用", err)
		return
	}

	data := a.pageData(c, "收藏夹", "favorites")
	switch c.Query("saved") {
	case "1":
		data.Notice = "已加入收藏"
	case "removed":
		data.Notice = "已移出收藏"
	}
	data.Data = map[string]any{
		"View": favoritesView{List: list, Photos: a.toPhotoCards(photos), Items: items},
	}
	a.Renderer.Render(c, "favorites", http.StatusOK, data)
}

func (a *App) favoriteToggle(c *gin.Context) {
	claims := auth.ClaimsFrom(c)
	if claims == nil || a.DB == nil {
		c.Redirect(http.StatusFound, "/login")
		return
	}
	userID, err := claims.UserID()
	if err != nil {
		c.Redirect(http.StatusFound, "/login")
		return
	}
	targetType := strings.TrimSpace(c.PostForm("target_type"))
	if targetType != "photo" && targetType != "item" {
		a.renderFailure(c, "收藏失败", errors.New("收藏对象类型无效"))
		return
	}
	targetID, err := strconv.ParseInt(c.PostForm("target_id"), 10, 64)
	if err != nil || targetID <= 0 {
		a.renderFailure(c, "收藏失败", errors.New("收藏对象无效"))
		return
	}
	list := validFavoriteList(c.PostForm("list_name"))
	next := safeNext(c.PostForm("next"))
	if next == "/" {
		next = "/favorites?list=" + list
	}

	ctx := c.Request.Context()
	if targetType == "photo" {
		var photo model.Photo
		if err := a.DB.WithContext(ctx).First(&photo, targetID).Error; err != nil {
			a.renderFailure(c, "收藏失败", err)
			return
		}
		owner := photo.UploaderID != nil && *photo.UploaderID == userID
		if photo.ReviewStatus != "approved" && !owner && !isReviewer(claims) {
			c.String(http.StatusNotFound, "照片不存在")
			return
		}
	} else {
		var item model.Item
		if err := a.DB.WithContext(ctx).First(&item, targetID).Error; err != nil {
			a.renderFailure(c, "收藏失败", err)
			return
		}
	}

	action := strings.TrimSpace(c.PostForm("action"))
	if action == "remove" {
		if err := a.DB.WithContext(ctx).
			Where("user_id = ? AND target_type = ? AND target_id = ? AND list_name = ?", userID, targetType, targetID, list).
			Delete(&model.Favorite{}).Error; err != nil {
			a.renderFailure(c, "取消收藏失败", err)
			return
		}
		redirectWithSeparator(c, next, "removed=1")
		return
	}
	fav := model.Favorite{UserID: userID, TargetType: targetType, TargetID: targetID, ListName: list}
	if err := a.DB.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&fav).Error; err != nil {
		a.renderFailure(c, "收藏失败", err)
		return
	}
	redirectWithSeparator(c, next, "saved=1")
}

func isReviewer(claims *auth.Claims) bool {
	return claims != nil && (claims.Role == "reviewer" || claims.Role == "admin")
}

func redirectWithSeparator(c *gin.Context, target, query string) {
	sep := "?"
	if strings.Contains(target, "?") {
		sep = "&"
	}
	c.Redirect(http.StatusFound, target+sep+query)
}
