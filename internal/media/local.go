package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

var allowedExt = map[string]string{
	"jpg":  ".jpg",
	"jpeg": ".jpg",
	"png":  ".png",
}

// Local 是基于本地磁盘的媒体存储实现。
type Local struct {
	root      string
	urlPrefix string
	now       func() time.Time
}

// NewLocal 创建本地媒体存储并确保目录存在。
func NewLocal(root, urlPrefix string) (*Local, error) {
	if strings.TrimSpace(root) == "" {
		return nil, errors.New("媒体根目录不能为空")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("解析媒体根目录失败：%w", err)
	}
	// 媒体根目录只作为容器，需要可被 Caddy 遍历；原图子目录单独收紧。
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, fmt.Errorf("创建媒体根目录失败：%w", err)
	}
	if err := os.Chmod(abs, 0o755); err != nil {
		return nil, fmt.Errorf("设置媒体根目录权限失败：%w", err)
	}
	prefix := "/" + strings.Trim(strings.TrimSpace(urlPrefix), "/")
	if prefix == "/" {
		prefix = "/media"
	}
	local := &Local{root: abs, urlPrefix: prefix, now: time.Now}
	for _, kind := range []Kind{KindOriginal, KindThumb, KindMedium} {
		if err := local.ensureDir(filepath.Join(abs, string(kind)), kindDirMode(kind)); err != nil {
			return nil, fmt.Errorf("创建媒体目录 %s 失败：%w", kind, err)
		}
	}
	if err := local.ensureDir(filepath.Join(abs, ".tmp"), 0o750); err != nil {
		return nil, fmt.Errorf("创建媒体临时目录失败：%w", err)
	}
	return local, nil
}

func kindDirMode(kind Kind) os.FileMode {
	if kind.Public() {
		return 0o755
	}
	return 0o750
}

// ensureDir 创建目录并显式修正权限，避免 systemd UMask=0027 收紧公开图片目录。
func (l *Local) ensureDir(dir string, mode os.FileMode) error {
	if err := os.MkdirAll(dir, mode); err != nil {
		return err
	}
	rel, err := filepath.Rel(l.root, dir)
	if err != nil {
		return err
	}
	current := l.root
	for _, part := range strings.Split(rel, string(os.PathSeparator)) {
		if part == "" || part == "." {
			continue
		}
		current = filepath.Join(current, part)
		if err := os.Chmod(current, mode); err != nil {
			return err
		}
	}
	return nil
}

// Root 返回媒体根目录的绝对路径。
func (l *Local) Root() string { return l.root }

// Save 以实现内容寻址的方式保存文件：按年月与内容哈希分目录，重复内容自动复用。
func (l *Local) Save(ctx context.Context, kind Kind, photoID int64, ext string, r io.Reader) (string, error) {
	if !kind.Valid() {
		return "", fmt.Errorf("不支持的媒体类别：%q", kind)
	}
	if photoID <= 0 {
		return "", errors.New("photoID 必须为正数")
	}
	if r == nil {
		return "", errors.New("读取内容不能为空")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	normalizedExt, err := normalizeExt(ext)
	if err != nil {
		return "", err
	}

	tmp, err := os.CreateTemp(filepath.Join(l.root, ".tmp"), fmt.Sprintf("upload-%d-*", photoID))
	if err != nil {
		return "", fmt.Errorf("创建临时文件失败：%w", err)
	}
	tmpName := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}()

	fileMode := os.FileMode(0o640)
	if kind.Public() {
		fileMode = 0o644
	}
	hasher := sha256.New()
	if _, err := io.Copy(io.MultiWriter(tmp, hasher), r); err != nil {
		return "", fmt.Errorf("写入媒体文件失败：%w", err)
	}
	if err := tmp.Sync(); err != nil {
		return "", fmt.Errorf("同步媒体文件失败：%w", err)
	}
	if err := tmp.Chmod(fileMode); err != nil {
		return "", fmt.Errorf("设置媒体文件权限失败：%w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("关闭临时媒体文件失败：%w", err)
	}

	sum := hex.EncodeToString(hasher.Sum(nil))
	now := l.now().UTC()
	relPath := path.Join(string(kind), now.Format("2006"), now.Format("01"), sum[:2], sum+normalizedExt)
	dest := filepath.Join(l.root, filepath.FromSlash(relPath))
	if err := l.ensureDir(filepath.Dir(dest), kindDirMode(kind)); err != nil {
		return "", fmt.Errorf("创建媒体子目录失败：%w", err)
	}
	if _, statErr := os.Stat(dest); statErr == nil {
		return relPath, nil
	}
	if err := os.Rename(tmpName, dest); err != nil {
		return "", fmt.Errorf("保存媒体文件失败：%w", err)
	}
	return relPath, nil
}

// Open 打开文件；路径越界或符号链接逃逸会被拒绝。
func (l *Local) Open(ctx context.Context, relPath string) (io.ReadSeekCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	full, err := l.resolve(relPath)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(full)
	if err != nil {
		return nil, fmt.Errorf("打开媒体文件失败：%w", err)
	}
	return f, nil
}

// Delete 删除文件；文件不存在时返回 nil。
func (l *Local) Delete(ctx context.Context, relPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	full, err := l.resolve(relPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	if err := os.Remove(full); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("删除媒体文件失败：%w", err)
	}
	return nil
}

// PublicURL 仅为缩略图与中图生成公开 URL。
func (l *Local) PublicURL(relPath string) string {
	trimmed := strings.TrimSpace(relPath)
	if trimmed == "" || strings.Contains(trimmed, "..") {
		return ""
	}
	clean := path.Clean("/" + trimmed)
	parts := strings.SplitN(strings.TrimPrefix(clean, "/"), "/", 2)
	if len(parts) != 2 || parts[1] == "" {
		return ""
	}
	if !Kind(parts[0]).Public() {
		return ""
	}
	return l.urlPrefix + clean
}

func normalizeExt(ext string) (string, error) {
	key := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(ext, ".")))
	value, ok := allowedExt[key]
	if !ok {
		return "", fmt.Errorf("不支持的图片扩展名：%q（仅支持 jpg/jpeg/png）", ext)
	}
	return value, nil
}

func (l *Local) resolve(relPath string) (string, error) {
	raw := strings.TrimSpace(relPath)
	if raw == "" {
		return "", errors.New("文件路径不能为空")
	}
	if strings.ContainsRune(raw, 0) {
		return "", errors.New("文件路径包含非法字符")
	}
	rel := filepath.FromSlash(raw)
	if filepath.IsAbs(rel) {
		return "", errors.New("文件路径不能是绝对路径")
	}
	clean := filepath.Clean(rel)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(os.PathSeparator)) {
		return "", errors.New("文件路径越界")
	}
	full := filepath.Join(l.root, clean)
	within, err := isWithin(l.root, full)
	if err != nil || !within {
		return "", errors.New("文件路径越界")
	}

	realRoot, err := filepath.EvalSymlinks(l.root)
	if err != nil {
		return "", fmt.Errorf("解析媒体根目录失败：%w", err)
	}
	realFull, err := filepath.EvalSymlinks(full)
	if err != nil {
		return "", fmt.Errorf("解析媒体文件路径失败：%w", err)
	}
	within, err = isWithin(realRoot, realFull)
	if err != nil || !within {
		return "", errors.New("文件路径越界")
	}
	return realFull, nil
}

func isWithin(root, target string) (bool, error) {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false, err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		return false, nil
	}
	return true, nil
}
