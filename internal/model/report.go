package model

import "time"

// Report 对应 reports 表：内容举报。
type Report struct {
	ID         int64      `gorm:"primaryKey"`
	TargetType string     `gorm:"column:target_type;size:16;not null"`
	TargetID   int64      `gorm:"column:target_id;not null"`
	Reason     string     `gorm:"size:100;not null"`
	Detail     string     `gorm:"not null;default:''"`
	ReporterID *int64     `gorm:"column:reporter_id"`
	Status     string     `gorm:"size:32;not null;default:'pending'"`
	HandledBy  *int64     `gorm:"column:handled_by"`
	HandledAt  *time.Time `gorm:"column:handled_at"`
	CreatedAt  time.Time  `gorm:"column:created_at"`
}

// TableName 指定表名。
func (Report) TableName() string { return "reports" }
