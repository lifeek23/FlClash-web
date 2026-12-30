# Changelog

[English](#english) | [中文](#中文)

## English

- **2026-12-27 (`v0.9.7`)**
  - Improved Web UI stability and UX without modifying upstream features: added server-side WebSocket Ping/Pong keepalive (25s) with read timeout cleanup and automatic focus/visibility/online reconnect; preserved server core start time across page refreshes so the runtime clock stays accurate; redirected Web update checks to `libzonda/FlClash-web` using redirect-first lookup to avoid GitHub API `403` rate limits and Pre-release `SHA256SUMS` errors ([#7](https://github.com/libzonda/FlClash-web/issues/7), [`77e85f7`](https://github.com/libzonda/FlClash-web/commit/77e85f7)).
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

## 中文

- **2026-12-27 (`v0.9.7`)**
  - 优化 Web 端长连接稳定性与使用体验（不增改任何功能）：服务端增加 WebSocket Ping/Pong 心跳保活（25s）与失活清理，前端增加页面获焦/恢复可见/网络恢复自动重连（先探测后端可达性再重连）；修复刷新网页后「运行时长」重新计时的问题，改以服务端核心真实启动时间为准；将 Web 端检查更新指向 `libzonda/FlClash-web` 并优先走 Release 重定向查询，避免 GitHub API `403` 限流与 Pre 通道 `SHA256SUMS` 报错（[#7](https://github.com/libzonda/FlClash-web/issues/7)，[`77e85f7`](https://github.com/libzonda/FlClash-web/commit/77e85f7)）。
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
