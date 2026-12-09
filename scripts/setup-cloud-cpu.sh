#!/usr/bin/env bash
# Siyin-Next Linux CPU 1-Click Installer & Daemon Launcher
# Designed for Grok Bot's persistent Linux cloud computer and CPU-only Linux servers.
# Works cleanly in user space without requiring sudo when base tools are already present.
#
# Usage:
#   ./scripts/setup-cloud-cpu.sh [options]
#
# Quick 1-click full install (build CPU gsv_server + download v1.1.0 models + start daemon):
#   ./scripts/setup-cloud-cpu.sh --build-gsv --download-models
#   ./scripts/setup-cloud-cpu.sh --all --mirror https://ghfast.top/

set -euo pipefail

SIYIN_NEXT_REPO="Arutoria2024/Siyin-Next"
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

APP_DIR="${SIYIN_APP_ROOT:-${HOME}/.local/share/siyin-next}"
HOST="${SIYIN_HOST:-127.0.0.1}"
PORT="${SIYIN_PORT:-9881}"
MIRROR_PREFIX="${SIYIN_MIRROR_PREFIX:-}"
PROXY_URL="${SIYIN_PROXY_URL:-${HTTPS_PROXY:-${HTTP_PROXY:-${https_proxy:-${http_proxy:-}}}}}"
PIP_INDEX_URL="${PIP_INDEX_URL:-}"

DO_BUILD_GSV=0
DO_DOWNLOAD_MODELS=0
DO_MULTI_LANG=0
DO_START=1
ACTION="install"

usage() {
  cat <<EOF
Siyin-Next Linux CPU 1-Click Installer (Grok Bot Cloud PC / CPU VPS)

Usage:
  $0 [options]

Options:
  --dir PATH           Install/data directory (alias: --app-root, default: ${APP_DIR})
  --port PORT          Local HTTP gateway port (default: ${PORT})
  --host ADDR          Bind address (default: ${HOST}; keep 127.0.0.1 on Grok Bot Cloud PC)
  --mirror PREFIX      Optional GitHub mirror prefix (e.g. https://ghfast.top/)
  --proxy URL          Optional HTTP/HTTPS/SOCKS5 proxy (e.g. http://127.0.0.1:7890)
  --pip-index URL      Optional PyPI index URL (e.g. https://pypi.tuna.tsinghua.edu.cn/simple)
  --build-gsv          Compile Linux CPU gsv_server from KakaruHayate/gsv.cpp ${GSV_CPP_TAG}
  --download-models    Download, SHA-256 verify, and extract Arutoria2024/Siyin ${UPSTREAM_MODEL_TAG} models
  --all                Shorthand for --build-gsv --download-models
  --multi-lang         Also install optional EN/JA/KO/YUE sidecar Python dependencies
  --no-start           Install and configure only; do not start the background daemon
  --stop               Stop the running Siyin-Next background daemon for --dir
  --status             Show daemon PID and /v1/health status for --dir / --port
  -h, --help           Show this help message

Environment variables:
  SIYIN_APP_ROOT, SIYIN_HOST, SIYIN_PORT, SIYIN_MIRROR_PREFIX, SIYIN_PROXY_URL,
  PIP_INDEX_URL, SIYIN_ADMIN_TOKEN, OMP_NUM_THREADS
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
    --build-gsv)
      DO_BUILD_GSV=1
      shift
      ;;
    --download-models)
      DO_DOWNLOAD_MODELS=1
      shift
      ;;
    --all)
      DO_BUILD_GSV=1
      DO_DOWNLOAD_MODELS=1
      shift
      ;;
    --multi-lang)
      DO_MULTI_LANG=1
      shift
      ;;
    --no-start)
      DO_START=0
      shift
      ;;
    --stop)
      ACTION="stop"
      shift
      ;;
    --status)
      ACTION="status"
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

if [[ -z "$APP_DIR" ]]; then
  echo "[error] --dir cannot be empty." >&2
  exit 2
fi

if [[ ! "$PORT" =~ ^[0-9]+$ ]] || (( PORT < 1 || PORT > 65535 )); then
  echo "[error] Invalid --port: $PORT" >&2
  exit 2
fi

