package model

import "time"

// Tag 对应 tags 表。
type Tag struct {
	ID        int64     `gorm:"primaryKey"`
	Name      string    `gorm:"size:100;not null"`
	Category  string    `gorm:"size:100;not null;default:''"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

// TableName 指定表名。
func (Tag) TableName() string { return "tags" }

// PhotoTag 对应 photo_tags 关联表。
type PhotoTag struct {
	PhotoID int64 `gorm:"column:photo_id;primaryKey"`
	TagID   int64 `gorm:"column:tag_id;primaryKey"`
}

// TableName 指定表名。
func (PhotoTag) TableName() string { return "photo_tags" }

// ItemTag 对应 item_tags 关联表。
type ItemTag struct {
	ItemID int64 `gorm:"column:item_id;primaryKey"`
	TagID  int64 `gorm:"column:tag_id;primaryKey"`
}

// TableName 指定表名。
func (ItemTag) TableName() string { return "item_tags" }
