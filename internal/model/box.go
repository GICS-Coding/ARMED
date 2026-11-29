package model

import (
	"encoding/json"
	"time"
)

// PhotoItemBox 对应 photo_item_boxes 表：方框坐标按照片原始尺寸的百分比存储。
type PhotoItemBox struct {
	ID        int64           `gorm:"primaryKey"`
	PhotoID   int64           `gorm:"column:photo_id;not null"`
	ItemID    int64           `gorm:"column:item_id;not null"`
	X         float64         `gorm:"type:numeric(6,3);not null"`
	Y         float64         `gorm:"type:numeric(6,3);not null"`
	W         float64         `gorm:"type:numeric(6,3);not null"`
	H         float64         `gorm:"type:numeric(6,3);not null"`
	Note      string          `gorm:"not null;default:''"`
	Status    string          `gorm:"size:32;not null;default:'pending_research'"`
	Meta      json.RawMessage `gorm:"type:jsonb"`
	CreatedBy *int64          `gorm:"column:created_by"`
	CreatedAt time.Time       `gorm:"column:created_at"`
	UpdatedAt time.Time       `gorm:"column:updated_at"`
}

// TableName 指定表名。
func (PhotoItemBox) TableName() string { return "photo_item_boxes" }
