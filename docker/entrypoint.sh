#!/usr/bin/env bash
set -euo pipefail

# Allow direct CLI subcommand invocation (e.g. `docker compose run --rm siyin doctor`).
if [ "$#" -gt 0 ]; then
  case "$1" in
    serve|speak|tts|mcp|tasks|status|doctor|setup|sync|config|update|version|help|-v|--version|-h|--help)
      exec /usr/local/bin/siyin "$@"
      ;;
  esac
fi

APP_ROOT="${SIYIN_APP_ROOT:-/data}"
HOST="${SIYIN_HOST:-0.0.0.0}"
PORT="${SIYIN_PORT:-9881}"
ALLOW_REMOTE_ADMIN="${SIYIN_ALLOW_REMOTE_ADMIN:-1}"
AUTO_DOWNLOAD="${SIYIN_AUTO_DOWNLOAD_MODELS:-0}"
AUTOSTART_MODE="${SIYIN_AUTOSTART:-auto}"
EXTERNAL_BACKEND_URL="${SIYIN_EXTERNAL_BACKEND_URL:-}"
ENGINE_DEVICE="${SIYIN_ENGINE_DEVICE:-}"
LAN_ENABLED="${SIYIN_LAN:-0}"
LAN_PORT="${SIYIN_LAN_PORT:-9890}"

is_truthy() {
  case "$(printf '%s' "${1:-}" | tr '[:upper:]' '[:lower:]')" in
    1|true|yes|on) return 0 ;;
    *) return 1 ;;
  esac
}

is_falsy() {
  case "$(printf '%s' "${1:-}" | tr '[:upper:]' '[:lower:]')" in
    0|false|no|off) return 0 ;;
    *) return 1 ;;
  esac
}

# 1. Ensure persistent /data layout exists.
mkdir -p \
  "${APP_ROOT}/models/voices" \
  "${APP_ROOT}/engine" \
  "${APP_ROOT}/out/workbench"

# Link or populate /app/sidecar into $APP_ROOT/sidecar if missing.
if [ ! -f "${APP_ROOT}/sidecar/text_sidecar.py" ] && [ -f /app/sidecar/text_sidecar.py ]; then
  if [ ! -e "${APP_ROOT}/sidecar" ]; then
    ln -s /app/sidecar "${APP_ROOT}/sidecar"
  elif [ -d "${APP_ROOT}/sidecar" ]; then
    cp -rn /app/sidecar/. "${APP_ROOT}/sidecar/" 2>/dev/null || true
  fi
fi

# Link /app/upstream manifest catalog if missing.
if [ ! -e "${APP_ROOT}/upstream" ] && [ -d /app/upstream ]; then
  ln -s /app/upstream "${APP_ROOT}/upstream"
fi

