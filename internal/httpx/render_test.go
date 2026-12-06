package httpx

import (
	"bytes"
	"io"
	"log/slog"
	"strings"
	"testing"
)

func TestRendererBuildsAllPages(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	renderer, err := NewRenderer(false, logger)
	if err != nil {
		t.Fatalf("NewRenderer 返回错误：%v", err)
	}

	pages := []string{
		"home", "search", "plaza", "collections", "collection_detail", "photo_detail", "login", "favorites", "upload", "edit", "edit_detail", "profile", "error",
		"admin/dashboard", "admin/review", "admin/photos", "admin/items", "admin/item_form",
		"admin/sources", "admin/users", "admin/ads", "admin/revisions", "admin/reports", "admin/downloads",
		"admin/collections", "admin/collection_form",
	}
	for _, page := range pages {
		var buf bytes.Buffer
		if err := renderer.Execute(&buf, page, &PageData{Title: "测试"}); err != nil {
			t.Fatalf("渲染页面 %s 失败：%v", page, err)
		}
		if buf.Len() == 0 {
			t.Errorf("页面 %s 输出为空", page)
		}
		if !strings.Contains(buf.String(), "ARMED") {
			t.Errorf("页面 %s 未包含品牌名", page)
		}
	}
}

func TestRendererUnknownPage(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	renderer, err := NewRenderer(false, logger)
	if err != nil {
		t.Fatalf("NewRenderer 返回错误：%v", err)
	}
	if err := renderer.Execute(io.Discard, "missing-page", &PageData{}); err == nil {
		t.Error("未知页面应返回错误")
	}
}
