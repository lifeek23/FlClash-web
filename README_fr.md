<p align="center">
  <img src="icon.png" alt="FlClash-web" width="128">
</p>

<h1 align="center">
  <a href="https://github.com/libzonda/FlClash-web">FlClash-web</a>
</h1>

<p align="center">
  Une version Flutter Web de <a href="https://github.com/chen08209/FlClash">FlClash</a>
</p>

<p align="center">
  <a href="README.md">English</a> | <b>Français</b> | <a href="README_es.md">Español</a> | <a href="README_ru.md">Русский</a> | <a href="README_ar.md">العربية</a> | <a href="README_zh-CN.md">简体中文</a>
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

[Plus de captures d'écran](screenshots/)

> [!NOTE]
> **Notes sur les balises d'image et la compilation**
> Ce dépôt est hébergé sur GitHub Actions pour des compilations automatisées suivant les versions officielles de FlClash (par ex. `0.9.6`, `latest`). Il traite uniquement les problèmes d'empaquetage, de compatibilité Web et de performance, **sans ajouter ni modifier aucune fonctionnalité**. Les correctifs mineurs peuvent reconstruire et écraser directement la même balise de version : exécutez simplement à nouveau `docker pull` pour mettre à jour.

> [!WARNING]
> **免责声明与合规提醒（使用前必读）**
>
> 1. **非官方衍生项目**：本项目仅对上游开源项目 [FlClash](https://github.com/chen08209/FlClash) 已支持的功能提供 Flutter Web 打包适配与容器化封装，**未增加或修改任何原始功能**，与原项目及作者无隶属、合作或背书关系；基于本项目打包或分发所产生的问题与原作者无关。
> 2. **不提供任何代理服务**：本项目仅为本地网络代理客户端工具，**不提供、不出售、不推荐**任何代理服务器、节点、订阅、机场或网络接入服务，亦不与任何此类服务提供者存在合作、代理或担保关系。
> 3. **合法合规与自担风险**：请严格遵守你所在国家或地区的法律法规。本项目仅限合法合规的学习、研究与网络调试用途，因使用本项目或导入第三方订阅/配置所产生的全部后果与法律责任，均由使用者自行承担。
> 4. **首次使用须同意声明**：本项目遵循上游项目原有的免责声明机制，首次启动时需完整阅读并复述确认内置免责声明后方可启动核心。继续下载、部署或使用本项目，即表示你已阅读并理解完整的[免责声明](DISCLAIMER.md)。

## Journal des modifications

- **2026-12-27 (`v0.9.7`)**
  - Amélioration de la stabilité et de l'expérience Web sans ajout ni modification de fonctionnalités : maintien de connexion WebSocket Ping/Pong côté serveur (25s) avec reconnexion automatique au retour du focus, de la visibilité ou du réseau ; conservation de l'heure réelle de démarrage du noyau après rafraîchissement de la page ; vérification des mises à jour redirigée vers `libzonda/FlClash-web` via redirection HTTP prioritaire pour éviter les limites `403` de l'API GitHub et les erreurs `SHA256SUMS` du canal Pre ([#7](https://github.com/libzonda/FlClash-web/issues/7), [`77e85f7`](https://github.com/libzonda/FlClash-web/commit/77e85f7)).
- **2026-12-21 (`v0.9.7`)**
  - Synchronisé avec la version amont FlClash `v0.9.7` (avec mise à jour du noyau Rust **Concord**) et adapté le pipeline de compilation ainsi que les couches de compatibilité Web au renommage `plugins/native`, à `ffi_channel` et à Flutter `3.50.3` ([`761f098`](https://github.com/libzonda/FlClash-web/commit/761f098)).
  - Correction du démarrage automatique sans interface qui ne lançait pas le noyau après un redémarrage du conteneur/serveur sans ouvrir l'interface Web, en rejouant l'état sauvegardé de Concord (`accepted.json` ou ancien `config.yaml`) au démarrage ([#9](https://github.com/libzonda/FlClash-web/issues/9), [`bd20692`](https://github.com/libzonda/FlClash-web/commit/bd20692)).

[Voir le journal des modifications complet](CHANGELOG.md)

---

## 1 Introduction

[FlClash](https://github.com/chen08209/FlClash) est un excellent client proxy multiplateforme, mais il n'est pas facile à utiliser dans des environnements sans interface graphique tels que les serveurs Linux, les NAS ou les routeurs logiciels. **FlClash-web compile nativement l'interface Flutter complète en Flutter Web** (**sans surcharge VNC ni bureau virtuel**) et l'empaquette dans un **conteneur Docker unique** prêt à l'emploi. Il offre une empreinte mémoire minimale, une interaction fluide, une exécution persistante du proxy en arrière-plan même après la fermeture du navigateur et une persistance des données côté serveur sans intrusion dans le code amont. GitHub Actions surveille automatiquement les versions amont toutes les 6 heures et déclenche les compilations multi-architectures ainsi que la publication Docker.

---

## 2 Démarrage rapide avec Docker Compose

Créez un fichier `docker-compose.yml` :

```yaml
services:
  flclash-web:
    image: ghcr.io/libzonda/flclash-web:latest
    container_name: flclash-web
    restart: unless-stopped
    ports:
      - "80:80"             # Tableau de bord Web UI (par défaut 80)
      - "9090:9090"         # API RESTful Clash (external-controller, par défaut 9090)
      - "7890:7890/tcp"     # Proxy mixte Clash (par défaut 7890, HTTP/SOCKS5)
      - "7890:7890/udp"
    # Pour activer le proxy transparent en mode TUN, décommentez la ligne ci-dessous pour utiliser le réseau hôte :
    # network_mode: host
    environment:
      - TZ=Asia/Shanghai                  # Fuseau horaire (UTC par défaut)
      - FLCLASH_WEB_LISTEN=0.0.0.0:80     # Adresse d'écoute Web (par défaut 0.0.0.0:80)
      - FLCLASH_DATA_DIR=/data            # Répertoire de données (par défaut /data)
    volumes:
      - ./data:/data        # Stockage persistant des données (par défaut /data)
    # Requis uniquement pour le proxy transparent en mode TUN (optionnel pour le proxy classique) :
    cap_add:
      - NET_ADMIN           # Privilèges d'administration réseau pour TUN
      - NET_RAW
    devices:
      - /dev/net/tun:/dev/net/tun  # Mappage du périphérique TUN
```

Démarrez le conteneur :

```bash
docker compose up -d
```

- **URL du tableau de bord Web** : `http://<IP_DU_SERVEUR>` (ou `http://<IP_DU_SERVEUR>:80`)
- **Contrôleur externe (API RESTful)** : `http://<IP_DU_SERVEUR>:9090`
- **Port proxy** : `7890`

---

## 3 Bonnes pratiques

### 3.1 Configurer le démarrage automatique du noyau
Pour garantir que le noyau proxy démarre automatiquement après le lancement du conteneur ou le redémarrage du serveur sans activation manuelle via l'interface Web :
- Ouvrez l'interface Web, allez dans **Tools** -> **General** -> **Startup & Background** -> activez **Auto Run**.

### 3.2 Mode routeur de contournement (IP dédiée Macvlan)
L'utilisation de Docker Macvlan pour attribuer une adresse IP LAN dédiée à FlClash-web évite les conflits de ports sur l'hôte (comme le port 53 occupé par systemd-resolved) et achemine le trafic des appareils du réseau local de manière transparente.

#### Étape 1 : Créer un réseau Macvlan
Exécutez sur la machine hôte (remplacez `eth0`, le sous-réseau et la passerelle selon votre réseau) :

```bash
# 1. Activer le mode promiscuous sur l'interface réseau hôte
sudo ip link set eth0 promisc on

# 2. Créer le réseau Docker macvlan
docker network create -d macvlan \
  --subnet=192.168.1.0/24 \
  --gateway=192.168.1.1 \
  -o parent=eth0 flclash_net
```

#### Étape 2 : Déployer le conteneur avec une IP dédiée
Créez `docker-compose.yml` (en supposant l'IP `192.168.1.200`) :

```yaml
services:
  flclash-web:
    image: ghcr.io/libzonda/flclash-web:latest
    container_name: flclash-web
    restart: unless-stopped
    networks:
      flclash_net:
        ipv4_address: 192.168.1.200   # IP LAN dédiée pour FlClash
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

#### Étape 3 : Configurer le panneau FlClash et les appareils cibles
1. **Activer l'écoute DNS sur le port 53** :
   - Accédez à `http://192.168.1.200` (port 80), allez dans **Tools** -> **Advanced Settings** -> **DNS** ;
   - Cliquez sur **Add Override** -> modifiez **Listen Address** en `0.0.0.0:53` et enregistrez, puis activez le **mode TUN**.
2. **Configuration réseau de l'appareil cible (PC / Téléphone / TV)** :
   - Configurez IPv4 manuellement :
     - **Passerelle** : `192.168.1.200`
     - **DNS préféré** : `192.168.1.200`

---

## 4 Compiler depuis les sources

Aucun environnement local Flutter, Rust ou Go n'est requis. Vous pouvez construire l'image directement via la compilation multi-étapes Docker :

```bash
# 1. Cloner le dépôt avec ses sous-modules
git clone --recursive https://github.com/libzonda/flclash-web.git
cd flclash-web

# 2. Construire l'image Docker
docker build -t flclash-web:latest .
```

---

## Licence et remerciements

- Ce projet est publié sous licence [GPL-3.0](LICENSE).
- Remerciements particuliers au projet amont [FlClash](https://github.com/chen08209/FlClash) et à son auteur [chen08209](https://github.com/chen08209).
