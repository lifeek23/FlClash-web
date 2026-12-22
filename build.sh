#!/usr/bin/env bash
set -euo pipefail

export PATH="${PATH}:/usr/local/go/bin:${HOME}/go/bin:${HOME}/.cargo/bin:${HOME}/lib/flutter/flutter/bin:${HOME}/flutter/bin:/opt/flutter/bin:/usr/local/flutter/bin:${HOME}/fvm/default/bin:${HOME}/.local/bin:/snap/bin"

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
FLCLASH_DIR="${ROOT_DIR}/FlClash"
SERVER_DIR="${ROOT_DIR}/server"
DIST_DIR="${ROOT_DIR}/dist"
SQLITE3_WASM_VERSION="${SQLITE3_WASM_VERSION:-3.7.0}"
SQLITE3_WASM_URL="https://github.com/simolus3/sqlite3.dart/releases/download/sqlite3-${SQLITE3_WASM_VERSION}/sqlite3.wasm"
CA_BUNDLE="${CA_BUNDLE:-cacert-2026-09-25.pem}"
CA_BUNDLE_SHA256="${CA_BUNDLE_SHA256:-a41b5d356aea97a529fe27e0f7316d2f9d946d75927476cf9cf1b90637d00505}"

echo "========================================================"
echo "  Building FlClash-web (Native Flutter Web + Concord)"
echo "========================================================"

# 1. Resolve and checkout target upstream FlClash release tag
FLCLASH_TAG="${FLCLASH_TAG:-v0.9.7}"
if [ -e "${FLCLASH_DIR}/.git" ]; then
  echo "[1/6] Resolving upstream FlClash release tag (FLCLASH_TAG=${FLCLASH_TAG})..."
  if [ "${FLCLASH_TAG}" = "latest" ]; then
    git -C "${FLCLASH_DIR}" fetch --tags origin
    RESOLVED_TAG="$(git -C "${FLCLASH_DIR}" tag -l "v*" --sort="version:refname" | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | tail -n 1)"
    if [ -z "${RESOLVED_TAG}" ]; then
      RESOLVED_TAG="$(git -C "${FLCLASH_DIR}" tag -l "v*" --sort="version:refname" | tail -n 1)"
    fi
  else
    RESOLVED_TAG="${FLCLASH_TAG}"
    if [[ "${RESOLVED_TAG}" =~ ^[0-9] ]]; then
      RESOLVED_TAG="v${RESOLVED_TAG}"
    fi
  fi

  if [ -n "${RESOLVED_TAG}" ]; then
    if ! git -C "${FLCLASH_DIR}" rev-parse --verify "${RESOLVED_TAG}^{commit}" >/dev/null 2>&1; then
      echo "      Fetching tag ${RESOLVED_TAG} from upstream..."
      git -C "${FLCLASH_DIR}" fetch origin "refs/tags/${RESOLVED_TAG}:refs/tags/${RESOLVED_TAG}" 2>/dev/null || \
      git -C "${FLCLASH_DIR}" fetch --depth=1 origin "${RESOLVED_TAG}" 2>/dev/null || true
    fi
    echo "      Targeting FlClash tag: ${RESOLVED_TAG}"
    git -C "${FLCLASH_DIR}" checkout -q "${RESOLVED_TAG}"
    git -C "${FLCLASH_DIR}" -c url.https://github.com/.insteadOf=git@github.com: submodule update --init --recursive
  fi
fi

RAW_VERSION="$(sed -n 's/^version: *\([^+ ]*\).*/\1/p' "${FLCLASH_DIR}/pubspec.yaml" | head -n 1)"
UPSTREAM_VERSION="${RAW_VERSION:?Could not read upstream version}"
VERSION="$(python3 "${ROOT_DIR}/scripts/release_version.py" "${UPSTREAM_VERSION}")"
echo "      FlClash upstream: ${UPSTREAM_VERSION}; web release: ${VERSION}"

mkdir -p "${DIST_DIR}"

# 2. Build Concord Rust desktop binary locally unless prebuilt by CI (SKIP_CONCORD_BUILD=1)
if [ "${SKIP_CONCORD_BUILD:-0}" != "1" ]; then
  echo "[2/6] Building Concord desktop core binary..."
  CA_PATH="${FLCLASH_DIR}/concord/assets/ca-certificates.crt"
  if [ ! -f "${CA_PATH}" ]; then
    curl -fsSL --retry 3 -o "${CA_PATH}" "https://curl.se/ca/${CA_BUNDLE}"
    echo "${CA_BUNDLE_SHA256}  ${CA_PATH}" | sha256sum -c -
  fi
  pushd "${FLCLASH_DIR}/concord" >/dev/null
  cargo build --release --locked -p concord-desktop
  HOST_ARCH="$(go env GOARCH)"
  cp -f "target/release/concord" "${DIST_DIR}/concord-linux-${HOST_ARCH}"
  chmod +x "${DIST_DIR}/concord-linux-${HOST_ARCH}"
  cp -f "target/release/concord" "${DIST_DIR}/concord"
  chmod +x "${DIST_DIR}/concord"
  popd >/dev/null
else
  echo "[2/6] Skipping local Concord build (SKIP_CONCORD_BUILD=1; using prebuilt binaries in dist/)..."
fi

