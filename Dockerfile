# syntax=docker/dockerfile:1

ARG GO_IMAGE=golang:1.27-bookworm
ARG BASE_IMAGE=debian:bookworm-slim
ARG GSV_BUILDER_IMAGE=debian:bookworm-slim

# ---------------------------------------------------------------------------
# Stage 1: Build static Linux `siyin` CLI + embedded Web Control Panel
# ---------------------------------------------------------------------------
FROM ${GO_IMAGE} AS builder

ARG SIYIN_VERSION=dev
ARG SIYIN_COMMIT=docker
ARG GOPROXY=https://proxy.golang.org,direct

ENV CGO_ENABLED=0 \
    GOOS=linux \
    GOTOOLCHAIN=auto \
    GOPROXY=${GOPROXY}

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ ./cmd/
COPY internal/ ./internal/

RUN BUILD_TIME="$(date -u +%Y-%m-%dT%H:%M:%SZ)" && \
    go build -trimpath \
      -ldflags="-s -w -X github.com/VOfficial404/Siyin-Next/internal/version.Version=${SIYIN_VERSION} -X github.com/VOfficial404/Siyin-Next/internal/version.Commit=${SIYIN_COMMIT} -X github.com/VOfficial404/Siyin-Next/internal/version.BuildTime=${BUILD_TIME}" \
      -o /out/siyin ./cmd/siyin

# ---------------------------------------------------------------------------
# Stage 2: Optional gsv.cpp inference engine builder (skipped when BUILD_GSV_CPP=0)
# ---------------------------------------------------------------------------
FROM ${GSV_BUILDER_IMAGE} AS gsv-builder

ARG BUILD_GSV_CPP=0
ARG GSV_BACKEND=cpu
ARG GSV_REPO=https://github.com/KakaruHayate/gsv.cpp.git
ARG GSV_REF=v0.1.2
ARG GSV_CUDA_ARCHITECTURES="75;80;86;89;90"

ENV DEBIAN_FRONTEND=noninteractive

RUN mkdir -p /opt/siyin-engine && \
    if [ "${BUILD_GSV_CPP}" = "1" ]; then \
      set -eux; \
      apt-get update; \
      EXTRA_PKGS=""; \
      if [ "${GSV_BACKEND}" = "vulkan" ]; then \
        EXTRA_PKGS="libvulkan-dev glslc"; \
      fi; \
      apt-get install -y --no-install-recommends \
        build-essential cmake ninja-build git ca-certificates ${EXTRA_PKGS}; \
      rm -rf /var/lib/apt/lists/*; \
      if [ -n "${GSV_REF}" ]; then \
        git clone --branch "${GSV_REF}" --depth 1 "${GSV_REPO}" /tmp/gsv.cpp; \
      else \
        git clone --depth 1 "${GSV_REPO}" /tmp/gsv.cpp; \
      fi; \
      CMAKE_FLAGS="-DCMAKE_BUILD_TYPE=Release"; \
      case "${GSV_BACKEND}" in \
        cuda) \
          CMAKE_FLAGS="${CMAKE_FLAGS} -DGGML_CUDA=ON -DCMAKE_CUDA_ARCHITECTURES=${GSV_CUDA_ARCHITECTURES}" \
          ;; \
        vulkan) \
          CMAKE_FLAGS="${CMAKE_FLAGS} -DGGML_VULKAN=ON" \
          ;; \
        cpu|*) \
          ;; \
      esac; \
      cmake -S /tmp/gsv.cpp -B /tmp/gsv.cpp/build -G Ninja ${CMAKE_FLAGS}; \
      cmake --build /tmp/gsv.cpp/build --target gsv_server -j"$(nproc)"; \
      cp /tmp/gsv.cpp/build/bin/gsv_server /opt/siyin-engine/; \
      cp -a /tmp/gsv.cpp/build/bin/*.so* /opt/siyin-engine/ 2>/dev/null || true; \
      chmod +x /opt/siyin-engine/gsv_server; \
      rm -rf /tmp/gsv.cpp; \
    fi

# ---------------------------------------------------------------------------
# Stage 3: Minimal runtime image (Debian slim by default; CUDA runtime via BASE_IMAGE)
# ---------------------------------------------------------------------------
FROM ${BASE_IMAGE} AS runtime

ARG INSTALL_SIDECAR_DEPS=0
ARG PIP_INDEX_URL=""

ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update && \
    apt-get install -y --no-install-recommends \
      ffmpeg \
      python3 \
      python3-pip \
      python3-venv \
      ca-certificates \
      curl && \
    rm -rf /var/lib/apt/lists/*

WORKDIR /app

COPY --from=builder /out/siyin /usr/local/bin/siyin
COPY --from=gsv-builder /opt/siyin-engine/ /app/engine/
COPY sidecar/ /app/sidecar/
COPY upstream/ /app/upstream/
COPY scripts/setup-unix.sh /app/scripts/setup-unix.sh
COPY docker/entrypoint.sh /usr/local/bin/entrypoint.sh

RUN chmod +x /usr/local/bin/siyin /usr/local/bin/entrypoint.sh /app/scripts/setup-unix.sh && \
    if [ "${INSTALL_SIDECAR_DEPS}" = "1" ] || [ "${INSTALL_SIDECAR_DEPS}" = "zh" ] || [ "${INSTALL_SIDECAR_DEPS}" = "multi" ]; then \
      python3 -m venv /opt/siyin-venv && \
      PIP_EXTRA=""; \
      if [ -n "${PIP_INDEX_URL}" ]; then PIP_EXTRA="-i ${PIP_INDEX_URL}"; fi; \
      /opt/siyin-venv/bin/pip install --no-cache-dir ${PIP_EXTRA} --upgrade pip && \
      (/opt/siyin-venv/bin/pip install --no-cache-dir ${PIP_EXTRA} -r /app/sidecar/frontend/requirements-zh.txt || \
       /opt/siyin-venv/bin/pip install --no-cache-dir ${PIP_EXTRA} "numpy>=1.26" "onnxruntime>=1.20" pypinyin jieba cn2an OpenCC nltk) && \
      if [ "${INSTALL_SIDECAR_DEPS}" = "multi" ]; then \
        /opt/siyin-venv/bin/pip install --no-cache-dir ${PIP_EXTRA} -r /app/sidecar/frontend/requirements-multi.txt; \
      fi; \
    fi

ENV SIYIN_APP_ROOT=/data \
    SIYIN_ALLOW_REMOTE_ADMIN=1 \
    SIYIN_HOST=0.0.0.0 \
    SIYIN_PORT=9881 \
    SIYIN_AUTOSTART=auto \
    SIYIN_AUTO_DOWNLOAD_MODELS=0 \
    PYTHONIOENCODING=utf-8 \
    PATH="/opt/siyin-venv/bin:${PATH}" \
    LD_LIBRARY_PATH="/data/engine:/app/engine"

VOLUME ["/data"]
EXPOSE 9881 9890

HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
  CMD curl -fsS "http://127.0.0.1:${SIYIN_PORT:-9881}/v1/health" >/dev/null || exit 1

ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
