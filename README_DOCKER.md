<div align="center">
  <img src="https://raw.githubusercontent.com/lifeek23/FlClash-web/main/icon.png" alt="FlClash-web" width="128">
  <h1><a href="https://github.com/lifeek23/FlClash-web">FlClash-web</a></h1>
  <p>A Flutter Web build of <a href="https://github.com/chen08209/FlClash">FlClash</a></p>
  <p>
    <a href="https://github.com/lifeek23/FlClash-web/actions/workflows/flclash-web.yml"><img src="https://img.shields.io/github/actions/workflow/status/lifeek23/FlClash-web/flclash-web.yml?style=flat-square&logo=githubactions&label=build" alt="GitHub Actions Build"></a>
    <a href="https://flutter.dev/multi-platform/web"><img src="https://img.shields.io/badge/flutter-web-02569B?style=flat-square&logo=flutter" alt="Flutter Web"></a>
    <a href="https://go.dev/"><img src="https://img.shields.io/badge/go-1.27+-00ADD8?style=flat-square&logo=go" alt="Go"></a>
    <a href="https://github.com/lifeek23/FlClash-web/releases"><img src="https://img.shields.io/badge/arch-amd64%20%7C%20arm64-brightgreen?style=flat-square" alt="Architecture"></a>
    <a href="https://github.com/lifeek23/FlClash-web/blob/main/LICENSE"><img src="https://img.shields.io/badge/license-GPL--3.0-blue?style=flat-square" alt="License"></a>
  </p>
  <p>
    <img src="https://raw.githubusercontent.com/lifeek23/FlClash-web/main/screenshots/01.png" width="75%" alt="FlClash-web Desktop" />
    <img src="https://raw.githubusercontent.com/lifeek23/FlClash-web/main/screenshots/phone01.jpg" width="21%" alt="FlClash-web Mobile" />
  </p>
</div>

