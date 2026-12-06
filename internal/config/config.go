// Package config 负责从环境变量加载并校验 ARMED 的运行配置。
package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config 是应用的完整运行配置。
type Config struct {
	Env             string
	HTTPAddr        string
	BaseURL         *url.URL
	DatabaseURL     string
	JWTSecret       string
	JWTTTL          time.Duration
	CookieSecure    bool
	MediaRoot       string
	MediaURLPrefix  string
	AdminEmail      string
	AdminPassword   string
	TrustedProxies  []string
	MaxBodyBytes    int64
	MaxUploadBytes  int64
	AutoMigrate     bool
	Dev             bool
	ShutdownTimeout time.Duration
	LogLevel        string
}

// Load 读取并校验环境变量配置。
func Load() (*Config, error) {
	baseRaw := getenv("ARMED_BASE_URL", "http://127.0.0.1:8080")
	baseURL, err := url.Parse(baseRaw)
	if err != nil {
		return nil, fmt.Errorf("配置错误：ARMED_BASE_URL 不是合法 URL：%w", err)
	}

	cfg := &Config{
		Env:            strings.ToLower(getenv("ARMED_ENV", "development")),
		HTTPAddr:       getenv("ARMED_HTTP_ADDR", "127.0.0.1:8080"),
		BaseURL:        baseURL,
		DatabaseURL:    strings.TrimSpace(os.Getenv("ARMED_DATABASE_URL")),
		JWTSecret:      os.Getenv("ARMED_JWT_SECRET"),
		MediaRoot:      getenv("ARMED_MEDIA_ROOT", "/srv/armed/media"),
		MediaURLPrefix: "/" + strings.Trim(strings.TrimSpace(getenv("ARMED_MEDIA_URL_PREFIX", "/media")), "/"),
		AdminEmail:     strings.TrimSpace(os.Getenv("ARMED_ADMIN_EMAIL")),
		AdminPassword:  os.Getenv("ARMED_ADMIN_PASSWORD"),
		LogLevel:       strings.ToLower(getenv("ARMED_LOG_LEVEL", "info")),
	}

	if cfg.JWTTTL, err = getDuration("ARMED_JWT_TTL", 24*time.Hour); err != nil {
		return nil, err
	}
	if cfg.CookieSecure, err = getBool("ARMED_COOKIE_SECURE", false); err != nil {
		return nil, err
	}
	if cfg.MaxBodyBytes, err = getInt64("ARMED_MAX_BODY_BYTES", 1<<20); err != nil {
		return nil, err
	}
	if cfg.MaxUploadBytes, err = getInt64("ARMED_MAX_UPLOAD_BYTES", 16<<20); err != nil {
		return nil, err
	}
	if cfg.AutoMigrate, err = getBool("ARMED_AUTO_MIGRATE", false); err != nil {
		return nil, err
	}
	if cfg.Dev, err = getBool("ARMED_DEV", false); err != nil {
		return nil, err
	}
	if cfg.ShutdownTimeout, err = getDuration("ARMED_SHUTDOWN_TIMEOUT", 15*time.Second); err != nil {
		return nil, err
	}
	cfg.TrustedProxies = splitList(getenv("ARMED_TRUSTED_PROXIES", "127.0.0.1"))

	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// LoadDatabaseURL 仅读取并校验数据库连接串，供迁移子命令使用。
func LoadDatabaseURL() (string, error) {
	dsn := strings.TrimSpace(os.Getenv("ARMED_DATABASE_URL"))
	if dsn == "" {
		return "", fmt.Errorf("未设置 ARMED_DATABASE_URL")
	}
	u, err := url.Parse(dsn)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return "", fmt.Errorf("ARMED_DATABASE_URL 必须为 postgres:// 或 postgresql:// 连接串")
	}
	return dsn, nil
}

// IsProduction 表示当前是否生产环境。
func (c *Config) IsProduction() bool {
	return c.Env == "production"
}

