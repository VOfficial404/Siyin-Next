#!/usr/bin/env bash
# Siyin-Next macOS / Linux Runtime & Model Setup Helper
# Usage:
#   ./scripts/setup-unix.sh [--app-root DIR] [--mirror https://ghfast.top/] [--proxy http://127.0.0.1:7890] [--download-models]
#
# By default, checks local prerequisites and prints platform-specific build/run instructions.
# Pass --download-models to download, SHA-256 verify, and extract upstream `models/` weights.

set -euo pipefail

UPSTREAM_RELEASE_API="https://api.github.com/repos/Arutoria2024/Siyin/releases/latest"
GSV_CPP_REPO="https://github.com/KakaruHayate/gsv.cpp"
GSV_CPP_TAG="v0.1.2"

OS_NAME="$(uname -s)"
ARCH_NAME="$(uname -m)"

default_app_root() {
  if [[ -n "${SIYIN_APP_ROOT:-}" ]]; then
    printf '%s\n' "$SIYIN_APP_ROOT"
  elif [[ "$OS_NAME" == "Darwin" ]]; then
    printf '%s/Library/Application Support/Siyin-Next\n' "$HOME"
  else
    printf '%s/.local/share/siyin-next\n' "$HOME"
  fi
}

APP_ROOT="$(default_app_root)"
MIRROR_PREFIX=""
PROXY_URL=""
DO_DOWNLOAD=0

usage() {
  cat <<EOF
Siyin-Next macOS / Linux Setup Helper

Usage:
  $0 [options]

Options:
  --app-root DIR       Target data/runtime directory (default: $APP_ROOT)
  --mirror PREFIX      Optional GitHub mirror prefix (e.g. https://ghfast.top/)
  --proxy URL          Optional HTTP/HTTPS/SOCKS5 proxy (e.g. http://127.0.0.1:7890)
  --download-models    Download, SHA-256 verify, and extract upstream models/ into <app-root>/models
  -h, --help           Show this help message
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --app-root)
      APP_ROOT="${2:-}"
      shift 2
      ;;
    --mirror)
      MIRROR_PREFIX="${2:-}"
      shift 2
      ;;
    --proxy)
      PROXY_URL="${2:-}"
      shift 2
      ;;
    --download-models)
      DO_DOWNLOAD=1
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "Unknown option: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

if [[ -n "$MIRROR_PREFIX" ]]; then
  if [[ ! "$MIRROR_PREFIX" =~ ^https?://[^[:space:]?#]+$ ]]; then
    echo "Error: invalid --mirror prefix: $MIRROR_PREFIX (expected http(s)://host/...)" >&2
    exit 2
  fi
  MIRROR_PREFIX="${MIRROR_PREFIX%/}/"
fi

CURL_ARGS=(--fail --location --retry 3 --retry-delay 2)
if [[ -n "$PROXY_URL" ]]; then
  CURL_ARGS+=(--proxy "$PROXY_URL")
fi

rewrite_url() {
  local u="$1"
  if [[ -n "$MIRROR_PREFIX" && "$u" != "$MIRROR_PREFIX"* ]]; then
    printf '%s%s\n' "$MIRROR_PREFIX" "$u"
  else
    printf '%s\n' "$u"
  fi
}

sha256_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print tolower($1)}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print tolower($1)}'
  else
    python3 -c 'import hashlib,sys; h=hashlib.sha256(); f=open(sys.argv[1],"rb")
for c in iter(lambda:f.read(1048576),b""): h.update(c)
print(h.hexdigest())' "$1"
  fi
}

check_cmd() {
  local name="$1"
  local hint="$2"
  if command -v "$name" >/dev/null 2>&1; then
    printf '  [OK]   %-10s (%s)\n' "$name" "$(command -v "$name")"
  else
    printf '  [MISS] %-10s -> %s\n' "$name" "$hint"
  fi
}

echo "============================================================"
echo " Siyin-Next Unix Setup ($OS_NAME / $ARCH_NAME)"
echo " AppRoot: $APP_ROOT"
echo "============================================================"
echo ""
echo "1) Checking prerequisites:"
check_cmd curl    "install curl"
check_cmd python3 "install Python 3.10+"
check_cmd ffmpeg  "brew install ffmpeg (macOS) / sudo apt install ffmpeg (Debian/Ubuntu)"
check_cmd cmake   "required only when compiling gsv_server locally"
check_cmd unzip   "required for extracting downloaded models"
echo ""

