#!/usr/bin/env bash
set -euo pipefail

# Packages macOS Installer (.dmg containing signed-ready Siyin-Next.app + /Applications link),
# Portable (.tar.gz with portable.flag), and standalone CLI binary for arm64 or amd64.

ARCH="${1:-arm64}"
VERSION="${2:-v0.1.1}"
COMMIT="${3:-$(git rev-parse --short HEAD 2>/dev/null || echo dev)}"
BUILD_TIME="${4:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}"
OUT_DIR="${5:-dist}"

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$REPO_ROOT"
mkdir -p "$OUT_DIR"

CLEAN_VERSION="${VERSION#v}"
CLEAN_VERSION="${CLEAN_VERSION#V}"
# CFBundleShortVersionString should be dotted numeric (strip pre-release suffix if present)
BUNDLE_VERSION="${CLEAN_VERSION%%-*}"
if [[ ! "$BUNDLE_VERSION" =~ ^[0-9]+(\.[0-9]+){0,2}$ ]]; then
  BUNDLE_VERSION="0.1.1"
fi

PKG_MOD="github.com/VOfficial404/Siyin-Next/internal/version"
LDFLAGS="-s -w -X ${PKG_MOD}.Version=${VERSION} -X ${PKG_MOD}.Commit=${COMMIT} -X ${PKG_MOD}.BuildTime=${BUILD_TIME}"

STAGE="$(mktemp -d "${TMPDIR:-/tmp}/siyin-macos-${ARCH}.XXXXXX")"
trap 'rm -rf "$STAGE"' EXIT

echo "[1/5] Building macOS binaries (darwin/${ARCH}, ${VERSION})..."
CGO_ENABLED=0 GOOS=darwin GOARCH="${ARCH}" go build -trimpath -ldflags="${LDFLAGS}" -o "${STAGE}/siyin-app" ./cmd/siyin-app
CGO_ENABLED=0 GOOS=darwin GOARCH="${ARCH}" go build -trimpath -ldflags="${LDFLAGS}" -o "${STAGE}/siyin" ./cmd/siyin
chmod +x "${STAGE}/siyin-app" "${STAGE}/siyin"

# Standalone CLI artifact
cp "${STAGE}/siyin" "${OUT_DIR}/siyin-darwin-${ARCH}"

echo "[2/5] Generating macOS AppIcon.icns from assets/logo.png..."
ICONSET="${STAGE}/AppIcon.iconset"
mkdir -p "$ICONSET"
for sz in 16 32 128 256 512; do
  sips -z "$sz" "$sz" "assets/logo.png" --out "${ICONSET}/icon_${sz}x${sz}.png" >/dev/null
  sz2=$((sz * 2))
  sips -z "$sz2" "$sz2" "assets/logo.png" --out "${ICONSET}/icon_${sz}x${sz}@2x.png" >/dev/null
done
iconutil -c icns "$ICONSET" -o "${STAGE}/AppIcon.icns"

copy_clean_sidecar() {
  local dst="$1"
  mkdir -p "$dst"
  rsync -a --exclude='__pycache__' --exclude='*.pyc' --exclude='*.pyo' --exclude='.venv' "sidecar/" "${dst}/"
}

echo "[3/5] Assembling Siyin-Next.app bundle..."
DMG_SRC="${STAGE}/dmg-root"
APP_BUNDLE="${DMG_SRC}/Siyin-Next.app"
mkdir -p "${APP_BUNDLE}/Contents/MacOS" "${APP_BUNDLE}/Contents/Resources"

cp "${STAGE}/siyin-app" "${APP_BUNDLE}/Contents/MacOS/siyin-app"
cp "${STAGE}/siyin" "${APP_BUNDLE}/Contents/MacOS/siyin"
cp "${STAGE}/AppIcon.icns" "${APP_BUNDLE}/Contents/Resources/AppIcon.icns"
cp LICENSE DISCLAIMER.md THIRD-PARTY-NOTICES.md "${APP_BUNDLE}/Contents/Resources/"
copy_clean_sidecar "${APP_BUNDLE}/Contents/Resources/sidecar"

cat > "${APP_BUNDLE}/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleDevelopmentRegion</key>
  <string>zh_CN</string>
  <key>CFBundleDisplayName</key>
  <string>祀音 · Siyin-Next</string>
  <key>CFBundleExecutable</key>
  <string>siyin-app</string>
  <key>CFBundleIconFile</key>
  <string>AppIcon</string>
  <key>CFBundleIdentifier</key>
  <string>io.github.vofficial404.siyin-next</string>
  <key>CFBundleInfoDictionaryVersion</key>
  <string>6.0</string>
  <key>CFBundleName</key>
  <string>Siyin-Next</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>CFBundleShortVersionString</key>
  <string>${BUNDLE_VERSION}</string>
  <key>CFBundleVersion</key>
  <string>${BUNDLE_VERSION}</string>
  <key>LSMinimumSystemVersion</key>
  <string>13.0</string>
  <key>NSHighResolutionCapable</key>
  <true/>
</dict>
</plist>
EOF

# Ad-hoc sign so Apple Silicon Gatekeeper allows local launch cleanly
codesign --force --deep --sign - "${APP_BUNDLE}" >/dev/null 2>&1 || true

ln -s /Applications "${DMG_SRC}/Applications"

echo "[4/5] Building macOS DMG installer..."
DMG_OUT="${OUT_DIR}/Siyin-Next-darwin-${ARCH}.dmg"
rm -f "$DMG_OUT"
for attempt in 1 2 3; do
  if hdiutil create \
    -volname "Siyin-Next ${VERSION}" \
    -srcfolder "$DMG_SRC" \
    -ov \
    -format UDZO \
    "$DMG_OUT" >/dev/null; then
    break
  fi
  if [ "$attempt" -eq 3 ]; then
    echo "hdiutil create failed after 3 attempts" >&2
    exit 1
  fi
  sleep 3
done
ls -lh "$DMG_OUT"

echo "[5/5] Building macOS Portable tar.gz..."
PORT_DIR="${STAGE}/Siyin-Next-Portable"
mkdir -p "$PORT_DIR"
cp "${STAGE}/siyin-app" "${STAGE}/siyin" "$PORT_DIR/"
cp LICENSE DISCLAIMER.md THIRD-PARTY-NOTICES.md "$PORT_DIR/"
copy_clean_sidecar "${PORT_DIR}/sidecar"
printf 'portable=1\n' > "${PORT_DIR}/portable.flag"
cat > "${PORT_DIR}/README-PORTABLE.txt" <<EOF
Siyin-Next Portable for macOS (${VERSION}, ${ARCH})
==================================================
- Run ./siyin-app to launch the desktop GUI, or ./siyin --help for the CLI.
- Because portable.flag sits next to the binary, all settings, database, voice models,
  and generated audio are kept inside ./data (nothing is written to ~/Library/Application Support).
- If macOS Gatekeeper warns on first run: xattr -dr com.apple.quarantine .
EOF

PORT_OUT="${OUT_DIR}/Siyin-Next-Portable-darwin-${ARCH}.tar.gz"
tar -C "$STAGE" -czf "$PORT_OUT" "Siyin-Next-Portable"
ls -lh "$PORT_OUT"
