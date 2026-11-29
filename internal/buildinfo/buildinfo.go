// Package buildinfo 保存构建期注入的版本信息。
package buildinfo

import "fmt"

var (
	// Version 由 -ldflags 注入，如 v0.1.0。
	Version = "dev"
	// Commit 由 -ldflags 注入，短 commit 哈希。
	Commit = "none"
	// BuildTime 由 -ldflags 注入，UTC 构建时间。
	BuildTime = "unknown"
)

// String 返回可读的版本字符串。
func String() string {
	return fmt.Sprintf("armed %s (commit %s, built %s)", Version, Commit, BuildTime)
}
