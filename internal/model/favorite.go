package model

import "time"

// Favorite 对应 favorites 表：多清单收藏。
type Favorite struct {
	ID         int64     `gorm:"primaryKey"`
	UserID     int64     `gorm:"column:user_id;not null"`
	TargetType string    `gorm:"column:target_type;size:16;not null"`
	TargetID   int64     `gorm:"column:target_id;not null"`
	ListName   string    `gorm:"column:list_name;size:32;not null;default:'look_reference'"`
	CreatedAt  time.Time `gorm:"column:created_at"`
}

// TableName 指定表名。
func (Favorite) TableName() string { return "favorites" }