if [[ -n "$MIRROR_PREFIX" ]]; then
  if [[ ! "$MIRROR_PREFIX" =~ ^https?://[^[:space:]?#]+$ ]]; then
    echo "[error] Invalid --mirror prefix: $MIRROR_PREFIX (expected http(s)://host/...)" >&2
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

log()  { printf '[siyin-cpu] %s\n' "$*"; }
warn() { printf '[siyin-cpu] [warn] %s\n' "$*" >&2; }
err()  { printf '[siyin-cpu] [error] %s\n' "$*" >&2; }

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
    python3 -c 'import hashlib,sys
h=hashlib.sha256()
with open(sys.argv[1],"rb") as f:
    for c in iter(lambda:f.read(1048576),b""):
        h.update(c)
print(h.hexdigest())' "$1"
  fi
}

PID_FILE="${APP_DIR}/run/siyin.pid"
LOG_FILE="${APP_DIR}/logs/siyin.log"

stop_daemon() {
  if [[ ! -f "$PID_FILE" ]]; then
    log "No PID file found at ${PID_FILE}."
    return 0
  fi
  local pid
  pid="$(cat "$PID_FILE" 2>/dev/null || true)"
  if [[ -n "$pid" ]] && kill -0 "$pid" 2>/dev/null; then
    log "Stopping existing Siyin-Next daemon (PID ${pid})..."
    kill "$pid" 2>/dev/null || true
    for _ in $(seq 1 20); do
      if ! kill -0 "$pid" 2>/dev/null; then
        break
      fi
      sleep 0.5
    done
    if kill -0 "$pid" 2>/dev/null; then
      warn "Daemon did not exit on SIGTERM; sending SIGKILL..."
      kill -9 "$pid" 2>/dev/null || true
    fi
  fi
  rm -f "$PID_FILE"
}

show_status() {
  local pid=""
  if [[ -f "$PID_FILE" ]]; then
    pid="$(cat "$PID_FILE" 2>/dev/null || true)"
  fi
  if [[ -n "$pid" ]] && kill -0 "$pid" 2>/dev/null; then
    log "Daemon running (PID ${pid}), log: ${LOG_FILE}"
  else
    log "Daemon is NOT running (PID file: ${PID_FILE})."
  fi
  if command -v curl >/dev/null 2>&1; then
    if curl -fsS --max-time 5 "http://127.0.0.1:${PORT}/v1/health"; then
      echo ""
    else
      warn "Health endpoint http://127.0.0.1:${PORT}/v1/health is unreachable."
    fi
  fi
}

if [[ "$ACTION" == "stop" ]]; then
  stop_daemon
  exit 0
elif [[ "$ACTION" == "status" ]]; then
  show_status
  exit 0
fi

# ---------------------------------------------------------------------------
# 1. System & CPU Capability Inspection
# ---------------------------------------------------------------------------
OS_NAME="$(uname -s)"
ARCH_RAW="$(uname -m)"
case "$ARCH_RAW" in
  x86_64|amd64)  GO_ARCH="amd64" ;;
  aarch64|arm64) GO_ARCH="arm64" ;;
  *)             GO_ARCH="$ARCH_RAW" ;;
esac

CPU_CORES="$(nproc 2>/dev/null || getconf _NPROCESSORS_ONLN 2>/dev/null || echo 2)"
SIMD_FLAGS="none"
if [[ -r /proc/cpuinfo ]]; then
  local_flags=""
  grep -qiE '\bavx512f\b' /proc/cpuinfo && local_flags="${local_flags} AVX-512"
  grep -qiE '\bavx2\b'    /proc/cpuinfo && local_flags="${local_flags} AVX2"
  grep -qiE '\bfma\b'     /proc/cpuinfo && local_flags="${local_flags} FMA"
  grep -qiE '\b(asimd|neon)\b' /proc/cpuinfo && local_flags="${local_flags} NEON"
  if [[ -n "$local_flags" ]]; then
    SIMD_FLAGS="${local_flags# }"
  fi
fi

RAM_TOTAL_MB=0
RAM_AVAIL_MB=0
if [[ -r /proc/meminfo ]]; then
  RAM_TOTAL_MB="$(awk '/^MemTotal:/ {printf "%d", $2/1024}' /proc/meminfo)"
  RAM_AVAIL_MB="$(awk '/^MemAvailable:/ {printf "%d", $2/1024}' /proc/meminfo)"
fi

mkdir -p "$APP_DIR"
DISK_FREE_MB="$(df -Pm "$APP_DIR" 2>/dev/null | awk 'NR==2 {print $4}')"
DISK_FREE_MB="${DISK_FREE_MB:-0}"

