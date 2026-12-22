<p align="center">
  <img src="icon.png" alt="FlClash-web" width="128">
</p>

<h1 align="center">
  <a href="https://github.com/libzonda/FlClash-web">FlClash-web</a>
</h1>

<p align="center">
  A Flutter Web build of <a href="https://github.com/chen08209/FlClash">FlClash</a>
</p>

<p align="center">
  <b>English</b> | <a href="README_fr.md">Français</a> | <a href="README_es.md">Español</a> | <a href="README_ru.md">Русский</a> | <a href="README_ar.md">العربية</a> | <a href="README_zh-CN.md">简体中文</a>
</p>

<p align="center">
  <a href="https://github.com/libzonda/FlClash-web/actions/workflows/flclash-web.yml"><img src="https://img.shields.io/github/actions/workflow/status/libzonda/FlClash-web/flclash-web.yml?style=flat-square&logo=githubactions&label=build" alt="GitHub Actions Build"></a>
  <a href="https://hub.docker.com/r/libzonda/flclash-web"><img src="https://img.shields.io/docker/pulls/libzonda/flclash-web?style=flat-square&logo=docker" alt="Docker Pulls"></a>
  <a href="https://flutter.dev/multi-platform/web"><img src="https://img.shields.io/badge/flutter-web-02569B?style=flat-square&logo=flutter" alt="Flutter Web"></a>
  <a href="https://go.dev/"><img src="https://img.shields.io/badge/go-1.27+-00ADD8?style=flat-square&logo=go" alt="Go"></a>
  <a href="https://github.com/libzonda/FlClash-web/releases"><img src="https://img.shields.io/badge/arch-amd64%20%7C%20arm64-brightgreen?style=flat-square" alt="Architecture"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL--3.0-blue?style=flat-square" alt="License"></a>
</p>

<p align="center">
  <img src="screenshots/01.png" width="75%" alt="FlClash-web Desktop" />
  <img src="screenshots/phone01.jpg" width="21%" alt="FlClash-web Mobile" />
</p>

[More Screenshots](screenshots/)

This fork retains the official version with a Web revision, for example `0.9.7-web.1`. See [loading and deployment](docs/loading-optimizations.md) for resource routing, caching and core autostart.

