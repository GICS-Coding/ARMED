// Package bootstrap 处理首次启动时的基础数据初始化。
package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/GICS-Coding/armed/internal/auth"
	"github.com/GICS-Coding/armed/internal/config"
	"github.com/GICS-Coding/armed/internal/model"
	"gorm.io/gorm"
)

// EnsureAdmin 根据 ARMED_ADMIN_EMAIL / ARMED_ADMIN_PASSWORD 幂等创建管理员。
// 未配置时仅记录警告，不影响启动；已存在时不会修改密码。
func EnsureAdmin(ctx context.Context, db *gorm.DB, log *slog.Logger, cfg *config.Config) error {
	if cfg.AdminEmail == "" {
		log.Warn("未配置 ARMED_ADMIN_EMAIL / ARMED_ADMIN_PASSWORD，跳过初始管理员创建")
		return nil
	}
	if db == nil {
		return errors.New("数据库未就绪，无法创建初始管理员")
	}

	email := strings.ToLower(strings.TrimSpace(cfg.AdminEmail))
	var existing model.User
	err := db.WithContext(ctx).Where("lower(email) = ?", email).First(&existing).Error
	switch {
	case err == nil:
		log.Info("管理员账号已存在，跳过创建", "email", email)
		return nil
	case !errors.Is(err, gorm.ErrRecordNotFound):
		return fmt.Errorf("查询管理员账号失败：%w", err)
	}

	hash, err := auth.HashPassword(cfg.AdminPassword)
	if err != nil {
		return fmt.Errorf("生成管理员密码哈希失败：%w", err)
	}
	admin := model.User{
		Email:        email,
		PasswordHash: hash,
		DisplayName:  "管理员",
		Role:         string(auth.RoleAdmin),
		IsActive:     true,
	}
	if err := db.WithContext(ctx).Create(&admin).Error; err != nil {
		return fmt.Errorf("创建管理员账号失败：%w", err)
	}
	log.Info("已创建初始管理员账号", "email", email)
	return nil
}
