# 本地自签 TLS 证书与 ME Frp HTTPS 隧道

当前部署使用本地生成的 CA + 服务器证书，由 nginx 在 `443` 提供 HTTPS，ME Frp 的 `https` 隧道把 TLS 透传到本机 443。

## 域名与有效期

| 项 | 值 |
|---|---|
| 公网地址 | `https://armed.top` |
| 服务器证书 CN | `armed.top` |
| 服务器证书有效期 | 2026-12-06 ~ 2029-03-10 |
| CA 有效期 | 2026-12-06 ~ 2036-12-03 |
| SAN | `armed.top`、`armed.p1ece.top`、`localhost`、`127.0.0.1` |
| ME Frp 隧道 | `212126`（`https` 类型，回源 `127.0.0.1:443`） |

## 服务器文件

| 路径 | 说明 |
|---|---|
| `/etc/armed/tls/armed-ca.crt` | CA 公钥证书，分发给客户端安装信任 |
| `/etc/armed/tls/armed-ca.key` | CA 私钥，`0600 root`，不要外传 |
| `/etc/armed/tls/armed-server.crt` | 服务器证书 |
| `/etc/armed/tls/fullchain.pem` | 服务器证书 + CA 链，nginx 使用 |
| `/etc/armed/tls/privkey.pem` | 服务器私钥，`0600 root` |
| `/etc/armed/tls/server.ext` | 续期时使用的 SAN/扩展配置 |

工作区中的 `deploy/tls/armed-ca.crt`、`deploy/tls/armed-ca.cer`、`deploy/tls/armed-server.crt` 只是公钥证书副本，已被 `.gitignore` 忽略；私钥始终只留在服务器。

## nginx

站点配置：`/etc/nginx/sites-available/armed`，同时监听 80 与 443：

```nginx
server_name armed.top armed.p1ece.top;

ssl_certificate     /etc/armed/tls/fullchain.pem;
ssl_certificate_key /etc/armed/tls/privkey.pem;
ssl_protocols       TLSv1.2 TLSv1.3;
```

本地验证：

```bash
curl -k --resolve armed.top:443:127.0.0.1 https://armed.top/healthz
echo | openssl s_client -connect 127.0.0.1:443 -servername armed.top \
  | openssl x509 -noout -subject -issuer -dates -ext subjectAltName
```

公网验证（已安装 CA 的机器可去掉 `-k`）：

```bash
curl -k https://armed.top/healthz
```

## 客户端信任

自签证书默认不被浏览器信任，需要把 `armed-ca.crt` / `armed-ca.cer` 安装到访问设备的受信任根证书中：

- **Windows**：双击 `armed-ca.cer` → 安装证书 → 本地计算机 → 受信任的根证书颁发机构。
- **macOS**：导入“钥匙串访问” → 系统 → 始终信任。
- **Linux**：复制到 `/usr/local/share/ca-certificates/armed-ca.crt`，执行 `sudo update-ca-certificates`。
- **iOS / Android**：作为 CA 配置文件安装，并在系统设置中手动信任。

只应在自己控制的设备上安装这个 CA；CA 私钥一旦泄露，持有者可以签发被这些设备信任的任意站点证书。

> Windows 下用 curl（Schannel）测试自签 CA 时可能报 `revocation status is unknown`，加 `--ssl-no-revoke` 或改用浏览器即可；这不是证书链错误。

## ME Frp 隧道

systemd 服务：`mefrpc-212126.service`，已 `enable --now`：

```bash
systemctl status mefrpc-212126
journalctl -u mefrpc-212126 -f
```

隧道参数：

- 类型：`https`（TLS 透传到本地 443）
- 本地地址：`127.0.0.1`
- 本地端口：`443`
- 公网域名：`https://armed.top`

> 重启客户端时，ME Frp 端可能短暂认为旧会话仍在线并拒绝登记（“隧道当前在线”）。等待约 1 分钟让服务端会话过期，或在 ME Frp 面板强制下线后重试。

## 续期

服务器证书到期前，用同一 CA 重新签发并重载 nginx；也可以重新生成一套 CA（此时所有客户端需要重新安装新的 CA）：

```bash
cd /etc/armed/tls
openssl req -new -key privkey.pem -out server.csr -subj "/CN=armed.top/O=ARMED"
openssl x509 -req -in server.csr -CA armed-ca.crt -CAkey armed-ca.key \
  -CAcreateserial -out armed-server.crt -days 825 -sha256 -extfile server.ext
cat armed-server.crt armed-ca.crt > fullchain.pem
rm -f server.csr
nginx -t && systemctl reload nginx
```

ME Frp 客户端会在重连后读取新的后端证书；如果仍看到旧证书，重启 `mefrpc-212126` 并等待会话过期。
