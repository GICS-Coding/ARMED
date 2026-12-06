// Package router 组装 HTTP 路由与中间件。
package router

import (
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/GICS-Coding/armed/internal/auth"
	"github.com/GICS-Coding/armed/internal/config"
	"github.com/GICS-Coding/armed/internal/httpx"
	"github.com/GICS-Coding/armed/internal/media"
	"github.com/GICS-Coding/armed/web"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Deps 是路由层的依赖集合。
type Deps struct {
	Config   *config.Config
	DB       *gorm.DB
	Log      *slog.Logger
	Renderer *httpx.Renderer
	Auth     *auth.Manager
	Media    media.Store
}

// App 持有路由处理器所需的依赖。
type App struct {
	Deps
}

// New 构建 Gin 引擎。
func New(d Deps) (*gin.Engine, error) {
	if d.Config == nil {
		return nil, fmt.Errorf("router: 缺少配置")
	}
	if d.Renderer == nil {
		return nil, fmt.Errorf("router: 缺少模板渲染器")
	}
	if d.Auth == nil {
		return nil, fmt.Errorf("router: 缺少认证管理器")
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if d.Config.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	} else {
		gin.SetMode(gin.DebugMode)
	}

	staticFS, err := staticFiles(d.Config.Dev)
	if err != nil {
		return nil, err
	}

	r := gin.New()
	if err := r.SetTrustedProxies(d.Config.TrustedProxies); err != nil {
		return nil, fmt.Errorf("设置可信代理失败：%w", err)
	}
	r.Use(gin.Recovery())
	r.Use(httpx.AccessLog(d.Log))
	r.Use(httpx.SecurityHeaders())
	r.Use(httpx.BodyLimitWithUpload(d.Config.MaxBodyBytes, d.Config.MaxUploadBytes))
	r.Use(httpx.OriginCheck(d.Config.BaseURL))
	r.Use(auth.Optional(d.Auth))
	r.HandleMethodNotAllowed = true

	app := &App{Deps: d}
	app.registerStatic(r, staticFS)
	app.registerMedia(r)
	app.registerPublic(r)
	app.registerAdmin(r)
	app.registerAPI(r)
	r.NoRoute(app.notFound)
	r.NoMethod(app.methodNotAllowed)
	return r, nil
}

func staticFiles(dev bool) (fs.FS, error) {
	if dev {
		return os.DirFS("web/static"), nil
	}
	sub, err := fs.Sub(web.FS, "static")
	if err != nil {
		return nil, fmt.Errorf("加载内嵌静态资源失败：%w", err)
	}
	return sub, nil
}

func (a *App) registerStatic(r *gin.Engine, staticFS fs.FS) {
	fileServer := http.FileServer(http.FS(staticFS))
	handler := http.StripPrefix("/static", http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=86400")
		fileServer.ServeHTTP(w, req)
	}))
	h := gin.WrapH(handler)
	r.GET("/static/*filepath", h)
	r.HEAD("/static/*filepath", h)
	r.GET("/favicon.ico", func(c *gin.Context) {
		c.Redirect(http.StatusMovedPermanently, "/static/favicon.svg")
	})
}

// registerMedia 在应用内直出缩略图与中图，便于无 Caddy 的本地开发；
// 生产环境可由反向代理优先接管 /media。原图目录始终不暴露。
func (a *App) registerMedia(r *gin.Engine) {
	prefix := a.Config.MediaURLPrefix
	if prefix == "" || prefix == "/" || a.Media == nil {
		return
	}
	r.GET(prefix+"/*filepath", a.serveMedia)
	r.HEAD(prefix+"/*filepath", a.serveMedia)
}

func (a *App) serveMedia(c *gin.Context) {
	rel := strings.TrimPrefix(c.Param("filepath"), "/")
	parts := strings.SplitN(rel, "/", 2)
	if len(parts) != 2 || (parts[0] != "thumbs" && parts[0] != "medium") {
		c.Status(http.StatusNotFound)
		return
	}
	f, err := a.Media.Open(c.Request.Context(), rel)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	defer f.Close()
	c.Header("Cache-Control", "public, max-age=86400")
	http.ServeContent(c.Writer, c.Request, parts[1], time.Time{}, f)
}

func (a *App) notFound(c *gin.Context) {
	if isAPI(c) {
		c.JSON(http.StatusNotFound, gin.H{"error": "接口不存在"})
		return
	}
	a.Renderer.Render(c, "error", http.StatusNotFound, &httpx.PageData{
		Title: "页面不存在",
		Error: "请求的页面不存在。",
		User:  auth.ClaimsFrom(c),
	})
}

func (a *App) methodNotAllowed(c *gin.Context) {
	if isAPI(c) {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"error": "请求方法不允许"})
		return
	}
	a.Renderer.Render(c, "error", http.StatusMethodNotAllowed, &httpx.PageData{
		Title: "请求方法不允许",
		Error: "当前地址不支持该请求方法。",
		User:  auth.ClaimsFrom(c),
	})
}

func isAPI(c *gin.Context) bool {
	return strings.HasPrefix(c.Request.URL.Path, "/api/")
}
