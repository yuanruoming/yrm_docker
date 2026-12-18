# CLAUDE.md — yrm_docker

## 工作规则（必须遵守）

- **Claude 写代码，并在每批自检通过后直接 `git commit` + `git push` 到 `main`**（用户已同意；commit message 英文、Conventional Commits、**不带 Co-Authored-By**）。GitHub Actions 构建镜像 `ghcr.io/yuanruoming/yrm_docker`。
- **不运行部署、不碰服务器、不重启服务**：用户在面板里点 Update（或按给出的 SSH 指令）后实测。
- 项目处于 **Beta** 阶段。每次只做一小批（一到两个页面或功能），做完交给用户测试，拿到反馈再继续下一批。
- 用户把每次更新 commit 到虚拟机上直接实测，然后回来反馈。
- **语言**：给用户的回复（改动摘要、测试清单、说明）用中文；**产品界面文字、代码、commit message 一律英文**（项目长期保持英文界面）。
- **定位**：只给用户自己一个人用（单管理员、局域网，以后用 NPM 加域名访问）。只为他本人优化，不为「开源给所有人用」做通用化或额外防护。
- **节奏**：一批做完后先说明下一步计划，等用户说「开始」再动手。测试清单要精简，按页面分组。
- **用户提意见时先讨论，不直接改代码**：先回答和给建议，一起决定是并入下一批还是单独处理，用户同意后才动手。小改动（例如只改一句文字）也一样。

### 每次更新结束时，Claude 必须给出以下四项

1. **改动摘要**：简短说明改了什么、涉及哪些文件。
2. **测试清单**：按页面列出，每条写清「具体操作 → 预期结果」。
3. **怎么回复**：
   - 对每条测试回复「通过」或「不通过」
   - 不通过时附截图
   - 后端问题附 `docker logs yrm_docker --tail 50` 的输出
4. **已推送的 commit**：写出 commit 标题和哈希，提醒用户等 Actions 构建完再 Update。

---

## 项目概览

yrm_docker 是一个自托管的「Docker / Compose 管理面板 + 主页导航」，打包为单个镜像 `ghcr.io/yuanruoming/yrm_docker`。

- **后端**：Go 1.24 + chi 路由；SQLite（modernc，纯 Go，无 CGO）保存设置、分类、应用、会话。通过挂载的 `docker.sock` 直接调用 Docker Engine HTTP API（自写轻量客户端 `internal/docker/client.go`）。日志和终端走 WebSocket。Compose 操作调用镜像内的 `docker compose` CLI，项目从 `STACK_ROOTS`（默认 `/docker`）中扫描。
- **前端**：Vue 3 + Vite，xterm.js 实现终端。构建产物通过 `go:embed` 打进二进制（`web/embed.go`）。
- **Files**：浏览、上传、下载 `FILE_ROOTS` 里的目录（1.1.0 起）。
- **功能**：首页是壁纸 + 头像 + Dock + Launchpad 导航；管理员解锁后可以进入 Settings（Apps / Personalize / Account）和 Docker 中心（Overview / Compose / Containers / Images / Network）。

### 目录结构

```
cmd/server/main.go          入口
internal/api/               HTTP 处理器
  router.go                 路由、认证接口、/media、SPA
  security.go               真实 IP、WebSocket 同源校验、安全响应头（第 1 批新增）
  docker.go                 容器、镜像、网络、日志/终端 WS
  compose.go                Compose 扫描、YAML 读写、执行
  settings_apps.go          设置、应用、上传
  favicon.go                抓取网站图标
  files.go                  Files 接口（/api/files/*，含后台任务和 ZIP 下载）
internal/auth/auth.go       管理员凭据、会话、限速
internal/db/                SQLite 迁移、存取
internal/docker/client.go   Docker Engine API 客户端
internal/compose/manager.go Compose 目录与 CLI
internal/files/             文件操作（os.Root 限制范围）、分块上传、属主继承、挂载点检查、后台任务（jobs.go）、压缩解压（archive.go / extract.go）
internal/thumbs/             照片缩略图和磁盘缓存
web/src/App.vue             首页、登录、Initial Setup
web/src/components/
  DockerModal.vue           Docker 窗口外壳：侧边栏页面切换、详情页面包屑、顶栏按钮（第 7 批起只做组装）
  docker/useDocker.js       Docker 共享状态与操作（数据加载、任务进度、Compose/容器操作、自更新、菜单、清理、网络、详情页导航 view）
  docker/*Page.vue          Overview / Compose / Containers / Images / Network 各页（没有设置页）
  docker/ProjectDetail.vue / ContainerDetail.vue  详情页；LogViewer.vue（多容器合并日志）；TerminalView.vue（内嵌终端）；DockerDialogs.vue（所有弹窗）
  docker/docker.css         Docker 页面样式，全部以 .dk 开头（全局样式表，避免和其它窗口冲突）
  FilesModal.vue            Files 窗口；files/useFiles.js（状态、选择、操作）、uploads.js（上传队列）、jobs.js（后台任务）、conflicts.js（重名）、drop.js（拖放）、TransferPanel.vue（右下角传输卡片，挂在 App.vue）、FileList / FileDialogs / DestinationDialog / FolderTree / PhotoViewer / VideoViewer / PdfViewer（PdfPages 画页面） / TextViewer / MusicCard；纯函数在 lib/files.js
  SettingsModal.vue         设置（含 Account 页；About 页是 AboutPage.vue，Backup 页是 BackupPage.vue）
  ComposeEditorModal / FolderPickerModal / WallpaperEditor / LaunchpadOverlay / AppIcon / LiveChart
  ConfirmDialog (+ lib/confirm.js)  全局确认弹窗，禁止用原生 confirm/alert
  Icon.vue          内置 SVG 图标集（按 name 取 path）
  ActionMenu.vue    ••• 按钮，调用共享菜单
  MenuHost.vue (+ lib/menu.js)  全局唯一弹出菜单：右键用 openContextMenu(ev, items)，按钮用 openMenuForAnchor(el, items, opts)；item 支持 sep / heading / disabled + hint / danger / status / meta；opts.search 开启搜索
  ToastHost.vue (+ lib/toast.js) 全局 Toast（顶部居中，离顶 18px，位置不随窗口变，手机上在底部栏上方；新的在最上面，可以往右滑掉；宽 340，成功 / 进行中固定一行，只有错误可以两行，悬停显示全文；文字用短句 `Stopping x…` → `x stopped`，失败 `Could not stop x: 原因`，名字传 `{ name }`，太长时只截断名字；右上角是窗口按钮，右下角是传输卡片）：toast.success（4s）/ error（5s，鼠标悬停暂停，可带 action）/ progress（转圈；结束时用 `toast.success / error(msg, { replace: id })` 在原位换成结果，不要先 dismiss 再新建）。**所有操作提示都用它，不要再在窗口里写 statusMsg/errorMsg**
  TaskProgressModal.vue  Compose 操作进度窗口（步骤 + 结论 + 可展开原始输出），取代旧的 ComposeOutputDrawer
  WindowShell.vue   Settings / Docker 共用的大窗口外壳（左侧边栏 + logo + 顶栏 actions 插槽 + 最大化/关闭）
  BaseModal.vue     共用小弹窗（标题 + × + body + footer 插槽；form 模式回车提交；不点背景关闭）。新弹窗一律用它
  SystemTile.vue    Docker / Settings 的系统图标（Dock 和窗口 logo 共用）
  LoginScreen.vue   全屏登录 / 初始化页
web/src/lib/escape.js       Esc 只关最上层：新窗口/弹窗用 useEscape(() => open, close) 注册（xterm 内的 Esc 不拦截）
web/src/styles/tokens.css   颜色、圆角、字号、窗口尺寸等 CSS 变量
web/src/styles/base.css     全局 .btn(.primary/.danger/.danger-solid/.ghost/.small) .icon-btn .text-in .field .check .card .form-error .form-hint
```

### 构建与运行（由用户执行）

```bash
docker compose up -d --build              # 三阶段 Dockerfile：node 构建前端 → go 编译 → alpine + docker-cli
# 本地开发
cd web && npm install && npm run dev      # :5173，代理 /api 到 :10443
go run ./cmd/server                       # 需先 npm run build 生成 web/dist
```

Claude 用 `go test ./...`、`go vet ./...`、`npm test`、`npm run build` 自检，通过后 commit + push；不做部署。

### 环境变量

| 变量 | 默认 | 说明 |
|---|---|---|
| `LISTEN_ADDR` | `:10443` | 监听地址 |
| `DATA_DIR` | `/app/data` | SQLite、壁纸、图标目录 |
| `STACK_ROOTS` | `/docker` | Compose 根目录（逗号分隔） |
| `FILE_ROOTS` | 同 `STACK_ROOTS` | Files 窗口显示的目录（逗号分隔，容器内外路径要一致） |
| `DOCKER_HOST` | `unix:///var/run/docker.sock` | Docker Engine 地址 |
| `REQUIRE_SETUP_TOKEN` | 关 | 设为 `true` 时，初始化需要输入日志中打印的一次性令牌 |
| `SETUP_TOKEN` | 空 | 直接指定初始化令牌 |
| `TRUSTED_PROXIES` | 本机 + Docker 网段（`172.16.0.0/12`） | 反代的 IP/CIDR；只信任来自这些地址的 `X-Forwarded-*`。`none` = 都不信任。NPM 不在本机 Docker 里时要填 |
| `ALLOWED_ORIGINS` | 空 | 额外允许的 WebSocket 来源 |

---

## 进度

### ✅ 第 1 批：安全加固 + 账号初始化（已完成，用户已应用）

- 去掉默认密码 `admin` 和 `ADMIN_PASSWORD`。无管理员时，点击 Settings 或 Docker 会弹出 Initial Setup（用户名、密码、确认密码，至少 8 位，bcrypt 存储）。旧库只有密码、没有用户名时，也视为需要初始化。
- 解锁弹窗改为 Username + Password。
- Settings 新增 Account 页：修改用户名和密码（需要当前密码），登出、登出所有设备。改密码后其他会话失效。
- WebSocket（日志、终端）做同源校验。
- 登录限速改为按真实 IP（不含端口）计数。移除了 chi 的 `middleware.RealIP`，`X-Forwarded-For` 只信任 `TRUSTED_PROXIES`。
- 会话 token 以 SHA-256 哈希存储（迁移时清空旧会话）。
- 安全响应头：CSP、X-Frame-Options、nosniff。`/media` 使用沙箱 CSP。修复 `/media` 路径前缀校验。
- `/api/bootstrap` 不再返回 `admin_*` 字段。
- 新增 README.md，`docker-compose.yml` 中加入可选环境变量注释。

### 🧪 第 2 批：快速 UI 改动（第 1、4、5、9 项）—— 代码已完成，等待用户实测

> 实现：全局 `user-select` 在 `App.vue` 的非 scoped 样式中；删除按钮用 `.del-btn`（内联 SVG）；旧库 `site_title` 仅当值恰为 `YRM Home` 时迁移为 `yrm_home`。

**1. 全局防误选高亮**
- 原因：界面文字没有禁止选中，按钮、弹窗标题、提示文字一碰就出现蓝底高亮。
- 做法：全局设置 `user-select: none`，只对 `input`、`textarea`、日志内容（`pre`）和 `code` 路径保留可选中复制。
- 现状：只有 `AppIcon.vue`、`FramingModal.vue` 两处局部设置。

**4. `Del` → 垃圾桶 SVG + `Delete`**
- 做法：全站按钮的 `Del` 统一换成垃圾桶 SVG 图标加完整单词 `Delete`。
- 现状：剩 3 处，分别在 `SettingsModal.vue` 应用列表、`DockerModal.vue` 容器列表和镜像列表。

**5. 删掉 Docker Source 描述**
- 做法：去掉 `Unix socket or TCP endpoint used to connect to the Docker Engine.`（`DockerModal.vue` 中的 `.cfg-desc`），只保留标题和输入框。

**9. 统一命名 `yrm_home`**
- 做法：`docker-compose.yml`、容器名、站点标题、内部标识统一为 `yrm_home`。
- 现状：剩下的不一致有 `db.go` 默认 `site_title` 为 `YRM Home`、`main.go` 日志写的是 `yrm-home`、`web/package.json` 的 name 为 `yrm-home-web`、favicon 抓取的 UA 是 `YRM-Home/2.0`。注意：已有数据库中的 `site_title` 不会被默认值覆盖。

第 2 批实测：第 1、2 项通过。反馈带出第 2.5 批。

### 🧪 第 2.5 批：自定义确认弹窗 + Account 排版 —— 代码已完成，等待用户实测

- `web/src/lib/confirm.js` + `components/ConfirmDialog.vue`（挂在 `App.vue`，z-index 100）。用法：`if (!(await confirmDialog({ title, message, confirmText, danger: true }))) return`。**以后不要再用原生 `confirm()/alert()`。**
- Account 页改为居中三张卡片：身份+登出 / 改用户名 / 改密码（各自需要当前密码，后端接口不变）。

