# 部署 YRM Docker（Debian）

全新 Debian 服务器上从头安装。每一段都可以直接复制粘贴执行。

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
    image: ghcr.io/yuanruoming/yrm_docker:1
    container_name: yrm_docker
    restart: unless-stopped
    logging:
      options:
        max-size: "10m"
        max-file: "3"
    ports:
      - "0.0.0.0:10443:10443"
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

- `:1` 只在发布正式版本（v1.x.x）时更新，没测过的开发版不会装到这台服务器上。`:latest` 是每次提交都更新的开发版，留给测试机用。
- `logging` 限制日志最多 3 × 10 MB。Docker 默认不限制，跑久了会一直变大；你自己的其他 compose 也建议加上同样几行。
- `/docker:/docker` 两边路径必须一样：compose 文件里的相对路径（例如 `./data`）是按宿主机路径解析的。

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

## 5.（可选）在 Files 里管理 `/data`

Files 默认只显示 `/docker`。要加入其他目录（以 `/data` 为例），先建好目录并把它交给你的用户（只改这一层，不动里面已有的文件）：

```bash
sudo mkdir -p /data
sudo chown $USER:$USER /data
```

在 compose 里加两行，**位置不能放错**（`...` 是原有内容，保持不动）：

```yaml
services:
  yrm_docker:
    ...
    environment:
      ...
      FILE_ROOTS: /data,/docker      # 放在 environment 里面
    volumes:
      ...
      - /data:/data:rslave           # 放在 volumes 里面
```

在 compose 所在目录先检查，显示 OK 再启动：

```bash
sudo docker compose config --quiet && echo OK
sudo docker compose up -d
```

- 报 `FILE_ROOTS false schema`：写到了 `environment:` 外面。
- 报 `did not find expected key`：多半是 `- /data:/data:rslave` 写进了 `environment:`。
- 两边路径必须一样（`/data:/data`），否则 Files 里找不到。

- 面板上传的文件会自动沿用所在文件夹的属主，SMB 用户可以正常修改。
- `rslave`：以后在 `/data` 下面挂载新硬盘，不用重启面板就能看到。挂在别处（例如 `/data3`）则两处各加一个：`FILE_ROOTS: /data,/docker,/data3` 和 `- /data3:/data3:rslave`。
- 没有回收站，删除后找不回来。

## 日常

**更新 YRM Docker**：发布新的正式版本后，Docker › Compose › yrm_docker › ••• › **Update**，页面会自动重新连接。

**看日志**：

```bash
sudo docker logs yrm_docker --tail 50
```

**回退到某个版本**：把 compose 里的 `:1` 改成具体版本号（例如 `:v1.0.0`），然后：

```bash
cd /docker/yrm_docker
sudo docker compose up -d
```

**备份项目**：Settings › Backup › Manage，先选一个文件夹（最好在另一个硬盘上，例如 `/data/backup`；要先按第 5 节加入 `/data`），再按 **New Backup** 勾选项目。

- compose 文件和 `.env` 一定会备份。勾了 **Data** 的项目会逐个停下、打包、再启动；不勾 Data 就不会停。
- 项目文件夹以外的目录（例如 `/data/media`）默认不勾，点项目右边的箭头可以加。
- 每次备份是 `<文件夹>/<项目>/<项目>_日期_时间.tar.gz`，里面有 `.env`（可能有密码）。手动备份不会自动删除；下载、删除用 Files。
- **定时**：New Backup 下面选 `Schedule`，选每天或每周、时间、保留几个（只删这个定时自己产生的旧备份）。时间按 compose 里的 `TZ`。失败会发 Telegram（要先在 Settings › Notifications 设好），硬盘没挂上也算失败；到点时面板没开着、超过一小时才开机的那次会跳过。
- 有项目失败时 Overview 一直是红色，直到那个项目下次备份成功。
- **还原**：Docker › Compose › **Import**，选一个备份。项目已经不在就建回来；还在就是 **Replace**，勾选的内容会整个换成备份里的样子，之后的改动会丢。完成后都会启动。
- **换服务器**：把备份文件夹搬过去，在 Settings › Backup › Manage 选它，再逐个 Import。
- YRM Docker 自己的数据不能在面板里还原，要先停下它再手动解开：

  ```bash
  cd /docker/yrm_docker && sudo docker compose down
  sudo mv data data.old
  sudo tar xzf /data/backup/yrm_docker/yrm_docker_<日期>.tar.gz --strip-components=1 project
  sudo docker compose up -d
  ```
- 不用面板也能解开：`project/` 是项目文件夹，`volumes/` 是各个 volume，`mounts/` 是外面的目录。

**备份设置**：Settings › About 的 Settings 那一行，下载的 zip 含设置、应用、壁纸、各项目的 compose 文件和 `.env`（`.env` 可能有密码，请妥善保存）。YRM Docker 自己的全部数据在 `/docker/yrm_docker/data`。

**宿主机 Docker 大版本升级后**：面板执行 Compose 用的是镜像里自带的 `docker compose`。如果升级后 Compose 操作报客户端版本太旧，到 GitHub Actions 重新运行一次构建，然后 Update。

**安全**：挂载 `docker.sock` 等于宿主机 root。只在局域网或 VPN 内使用，不要直接暴露到公网；用 NPM 加域名时也只在内网解析。

**用 NPM 加域名后**：
- 平时只用域名登录。`http://服务器IP:10443` 只在 NPM 坏掉时应急用；用过之后在 Account 页点 Sign Out。
- 端口 `0.0.0.0:10443` 只监听 IPv4：Docker 发布的端口不受 ufw 管，这样光猫放行 IPv6 时也不会把面板暴露出去。
- 面板默认只信任本机和 Docker 网段（NPM 在同一台机器的 Docker 里）传来的真实 IP。NPM 若在另一台机器上，在 compose 里加 `TRUSTED_PROXIES: NPM的IP`。检查方法：用域名登录后，F12 › Application › Cookies 里 `yrm_session` 的 Secure 打勾。
- 设备丢了：Account › Sign Out All Devices，或改一次密码。
