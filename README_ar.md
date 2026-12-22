<p align="center">
  <img src="icon.png" alt="FlClash-web" width="128">
</p>

<h1 align="center">
  <a href="https://github.com/libzonda/FlClash-web">FlClash-web</a>
</h1>

<p align="center">
  نسخة Flutter Web من <a href="https://github.com/chen08209/FlClash">FlClash</a>
</p>

<p align="center">
  <a href="README.md">English</a> | <a href="README_fr.md">Français</a> | <a href="README_es.md">Español</a> | <a href="README_ru.md">Русский</a> | <b>العربية</b> | <a href="README_zh-CN.md">简体中文</a>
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

[المزيد من لقطات الشاشة](screenshots/)

> [!NOTE]
> **ملاحظات وسوم الصور والبناء**
> يُستضاف هذا المستودع على GitHub Actions لإجراء عمليات بناء آلية تتبع إصدارات FlClash الأصلية (مثل `0.9.6` و `latest`). يقتصر نطاق الصيانة على معالجة مشكلات الحزم والتوافق مع الويب والأداء، **دون إضافة أو تعديل أي ميزات**. قد تؤدي الإصلاحات الطفيفة إلى إعادة بناء نفس وسم الإصدار واستبداله مباشرةً؛ ما عليك سوى تشغيل `docker pull` مجدداً للتحديث.

