<p align="center">
  <img src="icon.png" alt="FlClash-web" width="128">
</p>

<h1 align="center">
  <a href="https://github.com/libzonda/FlClash-web">FlClash-web</a>
</h1>

<p align="center">
  一个 Flutter Web 构建的 <a href="https://github.com/chen08209/FlClash">FlClash</a>
</p>

<p align="center">
  <a href="README.md">English</a> | <a href="README_fr.md">Français</a> | <a href="README_es.md">Español</a> | <a href="README_ru.md">Русский</a> | <a href="README_ar.md">العربية</a> | <b>简体中文</b>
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

[更多截图](screenshots/)

本 fork 的镜像版本沿用官方版本并增加 Web 修订号，例如 `0.9.7-web.1`。加载优化、镜像分流和自启动选项见[部署说明](docs/loading-optimizations.md)。

> [!WARNING]
> **免责声明与合规提醒（使用前必读）**
>
> 1. **非官方衍生项目**：本项目仅对上游开源项目 [FlClash](https://github.com/chen08209/FlClash) 已支持的功能提供 Flutter Web 打包适配与容器化封装，**未增加或修改任何原始功能**，与原项目及作者无隶属、合作或背书关系；基于本项目打包或分发所产生的问题与原作者无关。
> 2. **不提供任何代理服务**：本项目仅为本地网络代理客户端工具，**不提供、不出售、不推荐**任何代理服务器、节点、订阅、机场或网络接入服务，亦不与任何此类服务提供者存在合作、代理或担保关系。
> 3. **合法合规与自担风险**：请严格遵守你所在国家或地区的法律法规。本项目仅限合法合规的学习、研究与网络调试用途，因使用本项目或导入第三方订阅/配置所产生的全部后果与法律责任，均由使用者自行承担。
> 4. **首次使用须同意声明**：本项目遵循上游项目原有的免责声明机制，首次启动时需完整阅读并复述确认内置免责声明后方可启动核心。继续下载、部署或使用本项目，即表示你已阅读并理解完整的[免责声明](DISCLAIMER.md)。

## 更新日志

- **2026-12-21 (`v0.9.7`)**
  - 同步升级至上游 FlClash `v0.9.7`（更新 Rust **Concord** 内核），适配上游 `plugins/native` 目录变更、`ffi_channel` Web 兼容层及 Flutter `3.50.3` 构建链路（[`761f098`](https://github.com/libzonda/FlClash-web/commit/761f098)）。
  - 修复开启「自动运行」后容器/服务器重启时需打开 Web UI 核心才会启动的问题：服务端启动时通过 Concord 原生 `source.replay` 无损重放已保存状态（`accepted.json` / 旧版 `config.yaml`）自动拉起核心与端口监听（[#9](https://github.com/libzonda/FlClash-web/issues/9)，[`bd20692`](https://github.com/libzonda/FlClash-web/commit/bd20692)）。
- **2026-12-16 (`v0.9.6`)**
  - 同步升级至上游 FlClash `v0.9.6`，内核切换为全新的 Rust **Concord**（[`fc15949`](https://github.com/libzonda/FlClash-web/commit/fc15949)）。
  - 修复更新订阅时 Web UI 主线程卡死数秒的问题：将异步文件读写改为非阻塞 `fetch` + 原始 `Uint8Array` 传输、文件复制改为服务端 `/api/fs/copy`，并对 SQLite 落盘增加事务合并与防抖异步上传（[#6](https://github.com/libzonda/FlClash-web/issues/6)，[`b3b6d5b`](https://github.com/libzonda/FlClash-web/commit/b3b6d5b)）。
  - 小提示：新版默认主题色已调整为橙色，可在 **工具 -> 主题** 中自行修改。
- **2026-12-11 (`v0.9.5`)**
  - 修复 Docker 镜像硬编码 `CMD` 参数导致环境变量 `FLCLASH_WEB_LISTEN` / `FLCLASH_DATA_DIR` 不生效的问题（[#5](https://github.com/libzonda/FlClash-web/issues/5)，[`b4cdfb3`](https://github.com/libzonda/FlClash-web/commit/b4cdfb3)）。
- **2026-12-09 (`v0.9.5`)**
  - 修复 Web 端 `HiddenWindowFocusGuard` 导致所有文本输入框无法聚焦输入的问题（[#3](https://github.com/libzonda/FlClash-web/issues/3)，[`13acab4`](https://github.com/libzonda/FlClash-web/commit/13acab4)）。
- **2026-11-25 (`v0.9.4`)**
  - 修复 TUN / Fake-IP 模式下内网 IP 展示优先级及配置变更后未及时刷新的问题（[`5707228`](https://github.com/libzonda/FlClash-web/commit/5707228)）。
- **2026-11-22 (`v0.9.4`)**
  - 修复 `v0.9.4` Web 端因 `flutter_rust_bridge` 原生调用导致启动失败的问题（[#2](https://github.com/libzonda/FlClash-web/issues/2)，[`d98f25a`](https://github.com/libzonda/FlClash-web/commit/d98f25a)）。

---

## 1 项目介绍

FlClash-web 将 Flutter Web 界面嵌入 Go 服务端，与 Rust 编写的 Concord 内核一起运行。关闭浏览器后，代理仍可在后台运行。此 fork 默认仅构建测试产物，手动选择 `publish_beta` 才会发布测试镜像。

---

## 2 Docker Compose 快速部署

创建 `docker-compose.yml`：

```yaml
services:
  flclash-web:
    image: flclash-web:0.9.7-web.1  # 按第 4 节在本地构建
    container_name: flclash-web
    restart: unless-stopped
    ports:
      - "80:80"             # Web UI 控制面板端口（默认 80）
      - "9090:9090"         # Clash 外部控制 RESTful API 端口（默认 9090）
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

- **Web 访问地址**：`http://<服务器IP>`（或 `http://<服务器IP>:80`）
- **外部控制器 (RESTful API)**：`http://<服务器IP>:9090`
- **代理端口**：`7890`

---

## 3 最佳实践

### 3.1 配置核心自启动
为确保容器启动或服务器重启后代理核心自动运行（无需每次手动进入 Web 界面点击启动）：
- 打开 Web 界面，进入 **工具** -> **常规** -> **启动与后台** -> 勾选 **启用自动运行** 选项。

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
    image: flclash-web:0.9.7-web.1  # 按第 4 节在本地构建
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
   - 访问 `http://192.168.1.200`（80 端口），进入 **工具** -> **进阶配置** -> **DNS**；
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
git -c url.https://github.com/.insteadOf=git@github.com: clone --recursive https://github.com/lifeek23/flclash-web.git
cd flclash-web

# 2. 一键构建 Docker 镜像
docker build --build-arg FLCLASH_SOURCE_COMMIT="$(git -C FlClash rev-parse HEAD)" -t flclash-web:0.9.7-web.1 .
```

---

## 开源协议与致谢

- 本项目基于 [GPL-3.0 License](LICENSE) 开源。
- 特别感谢原项目 [FlClash](https://github.com/chen08209/FlClash) 及其作者 [chen08209](https://github.com/chen08209)。