echo "============================================================"
echo " Siyin-Next (祀音) Linux CPU 1-Click Setup"
echo "------------------------------------------------------------"
echo " Target Dir  : ${APP_DIR}"
echo " Listen Addr : http://${HOST}:${PORT}"
echo " Platform    : ${OS_NAME} / ${ARCH_RAW} (${CPU_CORES} vCPU)"
echo " CPU SIMD    : ${SIMD_FLAGS}"
echo " Memory      : ${RAM_AVAIL_MB} MB available / ${RAM_TOTAL_MB} MB total"
echo " Free Disk   : ${DISK_FREE_MB} MB"
echo "------------------------------------------------------------"
echo " Realistic CPU Expectations (Grok Bot Cloud PC / CPU VPS):"
echo "   * Disk needed : ~3.2 GB steady-state (~6 GB peak during zip extract)"
echo "   * RAM needed  : ~3.5 GB (gsv_server + ONNX text sidecar)"
echo "   * Speed       : 5s voice memo takes ~15-40s on 2-4 vCPU CPU mode"
echo "   * Advantage   : 24/7 local 127.0.0.1, zero tunnel, ideal for async memos!"
echo "============================================================"

if [[ "$OS_NAME" != "Linux" ]]; then
  warn "This script targets Linux CPU hosts (detected ${OS_NAME}). Continuing anyway."
fi
if (( RAM_TOTAL_MB > 0 && RAM_TOTAL_MB < 3400 )); then
  warn "Total RAM (${RAM_TOTAL_MB} MB) is below the recommended ~3.5 GB. Consider adding swap or using a quantized voice."
fi
if (( DISK_FREE_MB > 0 && DISK_FREE_MB < 3500 )); then
  warn "Free disk space (${DISK_FREE_MB} MB) is tight (< 3.5 GB). Downloading + extracting split models may fail if space runs out."
fi

# ---------------------------------------------------------------------------
# 2. Optional User-Space-Safe System Package Check
# ---------------------------------------------------------------------------
can_apt() {
  if ! command -v apt-get >/dev/null 2>&1; then
    return 1
  fi
  if [[ "$(id -u)" -eq 0 ]]; then
    return 0
  fi
  if command -v sudo >/dev/null 2>&1 && sudo -n true 2>/dev/null; then
    return 0
  fi
  return 1
}

