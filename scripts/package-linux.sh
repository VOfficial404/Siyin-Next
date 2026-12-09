#!/usr/bin/env bash
set -euo pipefail

# Packages Linux Installer (.deb with desktop entry + icon + sidecar),
# Portable (.tar.gz with portable.flag), and standalone CLI binary for amd64 or arm64.

ARCH="${1:-amd64}"
VERSION="${2:-v0.1.1}"
COMMIT="${3:-$(git rev-parse --short HEAD 2>/dev/null || echo dev)}"
BUILD_TIME="${4:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}"
OUT_DIR="${5:-dist}"

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$REPO_ROOT"
mkdir -p "$OUT_DIR"

DEB_VERSION="${VERSION#v}"
DEB_VERSION="${DEB_VERSION#V}"
# Debian package versions must start with a digit
if [[ ! "$DEB_VERSION" =~ ^[0-9] ]]; then
  DEB_VERSION="0.0.0~${DEB_VERSION//[^a-zA-Z0-9.+~-]/}"
fi

PKG_MOD="github.com/VOfficial404/Siyin-Next/internal/version"
LDFLAGS="-s -w -X ${PKG_MOD}.Version=${VERSION} -X ${PKG_MOD}.Commit=${COMMIT} -X ${PKG_MOD}.BuildTime=${BUILD_TIME}"

STAGE="$(mktemp -d "/tmp/siyin-linux-${ARCH}.XXXXXX")"
trap 'rm -rf "$STAGE"' EXIT

echo "[1/4] Building Linux binaries (linux/${ARCH}, ${VERSION})..."
CGO_ENABLED=0 GOOS=linux GOARCH="${ARCH}" go build -trimpath -ldflags="${LDFLAGS}" -o "${STAGE}/siyin-app" ./cmd/siyin-app
CGO_ENABLED=0 GOOS=linux GOARCH="${ARCH}" go build -trimpath -ldflags="${LDFLAGS}" -o "${STAGE}/siyin" ./cmd/siyin
chmod +x "${STAGE}/siyin-app" "${STAGE}/siyin"

# Standalone CLI artifact
cp "${STAGE}/siyin" "${OUT_DIR}/siyin-linux-${ARCH}"

copy_clean_sidecar() {
  local dst="$1"
  mkdir -p "$dst"
  if command -v rsync >/dev/null 2>&1; then
    rsync -a --exclude='__pycache__' --exclude='*.pyc' --exclude='*.pyo' --exclude='.venv' "sidecar/" "${dst}/"
  else
    cp -a sidecar/. "${dst}/"
    find "$dst" -type d -name "__pycache__" -exec rm -rf {} + 2>/dev/null || true
    find "$dst" -type f \( -name "*.pyc" -o -name "*.pyo" \) -delete 2>/dev/null || true
  fi
}

echo "[2/4] Building Linux .deb package..."
DEB_ROOT="${STAGE}/deb-pkg"
mkdir -p \
  "${DEB_ROOT}/DEBIAN" \
  "${DEB_ROOT}/usr/bin" \
  "${DEB_ROOT}/usr/share/siyin-next/sidecar" \
  "${DEB_ROOT}/usr/share/doc/siyin-next" \
  "${DEB_ROOT}/usr/share/icons/hicolor/256x256/apps" \
  "${DEB_ROOT}/usr/share/applications"

install -m 0755 "${STAGE}/siyin-app" "${DEB_ROOT}/usr/bin/siyin-app"
install -m 0755 "${STAGE}/siyin" "${DEB_ROOT}/usr/bin/siyin"
install -m 0644 "internal/uiapp/embed/logo.png" "${DEB_ROOT}/usr/share/icons/hicolor/256x256/apps/siyin-next.png"
install -m 0644 LICENSE DISCLAIMER.md THIRD-PARTY-NOTICES.md "${DEB_ROOT}/usr/share/doc/siyin-next/"
copy_clean_sidecar "${DEB_ROOT}/usr/share/siyin-next/sidecar"

cat > "${DEB_ROOT}/usr/share/applications/siyin-next.desktop" <<'EOF'
[Desktop Entry]
Type=Application
Name=Siyin-Next
Name[zh_CN]=祀音 · Siyin-Next
Comment=Local TTS Workbench & Multi-Protocol Bot/MCP Voice Gateway
Comment[zh_CN]=本地语音工作台与多协议 Bot/MCP 语音网关
Exec=/usr/bin/siyin-app
Icon=siyin-next
Terminal=false
Categories=AudioVideo;Audio;Utility;
StartupWMClass=Siyin-Next
EOF
chmod 0644 "${DEB_ROOT}/usr/share/applications/siyin-next.desktop"

cat > "${DEB_ROOT}/DEBIAN/control" <<EOF
Package: siyin-next
Version: ${DEB_VERSION}
Section: sound
Priority: optional
Architecture: ${ARCH}
Maintainer: VOfficial404 <V_UwU@Outlook.com>
Homepage: https://github.com/VOfficial404/Siyin-Next
Recommends: ffmpeg, python3
Description: Siyin-Next local TTS workbench, CLI, and multi-protocol Bot/MCP voice gateway
 Unofficial community derivative of Arutoria2024/Siyin providing a Pure Go MyGo native
 desktop UI, embedded zero-CDN Server Web Control Panel (/web/), unified CLI, and
 OpenAI/GPT-SoVITS/MCP TTS gateway. User data is stored in ~/.local/share/siyin-next.
EOF

DEB_OUT="${OUT_DIR}/Siyin-Next-linux-${ARCH}.deb"
dpkg-deb --build --root-owner-group "$DEB_ROOT" "$DEB_OUT"
ls -lh "$DEB_OUT"

echo "[3/4] Building Linux Portable tar.gz..."
PORT_DIR="${STAGE}/Siyin-Next-Portable"
mkdir -p "$PORT_DIR"
install -m 0755 "${STAGE}/siyin-app" "${PORT_DIR}/siyin-app"
install -m 0755 "${STAGE}/siyin" "${PORT_DIR}/siyin"
install -m 0644 LICENSE DISCLAIMER.md THIRD-PARTY-NOTICES.md "${PORT_DIR}/"
copy_clean_sidecar "${PORT_DIR}/sidecar"
printf 'portable=1\n' > "${PORT_DIR}/portable.flag"
cat > "${PORT_DIR}/README-PORTABLE.txt" <<EOF
Siyin-Next Portable for Linux (${VERSION}, ${ARCH})
==================================================
- Run ./siyin-app to launch the desktop GUI, or ./siyin --help for the CLI / headless server.
- Because portable.flag sits next to the binary, all settings, database, voice models,
  and generated audio are stored inside ./data (nothing is written to ~/.local/share/siyin-next).
EOF

PORT_OUT="${OUT_DIR}/Siyin-Next-Portable-linux-${ARCH}.tar.gz"
tar -C "$STAGE" -czf "$PORT_OUT" "Siyin-Next-Portable"
ls -lh "$PORT_OUT"

echo "[4/4] Done packaging Linux (${ARCH})."
