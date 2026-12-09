#!/usr/bin/env bash
# Siyin-Next On-Demand Cloud GPU 1-Click Deploy Script
# Works on Google Colab, Kaggle, AutoDL, RunPod, Vast.ai, and any NVIDIA CUDA Linux host.
#
# Usage:
#   bash scripts/deploy-colab-gpu.sh [options]
#
# Example (Google Colab / Kaggle with Cloudflare HTTPS tunnel):
#   bash scripts/deploy-colab-gpu.sh
#
# Example (AutoDL / China mirror, direct port without Cloudflare tunnel):
#   bash scripts/deploy-colab-gpu.sh --mirror https://ghfast.top/ --pip-index https://pypi.tuna.tsinghua.edu.cn/simple --no-tunnel --host 0.0.0.0

set -euo pipefail

SIYIN_NEXT_REPO="VOfficial404/Siyin-Next"
SIYIN_NEXT_GIT="https://github.com/${SIYIN_NEXT_REPO}.git"
SIYIN_NEXT_RELEASE_API="https://api.github.com/repos/${SIYIN_NEXT_REPO}/releases/latest"
UPSTREAM_MODEL_TAG="v1.1.0"
UPSTREAM_MODEL_API_TAG="https://api.github.com/repos/Arutoria2024/Siyin/releases/tags/${UPSTREAM_MODEL_TAG}"
UPSTREAM_MODEL_API_LATEST="https://api.github.com/repos/Arutoria2024/Siyin/releases/latest"
GSV_CPP_REPO="https://github.com/KakaruHayate/gsv.cpp.git"
GSV_CPP_TAG="v0.1.2"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT=""
if [[ -f "${SCRIPT_DIR}/../go.mod" && -f "${SCRIPT_DIR}/../sidecar/text_sidecar.py" ]]; then
  REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
fi

detect_platform() {
  if [[ -n "${COLAB_RELEASE_TAG:-}" || -d /content ]]; then
    echo "colab"
  elif [[ -n "${KAGGLE_KERNEL_RUN_TYPE:-}" || -d /kaggle/working ]]; then
    echo "kaggle"
  elif [[ -d /root/autodl-tmp ]]; then
    echo "autodl"
  elif [[ -n "${RUNPOD_POD_ID:-}" ]]; then
    echo "runpod"
  elif [[ -n "${VAST_CONTAINERLABEL:-}" || -f /etc/vast_env ]]; then
    echo "vast"
  else
    echo "linux-gpu"
  fi
}

PLATFORM="$(detect_platform)"

default_gpu_dir() {
  if [[ -n "${SIYIN_APP_ROOT:-}" ]]; then
    printf '%s\n' "$SIYIN_APP_ROOT"
    return
  fi
  case "$PLATFORM" in
    colab)
      if [[ -d /content/drive/MyDrive ]]; then
        printf '/content/drive/MyDrive/Siyin-Next\n'
      else
        printf '/content/siyin-next\n'
      fi
      ;;
    kaggle)
      printf '/kaggle/working/siyin-next\n'
      ;;
    autodl)
      printf '/root/autodl-tmp/siyin-next\n'
      ;;
    runpod|vast)
      if [[ -d /workspace ]]; then
        printf '/workspace/siyin-next\n'
      else
        printf '%s/.local/share/siyin-next\n' "$HOME"
      fi
      ;;
    *)
      printf '%s/.local/share/siyin-next\n' "$HOME"
      ;;
  esac
}

APP_DIR="$(default_gpu_dir)"
HOST="${SIYIN_HOST:-127.0.0.1}"
PORT="${SIYIN_PORT:-9881}"
MIRROR_PREFIX="${SIYIN_MIRROR_PREFIX:-}"
PROXY_URL="${SIYIN_PROXY_URL:-${HTTPS_PROXY:-${HTTP_PROXY:-${https_proxy:-${http_proxy:-}}}}}"
PIP_INDEX_URL="${PIP_INDEX_URL:-}"
ADMIN_TOKEN="${SIYIN_ADMIN_TOKEN:-}"
USE_TUNNEL=1
SKIP_BUILD=0
SKIP_MODELS=0
DO_MULTI_LANG=0
ACTION="deploy"

