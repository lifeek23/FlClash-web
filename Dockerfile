# syntax=docker/dockerfile:1.7

# ==============================================================================
# Stage 1: Build Native Flutter Web UI (runs natively on $BUILDPLATFORM)
# ==============================================================================
FROM --platform=$BUILDPLATFORM debian:bookworm-slim AS web-builder

ARG FLUTTER_VERSION=3.50.1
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

# Install Flutter SDK
ENV FLUTTER_HOME=/opt/flutter
ENV PATH="${FLUTTER_HOME}/bin:${PATH}"
RUN git clone --depth 1 --branch "${FLUTTER_VERSION}" https://github.com/flutter/flutter.git "${FLUTTER_HOME}" \
    && flutter config --no-analytics --enable-web

WORKDIR /workspace
COPY scripts/ ./scripts/
COPY WEB_REVISION ./WEB_REVISION
COPY overlay/ ./overlay/
COPY FlClash/ ./FlClash/
RUN printf '%s\n' "${FLCLASH_SOURCE_COMMIT}" > /workspace/FlClash/.source-revision

# Apply non-destructive Web adaptation & compile native Flutter Web bundle
RUN python3 /workspace/scripts/prepare_web.py --apply \
    && cd /workspace/FlClash \
    && VER="$(sed -n 's/^version: *\([^+ ]*\).*/\1/p' pubspec.yaml | head -n 1)" \
    && flutter pub get \
    && flutter build web --release --no-tree-shake-icons --web-content-hash --no-web-resources-cdn --dart-define=APP_ENV=stable --build-name="${VER}" \
    && ENGINE_REVISION="$(flutter --version --machine | python3 -c 'import json,sys; print(json.load(sys.stdin)["engineRevision"])')" \
    && SOURCE_COMMIT="$(cat /workspace/FlClash/.source-revision)" \
    && python3 /workspace/scripts/optimize_web.py build/web --source-commit "${SOURCE_COMMIT}" --engine-revision "${ENGINE_REVISION}"

# ==============================================================================
# Stage 2: Build Go Core + Embedded Web Server Static Binary
# ==============================================================================
FROM --platform=$BUILDPLATFORM golang:1.27.3-bookworm AS core-builder

ARG TARGETOS=linux
ARG TARGETARCH=amd64
ARG GOPROXY="https://goproxy.cn,https://proxy.golang.org,direct"
ENV GOTOOLCHAIN=auto \
    GOPROXY="${GOPROXY}"

WORKDIR /workspace/FlClash/core
COPY FlClash/build_config.yaml /workspace/FlClash/build_config.yaml
COPY FlClash/pubspec.yaml /workspace/FlClash/pubspec.yaml
COPY --from=web-builder /workspace/FlClash/core/ ./
COPY WEB_REVISION /workspace/WEB_REVISION
COPY --from=web-builder /workspace/FlClash/build/web/ ./cmd/flclash-web/web_dist/

RUN TAGS="$(sed -n 's/^tags: *//p' /workspace/FlClash/build_config.yaml || echo 'with_gvisor')" && \
    VER="$(sed -n 's/^version: *\([^+ ]*\).*/\1/p' /workspace/FlClash/pubspec.yaml | head -n 1)" && \
    REV="$(cat /workspace/WEB_REVISION)" && \
    go test -tags "${TAGS}" -skip '^TestUpdateConfigServesTheControllerBehindTheSecretItWasGiven$' ./... && \
    go test -count=1 -tags "${TAGS}" -run '^TestUpdateConfigServesTheControllerBehindTheSecretItWasGiven$' . && \
    CGO_ENABLED=0 GOOS="${TARGETOS}" GOARCH="${TARGETARCH}" \
    go build -trimpath -tags "${TAGS}" -ldflags "-w -s -X main.Version=${VER}-web.${REV}" \
    -o /out/FlClash-web ./cmd/flclash-web

# ==============================================================================
# Stage 3: Single-Container Runtime Image (FlClash-web)
# ==============================================================================
FROM alpine:3.20

ARG VERSION=dev
ARG VCS_REF=unknown
LABEL org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${VCS_REF}" \
      org.opencontainers.image.source="https://github.com/lifeek23/FlClash-web"

LABEL org.opencontainers.image.title="FlClash-web" \
      org.opencontainers.image.description="FlClash compiled to native Flutter Web with embedded Clash.Meta (Mihomo) core in a single binary/container"

RUN apk add --no-cache \
    ca-certificates \
    iproute2 \
    iptables \
    nftables \
    tzdata \
    && mkdir -p /data /usr/share/flclash

COPY --from=core-builder /out/FlClash-web /usr/local/bin/FlClash-web

RUN chmod +x /usr/local/bin/FlClash-web && \
    ln -sf /usr/local/bin/FlClash-web /usr/local/bin/FlClash

ENV FLCLASH_WEB_LISTEN="0.0.0.0:80" \
    FLCLASH_DATA_DIR="/data"

VOLUME ["/data"]

# 80: FlClash-web UI & WebSocket RPC
# 9090: Clash RESTful API (external-controller)
# 7890: Clash Mixed / HTTP / SOCKS Proxy Port
EXPOSE 80 9090 7890

ENTRYPOINT ["/usr/local/bin/FlClash-web"]
CMD ["--listen", "0.0.0.0:80", "--data-dir", "/data"]

