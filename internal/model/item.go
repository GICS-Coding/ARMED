package model

import (
	"encoding/json"
	"time"
)

// Item 对应 items 表：单品档案。
type Item struct {
	ID             int64           `gorm:"primaryKey"`
	Name           string          `gorm:"size:255;not null"`
	Category       string          `gorm:"size:100;not null"`
	ModelName      string          `gorm:"column:model;size:255;not null;default:''"`
	Manufacturer   string          `gorm:"size:255;not null;default:''"`
	Purchaser      string          `gorm:"size:255;not null;default:''"`
	Country        string          `gorm:"size:100;not null;default:''"`
	Era            string          `gorm:"size:100;not null;default:''"`
	IssueType      string          `gorm:"column:issue_type;size:32;not null"`
	Authenticity   string          `gorm:"size:32;not null;default:'unknown'"`
	ResearchStatus string          `gorm:"column:research_status;size:32;not null;default:'pending'"`
	Metadata       json.RawMessage `gorm:"type:jsonb"`
	CreatedBy      *int64          `gorm:"column:created_by"`
	CreatedAt      time.Time       `gorm:"column:created_at"`
	UpdatedAt      time.Time       `gorm:"column:updated_at"`
}

// TableName 指定表名。
func (Item) TableName() string { return "items" }
