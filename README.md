# ARMED

外军单兵装备真兵实拍照档案站。照片是最小内容单元，方框标注关联单品档案；先审后发、来源卡强制、修订留痕。

完整开发规格见 [Untitled-1.md](Untitled-1.md)。当前仓库已实现除注册/找回密码之外的 MVP 业务闭环。

## 当前状态

已具备：

- Go 单二进制，模板与静态资源 `//go:embed`
- 环境变量配置与校验
- PostgreSQL 连接池（GORM + pgx）
- 内嵌 SQL 迁移：`users / sources / items / photos / photo_item_boxes / revisions / favorites / tags / ads / collections / download_logs / reports`
- 全文检索（生成列 + GIN）与 JSONB GIN 索引
- JWT 登录（HttpOnly Cookie）、六级角色、后台门禁
- 环境变量幂等创建初始管理员；管理员后台创建用户与分配角色
- 上传照片 + 元信息 + 来源卡；自动剥离 EXIF、生成缩略图与中图
- 人工审核队列：通过 / 驳回 / 下架；上传者不能自审
- 多标签搜索：关键词、国别、军种、年代、场景、单品类别/型号/制造商、公发商业、真伪、来源类型、信任等级、待考据方框
- 照片详情：方框叠加层、点击弹出单品卡片、隐藏/仅看待考据方框、单品收藏、来源卡
- 收藏夹：造型参考 / 待考据 / 对比候选三个清单，支持照片与单品
- 编辑与修订：元信息、来源卡、方框；已发布照片的修改进入修订队列，保留版本历史
- 广场：最新照片、编辑精选、本周考据热榜、专题策展、广告位
- 下载：带水印下载、方框叠加导出、方框 JSON；下载行为记录
- 后台：单品库、来源卡、用户、广告、举报、下载记录、专题管理
- 本地媒体存储接口（内容哈希分目录、路径穿越防护、原图不公开）；应用内直出公开图片，便于无 Caddy 的本地开发
- 健康检查、安全响应头、同源校验、结构化日志、优雅关闭
- systemd / Caddy / ME Frp 配置与部署文档
- 单元测试（配置、认证、媒体、模板、图片处理、路由权限）

未实现（后续阶段）：

注册与找回密码、S3 兼容对象存储、CDN、B 端授权与批量下载、标签体系与专题排序细化、审核查重对比、ME Frp 图片流量分流。

## 技术栈

| 层 | 选型 |
|---|---|
| 语言 | Go 1.22+ |
| Web | Gin |
| 模板 | `html/template` + `//go:embed` |
| ORM / 驱动 | GORM + pgx（PostgreSQL 15+） |
| 迁移 | golang-migrate（SQL 内嵌） |
| 认证 | JWT（HS256）+ bcrypt |
| 前端 | 原生 JS / CSS，方框用 SVG 叠加层 |
| 图片 | 本地磁盘 + Caddy 直出（无 CDN / S3） |
| 部署 | systemd 单二进制；全站经 ME Frp |

## 目录

```
cmd/armed/            程序入口与子命令
internal/
  auth/               JWT、bcrypt、角色与中间件
  bootstrap/          初始管理员
  buildinfo/          版本注入
  config/             环境变量配置
  database/           GORM 连接池
  httpx/              模板渲染与 HTTP 中间件
  imageproc/          图片解码、EXIF 剥离、缩略图、水印与方框叠加
  logging/            slog
  media/              媒体存储接口与本地驱动
  migrations/         内嵌 SQL 迁移
  model/              GORM 实体
  router/             路由与处理器
web/                  模板、静态资源、embed
deploy/               systemd / Caddy / frpc / env 示例
docs/DEPLOY.md        服务器部署指南
```

## 快速开始

要求：Go 1.22+、PostgreSQL 15+。

```bash
cp .env.example .env
# 编辑 .env：数据库连接串、JWT 密钥、初始管理员
set -a && . ./.env && set +a

go mod download        # 依赖由 go.sum 锁定
go run ./cmd/armed migrate up
go run ./cmd/armed serve
```

打开 `http://127.0.0.1:8080`，用 `.env` 中的管理员账号登录，后台为 `/admin`。注册功能未开放，上传者/审核员账号由管理员在 `/admin/users` 创建。

