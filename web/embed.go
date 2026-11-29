// Package web 内嵌 HTML 模板与静态资源。
package web

import "embed"

// FS 包含 templates 与 static 目录，随二进制发布。
//
//go:embed templates static
var FS embed.FS
