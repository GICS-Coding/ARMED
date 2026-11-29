package model

import (
	"encoding/json"
	"time"
)

// Revision 对应 revisions 表：修订留痕。
type Revision struct {
	ID           int64           `gorm:"primaryKey"`
	ObjectType   string          `gorm:"column:object_type;size:32;not null"`
	ObjectID     int64           `gorm:"column:object_id;not null"`
	Field        string          `gorm:"size:100;not null"`
	OldValue     json.RawMessage `gorm:"column:old_value;type:jsonb"`
	NewValue     json.RawMessage `gorm:"column:new_value;type:jsonb"`
	SubmittedBy  *int64          `gorm:"column:submitted_by"`
	ReviewStatus string          `gorm:"column:review_status;size:32;not null;default:'pending'"`
	ReviewerID   *int64          `gorm:"column:reviewer_id"`
	ReviewedAt   *time.Time      `gorm:"column:reviewed_at"`
	CreatedAt    time.Time       `gorm:"column:created_at"`
}

// TableName 指定表名。
func (Revision) TableName() string { return "revisions" }