download_models() {
  if ! command -v curl >/dev/null 2>&1 || ! command -v python3 >/dev/null 2>&1; then
    echo "Error: curl and python3 are required for --download-models." >&2
    exit 1
  fi

  echo "2) Querying upstream release metadata ($UPSTREAM_RELEASE_API)..."
  local rel_json
  rel_json="$(curl -sS "${CURL_ARGS[@]}" \
    -H "Accept: application/vnd.github+json" \
    -H "User-Agent: Siyin-Next/2.0" \
    "$UPSTREAM_RELEASE_API")"

  local parsed
  parsed="$(python3 -c '
import json, sys
rel = json.loads(sys.stdin.read())
tag = rel.get("tag_name", "latest")
parts = []
sha_url = ""
for a in rel.get("assets", []):
    name = a.get("name", "")
    low = name.lower()
    if "portable" in low and (low.endswith(".zip") or ".zip." in low):
        parts.append((name, a.get("browser_download_url", "")))
    elif low == "sha256sums-portable.txt":
        sha_url = a.get("browser_download_url", "")
parts.sort(key=lambda x: x[0])
print("TAG\t" + tag)
if sha_url:
    print("SHA\t" + sha_url)
for name, url in parts:
    print("PART\t" + name + "\t" + url)
' <<<"$rel_json")"

  local tag="" sha_url=""
  local -a part_names=() part_urls=()
  while IFS=$'\t' read -r kind col1 col2; do
    case "$kind" in
      TAG) tag="$col1" ;;
      SHA) sha_url="$col1" ;;
      PART)
        part_names+=("$col1")
        part_urls+=("$col2")
        ;;
    esac
  done <<<"$parsed"

  if [[ ${#part_names[@]} -eq 0 ]]; then
    echo "Error: no portable zip assets found in release $tag." >&2
    exit 1
  fi

  local cache_dir="$APP_ROOT/.download-cache/$tag"
  mkdir -p "$cache_dir" "$APP_ROOT"

  local sha_file="$cache_dir/SHA256SUMS-portable.txt"
  if [[ -n "$sha_url" ]]; then
    echo "   Downloading SHA256 manifest..."
    curl -sS "${CURL_ARGS[@]}" "$(rewrite_url "$sha_url")" -o "$sha_file" || true
  fi

  local -a part_files=()
  for i in "${!part_names[@]}"; do
    local pname="${part_names[$i]}"
    local purl
    purl="$(rewrite_url "${part_urls[$i]}")"
    local dst="$cache_dir/$pname"
    part_files+=("$dst")
    echo "   Downloading $pname (resumable)..."
    curl "${CURL_ARGS[@]}" -C - --progress-bar "$purl" -o "$dst"
  done

  if [[ -s "$sha_file" ]]; then
    echo "   Verifying SHA-256 checksums..."
    for i in "${!part_names[@]}"; do
      local pname="${part_names[$i]}"
      local expected
      expected="$(awk -v n="$pname" '$2==n {print tolower($1)}' "$sha_file" | head -n1)"
      if [[ -n "$expected" ]]; then
        local actual
        actual="$(sha256_file "${part_files[$i]}")"
        if [[ "$actual" != "$expected" ]]; then
          rm -f "${part_files[$i]}"
          echo "Error: SHA-256 mismatch for $pname (expected $expected, got $actual). Corrupt file removed; re-run to resume." >&2
          exit 1
        fi
        echo "   [OK] $pname"
      fi
    done
  fi

  local zip_path="${part_files[0]}"
  if [[ ${#part_files[@]} -gt 1 ]]; then
    echo "   Combining ${#part_files[@]} split archive parts..."
    zip_path="$cache_dir/combined.zip"
    cat "${part_files[@]}" >"$zip_path"
  fi

  echo "   Extracting models/ into $APP_ROOT/models ..."
  python3 - "$zip_path" "$APP_ROOT" <<'PY'
import os, sys, zipfile
zip_path, app_root = sys.argv[1], os.path.abspath(sys.argv[2])
count = 0
with zipfile.ZipFile(zip_path, "r") as zf:
    for info in zf.infolist():
        norm = info.filename.replace("\\", "/")
        idx = norm.find("/app/")
        if idx >= 0:
            rel = norm[idx + len("/app/"):]
        elif norm.startswith("app/"):
            rel = norm[len("app/"):]
        else:
            continue
        if not rel.startswith("models/"):
            continue
        target = os.path.abspath(os.path.join(app_root, rel))
        if not (target == app_root or target.startswith(app_root + os.sep)):
            continue
        if info.is_dir():
            os.makedirs(target, exist_ok=True)
            continue
        os.makedirs(os.path.dirname(target), exist_ok=True)
        with zf.open(info, "r") as src, open(target, "wb") as dst:
            while True:
                buf = src.read(1024 * 1024)
                if not buf:
                    break
                dst.write(buf)
        count += 1
print(f"   Extracted {count} model files to {os.path.join(app_root, 'models')}")
PY

  rm -rf "$cache_dir"
  echo "   Done! Models installed under $APP_ROOT/models"
  echo ""
}

if [[ "$DO_DOWNLOAD" -eq 1 ]]; then
  download_models
fi

cat <<EOF
============================================================
 Next Steps for $OS_NAME ($ARCH_NAME)
============================================================

A) Models (GGUF + "si" voice + frontend assets):
   - Auto-download into $APP_ROOT/models:
       $0 --download-models --app-root "$APP_ROOT"
     (In mainland China, add --mirror https://ghfast.top/ or --proxy http://127.0.0.1:7890)
   - Or copy an existing Siyin 'models/' folder directly to:
       $APP_ROOT/models

B) Build native gsv_server ($GSV_CPP_REPO @ $GSV_CPP_TAG):
EOF

if [[ "$OS_NAME" == "Darwin" ]]; then
  cat <<EOF
   macOS (Metal GPU):
     git clone --branch $GSV_CPP_TAG --depth 1 $GSV_CPP_REPO /tmp/gsv.cpp
     cmake -S /tmp/gsv.cpp -B /tmp/gsv.cpp/build -DCMAKE_BUILD_TYPE=Release -DGGML_METAL=ON
     cmake --build /tmp/gsv.cpp/build --target gsv_server -j
     mkdir -p "$APP_ROOT/engine"
     cp /tmp/gsv.cpp/build/bin/gsv_server "$APP_ROOT/engine/"
     cp /tmp/gsv.cpp/build/bin/*.dylib "$APP_ROOT/engine/" 2>/dev/null || true
EOF
else
  cat <<EOF
   Linux (Vulkan GPU; drop -DGGML_VULKAN=ON for CPU-only):
     git clone --branch $GSV_CPP_TAG --depth 1 $GSV_CPP_REPO /tmp/gsv.cpp
     cmake -S /tmp/gsv.cpp -B /tmp/gsv.cpp/build -DCMAKE_BUILD_TYPE=Release -DGGML_VULKAN=ON
     cmake --build /tmp/gsv.cpp/build --target gsv_server -j
     mkdir -p "$APP_ROOT/engine"
     cp /tmp/gsv.cpp/build/bin/gsv_server "$APP_ROOT/engine/"
     cp /tmp/gsv.cpp/build/bin/*.so* "$APP_ROOT/engine/" 2>/dev/null || true
EOF
fi

cat <<EOF

C) Python text sidecar dependencies (no PyTorch required):
   python3 -m venv "$APP_ROOT/venv"
   "$APP_ROOT/venv/bin/pip" install -U pip numpy onnxruntime pypinyin jieba cn2an g2p-en transformers tokenizers fast-langdetect pyopenjtalk-prebuilt
   mkdir -p "$APP_ROOT/python"
   ln -sf "$APP_ROOT/venv/bin/python3" "$APP_ROOT/python/python3"

D) Verify & Run:
   siyin doctor --app-root "$APP_ROOT"
   siyin serve --app-root "$APP_ROOT" --autostart
   # Tip: On headless Linux servers, add --lan to expose authenticated LAN access (port 9890).
   # Or skip local engine setup entirely and connect siyin-app to a Windows GPU host over LAN!
EOF
