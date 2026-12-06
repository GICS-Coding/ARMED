package router_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/GICS-Coding/armed/internal/auth"
	"github.com/GICS-Coding/armed/internal/config"
	"github.com/GICS-Coding/armed/internal/httpx"
	"github.com/GICS-Coding/armed/internal/router"
	"github.com/gin-gonic/gin"
)

func newTestEngine(t *testing.T) (*gin.Engine, *auth.Manager) {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	renderer, err := httpx.NewRenderer(false, logger)
	if err != nil {
		t.Fatalf("NewRenderer 返回错误：%v", err)
	}
	base, err := url.Parse("http://127.0.0.1:8080")
	if err != nil {
		t.Fatalf("解析测试 URL 失败：%v", err)
	}
	cfg := &config.Config{
		Env:            "production",
		BaseURL:        base,
		TrustedProxies: []string{"127.0.0.1"},
		MaxBodyBytes:   1 << 20,
		MaxUploadBytes: 16 << 20,
		Dev:            false,
		JWTTTL:         time.Hour,
	}
	manager := auth.NewManager(strings.Repeat("k", 32), time.Hour)
	engine, err := router.New(router.Deps{
		Config:   cfg,
		Log:      logger,
		Renderer: renderer,
		Auth:     manager,
	})
	if err != nil {
		t.Fatalf("router.New 返回错误：%v", err)
	}
	return engine, manager
}

func perform(engine http.Handler, method, target string, cookie *http.Cookie, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)
	return w
}

func sessionCookie(t *testing.T, manager *auth.Manager, role auth.Role) *http.Cookie {
	t.Helper()
	token, _, err := manager.Issue(1, role)
	if err != nil {
		t.Fatalf("签发测试凭证失败：%v", err)
	}
	return &http.Cookie{Name: auth.SessionCookieName, Value: token}
}

func TestPublicPages(t *testing.T) {
	engine, _ := newTestEngine(t)
	for _, path := range []string{"/", "/search", "/search?q=测试", "/plaza", "/collections", "/login", "/photos/1"} {
		w := perform(engine, http.MethodGet, path, nil, nil)
		if w.Code != http.StatusOK {
			t.Errorf("GET %s = %d，期望 200", path, w.Code)
		}
		if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
			t.Errorf("GET %s Content-Type = %q", path, ct)
		}
	}
	if w := perform(engine, http.MethodGet, "/photos/not-a-number", nil, nil); w.Code != http.StatusNotFound {
		t.Errorf("非法照片 ID 返回 %d，期望 404", w.Code)
	}
}

func TestStaticAssets(t *testing.T) {
	engine, _ := newTestEngine(t)
	w := perform(engine, http.MethodGet, "/static/css/app.css", nil, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("静态资源返回 %d，期望 200", w.Code)
	}
	if cc := w.Header().Get("Cache-Control"); !strings.Contains(cc, "public") {
		t.Errorf("静态资源 Cache-Control = %q", cc)
	}
	if w := perform(engine, http.MethodGet, "/favicon.ico", nil, nil); w.Code != http.StatusMovedPermanently {
		t.Errorf("favicon 返回 %d，期望 301", w.Code)
	}
}

func TestProtectedPagesRedirect(t *testing.T) {
	engine, _ := newTestEngine(t)
	for _, path := range []string{"/favorites", "/upload", "/edit", "/profile"} {
		w := perform(engine, http.MethodGet, path, nil, nil)
		if w.Code != http.StatusFound {
			t.Errorf("未登录 GET %s 返回 %d，期望 302", path, w.Code)
		}
	}
}

func TestAdminAccessControl(t *testing.T) {
	engine, manager := newTestEngine(t)

	if w := perform(engine, http.MethodGet, "/admin", nil, nil); w.Code != http.StatusFound {
		t.Errorf("未登录访问 /admin 返回 %d，期望 302", w.Code)
	} else if loc := w.Header().Get("Location"); !strings.HasPrefix(loc, "/login?next=") {
		t.Errorf("未登录跳转地址 = %q", loc)
	}

	registered := sessionCookie(t, manager, auth.RoleRegistered)
	if w := perform(engine, http.MethodGet, "/admin", registered, nil); w.Code != http.StatusForbidden {
		t.Errorf("注册用户访问 /admin 返回 %d，期望 403", w.Code)
	}

	reviewer := sessionCookie(t, manager, auth.RoleReviewer)
	if w := perform(engine, http.MethodGet, "/admin", reviewer, nil); w.Code != http.StatusOK {
		t.Errorf("审核员访问 /admin 返回 %d，期望 200", w.Code)
	}
	if w := perform(engine, http.MethodGet, "/admin/users", reviewer, nil); w.Code != http.StatusForbidden {
		t.Errorf("审核员访问 /admin/users 返回 %d，期望 403", w.Code)
	}

	admin := sessionCookie(t, manager, auth.RoleAdmin)
	if w := perform(engine, http.MethodGet, "/admin/users", admin, nil); w.Code != http.StatusOK {
		t.Errorf("管理员访问 /admin/users 返回 %d，期望 200", w.Code)
	}
}

func TestOriginCheck(t *testing.T) {
	engine, _ := newTestEngine(t)

	w := perform(engine, http.MethodPost, "/logout", nil, map[string]string{"Origin": "https://evil.example"})
	if w.Code != http.StatusForbidden {
		t.Errorf("跨站 POST 返回 %d，期望 403", w.Code)
	}

	w = perform(engine, http.MethodPost, "/logout", nil, map[string]string{"Origin": "http://127.0.0.1:8080"})
	if w.Code != http.StatusFound {
		t.Errorf("同源 POST 返回 %d，期望 302", w.Code)
	}
}

func TestNotFoundAndHealth(t *testing.T) {
	engine, _ := newTestEngine(t)

	w := perform(engine, http.MethodGet, "/definitely-missing", nil, nil)
	if w.Code != http.StatusNotFound {
		t.Errorf("未知页面返回 %d，期望 404", w.Code)
	}
	if !strings.Contains(w.Body.String(), "页面不存在") {
		t.Errorf("未知页面缺少错误提示：%s", w.Body.String())
	}

	api := perform(engine, http.MethodGet, "/api/v1/missing", nil, nil)
	if api.Code != http.StatusNotFound || !strings.Contains(api.Header().Get("Content-Type"), "application/json") {
		t.Errorf("未知 API 返回 %d %q", api.Code, api.Header().Get("Content-Type"))
	}

	health := perform(engine, http.MethodGet, "/healthz", nil, nil)
	if health.Code != http.StatusServiceUnavailable {
		t.Errorf("无数据库时 /healthz 返回 %d，期望 503", health.Code)
	}
	var payload map[string]any
	if err := json.Unmarshal(health.Body.Bytes(), &payload); err != nil {
		t.Fatalf("健康检查返回非法 JSON：%v", err)
	}
	if payload["status"] != "degraded" {
		t.Errorf("健康检查 status = %v", payload["status"])
	}
}
