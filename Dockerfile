# syntax=docker/dockerfile:1.7

# ==============================================================================
# Stage 1: Build Native Flutter Web UI (runs natively on $BUILDPLATFORM)
# ==============================================================================
FROM --platform=$BUILDPLATFORM debian:bookworm-slim AS web-builder

ARG FLUTTER_VERSION=3.50.3
ARG SQLITE3_WASM_VERSION=3.7.0
ARG FLCLASH_SOURCE_COMMIT
RUN test -n "${FLCLASH_SOURCE_COMMIT}" || (echo "Pass --build-arg FLCLASH_SOURCE_COMMIT=<upstream git SHA>" >&2; exit 1)

ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates \
    curl \
    git \
    python3 \
    python3-brotli \
    unzip \
    xz-utils \
    zip \
    && rm -rf /var/lib/apt/lists/*

ENV FLUTTER_HOME=/opt/flutter
ENV PATH="${FLUTTER_HOME}/bin:${PATH}"
RUN git clone --depth 1 --branch "${FLUTTER_VERSION}" https://github.com/flutter/flutter.git "${FLUTTER_HOME}" \
    && flutter config --no-analytics --enable-web

WORKDIR /workspace
COPY scripts/ ./scripts/
COPY overlay/ ./overlay/
COPY FlClash/ ./FlClash/
RUN printf '%s\n' "${FLCLASH_SOURCE_COMMIT}" > /workspace/FlClash/.source-revision

RUN mkdir -p /workspace/overlay/web && \
    if [ ! -f /workspace/overlay/web/sqlite3.wasm ]; then \
      curl -fsSL "https://github.com/simolus3/sqlite3.dart/releases/download/sqlite3-${SQLITE3_WASM_VERSION}/sqlite3.wasm" \
        -o /workspace/overlay/web/sqlite3.wasm; \
    fi

RUN python3 /workspace/scripts/prepare_web.py --apply \
    && cd /workspace/FlClash \
    && VER="$(sed -n 's/^version: *\([^+ ]*\).*/\1/p' pubspec.yaml | head -n 1)" \
    && flutter pub get \
    && flutter build web --release --no-tree-shake-icons --web-content-hash --no-web-resources-cdn --dart-define=APP_ENV=stable --build-name="${VER}" \
    && ENGINE_REVISION="$(flutter --version --machine | python3 -c 'import json,sys; print(json.load(sys.stdin)["engineRevision"])')" \
    && SOURCE_COMMIT="$(cat /workspace/FlClash/.source-revision)" \
    && python3 /workspace/scripts/optimize_web.py build/web --source-commit "${SOURCE_COMMIT}" --engine-revision "${ENGINE_REVISION}"

# ==============================================================================
# Stage 2: Build Concord Rust Desktop Core (native for $TARGETPLATFORM)
# ==============================================================================
FROM ubuntu:24.04 AS concord-builder

ARG CA_BUNDLE=cacert-2026-09-25.pem
ARG CA_BUNDLE_SHA256=a41b5d356aea97a529fe27e0f7316d2f9d946d75927476cf9cf1b90637d00505

ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
    build-essential \
    ca-certificates \
    clang \
    libclang-dev \
    cmake \
    curl \
    git \
    perl \
    pkg-config \
    && rm -rf /var/lib/apt/lists/*

ENV PATH="/root/.cargo/bin:${PATH}"
RUN curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs | sh -s -- -y --default-toolchain none

WORKDIR /workspace/FlClash/concord
COPY FlClash/concord/ ./

RUN curl -fsSL --retry 3 -o assets/ca-certificates.crt "https://curl.se/ca/${CA_BUNDLE}" \
    && echo "${CA_BUNDLE_SHA256}  assets/ca-certificates.crt" | sha256sum -c - \
    && cargo build --release --locked -p concord-desktop \
    && cp target/release/concord /out-concord

# ==============================================================================
# Stage 3: Build Go Web Server with Embedded Flutter Web Assets
# ==============================================================================
FROM --platform=$BUILDPLATFORM golang:1.27.3-bookworm AS server-builder

ARG TARGETOS=linux
ARG TARGETARCH=amd64
ARG GOPROXY="https://goproxy.cn,https://proxy.golang.org,direct"
ENV GOTOOLCHAIN=auto \
    GOPROXY="${GOPROXY}"

WORKDIR /workspace/server
COPY FlClash/pubspec.yaml /workspace/FlClash/pubspec.yaml
COPY WEB_REVISION /workspace/WEB_REVISION
COPY server/ ./
COPY --from=web-builder /workspace/FlClash/build/web/ ./cmd/flclash-web/web_dist/

RUN VER="$(sed -n 's/^version: *\([^+ ]*\).*/\1/p' /workspace/FlClash/pubspec.yaml | head -n 1)" && \
    REV="$(cat /workspace/WEB_REVISION)" && \
    go test ./... && \
    CGO_ENABLED=0 GOOS="${TARGETOS}" GOARCH="${TARGETARCH}" \
    go build -trimpath -ldflags "-w -s -X main.Version=${VER}-web.${REV}" \
    -o /out/FlClash-web ./cmd/flclash-web

# ==============================================================================
# Stage 4: Single-Container Runtime Image (FlClash-web + Concord Core)
# ==============================================================================
FROM ubuntu:24.04

ARG VERSION=dev
ARG VCS_REF=unknown
LABEL org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${VCS_REF}" \
      org.opencontainers.image.source="https://github.com/lifeek23/FlClash-web"

LABEL org.opencontainers.image.title="FlClash-web" \
      org.opencontainers.image.description="FlClash compiled to native Flutter Web with Concord core in a single container"

ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates \
    iproute2 \
    iptables \
    nftables \
    tzdata \
    && rm -rf /var/lib/apt/lists/* \
    && mkdir -p /data /usr/share/flclash

COPY --from=server-builder /out/FlClash-web /usr/local/bin/FlClash-web
COPY --from=concord-builder /out-concord /usr/local/bin/concord

RUN chmod +x /usr/local/bin/FlClash-web /usr/local/bin/concord && \
    ln -sf /usr/local/bin/FlClash-web /usr/local/bin/FlClash

ENV FLCLASH_WEB_LISTEN="0.0.0.0:80" \
    FLCLASH_DATA_DIR="/data" \
    FLCLASH_CONCORD_BIN="/usr/local/bin/concord"

VOLUME ["/data"]

# 80: FlClash-web UI & WebSocket RPC
# 9090: Clash RESTful API (external-controller)
# 7890: Clash Mixed / HTTP / SOCKS Proxy Port
EXPOSE 80 9090 7890

ENTRYPOINT ["/usr/local/bin/FlClash-web"]
