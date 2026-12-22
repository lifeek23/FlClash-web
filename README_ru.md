<p align="center">
  <img src="icon.png" alt="FlClash-web" width="128">
</p>

<h1 align="center">
  <a href="https://github.com/libzonda/FlClash-web">FlClash-web</a>
</h1>

<p align="center">
  Сборка <a href="https://github.com/chen08209/FlClash">FlClash</a> на базе Flutter Web
</p>

<p align="center">
  <a href="README.md">English</a> | <a href="README_fr.md">Français</a> | <a href="README_es.md">Español</a> | <b>Русский</b> | <a href="README_ar.md">العربية</a> | <a href="README_zh-CN.md">简体中文</a>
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

[Больше скриншотов](screenshots/)

> [!NOTE]
> **Примечания о тегах образов и сборке**
> Этот репозиторий размещён в GitHub Actions для автоматизированной сборки по мере выхода релизов FlClash (например, `0.9.6`, `latest`). В рамках проекта решаются только вопросы упаковки, совместимости с Web и производительности — **без добавления и изменения каких-либо функций**. Небольшие исправления могут пересобирать и перезаписывать тот же тег версии: просто выполните `docker pull` ещё раз для обновления.

> [!WARNING]
> **免责声明与合规提醒（使用前必读）**
>
> 1. **非官方衍生项目**：本项目仅对上游开源项目 [FlClash](https://github.com/chen08209/FlClash) 已支持的功能提供 Flutter Web 打包适配与容器化封装，**未增加或修改任何原始功能**，与原项目及作者无隶属、合作或背书关系；基于本项目打包或分发所产生的问题与原作者无关。
> 2. **不提供任何代理服务**：本项目仅为本地网络代理客户端工具，**不提供、不出售、不推荐**任何代理服务器、节点、订阅、机场或网络接入服务，亦不与任何此类服务提供者存在合作、代理或担保关系。
> 3. **合法合规与自担风险**：请严格遵守你所在国家或地区的法律法规。本项目仅限合法合规的学习、研究与网络调试用途，因使用本项目或导入第三方订阅/配置所产生的全部后果与法律责任，均由使用者自行承担。
> 4. **首次使用须同意声明**：本项目遵循上游项目原有的免责声明机制，首次启动时需完整阅读并复述确认内置免责声明后方可启动核心。继续下载、部署或使用本项目，即表示你已阅读并理解完整的[免责声明](DISCLAIMER.md)。

## Журнал изменений

- **2026-12-21 (`v0.9.7`)**
  - Синхронизация с FlClash `v0.9.7` (с обновлённым ядром **Concord** на Rust) и адаптация сборки и Web-прослоек под переименование `plugins/native`, `ffi_channel` и Flutter `3.50.3` ([`761f098`](https://github.com/libzonda/FlClash-web/commit/761f098)).
  - Исправлена ошибка, из-за которой при включённом автозапуске ядро не стартовало после перезапуска контейнера/сервера без открытия Web UI: теперь сервер автоматически воспроизводит сохранённое состояние Concord (`accepted.json` или устаревший `config.yaml`) при запуске ([#9](https://github.com/libzonda/FlClash-web/issues/9), [`bd20692`](https://github.com/libzonda/FlClash-web/commit/bd20692)).
- **2026-12-16 (`v0.9.6`)**
  - Синхронизация с FlClash `v0.9.6`: переход со старого ядра Clash.Meta на новое ядро **Concord** на Rust ([`fc15949`](https://github.com/libzonda/FlClash-web/commit/fc15949)).
  - Исправлено зависание веб-интерфейса на несколько секунд при обновлении подписок: синхронные XHR (`syncBinaryWrite` / `syncJsonRequest`) заменены на неблокирующий `fetch` + сырой `Uint8Array`, серверное копирование `/api/fs/copy` и отложенную запись SQLite ([#6](https://github.com/libzonda/FlClash-web/issues/6), [`b3b6d5b`](https://github.com/libzonda/FlClash-web/commit/b3b6d5b)).
  - Подсказка: в `v0.9.6` цвет темы по умолчанию изменён на оранжевый; его можно изменить в разделе **Tools** -> **Theme**.
- **2026-12-11 (`v0.9.5`)**
  - Исправлено перезаписывание переменных окружения Docker `FLCLASH_WEB_LISTEN` и `FLCLASH_DATA_DIR` жёстко заданными флагами `CMD` ([#5](https://github.com/libzonda/FlClash-web/issues/5), [`b4cdfb3`](https://github.com/libzonda/FlClash-web/commit/b4cdfb3)).
- **2026-12-09 (`v0.9.5`)**
  - Исправлена потеря фокуса в текстовых полях Web UI из-за `HiddenWindowFocusGuard` ([#3](https://github.com/libzonda/FlClash-web/issues/3), [`13acab4`](https://github.com/libzonda/FlClash-web/commit/13acab4)).
- **2026-11-25 (`v0.9.4`)**
  - Исправлен приоритет отображения локального IP в режиме TUN / Fake-IP и обновление сетевых интерфейсов при изменении конфигурации ([`5707228`](https://github.com/libzonda/FlClash-web/commit/5707228)).
- **2026-11-22 (`v0.9.4`)**
  - Исправлена ошибка запуска `v0.9.4` в Web, вызванная нативными вызовами `flutter_rust_bridge` ([#2](https://github.com/libzonda/FlClash-web/issues/2), [`d98f25a`](https://github.com/libzonda/FlClash-web/commit/d98f25a)).

---

## 1 Введение

[FlClash](https://github.com/chen08209/FlClash) — отличный кроссплатформенный прокси-клиент, однако им неудобно управлять на безэкранных системах, таких как Linux-серверы, NAS или программные маршрутизаторы. **FlClash-web нативно компилирует весь интерфейс Flutter в Flutter Web** (**без VNC и виртуального рабочего стола**) и упаковывает его в **единый Docker-контейнер**, готовый к запуску. Он отличается низким потреблением ресурсов, плавной работой интерфейса, непрерывной фоновой работой прокси после закрытия браузера и хранением данных на сервере без вмешательства в исходный код. GitHub Actions автоматически проверяет новые релизы каждые 6 часов и запускает мультиархитектурную сборку и публикацию Docker-образов.

---

## 2 Быстрый старт с Docker Compose

Создайте файл `docker-compose.yml`:

```yaml
services:
  flclash-web:
    image: ghcr.io/libzonda/flclash-web:latest
    container_name: flclash-web
    restart: unless-stopped
    ports:
      - "80:80"             # Панель Web UI (по умолчанию 80)
      - "9090:9090"         # RESTful API Clash (external-controller, по умолчанию 9090)
      - "7890:7890/tcp"     # Смешанный прокси Clash (по умолчанию 7890, HTTP/SOCKS5)
      - "7890:7890/udp"
    # Для прозрачного прокси в режиме TUN раскомментируйте строку ниже, чтобы использовать сеть хоста:
    # network_mode: host
    environment:
      - TZ=Asia/Shanghai                  # Часовой пояс (по умолчанию UTC)
      - FLCLASH_WEB_LISTEN=0.0.0.0:80     # Адрес прослушивания Web (по умолчанию 0.0.0.0:80)
      - FLCLASH_DATA_DIR=/data            # Каталог данных (по умолчанию /data)
    volumes:
      - ./data:/data        # Постоянное хранилище данных (по умолчанию /data)
    # Требуется только для режима TUN (необязательно для обычного прокси):
    cap_add:
      - NET_ADMIN           # Права управления сетью для TUN
      - NET_RAW
    devices:
      - /dev/net/tun:/dev/net/tun  # Проброс устройства TUN
```

Запустите контейнер:

```bash
docker compose up -d
```

- **Адрес Web-панели**: `http://<IP_СЕРВЕРА>` (или `http://<IP_СЕРВЕРА>:80`)
- **Внешний контроллер (RESTful API)**: `http://<IP_СЕРВЕРА>:9090`
- **Порт прокси**: `7890`

---

## 3 Рекомендации

### 3.1 Автозапуск ядра
Чтобы прокси-ядро запускалось автоматически после старта контейнера или перезагрузки сервера без ручного включения в браузере:
- Откройте Web UI, перейдите в **Tools** -> **General** -> **Startup & Background** -> включите **Auto Run**.

### 3.2 Режим шлюза (выделенный IP Macvlan)
Использование Docker Macvlan для выделения отдельного LAN IP для FlClash-web позволяет избежать конфликтов портов на хосте (например, порт 53, занятый systemd-resolved) и прозрачно маршрутизировать трафик устройств в локальной сети.

#### Шаг 1: Создайте сеть Macvlan
Выполните на хосте (замените `eth0`, подсеть и шлюз на параметры вашей сети):

```bash
# 1. Включите режим promiscuous на сетевом интерфейсе хоста
sudo ip link set eth0 promisc on

# 2. Создайте сеть Docker macvlan
docker network create -d macvlan \
  --subnet=192.168.1.0/24 \
  --gateway=192.168.1.1 \
  -o parent=eth0 flclash_net
```

#### Шаг 2: Разверните контейнер с выделенным IP
Создайте `docker-compose.yml` (например, с IP `192.168.1.200`):

```yaml
services:
  flclash-web:
    image: ghcr.io/libzonda/flclash-web:latest
    container_name: flclash-web
    restart: unless-stopped
    networks:
      flclash_net:
        ipv4_address: 192.168.1.200   # Выделенный LAN IP для FlClash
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

#### Шаг 3: Настройте панель FlClash и клиентские устройства
1. **Включите прослушивание DNS на порту 53**:
   - Перейдите на `http://192.168.1.200` (порт 80), откройте **Tools** -> **Advanced Settings** -> **DNS**;
   - Нажмите **Add Override** -> установите **Listen Address** в `0.0.0.0:53`, сохраните и включите **режим TUN**.
2. **Сетевые настройки клиентского устройства (ПК / телефон / ТВ)**:
   - Настройте IPv4 вручную:
     - **Шлюз**: `192.168.1.200`
     - **Предпочитаемый DNS**: `192.168.1.200`

---

## 4 Сборка из исходников

Локальная установка Flutter, Rust или Go не требуется. Вы можете собрать образ напрямую через многоэтапную сборку Docker:

```bash
# 1. Клонируйте репозиторий вместе с подмодулями
git clone --recursive https://github.com/libzonda/flclash-web.git
cd flclash-web

# 2. Соберите Docker-образ
docker build -t flclash-web:latest .
```

---

## Лицензия и благодарности

- Проект распространяется под лицензией [GPL-3.0](LICENSE).
- Особая благодарность оригинальному проекту [FlClash](https://github.com/chen08209/FlClash) и его автору [chen08209](https://github.com/chen08209).
