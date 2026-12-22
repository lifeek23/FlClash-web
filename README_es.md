<p align="center">
  <img src="icon.png" alt="FlClash-web" width="128">
</p>

<h1 align="center">
  <a href="https://github.com/libzonda/FlClash-web">FlClash-web</a>
</h1>

<p align="center">
  Una compilación Flutter Web de <a href="https://github.com/chen08209/FlClash">FlClash</a>
</p>

<p align="center">
  <a href="README.md">English</a> | <a href="README_fr.md">Français</a> | <b>Español</b> | <a href="README_ru.md">Русский</a> | <a href="README_ar.md">العربية</a> | <a href="README_zh-CN.md">简体中文</a>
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

[Más capturas de pantalla](screenshots/)

> [!NOTE]
> **Notas sobre etiquetas de imagen y compilación**
> Este repositorio está alojado en GitHub Actions para compilaciones automatizadas que siguen las versiones oficiales de FlClash (por ejemplo, `0.9.6`, `latest`). Solo atiende problemas de empaquetado, compatibilidad Web y rendimiento, **sin añadir ni modificar ninguna función**. Las correcciones menores pueden reconstruir y sobrescribir directamente la misma etiqueta de versión; simplemente ejecute `docker pull` de nuevo para actualizar.

> [!WARNING]
> **免责声明与合规提醒（使用前必读）**
>
> 1. **非官方衍生项目**：本项目仅对上游开源项目 [FlClash](https://github.com/chen08209/FlClash) 已支持的功能提供 Flutter Web 打包适配与容器化封装，**未增加或修改任何原始功能**，与原项目及作者无隶属、合作或背书关系；基于本项目打包或分发所产生的问题与原作者无关。
> 2. **不提供任何代理服务**：本项目仅为本地网络代理客户端工具，**不提供、不出售、不推荐**任何代理服务器、节点、订阅、机场或网络接入服务，亦不与任何此类服务提供者存在合作、代理或担保关系。
> 3. **合法合规与自担风险**：请严格遵守你所在国家或地区的法律法规。本项目仅限合法合规的学习、研究与网络调试用途，因使用本项目或导入第三方订阅/配置所产生的全部后果与法律责任，均由使用者自行承担。
> 4. **首次使用须同意声明**：本项目遵循上游项目原有的免责声明机制，首次启动时需完整阅读并复述确认内置免责声明后方可启动核心。继续下载、部署或使用本项目，即表示你已阅读并理解完整的[免责声明](DISCLAIMER.md)。

## Registro de cambios

- **2026-12-21 (`v0.9.7`)**
  - Sincronizado con FlClash `v0.9.7` (con actualización del núcleo Rust **Concord**) y adaptado el flujo de compilación y las capas de compatibilidad Web para el cambio de nombre `plugins/native`, `ffi_channel` y Flutter `3.50.3` ([`761f098`](https://github.com/libzonda/FlClash-web/commit/761f098)).
  - Se corrigió que «Auto Run» no iniciara el núcleo automáticamente tras reiniciar el contenedor/servidor sin abrir la interfaz Web, reproduciendo el estado guardado de Concord (`accepted.json` o `config.yaml` heredado) al arrancar ([#9](https://github.com/libzonda/FlClash-web/issues/9), [`bd20692`](https://github.com/libzonda/FlClash-web/commit/bd20692)).
- **2026-12-16 (`v0.9.6`)**
  - Sincronizado con FlClash `v0.9.6`, migrando del antiguo núcleo Clash.Meta al nuevo núcleo Rust **Concord** ([`fc15949`](https://github.com/libzonda/FlClash-web/commit/fc15949)).
  - Se corrigió el bloqueo de la interfaz Web durante varios segundos al actualizar suscripciones, reemplazando XHR síncrono (`syncBinaryWrite` / `syncJsonRequest`) por `fetch` no bloqueante + `Uint8Array` sin procesar, `/api/fs/copy` en el servidor y persistencia SQLite con rebote ([#6](https://github.com/libzonda/FlClash-web/issues/6), [`b3b6d5b`](https://github.com/libzonda/FlClash-web/commit/b3b6d5b)).
  - Consejo: el color de tema predeterminado cambió a naranja en `v0.9.6`; puede personalizarlo en **Tools** -> **Theme** (Herramientas -> Tema).
- **2026-12-11 (`v0.9.5`)**
  - Se corrigió que las variables de entorno Docker `FLCLASH_WEB_LISTEN` y `FLCLASH_DATA_DIR` fueran sobrescritas por parámetros `CMD` fijos ([#5](https://github.com/libzonda/FlClash-web/issues/5), [`b4cdfb3`](https://github.com/libzonda/FlClash-web/commit/b4cdfb3)).
- **2026-12-09 (`v0.9.5`)**
  - Se corrigió la pérdida de foco en los campos de texto de la interfaz Web causada por `HiddenWindowFocusGuard` ([#3](https://github.com/libzonda/FlClash-web/issues/3), [`13acab4`](https://github.com/libzonda/FlClash-web/commit/13acab4)).
- **2026-11-25 (`v0.9.4`)**
  - Se corrigió la prioridad de visualización de la IP intranet TUN / Fake-IP y la actualización de interfaces de red tras cambios de configuración ([`5707228`](https://github.com/libzonda/FlClash-web/commit/5707228)).
- **2026-11-22 (`v0.9.4`)**
  - Se corrigió el fallo de inicio de `v0.9.4` provocado por llamadas nativas de `flutter_rust_bridge` en Web ([#2](https://github.com/libzonda/FlClash-web/issues/2), [`d98f25a`](https://github.com/libzonda/FlClash-web/commit/d98f25a)).

---

## 1 Introducción

[FlClash](https://github.com/chen08209/FlClash) es un excelente cliente proxy multiplataforma, pero no resulta sencillo operarlo en entornos sin interfaz gráfica como servidores Linux, NAS o routers por software. **FlClash-web compila nativamente la interfaz completa de Flutter a Flutter Web** (**sin sobrecarga de VNC ni escritorio virtual**) y la empaqueta en un **único contenedor Docker** listo para usar. Ofrece un consumo mínimo de recursos, interacción fluida, ejecución persistente del proxy en segundo plano al cerrar el navegador y persistencia de datos en el servidor sin intrusión en el código original. GitHub Actions supervisa automáticamente las versiones originales cada 6 horas y dispara compilaciones multiarquitectura y publicación en Docker.

---

## 2 Inicio rápido con Docker Compose

Cree un archivo `docker-compose.yml`:

```yaml
services:
  flclash-web:
    image: ghcr.io/libzonda/flclash-web:latest
    container_name: flclash-web
    restart: unless-stopped
    ports:
      - "80:80"             # Panel Web UI (predeterminado 80)
      - "9090:9090"         # API RESTful de Clash (external-controller, predeterminado 9090)
      - "7890:7890/tcp"     # Proxy mixto de Clash (predeterminado 7890, HTTP/SOCKS5)
      - "7890:7890/udp"
    # Para habilitar proxy transparente en modo TUN, descomente la siguiente línea para usar red del host:
    # network_mode: host
    environment:
      - TZ=Asia/Shanghai                  # Zona horaria (UTC por defecto)
      - FLCLASH_WEB_LISTEN=0.0.0.0:80     # Dirección de escucha Web (predeterminado 0.0.0.0:80)
      - FLCLASH_DATA_DIR=/data            # Directorio de datos (predeterminado /data)
    volumes:
      - ./data:/data        # Almacenamiento persistente de datos (predeterminado /data)
    # Necesario solo para proxy transparente en modo TUN (opcional para proxy normal):
    cap_add:
      - NET_ADMIN           # Privilegios de administración de red para TUN
      - NET_RAW
    devices:
      - /dev/net/tun:/dev/net/tun  # Mapeo del dispositivo TUN
```

Inicie el contenedor:

```bash
docker compose up -d
```

- **URL del panel Web**: `http://<IP_DEL_SERVIDOR>` (o `http://<IP_DEL_SERVIDOR>:80`)
- **Controlador externo (API RESTful)**: `http://<IP_DEL_SERVIDOR>:9090`
- **Puerto proxy**: `7890`

---

## 3 Mejores prácticas

### 3.1 Configurar el inicio automático del núcleo
Para asegurar que el núcleo proxy se inicie automáticamente tras arrancar el contenedor o reiniciar el servidor sin activación manual en la interfaz Web:
- Abra la interfaz Web, vaya a **Tools** -> **General** -> **Startup & Background** -> active **Auto Run**.

### 3.2 Modo router auxiliar (IP dedicada Macvlan)
Usar Docker Macvlan para asignar una IP LAN dedicada a FlClash-web evita conflictos de puertos en el host (como el puerto 53 ocupado por systemd-resolved) y enruta el tráfico de los dispositivos LAN de forma transparente.

#### Paso 1: Crear una red Macvlan
Ejecute en el host (reemplace `eth0`, subred y puerta de enlace según su red):

```bash
# 1. Habilitar modo promiscuo en la interfaz de red del host
sudo ip link set eth0 promisc on

# 2. Crear la red Docker macvlan
docker network create -d macvlan \
  --subnet=192.168.1.0/24 \
  --gateway=192.168.1.1 \
  -o parent=eth0 flclash_net
```

#### Paso 2: Desplegar el contenedor con IP dedicada
Cree `docker-compose.yml` (suponiendo la IP `192.168.1.200`):

```yaml
services:
  flclash-web:
    image: ghcr.io/libzonda/flclash-web:latest
    container_name: flclash-web
    restart: unless-stopped
    networks:
      flclash_net:
        ipv4_address: 192.168.1.200   # IP LAN dedicada para FlClash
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

#### Paso 3: Configurar el panel FlClash y los dispositivos objetivo
1. **Habilitar escucha DNS en el puerto 53**:
   - Acceda a `http://192.168.1.200` (puerto 80), vaya a **Tools** -> **Advanced Settings** -> **DNS**;
   - Haga clic en **Add Override** -> cambie **Listen Address** a `0.0.0.0:53` y guarde, luego active el **Modo TUN**.
2. **Configuración de red del dispositivo objetivo (PC / Teléfono / TV)**:
   - Configure IPv4 manualmente:
     - **Puerta de enlace**: `192.168.1.200`
     - **DNS preferido**: `192.168.1.200`

---

## 4 Compilar desde el código fuente

No se requiere entorno local de Flutter, Rust ni Go. Puede construir la imagen directamente mediante compilación multietapa de Docker:

```bash
# 1. Clonar el repositorio con submódulos
git clone --recursive https://github.com/libzonda/flclash-web.git
cd flclash-web

# 2. Construir la imagen Docker
docker build -t flclash-web:latest .
```

---

## Licencia y agradecimientos

- Este proyecto se distribuye bajo la licencia [GPL-3.0](LICENSE).
- Agradecimiento especial al proyecto original [FlClash](https://github.com/chen08209/FlClash) y a su autor [chen08209](https://github.com/chen08209).
