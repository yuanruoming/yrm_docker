# YRM Docker

A self-hosted panel for one Docker host: Compose projects, containers, images and networks, plus a home page with your apps. One Go binary with a Vue front end, shipped as a single image.

Built for a single admin on a home network. It tells you what changed and leaves the decisions to you: nothing updates, restarts or cleans up on its own.

## Features

**Docker**
- **Overview**: health banner (crashed, unhealthy and stopped containers), host CPU and memory charts, disk usage with a guided clean-up.
- **Compose**: create, edit (YAML and `.env`), start, stop, build, update and delete projects. Changes not yet applied are flagged. Tasks keep running when the page is closed.
- **Containers**: logs (live, merged per project), web terminal, live usage, ports and mounts.
- **Images**: manual update check straight against the registries (nothing is downloaded), update badges on projects, pull and prune.
- **Networks and ports**: who is attached to what, create and delete networks.
- **Self-update**: updates its own container through a short-lived helper.

**Files**
- Browse, upload, download, rename and delete in the folders you choose. Broken uploads and downloads continue where they stopped, and new files get the owner of the folder they are in.

**Home**
- Dock and Launchpad of your apps, with icons fetched automatically and a status dot from the linked container. Each app opens in a new tab or in a window inside the panel.
- Wallpapers with a slideshow; each photo keeps its own position, zoom and dim.

**Around it**
- Telegram notifications when a container crashes, keeps restarting, turns unhealthy or recovers, when the disk is almost full and when a scheduled backup fails. Optionally with the last log lines.
- Backup of the data of your projects (folders and volumes) to a folder you choose, for example on a second disk. Each project is stopped only while its data is packed, and each backup is a plain `.tar.gz`. Run it once or on a schedule that keeps the last few. Import one to bring a project back, also after it was deleted or on another server.
- Backup and restore of settings, apps, wallpapers and every project's compose file and `.env`.
- Full-screen sign-in, "remember me", rate-limited login, CSRF and same-origin checks.

## Quick start

```bash
mkdir -p /docker/yrm_docker && cd /docker/yrm_docker
curl -fsSLO https://raw.githubusercontent.com/yuanruoming/yrm_docker/main/docker-compose.yml
docker compose up -d
```

Open `http://<host>:10443` and create the admin account. Compose projects live under `/docker` (one folder per project), mounted at the same path inside the container.

A step-by-step guide for a fresh Debian server is in [DEPLOY.md](DEPLOY.md) (Chinese).

## Configuration

| Variable | Default | Purpose |
|---|---|---|
| `LISTEN_ADDR` | `:10443` | Listen address |
| `DATA_DIR` | `/app/data` | Database, wallpapers, icons |
| `STACK_ROOTS` | `/docker` | Folders holding Compose projects (comma-separated, mounted at the same path) |
| `FILE_ROOTS` | same as `STACK_ROOTS` | Folders shown in Files (comma-separated, mounted at the same path) |
| `DOCKER_HOST` | `unix:///var/run/docker.sock` | Docker Engine endpoint |
| `REQUIRE_SETUP_TOKEN` | off | `true`: initial setup asks for a one-time token printed in the logs |
| `SETUP_TOKEN` | empty | Use this setup token instead of a random one |
| `TRUSTED_PROXIES` | this host and its Docker networks | Proxies whose `X-Forwarded-*` headers are trusted; `none` trusts no one |
| `ALLOWED_ORIGINS` | empty | Extra origins allowed to open the log and terminal WebSockets |

## Security

Access to `docker.sock` is root on the host, and so is the admin account of this panel. Keep it on your LAN, behind a VPN or an authenticating reverse proxy, never directly on the internet.

## Development

```bash
cd web && npm install && npm run dev   # front end on :5173, proxies /api to :10443
go run ./cmd/server                    # back end on :10443 (run npm run build first)
go test ./... && (cd web && npm test)  # tests, no Docker needed
```
