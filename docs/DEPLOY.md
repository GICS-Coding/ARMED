# ARMED 服务器部署指南

本文面向 Debian/Ubuntu（systemd）服务器，部署单个 Go 二进制 + 已有 PostgreSQL，图片由 Caddy 从本地磁盘直出，全站经 ME Frp 暴露。

## 0. 架构与偏差

请求链路：

```
浏览器 → ME Frp 域名 → frps → frpc（服务器）→ 127.0.0.1:8081 Caddy
                                                   ├─ /media/thumbs/*、/media/medium/* → file_server /srv/armed
                                                   └─ 其余 → reverse_proxy 127.0.0.1:8080（Go 应用）
```

- Go 应用只监听 `127.0.0.1:8080`，Caddy 监听 `127.0.0.1:8081`，frpc 映射 8081。
- 原图目录 `/srv/armed/media/originals` **不对外暴露**；只有缩略图与中图可公开读取。
- TLS 由 frps / ME Frp 终止；Caddy 使用 HTTP 回环。

**与规格的偏差**：规格第 6 节要求图片字节不经过 ME Frp，本方案按实际选择采用完全内网穿透、无 CDN，图片流量会占用穿透带宽。若后续要纠正，可接入 S3 兼容存储并为其配置公网只读域名，`internal/media.Store` 已预留扩展点。

> 合规提示：ME Frp 分配的域名不属于本站自有备案域名，仅适合内部/测试使用；正式公开运营需自行确认域名与备案要求。

## 1. 前置条件

- Linux x86_64
- Go 1.22+（构建机，可与服务器同一台）
- PostgreSQL 15+
- systemd
- Caddy 2
- frpc（与 ME Frp 服务端版本匹配）

以下命令默认使用 sudo。

## 2. 创建系统用户与目录

```bash
sudo useradd --system --home /opt/armed --shell /usr/sbin/nologin armed
sudo mkdir -p /opt/armed /srv/armed/media /etc/armed
sudo chown -R armed:armed /opt/armed /srv/armed/media
sudo chmod 750 /opt/armed
sudo chmod 755 /srv/armed/media
```

媒体子目录由程序首次启动时创建：`originals/`（0750）、`thumbs/`、`medium/`（0755）、`.tmp/`。程序会显式修正权限，避免 systemd `UMask=0027` 导致 Caddy 无法读取公开图片。

## 3. 准备 PostgreSQL

```bash
sudo -u postgres psql
```

```sql
CREATE ROLE armed LOGIN PASSWORD '替换为强密码';
CREATE DATABASE armed OWNER armed ENCODING 'UTF8' TEMPLATE template0;
```

退出后可用以下命令快速验证：

```bash
psql "postgres://armed:密码@127.0.0.1:5432/armed?sslmode=disable" -c 'select version();'
```

密码含特殊字符时需做 URL 编码。若数据库在另一台机器，按需启用 TLS 并调整 `sslmode`。

## 4. 构建与安装

```bash
# 在项目目录（如 /home/you/ARMED）
go mod download                 # 依赖由 go.sum 锁定
make test
make build                      # 产出 bin/armed（linux/amd64，静态链接）

# 若服务器未安装 make，可用等价命令：
# go test ./...
# CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o bin/armed ./cmd/armed

sudo install -m 0755 bin/armed /opt/armed/armed

sudo install -m 0644 deploy/armed.service /etc/systemd/system/armed.service
sudo install -m 0600 deploy/armed.env.example /etc/armed/armed.env
```

若服务器直连 Go 模块代理较慢，可在构建前设置国内镜像：

```bash
export GOPROXY=https://goproxy.cn,direct
```

文档可选安装到服务器：

```bash
sudo install -d /opt/armed/docs
sudo install -m 0644 docs/DEPLOY.md README.md /opt/armed/docs/
sudo chown -R armed:armed /opt/armed
```

## 5. 配置环境变量

```bash
sudo editor /etc/armed/armed.env
```

必改项：

- `ARMED_DATABASE_URL`：数据库连接串
- `ARMED_JWT_SECRET`：至少 32 字节，建议 `openssl rand -base64 48`
- `ARMED_ADMIN_EMAIL` / `ARMED_ADMIN_PASSWORD`：初始管理员（密码≥12 字符）
- `ARMED_BASE_URL`：ME Frp 对外域名，例如 `https://armed.example.com`
- `ARMED_COOKIE_SECURE=true`：对外为 HTTPS 时