第 2.5 批实测：确认弹窗通过；Account 逻辑通过，要求改横排 → 并入 3A。

### 管理中心原则（用户定）
**让用户知道有什么变化，但不要擅自替用户决定什么时候改变系统。** 不做后台自动检查 / 自动更新；只标记，由用户手动触发。以后真有无人值守需求再考虑自动检查。

### 方向调整：Docker 管理改版（参考 Synology DSM / fnOS：不必很专业，日常功能齐全，结果用人话说，原始日志按需展开）
- 侧边栏本来就有，保留；导航名保持 `Compose`（不改名 Projects）。
- 拆分：**3A** 框架+卡片+••• 菜单+进度窗口（含原第 7 项） → **3B** Update（pull + up -d，比较前后镜像 ID；yrm_home 自更新用辅助容器执行）+ External 可控（原第 3 项）→ **3C** Overview（原第 6 项）+ Network（原第 8 项）。
- 自动检查更新（比对 registry digest、显示 Update available）推迟到 3C 之后。

### 🧪 3A —— 代码已完成，等待用户实测
- Account 三栏横排。侧边栏加图标。Compose / Containers 改为卡片：一个主按钮（Start/Stop）+ ••• 菜单。
- Compose 菜单：Edit YAML（**仅在项目完全停止时可用**）/ Restart（需运行）/ Pull Images / Terminal（需运行）/ Down。External 项目全部置灰并提示原因（3B 再放开 Start/Stop/Restart）。
- 点击 Compose 卡片展开：服务列表、状态、端口链接（`http://当前主机:公开端口`）、Logs / Terminal。
- 纯前端，后端未改。

3A 实测：侧边栏、Compose、Containers 通过。Account 能用但「很丑」，先算通过，等 Docker 部分做完后统一打磨。New Compose 编辑器的「Save & Next Step」弹窗文字太技术化（`up -d`、`--build`、完整路径），要精简。用户觉得整体还需要优化，但还没有具体方向。

3A 追加反馈：进度窗口运行中无法关闭、Show details 会把窗口变宽、点击窗口外会误关窗口 → 已在 3B 修复。

### 🧪 3B —— 代码已完成，等待用户实测
- **全局规则：点击背景不再关闭任何窗口**（只有 Launchpad 保留）。窗口只能通过 × / Cancel 关闭。
- 进度窗口：运行中可以关闭（`Run in Background`），任务继续执行，结束后在 Docker 顶栏提示结果；Show details 只增加高度，宽度固定 560px。
- Compose 编辑器：去掉了「Save & Next Step」弹窗，底部改为 `Save` / `Save & Start`；YAML 里有 `build:` 时自动使用 `--build`；去掉 File 下拉框，新建时只有 Name + Location。
- **Update**（••• 菜单第一项，仅运行中可用）：`pull --ignore-buildable` → `up -d`，比较前后的 ImageID，输出 `[result] updated: svc…` 或 `[result] up-to-date`。
- **自更新**（`internal/docker/self.go` + `internal/api/compose_update.go`）：从 `/proc/self/mountinfo`（退而用 hostname）找到自身容器，克隆同一镜像、Env、Mounts，创建 `AutoRemove` 辅助容器执行 `compose -p <project> pull && up -d`，日志写入 `DATA_DIR/self-update.log`。前端轮询 `GET /api/docker/compose/self-update`，`bootId` 变化表示已重启 → 自动刷新页面；`[done]` 而且 bootId 没变 → 已是最新。要求 Compose 目录和 DATA_DIR 都是挂载卷。自身项目的 Start/Stop/Restart/Down 置灰。
- **External**：`POST /api/docker/compose/external-action`，按项目标签逐个 start/stop/restart（跳过自身容器）。Edit YAML、Update、Pull、Down 置灰，悬停时显示 `config_files` 里的宿主机路径。

3B 实测：窗口行为通过；yrm_home 自更新成功；External 暂时没有环境可测，按通过处理。待讨论：后台任务和 Update 结束后用 Toast 通知；桌面右键菜单（现在会弹出浏览器原生菜单）。

### 🧪 3B.1：全局 Toast + 右键菜单 —— 代码已完成，等待用户实测
- Docker 和 Settings 顶栏的 statusMsg/errorMsg 全部换成 Toast；首页旧 toast 删除。
- 后台任务：关掉进度窗口后显示 progress Toast（点击可重新打开窗口）；结束后成功显示绿色 Toast，失败显示红色 Toast 加 `View details`。每次任务是独立的 reactive 对象，可以同时跑多个；TaskProgressModal 放在 Docker 窗口外面，Docker 关了也能打开。
- 右键：`App.vue` 全局 `contextmenu` 监听。input/textarea/select/pre/code/链接/xterm 保留原生菜单，其余位置屏蔽原生菜单。桌面空白处（壁纸 / Dock 底板）弹出桌面菜单；App 图标（Dock、Launchpad）弹出 Open / Open in New Tab / Edit / Pin·Unpin / Delete；Docker 的 Compose 卡片、容器、镜像、Overview 停止列表的右键菜单 = 主操作 + ••• 里的项目。需要登录的操作走 `requireAuth` / `openProtected({ name: 'settings', action, tab })`。
- SettingsModal 通过 defineExpose 暴露 `openTab / openAddApp / openEditApp`。

3B.1 实测：Toast、右键菜单通过。

### 🧪 3C：Overview + Network —— 代码已完成，等待用户实测
- 后端：`GET /api/docker/stats`（运行中的容器并发 8 个，每个 `stats?stream=false` 超时 6s，CPU% 计算方式同 `docker stats`，内存扣除 inactive_file）；`POST /api/docker/networks`（bridge，可选 subnet/gateway/internal）；`DELETE /api/docker/networks/{id}`（拒绝 bridge/host/none 和使用中的网络）。`ContainerSummary.networks` 来自 `/containers/json` 的 NetworkSettings，`/api/docker/networks` 用它反推每个网络挂载的容器和 IP；ports 改为结构化字段（hostPort/containerPort/protocol/project）。
- Overview：Health 卡（绿 / 橙：有正常停止的容器 / 红：退出码非 0、dead、restarting、unhealthy；列出问题容器，附 Logs、Start 按钮）+ Engine 卡 + Resource Usage（只在 Overview 页打开时每 5s 刷新，可按 CPU / Memory 排序）。
- Network：`Networks | Ports` 分段切换；网络卡片可展开查看容器和 IP，••• 和右键里有 Delete；顶栏 `+ New Network`；Ports 按主机端口排序，端口可点击打开。

3C 实测：全部通过。反馈：Overview 的 Health 卡被拉伸到和 Engine 一样高，下方留白；Resource Usage 卡片很矮，页面下半部分空着，整体显得空。

### 后续路线（已和用户确定）
- **第 4 批：安全与登录精简**（🧪 代码已完成，等待实测）
  - 删除 Account 页的 Log Out / Log Out All Devices，以及 `/api/auth/logout`、`/api/auth/logout-all` 接口（自用，不需要）。改密码后仍然注销其他会话。
  - 登录框加 Remember me（默认勾选）：勾选 = 持久 Cookie，90 天滑动续期；不勾 = 浏览器会话 Cookie，服务端 12 小时。`sessions.remember` 列由迁移添加。
  - `TRUSTED_PROXIES` 不填时默认信任内网网段；填 `none` 表示都不信任。
  - `IsAllowedPath` 会解析符号链接（用 resolveExisting 处理还不存在的路径）。
  - 显示名称为 **YRM Home**（标签页标题、site_title 默认值）。代码和容器的标识仍是 `yrm_home`。
  - 不做：初始化时间窗口、Compose 根目录设置向导、私有首页、HTTP 警告。
- 第 4 批实测：标签页、NPM、部署通过。登录方式不符合预期 → 第 4.1 批。
- **第 4.1 批：打开网址就登录**（🧪 代码已完成，等待实测）
  - 新增 `LoginScreen.vue`：全屏登录页（模糊壁纸 + 时钟 + 卡片），没有管理员时显示 Setup 表单。旧的 Unlock / Initial Setup 弹窗已删除。
  - 未登录时 `/api/bootstrap` 只返回 setupRequired 和 lockScreenSettings（标题 + 一张静态壁纸），不返回 apps、categories、wallpapers。
  - `lib/api.js` 的 `setUnauthorizedHandler`：任何受保护请求返回 401 时，App 关闭所有窗口，回到登录页。
  - App.vue 去掉了 openProtected / requireAuth / pendingTarget，统一使用 `openTarget`。Dock、Launchpad、Settings、Docker 只在已登录时渲染。
- 第 4.1 批实测：全屏登录页正常（之前「没变化」是因为已登录，看不到登录页）。用户不要在界面上显示版本号（影响美观）。
- **第 5 批：UI 统一（一）**（🧪 代码已完成，等待实测）：tokens.css + base.css + BaseModal；**Settings 和 Docker 共用窗口外壳**（左侧边栏，顶部 SVG logo 用 Dock 上的同款图标：齿轮 / 鲸鱼）；Account 改成列表式（头像首字母 + 用户名 + Administrator；Username / Password 两行，各带 [Change] 按钮，点击后弹出 BaseModal。**不做「This device / Remembered until」那一行**）；删除闲置的头像代码（`avatar_*` 设置和 `/avatar/upload`）；换装登录页和各种小弹窗。
- 第 5 批实测：通过。commit message **不要**带 Co-Authored-By。
- **第 5.1 批：小修**（🧪 代码已完成，等待实测）
  - Slideshow 间隔下拉框常驻（关闭时 disabled，避免跳动）；去掉 Default 壁纸卡片，选中上传壁纸时顶栏出现 `Use Default`；Apps 页去掉「N apps」。
  - Esc 逐层关闭（`lib/escape.js`）；Compose 编辑器有未保存修改时先确认；进度窗口 Esc = Run in Background。
  - Settings / Docker 窗口关闭时只隐藏（WindowShell 用 v-show），保留页面、搜索、展开、滚动、最大化状态。窗口下方留出 Dock 空间，Dock 在窗口打开时 z-index 65，可直接切换窗口（同一时间只显示一个）；最大化时盖住 Dock。Docker 隐藏时关闭日志/终端抽屉，统计轮询自动停止。
- 第 5.1 批实测：全部通过。
- **第 6 批：UI 统一（二）**（🧪 代码已完成，等待实测）
  - 后端：`internal/docker/storage.go`（`GetDiskUsage` 汇总 `/system/df`，`Prune(kind)`）；`GET /api/docker/disk-usage`、`POST /api/docker/cleanup {targets:[containers|images|buildcache|volumes]}`（先删停止的容器再删镜像；images 用 dangling=false 删所有未使用镜像；volumes 用 all=true）。
  - Overview：状态横幅（含问题容器列表）+ 四个数字块（Projects / Containers / Images / Docker 磁盘占用，点击磁盘块打开清理）+ 下方两栏：Resource Usage 占满高度（顶部 CPU / Memory 合计）| Storage 卡（四类占用 + Clean Up）+ Engine 卡。磁盘占用只在进入 Overview 时读取，不轮询。
  - Clean Up Disk 弹窗：勾选清理项（默认不勾 Volumes，勾上会二次确认），显示可释放空间。
  - Images 页改成卡片 + ••• 菜单；顶栏 ••• 用共用菜单（Prune Dangling Images / Clean Up Disk…）。Docker 的 scoped .btn / .text-in 删除，改用 base.css；颜色改用 tokens。
- 以后再考虑：应用分组（用已有的 categories 表）+ Launchpad 按分组显示、打字搜索、拖动排序（链接多了再做）；Dock 图标显示对应容器的运行状态（`docker_container` 字段）、镜像更新检查、Volumes 页、容器详情。
- Logo / favicon：YRM 是用户的个人标志（yuanruoming，虚构人名，有对应的 .com）。设计要围绕 YRM，不急。

- 第 6 批实测：清理通过，Docker 整体没有违和感。反馈 → 第 6.1 批。
- **第 6.1 批**（🧪 代码已完成，等待实测）
  - 修：镜像 In use（`/images/json` 的 Containers 是 -1，改由容器的 ImageID 统计）；前端 `shortID` → `shortId`。
  - 更新后删旧镜像：Compose Update 对有变化的服务删除旧镜像（`RemoveDanglingImage`：无 tag 才删、不 force）。自更新：辅助脚本把旧镜像 ID 写入 `DATA_DIR/self-update.log.old-images`，新版启动 30s 后读取并删除（辅助容器自身还在用旧镜像，所以不能由它删）。
  - 实时用量改 SSE：`GET /api/docker/stats/stream`（host 事件每秒：/proc/stat、/proc/meminfo 的整机 CPU / 内存；containers 事件每 2 秒：每个运行中容器一条 Docker 流式 stats）。旧的 `/api/docker/stats` 已删除。前端只在 Overview 可见时连接。
  - Overview：Host CPU / Host Memory 两张 2 分钟折线图（`LiveChart.vue`）；右栏 Storage 卡撑满（环形图 + 图例 + 可释放空间），与左栏底边对齐。