> [!WARNING]
> **免责声明与合规提醒（使用前必读）**
>
> 1. **非官方衍生项目**：本项目仅对上游开源项目 [FlClash](https://github.com/chen08209/FlClash) 已支持的功能提供 Flutter Web 打包适配与容器化封装，**未增加或修改任何原始功能**，与原项目及作者无隶属、合作或背书关系；基于本项目打包或分发所产生的问题与原作者无关。
> 2. **不提供任何代理服务**：本项目仅为本地网络代理客户端工具，**不提供、不出售、不推荐**任何代理服务器、节点、订阅、机场或网络接入服务，亦不与任何此类服务提供者存在合作、代理或担保关系。
> 3. **合法合规与自担风险**：请严格遵守你所在国家或地区的法律法规。本项目仅限合法合规的学习、研究与网络调试用途，因使用本项目或导入第三方订阅/配置所产生的全部后果与法律责任，均由使用者自行承担。
> 4. **首次使用须同意声明**：本项目遵循上游项目原有的免责声明机制，首次启动时需完整阅读并复述确认内置免责声明后方可启动核心。继续下载、部署或使用本项目，即表示你已阅读并理解完整的[免责声明](DISCLAIMER.md)。

## Changelog

- **2026-12-21 (`v0.9.7`)**
  - Synced with upstream FlClash `v0.9.7` (with updated Rust **Concord** core) and adapted the Web build pipeline and shims for the `plugins/native` rename, `ffi_channel`, and Flutter `3.50.3` ([`761f098`](https://github.com/libzonda/FlClash-web/commit/761f098)).
  - Fixed headless Auto Run not starting the core automatically after container/server restarts without opening the Web UI by replaying saved Concord state (`accepted.json` / legacy `config.yaml`) on startup ([#9](https://github.com/libzonda/FlClash-web/issues/9), [`bd20692`](https://github.com/libzonda/FlClash-web/commit/bd20692)).
- **2026-12-16 (`v0.9.6`)**
  - Synced with upstream FlClash `v0.9.6`, migrating from the legacy Clash.Meta core to the new Rust **Concord** core ([`fc15949`](https://github.com/libzonda/FlClash-web/commit/fc15949)).
  - Fixed Web UI freezing for several seconds during subscription updates by replacing synchronous XHR (`syncBinaryWrite` / `syncJsonRequest`) with non-blocking `fetch` + raw `Uint8Array`, server-side `/api/fs/copy`, and debounced SQLite persistence ([#6](https://github.com/libzonda/FlClash-web/issues/6), [`b3b6d5b`](https://github.com/libzonda/FlClash-web/commit/b3b6d5b)).
  - Tip: The default theme color has changed to orange in `v0.9.6`; you can customize it under **Tools** -> **Theme**.
- **2026-12-11 (`v0.9.5`)**
  - Fixed `FLCLASH_WEB_LISTEN` and `FLCLASH_DATA_DIR` Docker environment variables being overridden by hardcoded `CMD` flags ([#5](https://github.com/libzonda/FlClash-web/issues/5), [`b4cdfb3`](https://github.com/libzonda/FlClash-web/commit/b4cdfb3)).
- **2026-12-09 (`v0.9.5`)**
  - Fixed Web UI text inputs losing focus / becoming uneditable caused by `HiddenWindowFocusGuard` ([#3](https://github.com/libzonda/FlClash-web/issues/3), [`13acab4`](https://github.com/libzonda/FlClash-web/commit/13acab4)).
- **2026-11-25 (`v0.9.4`)**
  - Fixed TUN / Fake-IP intranet IP display priority and refreshed network interfaces on config changes ([`5707228`](https://github.com/libzonda/FlClash-web/commit/5707228)).
- **2026-11-22 (`v0.9.4`)**
  - Fixed `v0.9.4` startup failure caused by `flutter_rust_bridge` native calls on Web ([#2](https://github.com/libzonda/FlClash-web/issues/2), [`d98f25a`](https://github.com/libzonda/FlClash-web/commit/d98f25a)).

---

## 1 Introduction

FlClash-web embeds the Flutter Web interface in a Go server and runs the Rust Concord core alongside it. The proxy keeps running when the browser closes. This fork builds test artifacts by default. Select `publish_beta` to publish testing images.

---

## 2 Quick Start with Docker Compose

Create a `docker-compose.yml` file:

```yaml
services:
  flclash-web:
    image: flclash-web:0.9.7-web.1  # Build locally from source
    container_name: flclash-web
    restart: unless-stopped
    ports:
      - "80:80"             # Web UI Dashboard (default 80)
      - "9090:9090"         # Clash RESTful API (external-controller, default 9090)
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

- **Web Dashboard URL**: `http://<SERVER_IP>` (or `http://<SERVER_IP>:80`)
- **External Controller (RESTful API)**: `http://<SERVER_IP>:9090`
- **Proxy Port**: `7890`

---

## 3 Best Practices

### 3.1 Configure Core Auto-start
To ensure the proxy core starts automatically after container launch or server reboot without requiring manual activation via the Web UI:
- Open the Web UI, navigate to **Tools** -> **General** -> **Startup & Background** -> enable **Auto Run**.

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
    image: flclash-web:0.9.7-web.1  # Build locally from source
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
git -c url.https://github.com/.insteadOf=git@github.com: clone --recursive https://github.com/lifeek23/flclash-web.git
cd flclash-web

# 2. Build Docker image
docker build --build-arg FLCLASH_SOURCE_COMMIT="$(git -C FlClash rev-parse HEAD)" -t flclash-web:0.9.7-web.1 .
```

---

## License & Acknowledgments

- This project is licensed under the [GPL-3.0 License](LICENSE).
- Special thanks to the upstream project [FlClash](https://github.com/chen08209/FlClash) and its author [chen08209](https://github.com/chen08209).
