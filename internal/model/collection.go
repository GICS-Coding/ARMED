package model

import "time"

// Collection 对应 collections 表：专题策展。
type Collection struct {
	ID           int64     `gorm:"primaryKey"`
	Title        string    `gorm:"size:255;not null"`
	Description  string    `gorm:"not null;default:''"`
	CoverPhotoID *int64    `gorm:"column:cover_photo_id"`
	CreatedBy    *int64    `gorm:"column:created_by"`
	CreatedAt    time.Time `gorm:"column:created_at"`
	UpdatedAt    time.Time `gorm:"column:updated_at"`
}

// TableName 指定表名。
func (Collection) TableName() string { return "collections" }

// CollectionPhoto 对应 collection_photos 关联表。
type CollectionPhoto struct {
	CollectionID int64 `gorm:"column:collection_id;primaryKey"`
	PhotoID      int64 `gorm:"column:photo_id;primaryKey"`
	Position     int   `gorm:"column:position;not null;default:0"`
}

// TableName 指定表名。
func (CollectionPhoto) TableName() string { return "collection_photos" }
