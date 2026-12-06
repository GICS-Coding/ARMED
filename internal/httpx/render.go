// Package httpx 提供模板渲染与通用 HTTP 中间件。
package httpx

import (
	"bytes"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/GICS-Coding/armed/internal/auth"
	"github.com/GICS-Coding/armed/web"
	"github.com/gin-gonic/gin"
)

// PageData 是所有页面模板的根数据。
type PageData struct {
	Title   string
	Section string
	User    *auth.Claims
	Error   string
	Notice  string
	Year    int
	Data    map[string]any
}

type pageSpec struct {
	layout string
	file   string
}

var pageSpecs = map[string]pageSpec{
	"home":                  {layout: "layout_public", file: "pages/home.html"},
	"search":                {layout: "layout_public", file: "pages/search.html"},
	"plaza":                 {layout: "layout_public", file: "pages/plaza.html"},
	"collections":           {layout: "layout_public", file: "pages/collections.html"},
	"collection_detail":     {layout: "layout_public", file: "pages/collection_detail.html"},
	"photo_detail":          {layout: "layout_public", file: "pages/photo_detail.html"},
	"login":                 {layout: "layout_public", file: "pages/login.html"},
	"favorites":             {layout: "layout_public", file: "pages/favorites.html"},
	"upload":                {layout: "layout_public", file: "pages/upload.html"},
	"edit":                  {layout: "layout_public", file: "pages/edit.html"},
	"edit_detail":           {layout: "layout_public", file: "pages/edit_detail.html"},
	"profile":               {layout: "layout_public", file: "pages/profile.html"},
	"error":                 {layout: "layout_public", file: "pages/error.html"},
	"admin/dashboard":       {layout: "layout_admin", file: "admin/dashboard.html"},
	"admin/review":          {layout: "layout_admin", file: "admin/review.html"},
	"admin/photos":          {layout: "layout_admin", file: "admin/photos.html"},
	"admin/items":           {layout: "layout_admin", file: "admin/items.html"},
	"admin/item_form":       {layout: "layout_admin", file: "admin/item_form.html"},
	"admin/sources":         {layout: "layout_admin", file: "admin/sources.html"},
	"admin/users":           {layout: "layout_admin", file: "admin/users.html"},
	"admin/ads":             {layout: "layout_admin", file: "admin/ads.html"},
	"admin/revisions":       {layout: "layout_admin", file: "admin/revisions.html"},
	"admin/reports":         {layout: "layout_admin", file: "admin/reports.html"},
	"admin/downloads":       {layout: "layout_admin", file: "admin/downloads.html"},
	"admin/collections":     {layout: "layout_admin", file: "admin/collections.html"},
	"admin/collection_form": {layout: "layout_admin", file: "admin/collection_form.html"},
}

// Renderer 负责加载并渲染页面模板。
type Renderer struct {
	log     *slog.Logger
	dev     bool
	fsys    fs.FS
	mu      sync.RWMutex
	cache   map[string]*template.Template
	layouts map[string]string
}

// NewRenderer 构建模板渲染器。dev 为 true 时每请求从磁盘重新加载模板。
func NewRenderer(dev bool, log *slog.Logger) (*Renderer, error) {
	if log == nil {
		log = slog.Default()
	}
	var fsys fs.FS
	if dev {
		if _, err := os.Stat("web/templates"); err != nil {
			return nil, fmt.Errorf("开发模式需在项目根目录运行（未找到 web/templates）：%w", err)
		}
		fsys = os.DirFS("web/templates")
	} else {
		sub, err := fs.Sub(web.FS, "templates")
		if err != nil {
			return nil, fmt.Errorf("加载内嵌模板失败：%w", err)
		}
		fsys = sub
	}
	r := &Renderer{log: log, dev: dev, fsys: fsys}
	if err := r.build(); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *Renderer) build() error {
	base, err := template.New("root").Funcs(templateFuncs()).ParseFS(r.fsys, "layouts/*.html", "partials/*.html")
	if err != nil {
		return fmt.Errorf("解析基础模板失败：%w", err)
	}
	cache := make(map[string]*template.Template, len(pageSpecs))
	layouts := make(map[string]string, len(pageSpecs))
	for name, spec := range pageSpecs {
		clone, err := base.Clone()
		if err != nil {
			return fmt.Errorf("复制基础模板失败：%w", err)
		}
		if _, err := clone.ParseFS(r.fsys, spec.file); err != nil {
			return fmt.Errorf("解析页面模板 %s 失败：%w", name, err)
		}
		cache[name] = clone
		layouts[name] = spec.layout
	}
	r.mu.Lock()
	r.cache = cache
	r.layouts = layouts
	r.mu.Unlock()
	return nil
}