usage() {
  cat <<EOF
Siyin-Next Cloud GPU 1-Click Deploy (Colab / Kaggle / AutoDL / RunPod / Vast.ai)

Usage:
  $0 [options]

Options:
  --dir PATH           Persistent workspace/cache dir (default: ${APP_DIR})
  --port PORT          Gateway port (default: ${PORT})
  --host ADDR          Gateway bind host (default: ${HOST}; use 0.0.0.0 with --no-tunnel on RunPod/AutoDL)
  --mirror PREFIX      Optional GitHub mirror prefix (e.g. https://ghfast.top/)
  --proxy URL          Optional HTTP/HTTPS/SOCKS5 proxy
  --pip-index URL      Optional PyPI index URL
  --admin-token TOKEN  Custom admin token (default: auto-generated random token)
  --tunnel             Expose public HTTPS URL via cloudflared quick tunnel (default)
  --no-tunnel          Skip cloudflared tunnel (useful when platform provides direct port mapping)
  --skip-build         Skip compiling CUDA gsv_server (use existing binary in <dir>/engine)
  --skip-models        Skip downloading models (use existing <dir>/models)
  --multi-lang         Also install EN/JA/KO/YUE Python sidecar packages
  --stop               Stop running siyin and cloudflared background processes
  -h, --help           Show this help message
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --dir|--app-root)
      APP_DIR="${2:-}"
      shift 2
      ;;
    --port)
      PORT="${2:-}"
      shift 2
      ;;
    --host)
      HOST="${2:-}"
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
    --pip-index)
      PIP_INDEX_URL="${2:-}"
      shift 2
      ;;
    --admin-token)
      ADMIN_TOKEN="${2:-}"
      shift 2
      ;;
    --tunnel)
      USE_TUNNEL=1
      shift
      ;;
    --no-tunnel)
      USE_TUNNEL=0
      shift
      ;;
    --skip-build)
      SKIP_BUILD=1
      shift
      ;;
    --skip-models)
      SKIP_MODELS=1
      shift
      ;;
    --multi-lang)
      DO_MULTI_LANG=1
      shift
      ;;
    --stop)
      ACTION="stop"
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "[error] Unknown option: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

if [[ ! "$PORT" =~ ^[0-9]+$ ]] || (( PORT < 1 || PORT > 65535 )); then
  echo "[error] Invalid --port: $PORT" >&2
  exit 2
fi