文件权限必须为 `0600`：

```bash
sudo chown armed:armed /etc/armed/armed.env
sudo chmod 600 /etc/armed/armed.env
```

## 6. 数据库迁移

systemd 单元已配置 `ExecStartPre=/opt/armed/armed migrate up`，正常启动时会自动执行。也可手动执行：

```bash
sudo -u armed bash -c 'set -a; . /etc/armed/armed.env; set +a; /opt/armed/armed migrate version'
sudo -u armed bash -c 'set -a; . /etc/armed/armed.env; set +a; /opt/armed/armed migrate up'
```

验证表与索引：

```bash
psql "$ARMED_DATABASE_URL" -c '\dt'
psql "$ARMED_DATABASE_URL" -c '\di'
```

应看到 `photos / items / photo_item_boxes / sources / revisions / users / favorites / tags / ads` 及 GIN 索引。若迁移中断导致 dirty，使用 `armed migrate version` 查看，修复后手工处理 `schema_migrations`（生产操作前请先备份）。

## 7. 启动应用

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now armed
sudo systemctl status armed
sudo journalctl -u armed -f
```

本地验证：

```bash
curl -sS http://127.0.0.1:8080/healthz
curl -sSI http://127.0.0.1:8080/login | head
```

`/healthz` 返回 `"status":"ok"` 且 `"db":"ok"` 表示应用与数据库正常；同时会显示迁移版本。

## 8. 安装与配置 Caddy

> 本机当前实际采用 nginx + 本地自签证书（不使用 Caddy），证书路径、信任与续期见 [TLS-LOCAL.md](TLS-LOCAL.md)。

安装 Caddy（示例为官方源，亦可使用发行版包）：

```bash
sudo apt install -y debian-keyring debian-archive-keyring apt-transport-https curl
curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/gpg.key' | sudo gpg --dearmor -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg
curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt' | sudo tee /etc/apt/sources.list.d/caddy-stable.list
sudo apt update && sudo apt install -y caddy
```

安装配置：

```bash
sudo install -m 0644 deploy/Caddyfile /etc/caddy/Caddyfile
sudo caddy validate --config /etc/caddy/Caddyfile
sudo systemctl reload caddy
```

Caddy 默认以 `caddy` 用户运行。公开图片目录与文件由程序统一设为 `0755` / `0644`，原图为 `0750` / `0640`，因此 Caddy 无需加入 `armed` 组即可读取缩略图与中图。可用以下命令确认：

```bash
sudo -u caddy test -r /srv/armed/media/thumbs && echo thumbs-ok
sudo -u caddy test -r /srv/armed/media/medium && echo medium-ok
sudo -u caddy test -r /srv/armed/media/originals || echo originals-blocked
```

验证：

```bash
curl -sSI http://127.0.0.1:8081/ | head
curl -sSI http://127.0.0.1:8081/media/thumbs/  # 应 404 或无内容
curl -sSI http://127.0.0.1:8081/media/originals/  # 应由应用返回 404
```

## 9. 配置 ME Frp

从 ME Frp 控制台获取服务器地址、端口、token 与分配的域名，填写 `deploy/frpc.toml`：

- `serverAddr` / `serverPort`
- `auth.token`
- `proxies.customDomains`

安装为服务（按发行版或官方脚本）：

```bash
sudo install -m 0644 deploy/frpc.toml /etc/frp/frpc.toml
sudo systemctl restart frpc
sudo journalctl -u frpc -f
```

frpc 启动后访问 ME Frp 域名，应看到 ARMED 首页。若只提供端口映射，使用模板中注释的 TCP 代理形式。

注意：

- frpc 只需出站连接，不应在防火墙开放 8080/8081。
- 若 ME Frp 支持 HTTPS，请把 `ARMED_BASE_URL` 改成 `https://…` 并设 `ARMED_COOKIE_SECURE=true`；否则保持 `http://…` 与 `false`，避免 Cookie 无法写入。
- `ARMED_BASE_URL` 必须与实际访问域名一致，否则 POST 会被同源校验拒绝（403）。

## 10. 首次登录

1. 打开 `https://<你的域名>/login`。
2. 使用 `ARMED_ADMIN_EMAIL` / `ARMED_ADMIN_PASSWORD` 登录。
3. 访问 `/admin`，应看到审核后台；审核员访问 `/admin/users` 应为 403。

