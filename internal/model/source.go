package model

import "time"

// Source 对应 sources 表：来源卡。照片必须绑定来源卡。
type Source struct {
	ID         int64     `gorm:"primaryKey"`
	SourceType string    `gorm:"column:source_type;size:32;not null"`
	Title      string    `gorm:"size:255;not null"`
	URL        string    `gorm:"column:url"`
	Statement  string    `gorm:"not null;default:''"`
	CreatedBy  *int64    `gorm:"column:created_by"`
	CreatedAt  time.Time `gorm:"column:created_at"`
	UpdatedAt  time.Time `gorm:"column:updated_at"`
}

// TableName 指定表名。
func (Source) TableName() string { return "sources" }
