package config

import (
	"strings"
	"testing"
	"time"
)

func setValidEnv(t *testing.T) {
	t.Helper()
	t.Setenv("ARMED_ENV", "development")
	t.Setenv("ARMED_HTTP_ADDR", "127.0.0.1:8080")
	t.Setenv("ARMED_BASE_URL", "http://127.0.0.1:8080")
	t.Setenv("ARMED_DATABASE_URL", "postgres://armed:secret@127.0.0.1:5432/armed?sslmode=disable")
	t.Setenv("ARMED_JWT_SECRET", strings.Repeat("x", 32))
	t.Setenv("ARMED_JWT_TTL", "24h")
	t.Setenv("ARMED_COOKIE_SECURE", "false")
	t.Setenv("ARMED_MEDIA_ROOT", t.TempDir())
	t.Setenv("ARMED_MEDIA_URL_PREFIX", "/media")
	t.Setenv("ARMED_ADMIN_EMAIL", "")
	t.Setenv("ARMED_ADMIN_PASSWORD", "")
	t.Setenv("ARMED_TRUSTED_PROXIES", "127.0.0.1")
	t.Setenv("ARMED_MAX_BODY_BYTES", "1048576")
	t.Setenv("ARMED_AUTO_MIGRATE", "false")
	t.Setenv("ARMED_DEV", "false")
	t.Setenv("ARMED_SHUTDOWN_TIMEOUT", "15s")
	t.Setenv("ARMED_LOG_LEVEL", "info")
}

func TestLoadDefaults(t *testing.T) {
	setValidEnv(t)
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() 返回错误：%v", err)
	}
	if cfg.JWTTTL != 24*time.Hour {
		t.Errorf("JWTTTL = %v，期望 24h", cfg.JWTTTL)
	}
	if cfg.MediaURLPrefix != "/media" {
		t.Errorf("MediaURLPrefix = %q，期望 /media", cfg.MediaURLPrefix)
	}
	if cfg.MaxBodyBytes != 1<<20 {
		t.Errorf("MaxBodyBytes = %d，期望 1048576", cfg.MaxBodyBytes)
	}
	if cfg.IsProduction() {
		t.Error("development 环境不应识别为 production")
	}
}

func TestLoadNormalizesMediaPrefix(t *testing.T) {
	setValidEnv(t)
	t.Setenv("ARMED_MEDIA_URL_PREFIX", "/media/")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() 返回错误：%v", err)
	}
	if cfg.MediaURLPrefix != "/media" {
		t.Errorf("MediaURLPrefix = %q，期望 /media", cfg.MediaURLPrefix)
	}
}

func TestLoadRequiresDatabaseURL(t *testing.T) {
	setValidEnv(t)
	t.Setenv("ARMED_DATABASE_URL", "")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "ARMED_DATABASE_URL") {
		t.Fatalf("期望 ARMED_DATABASE_URL 错误，实际：%v", err)
	}
}

func TestLoadRejectsShortJWTSecret(t *testing.T) {
	setValidEnv(t)
	t.Setenv("ARMED_JWT_SECRET", "short")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "ARMED_JWT_SECRET") {
		t.Fatalf("期望 ARMED_JWT_SECRET 错误，实际：%v", err)
	}
}

func TestLoadRequiresAdminPair(t *testing.T) {
	setValidEnv(t)
	t.Setenv("ARMED_ADMIN_EMAIL", "admin@example.com")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "同时设置") {
		t.Fatalf("期望管理员配置成对错误，实际：%v", err)
	}
}

func TestLoadRejectsShortAdminPassword(t *testing.T) {
	setValidEnv(t)
	t.Setenv("ARMED_ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ARMED_ADMIN_PASSWORD", "short")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "至少需要 12") {
		t.Fatalf("期望管理员密码长度错误，实际：%v", err)
	}
}

func TestLoadDatabaseURL(t *testing.T) {
	t.Setenv("ARMED_DATABASE_URL", "postgres://armed@127.0.0.1/armed")
	if _, err := LoadDatabaseURL(); err != nil {
		t.Fatalf("合法连接串返回错误：%v", err)
	}
	t.Setenv("ARMED_DATABASE_URL", "")
	if _, err := LoadDatabaseURL(); err == nil {
		t.Fatal("空连接串应返回错误")
	}
	t.Setenv("ARMED_DATABASE_URL", "mysql://armed@127.0.0.1/armed")
	if _, err := LoadDatabaseURL(); err == nil {
		t.Fatal("非 PostgreSQL 连接串应返回错误")
	}
}