**首次创建成功后**，把 `/etc/armed/armed.env` 中的 `ARMED_ADMIN_EMAIL` 与 `ARMED_ADMIN_PASSWORD` **两行同时注释掉**（两者必须同时留空，否则配置校验失败），然后重启：

```bash
sudo systemctl restart armed
```

管理员会保留在数据库中，不会重复创建或重置密码。

## 11. 验证清单

```bash
# 健康检查
curl -sS http://127.0.0.1:8080/healthz

# 安全头
curl -sSI http://127.0.0.1:8081/login | grep -Ei 'content-security|x-frame|x-content-type|cache-control'

# 静态资源缓存
curl -sSI http://127.0.0.1:8081/static/css/app.css | grep -i cache-control

# 原图不可公开访问（应 404，而不是文件内容）
curl -sS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8081/media/originals/

# 登录后的 Cookie 为 HttpOnly
curl -sS -D - -o /dev/null -X POST http://127.0.0.1:8081/login \
  -H 'Origin: https://<你的域名>' \
  --data-urlencode 'email=<管理员邮箱>' \
  --data-urlencode 'password=<密码>' | grep -i set-cookie
```

## 12. 升级

```bash
make test
make build
sudo systemctl stop armed
sudo install -m 0755 bin/armed /opt/armed/armed
sudo systemctl start armed      # ExecStartPre 自动迁移
sudo systemctl status armed
```

回滚二进制前先确认数据库迁移可回退；生产建议先 `pg_dump`。

## 13. 日志与备份

日志输出到 stdout，由 journald 收集：

```bash
sudo journalctl -u armed --since '1 hour ago'
```

持久化 journald 并设置保留（≥90 天，示例）：

```bash
sudo mkdir -p /var/log/journal
sudo sed -i 's/^#\?Storage=.*/Storage=persistent/' /etc/systemd/journald.conf
sudo sed -i 's/^#\?SystemMaxUse=.*/SystemMaxUse=2G/' /etc/systemd/journald.conf
sudo systemctl restart systemd-journald
```

备份建议（本项目未提供脚本）：

```bash
pg_dump "$ARMED_DATABASE_URL" -Fc -f /backup/armed-$(date +%F).dump
rsync -a /srv/armed/media/ /backup/armed-media/
```

## 14. 故障排查

| 现象 | 排查 |
|---|---|
| 启动报配置错误 | 检查 `/etc/armed/armed.env` 变量拼写、`ARMED_JWT_SECRET` 长度、管理员变量是否成对 |
| `连接 PostgreSQL 失败` | `psql` 验证连接串；检查 `pg_hba.conf` 与密码 URL 编码 |
| 迁移报 dirty | `armed migrate version`；先备份，再人工修正 `schema_migrations` |
| 所有 POST 返回 403 | `ARMED_BASE_URL` 与浏览器地址不一致，或多了/少了端口 |
| 登录后仍然未登录 | 对外 HTTPS 未设 `ARMED_COOKIE_SECURE=true`，或 http 下误设为 true |
| 图片 404 | 检查 Caddy `root`、文件是否在 `thumbs/medium`、Caddy 用户对目录的读权限 |
| 静态资源 404 | 生产需嵌入资源构建（`make build`）；`ARMED_DEV=true` 需从项目根目录运行 |
| frpc 断连 | `journalctl -u frpc`；ME Frp 面板检查域名与 token |
| 后台 403 | 当前账号角色低于 reviewer；用户/广告页需 admin |
| 中文搜索无结果 | 当前使用 PostgreSQL `simple` 配置，需安装 zhparser/pg_jieba 并调整生成列 |

## 15. 安全要点

- `/etc/armed/armed.env` 权限 0600，仅 `armed` 可读；JWT 密钥与数据库密码不进入仓库。
- 应用与 Caddy 只监听回环地址；公网入口只有 frps 出站连接。
- 初始管理员创建后立即移除密码环境变量。
- 原图目录不对外；Caddy 只暴露 `thumbs/` 与 `medium/`。
- 生产环境 `ARMED_DEV=false`，`ARMED_AUTO_MIGRATE=false`（由 systemd 预启动迁移）。
- 变更域名后同步更新 `ARMED_BASE_URL`，否则同源校验会拦截写请求。
