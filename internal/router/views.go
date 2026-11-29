package router

import (
	"context"
	"fmt"
	"strings"

	"github.com/GICS-Coding/armed/internal/model"
)

// PhotoCard 是图库展示所需的精简字段。
type PhotoCard struct {
	ID            int64
	Title         string
	Country       string
	ServiceBranch string
	Era           string
	ThumbURL      string
}

const (
	maxSearchTerms   = 8
	maxSearchTermLen = 64
)

// approvedPhotos 查询已发布照片；query 支持空格分隔的多关键词（AND 语义）。
func (a *App) approvedPhotos(ctx context.Context, query string) ([]PhotoCard, error) {
	if a.DB == nil {
		return nil, nil
	}
	db := a.DB.WithContext(ctx).Model(&model.Photo{}).Where("review_status = ?", "approved")
	for _, term := range searchTerms(query) {
		like := "%" + escapeLike(term) + "%"
		db = db.Where(
			`(title ILIKE ? ESCAPE '\' OR description ILIKE ? ESCAPE '\' OR country ILIKE ? ESCAPE '\' `+
				`OR service_branch ILIKE ? ESCAPE '\' OR era ILIKE ? ESCAPE '\' OR scene ILIKE ? ESCAPE '\')`,
			like, like, like, like, like, like,
		)
	}

	var photos []model.Photo
	if err := db.Order("published_at DESC NULLS LAST, id DESC").Limit(60).Find(&photos).Error; err != nil {
		return nil, fmt.Errorf("查询照片失败：%w", err)
	}

	cards := make([]PhotoCard, 0, len(photos))
	for _, p := range photos {
		card := PhotoCard{
			ID:            p.ID,
			Title:         p.Title,
			Country:       p.Country,
			ServiceBranch: p.ServiceBranch,
			Era:           p.Era,
		}
		if a.Media != nil {
			card.ThumbURL = a.Media.PublicURL(p.ThumbPath)
		}
		cards = append(cards, card)
	}
	return cards, nil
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
