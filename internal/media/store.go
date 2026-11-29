// Package media 定义媒体存储接口与本地磁盘实现。
package media

import (
	"context"
	"io"
)

// Kind 是媒体文件类别。
type Kind string

const (
	// KindOriginal 原图，仅内网/授权访问，不对外公开。
	KindOriginal Kind = "originals"
	// KindThumb 缩略图，可公网读取。
	KindThumb Kind = "thumbs"
	// KindMedium 中等尺寸图，可公网读取。
	KindMedium Kind = "medium"
)

// Valid 判断类别是否受支持。
func (k Kind) Valid() bool {
	switch k {
	case KindOriginal, KindThumb, KindMedium:
		return true
	default:
		return false
	}
}

// Public 表示该类别是否允许通过 Caddy 公开读取。
func (k Kind) Public() bool {
	return k == KindThumb || k == KindMedium
}

// Store 抽象媒体存储，未来可新增 S3 驱动而不改动业务层。
type Store interface {
	// Save 保存文件并返回斜杠分隔的相对路径。调用方须自行限制读取大小。
	Save(ctx context.Context, kind Kind, photoID int64, ext string, r io.Reader) (relPath string, err error)
	// Open 打开相对路径对应的文件。
	Open(ctx context.Context, relPath string) (io.ReadSeekCloser, error)
	// Delete 删除相对路径对应的文件；不存在时视为成功。
	Delete(ctx context.Context, relPath string) error
	// PublicURL 返回可公开访问的 URL；非公开类别返回空字符串。
	PublicURL(relPath string) string
}
