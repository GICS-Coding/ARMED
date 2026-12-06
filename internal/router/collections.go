package router

import (
	"errors"
	"net/http"

	"github.com/GICS-Coding/armed/internal/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func (a *App) collectionsPage(c *gin.Context) {
	cards, err := a.collectionCards(c.Request.Context(), 60)
	if err != nil {
		a.renderFailure(c, "专题不可用", err)
		return
	}
	data := a.pageData(c, "专题", "collections")
	data.Data = map[string]any{"Collections": cards}
	a.Renderer.Render(c, "collections", http.StatusOK, data)
}

func (a *App) collectionDetail(c *gin.Context) {
	id, ok := parseID(c.Param("id"))
	if !ok {
		a.notFound(c)
		return
	}
	if a.DB == nil {
		a.notFound(c)
		return
	}
	var collection model.Collection
	err := a.DB.WithContext(c.Request.Context()).First(&collection, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			a.notFound(c)
			return
		}
		a.renderFailure(c, "专题不可用", err)
		return
	}
	photos, err := a.collectionPhotos(c.Request.Context(), id)
	if err != nil {
		a.renderFailure(c, "专题不可用", err)
		return
	}
	data := a.pageData(c, collection.Title, "collections")
	data.Data = map[string]any{"Collection": collection, "Photos": photos}
	a.Renderer.Render(c, "collection_detail", http.StatusOK, data)
}
