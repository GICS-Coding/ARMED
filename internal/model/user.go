// Package model 定义与数据库表一一对应的实体。骨架阶段仅包含字段，不含业务方法。
package model

import "time"

// User 对应 users 表。
type User struct {
	ID           int64     `gorm:"primaryKey"`
	Email        string    `gorm:"size:254;not null"`
	PasswordHash string    `gorm:"column:password_hash;not null"`
	DisplayName  string    `gorm:"column:display_name;size:100;not null;default:''"`
	Role         string    `gorm:"size:32;not null"`
	IsActive     bool      `gorm:"column:is_active;not null;default:true"`
	CreatedAt    time.Time `gorm:"column:created_at"`
	UpdatedAt    time.Time `gorm:"column:updated_at"`
}

// TableName 指定表名。
func (User) TableName() string { return "users" }
