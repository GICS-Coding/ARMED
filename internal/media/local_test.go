package media

import (
	"context"
	"io"
	"strings"
	"testing"
)

func newTestStore(t *testing.T) *Local {
	t.Helper()
	store, err := NewLocal(t.TempDir(), "/media/")
	if err != nil {
		t.Fatalf("NewLocal 返回错误：%v", err)
	}
	return store
}

func TestLocalSaveOpenDelete(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	rel, err := store.Save(ctx, KindThumb, 7, "jpg", strings.NewReader("hello"))
	if err != nil {
		t.Fatalf("Save 返回错误：%v", err)
	}
	if !strings.HasPrefix(rel, "thumbs/") {
		t.Errorf("relPath = %q，期望 thumbs/ 前缀", rel)
	}
	if !strings.HasSuffix(rel, ".jpg") {
		t.Errorf("relPath = %q，期望 .jpg 后缀", rel)
	}

	f, err := store.Open(ctx, rel)
	if err != nil {
		t.Fatalf("Open 返回错误：%v", err)
	}
	content, err := io.ReadAll(f)
	if cerr := f.Close(); cerr != nil {
		t.Errorf("Close 返回错误：%v", cerr)
	}
	if err != nil {
		t.Fatalf("读取内容失败：%v", err)
	}
	if string(content) != "hello" {
		t.Errorf("内容 = %q", string(content))
	}

	if got, want := store.PublicURL(rel), "/media/"+rel; got != want {
		t.Errorf("PublicURL = %q，期望 %q", got, want)
	}

	// 相同内容应复用同一路径。
	relAgain, err := store.Save(ctx, KindThumb, 8, "jpg", strings.NewReader("hello"))
	if err != nil {
		t.Fatalf("重复 Save 返回错误：%v", err)
	}
	if relAgain != rel {
		t.Errorf("重复内容路径 = %q，期望 %q", relAgain, rel)
	}

	// 原图不生成公开 URL。
	original, err := store.Save(ctx, KindOriginal, 7, "png", strings.NewReader("original"))
	if err != nil {
		t.Fatalf("保存原图失败：%v", err)
	}
	if got := store.PublicURL(original); got != "" {
		t.Errorf("原图 PublicURL = %q，期望空字符串", got)
	}

	if err := store.Delete(ctx, rel); err != nil {
		t.Fatalf("Delete 返回错误：%v", err)
	}
	if _, err := store.Open(ctx, rel); err == nil {
		t.Error("删除后 Open 应失败")
	}
	if err := store.Delete(ctx, rel); err != nil {
		t.Errorf("重复删除应成功，实际：%v", err)
	}
}

func TestLocalRejectsInvalidInput(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	if _, err := store.Save(ctx, Kind("bogus"), 1, "jpg", strings.NewReader("x")); err == nil {
		t.Error("非法类别应被拒绝")
	}
	if _, err := store.Save(ctx, KindThumb, 0, "jpg", strings.NewReader("x")); err == nil {
		t.Error("非法 photoID 应被拒绝")
	}
	if _, err := store.Save(ctx, KindThumb, 1, "gif", strings.NewReader("x")); err == nil {
		t.Error("不支持的扩展名应被拒绝")
	}
	if _, err := store.Save(ctx, KindThumb, 1, "jpg", nil); err == nil {
		t.Error("空读取器应被拒绝")
	}
	if _, err := NewLocal("", "/media"); err == nil {
		t.Error("空媒体根目录应被拒绝")
	}
}

func TestLocalRejectsPathTraversal(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	paths := []string{
		"",
		"/etc/passwd",
		"../secret",
		"thumbs/../../etc/passwd",
		"thumbs/..",
	}
	for _, p := range paths {
		if _, err := store.Open(ctx, p); err == nil {
			t.Errorf("Open(%q) 应失败", p)
		}
	}
	if got := store.PublicURL("../thumbs/x.jpg"); got != "" {
		t.Errorf("PublicURL 越界路径 = %q，期望空", got)
	}
}
