# yrm_home

自托管的主页导航 + Docker / Compose 管理面板（Go + Vue 3，单二进制，镜像 `ghcr.io/yuanruoming/yrm_home`）。

## 部署

```bash
docker compose up -d
```

打开 `http://<主机 IP>:10443`。第一次打开是 **Initial Setup**，设置管理员用户名和密码（至少 8 位）；之后打开都是登录页。
凭据以 bcrypt 哈希保存在 `data/home.db`，不会出现在 YAML 里。

需要挂载的目录：`./data`（数据库、壁纸、图标）、`/var/run/docker.sock`、Compose 项目根目录（默认 `/docker`）。
镜像带有健康检查，`docker ps` 里显示 `(healthy)` 表示服务和数据库都正常。

> 部署后请立即完成初始化：在完成之前，第一个打开页面的人可以创建管理员。
> 若面板可能被他人先访问，设置 `REQUIRE_SETUP_TOKEN=true`，初始化时需要输入 `docker logs yrm_home` 中打印的令牌。

## 环境变量

| 变量 | 默认 | 说明 |
|---|---|---|
| `LISTEN_ADDR` | `:10443` | 监听地址 |
| `DATA_DIR` | `/app/data` | SQLite、壁纸、图标目录 |
| `STACK_ROOTS` | `/docker` | Compose 项目根目录（逗号分隔，需挂载进容器） |
| `DOCKER_HOST` | `unix:///var/run/docker.sock` | Docker Engine 地址 |
| `REQUIRE_SETUP_TOKEN` | 关 | `true` 时初始化需要日志中打印的一次性令牌 |
| `SETUP_TOKEN` | 空 | 直接指定初始化令牌（优先于上一项） |
| `TRUSTED_PROXIES` | 内网/本机网段 | 反向代理的 IP/CIDR，只有来自这些地址的请求才信任 `X-Forwarded-For/Host/Proto`。默认信任 10/8、172.16/12、192.168/16、127/8，NPM 等内网反代无需配置；填 `none` 表示都不信任 |
| `ALLOWED_ORIGINS` | 空 | 额外允许打开日志/终端 WebSocket 的来源，如 `https://home.example.com` |

## 安全说明

- 面板挂载了 `docker.sock`，**拿到面板管理员 = 拿到宿主机 root**（编辑 Compose、打开容器终端都可以控制整台机器）。这是所有 Docker 面板的固有性质。
- **不要直接暴露到公网**。请放在 VPN（如 Tailscale/WireGuard）或带认证的反向代理后面。
- 反向代理在内网时无需额外配置；如果代理在公网地址上，请把它写进 `TRUSTED_PROXIES`。
- 登录时勾选 Remember me 保持登录 90 天（使用即续期）；不勾选则关闭浏览器后失效。
- 已内置：登录失败 5 次锁定 60 秒（按真实 IP）、写操作 CSRF 校验、WebSocket 同源校验、会话令牌哈希存储、修改密码后注销其他设备、CSP / X-Frame-Options 等安全响应头、上传/抓取的 SVG 在沙箱中提供。

## 更新与备份

- **更新 yrm_home**：Docker › Compose › yrm_home 的 ••• › Update。由一个临时辅助容器拉取新镜像并重建 yrm_home，页面会自动重新连接。需要 Compose 目录和 `data` 都是挂载卷。
- **检查镜像更新**：Docker › Images › Check for Updates，只检查、不下载；有新版本的项目会标 `Update available`，由你决定何时更新。
- **备份**：Settings › Backup › Download Backup，得到一个 zip，包含首页设置、应用、分类、壁纸、图标，以及每个 Compose 项目的 compose 文件和 `.env`。不含管理员账号、登录会话和容器数据卷。`.env` 可能含密码，请妥善保存。
- **还原**：Settings › Backup › Choose Backup File…，先列出内容，勾选后还原。已存在的项目默认不覆盖；还原后不会自动启动任何项目。

## 通知（Telegram）

Settings › Notifications：用 @BotFather 建一个机器人，粘贴 token；在 Telegram 里给机器人发 `/start`，点 **Detect** 自动填入 Chat；**Send Test** 确认能收到，再 **Save**。

会通知：容器崩溃（自己 Stop / Update / Down 不算）、反复崩溃、unhealthy、恢复正常、磁盘超过 90%；每日镜像更新检查默认关闭。只通知，不会自动重启或更新任何东西。

## 长期维护

- 面板本身可以长期不改动。但 Compose 操作使用镜像内自带的 `docker compose` 命令：**宿主机 Docker 升级大版本后，请重新构建一次镜像**（重跑 GitHub Actions 或推一个 commit），以带上新版 `docker-cli` / `compose`，避免出现客户端 API 版本过旧的错误。代码不需要修改。

## 本地开发

```bash
cd web && npm install && npm run dev     # 前端 :5173，代理 /api 到 :10443
go run ./cmd/server                       # 后端 :10443（需先 npm run build 生成 web/dist）
```

测试（不需要 Docker）：

```bash
go test ./...                             # 后端
cd web && npm test                        # 前端（.env 解析）
```
