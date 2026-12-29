# autobgm

轻量化自托管全自动追番工具，监控 AniBT、Mikan 与自定义 RSS 源，推送种子到 qBittorrent，完成后按 Jellyfin 结构保种重命名并写入精简 `tvshow.nfo`。

使用 Go 编写，内嵌 Vue 3 WebUI 与 SQLite。项目参考了 **[Auto_Bangumi](https://github.com/EstrellaXD/Auto_Bangumi)** 与 **[Mikan-Downloader](https://github.com/misaka10843/Mikan-Downloader)**

---

## 相关截图

<details>
<summary>点击查看</summary>
    
<img width="1897" height="903" alt="image" src="https://github.com/user-attachments/assets/1b7831e9-a475-413a-b7c5-a8069f5a21ec" />

<img width="1889" height="911" alt="image" src="https://github.com/user-attachments/assets/7887f601-44fc-42c4-bb45-8dd7df0a47a4" />

<img width="1887" height="901" alt="image" src="https://github.com/user-attachments/assets/507738d4-26d0-4e49-a46a-bd45a372bf1a" />

<img width="1894" height="908" alt="image" src="https://github.com/user-attachments/assets/7eb86f31-6b23-4aef-9126-362f84540bed" />

<img width="741" height="895" alt="image" src="https://github.com/user-attachments/assets/0be57fca-a5e7-41d7-9b8c-199cda660c06" />

<img width="1900" height="903" alt="image" src="https://github.com/user-attachments/assets/d371fc7c-f8dd-4512-85fc-3104f334ab32" />

<img width="691" height="683" alt="image" src="https://github.com/user-attachments/assets/b26c2c44-52b9-4e84-b9cc-59d6cbf20449" />

</details>

## 核心特性

### 1. 订阅与规则解析（AniBT / Mikan / RSS）

- **AniBT Open API 集成**：支持检索番剧、查看字幕组与当季新番目录，并从 AniBT RSS 扩展字段提取 `bangumi_id`、季号与集数。
- **Mikan（蜜柑计划）支持**：支持 RSS 订阅、站内搜索，以及从详情页解析 Bangumi ID 与首播年份；支持配置 Mikan / AniBT 代理，Bangumi API 请求复用该代理。
- **规则解析与过滤**：基于规则解析季号、集数与外挂字幕语言（如 `.sc.ass` 映射为 `.zh-Hans.ass`）。添加或编辑订阅时可填写包含正则与排除正则，并实时预览匹配与过滤结果。
- **修订版替换与合集过滤**：检测到 `v2`/`v3` 等修订版时自动删除 qBittorrent 中旧版种子与文件后重新下载。默认跳过合集与多集打包（如 `合集`、`1-12`、`BATCH`），可按订阅单独开关。
- **补漏与进度控制**：支持设置起始集数（`start_episode`）与跳过已有集数（`skip_existing`），结合本地媒体目录扫描跳过已存在的剧集。

### 2. 保种重命名与 Jellyfin 目录整理

- **qBittorrent 4.x / 5.x 兼容**：对接 qBittorrent WebUI API v2。
- **不依赖硬链接**：下载完成后调用 qBittorrent 原生 `setLocation` 与 `renameFile` 移动并重命名文件，保持原有做种状态，适合 Docker 跨卷部署。
- **自定义命名模板**：输出 Jellyfin 标准目录结构（`{番剧名} ({年份})/Season {季}/S01E01.mp4`），重命名模板使用 Go `text/template` 语法，并在设置页提供实时预览。
- **精简 NFO**：仅在番剧根目录缺少 `tvshow.nfo` 时写入 `<lockdata>false</lockdata>` 与 `<bangumiid>`，元数据刮削交由 Jellyfin 的 Bangumi 插件完成。
- **本地目录工具**：支持对已有本地目录执行干跑（Dry-run）预览，确认变更后再批量重命名。

### 3. 番剧日历与 Bangumi 集成

- 按周展示放送表，支持「我的追番」「AniBT 当季」「Bangumi 每日放送」切换，提供当日时间轴与海报墙视图。
- 点击日历卡片可直接添加订阅或跳转到对应站点详情页。

### 4. 定时调度、通知与 WebUI

- **Cron 调度**：通过 Cron 表达式分别配置 RSS 轮询与重命名检查周期，设置页提供 Cron 语义解析与下次触发时间预览。
- **Webhook 通知**：支持自定义 HTTP `GET`/`POST`、请求头与 Go 模板正文，覆盖 `download`、`rename`、`error` 事件。
- **内嵌控制台**：Vue 3 + `@moetopia/ui` 单页前端通过 `embed.FS` 打包进二进制。除服务监听地址端口与数据库路径外，其余设置保存后立即生效。

---

## 目录与命名示例

```text
/media/Anime/
└── 16bit的感动 (2023)/
    ├── tvshow.nfo          # 仅包含 <lockdata>false</lockdata> 与 <bangumiid>
    └── Season 1/
        ├── S01E01.mp4
        └── S01E01.zh-Hans.ass
```

---

## 快速部署

### Docker Compose（推荐）

准备 `docker-compose.yml`：

```yaml
services:
  autobgm:
    image: ghcr.io/misaka10843/autobgm:latest
    build: .
    container_name: autobgm
    restart: unless-stopped
    # 建议与 qBittorrent 的 PUID:PGID 保持一致（scratch 镜像不读取 PUID/PGID/UMASK）
    # user: "1000:1000"
    environment:
      - TZ=Asia/Shanghai
    ports:
      - "8080:8080"
    volumes:
      - ./data:/data
      - /path/to/media:/media
```

容器启动入口为 `/autobgm -config /data/config.yaml`。启动前可将仓库中的 [`configs/config.example.yaml`](configs/config.example.yaml) 复制为 `./data/config.yaml` 并按需修改，也可启动后在 WebUI 中调整。

启动容器：

```bash
docker compose up -d
```

默认 WebUI 地址：`http://<主机IP>:8080/`。

### 路径映射与容器权限

| 配置项 | 视角 | 说明 |
| --- | --- | --- |
| `qbittorrent.download_path` | qBittorrent 容器 | 可选。默认留空，直接下载到 `{media_path}/{番剧名} ({年份})/Season {季}`，下完原地重命名（零跨盘拷贝，建议在 qB 开启 `.!qB` 未完成后缀）。如需先下到临时盘，则必须填写 qBittorrent 容器内实际挂载的下载路径。 |
| `qbittorrent.media_path` | qBittorrent 容器 | 媒体库路径，供下载完成后 `setLocation` 移动使用。 |
| `qbittorrent.local_media_path` | `autobgm` 容器 | 挂载的同一物理媒体库路径，供写入 `tvshow.nfo`、扫描已有剧集与本地库整理使用。 |

**容器权限**：镜像基于 `scratch`，**不读取 `PUID` / `PGID` / `UMASK` 环境变量**。如果 qBittorrent 以非 root 用户运行（例如 `PUID=1000`、`PGID=1000`），请在 `autobgm` 服务中配置 Docker 原生 `user: "1000:1000"`，并确保宿主机 `./data` 与媒体库目录对该 UID/GID 可写；否则 `autobgm` 以 `root` 创建番剧目录与 `tvshow.nfo` 后，qBittorrent 移动文件会因目录属主为 `root` 而报 `Permission denied`。

**常见排查**：

- `file_open (/downloads/autobgm/...) error: Permission denied`：检查 `qbittorrent.download_path` 是否与 qBittorrent 实际挂载的下载目录一致，以及该目录对 qBittorrent 运行用户是否可写。
- 跨磁盘移动：若 `download_path` 与 `media_path` 位于不同物理盘，qBittorrent 会实际拷贝后删除源文件，需确保目标盘剩余空间充足且权限正常。

### 数据存储

业务数据保存在 `database.path` 指定的 SQLite 文件中（容器内默认 `/data/autobgm.db`）。备份数据库前先停止容器。

---

## 基础配置

完整示例见 [`configs/config.example.yaml`](configs/config.example.yaml)：

```yaml
server:
  host: "0.0.0.0"
  port: 8080

database:
  path: "./data/autobgm.db"

qbittorrent:
  host: "http://127.0.0.1:8081"
  username: "admin"
  password: "adminadmin"
  category: "autobgm"
  download_path: ""
  media_path: "/media/Anime"
  local_media_path: "./media/Anime"

rename:
  template: 'S{{printf "%02d" .Season}}E{{printf "%02d" .Episode}}'
  include_subtitles: true

mikan:
  hosts:
    - "https://mikanani.me"
    - "https://mikanime.tv"
  proxy: ""

anibt:
  base_url: "https://anibt.net"
  proxy: ""

bangumi:
  base_url: "https://api.bgm.tv"
  access_token: ""

scheduler:
  rss_cron: "*/15 * * * *"
  rename_cron: "*/1 * * * *"

notifier:
  enabled: false
  method: "POST"
  url: ""
  headers:
    Content-Type: "application/json"
  body_template: '{"event":"{{.Event}}","title":"{{.Title}}","message":"{{.Message}}"}'
  events:
    - "download"
    - "rename"
    - "error"
```

说明：

- 在 WebUI 修改并保存配置后，除 `server.*` 与 `database.path` 外其余配置立即生效。
- `anibt.proxy` 留空时默认复用 `mikan.proxy`。

---

## 本地开发与构建

构建依赖：Go 1.27+、Node.js 22+、pnpm 12（`packageManager: pnpm@12.30.1`）。

### 本地开发（`@dekit/cli`）

[`dekit.yaml`](dekit.yaml) 配置了 Go 后端（`127.0.0.1:8080`）与 Vite 开发服务器（`127.0.0.1:5173`）的联合启动：

```bash
pnpm install
cp configs/config.example.yaml configs/config.dev.yaml
pnpm dev
```

常用测试命令：

```bash
pnpm test:go
pnpm test:web
```

### 手动编译单二进制

`web/embed.go` 通过 `embed.FS` 嵌入 `web/dist`，编译 Go 后端前需先构建前端产物：

```bash
# 1. 构建 WebUI
cd web
pnpm install --frozen-lockfile
pnpm build
cd ..

# 2. 编译 Go 静态二进制
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o autobgm ./cmd/autobgm

# 3. 运行
./autobgm -config ./configs/config.example.yaml
```

---

## 致谢与参考

- **[Auto_Bangumi](https://github.com/EstrellaXD/Auto_Bangumi)**
- **[Mikan-Downloader](https://github.com/misaka10843/Mikan-Downloader)**
- **[AniBT](https://anibt.net)** & **[Bangumi.tv](https://bgm.tv)**
- **[moetopia-ui](https://github.com/Moetopia/moetopia-ui)**