// Execute 将指定页面渲染到 w。
func (r *Renderer) Execute(w io.Writer, page string, data *PageData) error {
	if data == nil {
		data = &PageData{}
	}
	if data.Year == 0 {
		data.Year = time.Now().Year()
	}
	if r.dev {
		if err := r.build(); err != nil {
			return err
		}
	}
	r.mu.RLock()
	tmpl, ok := r.cache[page]
	layout := r.layouts[page]
	r.mu.RUnlock()
	if !ok {
		return fmt.Errorf("未知页面：%s", page)
	}
	if err := tmpl.ExecuteTemplate(w, layout, data); err != nil {
		return fmt.Errorf("渲染页面 %s 失败：%w", page, err)
	}
	return nil
}

// Render 先渲染到缓冲区，成功后再写出状态码与响应体。
func (r *Renderer) Render(c *gin.Context, page string, status int, data *PageData) {
	var buf bytes.Buffer
	if err := r.Execute(&buf, page, data); err != nil {
		r.log.Error("模板渲染失败", "page", page, "err", err)
		c.String(http.StatusInternalServerError, "页面渲染失败")
		return
	}
	c.Data(status, "text/html; charset=utf-8", buf.Bytes())
}

func templateFuncs() template.FuncMap {
	return template.FuncMap{
		"roleLabel": func(role string) string {
			return auth.Role(role).Label()
		},
		"roleAtLeast": func(minRole, role string) bool {
			return auth.AtLeast(auth.Role(role), auth.Role(minRole))
		},
		"year": func() int { return time.Now().Year() },
		"dash": func(v string) string {
			if v == "" {
				return "—"
			}
			return v
		},
		"sourceTypeLabel": func(v string) string {
			switch v {
			case "original":
				return "原创实拍"
			case "public_repost":
				return "公开源转载"
			case "collection":
				return "收藏品拍摄"
			case "replica":
				return "重演复刻"
			}
			return dash(v)
		},
		"trustLabel": func(v string) string {
			switch v {
			case "official":
				return "官方"
			case "verified":
				return "已核验"
			case "community":
				return "社区"
			case "unknown":
				return "未知"
			}
			return dash(v)
		},
		"reviewLabel": func(v string) string {
			switch v {
			case "pending":
				return "待审核"
			case "approved":
				return "已发布"
			case "rejected":
				return "已驳回"
			}
			return dash(v)
		},
		"issueTypeLabel": func(v string) string {
			switch v {
			case "issue":
				return "公发"
			case "commercial":
				return "商业"
			}
			return dash(v)
		},
		"authenticityLabel": func(v string) string {
			switch v {
			case "genuine":
				return "公发正品"
			case "commercial_version":
				return "商业版"
			case "replica":
				return "复刻"
			case "prop":
				return "重演道具"
			case "unknown":
				return "未知"
			}
			return dash(v)
		},
		"researchLabel": func(v string) string {
			switch v {
			case "pending":
				return "待考据"
			case "confirmed":
				return "已确认"
			}
			return dash(v)
		},
		"listLabel": func(v string) string {
			switch v {
			case "look_reference":
				return "造型参考"
			case "pending_research":
				return "待考据"
			case "comparison":
				return "对比候选"
			}
			return dash(v)
		},
		"listNames": func() []string {
			return []string{"look_reference", "pending_research", "comparison"}
		},
	}
}

func dash(v string) string {
	if v == "" {
		return "—"
	}
	return v
}