- 第 6.1 批实测：Overview 通过，删 `<none>` 报错（镜像 ID 二次编码）→ 第 7 批修。更新清理留到下次 yrm_home 自更新时测。
- **第 7 批**（🧪 代码已完成，等待实测）
  - 小修：后端 `pathParam()` 统一解码路由参数（修镜像 ID 二次编码）；Docker 错误只取 `message`（`apiError`）；Overview 去掉 live、表头点击排序（Container / CPU / Memory），点容器行进详情。
  - `DockerModal.vue` 拆分为 `components/docker/*`（见目录结构）。
  - 详情页（窗口内跳转，面包屑「来源页 › 名称」，Esc 返回来源页）：点 Compose / 容器卡片进入，去掉展开；卡片保留主按钮、端口链接、•••。Project：Overview（服务列表）/ Logs（合并日志，`服务名 |` 前缀着色，服务筛选，Follow，Copy）/ YAML（只读，停止后可 Edit）/ Terminal（选服务）。Container：Logs / Terminal / Info（inspect 摘要：基本信息、网络、挂载、环境变量）。••• 的 Logs / Terminal 跳到对应标签。底部抽屉 LogDrawer / TerminalDrawer 已删除。
  - README 加「长期维护」：宿主机 Docker 大升级后重新构建镜像。
- 第 7 批实测：删 `<none>`、自动删旧镜像、窗口切换保留详情通过。反馈 → 7.1。
- **第 7.1 批**（🧪 代码已完成，等待实测）：参考 DSM / 飞牛。
  - Compose 详情标签：Info · YAML · Terminal · Logs（默认 Info）。Info = 汇总（运行数 / CPU / 内存）+ 每个服务一张卡（状态、镜像、端口、实时 CPU / 内存、Terminal / Logs 按钮）。
  - 容器详情标签：Info · Terminal · Logs（默认 Info）。Info 只放基础：状态、镜像、创建时间、重启策略、实时用量、端口、网络 IP、挂载；**不显示环境变量**。
  - 标签和该标签的工具同一行（`DetailTabs.vue` 放进 LogViewer / TerminalView 的 `left` 插槽）；日志服务筛选改下拉框，加 Download（.txt）。
  - 终端自动选 shell（`shell=auto`：有 bash 用 bash，否则 sh），去掉下拉框。
  - 详情页实时用量复用 `/api/docker/stats/stream`（`docker/liveStats.js`）。Overview 表头排序改为高亮，不要箭头。
- 7.1 实测反馈：卡片化太空；Start/Stop 不要弹窗；YAML 直接页内编辑；单个服务要能单独启停。→ 7.2。
- **第 7.2 批**（🧪 代码已完成，等待实测）
  - Compose 详情 Info = 一行汇总 + 服务表格（服务 / 状态 / 镜像 / 端口 / CPU / 内存 / 单服务 Start·Stop、Terminal、Logs；右键还有 Restart）。容器 Info = 一个面板分组（Status / Connections / Storage）。
  - 顶部只留 Start/Stop：**部分运行时显示 Start**（`up -d` 只拉起没跑的）。其他进 •••：Build · Restart · Update │（列表页多 Logs · Terminal）│ Down。Pull Images、Edit YAML 菜单项已删。
  - Build = `up -d --build --force-recreate`。**未应用改动检测**：`GET /api/docker/compose/hashes?dir=`（`compose config --hash "*"`）对比容器标签 `com.docker.compose.config-hash`（`ContainerSummary.composeConfigHash`），有差异时 ••• 和 Build 项显示橙点，Info 顶部提示条带 Build 按钮。
  - 单服务：`POST /api/docker/compose/action` 新增 `services: []`（仅 up/stop/restart，服务名校验）。
  - Start / Stop / Restart（项目和单服务）只用进度 Toast（`streamTask(..., quiet)`），失败 Toast 的 View details 打开进度窗口；Build / Update / Down 保留窗口。
  - YAML 标签页内编辑（运行中也可编辑），Save / Cancel，Tab 缩进、Ctrl+S 保存；有未保存修改时切标签、Esc、面包屑、侧边栏都会先确认（`setLeaveGuard`）。新建 Compose 仍用 ComposeEditorModal。
  - 菜单项支持 `dot` / `note`；ActionMenu 支持 `dot`。
- 7.2 实测：YAML 通过。反馈：端口列对不齐；错误 Toast 要自动消失；Down / Delete 要分开；进详情要等 ~2s 才有 CPU / 内存。→ 7.3。
- **第 7.3 批**（🧪 代码已完成，等待实测）
  - 端口在服务表格和 Info 面板左对齐。错误 Toast 5 秒消失，悬停暂停（`pauseToast` / `resumeToast`）。
  - Delete 项目：••• 最底部 `Delete…`（Down 保留，Down 不删文件和数据）。`POST /api/docker/compose/delete {dir, project, volumes}`：`down`（可选 `--volumes`）→ `RemoveProjectDir`（必须在 stack root 内、不能是 root 本身、目录里要有 compose 文件）。自身 / External 禁用。
  - 实时用量：`docker/liveStats.js` 全局共用一条 SSE，页面订阅计数，最后一个离开 4 秒后断开；数值缓存，再进入立即显示。后端连上 400ms 后先推一次 containers，之后第 1 秒、每 2 秒。
  - 日志：`docker/logCache.js` 每容器缓存 1000 行；再次打开先显示缓存，再用 `?since=秒.纳秒` 只接新行（去重）。首次打开等历史收齐（静默 150ms，最多 1.2s）一次性显示并停在底部。
  - Refresh 改为图标按钮（转一圈，最少 0.7s）。`GET /api/docker/events`（SSE，Docker `/events` 过滤 exec / health 等噪音，500ms 合并）→ 前端 `loadData(true)` 静默刷新；只在 Docker 窗口打开时连接。`loadData` 同一时间只跑一个，期间的请求合并成一次。
- 7.3 实测：通过。反馈：终端不支持 Ctrl+C/V；Overview 横幅随问题数变高，导致下方跳动。
- **第 7.4 批**（🧪 代码已完成，等待实测）
  - 终端：有选中文字时 Ctrl+C 复制，否则照常中断；Ctrl+V 粘贴；Ctrl+Shift+C/V 同样可用（`attachCustomKeyEventHandler`）。
  - `lib/clipboard.js` 的 `copyText`：局域网 HTTP 下 `navigator.clipboard` 不可用，退回 `execCommand('copy')`。日志 Copy 也改用它。**以后复制一律用 copyText。**
  - Overview 横幅固定 68px 一行：1 个问题直接写名字 + 原因 + Logs / Start；多个问题只写数量 + `View ▾` 菜单（逐个进日志，另有 Start All）。
- 7.4 实测：之前全部通过。路线确定：A（应用关联容器状态）→ 镜像更新（B+E 合并，**不主动提醒**，像 fnOS 在 Images / 卡片上标「Update available」+ 更新按钮，由用户决定）→ 正式版准备（备份还原、版本号 + About、健康检查、测试、`.env` 编辑、手机检查、Logo）→ v1.0。C（分组 / Launchpad）慢慢做。手机用浏览器 / PWA，不做原生 App。
- **第 8 批：A 应用关联容器**（🧪 代码已完成，等待实测）
  - `GET /api/apps/status`（`internal/api/app_status.go`）：按 `apps.docker_container`（容器名，重建后不变）返回 `{appId: {state: running|stopped|problem|missing, containerId, container, status}}`；Docker 不可用时返回空，不误报。
  - 首页每 30 秒轮询（页面可见时；关闭 Docker 窗口、切回标签页时也刷新）。AppIcon 新增 `status`：停止 = 红点 + 图标变灰，问题 = 橙点，找不到容器 = 灰点；运行中不显示。
  - 点击已停止的应用：确认「Start & Open」→ 先开空白标签页（保留用户点击）→ 启动容器 → 等 1.5 秒 → 跳到应用网址。
  - Add / Edit App 新增 Container 下拉框（列出所有容器），按 URL 端口或名称给出「Use xxx?」建议。
- 第 8 批实测：基本通过（第 7 条未测）。Logo 定为 **A（精修现有 Y）**，用户偏好简洁，其余方案都不要。
- **第 8.1 批**（🧪 代码已完成，等待实测）
  - `tokens.css` 加 `color-scheme: dark`，`base.css` 给 `select option` 深色底（修 Windows 下拉框白底白字）。
  - 图标抓取重写（`favicon.go`）：先取网页 `<title>`（跟随跳转）；候选按清晰度排序（SVG > manifest 大图 > apple-touch-icon > favicon.ico）；**按文件内容判断是不是图片**（单页应用对任何路径都回 HTML）；网站没有就用 Dashboard Icons（jsDelivr，`homarr-labs/dashboard-icons`，按镜像名 / 应用名 / 标题 / 域名前缀猜 slug）；失败时说明原因（连不上 / 没有图标）。请求体可带 `name`、`image`，返回 `{icon, title, source: site|library}`。
  - `lib/homeApps.js`：`webPort`（跳过数据库 / 消息队列端口）、`addContainersToHome`（按容器名去重，默认 Pin，Toast 带 Undo）、`appsChanged`（App.vue 监听后重载）。
  - 入口：新建 Compose 编辑器底部「Add web services to Home」（默认勾，Save & Start 成功后执行）；容器 •••、Compose •••、服务行右键都有 Add to Home。
  - Add App：贴上 / 离开 URL 输入框自动关联容器（按端口）、抓图标、填名字（只填空的字段）；容器平时显示一行（状态点 + 名字 + auto），点 Change 才出现下拉框。
  - Logo A：`web/public/favicon.svg` 更新；`apple-touch-icon.png`（180，满版）和 `icon-512.png`（圆角，给以后 PWA）用 scratchpad 的 `render_icon.py`（纯 Python）生成；登录卡片顶部加 logo。
- 8.1 实测：抓图标很慢。查明 yrm_home 容器连不上宿主机局域网 IP（`192.168.0.252:3001` 超时），外网正常。浏览器控制台的 CSP 报错来自浏览器扩展（content.js），无害。
- **第 8.2 批**（🧪 代码已完成，等待实测）
  - `favicon.go`：网页地址并行尝试（原网址 + 关联容器时的 Docker 网关:公开端口 + 容器 IP:容器端口，`containerAddresses` / `defaultGateway` 读 `/proc/net/route`）；网站候选和图标库都并行下载（最多 8 个，按排序取第一个成功的）；整体 6 秒、单请求 3 秒；网页连不上就跳过网站候选。日志 `[icons] host via …: page …, total … → site|library|none`。请求体新增 `container`。
  - 前端：自动生成先建应用（🌐 占位、服务名），后台再补图标 / 名字；Add App 先用容器名填名字，图标位置转圈。
- 8.2 实测：Add to Home、whoami+redis、下拉框颜色通过。日志显示 Docker 网络路线也没通（`via -`），图标靠图标库，约 3 秒，用户接受。
- **第 8.3 批**（🧪 代码已完成，等待实测）
  - 进度窗口：输出常驻展开（去掉 Show/Hide details），固定高度 260px；逐行显示（30ms 一次，积压多时加速；任务结束或事后打开则一次显示）；`
` 覆盖当前行；同一镜像层（12 位 ID）的进度行原地更新；进度条 `[===>  ]` 改为 `8.8MB / 29.7MB (30%)`。
  - 容器 Info 闪动：原因是先画面板、inspect 回来后才加 Network / Storage 行。`ContainerSummary` 新增 `mounts`，Created / 网络 / 挂载都直接用列表数据，inspect 只补重启策略（模块级缓存）。
  - Add App 的 Container 点 Change 改为弹出共用菜单（✓ 标当前），不再把这一行换成下拉框；MenuHost 加最大高度 + 滚动。
  - 图标日志加 `tried …`，列出尝试过的地址。
