package model

import (
	"encoding/json"
	"time"
)

// Photo 对应 photos 表：真兵实拍照，最小内容单元。
type Photo struct {
	ID             int64           `gorm:"primaryKey"`
	Title          string          `gorm:"size:255;not null"`
	Description    string          `gorm:"not null;default:''"`
	SourceID       int64           `gorm:"column:source_id;not null"`
	UploaderID     *int64          `gorm:"column:uploader_id"`
	Country        string          `gorm:"size:100;not null;default:''"`
	ServiceBranch  string          `gorm:"column:service_branch;size:100;not null;default:''"`
	Era            string          `gorm:"size:100;not null;default:''"`
	Scene          string          `gorm:"size:100;not null;default:''"`
	TrustLevel     string          `gorm:"column:trust_level;size:32;not null;default:'unknown'"`
	ReviewStatus   string          `gorm:"column:review_status;size:32;not null;default:'pending'"`
	Featured       bool            `gorm:"not null;default:false"`
	EXIFStripped   bool            `gorm:"column:exif_stripped;not null;default:false"`
	OriginalPath   string          `gorm:"column:original_path;not null;default:''"`
	OriginalWidth  int             `gorm:"column:original_width;not null;default:0"`
	OriginalHeight int             `gorm:"column:original_height;not null;default:0"`
	ThumbPath      string          `gorm:"column:thumb_path;not null;default:''"`
	MediumPath     string          `gorm:"column:medium_path;not null;default:''"`
	Boxes          json.RawMessage `gorm:"type:jsonb"`
	Metadata       json.RawMessage `gorm:"type:jsonb"`
	PublishedAt    *time.Time      `gorm:"column:published_at"`
	CreatedAt      time.Time       `gorm:"column:created_at"`
	UpdatedAt      time.Time       `gorm:"column:updated_at"`
}

// TableName 指定表名。
func (Photo) TableName() string { return "photos" }