if [[ -n "$MIRROR_PREFIX" ]]; then
  if [[ ! "$MIRROR_PREFIX" =~ ^https?://[^[:space:]?#]+$ ]]; then
    echo "[error] Invalid --mirror prefix: $MIRROR_PREFIX" >&2
    exit 2
  fi
  MIRROR_PREFIX="${MIRROR_PREFIX%/}/"
fi

CURL_ARGS=(--fail --location --retry 3 --retry-delay 2)
if [[ -n "$PROXY_URL" ]]; then
  CURL_ARGS+=(--proxy "$PROXY_URL")
  export HTTP_PROXY="$PROXY_URL" HTTPS_PROXY="$PROXY_URL"
  export http_proxy="$PROXY_URL" https_proxy="$PROXY_URL"
fi

log()  { printf '[siyin-gpu] %s\n' "$*"; }
warn() { printf '[siyin-gpu] [warn] %s\n' "$*" >&2; }
err()  { printf '[siyin-gpu] [error] %s\n' "$*" >&2; }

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
  else
    python3 -c 'import hashlib,sys
h=hashlib.sha256()
with open(sys.argv[1],"rb") as f:
    for c in iter(lambda:f.read(1048576),b""):
        h.update(c)
print(h.hexdigest())' "$1"
  fi
}

RUN_DIR="${APP_DIR}/run"
LOG_DIR="${APP_DIR}/logs"
SIYIN_PID_FILE="${RUN_DIR}/siyin.pid"
TUNNEL_PID_FILE="${RUN_DIR}/cloudflared.pid"
SIYIN_LOG="${LOG_DIR}/siyin.log"
TUNNEL_LOG="${LOG_DIR}/cloudflared.log"

stop_pid_file() {
  local pf="$1"
  local label="$2"
  [[ -f "$pf" ]] || return 0
  local pid
  pid="$(cat "$pf" 2>/dev/null || true)"
  if [[ -n "$pid" ]] && kill -0 "$pid" 2>/dev/null; then
    log "Stopping ${label} (PID ${pid})..."
    kill "$pid" 2>/dev/null || true
    for _ in $(seq 1 15); do
      kill -0 "$pid" 2>/dev/null || break
      sleep 0.3
    done
    kill -9 "$pid" 2>/dev/null || true
  fi
  rm -f "$pf"
}

if [[ "$ACTION" == "stop" ]]; then
  stop_pid_file "$TUNNEL_PID_FILE" "cloudflared"
  stop_pid_file "$SIYIN_PID_FILE" "siyin"
  exit 0
fi

# ---------------------------------------------------------------------------
# 1. GPU & Platform Inspection
# ---------------------------------------------------------------------------
GPU_NAME="none"
GPU_VRAM_MB="0"
CUDA_ARCH=""
DEVICE_MODE="cuda"

if command -v nvidia-smi >/dev/null 2>&1 && nvidia-smi >/dev/null 2>&1; then
  GPU_NAME="$(nvidia-smi --query-gpu=name --format=csv,noheader | head -n1 | xargs)"
  GPU_VRAM_MB="$(nvidia-smi --query-gpu=memory.total --format=csv,noheader,nounits | head -n1 | xargs)"
  CAP_RAW="$(nvidia-smi --query-gpu=compute_cap --format=csv,noheader | head -n1 | tr -d '.[:space:]' || true)"
  if [[ "$CAP_RAW" =~ ^[0-9]{2,3}$ ]]; then
    CUDA_ARCH="$CAP_RAW"
  fi
else
  warn "No NVIDIA GPU detected via nvidia-smi! Falling back to CPU mode (--device cpu)."
  DEVICE_MODE="cpu"
fi

echo "============================================================"
echo " Siyin-Next (祀音) Cloud GPU Deploy [${PLATFORM}]"
echo "------------------------------------------------------------"
echo " GPU          : ${GPU_NAME} (${GPU_VRAM_MB} MB VRAM)"
echo " CUDA Arch    : ${CUDA_ARCH:-auto (75;80;86;89;90)}"
echo " Device Mode  : ${DEVICE_MODE}"
echo " Workspace    : ${APP_DIR}"
echo " Tunnel       : $([[ "$USE_TUNNEL" -eq 1 ]] && echo 'Cloudflare Quick HTTPS Tunnel' || echo 'Disabled (--no-tunnel)')"
echo "------------------------------------------------------------"
if [[ "$PLATFORM" == "colab" || "$PLATFORM" == "kaggle" ]]; then
  echo " [NOTE] Colab/Kaggle instances are ephemeral and reclaimed after idle/timeout."
  echo "        Great for fast on-demand GPU TTS & batch dubbing!"
  echo "        For 24/7 bots, use a local PC, Linux VPS, or Grok Bot Cloud PC CPU mode."
fi
echo "============================================================"

mkdir -p \
  "${APP_DIR}/bin" \
  "${APP_DIR}/engine" \
  "${APP_DIR}/models/voices" \
  "${APP_DIR}/out/workbench" \
  "$RUN_DIR" \
  "$LOG_DIR"

# ---------------------------------------------------------------------------
# 2. System Packages (ffmpeg, cmake, ninja-build, git, curl)
# ---------------------------------------------------------------------------
install_sys_deps() {
  local need=()
  command -v ffmpeg >/dev/null 2>&1 || need+=(ffmpeg)
  command -v cmake  >/dev/null 2>&1 || need+=(cmake)
  command -v ninja  >/dev/null 2>&1 || need+=(ninja-build)
  command -v git    >/dev/null 2>&1 || need+=(git)
  command -v curl   >/dev/null 2>&1 || need+=(curl ca-certificates)
  if [[ ${#need[@]} -eq 0 ]]; then
    return 0
  fi
  if command -v apt-get >/dev/null 2>&1; then
    log "Installing system packages: ${need[*]}"
    if [[ "$(id -u)" -eq 0 ]]; then
      DEBIAN_FRONTEND=noninteractive apt-get update -qq && \
        DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends "${need[@]}"
    elif command -v sudo >/dev/null 2>&1 && sudo -n true 2>/dev/null; then
      sudo -n env DEBIAN_FRONTEND=noninteractive apt-get update -qq && \
        sudo -n env DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends "${need[@]}"
    else
      warn "Cannot run apt-get without sudo; proceeding with existing tools."
    fi
  fi
}

install_sys_deps

# ---------------------------------------------------------------------------
# 3. Fetch sidecar/ & upstream/
# ---------------------------------------------------------------------------
SRC_DIR="/tmp/siyin-next-src"
if [[ ! -f "${APP_DIR}/sidecar/text_sidecar.py" ]]; then
  if [[ -n "$REPO_ROOT" && -f "${REPO_ROOT}/sidecar/text_sidecar.py" ]]; then
    cp -a "${REPO_ROOT}/sidecar" "${APP_DIR}/"
    [[ -d "${REPO_ROOT}/upstream" ]] && cp -a "${REPO_ROOT}/upstream" "${APP_DIR}/"
  else
    rm -rf "$SRC_DIR"
    log "Cloning ${SIYIN_NEXT_REPO} for sidecar/..."
    git clone --depth 1 "$(rewrite_url "$SIYIN_NEXT_GIT")" "$SRC_DIR"
    cp -a "${SRC_DIR}/sidecar" "${APP_DIR}/"
    [[ -d "${SRC_DIR}/upstream" ]] && cp -a "${SRC_DIR}/upstream" "${APP_DIR}/"
    REPO_ROOT="$SRC_DIR"
  fi
fi

# ---------------------------------------------------------------------------
# 4. Python Sidecar Dependencies
# ---------------------------------------------------------------------------
setup_python() {
  local pip_extra=()
  [[ -n "$PIP_INDEX_URL" ]] && pip_extra+=(-i "$PIP_INDEX_URL")

  # On Colab/Kaggle/RunPod we prefer a dedicated venv in /tmp (fast local SSD, avoids slow Drive I/O)
  local venv_dir="/tmp/siyin-venv"
  if [[ "$PLATFORM" == "autodl" || "$PLATFORM" == "runpod" || "$PLATFORM" == "vast" || "$PLATFORM" == "linux-gpu" ]]; then
    venv_dir="${APP_DIR}/venv"
  fi

  local py="python3"
  if [[ ! -x "${venv_dir}/bin/python3" ]]; then
    if python3 -m venv "$venv_dir" 2>/dev/null; then
      py="${venv_dir}/bin/python3"
    else
      warn "python3 -m venv unavailable; installing sidecar deps into current Python environment."
      py="$(command -v python3)"
    fi
  else
    py="${venv_dir}/bin/python3"
  fi

  if ! "$py" -c "import numpy, onnxruntime, pypinyin, cn2an, opencc, nltk" >/dev/null 2>&1; then
    log "Installing Python text sidecar packages..."
    "$py" -m pip install --no-cache-dir -q "${pip_extra[@]}" --upgrade pip || true
    local req_zh="${APP_DIR}/sidecar/frontend/requirements-zh.txt"
    if [[ -f "$req_zh" ]]; then
      "$py" -m pip install --no-cache-dir -q "${pip_extra[@]}" -r "$req_zh" || \
        "$py" -m pip install --no-cache-dir -q "${pip_extra[@]}" "numpy>=1.26" "onnxruntime>=1.20" pypinyin jieba cn2an OpenCC nltk
    else
      "$py" -m pip install --no-cache-dir -q "${pip_extra[@]}" "numpy>=1.26" "onnxruntime>=1.20" pypinyin jieba cn2an OpenCC nltk
    fi
  else
    log "Python sidecar dependencies already ready."
  fi

  if [[ "$DO_MULTI_LANG" -eq 1 && -f "${APP_DIR}/sidecar/frontend/requirements-multi.txt" ]]; then
    "$py" -m pip install --no-cache-dir -q "${pip_extra[@]}" -r "${APP_DIR}/sidecar/frontend/requirements-multi.txt" || true
  fi

  mkdir -p "${APP_DIR}/python"
  ln -sf "$py" "${APP_DIR}/python/python3"
}

setup_python

# ---------------------------------------------------------------------------
# 5. Build or Reuse CUDA `gsv_server` (cached by GPU arch in APP_DIR/engine)
# ---------------------------------------------------------------------------
build_gsv_engine() {
  local arch_marker="${APP_DIR}/engine/.gsv_arch"
  local want_marker="${DEVICE_MODE}-${CUDA_ARCH:-generic}-${GSV_CPP_TAG}"

  if [[ -x "${APP_DIR}/engine/gsv_server" ]]; then
    local have_marker=""
    [[ -f "$arch_marker" ]] && have_marker="$(cat "$arch_marker" 2>/dev/null || true)"
    if [[ "$SKIP_BUILD" -eq 1 || "$have_marker" == "$want_marker" || -z "$have_marker" ]]; then
      log "Reusing cached gsv_server in ${APP_DIR}/engine/ (${have_marker:-custom})."
      return 0
    fi
    log "Cached engine (${have_marker}) differs from current target (${want_marker}); rebuilding..."
  fi

  if [[ "$SKIP_BUILD" -eq 1 ]]; then
    warn "--skip-build specified and no gsv_server found in ${APP_DIR}/engine/."
    return 0
  fi

  local build_dir="/tmp/gsv.cpp-build"
  rm -rf "$build_dir"
  log "Cloning ${GSV_CPP_REPO} (${GSV_CPP_TAG})..."
  git clone --branch "$GSV_CPP_TAG" --depth 1 "$(rewrite_url "$GSV_CPP_REPO")" "$build_dir"

  local cmake_flags=(-DCMAKE_BUILD_TYPE=Release)
  if [[ "$DEVICE_MODE" == "cuda" ]]; then
    local arch_list="${CUDA_ARCH:-75;80;86;89;90}"
    cmake_flags+=(-DGGML_CUDA=ON -DCMAKE_CUDA_ARCHITECTURES="$arch_list")
    log "Compiling CUDA gsv_server for SM ${arch_list}..."
  else
    cmake_flags+=(-DGGML_CUDA=OFF -DGGML_VULKAN=OFF -DGGML_NATIVE=ON)
    log "Compiling CPU gsv_server..."
  fi

  local gen_args=()
  command -v ninja >/dev/null 2>&1 && gen_args+=(-G Ninja)

  cmake -S "$build_dir" -B "${build_dir}/build" "${gen_args[@]}" "${cmake_flags[@]}"
  cmake --build "${build_dir}/build" --target gsv_server -j"$(nproc)"

  cp "${build_dir}/build/bin/gsv_server" "${APP_DIR}/engine/gsv_server"
  cp -a "${build_dir}/build/bin/"*.so* "${APP_DIR}/engine/" 2>/dev/null || true
  chmod +x "${APP_DIR}/engine/gsv_server"
  printf '%s\n' "$want_marker" >"$arch_marker"
  rm -rf "$build_dir"
  log "Compiled & cached gsv_server (${want_marker}) in ${APP_DIR}/engine/"
}

build_gsv_engine

# ---------------------------------------------------------------------------
# 6. Download & SHA-256 Verify Arutoria2024/Siyin v1.1.0 Models
# ---------------------------------------------------------------------------
download_models() {
  if [[ "$SKIP_MODELS" -eq 1 ]]; then
    log "Skipping model download (--skip-models)."
    return 0
  fi
  if [[ -d "${APP_DIR}/models/voices/si" ]] && [[ -n "$(ls -A "${APP_DIR}/models/voices/si" 2>/dev/null)" ]]; then
    log "Reusing cached models in ${APP_DIR}/models/voices/si."
    return 0
  fi

  log "Fetching Arutoria2024/Siyin ${UPSTREAM_MODEL_TAG} release metadata..."
  local rel_json=""
  if ! rel_json="$(curl -fsS "${CURL_ARGS[@]}" \
      -H "Accept: application/vnd.github+json" \
      -H "User-Agent: Siyin-Next-GPU/1.0" \
      "$UPSTREAM_MODEL_API_TAG" 2>/dev/null)"; then
    rel_json="$(curl -fsS "${CURL_ARGS[@]}" \
      -H "Accept: application/vnd.github+json" \
      -H "User-Agent: Siyin-Next-GPU/1.0" \
      "$UPSTREAM_MODEL_API_LATEST")"
  fi

  local parsed
  parsed="$(python3 - <<'PY' <<<"$rel_json"
import json, sys
rel = json.loads(sys.stdin.read())
tag = rel.get("tag_name", "v1.1.0")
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
PY
)"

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
    err "No portable zip assets found in Arutoria2024/Siyin release."
    exit 1
  fi

  local cache_dir="/tmp/siyin-dl-${tag}"
  mkdir -p "$cache_dir"

  local sha_file="${cache_dir}/SHA256SUMS-portable.txt"
  if [[ -n "$sha_url" ]]; then
    curl -fsS "${CURL_ARGS[@]}" "$(rewrite_url "$sha_url")" -o "$sha_file" || true
  fi

  local -a part_files=()
  for i in "${!part_names[@]}"; do
    local pname="${part_names[$i]}"
    local purl
    purl="$(rewrite_url "${part_urls[$i]}")"
    local dst="${cache_dir}/${pname}"
    part_files+=("$dst")
    log "Downloading ${pname}..."
    curl "${CURL_ARGS[@]}" -C - --progress-bar "$purl" -o "$dst"
  done

  if [[ -s "$sha_file" ]]; then
    log "Verifying SHA-256 checksums..."
    for i in "${!part_names[@]}"; do
      local pname="${part_names[$i]}"
      local expected
      expected="$(awk -v n="$pname" '$2==n {print tolower($1)}' "$sha_file" | head -n1)"
      if [[ -n "$expected" ]]; then
        local actual
        actual="$(sha256_file "${part_files[$i]}")"
        if [[ "$actual" != "$expected" ]]; then
          rm -f "${part_files[$i]}"
          err "SHA-256 mismatch for ${pname} (expected ${expected}, got ${actual})."
          exit 1
        fi
        log "  [OK] ${pname}"
      fi
    done
  fi

  local zip_path="${part_files[0]}"
  if [[ ${#part_files[@]} -gt 1 ]]; then
    zip_path="${cache_dir}/combined.zip"
    cat "${part_files[@]}" >"$zip_path"
  fi

  log "Extracting models/ to ${APP_DIR}/models ..."
  python3 - "$zip_path" "$APP_DIR" <<'PY'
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
                buf = src.read(1048576)
                if not buf:
                    break
                dst.write(buf)
        count += 1
print(f"[siyin-gpu] Extracted {count} model files.")
PY
  rm -rf "$cache_dir"
}

download_models

# ---------------------------------------------------------------------------
# 7. Get or Build `siyin` Linux Binary
# ---------------------------------------------------------------------------
ARCH_RAW="$(uname -m)"
case "$ARCH_RAW" in
  x86_64|amd64)  GO_ARCH="amd64" ;;
  aarch64|arm64) GO_ARCH="arm64" ;;
  *)             GO_ARCH="amd64" ;;
esac

SIYIN_BIN="${APP_DIR}/bin/siyin"

ensure_siyin_bin() {
  if [[ -x "$SIYIN_BIN" ]]; then
    log "Reusing cached siyin binary: ${SIYIN_BIN}"
    return 0
  fi

  if [[ -n "$REPO_ROOT" && -x "${REPO_ROOT}/dist/siyin-linux-${GO_ARCH}" ]]; then
    cp "${REPO_ROOT}/dist/siyin-linux-${GO_ARCH}" "$SIYIN_BIN"
    chmod +x "$SIYIN_BIN"
    return 0
  fi

  # Try GitHub Release binary first (fastest)
  local asset_name="siyin-linux-${GO_ARCH}"
  local rel_json=""
  if rel_json="$(curl -fsS "${CURL_ARGS[@]}" \
      -H "Accept: application/vnd.github+json" \
      -H "User-Agent: Siyin-Next-GPU/1.0" \
      "$SIYIN_NEXT_RELEASE_API" 2>/dev/null)"; then
    local bin_url
    bin_url="$(python3 - "$asset_name" <<'PY' <<<"$rel_json"
import json, sys
target = sys.argv[1]
rel = json.loads(sys.stdin.read())
for a in rel.get("assets", []):
    if a.get("name") == target:
        print(a.get("browser_download_url", ""))
        break
PY
)"
    if [[ -n "$bin_url" ]]; then
      log "Downloading ${asset_name} from GitHub Releases..."
      curl "${CURL_ARGS[@]}" --progress-bar "$(rewrite_url "$bin_url")" -o "${SIYIN_BIN}.tmp"
      chmod +x "${SIYIN_BIN}.tmp"
      mv "${SIYIN_BIN}.tmp" "$SIYIN_BIN"
      return 0
    fi
  fi

  # Fallback: build from source (installing Go tarball to /tmp/go if absent)
  if [[ -z "$REPO_ROOT" || ! -f "${REPO_ROOT}/go.mod" ]]; then
    rm -rf "$SRC_DIR"
    git clone --depth 1 "$(rewrite_url "$SIYIN_NEXT_GIT")" "$SRC_DIR"
    REPO_ROOT="$SRC_DIR"
  fi

  if ! command -v go >/dev/null 2>&1; then
    local go_ver="1.27.3"
    log "Go not found; downloading Go ${go_ver} toolchain to /tmp/go..."
    curl "${CURL_ARGS[@]}" "https://go.dev/dl/go${go_ver}.linux-${GO_ARCH}.tar.gz" -o /tmp/go.tar.gz
    rm -rf /tmp/go
    tar -C /tmp -xzf /tmp/go.tar.gz
    rm -f /tmp/go.tar.gz
    export PATH="/tmp/go/bin:${PATH}"
  fi

  log "Building siyin Linux binary from source..."
  (
    cd "$REPO_ROOT"
    CGO_ENABLED=0 GOOS=linux GOARCH="$GO_ARCH" \
      go build -trimpath -ldflags="-s -w" -o "$SIYIN_BIN" ./cmd/siyin
  )
  chmod +x "$SIYIN_BIN"
}

ensure_siyin_bin

# ---------------------------------------------------------------------------
# 8. Generate Tokens, Start Siyin-Next + Optional Cloudflare HTTPS Tunnel
# ---------------------------------------------------------------------------
if [[ -z "$ADMIN_TOKEN" ]]; then
  ADMIN_TOKEN="siyin_adm_$(python3 -c 'import secrets; print(secrets.token_hex(20))')"
fi

stop_pid_file "$TUNNEL_PID_FILE" "cloudflared"
stop_pid_file "$SIYIN_PID_FILE" "siyin"

# When APP_DIR lives on Google Drive FUSE (/content/drive/*), stage executables
# and SQLite workbench onto fast local SSD (/content/siyin-runtime) while
# symlinking the 2.8 GB models/ directory so FUSE noexec & SQLite lock issues never occur.
RUN_APP_ROOT="$APP_DIR"
SIYIN_RUN_BIN="$SIYIN_BIN"
if [[ "$APP_DIR" == /content/drive/* ]]; then
  RUN_APP_ROOT="/content/siyin-runtime"
  mkdir -p "${RUN_APP_ROOT}/bin" "${RUN_APP_ROOT}/engine" "${RUN_APP_ROOT}/out/workbench" "${RUN_APP_ROOT}/python"
  cp "$SIYIN_BIN" "${RUN_APP_ROOT}/bin/siyin"
  chmod +x "${RUN_APP_ROOT}/bin/siyin"
  SIYIN_RUN_BIN="${RUN_APP_ROOT}/bin/siyin"
  cp -a "${APP_DIR}/engine/." "${RUN_APP_ROOT}/engine/"
  chmod +x "${RUN_APP_ROOT}/engine/gsv_server" 2>/dev/null || true
  ln -sfn "${APP_DIR}/models" "${RUN_APP_ROOT}/models"
  ln -sfn "${APP_DIR}/sidecar" "${RUN_APP_ROOT}/sidecar"
  [[ -d "${APP_DIR}/upstream" ]] && ln -sfn "${APP_DIR}/upstream" "${RUN_APP_ROOT}/upstream"
  [[ -e "${APP_DIR}/python/python3" ]] && ln -sfn "$(readlink -f "${APP_DIR}/python/python3")" "${RUN_APP_ROOT}/python/python3"
  log "Staged Drive cache -> fast local SSD runtime at ${RUN_APP_ROOT}"
fi

export LD_LIBRARY_PATH="${RUN_APP_ROOT}/engine:${APP_DIR}/engine${LD_LIBRARY_PATH:+:${LD_LIBRARY_PATH}}"
export SIYIN_ADMIN_TOKEN="$ADMIN_TOKEN"
export SIYIN_ALLOW_REMOTE_ADMIN="1"
export SIYIN_DEVICE="$DEVICE_MODE"
export PYTHONIOENCODING="utf-8"

log "Starting siyin serve (--device ${DEVICE_MODE} --allow-remote-admin --autostart)..."
nohup "$SIYIN_RUN_BIN" serve \
  --app-root "$RUN_APP_ROOT" \
  --host "$HOST" \
  --port "$PORT" \
  --device "$DEVICE_MODE" \
  --allow-remote-admin \
  --autostart >"$SIYIN_LOG" 2>&1 </dev/null &
SIYIN_PID=$!
echo "$SIYIN_PID" >"$SIYIN_PID_FILE"

for _ in $(seq 1 30); do
  if ! kill -0 "$SIYIN_PID" 2>/dev/null; then
    err "siyin exited unexpectedly. Log tail:"
    tail -n 40 "$SIYIN_LOG" >&2 || true
    exit 1
  fi
  if curl -fsS --max-time 2 "http://127.0.0.1:${PORT}/v1/health" >/dev/null 2>&1; then
    break
  fi
  sleep 1
done

# Mint dedicated read-only Bot client token
BOT_JSON="$(curl -fsS --max-time 5 -X POST "http://127.0.0.1:${PORT}/api/v1/admin/tokens" \
  -H "Authorization: Bearer ${ADMIN_TOKEN}" \
  -H "Content-Type: application/json" \
  -d "{\"name\":\"CloudGPU-${PLATFORM}-Bot\",\"role\":\"client\"}" 2>/dev/null || true)"
BOT_TOKEN="$(python3 - <<'PY' <<<"$BOT_JSON" 2>/dev/null || true
import json, sys
try:
    print(json.loads(sys.stdin.read()).get("token", ""))
except Exception:
    pass
PY
)"
BOT_TOKEN="${BOT_TOKEN:-<mint-from-web-panel>}"

PUBLIC_URL="http://${HOST}:${PORT}"
if [[ "$USE_TUNNEL" -eq 1 ]]; then
  CLOUDFLARED_BIN="$(command -v cloudflared || true)"
  if [[ -z "$CLOUDFLARED_BIN" ]]; then
    CLOUDFLARED_BIN="/tmp/cloudflared"
    if [[ ! -x "$CLOUDFLARED_BIN" ]]; then
      log "Downloading cloudflared (linux-${GO_ARCH})..."
      curl "${CURL_ARGS[@]}" \
        "$(rewrite_url "https://github.com/cloudflare/cloudflared/releases/latest/download/cloudflared-linux-${GO_ARCH}")" \
        -o "$CLOUDFLARED_BIN"
      chmod +x "$CLOUDFLARED_BIN"
    fi
  fi

  : >"$TUNNEL_LOG"
  log "Starting Cloudflare Quick HTTPS Tunnel -> http://127.0.0.1:${PORT} ..."
  nohup "$CLOUDFLARED_BIN" tunnel --url "http://127.0.0.1:${PORT}" --no-autoupdate >"$TUNNEL_LOG" 2>&1 </dev/null &
  echo "$!" >"$TUNNEL_PID_FILE"

  for _ in $(seq 1 30); do
    FOUND_URL="$(grep -oE 'https://[a-zA-Z0-9-]+\.trycloudflare\.com' "$TUNNEL_LOG" | head -n1 || true)"
    if [[ -n "$FOUND_URL" ]]; then
      PUBLIC_URL="$FOUND_URL"
      break
    fi
    sleep 1
  done
  if [[ "$PUBLIC_URL" != https://* ]]; then
    warn "Could not detect trycloudflare.com URL within 30s; inspect ${TUNNEL_LOG}."
  fi
fi

PAIR_CODE="$(python3 - "$PLATFORM" "$PUBLIC_URL" "$BOT_TOKEN" <<'PY'
import sys, urllib.parse
name = f"CloudGPU-{sys.argv[1]}"
q = urllib.parse.urlencode({"name": name, "token": sys.argv[3], "url": sys.argv[2].rstrip("/")})
print(f"siyin://connect?{q}")
PY
)"

cat <<EOF

============================================================
 Siyin-Next Cloud GPU Service Ready!
============================================================
 1) Web 控制面板 (Admin):
    URL         : ${PUBLIC_URL}/web/
    Admin Token : ${ADMIN_TOKEN}

 2) 手机 / 桌面端一键配对码 (只读 Client Token):
    ${PAIR_CODE}

 3) AstrBot 实时配置 (OpenAI TTS Provider):
    API Base URL : ${PUBLIC_URL}/v1
    API Key      : ${BOT_TOKEN}
    Model        : siyin-v5turbo
    Voice        : si
    (GPT-SoVITS v2 接口: ${PUBLIC_URL}/tts)

 4) Grok Bot / Meta Muse 实时配置:
    - Streamable HTTP MCP : ${PUBLIC_URL}/mcp
      Header              : Authorization: Bearer ${BOT_TOKEN}
    - SKILL.md curl 测试  :
      curl -fsS -X POST "${PUBLIC_URL}/v1/audio/speech" \\
        -H "Authorization: Bearer ${BOT_TOKEN}" \\
        -H "Content-Type: application/json" \\
        -d '{"model":"siyin-v5turbo","voice":"si","response_format":"mp3","speed":0.88,"input":"你好，我是祀。"}' \\
        -o /tmp/siyin_test.mp3

 日志查看: tail -f "${SIYIN_LOG}"
 停止服务: $0 --dir "${APP_DIR}" --stop
============================================================
EOF