# 3. Ensure sqlite3.wasm for Drift Web SQLite support
mkdir -p "${ROOT_DIR}/overlay/web"
if [ ! -f "${ROOT_DIR}/overlay/web/sqlite3.wasm" ]; then
  echo "[3/6] Downloading sqlite3.wasm (v${SQLITE3_WASM_VERSION})..."
  curl -fsSL "${SQLITE3_WASM_URL}" -o "${ROOT_DIR}/overlay/web/sqlite3.wasm"
fi

# Apply non-destructive Web adaptation patches and ensure revert on exit
cleanup() {
  echo "[cleanup] Reverting build-time Web patches on upstream files..."
  python3 "${ROOT_DIR}/scripts/prepare_web.py" --revert || true
  rm -rf "${SERVER_DIR}/cmd/flclash-web/web_dist"
  mkdir -p "${SERVER_DIR}/cmd/flclash-web/web_dist"
  printf 'placeholder\n' > "${SERVER_DIR}/cmd/flclash-web/web_dist/.gitkeep"
}
trap cleanup EXIT

echo "[4/6] Applying FlClash-web build-time adaptation..."
python3 "${ROOT_DIR}/scripts/prepare_web.py" --apply

echo "[5/6] Running flutter build web --release (version: ${VERSION})..."
pushd "${FLCLASH_DIR}" >/dev/null
flutter pub get
flutter build web --release --no-tree-shake-icons --web-content-hash --no-web-resources-cdn --dart-define=APP_ENV=stable --build-name="${UPSTREAM_VERSION}"
popd >/dev/null

# Freeze public asset metadata and compression into the same bundle used by both builds.
ENGINE_REVISION="$(flutter --version --machine | python3 -c 'import json,sys; print(json.load(sys.stdin)["engineRevision"])')"
SOURCE_COMMIT="$(git -C "${FLCLASH_DIR}" rev-parse HEAD)"
python3 "${ROOT_DIR}/scripts/optimize_web.py" "${FLCLASH_DIR}/build/web" \
  --source-commit "${SOURCE_COMMIT}" --engine-revision "${ENGINE_REVISION}"

# Copy compiled Flutter Web output into Go embed directory
WEB_DIST_DIR="${SERVER_DIR}/cmd/flclash-web/web_dist"
rm -rf "${WEB_DIST_DIR}"
mkdir -p "${WEB_DIST_DIR}"
cp -r "${FLCLASH_DIR}/build/web/." "${WEB_DIST_DIR}/"

echo "[6/6] Compiling standalone FlClash-web server binary..."
TARGET_OS="${GOOS:-linux}"
BUILD_ARCHS="${BUILD_ARCHS:-${GOARCH:-$(go env GOARCH)}}"

pushd "${SERVER_DIR}" >/dev/null
go test ./...
for ARCH in ${BUILD_ARCHS}; do
  echo "      Compiling FlClash-web server for ${TARGET_OS}/${ARCH}..."
  OUTPUT_BIN="${DIST_DIR}/FlClash-web-${TARGET_OS}-${ARCH}"
  VERSIONED_BIN="${DIST_DIR}/FlClash-web-${VERSION}-${TARGET_OS}-${ARCH}"

  CGO_ENABLED=0 GOOS="${TARGET_OS}" GOARCH="${ARCH}" \
    go build -trimpath -ldflags "-w -s -X main.Version=${VERSION}" \
    -o "${OUTPUT_BIN}" ./cmd/flclash-web

  cp -f "${OUTPUT_BIN}" "${VERSIONED_BIN}"
  chmod +x "${OUTPUT_BIN}" "${VERSIONED_BIN}"

  # Package tar.gz release bundle (FlClash-web + concord binary if available)
  BUNDLE_DIR="$(mktemp -d)"
  cp -f "${OUTPUT_BIN}" "${BUNDLE_DIR}/FlClash-web"
  chmod +x "${BUNDLE_DIR}/FlClash-web"
  if [ -f "${DIST_DIR}/concord-${TARGET_OS}-${ARCH}" ]; then
    cp -f "${DIST_DIR}/concord-${TARGET_OS}-${ARCH}" "${BUNDLE_DIR}/concord"
    chmod +x "${BUNDLE_DIR}/concord"
  fi
  tar -czf "${DIST_DIR}/FlClash-web-${VERSION}-${TARGET_OS}-${ARCH}.tar.gz" -C "${BUNDLE_DIR}" .
  rm -rf "${BUNDLE_DIR}"
done
popd >/dev/null

# Default executable for local host architecture
HOST_ARCH="$(go env GOARCH)"
if [ -f "${DIST_DIR}/FlClash-web-${TARGET_OS}-${HOST_ARCH}" ]; then
  cp -f "${DIST_DIR}/FlClash-web-${TARGET_OS}-${HOST_ARCH}" "${DIST_DIR}/FlClash-web"
  chmod +x "${DIST_DIR}/FlClash-web"
fi

printf '%s\n' "${VERSION}" > "${DIST_DIR}/VERSION"

# Generate SHA256 checksums
pushd "${DIST_DIR}" >/dev/null
sha256sum FlClash-web-${VERSION}-${TARGET_OS}-* > "FlClash-web-${VERSION}-checksums.txt" 2>/dev/null || true
popd >/dev/null

echo "========================================================"
echo "  Build complete!"
echo "  Standalone binary: ${DIST_DIR}/FlClash-web"
echo "  Concord core:      ${DIST_DIR}/concord"
echo "  Run locally:       ${DIST_DIR}/FlClash-web --listen 0.0.0.0:80"
echo "========================================================"