# Link image-built gsv_server + ggml shared libraries when user did not mount custom binaries.
if [ -x /app/engine/gsv_server ] && [ ! -e "${APP_ROOT}/engine/gsv_server" ]; then
  for item in /app/engine/*; do
    [ -e "${item}" ] || continue
    base="$(basename "${item}")"
    if [ ! -e "${APP_ROOT}/engine/${base}" ]; then
      ln -s "${item}" "${APP_ROOT}/engine/${base}"
    fi
  done
fi

# Link container Python sidecar venv if built into image and not overridden under /data/python.
if [ -x /opt/siyin-venv/bin/python3 ] && [ ! -e "${APP_ROOT}/python/python3" ]; then
  mkdir -p "${APP_ROOT}/python"
  ln -sf /opt/siyin-venv/bin/python3 "${APP_ROOT}/python/python3"
fi

export LD_LIBRARY_PATH="${APP_ROOT}/engine:/app/engine${LD_LIBRARY_PATH:+:${LD_LIBRARY_PATH}}"

# Determine effective config path (preserving upstream services/config.json if present).
if [ -n "${SIYIN_CONFIG:-}" ]; then
  CFG_PATH="${SIYIN_CONFIG}"
elif [ -f "${APP_ROOT}/services/config.json" ]; then
  CFG_PATH="${APP_ROOT}/services/config.json"
else
  CFG_PATH="${APP_ROOT}/siyin.json"
fi

# 2. Optional automatic model download when SIYIN_AUTO_DOWNLOAD_MODELS=1.
if is_truthy "${AUTO_DOWNLOAD}"; then
  if [ ! -d "${APP_ROOT}/models/voices/si" ] || [ -z "$(ls -A "${APP_ROOT}/models/voices/si" 2>/dev/null)" ]; then
    echo "[entrypoint] SIYIN_AUTO_DOWNLOAD_MODELS=1: models/voices/si missing; downloading upstream models..."
    if [ -x /app/scripts/setup-unix.sh ]; then
      DL_ARGS=(--download-models --app-root "${APP_ROOT}")
      if [ -n "${SIYIN_MIRROR_PREFIX:-}" ]; then
        DL_ARGS+=(--mirror "${SIYIN_MIRROR_PREFIX}")
      fi
      PROXY_VAL="${SIYIN_PROXY_URL:-${HTTPS_PROXY:-${HTTP_PROXY:-${https_proxy:-${http_proxy:-}}}}}"
      if [ -n "${PROXY_VAL}" ]; then
        DL_ARGS+=(--proxy "${PROXY_VAL}")
      fi
      if ! /app/scripts/setup-unix.sh "${DL_ARGS[@]}"; then
        echo "[entrypoint] [warn] Model download did not complete; starting gateway anyway so Web Control Panel remains reachable." >&2
      fi
    else
      if ! /usr/local/bin/siyin setup --app-root "${APP_ROOT}"; then
        echo "[entrypoint] [warn] siyin setup did not complete; starting gateway anyway so Web Control Panel remains reachable." >&2
      fi
    fi
  else
    echo "[entrypoint] Models already present under ${APP_ROOT}/models/voices/si; skipping download."
  fi
fi

# 3. Optional external gsv_server backend URL / device override in config JSON.
if [ -n "${EXTERNAL_BACKEND_URL}" ] || [ -n "${ENGINE_DEVICE}" ]; then
  python3 - "${CFG_PATH}" "${EXTERNAL_BACKEND_URL}" "${ENGINE_DEVICE}" <<'PY'
import json, os, sys
from urllib.parse import urlparse

cfg_path, ext_url, eng_dev = sys.argv[1], sys.argv[2].strip(), sys.argv[3].strip()
data = {}
if os.path.exists(cfg_path):
    try:
        with open(cfg_path, "r", encoding="utf-8") as f:
            loaded = json.load(f)
            if isinstance(loaded, dict):
                data = loaded
    except Exception as exc:
        print(f"[entrypoint] [warn] Failed to parse existing {cfg_path}: {exc}", file=sys.stderr)
        sys.exit(0)

engine = data.setdefault("engine", {})
if not isinstance(engine, dict):
    engine = {}
    data["engine"] = engine

changed = False
if ext_url:
    raw = ext_url if "://" in ext_url else f"http://{ext_url}"
    parsed = urlparse(raw)
    if parsed.hostname:
        engine["host"] = parsed.hostname
        engine["port"] = parsed.port or (443 if parsed.scheme == "https" else 9880)
        changed = True
        print(f"[entrypoint] Configured external gsv_server backend: {engine['host']}:{engine['port']}")
    else:
        print(f"[entrypoint] [warn] Invalid SIYIN_EXTERNAL_BACKEND_URL={ext_url!r}; ignoring.", file=sys.stderr)

if eng_dev:
    engine["device"] = eng_dev
    changed = True
    print(f"[entrypoint] Configured engine.device={eng_dev}")

if changed:
    os.makedirs(os.path.dirname(os.path.abspath(cfg_path)), exist_ok=True)
    tmp_path = cfg_path + ".tmp"
    with open(tmp_path, "w", encoding="utf-8") as f:
        json.dump(data, f, ensure_ascii=False, indent=2)
        f.write("\n")
    os.chmod(tmp_path, 0o600)
    os.replace(tmp_path, cfg_path)
PY
fi

# 4. Build `siyin serve` arguments.
SERVE_ARGS=(serve --app-root "${APP_ROOT}" --host "${HOST}" --port "${PORT}")

if [ -n "${SIYIN_CONFIG:-}" ]; then
  SERVE_ARGS+=(--config "${SIYIN_CONFIG}")
fi

REMOTE_ADMIN_LABEL="disabled"
if is_truthy "${ALLOW_REMOTE_ADMIN}"; then
  SERVE_ARGS+=(--allow-remote-admin)
  REMOTE_ADMIN_LABEL="enabled (--allow-remote-admin)"
fi

if is_truthy "${LAN_ENABLED}"; then
  SERVE_ARGS+=(--lan --lan-port "${LAN_PORT}")
fi

ENGINE_STATUS=""
if is_truthy "${AUTOSTART_MODE}"; then
  SERVE_ARGS+=(--autostart)
  ENGINE_STATUS="autostart forced (SIYIN_AUTOSTART=${AUTOSTART_MODE})"
elif is_falsy "${AUTOSTART_MODE}"; then
  ENGINE_STATUS="autostart disabled (SIYIN_AUTOSTART=${AUTOSTART_MODE})"
elif [ -n "${EXTERNAL_BACKEND_URL}" ]; then
  ENGINE_STATUS="external backend (${EXTERNAL_BACKEND_URL})"
elif [ -x "${APP_ROOT}/engine/gsv_server" ]; then
  SERVE_ARGS+=(--autostart)
  ENGINE_STATUS="autostart enabled (${APP_ROOT}/engine/gsv_server detected)"
else
  ENGINE_STATUS="gateway-only (no ${APP_ROOT}/engine/gsv_server; Web Control Panel ready)"
fi

# Append any extra user flags passed to container CMD.
if [ "$#" -gt 0 ]; then
  SERVE_ARGS+=("$@")
fi

# 5. Print clean startup banner (never printing secret token values).
DISPLAY_HOST="${HOST}"
if [ "${DISPLAY_HOST}" = "0.0.0.0" ] || [ "${DISPLAY_HOST}" = "::" ]; then
  DISPLAY_HOST="<server-host>"
fi

echo "============================================================"
echo " Siyin-Next (祀音) Docker Server"
echo "------------------------------------------------------------"
echo " Web Control Panel : http://${DISPLAY_HOST}:${PORT}/web/"
echo " OpenAI TTS API    : http://${DISPLAY_HOST}:${PORT}/v1/audio/speech"
echo " GPT-SoVITS v2 API : http://${DISPLAY_HOST}:${PORT}/tts"
echo " Streamable MCP    : http://${DISPLAY_HOST}:${PORT}/mcp"
echo " Health Check      : http://127.0.0.1:${PORT}/v1/health"
echo "------------------------------------------------------------"
echo " App Root          : ${APP_ROOT}"
echo " Config File       : ${CFG_PATH}"
echo " Remote Admin      : ${REMOTE_ADMIN_LABEL}"
echo " Inference Engine  : ${ENGINE_STATUS}"
if [ -n "${SIYIN_ADMIN_TOKEN:-}" ]; then
  echo " Admin Token       : configured via SIYIN_ADMIN_TOKEN env"
else
  echo " Admin Token       : auto-managed in ${CFG_PATH} (check logs or file)"
fi
echo "============================================================"

exec /usr/local/bin/siyin "${SERVE_ARGS[@]}"