func (c *Config) validate() error {
	if c.Env != "development" && c.Env != "production" {
		return fmt.Errorf("配置错误：ARMED_ENV 只能是 development 或 production，当前为 %q", c.Env)
	}
	if c.HTTPAddr == "" {
		return fmt.Errorf("配置错误：ARMED_HTTP_ADDR 不能为空")
	}
	if c.DatabaseURL == "" {
		return fmt.Errorf("配置错误：必须设置 ARMED_DATABASE_URL")
	}
	u, err := url.Parse(c.DatabaseURL)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return fmt.Errorf("配置错误：ARMED_DATABASE_URL 必须为 postgres:// 或 postgresql:// 连接串")
	}
	if len(c.JWTSecret) < 32 {
		return fmt.Errorf("配置错误：ARMED_JWT_SECRET 至少需要 32 个字节（当前 %d）", len(c.JWTSecret))
	}
	if c.BaseURL == nil || (c.BaseURL.Scheme != "http" && c.BaseURL.Scheme != "https") || c.BaseURL.Host == "" {
		return fmt.Errorf("配置错误：ARMED_BASE_URL 必须是带主机名的 http/https 地址")
	}
	if c.JWTTTL <= 0 {
		return fmt.Errorf("配置错误：ARMED_JWT_TTL 必须大于 0")
	}
	if c.MediaRoot == "" {
		return fmt.Errorf("配置错误：ARMED_MEDIA_ROOT 不能为空")
	}
	if c.MediaURLPrefix == "/" {
		return fmt.Errorf("配置错误：ARMED_MEDIA_URL_PREFIX 不能为根路径 /")
	}
	hasEmail := c.AdminEmail != ""
	hasPassword := c.AdminPassword != ""
	if hasEmail != hasPassword {
		return fmt.Errorf("配置错误：ARMED_ADMIN_EMAIL 与 ARMED_ADMIN_PASSWORD 必须同时设置或同时留空")
	}
	if hasEmail {
		if !strings.Contains(c.AdminEmail, "@") {
			return fmt.Errorf("配置错误：ARMED_ADMIN_EMAIL 不是合法邮箱地址")
		}
		if len(c.AdminPassword) < 12 {
			return fmt.Errorf("配置错误：ARMED_ADMIN_PASSWORD 至少需要 12 个字符")
		}
	}
	if len(c.TrustedProxies) == 0 {
		return fmt.Errorf("配置错误：ARMED_TRUSTED_PROXIES 至少需要一个地址")
	}
	if c.MaxBodyBytes < 1024 {
		return fmt.Errorf("配置错误：ARMED_MAX_BODY_BYTES 不能小于 1024")
	}
	if c.MaxUploadBytes < c.MaxBodyBytes {
		return fmt.Errorf("配置错误：ARMED_MAX_UPLOAD_BYTES 不能小于 ARMED_MAX_BODY_BYTES")
	}
	if c.ShutdownTimeout <= 0 {
		return fmt.Errorf("配置错误：ARMED_SHUTDOWN_TIMEOUT 必须大于 0")
	}
	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("配置错误：ARMED_LOG_LEVEL 只能是 debug/info/warn/error，当前为 %q", c.LogLevel)
	}
	return nil
}

func getenv(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func getBool(key string, def bool) (bool, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return def, nil
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return def, fmt.Errorf("配置错误：%s 必须是 true/false，当前为 %q", key, raw)
	}
	return v, nil
}

func getDuration(key string, def time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return def, nil
	}
	v, err := time.ParseDuration(raw)
	if err != nil {
		return def, fmt.Errorf("配置错误：%s 必须是合法时长（如 24h），当前为 %q", key, raw)
	}
	return v, nil
}

func getInt64(key string, def int64) (int64, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return def, nil
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return def, fmt.Errorf("配置错误：%s 必须是整数，当前为 %q", key, raw)
	}
	return v, nil
}

func splitList(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