> [!WARNING]
> **免责声明与合规提醒（使用前必读）**
>
> 1. **非官方衍生项目**：本项目仅对上游开源项目 [FlClash](https://github.com/chen08209/FlClash) 已支持的功能提供 Flutter Web 打包适配与容器化封装，**未增加或修改任何原始功能**，与原项目及作者无隶属、合作或背书关系；基于本项目打包或分发所产生的问题与原作者无关。
> 2. **不提供任何代理服务**：本项目仅为本地网络代理客户端工具，**不提供、不出售、不推荐**任何代理服务器、节点、订阅、机场或网络接入服务，亦不与任何此类服务提供者存在合作、代理或担保关系。
> 3. **合法合规与自担风险**：请严格遵守你所在国家或地区的法律法规。本项目仅限合法合规的学习、研究与网络调试用途，因使用本项目或导入第三方订阅/配置所产生的全部后果与法律责任，均由使用者自行承担。
> 4. **首次使用须同意声明**：本项目遵循上游项目原有的免责声明机制，首次启动时需完整阅读并复述确认内置免责声明后方可启动核心。继续下载、部署或使用本项目，即表示你已阅读并理解完整的[免责声明](DISCLAIMER.md)。

## سجل التغييرات

- **2026-12-21 (`v0.9.7`)**
  - المزامنة مع إصدار FlClash الأصلي `v0.9.7` (مع تحديث نواة **Concord** بلغة Rust)، وتكييف مسار البناء وطبقة التوافق للويب مع إعادة تسمية `plugins/native` و`ffi_channel` وFlutter `3.50.3` ([`761f098`](https://github.com/libzonda/FlClash-web/commit/761f098)).
  - إصلاح عدم تشغيل النواة تلقائياً بعد إعادة تشغيل الحاوية/الخادم عند تفعيل التشغيل التلقائي دون فتح واجهة الويب، عبر إعادة تشغيل الحالة المحفوظة لـ Concord (`accepted.json` أو `config.yaml` القديم) عند بدء الخادم ([#9](https://github.com/libzonda/FlClash-web/issues/9)، [`bd20692`](https://github.com/libzonda/FlClash-web/commit/bd20692)).
- **2026-12-16 (`v0.9.6`)**
  - المزامنة مع إصدار FlClash الأصلي `v0.9.6` والانتقال من نواة Clash.Meta القديمة إلى نواة **Concord** الجديدة المكتوبة بلغة Rust ([`fc15949`](https://github.com/libzonda/FlClash-web/commit/fc15949)).
  - إصلاح تجمد واجهة الويب لعدة ثوانٍ عند تحديث الاشتراكات عبر استبدال طلبات XHR المتزامنة (`syncBinaryWrite` / `syncJsonRequest`) بطلبات `fetch` غير حاصرة + `Uint8Array` خام، والنسخ على الخادم `/api/fs/copy`، وحفظ SQLite المؤجل ([#6](https://github.com/libzonda/FlClash-web/issues/6)، [`b3b6d5b`](https://github.com/libzonda/FlClash-web/commit/b3b6d5b)).
  - تلميح: تغير لون السمة الافتراضي إلى البرتقالي في `v0.9.6`؛ يمكنك تخصيصه من **Tools** -> **Theme**.
- **2026-12-11 (`v0.9.5`)**
  - إصلاح تجاوز متغيرات بيئة Docker (`FLCLASH_WEB_LISTEN` و `FLCLASH_DATA_DIR`) بواسطة معاملات `CMD` الثابتة ([#5](https://github.com/libzonda/FlClash-web/issues/5)، [`b4cdfb3`](https://github.com/libzonda/FlClash-web/commit/b4cdfb3)).
- **2026-12-09 (`v0.9.5`)**
  - إصلاح فقدان التركيز في حقول إدخال النص بواجهة الويب الناتج عن `HiddenWindowFocusGuard` ([#3](https://github.com/libzonda/FlClash-web/issues/3)، [`13acab4`](https://github.com/libzonda/FlClash-web/commit/13acab4)).
- **2026-11-25 (`v0.9.4`)**
  - إصلاح أولوية عرض عنوان IP الداخلي في وضع TUN / Fake-IP وتحديث واجهات الشبكة عند تغيير الإعدادات ([`5707228`](https://github.com/libzonda/FlClash-web/commit/5707228)).
- **2026-11-22 (`v0.9.4`)**
  - إصلاح فشل تشغيل `v0.9.4` على الويب بسبب الاستدعاءات الأصلية لـ `flutter_rust_bridge` ([#2](https://github.com/libzonda/FlClash-web/issues/2)، [`d98f25a`](https://github.com/libzonda/FlClash-web/commit/d98f25a)).

---

## 1 مقدمة

يُعد [FlClash](https://github.com/chen08209/FlClash) عميل وكيل ممتاز متعدد المنصات، لكن يصعب تشغيله في البيئات الخالية من الواجهة الرسومية مثل خوادم Linux أو أجهزة NAS أو الموجهات البرمجية. **يقوم FlClash-web بتجميع واجهة Flutter الكاملة بشكل أصلي إلى Flutter Web** (**دون عبء VNC أو سطح مكتب افتراضي**) وتغليفها في **حاوية Docker واحدة** جاهزة للاستخدام. يوفر استهلاكاً منخفضاً للموارد، وتفاعلاً سلساً، واستمرار تشغيل الوكيل في الخلفية عند إغلاق المتصفح، وحفظ البيانات على الخادم دون المساس بالشيفرة الأصلية. يراقب GitHub Actions الإصدارات الأصلية تلقائياً كل 6 ساعات ويشغّل عمليات بناء متعددة المعماريات ونشر صور Docker.

---

## 2 البدء السريع باستخدام Docker Compose

أنشئ ملف `docker-compose.yml`:

```yaml
services:
  flclash-web:
    image: ghcr.io/libzonda/flclash-web:latest
    container_name: flclash-web
    restart: unless-stopped
    ports:
      - "80:80"             # لوحة تحكم Web UI (الافتراضي 80)
      - "9090:9090"         # واجهة Clash RESTful API (الافتراضي 9090)
      - "7890:7890/tcp"     # منفذ الوكيل المختلط (الافتراضي 7890، HTTP/SOCKS5)
      - "7890:7890/udp"
    # لتفعيل الوكيل الشفاف في وضع TUN، أزل التعليق عن السطر التالي لاستخدام شبكة المضيف:
    # network_mode: host
    environment:
      - TZ=Asia/Shanghai                  # المنطقة الزمنية (الافتراضي UTC)
      - FLCLASH_WEB_LISTEN=0.0.0.0:80     # عنوان استماع الويب (الافتراضي 0.0.0.0:80)
      - FLCLASH_DATA_DIR=/data            # مجلد البيانات (الافتراضي /data)
    volumes:
      - ./data:/data        # تخزين البيانات الدائم (الافتراضي /data)
    # مطلوب فقط لوضع TUN (اختياري للوكيل العادي):
    cap_add:
      - NET_ADMIN           # صلاحيات إدارة الشبكة لـ TUN
      - NET_RAW
    devices:
      - /dev/net/tun:/dev/net/tun  # ربط جهاز TUN
```

شغّل الحاوية:

```bash
docker compose up -d
```

- **رابط لوحة الويب**: `http://<SERVER_IP>` (أو `http://<SERVER_IP>:80`)
- **وحدة التحكم الخارجية (RESTful API)**: `http://<SERVER_IP>:9090`
- **منفذ الوكيل**: `7890`

---

## 3 أفضل الممارسات

### 3.1 تفعيل التشغيل التلقائي للنواة
لضمان تشغيل نواة الوكيل تلقائياً بعد بدء الحاوية أو إعادة تشغيل الخادم دون تدخل يدوي:
- افتح واجهة الويب وانتقل إلى **Tools** -> **General** -> **Startup & Background** -> فعّل **Auto Run**.

### 3.2 وضع الموجه الفرعي (عنوان IP مخصص عبر Macvlan)
استخدام Docker Macvlan لتعيين عنوان IP محلي مخصص لـ FlClash-web يتجنب تعارض المنافذ على المضيف (مثل المنفذ 53 المستخدم من قِبل systemd-resolved) ويوجه حركة مرور أجهزة الشبكة المحلية بسلاسة.

#### الخطوة 1: إنشاء شبكة Macvlan
نفّذ الأوامر التالية على الجهاز المضيف (استبدل `eth0` والشبكة الفرعية والبوابة بما يناسب شبكتك):

```bash
# 1. تفعيل الوضع المختلط على واجهة الشبكة للمضيف
sudo ip link set eth0 promisc on

# 2. إنشاء شبكة Docker macvlan
docker network create -d macvlan \
  --subnet=192.168.1.0/24 \
  --gateway=192.168.1.1 \
  -o parent=eth0 flclash_net
```

#### الخطوة 2: نشر الحاوية بعنوان IP مخصص
أنشئ ملف `docker-compose.yml` (بافتراض العنوان `192.168.1.200`):

```yaml
services:
  flclash-web:
    image: ghcr.io/libzonda/flclash-web:latest
    container_name: flclash-web
    restart: unless-stopped
    networks:
      flclash_net:
        ipv4_address: 192.168.1.200   # عنوان IP محلي مخصص لـ FlClash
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

#### الخطوة 3: إعداد لوحة FlClash والأجهزة المستهدفة
1. **تفعيل الاستماع لـ DNS على المنفذ 53**:
   - افتح `http://192.168.1.200` (المنفذ 80)، وانتقل إلى **Tools** -> **Advanced Settings** -> **DNS**؛
   - انقر على **Add Override** -> غيّر **Listen Address** إلى `0.0.0.0:53` واحفظ، ثم فعّل **وضع TUN**.
2. **إعداد الشبكة على الجهاز المستهدف (حاسوب / هاتف / تلفاز)**:
   - اضبط IPv4 يدوياً:
     - **البوابة (Gateway)**: `192.168.1.200`
     - **DNS المفضل**: `192.168.1.200`

---

## 4 البناء من المصدر

لا حاجة لتثبيت Flutter أو Rust أو Go محلياً؛ يمكنك بناء صورة الحاوية مباشرةً باستخدام البناء متعدد المراحل في Docker:

```bash
# 1. استنساخ المستودع مع الوحدات الفرعية
git clone --recursive https://github.com/libzonda/flclash-web.git
cd flclash-web

# 2. بناء صورة Docker
docker build -t flclash-web:latest .
```

---

## الترخيص والشكر

- هذا المشروع مرخّص بموجب [GPL-3.0 License](LICENSE).
- شكر خاص للمشروع الأصلي [FlClash](https://github.com/chen08209/FlClash) ومؤلفه [chen08209](https://github.com/chen08209).
