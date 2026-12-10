# 部署 YRM Docker（Debian）

全新 Debian 服务器上的完整步骤。每一段都可以直接复制粘贴执行。

## 1. 安装 Docker（官方源）

使用 Docker 官方 apt 源，不用 Debian 自带的 `docker.io`。

```bash
sudo apt update
sudo apt install -y ca-certificates curl
sudo install -m 0755 -d /etc/apt/keyrings
sudo curl -fsSL https://download.docker.com/linux/debian/gpg -o /etc/apt/keyrings/docker.asc
sudo chmod a+r /etc/apt/keyrings/docker.asc
echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/debian $(. /etc/os-release && echo "$VERSION_CODENAME") stable" | sudo tee /etc/apt/sources.list.d/docker.list > /dev/null
sudo apt update
sudo apt install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
```

检查：

```bash
sudo docker version
sudo docker compose version
```

两条都有版本号输出就可以了。（可选）不想每次打 `sudo`：`sudo usermod -aG docker $USER`，然后退出 SSH 重新登录。

## 2. 建目录和 compose 文件

所有 Compose 项目都放在 `/docker` 下，一个项目一个文件夹。YRM Docker 自己是 `/docker/yrm_docker`。

```bash
sudo mkdir -p /docker/yrm_docker
cd /docker/yrm_docker
sudo tee docker-compose.yml > /dev/null <<'EOF'
name: yrm_docker

services:
  yrm_docker:
    image: ghcr.io/yuanruoming/yrm_docker:latest
    container_name: yrm_docker
    restart: unless-stopped
    ports:
      - "10443:10443"
    environment:
      TZ: Asia/Kuala_Lumpur
      DATA_DIR: /app/data
      STACK_ROOTS: /docker
    volumes:
      - ./data:/app/data
      - /var/run/docker.sock:/var/run/docker.sock
      - /docker:/docker
EOF
```

`/docker:/docker` 两边路径必须一样：compose 文件里的相对路径（例如 `./data`）是按宿主机路径解析的。

## 3. 启动

```bash
cd /docker/yrm_docker
sudo docker compose pull
sudo docker compose up -d
sleep 30
sudo docker ps --filter name=yrm_docker
```

状态显示 `(healthy)` 就是正常。

## 4. 首次设置

浏览器打开 `http://服务器IP:10443`，设置管理员用户名和密码（至少 8 位）。

**装好后立刻完成这一步**：在完成之前，第一个打开页面的人可以创建管理员。

## 5. 从旧服务器（VM）搬过来

**备份不含容器数据**（数据库、上传的文件等），所以分两部分搬：用 rsync 复制项目文件夹，用备份还原首页和设置。

### 5.1 旧服务器：先停项目、下载备份

1. 旧面板 Docker › Compose，把要搬的项目都 **Stop**（复制时数据不会再变）。
2. 旧面板 Settings › Backup › **Download Backup**，把 zip 存到电脑上。

### 5.2 新服务器：复制项目文件夹

在**新服务器**上执行。把 `用户名@旧IP` 换成旧服务器的 SSH 登录：

```bash
sudo apt install -y rsync
sudo rsync -aHAX --numeric-ids --info=progress2 \
  --rsync-path="sudo rsync" \
  --exclude 'yrm-docker/' --exclude 'yrm_docker/' \
  用户名@旧IP:/docker/ /docker/
```

- 旧服务器也需要装 `rsync`（`sudo apt install -y rsync`），而且那个用户能用 `sudo`。
- 这样会复制 `/docker` 下每个项目的 compose 文件、`.env` 和项目里的数据文件夹，但跳过 YRM Docker 自己。

**命名卷**（compose 里 `volumes:` 顶层声明、数据不在项目文件夹里的）不会被复制。在旧服务器用 `sudo docker volume ls` 看有没有要搬的；有的话，对每个卷在旧服务器执行（`卷名` 换成实际名字）：

```bash
sudo docker run --rm -v 卷名:/v -v /tmp:/out alpine tar czf /out/卷名.tgz -C /v .
```

把 `/tmp/卷名.tgz` 复制到新服务器的 `/tmp`，然后在新服务器执行：

```bash
sudo docker volume create 卷名
sudo docker run --rm -v 卷名:/v -v /tmp:/in alpine tar xzf /in/卷名.tgz -C /v
```

### 5.3 新服务器：还原首页和设置

1. 新面板 Settings › Backup › **Choose Backup File…**，选刚才的 zip。
2. 勾 **Home page**。项目已经用 rsync 复制过了，列表里会显示 `Exists`，不用勾。
3. Restore。应用、分类、壁纸（含每张的位置）、Telegram 通知设置都会回来；账号不会被覆盖。

### 5.4 启动项目

新面板 Docker › Compose，逐个 **Start**。确认都正常后，再关掉旧服务器。

## 日常

**更新 YRM Docker**：Docker › Compose › yrm_docker › ••• › **Update**，页面会自动重新连接。

**看日志**：

```bash
sudo docker logs yrm_docker --tail 50
```

**回退到某个版本**：把 compose 里的 `:latest` 改成版本号（例如 `:v1.0.0`），然后：

```bash
cd /docker/yrm_docker
sudo docker compose up -d
```

**备份**：Settings › Backup 下载的 zip 含设置、应用、壁纸、各项目的 compose 文件和 `.env`（`.env` 可能有密码，请妥善保存）。YRM Docker 自己的全部数据在 `/docker/yrm_docker/data`。

**宿主机 Docker 大版本升级后**：面板执行 Compose 用的是镜像里自带的 `docker compose`。如果升级后 Compose 操作报客户端版本太旧，到 GitHub Actions 重新运行一次构建，然后 Update。

**安全**：挂载 `docker.sock` 等于宿主机 root。只在局域网或 VPN 内使用，不要直接暴露到公网；用 NPM 加域名时也只在内网解析。