> 开发模式 `ARMED_DEV=true` 时模板与静态资源从 `web/` 目录读取，修改后刷新即可；生产模式使用嵌入资源。缩略图与中图由应用在 `/media` 内直出，原图目录始终不公开；生产环境可让 Caddy 优先接管该路径。

## 常用命令

```bash
make tidy          # go mod tidy
make fmt           # go fmt ./...
make vet           # go vet ./...
make test          # go test ./...
make build         # 交叉编译 linux/amd64 到 bin/armed
make run           # 本地运行
make migrate       # 执行迁移
```

二进制子命令：

```bash
armed serve
armed migrate up | down [n] | version
armed version
```

## 环境变量

核心变量（完整注释见 [.env.example](.env.example) 与 [deploy/armed.env.example](deploy/armed.env.example)）：

| 变量 | 说明 |
|---|---|
| `ARMED_DATABASE_URL` | 必填，`postgres://` 连接串 |
| `ARMED_JWT_SECRET` | 必填，≥32 字节随机串 |
| `ARMED_BASE_URL` | 对外访问地址，用于同源校验 |
| `ARMED_HTTP_ADDR` | 监听地址，默认 `127.0.0.1:8080` |
| `ARMED_MEDIA_ROOT` | 媒体根目录，默认 `/srv/armed/media` |
| `ARMED_MEDIA_URL_PREFIX` | 公开图片 URL 前缀，默认 `/media` |
| `ARMED_MAX_BODY_BYTES` | 普通表单/API 请求体上限，默认 1 MiB |
| `ARMED_MAX_UPLOAD_BYTES` | 上传接口请求体上限，默认 16 MiB（单图 12 MiB） |
| `ARMED_ADMIN_EMAIL` / `ARMED_ADMIN_PASSWORD` | 初始管理员，成对设置 |
| `ARMED_COOKIE_SECURE` | 对外 HTTPS 时设为 `true` |
| `ARMED_TRUSTED_PROXIES` | 可信代理，默认 `127.0.0.1` |
| `ARMED_DEV` | 开发模式（磁盘模板、Gin debug） |
| `ARMED_AUTO_MIGRATE` | 启动时自动迁移，生产建议 `false` |

## 部署

服务器部署（systemd + nginx + ME Frp）见 [docs/DEPLOY.md](docs/DEPLOY.md)。本机当前使用 nginx + 本地自签证书 + ME Frp `https` 隧道，见 [docs/TLS-LOCAL.md](docs/TLS-LOCAL.md)。

**规格偏差说明**：规格第 6 节要求“图片字节不得经过 ME Frp”，按用户明确选择，本部署为完全内网穿透、无 CDN：图片由 nginx/应用从本地磁盘直出并经 frpc 暴露。带宽与延迟受穿透通道限制，已在部署文档中记录。`MediaStore` 接口已预留，未来可增加 S3 驱动。

## 设计要点

- 方框坐标以照片原始尺寸百分比存储（`NUMERIC(6,3)`，0–100），前端换算，多分辨率一致。
- `photos.source_id` 非空：照片必须绑定来源卡；无来源卡无法进入后续审核队列。
- `photo_item_boxes` 是方框的关系型事实来源；`photos.boxes` 为 JSONB 只读快照，便于叠加显示与 GIN 检索。
- 原图存放在本地 `originals/`，Caddy 只暴露 `thumbs/` 与 `medium/`。
- 角色层级：visitor < registered < uploader < certified_uploader < reviewer < admin；上传者不能自审的规则将在业务层实现。
- 中文全文检索当前使用 PostgreSQL `simple` 配置，不做中文分词；后续可接 zhparser / pg_jieba。

## 注意

- 依赖由 `go.sum` 锁定；国内网络构建时可设置 `GOPROXY=https://goproxy.cn,direct`。
- 初始管理员创建成功后，建议从环境变量中移除 `ARMED_ADMIN_EMAIL` 与 `ARMED_ADMIN_PASSWORD`（两者需同时移除）。
- 本项目为私有项目，不配置远程仓库、不推送 GitHub。

## 许可

私有项目，保留所有权利。
