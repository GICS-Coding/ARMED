package model

import "time"

// Ad 对应 ads 表：广告位，与内容审核分离。
type Ad struct {
	ID            int64      `gorm:"primaryKey"`
	Advertiser    string     `gorm:"size:255;not null"`
	Qualification string     `gorm:"not null;default:''"`
	LandingURL    string     `gorm:"column:landing_url;not null"`
	ImagePath     string     `gorm:"column:image_path;not null;default:''"`
	Placement     string     `gorm:"size:64;not null;default:'plaza'"`
	StartsAt      *time.Time `gorm:"column:starts_at"`
	EndsAt        *time.Time `gorm:"column:ends_at"`
	Status        string     `gorm:"size:32;not null;default:'pending'"`
	ReviewedBy    *int64     `gorm:"column:reviewed_by"`
	CreatedAt     time.Time  `gorm:"column:created_at"`
	UpdatedAt     time.Time  `gorm:"column:updated_at"`
}

// TableName 指定表名。
func (Ad) TableName() string { return "ads" }
