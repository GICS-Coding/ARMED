// Package logging 初始化结构化日志。
package logging

import (
	"log/slog"
	"os"

	"github.com/GICS-Coding/armed/internal/config"
)

// New 根据配置创建 JSON 日志并设为全局默认 logger。
func New(cfg *config.Config) *slog.Logger {
	level := slog.LevelInfo
	switch cfg.LogLevel {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}
	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})
	logger := slog.New(handler)
	slog.SetDefault(logger)
	return logger
}