run_apt_install() {
  local pkgs=("$@")
  [[ ${#pkgs[@]} -eq 0 ]] && return 0
  if [[ "$(id -u)" -eq 0 ]]; then
    DEBIAN_FRONTEND=noninteractive apt-get update -qq && \
      DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends "${pkgs[@]}"
  else
    sudo -n env DEBIAN_FRONTEND=noninteractive apt-get update -qq && \
      sudo -n env DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends "${pkgs[@]}"
  fi
}

MISSING_PKGS=()
command -v curl    >/dev/null 2>&1 || MISSING_PKGS+=(curl ca-certificates)
command -v python3 >/dev/null 2>&1 || MISSING_PKGS+=(python3 python3-venv python3-pip)
command -v ffmpeg  >/dev/null 2>&1 || MISSING_PKGS+=(ffmpeg)
if [[ "$DO_BUILD_GSV" -eq 1 ]]; then
  command -v git   >/dev/null 2>&1 || MISSING_PKGS+=(git)
  command -v cmake >/dev/null 2>&1 || MISSING_PKGS+=(cmake)
  if ! command -v g++ >/dev/null 2>&1 && ! command -v clang++ >/dev/null 2>&1; then
    MISSING_PKGS+=(build-essential)
  fi
  command -v ninja >/dev/null 2>&1 || MISSING_PKGS+=(ninja-build)
fi

if [[ ${#MISSING_PKGS[@]} -gt 0 ]]; then
  if can_apt; then
    log "Installing missing packages via apt-get: ${MISSING_PKGS[*]}"
    if ! run_apt_install "${MISSING_PKGS[@]}"; then
      warn "apt-get install returned non-zero; falling back to existing user-space tools."
    fi
  else
    warn "No passwordless sudo/apt available; skipping system install for: ${MISSING_PKGS[*]}"
    warn "Continuing with existing user-space tools (ffmpeg is optional for WAV, required for MP3/Opus)."
  fi
fi

for req in curl python3; do
  if ! command -v "$req" >/dev/null 2>&1; then
    err "Required tool '$req' is missing and could not be installed automatically."
    exit 1
  fi
done

mkdir -p \
  "${APP_DIR}/bin" \
  "${APP_DIR}/engine" \
  "${APP_DIR}/models/voices" \
  "${APP_DIR}/logs" \
  "${APP_DIR}/run" \
  "${APP_DIR}/out/workbench"

# ---------------------------------------------------------------------------
# 3. Populate sidecar/ and upstream/ Catalog
# ---------------------------------------------------------------------------
ensure_sidecar_files() {
  if [[ -f "${APP_DIR}/sidecar/text_sidecar.py" ]]; then
    log "Sidecar already present at ${APP_DIR}/sidecar/text_sidecar.py"
    return 0
  fi

  if [[ -n "$REPO_ROOT" && -f "${REPO_ROOT}/sidecar/text_sidecar.py" ]]; then
    log "Copying sidecar/ and upstream/ from local repo (${REPO_ROOT})..."
    cp -a "${REPO_ROOT}/sidecar" "${APP_DIR}/"
    if [[ -d "${REPO_ROOT}/upstream" && ! -d "${APP_DIR}/upstream" ]]; then
      cp -a "${REPO_ROOT}/upstream" "${APP_DIR}/"
    fi
    return 0
  fi

  if command -v git >/dev/null 2>&1; then
    local tmp_repo="${APP_DIR}/.src-siyin-next"
    rm -rf "$tmp_repo"
    log "Cloning ${SIYIN_NEXT_REPO} (shallow) to fetch sidecar/..."
    git clone --depth 1 "$(rewrite_url "$SIYIN_NEXT_GIT")" "$tmp_repo"
    cp -a "${tmp_repo}/sidecar" "${APP_DIR}/"
    if [[ -d "${tmp_repo}/upstream" && ! -d "${APP_DIR}/upstream" ]]; then
      cp -a "${tmp_repo}/upstream" "${APP_DIR}/"
    fi
    REPO_ROOT="$tmp_repo"
    return 0
  fi

  err "sidecar/text_sidecar.py not found locally and 'git' is unavailable to fetch it."
  exit 1
}

ensure_sidecar_files

# ---------------------------------------------------------------------------
# 4. Install or Build `siyin` Linux Binary
# ---------------------------------------------------------------------------
SIYIN_BIN="${APP_DIR}/bin/siyin"

install_siyin_binary() {
  if [[ -x "$SIYIN_BIN" ]]; then
    log "Found existing siyin binary: ${SIYIN_BIN}"
    return 0
  fi

  # Option A: Prebuilt binary in local repo dist/
  if [[ -n "$REPO_ROOT" && -x "${REPO_ROOT}/dist/siyin-linux-${GO_ARCH}" ]]; then
    log "Copying prebuilt binary from ${REPO_ROOT}/dist/siyin-linux-${GO_ARCH}..."
    cp "${REPO_ROOT}/dist/siyin-linux-${GO_ARCH}" "$SIYIN_BIN"
    chmod +x "$SIYIN_BIN"
    return 0
  fi

  # Option B: Build directly from local repo if Go is available
  if [[ -n "$REPO_ROOT" && -f "${REPO_ROOT}/go.mod" ]] && command -v go >/dev/null 2>&1; then
    log "Building siyin Linux binary from local source (${REPO_ROOT})..."
    (
      cd "$REPO_ROOT"
      CGO_ENABLED=0 GOOS=linux GOARCH="$GO_ARCH" \
        go build -trimpath -ldflags="-s -w" -o "$SIYIN_BIN" ./cmd/siyin
    )
    chmod +x "$SIYIN_BIN"
    return 0
  fi

  # Option C: Download from GitHub Releases
  local asset_name="siyin-linux-${GO_ARCH}"
  log "Checking GitHub Releases (${SIYIN_NEXT_REPO}) for ${asset_name}..."
  local rel_json=""
  if rel_json="$(curl -fsS "${CURL_ARGS[@]}" \
      -H "Accept: application/vnd.github+json" \
      -H "User-Agent: Siyin-Next-Setup/1.0" \
      "$SIYIN_NEXT_RELEASE_API" 2>/dev/null)"; then
    local parsed
    parsed="$(python3 - "$asset_name" <<'PY' <<<"$rel_json"
import json, sys
target = sys.argv[1]
rel = json.loads(sys.stdin.read())
bin_url = ""
sha_url = ""
for a in rel.get("assets", []):
    name = a.get("name", "")
    if name == target:
        bin_url = a.get("browser_download_url", "")
    elif name.lower() == "sha256sums.txt":
        sha_url = a.get("browser_download_url", "")
print(bin_url)
print(sha_url)
PY
)"
    local bin_url sha_url
    bin_url="$(printf '%s\n' "$parsed" | sed -n '1p')"
    sha_url="$(printf '%s\n' "$parsed" | sed -n '2p')"
    if [[ -n "$bin_url" ]]; then
      local tmp_bin="${SIYIN_BIN}.tmp"
      log "Downloading ${asset_name}..."
      curl "${CURL_ARGS[@]}" --progress-bar "$(rewrite_url "$bin_url")" -o "$tmp_bin"
      if [[ -n "$sha_url" ]]; then
        local sha_txt expected actual
        sha_txt="$(curl -fsS "${CURL_ARGS[@]}" "$(rewrite_url "$sha_url")" 2>/dev/null || true)"
        expected="$(printf '%s\n' "$sha_txt" | awk -v n="$asset_name" '$2==n {print tolower($1)}' | head -n1)"
        if [[ -n "$expected" ]]; then
          actual="$(sha256_file "$tmp_bin")"
          if [[ "$actual" != "$expected" ]]; then
            rm -f "$tmp_bin"
            err "SHA-256 mismatch for ${asset_name} (expected ${expected}, got ${actual})."
            exit 1
          fi
          log "SHA-256 verified for ${asset_name}."
        fi
      fi
      chmod +x "$tmp_bin"
      mv "$tmp_bin" "$SIYIN_BIN"
      return 0
    fi
  fi

  # Option D: Check if `siyin` is already in PATH
  if command -v siyin >/dev/null 2>&1; then
    local found
    found="$(command -v siyin)"
    log "Using existing siyin in PATH: ${found}"
    ln -sf "$found" "$SIYIN_BIN"
    return 0
  fi

  err "Could not find, build, or download 'siyin' (${asset_name})."
  err "Install Go 1.24+ or copy siyin-linux-${GO_ARCH} to ${SIYIN_BIN}, then re-run."
  exit 1
}

install_siyin_binary

mkdir -p "${HOME}/.local/bin"
ln -sf "$SIYIN_BIN" "${HOME}/.local/bin/siyin" 2>/dev/null || true

# ---------------------------------------------------------------------------
# 5. Python Virtual Environment for sidecar/text_sidecar.py
# ---------------------------------------------------------------------------
setup_python_venv() {
  local venv_dir="${APP_DIR}/venv"
  local pip_extra=()
  if [[ -n "$PIP_INDEX_URL" ]]; then
    pip_extra+=(-i "$PIP_INDEX_URL")
  fi

  if [[ ! -x "${venv_dir}/bin/python3" ]]; then
    log "Creating Python virtual environment at ${venv_dir}..."
    if ! python3 -m venv "$venv_dir" 2>/dev/null; then
      warn "python3 -m venv failed (python3-venv may be missing); attempting --without-pip fallback."
      python3 -m venv --without-pip "$venv_dir"
      curl -fsS "${CURL_ARGS[@]}" "https://bootstrap.pypa.io/get-pip.py" | "${venv_dir}/bin/python3"
    fi
  fi

  local py="${venv_dir}/bin/python3"
  local pip="${venv_dir}/bin/pip"

  if "$py" -c "import numpy, onnxruntime, pypinyin, cn2an, opencc, nltk" >/dev/null 2>&1; then
    log "Python sidecar dependencies already satisfied in ${venv_dir}."
  else
    log "Installing Python text sidecar dependencies (no PyTorch required)..."
    "$pip" install --no-cache-dir "${pip_extra[@]}" --upgrade pip >/dev/null
    local req_zh="${APP_DIR}/sidecar/frontend/requirements-zh.txt"
    if [[ -f "$req_zh" ]]; then
      if ! "$pip" install --no-cache-dir "${pip_extra[@]}" -r "$req_zh"; then
        warn "requirements-zh.txt failed (likely jieba_fast C build); falling back to pure-Python jieba..."
        "$pip" install --no-cache-dir "${pip_extra[@]}" \
          "numpy>=1.26" "onnxruntime>=1.20" pypinyin jieba cn2an OpenCC nltk
      fi
    else
      "$pip" install --no-cache-dir "${pip_extra[@]}" \
        "numpy>=1.26" "onnxruntime>=1.20" pypinyin jieba cn2an OpenCC nltk
    fi
  fi

  if [[ "$DO_MULTI_LANG" -eq 1 && -f "${APP_DIR}/sidecar/frontend/requirements-multi.txt" ]]; then
    log "Installing optional multilingual sidecar dependencies..."
    "$pip" install --no-cache-dir "${pip_extra[@]}" -r "${APP_DIR}/sidecar/frontend/requirements-multi.txt" || \
      warn "Some optional multilingual packages failed to install; Chinese/English core remains usable."
  fi

  mkdir -p "${APP_DIR}/python"
  ln -sf "$py" "${APP_DIR}/python/python3"
  log "Linked ${APP_DIR}/python/python3 -> ${py}"
}

setup_python_venv

# ---------------------------------------------------------------------------
# 6. Optional: Build Linux CPU `gsv_server` (KakaruHayate/gsv.cpp v0.1.2)
# ---------------------------------------------------------------------------
build_gsv_cpu() {
  if [[ -x "${APP_DIR}/engine/gsv_server" ]]; then
    log "Engine already present at ${APP_DIR}/engine/gsv_server (skipping build)."
    return 0
  fi

  for tool in git cmake; do
    if ! command -v "$tool" >/dev/null 2>&1; then
      err "'${tool}' is required for --build-gsv."
      exit 1
    fi
  done
  if ! command -v g++ >/dev/null 2>&1 && ! command -v clang++ >/dev/null 2>&1; then
    err "A C++ compiler (g++ or clang++) is required for --build-gsv."
    exit 1
  fi

  local build_root="${APP_DIR}/.build-gsv"
  rm -rf "$build_root"
  log "Cloning ${GSV_CPP_REPO} (${GSV_CPP_TAG})..."
  git clone --branch "$GSV_CPP_TAG" --depth 1 "$(rewrite_url "$GSV_CPP_REPO")" "$build_root"

  local gen_args=()
  if command -v ninja >/dev/null 2>&1; then
    gen_args+=(-G Ninja)
  fi

  log "Configuring gsv.cpp for Linux CPU (-DGGML_CUDA=OFF -DGGML_VULKAN=OFF -DGGML_NATIVE=ON)..."
  cmake -S "$build_root" -B "${build_root}/build" \
    "${gen_args[@]}" \
    -DCMAKE_BUILD_TYPE=Release \
    -DGGML_CUDA=OFF \
    -DGGML_VULKAN=OFF \
    -DGGML_NATIVE=ON

  local jobs="$CPU_CORES"
  # Cap parallel C++ link jobs on low-RAM cloud PCs to avoid OOM kills.
  if (( RAM_TOTAL_MB > 0 && RAM_TOTAL_MB < 4500 && jobs > 2 )); then
    jobs=2
  fi
  log "Compiling gsv_server with -j${jobs}..."
  cmake --build "${build_root}/build" --target gsv_server -j"$jobs"

  cp "${build_root}/build/bin/gsv_server" "${APP_DIR}/engine/gsv_server"
  cp -a "${build_root}/build/bin/"*.so* "${APP_DIR}/engine/" 2>/dev/null || true
  chmod +x "${APP_DIR}/engine/gsv_server"
  rm -rf "$build_root"
  log "Installed CPU gsv_server under ${APP_DIR}/engine/"
}

if [[ "$DO_BUILD_GSV" -eq 1 ]]; then
  build_gsv_cpu
fi

# ---------------------------------------------------------------------------
# 7. Optional: Download & Verify Arutoria2024/Siyin v1.1.0 Split Models
# ---------------------------------------------------------------------------
download_models() {
  if [[ -d "${APP_DIR}/models/voices/si" ]] && [[ -n "$(ls -A "${APP_DIR}/models/voices/si" 2>/dev/null)" ]]; then
    log "Models already present under ${APP_DIR}/models/voices/si (skipping download)."
    return 0
  fi

  log "Fetching Arutoria2024/Siyin ${UPSTREAM_MODEL_TAG} release metadata..."
  local rel_json=""
  if ! rel_json="$(curl -fsS "${CURL_ARGS[@]}" \
      -H "Accept: application/vnd.github+json" \
      -H "User-Agent: Siyin-Next-Setup/1.0" \
      "$UPSTREAM_MODEL_API_TAG" 2>/dev/null)"; then
    warn "Tag ${UPSTREAM_MODEL_TAG} lookup failed; falling back to latest release..."
    rel_json="$(curl -fsS "${CURL_ARGS[@]}" \
      -H "Accept: application/vnd.github+json" \
      -H "User-Agent: Siyin-Next-Setup/1.0" \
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
    err "No portable zip assets found in Arutoria2024/Siyin release ${tag}."
    exit 1
  fi

  local cache_dir="${APP_DIR}/.download-cache/${tag}"
  mkdir -p "$cache_dir"

  local sha_file="${cache_dir}/SHA256SUMS-portable.txt"
  if [[ -n "$sha_url" ]]; then
    log "Downloading SHA256SUMS-portable.txt..."
    curl -fsS "${CURL_ARGS[@]}" "$(rewrite_url "$sha_url")" -o "$sha_file" || true
  fi

  local -a part_files=()
  for i in "${!part_names[@]}"; do
    local pname="${part_names[$i]}"
    local purl
    purl="$(rewrite_url "${part_urls[$i]}")"
    local dst="${cache_dir}/${pname}"
    part_files+=("$dst")
    log "Downloading ${pname} (resumable)..."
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
          err "SHA-256 mismatch for ${pname} (expected ${expected}, got ${actual}). Corrupt part removed; re-run to resume."
          exit 1
        fi
        log "  [OK] ${pname}"
      fi
    done
  fi

  local zip_path="${part_files[0]}"
  if [[ ${#part_files[@]} -gt 1 ]]; then
    log "Combining ${#part_files[@]} split archive parts..."
    zip_path="${cache_dir}/combined.zip"
    cat "${part_files[@]}" >"$zip_path"
  fi

  log "Extracting models/ into ${APP_DIR}/models ..."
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
print(f"[siyin-cpu] Extracted {count} model files to {os.path.join(app_root, 'models')}")
PY

  rm -rf "$cache_dir"
  log "Models installed under ${APP_DIR}/models"
}

if [[ "$DO_DOWNLOAD_MODELS" -eq 1 ]]; then
  download_models
fi

# Clean temporary shallow clone if we created one
if [[ -d "${APP_DIR}/.src-siyin-next" ]]; then
  rm -rf "${APP_DIR}/.src-siyin-next"
fi

# ---------------------------------------------------------------------------
# 8. Start Siyin-Next CPU Daemon & Mint Local Read-Only Bot Token
# ---------------------------------------------------------------------------
if [[ "$DO_START" -eq 0 ]]; then
  log "Setup complete (--no-start specified)."
  log "Run manually:"
  echo "  LD_LIBRARY_PATH=\"${APP_DIR}/engine\" \"${SIYIN_BIN}\" serve --app-root \"${APP_DIR}\" --host \"${HOST}\" --port \"${PORT}\" --device cpu --autostart"
  exit 0
fi

stop_daemon

export LD_LIBRARY_PATH="${APP_DIR}/engine${LD_LIBRARY_PATH:+:${LD_LIBRARY_PATH}}"
export SIYIN_DEVICE="cpu"
export OMP_NUM_THREADS="${OMP_NUM_THREADS:-${CPU_CORES}}"
export GGML_NUM_THREADS="${GGML_NUM_THREADS:-${CPU_CORES}}"
export PYTHONIOENCODING="utf-8"

SERVE_ARGS=(
  serve
  --app-root "$APP_DIR"
  --host "$HOST"
  --port "$PORT"
  --device cpu
  --autostart
)

log "Starting Siyin-Next CPU daemon (PID file: ${PID_FILE}, log: ${LOG_FILE})..."
nohup "$SIYIN_BIN" "${SERVE_ARGS[@]}" >"$LOG_FILE" 2>&1 </dev/null &
DAEMON_PID=$!
echo "$DAEMON_PID" >"$PID_FILE"

HEALTH_URL="http://127.0.0.1:${PORT}/v1/health"
READY=0
for _ in $(seq 1 30); do
  if ! kill -0 "$DAEMON_PID" 2>/dev/null; then
    err "siyin daemon exited unexpectedly. Last 40 lines of ${LOG_FILE}:"
    tail -n 40 "$LOG_FILE" >&2 || true
    rm -f "$PID_FILE"
    exit 1
  fi
  if curl -fsS --max-time 2 "$HEALTH_URL" >/dev/null 2>&1; then
    READY=1
    break
  fi
  sleep 1
done

if [[ "$READY" -ne 1 ]]; then
  err "Timed out waiting for ${HEALTH_URL}. Check ${LOG_FILE}."
  exit 1
fi

log "Gateway is UP at http://${HOST}:${PORT} (PID ${DAEMON_PID})."
if [[ -x "${APP_DIR}/engine/gsv_server" && -d "${APP_DIR}/models/voices/si" ]]; then
  log "CPU engine (gsv_server + text_sidecar) is warming up in background (usually 15-60s on CPU)..."
else
  warn "Engine or models not yet installed. Re-run with --build-gsv --download-models to enable synthesis."
fi

# Extract admin token and mint (or reuse) a read-only local Bot client token.
CFG_PATH="${APP_DIR}/siyin.json"
if [[ -f "${APP_DIR}/services/config.json" ]]; then
  CFG_PATH="${APP_DIR}/services/config.json"
fi

BOT_TOKEN_FILE="${APP_DIR}/.bot_token"
BOT_TOKEN=""
if [[ -s "$BOT_TOKEN_FILE" ]]; then
  BOT_TOKEN="$(cat "$BOT_TOKEN_FILE")"
else
  ADMIN_TOKEN="$(python3 - "$CFG_PATH" <<'PY' 2>/dev/null || true
import json, sys
try:
    with open(sys.argv[1], "r", encoding="utf-8") as f:
        cfg = json.load(f)
    for t in cfg.get("auth", {}).get("tokens", []):
        if t.get("role") == "admin" and not t.get("revoked"):
            print(t.get("token", ""))
            sys.exit(0)
    print(cfg.get("gateway", {}).get("token", ""))
except Exception:
    pass
PY
)"
  if [[ -n "$ADMIN_TOKEN" ]]; then
    MINT_JSON="$(curl -fsS --max-time 5 -X POST "http://127.0.0.1:${PORT}/api/v1/admin/tokens" \
      -H "Authorization: Bearer ${ADMIN_TOKEN}" \
      -H "Content-Type: application/json" \
      -d '{"name":"GrokBot-Local-CPU","role":"client"}' 2>/dev/null || true)"
    BOT_TOKEN="$(python3 - <<'PY' <<<"$MINT_JSON" 2>/dev/null || true
import json, sys
try:
    d = json.loads(sys.stdin.read())
    print(d.get("token", ""))
except Exception:
    pass
PY
)"
    if [[ -n "$BOT_TOKEN" ]]; then
      umask 077
      printf '%s\n' "$BOT_TOKEN" >"$BOT_TOKEN_FILE"
    fi
  fi
fi

DISPLAY_TOKEN="${BOT_TOKEN:-<your_siyin_cli_token>}"

cat <<EOF

============================================================
 Siyin-Next Local CPU Daemon Ready!
------------------------------------------------------------
 PID       : ${DAEMON_PID} (${PID_FILE})
 Log       : ${LOG_FILE}
 Health    : http://127.0.0.1:${PORT}/v1/health
 Web UI    : http://127.0.0.1:${PORT}/web/
 Bot Token : saved in ${BOT_TOKEN_FILE} (chmod 600)
 Stop Cmd  : $0 --dir "${APP_DIR}" --stop
============================================================

Ready-to-paste Grok Bot Local CPU SKILL.md snippet (zero tunnel, 24/7):
------------------------------------------------------------
---
name: siyin-local-cpu-voice
description: 使用运行在 Grok Bot 本机云电脑上的「祀音 (Siyin-Next)」CPU 引擎合成「祀 (si)」中文/中英混合语音消息（零穿透、24/7 常驻）。
---

# 祀音 (Siyin-Next) 云电脑本机 CPU 语音技能

- 网关地址：\`http://127.0.0.1:${PORT}\`（本机回环，无需隧道）
- 只读 Token 文件：\`${BOT_TOKEN_FILE}\`（切勿在聊天中泄露 Token 内容）
- CPU 推理耗时：5 秒语音约 15-40 秒，务必保留 \`--max-time 180\`，单次建议 15~200 字。
- 角色扮演时先剥离 \`*动作*\` 与括号旁白，仅传出口台词（语速：低语 0.82 / 日常 0.88 / 轻快 0.95）。

\`\`\`bash
SIYIN_API_KEY="\$(cat "${BOT_TOKEN_FILE}")"
curl -fsS --max-time 180 -X POST "http://127.0.0.1:${PORT}/v1/audio/speech" \\
  -H "Authorization: Bearer \${SIYIN_API_KEY}" \\
  -H "Content-Type: application/json" \\
  -d '{"model":"siyin-v5turbo","voice":"si","response_format":"mp3","speed":0.88,"input":"这里替换成要朗读的纯口语文本"}' \\
  -o /tmp/siyin_voice.mp3
\`\`\`
------------------------------------------------------------
(Read-only Bot Token value: ${DISPLAY_TOKEN})
EOF