[More Screenshots / 更多截图](https://github.com/lifeek23/FlClash-web/tree/main/screenshots)

## 1 Introduction

[FlClash](https://github.com/chen08209/FlClash) is an excellent multi-platform proxy client, but it cannot be easily operated on headless environments such as Linux servers, NAS devices, or soft routers. **FlClash-web compiles the full Flutter UI natively into Flutter Web** (**without VNC or virtual desktop overhead**) and embeds it directly into the Go (Clash.Meta) core binary, delivering a standalone **single executable binary / single Docker container**. It offers minimal resource footprint, zero interaction lag, persistent background proxy execution when closing the browser, and server-side data persistence with zero code intrusion. GitHub Actions checks upstream every 6 hours and keeps build artifacts by default. Publishing is opt-in through `publish_beta`, which publishes `beta-latest` testing images without creating a GitHub Release or advancing `latest`.

---

## 2 Quick Start with Docker Compose

Create a `docker-compose.yml` file:

```yaml
services:
  flclash-web:
    image: ghcr.io/lifeek23/flclash-web:0.9.5-web.1
    container_name: flclash-web
    restart: unless-stopped
    ports:
      - "80:80"             # Web UI Dashboard (default 80)
      - "9090:9090"         # Clash External Controller (default 9090)
      - "7890:7890/tcp"     # Clash Mixed Proxy (default 7890, HTTP/SOCKS5)
      - "7890:7890/udp"
    # To enable transparent proxying in TUN mode, uncomment the line below to use host networking:
    # network_mode: host
    environment:
      - TZ=Asia/Shanghai                  # Timezone (default is UTC, recommended local)
      - FLCLASH_WEB_LISTEN=0.0.0.0:80     # Web listen address (default is 0.0.0.0:80)
      - FLCLASH_DATA_DIR=/data            # Data directory (default is /data)
    volumes:
      - ./data:/data        # Persistent data storage (default container path is /data)
    # Required only for TUN mode transparent proxying (optional for regular proxy):
    cap_add:
      - NET_ADMIN           # Network administration privileges for TUN
      - NET_RAW
    devices:
      - /dev/net/tun:/dev/net/tun  # TUN device mapping
```

Start the container:

```bash
docker compose up -d
```

- **Web Dashboard URL**: `http://<SERVER_IP>` (default port 80)
- **External Controller**: `http://<SERVER_IP>:9090`
- **Proxy Port**: `7890`

---

## 3 Best Practices

### 3.1 Configure Core Auto-start
Docker's `restart: unless-stopped` restarts the container when Docker starts unless it was manually stopped. The **Auto Run** switch under **Tools → General → Startup & Background** applies when the Web UI loads.

To start the proxy core when the container starts, even if nobody opens the Web UI, add this setting to the service's existing Compose `environment` list:

```yaml
environment:
  - FLCLASH_AUTO_START=true
```

The option defaults to off and requires a saved, valid `config.yaml` in the data volume.

### 3.2 Bypass Router Mode (Macvlan Dedicated IP)
Using Docker Macvlan to assign a dedicated LAN IP to FlClash-web avoids host port conflicts (such as port 53 occupied by systemd-resolved) and seamlessly routes traffic for LAN devices.

#### Step 1: Create Macvlan Network
Run on your host machine (replace `eth0`, subnet, and gateway with your network parameters):

```bash
# 1. Enable promiscuous mode on the host network interface
sudo ip link set eth0 promisc on

# 2. Create Docker macvlan network
docker network create -d macvlan \
  --subnet=192.168.1.0/24 \
  --gateway=192.168.1.1 \
  -o parent=eth0 flclash_net
```

#### Step 2: Deploy Container with Dedicated IP
Create `docker-compose.yml` (assuming assigned IP is `192.168.1.200`):

```yaml
services:
  flclash-web:
    image: ghcr.io/lifeek23/flclash-web:0.9.5-web.1
    container_name: flclash-web
    restart: unless-stopped
    networks:
      flclash_net:
        ipv4_address: 192.168.1.200   # Dedicated LAN IP for FlClash
    cap_add:
      - NET_ADMIN
      - NET_RAW
    devices:
      - /dev/net/tun:/dev/net/tun
    volumes:
      - ./data:/data
    environment:
      - TZ=Asia/Shanghai
      - FLCLASH_WEB_LISTEN=0.0.0.0:80
      - FLCLASH_DATA_DIR=/data

networks:
  flclash_net:
    external: true
```

#### Step 3: Configure FlClash Panel and Target Devices
1. **Enable Port 53 DNS Listening**:
   - Access `http://192.168.1.200` (port 80), go to **Tools** -> **Advanced Settings** -> **DNS**;
   - Click **Add Override** -> change **Listen Address** to `0.0.0.0:53` and save, then enable **TUN Mode**.
2. **Target Device Network Configuration (PC / Phone / TV)**:
   - Configure IPv4 manually:
     - **Gateway**: `192.168.1.200`
     - **Preferred DNS**: `192.168.1.200`

---

## 4 Build from Source

No local Flutter or Go development environment is required. You can build the container image directly via Docker multi-stage build:

```bash
# 1. Clone repository with submodules
git clone --recursive https://github.com/lifeek23/flclash-web.git
cd flclash-web

# 2. Build the checked-out official upstream revision with this fork's overlays
docker build \
  --build-arg FLCLASH_SOURCE_COMMIT="$(git -C FlClash rev-parse HEAD)" \
  --build-arg VERSION="$(sed -n 's/^version: *\([^+ ]*\).*/\1/p' FlClash/pubspec.yaml)-web.$(cat WEB_REVISION)" \
  --build-arg VCS_REF="$(git rev-parse HEAD)" \
  -t flclash-web:local .
```

---

## License & Acknowledgments

- This fork is based on [libzonda/FlClash-web](https://github.com/libzonda/FlClash-web).
- This project is licensed under the [GPL-3.0 License](https://github.com/lifeek23/FlClash-web/blob/main/LICENSE).
- Special thanks to the upstream project [FlClash](https://github.com/chen08209/FlClash) and its author [chen08209](https://github.com/chen08209).

---

# 简体中文

## 1 项目介绍

[FlClash](https://github.com/chen08209/FlClash) 是一款出色的跨平台代理客户端，但在 Linux 服务器、NAS 或软路由等无图形界面环境下难以远程使用。**本项目通过原生 Flutter Web 编译**（**非 VNC / 远程桌面方案**），将完整的 UI 界面直接内嵌至 Go (Clash.Meta) 核心中，实现**单个可执行文件 / 单个 Docker 容器**开箱即用。具备资源占用低、交互零延迟、浏览器关闭不影响后台代理运行、数据服务端持久化等优点，且代码零侵入；GitHub Actions 每 6 小时检测上游，默认仅构建并保存产物；手动勾选 `publish_beta` 才会发布 `beta-latest` 测试镜像，不创建 GitHub Release，也不更新正式 `latest`。

---

## 2 Docker Compose 快速部署

创建 `docker-compose.yml`：

```yaml
services:
  flclash-web:
    image: ghcr.io/lifeek23/flclash-web:0.9.5-web.1
    container_name: flclash-web
    restart: unless-stopped
    ports:
      - "80:80"             # Web UI 控制面板端口（默认 80）
      - "9090:9090"         # Clash 外部控制接口（默认 9090）
      - "7890:7890/tcp"     # Clash 混合代理端口（默认 7890，HTTP/SOCKS5）
      - "7890:7890/udp"
    # 如需 TUN 模式透明代理，建议取消下一行注释使用 host 网络模式：
    # network_mode: host
    environment:
      - TZ=Asia/Shanghai                  # 容器时区（镜像默认 UTC，建议指定本地时区）
      - FLCLASH_WEB_LISTEN=0.0.0.0:80     # Web 监听地址（镜像默认即为 0.0.0.0:80）
      - FLCLASH_DATA_DIR=/data            # 数据存储路径（镜像默认即为 /data）
    volumes:
      - ./data:/data        # 持久化配置与节点数据（容器内默认路径为 /data）
    # 以下为 TUN 模式所需权限与虚拟网卡设备（若仅使用普通端口代理可不配）：
    cap_add:
      - NET_ADMIN           # TUN 模式网络管理权限
      - NET_RAW
    devices:
      - /dev/net/tun:/dev/net/tun  # TUN 设备映射
```

启动容器：

```bash
docker compose up -d
```

- **Web 访问地址**：`http://<服务器IP>` (默认 80 端口)
- **外部控制器**：`http://<服务器IP>:9090`
- **代理端口**：`7890`

---

## 3 最佳实践

### 3.1 配置核心自启动
`restart: unless-stopped` 让 Docker 在启动时恢复容器，手动停止过的容器除外。Web 界面的 **工具 → 常规 → 启动与后台 → 启用自动运行** 在打开面板时生效。

如果希望容器一启动就拉起代理核心，即使没人打开面板，也请在现有 Compose 服务的 `environment` 列表中添加：

```yaml
environment:
  - FLCLASH_AUTO_START=true
```

该选项默认关闭，启用时需要数据卷中已有有效的 `config.yaml`。

### 3.2 旁路由透明网关模式（Macvlan 独立 IP）
通过 Docker Macvlan 网络为 FlClash-web 分配局域网独立 IP，可避免宿主机端口冲突（如 53 端口占用），轻松实现局域网内单台或多台设备无感透明分流。

#### 第一步：创建 Macvlan 独立网络
在宿主机执行（请将 `eth0` 替换为你的物理网卡名称，网段及网关根据实际网络修改）：

```bash
# 1. 开启宿主机网卡混杂模式
sudo ip link set eth0 promisc on

# 2. 创建 Docker macvlan 网络
docker network create -d macvlan \
  --subnet=192.168.1.0/24 \
  --gateway=192.168.1.1 \
  -o parent=eth0 flclash_net
```

#### 第二步：使用独立 IP 启动容器
编写 `docker-compose.yml`（假设分配独立 IP 为 `192.168.1.200`）：

```yaml
services:
  flclash-web:
    image: ghcr.io/lifeek23/flclash-web:0.9.5-web.1
    container_name: flclash-web
    restart: unless-stopped
    networks:
      flclash_net:
        ipv4_address: 192.168.1.200   # 分配给 FlClash 的局域网独立 IP
    cap_add:
      - NET_ADMIN
      - NET_RAW
    devices:
      - /dev/net/tun:/dev/net/tun
    volumes:
      - ./data:/data
    environment:
      - TZ=Asia/Shanghai
      - FLCLASH_WEB_LISTEN=0.0.0.0:80
      - FLCLASH_DATA_DIR=/data

networks:
  flclash_net:
    external: true
```

#### 第三步：FlClash 面板与目标设备配置
1. **开放 53 端口 DNS 监听**：
   - 访问 `http://192.168.1.200` (默认 80 端口)，进入 **工具** -> **进阶配置** -> **DNS**；
   - 点击 **添加覆写项** -> 将 **监听地址** 修改为 `0.0.0.0:53` 并保存，开启 **TUN 模式**。
2. **目标设备（手机/电脑/电视等）网络设置**：
   - 手动配置 IPv4：
     - **网关**：`192.168.1.200`
     - **首选 DNS**：`192.168.1.200`

---

## 4 自行构建方式

宿主机无需安装 Flutter 和 Go 环境，直接使用 Docker 多阶段构建即可：

```bash
# 1. 克隆代码（递归拉取子模块）
git clone --recursive https://github.com/lifeek23/flclash-web.git
cd flclash-web

# 2. 构建已检出的官方上游版本，应用本 fork 的适配与加载优化
docker build \
  --build-arg FLCLASH_SOURCE_COMMIT="$(git -C FlClash rev-parse HEAD)" \
  --build-arg VERSION="$(sed -n 's/^version: *\([^+ ]*\).*/\1/p' FlClash/pubspec.yaml)-web.$(cat WEB_REVISION)" \
  --build-arg VCS_REF="$(git rev-parse HEAD)" \
  -t flclash-web:local .
```

---

## 开源协议与致谢

- 本 fork 基于 [libzonda/FlClash-web](https://github.com/libzonda/FlClash-web)。
- 本项目基于 [GPL-3.0 License](https://github.com/lifeek23/FlClash-web/blob/main/LICENSE) 开源。
- 特别感谢原项目 [FlClash](https://github.com/chen08209/FlClash) 及其作者 [chen08209](https://github.com/chen08209)。


## Fork builds and immutable versions

This fork retains the official FlClash version and adds a web revision:
`0.9.5-web.1`, `0.9.5-web.2`, etc. `WEB_REVISION` is the positive integer
revision maintained in this repository. Bump it before publishing another
revision of the same upstream release. The official version is read from the
selected upstream tag, not changed to manufacture a new fork release.
The workflow builds test artifacts by default. Opt-in beta publication uses a
`beta-latest` tag plus a versioned `-beta.<run-number>` tag and never advances
`latest` or creates a GitHub Release. `beta-latest` follows the most recent opted-in
test build; the run-number tag identifies a specific build.
Images also receive a `sha-<full commit>` tag and OCI version/source/revision labels.

Both source Docker builds and `build.sh` use Flutter 3.50.1 and Go 1.27.3, enable
Flutter's content-hashed filenames, and embed the same integrity manifest and
Brotli/gzip variants. Compression is performed during the build, with no Python,
Brotli encoder, Nginx, or compression sidecar required in the runtime image.
`Dockerfile.prebuilt` packages the binaries produced by `build.sh` and is used by CI.

For a local standalone build, install `python3-brotli` alongside Flutter/Go, then run:

```sh
git submodule update --init --recursive
FLCLASH_TAG=v0.9.5 BUILD_ARCHS="amd64 arm64" ./build.sh
```

For a complete source Docker build, initialize the submodules first and pass the
actual upstream revision so the browser can select matching public resources:

```sh
docker build \
  --build-arg FLCLASH_SOURCE_COMMIT="$(git -C FlClash rev-parse HEAD)" \
  --build-arg VERSION="$(sed -n 's/^version: *\([^+ ]*\).*/\1/p' FlClash/pubspec.yaml)-web.$(cat WEB_REVISION)" \
  --build-arg VCS_REF="$(git rev-parse HEAD)" \
  -t flclash-web:local .
```

The Docker build copies the **patched** core from its web-builder stage. It does
not compile an unpatched host copy of the upstream core. SQLite is supplied by the
overlay, avoiding an unnecessary download and ensuring both build paths use the
same bytes.