- 8.3 实测：全部通过（图标日志 `tried` 正常）。
- **第 8.4 批**（🧪 代码已完成，等待实测）
  - 进度窗口完全固定：高度固定 500px，删掉结果框和底部按钮，只留 ×（运行中 = 隐藏，继续后台执行）。结果一律 Toast（窗口开着也弹；隐藏时失败 Toast 带 View details）；窗口里只有步骤 + 原始输出。
  - 共用菜单 `MenuHost`：item 新增 `heading`（分组标题）、`status`（状态点）、`meta`（右侧灰字）、`keywords`、`always`（搜索时保留）；`openMenuForAnchor(el, items, { search, placeholder, empty })`。有搜索框时打开瞬间锁定高度和弹出方向，打字不动；↑↓ / 回车 / Esc；菜单内滚动不再关闭菜单。
  - Add App 的 Container 选择：Suggested 放最前，按 Compose 项目分组（无项目归 Other），每行状态点 + 公开端口；超过 8 个容器才出现搜索框；最后一项 None (don't link)。
- 8.4 实测：通过。反馈：悬停提示太多、浏览器「请填写此字段」气泡、菜单滚动条挡字 → 并入第 9 批。
- **第 9 批：镜像更新检查（只手动）+ 小修**（🧪 代码已完成，等待实测）
  - 小修：去掉一看就懂的按钮提示（×、最大化、刷新、•••、有文字的按钮）；只留置灰原因和纯图标小按钮的提示。`lib/validate.js`（main.js 安装）拦截 `invalid` 事件：不弹浏览器气泡，字段加 `.is-invalid` 红框并聚焦第一个，输入后消失。MenuHost 列表溢出时才留滚动条位置（`.scrolls`）。
  - 后端：`internal/api/image_updates.go`、`internal/docker/updates.go`、`internal/db/image_updates.go`（表 `image_updates`，设置 `image_updates_checked_at`）。`POST /api/docker/image-updates/check`：对有 RepoDigests 的镜像的每个 tag 调 Docker `/distribution/{ref}/json`（不下载），4 并发、单个 20s。全部失败时不更新 Last Checked、返回 502；单个失败保留旧 digest 并记错误。
  - `/api/docker/images` 每个镜像带 `update`（available / current / failed / local）、`updateError`、`lastUpdated`（Docker 的 `Metadata.LastTagTime`，按镜像 ID 缓存），以及顶层 `lastChecked`。本地拉取时间晚于检查时间 → 视为 current（避免检查后又更新造成误报）。
  - `/api/docker/containers` 每个容器带 `updateAvailable`：检查结果显示有新版本，或容器的 Image 显示为 `sha256:`（新镜像已拉取、tag 已移走，只差重建）。
  - 前端：Images 顶栏 `Check for Updates`；页面顶部一行 `Last checked … · N updates available`；镜像卡片 `Update available`（蓝色 pill）/ `Check failed`（悬停看原因）/ `Updated 3 days ago` / `Built locally`；••• 有 Pull Update。Compose 卡片 `Update available`；项目详情 Info 蓝色提示条 + Update 按钮（停止或 External 时只有文字）；服务表格镜像后面 `Update` 小标签。**没有橙点、没有通知、没有后台轮询。**
- 第 9 批实测：通过（第 12 条自更新标记未测）。
- **第 10 批：.env 编辑 + About + 小修**（🧪 代码已完成，等待实测）
  - 小修：Check for Updates 文字固定，检查中只把图标换成转圈。`lib/validate.js` 只拦截浏览器气泡并聚焦第一个空字段，**不加红框**（用户：输入框本身就是提示）。
  - 版本：`internal/version`（Version / Commit / Date 由 `-ldflags -X` 注入，本地为 `dev`）；Dockerfile `ARG VERSION/COMMIT/BUILD_DATE`；workflow `fetch-depth: 0` + `git describe --tags --abbrev=0`。`GET /api/about`；自更新状态带 `version`。前端 `lib/about.js`：yrm_home 的 Compose 卡片副标题显示版本；自更新重载后 Toast `yrm_home updated: 旧 → 新`（sessionStorage 传递）。
  - About：Settings 侧边栏底部（`navBottom`），`AboutPage.vue`：logo + 一句介绍 + Version / Build / Running + GitHub / Releases / Image 链接 + 致谢。首页、登录页仍不显示版本。
  - `.env`：`GET/PUT /api/docker/compose/env`（`ReadEnv` / `SaveEnv`，保留原文件权限）。Compose 详情标签 Info · YAML · .env · Terminal · Logs。`EnvEditor.vue` + `lib/envfile.js`：Table / Text 两种模式；未修改的行原样写回（注释、引号保留）；YAML 里 `${VAR}` / `${VAR:-默认}` / `$VAR` 未设置的列在提示条（点一下添加，Add All）；名字输入有 datalist 补全（YAML 变量 + TZ / PUID / PGID，TZ 取浏览器时区，PUID/PGID 填 1000）；YAML 没用到的标 `unused`（有 `env_file: .env` 时不标）；名字含 PASS / SECRET / TOKEN / KEY 的值遮住（👁 切换，用 text-security 避免密码管理器）。保存后不重启，靠 Build 橙点提示应用。新建 Compose 编辑器下方提示需要设置的变量。
- 第 10 批实测：通过（.env 用 alpine 测试项目测过）。反馈 → 10.1。GitHub 上还没有 Release 和 tag（本地有 `v1.0.0-beta.1` 未推送），所以构建出的版本显示 `dev`。
- **第 10.1 批**（🧪 代码已完成，等待实测）
  - 更新检查提速：只查**有容器在用**的镜像；8 并发、单个 8s；响应改为逐行 JSON（`{total}` → 每个 `{done}` → `{result}` / `{error}`），进度 Toast 显示 `x / n`（`toast.update`）；日志 `[updates] N images in Xs, M failed, slowest: ref Ys`。未在用的镜像不显示更新状态。
  - About 去掉 Releases 链接（到 v1.0 建 Release 再加）。
  - `.env`：去掉提示条和 Add All；YAML 用到但没设置的变量作为表格里的虚线灰色行（值为空时不写入文件，有默认值时 placeholder 显示 `Default: x`，TZ / PUID / PGID 聚焦时才填建议值）；去掉 datalist 和预设 TZ / PUID / PGID；空状态居中；密码的眼睛按钮在输入框内。
  - Compose 详情：Build / Update 提示条改为标题旁可点击的标签 `Changes not applied`（橙）/ `Update available`（蓝），表格位置不再变化。
  - 只用来看的文字（镜像、IP、挂载、路径）不再用等宽字体和底色：`base.css` 全局 `code { font-family: inherit }`；只有编辑器、日志、终端用等宽。
  - **端口改为 10443**（程序默认、Dockerfile、compose、vite 代理）。用户手动 SSH 改宿主机 compose 为 `10443:10443` 后再更新，这次不能用自更新。
- 10.1 实测：大部分通过（Update 没环境测）。8 秒超时导致 Docker Hub 镜像全部 Check failed；宿主机 curl 拿 Docker Hub 令牌只要 0.66s，慢在 Docker 守护进程那一层 → 10.2。
- **第 10.2 批**（🧪 代码已完成，等待实测）
  - 更新检查改为**后端直接问仓库**（`internal/docker/registry.go`）：解析 ref（Docker Hub 补 `library/`）→ `HEAD /v2/<repo>/manifests/<tag>`（Accept 含 OCI index / manifest list，返回的 digest 与 RepoDigests 一致）；401 时按 `WWW-Authenticate` 匿名取令牌；共用连接，令牌按 host|repo 缓存，令牌地址按 host 缓存（之后省掉 401 往返）。直接请求失败（私有仓库等）退回守护进程 `/distribution`（`CheckDigest`，返回 via=direct|daemon）。单个超时恢复 20s（直接请求最多 10s）。日志 `(direct N, daemon M)`，失败的逐条记录。本机实测每个约 0.55s。
  - 新建 Compose 编辑器：YAML 上方 `compose.yaml | .env` 切换（窗口大小不变）；`.env` 列出 YAML 用到的变量，填值即可（有默认值显示 `Default: x`，TZ / PUID / PGID 聚焦时给建议值，密码遮住）；标签上的数字 = 没有默认值又没填的个数。`/api/docker/compose/save` 新增 `env`：写完 compose 文件后、启动前写入 `.env`（`AddEnv`：已有 `.env` 时只追加还没有的变量）。删掉了旧的「Needs X…」提示。
- 10.2 实测：通过（7 个镜像 2.4s / 1.0s，全部 direct）。反馈 → 10.3。
- **第 10.3 批**（🧪 代码已完成，等待实测）
  - 修：不经过 Check、直接用 Compose Update / 自更新更新后，仍显示 Update available。原因：「检查后又拉过」依赖 Docker 的 `LastTagTime`，用户的 Docker（containerd 镜像存储）不填这个字段。改为 `image_updates.local_id`：检查时记下 tag 对应的本地镜像 ID，之后 ID 变了 = 检查后更新过 → 算 current（`staleResult`）。旧数据没有 local_id，再检查一次后生效。
  - 删除「Updated X ago」（同样依赖 LastTagTime，一直拿不到）和 `ImageTagTime`。
  - 新建 Compose 的 `.env` 数字：位置常驻（0 时透明），YAML 停止输入 0.5s 后才重新计算变量；切到 .env 或保存时立即计算。
- 10.3 实测反馈（并入 10.3 修正）：`.env` 数字只有点开 .env 才出现——watch 写在 `form` 声明之前，Vue 收集依赖时 TDZ 报错被吞，watch 失效；已移到 `form` 之后。进度窗口里图层行有的带 `✔`、有的不带，左右错一格，而且带 `✔` 的行匹配不到图层、不会原地更新；`TaskProgressModal` 的 `LAYER_RE` 允许前面有状态符号，图层行统一成 4 空格缩进、不带符号。yrm_home 更新后仍显示 Update available：是升级前的旧检查记录没有 local_id（一次性），需要用 nginx 降级重打 tag 的方法验证。
- 10.3.1 实测：通过（nginx 测试改用 yrm_home 镜像验证，进度窗口对齐等有更新时再测）。
- **第 11A 批：Compose 任务不依赖网页连接**（🧪 代码已完成，等待实测）
  - 原因：Compose 命令用的是请求的 context，刷新 / 关闭网页会中断正在执行的 `up -d`，可能留下「旧容器删了、新的没建」。
  - `internal/api/tasks.go`：`runTask` 在后台 goroutine 执行（自己的超时：命令 15 分钟、删除 5 分钟），请求只跟随输出（断开不影响任务）；输出最多保留 4MB；结束 10 分钟后清除。**同一项目目录同时只允许一个任务**（409）。`GET /api/docker/tasks` 列出任务（带前端给的 `X-Task-Label`，URL 编码的 JSON：kind / subtitle），`GET /api/docker/tasks/{id}/stream` 从头重放并继续跟随。
  - 已改：compose action（含单服务）、保存并启动、Update、Delete。External 操作（Engine API，很快）和自更新（本来就由辅助容器执行）不变。
  - 前端：`streamTask` → `followStream`；响应头 `X-Task-Id` 记入 `followed`；Docker 第一次加载数据时 `resumeTasks()` 接回还在跑的任务（进度 Toast，点开看窗口，结束照常 Toast）。
- 11A 实测：直接关掉标签页后任务照样完成（第 3 条）通过；其余按通过记录。
- **第 11B 批：备份 / 还原**（🧪 代码已完成，等待实测）
  - Settings 新增 Backup 页（`BackupPage.vue`，图标 `archive`）。
  - `GET /api/backup` 下载 zip：`manifest.json`（app / format / version / created / 数量 / projects[{name, dir, file, env, path}]）、`home.json`（settings + categories + apps，`db.ExportHome`）、`media/wallpapers|icons/*`、`projects/<n>/<compose 文件>` 和 `.env`。**不含**账号（`admin_*` 设置）、会话、`image_updates_checked_at`、容器数据卷。
  - 还原两步：`POST /api/backup/inspect`（上传，存为 `DATA_DIR/restore-pending.zip`，返回内容和每个项目 exists / allowed）→ `POST /api/backup/restore {home, projects:[index]}`。Home = 先写媒体文件，再 `db.ImportHome`（事务：清空 apps / categories 后按当前表的列插入，settings 逐个覆盖；账号不动）。项目 = `SaveYAML` + `SaveEnv`，不启动。`DELETE /api/backup/pending` 丢弃上传。
  - 前端：已存在的项目默认不勾；不在 stack roots 内的项目不能选；确认弹窗说明会替换 / 覆盖什么；还原 Home 后 `emit('refresh')` 重新载入首页数据。
  - 进度窗口图层行缩进 4 → 2 格。
  - 测试：`internal/db/backup_test.go`（导出导入、账号不受影响）、`internal/api/backup_test.go`（下载 zip → 删除 → 还原）。
- 11B 实测：全部通过。反馈：Backup 页两张限宽卡片居中太空 → 12。
- **第 12 批：Backup 排版 + 健康检查**（🧪 代码已完成，等待实测）
  - Backup 页改成 Account 式整宽列表：Back Up / Restore 两行，按钮在行右侧（上传后 Restore 行右侧变成 Cancel / Restore Selected）；内容清单是下方整宽卡片，占满剩余高度、内部滚动。
  - 健康检查：`/api/health` 检查数据库（Docker 不可用不算不健康），返回版本；`yrm_home healthcheck` 子命令（按 LISTEN_ADDR 的端口请求 127.0.0.1，退出码 0 / 1）；Dockerfile `HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3`。
- 12 实测：全部通过（docker ps 显示 healthy，healthcheck 返回 0）。健康状态显示在 Containers 页的副标题和容器详情 State，Compose 页不显示（有意：unhealthy 由 Overview 横幅提醒）。
- **第 14 批：自动化测试 + 注释清理**（🧪 代码已完成，等待实测；不改功能）
  - 新测试：`compose/manager_test.go`（IsAllowedPath、RemoveProjectDir 拒绝根目录 / 无 compose 文件 / 根目录外、AddEnv 不覆盖已有变量、SaveEnv 需要 compose 文件）、`docker/updates_test.go`（NormalizeRef、HasDigest）、`api/image_updates_test.go`（annotateImages 各种状态、checkableRefs）。前端 `web/src/lib/envfile.test.js`（Node 自带 `node:test`，`npm test`）。
  - **以后改动后自检：`go test ./...` + `cd web && npm test` + `npm run build`。**
  - 注释：删改版历史和过时说明（Phase 3 & 4、30-day、v2/v3 标签、Native macOS…）；删掉两段一次性迁移（site_title 临时默认值、头像设置清理，用户的库早已执行过）。
  - README：部署（10443、登录页、需要挂载的目录、健康检查）、更新与备份、测试命令。
- 14 实测：通过。用户指出不改界面的批次不需要他测试 → 见下方「测试清单规则」。
- **第 15 批：Resource Usage 按项目合并**（🧪 代码已完成，等待实测）
  - Overview 用量表：每个 Compose 项目一行（运行中容器的 CPU / 内存相加，显示「N containers」），不属于项目的容器各一行；点项目行进项目详情，点容器行进容器详情。表头 Name / CPU / Memory。
  - 行从容器列表生成（打开窗口时已有），数字没到前显示 `—`，不再整表空白后突然出现。
  - 实时用量在 **Docker 窗口打开时**就开始连接（`DockerModal` 调 `useLiveStats(() => props.open)`），关窗 4 秒后断开。
- 15 反馈：刷新后数字仍要等约 1 秒（CPU 需两次采样、刷新清空前端缓存），用户质疑表的必要性 → **用量表整个拿掉**（15.1）。
- **第 15.1 批**（🧪 代码已完成，等待实测）
  - Overview：去掉 Resource Usage 列表，只留 Host CPU / Host Memory 两张曲线图，上下各占卡片一半高度，下方一行「containers xx% / xx MB」合计（没数据时 `—`）。每个服务的用量看项目详情。`liveStats.js` 删掉 `statsList` / `statsLoaded`。
  - 进度窗口：所有输出行顶格（去掉开头空格和 compose 的状态符号），图层 ID 都是 12 位，状态自然成列。
  - 以后若要在列表上比较各项目用量：Compose 卡片在 Start/Stop 左边放固定宽度、右对齐的 CPU / 内存，并让后端在网页离开后继续保留约 2 分钟的数字（刷新后立刻有值）。目前不做。
- 15.1 实测：Overview 通过（进度窗口顶格等有更新时自然测试）。用户决定 v1.0 前先做通知，选 Telegram（WhatsApp 官方接口要企业账号、收费）。
- **第 16 批：问题通知（Telegram）**（🧪 代码已完成，等待实测）
  - `internal/notify`：`telegram.go`（`Send`、`DetectChat` 用 getUpdates 找最近给机器人发消息的 chat；`TelegramAPI` 可在测试里替换）；`tracker.go`（纯逻辑，有测试）：
    - 崩溃 = `die` 且退出码非 0（或 oom），且 60 秒内没有 `kill`（Stop / Restart / Update / Down 都会先 kill）。同容器同类 10 分钟内只发一次。
    - 10 分钟内 3 次崩溃 = 「keeps crashing」（30 分钟一次）。`health_status: unhealthy` → unhealthy；`healthy` → 恢复。崩溃后重新运行满 60 秒且不是 unhealthy → 「running again」（只在发过问题消息时才发恢复）。容器按名字跟踪（重建后不变）。
    - `DiskWatch`：≥90% 发一次，降到 85% 以下才会再发。
  - `internal/api/notify.go`：后台 watcher（只在 token + chat 都填了时连 Docker events）；每 30 秒检查恢复、每 10 分钟查磁盘（`DATA_DIR` 和 stack roots 所在磁盘，`disk_linux.go` 用 statfs）；每日更新检查（开关默认关，上次检查超过 24 小时才跑，复用 `runImageUpdateCheck`，已通知过的 tag+digest 记在 `notify_updates_seen`，不重复通知）。
  - 设置存在 `notify_config`（JSON：token、chatId、events）。`GetPublicSettings` 排除 `notify_*`；备份包含 `notify_config`（还原后通知照常），不含 `notify_updates_seen`。
  - 接口：`GET/PUT /api/notifications`、`POST /api/notifications/detect {token}`、`POST /api/notifications/test {token, chatId}`。
  - 前端：Settings › Notifications（`NotificationsPage.vue`，图标 bell / send）：Telegram 行（On/Off 标签、Send Test、Save）+ Bot token（遮住，👁）/ Chat（Detect 后显示「Sends to 名字」）；下方「Notify me when」6 个开关，点了立即保存。
  - 消息不带时间（Telegram 自己有收到时间，也避开容器时区问题）。
- 16 实测：通过（「running again」未测，等自然发生）。Detect 失败是因为 /start 发给了 @BotFather → 错误提示写出机器人名字。眼睛按钮统一为 base.css 的 `.eye-btn` + `.text-in.masked`（.env 和 token 共用）。
- **第 16.1 批**（🧪 代码已完成，等待实测）：`notify_config.enabled` 手动开关（base.css 新增通用 `.switch`）；第一次 Save 补全 token + chat 时自动打开，之后只认手动；token / chat 为空时强制关闭；关掉时 watcher 断开 Docker events。旧配置没有 enabled 字段视为开。`chatName` 一并保存，状态行显示「On · sends to 名字 / Paused / Not set up」。去掉页面上的教学文字（自用）。
- 用户已把 GitHub 仓库改名为 `yrm_docker`，本地 remote 已改为 `https://github.com/yuanruoming/yrm_docker.git`。**第 17 批：改名 YRM Docker**（显示名、界面文字、程序 / 镜像 / 辅助容器名、Go 模块名、站点标题迁移；结束时给用户可复制的 SSH 指令，这次不能自更新）。
- 16.1 实测：通过。仓库改名后 Actions 把镜像推到 `yrm_docker`，服务器还拉 `yrm_home` → 自更新「已是最新」；用户已 SSH 把 compose 的 image 改为 `ghcr.io/yuanruoming/yrm_docker`。从第 17 批起由 Claude commit + push。
- **第 17 批：改名 YRM Docker**（🧪 已推送，等待实测）
  - 显示名 `YRM Docker`（标签页、登录页、About、site_title 默认值；库里恰为 `YRM Home` 的自动改）。标识 `yrm_docker`：Go 模块、程序 `/app/yrm_docker`、辅助容器名和标签、compose 的 name / service / container_name、package.json、界面提示。
  - 数据库文件 `home.db` → `yrm_docker.db`：启动时 `renameLegacyDB` 一次性改名（连同 -wal / -shm，主文件最后改）。旧备份（manifest app = `yrm_home`）仍可还原。
  - 服务器：目录 `/docker/yrm-home` → `/docker/yrm-docker`（项目名随目录变为 `yrm-docker`），容器名 `yrm_docker`；这次用 SSH，不能自更新。
- 17 实测：大致通过。
- **第 18 批**（🧪 已推送，等待实测）
  - Telegram：token / Chat 平时只读（token 只露后 4 位，Chat 显示名字 · ID），右上 Send Test · Change（未设置时 Set Up）· 开关；修改只在 BaseModal 里（Detect、Send Test、Save）。
  - 壁纸：每张各自的位置 / 缩放 / Dim，存 `wallpaper_frames`（JSON，按文件名；`lib/wallpaper.js` 的 `frameOf` / `frameStyle`，有测试）。卡片悬停：右上 × 删除（先确认，同时删 frame 和 playlist 项）、右下 ✎ 打开 `WallpaperEditor.vue`（拖动、Zoom、Dim、‹ › 切换、Reset，改动暂存，一次 Save）。缩略图按 frame 显示。去掉 Blur 和 Blur/Dim 卡片、顶栏 Edit Position、`FramingModal.vue`。旧的全局位置：首页对当时选中的壁纸继续生效，换壁纸 / 保存时写入那张的 frame（`keepLegacyFrame`）。
- 18 实测：通过。18.1：壁纸默认不加 Dim（`DEFAULT_FRAME.dim = 0`，旧的全局 `wallpaper_dim` 不再沿用），只有在编辑窗口里调过的照片才变暗。
- 18.1 实测：通过。
- **第 19 批：Logo A 精修**（🧪 已推送）：`favicon.svg` 字形加粗（stroke 17）、放大、上下居中，渐变 天蓝 → 蓝；底色改为上浅下深的竖向渐变，细白边。PNG 用无头 Chrome 渲染（`--headless=new --default-background-color=00000000 --screenshot`）：`apple-touch-icon.png` 180 满版、`icon-512.png` 圆角。
- **第 20 批（v1.0 前清理）要删**：`renameLegacyDB`、site_title 改名、`legacyBackupApp`、`keepLegacyFrame` 与 `frameOf` 的旧全局位置分支、`wallpaper_pos_* / wallpaper_scale / wallpaper_blur / wallpaper_dim` 设置、更早的 sessions / remember 迁移（并入建表）。正式部署前用 VM 当前版本重新下载备份。
- **部署文档**：`DEPLOY.md`（中文）：Debian + Docker 官方 apt 源（docker-ce、docker-ce-cli、containerd.io、buildx、compose 插件，不用 docker.io）；`/docker/yrm_docker` + compose（`name: yrm_docker`）+ up + 检查 healthy；从 VM 搬迁（备份 + rsync 数据卷）；更新 / 日志 / 回滚。README 改为英文介绍页，暂不放截图（用户不想截）。
- 19 实测：通过。
- **第 20 批：v1.0 准备**（🧪 已推送，等待实测；通过后 Claude 打 tag `v1.0.0` 并推送，用户在 GitHub 建 Release）
  - 删掉全部一次性迁移：`renameLegacyDB`（直接用 `yrm_docker.db`）、site_title 改名、`legacyBackupApp`、`hasColumn` 和 local_id / remember 的 ALTER（并入建表）、`admin_sessions_hashed` 清旧会话、壁纸旧全局位置（`keepLegacyFrame`、`frameOf` 旧分支、`wallpaper_pos_* / scale / blur / dim` 设置）。VM 上残留的旧设置键无害。
  - About 加回 Releases 链接。`docker-compose.yml` 改为拉镜像（`build: .` 注释保留）。
  - README 改为英文介绍页（功能、Quick start、配置、安全、开发）；新增 `DEPLOY.md`（中文：Debian + Docker 官方源、`/docker/yrm_docker`、启动、首次设置、从 VM 搬迁（rsync /docker + 命名卷 tar + 备份还原 Home）、更新 / 日志 / 回退 / 安全）。
- 20 反馈：正式服务器是全新安装，不搬迁 → DEPLOY 去掉搬迁一节。
- **第 20.1 批**（已通过：登出、Actions 三个任务）
  - 登出加回：`POST /api/auth/logout`（`auth.DestroySession`，只删本浏览器会话 + 清 cookie，有测试）；Account 页 Session 行 Sign Out；桌面右键菜单最下面 Sign Out。不弹确认。
  - Docker › Settings：两行只读 + Change。Docker Source 在弹窗里改，后端 `docker.CheckHost` 先连 `/version`（6 秒），连不上就不保存并返回原因；Default Compose Directory 的 Change 打开文件夹选择窗口。`saveDockerSettings({ root, host })` 返回是否成功。
  - 镜像标签：`latest` = 每次 push main（VM 测试用）；`1` = 只在 tag v1.x.y 时更新（正式服务器用，`type=semver,pattern={{major}}`）；另有 `v1.0.0`、`sha-xxx`。DEPLOY 和仓库 compose 都用 `:1`。
  - 漏洞扫描（Actions，只报告不阻止发布）：`dependencies` job（govulncheck，Go = stable；`npm audit --omit=dev --audit-level=high`）、`image` job（Trivy 扫推送的镜像，HIGH/CRITICAL，ignore-unfixed）。
  - 依赖升级：chi v5.5.0、gorilla/websocket 修复版（main 分支伪版本，v1.5.3 有 GO-2026-6278）、x/crypto、modernc sqlite（go.mod 变为 go 1.26.0）。Dockerfile：`golang:1-alpine`、`alpine:3`（每次构建带上安全修复）、`npm ci` + `go.sum` + `go mod download`（不再 `go mod tidy`）；新增 `.dockerignore`。
  - **流程**：Claude push → 用户在 VM（`:latest`）测试 → 通过后 Claude 打 tag → 正式服务器（`:1`）Update。
- **第 20.2 批**（已实测，反馈 → 20.3）
  - **删除 Docker › Settings 页**：Docker Source 只影响面板读数据，compose CLI 不跟随，改了反而错位；Compose 目录由 compose 的挂载决定。后端删 `PUT /api/docker/compose/settings`、`docker_host` / `default_compose_root` 设置和 `CheckHost`；New Compose 默认放第一个 stack root。真要连别的 Docker 用环境变量 `DOCKER_HOST`。Overview 连不上 Docker 时只显示原因。
  - **按钮规则**：处理中不换文字、不变宽——加 `.btn.busy`（base.css：文字透明、原位转圈）。已改：登录 / 创建账号、Account Save、Fetch Icon、YAML Save、New Network、Pull、Clean Up、Notifications（Detect / Send Test / Save）。弹窗内的错误显示在弹窗里（`.form-error`），不弹 Toast。
- **第 20.3 批**（已实测，反馈 → 20.4）
  - **悬停提示规则**：只保留「为什么不能点」（置灰原因、External 路径、自身项目）、被截断的文字（服务表格镜像名、弹窗错误）、失败原因（Check failed）。其余 title 全删（端口链接、小图标按钮、状态点、下拉框、菜单 `note` 字段等）。
  - **弹窗错误位**：`BaseModal` 的 `error` prop（传 `''` 即预留两行高度，超出截断 + 悬停全文），弹窗大小不随错误变化。已用于 Account、Telegram、Add/Edit App（保存 / 抓图标 / 上传）、New Network、Pull Image。新表单弹窗的错误一律用它。
  - Account：Sign Out 移到头像 / 名字 / Administrator 下方（小按钮），去掉 Session 行。
- **第 20.4 批**（已通过）
  - **悬停提示最终规则：全站只剩两处**——Images 的 `Check failed`（失败原因）和服务表格被截断的镜像名。置灰原因（SELF_HINT、External、菜单 `hint`）全部删除：置灰本身就说明不能操作。菜单 item 不再有 hint / note 字段。
  - `validate.js` 给必填框补空 `title`，挡掉 Chrome / Edge 悬停时的「请填写此字段」。
  - `api.js`：错误信息首字母统一大写。输入框标签维持句首大写（Current password）。
  - 改密码弹窗删掉「Other devices will be signed out.」（行为保留：每个浏览器各自登录，改密码踢掉其他浏览器）。
  - 服务表格镜像名去掉仓库前缀（`lib/image.js` 的 `shortImage`，有测试）。
- **第 20.5 批**（1–4 通过；5 更新误报待下次 Update 自然验证）
  - 修：自更新辅助容器继承了镜像的 HEALTHCHECK（探测面板，辅助容器不跑面板）→ unhealthy → Telegram 误报。`RunHelper` 设 `Healthcheck: {Test: ["NONE"]}`；`Tracker.Event` 忽略带 `docker.HelperLabel`（`yrm_docker.role`）的容器（有测试）。
  - yrm_docker 自身：**隐藏**而不是置灰。项目只剩 Update（+ 列表页 Logs / Terminal）；无 Start/Stop 主按钮、Restart、Build、Down、Delete、Add to Home；服务行无 Start/Stop，右键只有 Terminal / Logs / Open Container。容器（`isSelf(c)`，按自身项目名匹配）只剩 Logs / Terminal，无 Start/Stop。其他项目「暂时不能用」的项仍置灰。
- **第 20.6 批**（通过；20.5 第 5 条更新误报也已验证通过）
  - 容器 Info：Status 维持左右两栏；Ports（Host / Container / Protocol，只 expose 的 Host 为 —）、Networks（Network / IP）、Storage（Host / Container / Mode rw|ro）各自一张小表格（`.ip-table`，宽度随内容，长路径换行不截断）；空的分组不显示。
  - 仓库检查：`data/`（本地旧 home.db 等）已被 .gitignore / .dockerignore 排除，从未进仓库和镜像。
- **第 20.7 批**（通过）
  - 容器 Info 两栏（`.ip-grid`）：左 Status，右 Ports + Networks，Storage 整宽在下；容器查询 ≤720px 变单栏；只有一张卡时占满。
  - 20.7.1：容器 Info 填满页面——上两张等高，Storage 撑到底（`.ip-grid` flex 撑满 + `grid-template-rows: auto 1fr`；无 Storage 时上排撑满；`.dt-scroll.ip-host` 容器查询 ≤720px 单栏、自然高度）。项目详情 Info（服务表格）不撑满：行数随服务变，撑满像没加载完。
  - compose（仓库 + DEPLOY）加 `logging: max-size 10m / max-file 3`。
  - Actions：每周一 02:00 UTC `schedule`——跑 dependencies 和 `released-image`（Trivy 扫 `:1`）；docker / image job 在 schedule 时跳过。红叉 = 该出 1.0.x 修复版。
- **🎉 v1.0.0 已发布**（2026-12-11，tag `v1.0.0`）。之后的修复出 1.0.x、新功能出 1.x.0：Claude 在 main 上改 → 用户在 VM（`:latest`）测试 → 通过后 Claude 打新 tag → 正式服务器（`:1`）Update。
- 之后：问题通知已完成；其他「完整项目」功能（操作记录、2FA、多用户、定时备份、数据卷备份、多语言、主题）不做。
- **1.0.1（安全）**（✅ VM 实测通过，已打 tag `v1.0.1`，2026-12-12）
  - CI：顶层只读，只有 `docker` job 有 `packages: write`；Trivy 固定 `0.77.0@sha256:…`；dependencies 的 checkout `persist-credentials: false`。
  - `TRUSTED_PROXIES` 默认改为 `127.0.0.0/8,::1/128,172.16.0.0/12`（局域网 192.168.x 不能伪造 XFF）。验证：域名登录后 `yrm_session` 有 Secure。
  - 端口 `0.0.0.0:10443:10443`（仓库 compose + DEPLOY；DEPLOY 加「用 NPM 加域名后」一节）。
  - `resolveFile` 只接受标准 compose 文件名；`safeAppURL` 拦 `javascript:` / `data:` / `vbscript:`（新建、编辑、备份还原），其他协议（smb://、vnc://）照常。
  - Account：Sign Out 旁加 `Sign Out All Devices`（确认后 `POST /api/auth/logout-all`，`DestroyAllSessions`，包括当前浏览器）。
  - About 只留 Version（删 Build、Running）。
  - 不做：/media 登录（文件名随机、不能列目录）、文件 0600。
  - 实测：IPv4 监听通过（`ss` 只有 0.0.0.0:10443）。服务器**还没装 NPM**，Secure Cookie / NPM IP 两条等装好 NPM 后再测；在那之前局域网设备本来就不被信任。
- **1.0.2**（✅ VM 实测通过（版本误报一条未测），已打 tag `v1.0.2`，2026-12-12）
  - 起因：SSH 用宿主机 compose（Debian 2.26.1）重建 yrm_docker 后，面板（镜像内 5.8.1）算出的 config hash 不同 → 误报 Changes not applied；而且自身项目的标签可点，会对自己执行 Build。
  - `checkPending`：自身项目不比较；容器标签 `com.docker.compose.version`（`ContainerSummary.composeVersion`）≠ 面板 compose 版本（`compose.Version()`，hashes 接口返回 `version`）时跳过该容器。
  - 后端 `isSelfTarget(project, dir)`（按项目名或 `SelfInfo.ComposeWorkingDir`）：compose action / delete / save 的启动模式对自身一律拒绝（只能走 self-update）。
  - New Compose：Location 已有 compose 文件时，底部显示「Folder already has xxx · Open it」（`openExistingProject`），Save 前确认替换。
  - 讨论结论：不做 `docker run` 转 compose、不做单独的 Compose 终端（yrm_docker 容器的 Terminal 已有同版本 compose + /docker）。SSH 写好的 YAML 用面板启动，避免 compose 版本不一致。
- **1.0.3**（✅ VM 实测通过，已打 tag `v1.0.3`，2026-12-12）
  - 修：扫描的项目名原来取文件夹名，YAML 写了不同的 `name:` 时会拆成「停止的文件夹项目 + External 项目」。改为 `compose.ProjectName`（`internal/compose/name.go`，有测试），按 compose 规则：`.env` 的 `COMPOSE_PROJECT_NAME` > YAML 顶层 `name:`（支持 `${VAR}` / `${VAR:-默认}` 从 `.env` 取值）> 文件夹名；小写，去掉 `[a-z0-9_-]` 以外的字符和开头的 `_` / `-`。
  - `TestAddEnv` 先 `os.Chmod` 0600（WriteFile 不改已有文件的权限；Windows 上该检查跳过，Linux 上才失败）。
  - Compose 列表的 yrm-docker 卡片去掉版本号和端口（和其他行对齐）；版本改在 Settings › About 显示完整 `v1.0.x (commit)`。
  - 小版本只打 tag，不发 GitHub Release（部署只认 tag）。
- **1.1.0：Files（文件管理）**，分 4 批，每批用户实测通过再做下一批，全部完成后打 `v1.1.0`。
  - 起因：SMB 不稳定，下载 / 预览文件麻烦；不想多维护一个 File Browser 容器。参考 DSM / fnOS 的日常文件操作，不追求整套功能。
  - **已定边界**：
    - 范围：只有 `FILE_ROOTS` 列出的目录（如 `/data,/docker`），不开放 `/`；命名卷不显示，需要时把目录挂载出来。
    - 不做：权限管理、SMB、硬盘管理（用 SSH）；分享链接；媒体库（海报墙、刮削、转码、人脸）。
    - 属主：面板以 root 运行，新文件 / 文件夹照抄所在文件夹的属主和权限；替换文件时保留原文件的属主和权限。`/data` 本身要先 `chown` 给用户。
    - 没有回收站：删除前确认框写清文件数、大小、正在使用它的运行中容器；删了找不回来。
    - 隐藏文件照常显示（颜色淡）；只有上传临时文件 `.yrm-upload-*` 不显示。
    - `/docker`：Compose 项目文件夹本身（及其上级）不能删 / 改名，里面的内容可以；`yrm_docker` 自己的文件夹只能看和下载。不能做的菜单项直接不显示。
    - 重名：Replace / Keep Both / Skip。链接不能指到允许目录之外；删除链接不影响目标；含有其他硬盘挂载点的文件夹不能删。
    - 缩略图（第 3 批）：只为打开过的文件夹生成，缓存在 `DATA_DIR`，上限 1 GB，自动删最久没用的，不进备份；先显示缩略图再换清晰图，并预加载前后几张。
  - **第 1 批**（🧪 已推送，等待实测）：浏览、下载（Range 续传）、分块上传（16MB 一块，断线自动重连续传；刷新页面后重选同一个文件也会续传，未完成的临时文件 7 天后清掉）、新建文件夹、重命名、删除。键盘：↑↓ / Enter / Backspace / F2 / Delete。
    - 已在 WSL（Linux、root）用无头 Chrome 实测：途中杀掉服务再启动、刷新页面后续传，文件哈希一致。没有 Docker 的环境测不到：容器占用提示、自身文件夹保护（有单元测试）。
  - 第 1 批实测：可用，反馈 → 1.1。
  - **第 1.1 批**（🧪 已推送，等待实测）
    - 位置只显示文件夹名（`data`、`docker`，同名时才显示完整路径，`rootLabel`）。`lost+found` 空的时候不显示，里面有东西才显示（说明 fsck 找回过文件）。
    - 参考 fnOS 排两行：‹ › ⟳ + 路径框；Upload · New Folder │ Download · Delete · •••（对选中的项目生效，没选时置灰）。每行的 ••• 去掉，右键菜单保留。图标青绿色，文件夹图标淡蓝色。
    - 上传断线：页面开着就一直重连（间隔最长 30 秒，网络恢复时立即重试；60 秒没进度视为断线）；只有硬盘满、没权限等才停止。
    - YAML 保存前检查：`POST /api/docker/compose/check`（`internal/compose/check.go`，内容经 stdin 交给 `docker compose config --quiet`，不写文件）；有错时弹窗显示原因和行号，Keep Editing（选中那一行）/ Save Anyway。New Compose 和 YAML 标签页都用 `lib/composeCheck.js` 的 `confirmYaml`。
  - 1.1 实测：通过（断线上传没有大文件可测，跳过）。反馈并入第 2 批：compose 文件不能在 Files 里删除 / 改名 / 移动（`Guard.Files`）；去掉右下角剩余空间；关窗口时清空 ‹ › 记录（仍停在原文件夹）。
  - **第 2 批**（🧪 已推送，等待实测）
    - 多选：勾选框、Ctrl / Shift 点击、Ctrl+A、Shift+↑↓。右键菜单和 •••：Copy to… / Move to… / Rename… / Compress… / Extract / Upload Folder…。拖放文件或文件夹上传；重名一次问完（`files/conflicts.js`）。
    - 后台任务 `internal/files/jobs.go`（copy / move / compress / extract）：`POST /api/files/jobs`、`GET /api/files/jobs`（前端 0.7 秒轮询，`files/jobs.js`）、`DELETE /api/files/jobs/{id}`。先写到隐藏的 `.yrm-upload-job-*`，完成后改名；取消 / 失败即删；面板被杀掉时，下次启动按 `DATA_DIR/file-jobs.json` 清理。写入时剩余空间低于 512 MB 就停止。
    - 属主：复制、解压、压缩的结果沿用目标文件夹；移动保留原来的属主和权限。同一位置内移动只是改名，跨位置是复制后删除原件。
    - 下载文件夹 / 多选：`POST /api/files/zip` 换一个 10 分钟有效的 id，再 `GET /api/files/zip/{id}` 边打包边下载（不能续传）。
    - 解压 `extract.go`：zip / tar(.gz .bz2 .xz .zst) / 7z / rar，分卷支持 `.001` 和 `.part1.rar`；**不支持** `.z01` 分卷 zip 和带密码的包。新依赖：bodgit/sevenzip、nwaples/rardecode、klauspost/compress、ulikunitz/xz、x/text。用真实压缩包测试：`YRM_ARCHIVES=<目录> go test ./internal/files -run RealArchives -v`。
  - 第 2 批实测：通过。⏳ **押后测试：SMB**（面板上传 / 复制 / 解压出来的文件，从 SMB 能否修改和删除），等用户有空再测。
  - **第 2.1 批**（🧪 已推送，等待实测）
    - 列表去掉勾选框，选中只变色；空白处右键有 Select All。
    - 文件夹在列表内就地展开（箭头，键盘 → / ←），展开时才读取那一层；刷新后保持展开，进入别的文件夹后收起。`useFiles.js` 的选择按完整路径记录；多选只限同一个文件夹，点到另一个文件夹就重新开始选。Upload / New Folder 仍作用于顶部路径的文件夹。
    - 上传和后台任务的进度在右下角的卡片（`TransferPanel.vue`，可收起，关掉 Files 也在）；Toast 移到右上角。
    - Copy / Move 弹窗：New Folder 在最下面一排左边，名字直接在列表顶部输入；Move 从位置列表开始，停在原文件夹时显示 `Already in this folder`。
  - 2.1 实测：没有报告问题。反馈 → 2.2。
  - **第 2.2 批**（🧪 已推送，等待实测）
    - 右键文件夹有 `New Folder…` / `Upload Here…`（建 / 传到这个文件夹并自动展开）；弹窗标题写明位置 `New Folder in xxx`。顶部按钮仍作用于当前路径。自身项目文件夹不显示这两项（列表项 `readOnly`）。
    - 运行中（含 paused / restarting）的容器挂载的路径：移动、改名、删除一律拒绝，前端只有 OK 的提示（`noticeDialog`），后端 `refuseInUse` 再查一次（409）。复制、下载、压缩不限制。`/docker` 里的挂载连里面的文件也算；其他位置只有挂载的文件夹本身（及其上级）算，里面的照样能动（`mountUsers`）。连不上 Docker 时不拦。
  - 2.2 实测：上传、使用中保护通过；New Folder 希望在弹窗里选建在哪个文件夹 → 2.4。
  - **第 2.3 批**（🧪 已推送，等待实测）：Toast 固定大小；没有窗口挡着时贴顶部（18px），宽屏（≥1908px）有窗口时也贴顶部。
  - **第 2.4 批**（🧪 已推送，等待实测）：New Folder 弹窗里直接选位置（`files/FolderTree.vue`：所有位置的可展开文件夹树，点一行 = 选中并展开）。一开始选中列表里选中的那个文件夹，没选时是当前文件夹；建好后列表展开到新文件夹并选中，建在别处则跳过去。
  - 2.4 实测：New Folder 通过。Toast 在最大化窗口里挡住第一张卡片 → 2.5。
  - **第 2.5 批**（🧪 已推送，等待实测）：Toast 改为顶部居中、一行高度（右下角用户会漏看，右上角会挡按钮或卡片）。
  - 2.5 实测：位置通过。
  - **第 2.6 批**（🧪 已推送，等待实测）：进行中的 Toast 结束时在原位换成结果（`replace`），不再先排到下面再跳上去；前面的 Toast 消失时，后面的平滑上移。
  - 2.6 实测：通过。
  - **第 2.7 批**（🧪 已推送，等待实测）：Toast 文字全部改短，成功固定一行（Compose 任务的词在 `COMPOSE_TASKS` 的 `say`）。
  - 2.7 实测：Toast 通过。
  - **第 2.8 批**（🧪 已推送，等待实测）：确认弹窗和 BaseModal 的标题遇到超长名字时换行，不再冲出弹窗。
  - 2.8 实测：通过。
  - **第 3A 批：照片**（🧪 已推送，等待实测）
    - 工具栏右侧切换列表 / 网格（`layout`，记在 localStorage）。网格只显示当前文件夹，不展开；选择、右键、拖放、排序和列表共用 `FileList.vue`。
    - 缩略图 `internal/thumbs`：最长边 480，存 `DATA_DIR/thumbs`，上限 1 GB（按最近看过的时间清理），不进备份；同时最多做 2 张，2400 万像素以上一次一张；按 EXIF 转正。JPEG 超过 1.1 亿像素、其他格式超过 5000 万像素不做（仍可打开原图）。读不了的不缓存。
    - 接口 `internal/api/pictures.go`：`/api/files/thumb`、`/view`（原图）、`/picture`（宽高）。按文件内容判断类型，只放行 JPEG / PNG / GIF / WebP / BMP，不放行 SVG。URL 带大小和时间，文件变了地址就变。
    - 查看器 `files/PhotoViewer.vue`（状态 `viewer.js`，计算 `lib/photo.js`）：先缩略图后原图，预加载前后几张；← → Home End、滚轮、双击、拖动、Esc；关闭后列表选中最后看的那张。
    - 已定不做：HEIC（用户没有）、视频封面（不加 FFmpeg）。
  - 3A 实测：通过。3A.1（🧪 已推送）：网格的表头改为 `Sort by` + 三个排序按钮靠左。窗口随浏览器高度缩小（例如开 F12）保持现状。
  - **第 3B 批：视频 / 音频 / PDF**（🧪 已推送，等待实测；全屏在无头浏览器里测不了）
    - `GET /api/files/media`（`internal/api/media.go`）：类型只按扩展名白名单决定，支持 Range；响应 CSP 只留 `frame-ancestors`（否则 Chrome 的 PDF 阅读器会被挡）。
    - 双击打开哪种查看器由 `lib/files.js` 的 `viewKind` 决定，其他文件仍是下载。照片 / 视频 / PDF 共用外框 `files/ViewerFrame.vue`（标题栏、Esc、键盘），打不开时用 `CannotShow.vue`。
    - 视频 `VideoViewer.vue`：自己的播放栏（`usePlayer.js` 管状态，`SlideBar.vue` 用于进度和音量）。空格、← → 5 秒、↑ ↓ 音量、M、F；2.5 秒不动隐藏；全屏的是整个外框。有声音没画面（常见于 H.265）时直接说明原因。
    - 音频 `MusicCard.vue`（挂在 App.vue）：左下角小卡片，关掉 Files 也继续放，自动下一首；打开视频时暂停。音量记在 localStorage。
    - 不转码、没有字幕、没有视频封面。
  - 3B 实测：视频、音乐通过。反馈 → 3B.1。
  - **第 3B.1 批**（🧪 已推送，等待实测）
    - Overview 横幅只列崩溃、unhealthy、不断重启（红）和 `Created, never started`（橙）；主动停止和退出码 0 不算问题（`web/src/lib/health.js`，有测试）。
    - 主动停止的判断：`internal/notify/stops.go` 看 Docker 事件（die 前 60 秒内有 kill，或有 stop），存在表 `stopped_containers`，接口字段 `manualStop`。事件监听一直运行，与通知开关无关。更新前就停着的容器没有记录，要 Start 再 Stop 一次。
    - PDF 只做查看：iframe 地址带 `#toolbar=0&navpanes=0` 隐藏浏览器工具栏（Chrome、Edge 有效，Firefox 会忽略）；新标签页打开仍是完整阅读器。不内置 PDF.js。
  - 3B.1 实测：通过（SSH 里 `docker stop` 那条没测，等自然用到）。用户用 **Firefox**，隐藏工具栏对它无效 → 3B.2。
  - **第 3B.2 批**（🧪 已推送，等待实测）
    - 照片 / 视频 / PDF 默认是和 Docker、Files 同样大小的窗口（`ViewerFrame.vue`），标题栏有放大 / 还原按钮，双击标题栏也可以；三种共用，记在 localStorage `yrm_viewer_max`。视频的全屏另算。
    - PDF 改用内置 PDF.js（`pdfjs-dist` 固定版本，`lib/pdf.js` 打开 PDF 时才加载）：`PdfPages.vue` 用它的 `PDFViewer` 组件画页面，没有工具栏；标题栏显示 `页码 / 总页数`。Ctrl + 滚轮或 + − 缩放，0 复原，可选中复制文字。字体映射等文件由 `vite.config.js` 复制到 `dist/pdfjs`。不放行 WebAssembly，用它自带的 JS 解码。只在有安全漏洞或某个 PDF 显示不对时才升级。
    - `/assets/*` 加长期缓存（文件名随内容变）。
    - 已定不做：窗口拖动（同时只显示一个窗口；要做就得所有窗口一起做）。
    - 3B.2.1：放大 / 还原加上和 Docker、Files 相同的 0.15 秒过渡；PDF 过渡期间只拉伸画面，停下后再重画。
    - Word / Excel / PPT：双击仍是下载，不做预览。
  - 第 4 批分两批做：**4A** 文本查看 + 编辑，**4B** 搜索 + 收藏位置。
  - 3B.2、3B.2.1 实测：全部通过。
  - **第 4A 批：文本查看 + 编辑**（🧪 已推送，等待实测）
    - 后端 `internal/files/text.go`（`GET / PUT /api/files/text`，上限 2 MB）：编码按 BOM → UTF-8 → GBK → Windows-1252 判断，原样存回；换行（\r\n、混合）也保持，只有改动的部分用最常见的那种。保存是**写回原文件**，不替换（单独挂载进容器的文件被替换后，容器会继续读旧的）。`version` = 内容哈希，不一致返回 409 `changed`，前端弹 Cancel / Reload / Overwrite。
    - 只读：Compose 文件和项目文件夹里的 `.env`（去 Compose 页改）、yrm_docker 自己的文件夹。
    - 前端 `files/TextViewer.vue` + `lib/textEdit.js`（哪些文件当文本打开、Tab 缩进，有测试）：默认只读，Edit 后 Save / Cancel，Ctrl+S；行号和自动换行二选一（txt / md / 字幕默认换行）；不认识的文件右键 `Open as Text`。未保存时关闭会先确认（`ViewerFrame` 的 `beforeClose`）。
    - `confirmDialog` 新增 `otherText`（第三个按钮，返回 `'other'`）。
    - 不做：Markdown 预览、大日志只看末尾（用户需要时再加）。
  - 4A 实测：通过（用 SMB 改文件那条没测，和押后的 SMB 测试一起做）。不是文本时的提示改为 `This file cannot be shown as text.`，和照片、PDF 一致。
  - **第 4B 批：搜索 + 收藏**（🧪 已推送，等待实测）
    - 搜索 `internal/files/search.go`（`GET /api/files/search`，逐行 JSON，边找边返回）：从当前文件夹往下按名字找，不分大小写，多个词都要出现在名字里；近的文件夹先找，最多 500 个；不跟随链接，不建索引，不搜内容。前端 `files/search.js`，结果通过 `rows` 用同一个列表显示（多一列 Folder，右键 `Show in Folder`）；Esc 先退出搜索。多选仍只限同一个文件夹。
    - 收藏 `files/favorites.js`，存在设置 `files_favorites`（随备份）。只收文件夹，显示在左侧栏 `Favorites`。面板里改名、移动、删除时自动跟着变（`Manager.Moved` → `favoriteMoved`）；从 SMB / SSH 改的跟不上，点了提示 `It no longer exists`，右键移除。
    - 文本先读取再开窗口：不是文本（415）或超过 2 MB（413）时，双击 = Toast 说明原因并下载；`Open as Text` = 只有 Toast。照片、视频、PDF 打不开时仍是窗口里说明。
    - `WindowShell` 的 nav 支持 `{ heading }` 和 `menu` 事件（右键）。
  - 4B 实测：搜索、收藏通过。超过 2 MB 的文本、不是文本的文件用户手上没有 → 用 SSH 生成测试文件再测。
  - 4B 实测：全部通过。SMB 测试取消：用 `stat` 确认上传文件、新建文件夹的属主和 `/data` 一致（1000:1000）即可。
  - **第 4C 批：发布前修复**（✅ 实测全部通过；来自一次外部代码审查，逐条核对过代码）
    - 删除 Compose 项目：文件夹里挂着别的硬盘就拒绝，在 `down` 之前检查（`CheckRemovable` → `files.CheckMounts`）。
    - 保存 YAML / `.env`：`files.ReplaceFile` 先写临时文件再改名，硬盘满或断电时旧文件完好，属主和权限不变。Files 的文本编辑仍是写回原文件（理由见 4A）。
    - 跨硬盘移动：只删除复制过而且没变的原件（`copier.removeCopied`）；途中有新增或改动就整个保留原件并报错。
    - 拉取镜像：读取输出流里的 `error`；没写标签补 `:latest`；上限 5 → 15 分钟。
    - 通知：容器 `start` 时清掉之前的 kill / oom 记录，重启后马上崩溃也会通知。
    - 停止 / 重启单个容器不再固定 10 秒，用容器自己的 `stop_grace_period`；关掉网页不会中断。
    - 磁盘提醒加上 `FILE_ROOTS`。复制文件时，原来对组 / 其他人完全关闭的权限保持关闭（0600 仍是 0600）。
    - CI 新增 `test` job，测试不通过就不发布镜像。
    - 不做：备份超过 512 MB 无法还原（壁纸总量到不了）。
  - **`v1.1.0` 已打 tag**（2026-12-18）。Actions 的 Node.js 20 弃用提醒只是警告，以后改 workflow 时顺便升级各 action 的大版本。
- **1.1.1（安全）**：不单独发布，并入 1.2.0（给旧 commit 打 tag 会把 `:latest` 也推回旧代码）。Dockerfile 加 `apk upgrade`，基础镜像自带的包（busybox CVE-2026-124747）也会在每次构建时升级；Actions 的 image 扫描已变绿。
- **1.2.0**：About 更新、YAML 颜色、手机版攒在一起，全部实测通过后只打一个 tag `v1.2.0`（用户还没有部署正式服务器，不用催着更新 `:1`）。
  - 以后也这样：小改动留在 `main`，凑成完整功能再打 tag；安全漏洞和会丢数据的 bug 例外。
  - **About 里检查更新**（✅ 通过，包括真正的 Update）
    - Settings › About 加 Update 行：`Check for Updates`（只手动）→ `Up to date` / `v1.2.0 available` / `New build available`（版本号相同的新构建，VM 的 `:latest` 常见）→ `Update` 走现有的 `selfUpdate`。
    - `POST /api/about/update-check`（`internal/api/about_update.go`）：比较运行中镜像的 digest 和仓库里同一 tag 的 digest；结果写入 `image_updates`，Compose / Images 页显示一致。版本名读镜像标签 `org.opencontainers.image.version`（`docker.RemoteLabels`，不下载镜像），由 workflow 写入；1.1.x 的镜像里是 `1` / `latest`，会被忽略。
  - **第 1 批：YAML 颜色**（✅ 通过）：Tokyo Night 配色（键名青、值绿、数字和布尔橙、变量紫、注释灰，样式是 `base.css` 的 `.y-*`）。用在 Compose 的 YAML 标签页、New Compose、Files 里的 `.yml` / `.yaml`。
    - `lib/yaml.js`（切分，有测试）、`YamlText.js`（只读显示，放在 `<pre>` 里）、`CodeArea.vue`（编辑：透明文字的 textarea 下面垫一层彩色文字，撤销和输入法都是浏览器自带的）。超过 40 KB 不上色，保证打字不卡。不引入编辑器库，没有折叠和补全。
  - **第 2–4 批：手机版**。起因：人在外面要临时启动某个 Compose 项目；已有 VPN，用安卓。
    - 同一个网址，用媒体查询判断：`(max-width: 720px), (pointer: coarse) and (max-height: 500px)`。iPad 用电脑布局；触屏一律支持长按 = 右键菜单。
    - 手机独有的 Home 页：整体状态、CPU / 内存圆环、项目启停（停止的、有问题的在前）、应用图标。没有壁纸、Dock、Launchpad；不显示磁盘、GPU、温度、网速。
    - 底部切换 Home / Docker / Files / Settings；后三个用同一套页面换布局，不另写。
    - **第 2 批：外壳 + Home + Docker**（实测能用，但明显是电脑版硬塞进手机，开页面时还会先闪一秒壁纸 → 2R 重做）
      - `lib/phone.js` 是唯一判断手机的地方：`isPhone` 和 `<html class="phone">`。样式写 `.phone .xxx`（共用的在 `styles/phone.css`，组件自己的写在组件里），不要另写媒体查询。
      - 首页打开时排一次序，之后行不跳动（状态文字在 `lib/health.js`，有测试）。共用菜单变成底部弹出。
      - `lib/back.js`：安卓返回键 = Esc，关最上面一层（CloseWatcher，Chrome 才有）。从 Home 点进的项目返回 Home。
      - `lib/longPress.js`：触屏长按 = 右键，手机和平板都有；屏蔽浏览器自己的那一次和松手后的点击。
      - 手机切到后台时断开实时数据，回来重新连（`onScreen`）。数据加载和 Docker 事件改为 `useDockerData(active)`，首页和 Docker 窗口共用。
    - Toast：新的在最上面；往右滑掉（进行中的不行）；鼠标或手指在 Toast 上时，新的先等着（`holdToasts`）。
    - 从 About / Compose 更新自己后，About 直接显示 `Up to date`。
    - **第 2R 批：手机界面重做**（🧪 已推送，大方向满意，逐条测试结果还没回；先做 HTML 样稿，用户看过满意）
      - 手机界面单独放在 `web/src/components/phone/`，`App.vue` 用 `defineAsyncComponent` 加载，电脑不会下载它（约 35 KB）；手机不加载壁纸。外观和电脑版分开写，逻辑共用：`docker/useProject.js`（项目详情、YAML 编辑）、`docker/useContainerInfo.js`、`useDocker.js` 的菜单。
      - `PhoneApp.vue`（入口，管返回顺序）、`PhoneScreen.vue`（标题栏 + 内容）、`PhoneRow.vue` / `RunButton.vue` / `ActionGrid.vue` / `PhoneTiles.vue`（零件）。Docker 点标题切换页面；项目里 YAML、.env、Terminal、Logs 各是一页。改 Docker 功能时，电脑和手机两边都要看。
      - 手机的 Toast 在底部栏上方（顶部是标题和返回键）。菜单 item 新增 `checked`（右侧打勾）。
    - **第 3 批：手机的 Files + Settings + 终端按键**（🧪 用户说「大部分都通过」，没有指出哪条不通过）
      - `phone/PhoneSettings.vue`：列表（账号、Apps、Notifications、Backup、About），每项一页；没有壁纸页，也没有 Pin。点应用 = 打开编辑弹窗，Delete 在弹窗里。Notifications / Backup / About 和电脑共用组件，手机的样式写在各组件的 `.phone` 规则里（整页滚动，不是卡片里滚动）。
      - `phone/PhoneFiles.vue`：先是 Locations + Favorites，再一层层进文件夹；完整文件名，第二行是日期和大小；长按多选，底部栏换成 Download / Copy / Move / Delete / More。返回顺序：多选 → 搜索 → 上一个文件夹 → Locations → Home。手机不在列表里展开文件夹（`useFiles.js` 的 `nested`）。
      - 两边共用的部分拆出来：`components/settings/AppDialog.vue`、`AccountDialog.vue`、`lib/account.js`、`lib/notifications.js`、`files/FileLayers.vue`（Files 的弹窗和查看器，挂在 App.vue，换布局时没保存的文本不会丢）。电脑的 Docker / Files / Settings 窗口在手机上不再加载。
      - 照片：左右滑换图，双指或双击缩放；查看器在手机上全屏。音量条隐藏（手机有音量键）。
      - 终端下方一排 Esc / Tab / Ctrl / 方向键（`lib/termKeys.js`，有测试）；Ctrl 作用于下一个键。
      - 键盘弹出时页面缩短、底部栏隐藏（`lib/phone.js` 的 `.typing`，只限手机，平板不改）。
      - `useEscape` 的 `page: true`：页面永远排在弹窗和查看器下面。
    - 手机上不做：拖放、上传文件夹、壁纸设置。
    - 手机版实测：通过（还没有真实使用场景，用着别扭的地方以后出 1.2.x）。
  - **第 5 批：崩溃通知附日志**（✅ 通过；用户决定并入 1.2.0）
    - 开关 `Include the last log lines`（`notify_config.logs`，默认关）：crash / keeps crashing / unhealthy 的消息下面附最后 10 行，Telegram 里显示为代码块（用 `entities`，不用转义）。
    - `docker.LastLogs` 用 `until` = 事件时间，不会混进重启后的日志。`internal/notify/excerpt.go`：去颜色、截断、遮住认得出来的密码和 token（先遮再截断；有测试）。读不到日志或 Telegram 拒收时，照常发没有日志的消息。
  - **第 6 批：停止服务**（🧪 已推送，等待实测；通过后打 tag `v1.2.0`）
    - 已定不做：部分运行时一键停掉整个项目的按钮（试过放进 •••，用户不满意：按钮时有时无，或者出现两个 Stop；这种情况很少）。需要时用 `Down` 或逐个停。
    - 同一项目可以同时停止不同的服务（`tasks.go` 的 `separateStops`）；其他操作仍然一次一个，因为 up / restart 可能会动到依赖的服务。
- **以后的想法**：硬盘健康 SMART（要有实体服务器才能测）。已定不做：版本回退、内置 BT 下载（用 qBittorrent 容器）。PWA 等 NPM + 域名（需要 HTTPS）之后再做，手机 Chrome 下载时的「无法安全地下载文件」也要 HTTPS 才会消失；不做 Flutter。
- **版本号规则**：需要用户手动改 compose / 数据不能自动迁移 / 旧备份不能还原 / 删掉在用的功能 → 2.0.0（正式服务器用 `:1`，不会自动升到 2）。修 bug → 1.0.x，新功能 → 1.x.0。不为换数据库、多主机、多用户预先设计（以当前单人单机为准）。
- **测试清单规则**：不改界面、不改 Docker 行为的批次（测试、注释、重构），测试清单只写「更新后能正常打开」或不写；逻辑靠 `go test ./...` + `npm test` 自检。只有改了界面或 Docker 相关行为才列具体步骤。
- **注释规则**：不写改版历史（「第 X 批」「不再使用…」「以前是…」）和一看代码就懂的注释；只写说明「为什么」的注释。（第 14 批已全盘清理一次）
- **两步更新（Check → 勾选 → Apply）：不做**。逐个项目点 Update 已能选择性更新；项目多到嫌麻烦时再考虑「Update All」。

### 以下是原始需求记录（第 3、6、8 项已在 3B / 3C 完成）

**3. External Compose 可控**
- 原因：容器只挂载了 `/docker`，在 `/home/...`、`/tmp/...` 等目录启动的 Compose，YAML 文件在容器里看不到，CLI 无法操作。
- 已定决策：
  - External 项目通过 Docker Engine API 按 `com.docker.compose.project` 标签批量 **Start / Stop / Restart**。
  - **YAML、Pull、Down 置灰**，鼠标悬停时显示 `com.docker.compose.project.config_files` 里的宿主机路径，提示挂载对应目录即可编辑。没有 YAML 就无法正确执行 pull/down，硬做会残留网络。
- 现状：`compose.go` 已把 External 项目列出来（`Dir` 为空），但前端按钮照常显示，点击会失败。`ContainerSummary` 还没读取 `config_files` 标签。

**6. Overview 改版**
- 去掉 `Stopped Containers (N)` 卡片，改成顶部两栏 + 下方监控：
  - 左上 Health 卡：全部运行时显示绿色大勾「Healthy」，加项目、容器、镜像汇总；有容器异常停止时变橙或红，并列出异常项。
  - 右上 Engine 卡：Docker 版本、OS、CPU 核数、总内存、Compose 默认根目录。
  - 下方：运行中容器的实时 CPU% 和内存占用列表，按占用排序。
- 现状：后端没有统计接口。需要新增，用 `/containers/{id}/stats?stream=false` 并发拉取，注意超时。

**7. Containers / Compose 按钮收敛**
- 每行只保留一个主按钮（SVG）：运行中显示停止/电源图标，已停止显示播放三角。
- 其余操作放进 `•••` 更多菜单（每项带 SVG 图标）：
  - Containers：Restart / Logs / Terminal / Delete
  - Compose：YAML / Restart / Pull / Terminal / Down
- 现状：容器每行 6 个按钮，Compose 每行 7 个按钮。Images 页已有一个 `•••` 菜单，可以参考。

**8. Network**
- Bug：所有网络都显示 `No attached containers`，因为 Docker `/networks` 列表接口不返回挂载信息（`client.go` 的 `ListNetworks`）。
- 已定决策：改为从容器 inspect 的 `NetworkSettings.Networks` 反推每个网络下的容器。
- 做成全宽可展开的网络列表，显示名称、Driver、子网/网关、挂载容器。
- 右上角增加 `+ New Network`，并允许删除未使用的自定义网络（`bridge`、`host`、`none` 不可删）。
- 把 Occupied Ports 从并排双栏中拿出来，页面顶部做 `Networks | Ports` 子标签，两个视图各自全宽。

---

## 已知注意事项

- **TRUSTED_PROXIES**：默认信任内网/本机网段（第 4 批起），NPM 无需配置。反代如果改写了 Host，WebSocket 同源校验依赖 `X-Forwarded-Host` 或 `ALLOWED_ORIGINS`。
- **Ubuntu 宿主机**：需要安装 `docker-compose-v2`（`docker compose` 插件），旧的 `docker-compose` v1 不兼容。
- **Docker 相关页面未经实机测试**：第 1 批的开发环境没有 Docker 引擎，Docker 中心的所有行为都以用户虚拟机上的实测为准。
- **安全边界**：挂载 `docker.sock` 等于 root。面板不要直接暴露到公网，应放在 VPN 或带认证的反代后面。
- CSP 是 `script-src 'self'`：不要引入内联脚本或 CDN 脚本，也不要用 `eval`。外部图片允许加载。
