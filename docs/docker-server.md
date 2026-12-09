# Linux 服务器与 Docker 部署指南

> **非官方二改与部署责任提示**：Siyin-Next 是基于 [Arutoria2024/Siyin](https://github.com/Arutoria2024/Siyin)（MIT）的非官方社区二改项目，本指南仅涵盖二改版 Go 控制面、内嵌 Web 控制台与 Docker/Linux 部署脚本；上游模型权重与 `gsv.cpp` 引擎版权归原作者所有。开启 `--allow-remote-admin`、公网反代或托管 API Token 的安全与费用风险由部署者自行承担，详见 [README.md 免责声明](../README.md#disclaimer)。

本文面向无桌面环境的 Linux 服务器、家用 NAS、GPU 宿主机与云主机，提供 **裸机单文件 CLI** 与 **Docker Compose（含 NVIDIA GPU 叠加层）** 两种部署方式。部署完成后可通过内置的 **Web 控制台（`/web/`）** 在任意浏览器完成合成试听、作品库管理、Token 签发与版本更新检查；如需为已有角色扮演（RP）Bot 挂载零侵入发语音能力，部署完成后可继续参阅 [角色扮演零侵入发语音辅助指南](roleplay-guide.md)。

---

## 一、Linux 裸机部署（单文件 CLI）

适合直接运行在已有 Python / FFmpeg / GPU 环境的 Linux 宿主机。

### 1. 获取 `siyin` 二进制

- 从 [GitHub Releases](https://github.com/VOfficial404/Siyin-Next/releases) 下载 `siyin-linux-amd64`，赋予执行权限：
  ```bash
  chmod +x siyin-linux-amd64
  sudo mv siyin-linux-amd64 /usr/local/bin/siyin
  ```
- 或在 Go 1.27+ 环境下从源码编译：
  ```bash
  CGO_ENABLED=0 GOOS=linux go build -trimpath -o /usr/local/bin/siyin ./cmd/siyin
  ```

### 2. 准备模型、侧车与推理引擎

```bash
# 下载上游模型权重到指定目录（国内可加 --mirror https://ghfast.top/ 或 --proxy http://127.0.0.1:7890）
./scripts/setup-unix.sh --download-models --app-root /srv/siyin

# 按脚本提示编译 gsv_server 并安装 sidecar 依赖，最后自检环境
siyin doctor --app-root /srv/siyin
```

### 3. 启动服务端（开启远程管理）

```bash
export SIYIN_ADMIN_TOKEN="siyin_adm_请替换为随机长密钥"

siyin serve \
  --app-root /srv/siyin \
  --host 0.0.0.0 \
  --port 9881 \
  --allow-remote-admin \
  --autostart
```

> 说明：桌面端默认仅允许本机回环（`127.0.0.1`）访问管理接口；服务器场景必须显式传入 `--allow-remote-admin`（或环境变量 `SIYIN_ALLOW_REMOTE_ADMIN=1`），并在公网场景下搭配 HTTPS 反代与强随机 `admin` Token。

如需持久化后台运行，可创建 `/etc/systemd/system/siyin.service`：

```ini
[Unit]
Description=Siyin-Next TTS Gateway
After=network-online.target

[Service]
Type=simple
WorkingDirectory=/srv/siyin
Environment=SIYIN_APP_ROOT=/srv/siyin
Environment=SIYIN_ALLOW_REMOTE_ADMIN=1
Environment=SIYIN_ADMIN_TOKEN=siyin_adm_请替换为随机长密钥
ExecStart=/usr/local/bin/siyin serve --host 0.0.0.0 --port 9881 --allow-remote-admin --autostart
Restart=on-failure
RestartSec=3

[Install]
WantedBy=multi-user.target
```

---

## 二、Docker Compose 快速部署

### 1. 默认启动（轻量构建 / 挂载预编译引擎或远端 GPU 引擎）

默认构建不编译 `gsv.cpp`（`BUILD_GSV_CPP=0`），构建速度快、体积小，适合：
- 宿主机已将 Linux 版 `gsv_server` 与 `models/` 放入 `./data/engine` 和 `./data/models`；或
- 网关部署在云主机，通过 `SIYIN_EXTERNAL_BACKEND_URL` 指向内网 / 另一台 GPU 主机的 `gsv_server`。

```bash
# 建议先配置自定义管理员密钥（也可留空让容器首次启动自动生成）
export SIYIN_ADMIN_TOKEN="siyin_adm_$(openssl rand -hex 24)"

# 构建并后台启动
docker compose up -d --build

# 查看启动日志与健康状态
docker compose logs -f siyin
```

### 2. NVIDIA GPU 服务器一键构建部署（CUDA 叠加层）

前提：宿主机已安装 NVIDIA 显卡驱动与 [NVIDIA Container Toolkit](https://docs.nvidia.com/datacenter/cloud-native/container-toolkit/latest/install-guide.html)。

```bash
docker compose -f docker-compose.yml -f docker-compose.gpu.yml up -d --build
```

`docker-compose.gpu.yml` 会自动：
1. 切换到 `nvidia/cuda:12.4.1-devel-ubuntu22.04` 编译 `gsv_server`（`-DGGML_CUDA=ON`）；
2. 使用 `nvidia/cuda:12.4.1-runtime-ubuntu22.04` 作为运行时镜像并安装中文文本前端依赖；
3. 注入宿主机 GPU 设备并设置 `SIYIN_ENGINE_DEVICE=cuda`。

如需国内镜像加速构建或首次自动下载模型：

```bash
GOPROXY=https://goproxy.cn,direct \
PIP_INDEX_URL=https://pypi.tuna.tsinghua.edu.cn/simple \
SIYIN_AUTO_DOWNLOAD_MODELS=1 \
SIYIN_MIRROR_PREFIX=https://ghfast.top/ \
docker compose -f docker-compose.yml -f docker-compose.gpu.yml up -d --build
```

### 3. 常用环境变量与持久化目录

持久化目录挂载为 `./data -> /data`：
- `./data/siyin.json`：服务配置与分级 Token（权限 `0600`）
- `./data/models/`：GGUF 模型、角色音色（如 `voices/si/`）与前端词典
- `./data/engine/`：Linux 版 `gsv_server` 及 `libggml*.so`
- `./data/out/workbench/`：SQLite 作品库与生成音频

| 环境变量 | 默认值 | 说明 |
|---|---|---|
| `SIYIN_ADMIN_TOKEN` | 自动生成 | 管理员主密钥（用于登录 Web 控制台与管理接口） |
| `SIYIN_ALLOW_REMOTE_ADMIN` | `1` | 容器内默认开启 `--allow-remote-admin` |
| `SIYIN_AUTO_DOWNLOAD_MODELS` | `0` | 设为 `1` 时若缺失 `/data/models/voices/si`，启动前自动下载上游模型 |
| `SIYIN_MIRROR_PREFIX` | 空 | 下载模型的 GitHub 镜像前缀（如 `https://ghfast.top/`） |
| `SIYIN_EXTERNAL_BACKEND_URL` | 空 | 远端 `gsv_server` 地址（如 `http://192.168.1.50:9880`），配置后自动写入 `engine.host/port` |
| `SIYIN_AUTOSTART` | `auto` | `auto` 检测到 `/data/engine/gsv_server` 时自动 `--autostart`，否则仅启动网关确保 Web 控制台可用；可设为 `1`/`0` 强制开关 |
| `HTTP_PROXY` / `HTTPS_PROXY` | 空 | 模型下载与 GitHub 更新检查代理 |

---

## 三、打开 Web 控制台与 Token 登录

1. 浏览器访问：
   ```text
   http://<服务器IP>:9881/web/
   ```
   （直接访问 `http://<服务器IP>:9881/` 在浏览器中也会自动跳转到 `/web/`。）
2. 若启动时未指定 `SIYIN_ADMIN_TOKEN`，可通过以下命令查看自动生成的管理员 Token：
   ```bash
   docker compose exec siyin cat /data/siyin.json
   ```
3. 在 Web 控制台右上角粘贴 `admin` Token 登录。
4. **安全建议**：接入 **AstrBot / Meta Muse / Grok Bot / 移动端 App** 时，请在控制台「连接与密钥」页（或执行 `docker compose exec siyin siyin config create-token --name "GrokBot" --role client`）签发独立的 **`client` 角色 Token**，不要直接分发 `admin` Token。

---

## 四、HTTPS 反向代理（面向 Grok Bot / Meta Muse 等公网接入）

Grok Bot、Meta Muse、外部 Webhook 与浏览器 Web 端通常要求有效 **HTTPS** 证书。推荐以下任一方案：

### 方案 A：Caddy（自动申请 Let's Encrypt 证书，推荐）

```caddyfile
tts.example.com {
    reverse_proxy 127.0.0.1:9881 {
        flush_interval -1
    }
}
```

### 方案 B：Nginx（注意关闭缓冲以保证流式音频低延迟）

```nginx
server {
    listen 443 ssl http2;
    server_name tts.example.com;

    ssl_certificate     /etc/letsencrypt/live/tts.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/tts.example.com/privkey.pem;

    location / {
        proxy_pass http://127.0.0.1:9881;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_buffering off;
        proxy_read_timeout 300s;
    }
}
```

### 方案 C：零公网 IP 穿透（Cloudflare Tunnel / Tailscale Funnel）

- **Cloudflare Tunnel**：
  ```bash
  cloudflared tunnel --url http://127.0.0.1:9881
  ```
  生产环境建议在 Cloudflare Zero Trust 后台绑定固定域名指向 `http://127.0.0.1:9881`。
- **Tailscale Funnel**：
  ```bash
  tailscale funnel --bg 9881
  ```

> 提示：通过本机反向代理转发请求时，可在 `/data/siyin.json` 的 `network.trusted_proxies` 中填入 `["127.0.0.1", "::1"]`（或反代容器 IP），以便正确识别真实来源 IP 并实施按 IP 并发限流。

---

## 五、检查与升级新版本

当 GitHub Releases 发布新版本时，Web 控制台与桌面端都会给出温和的更新提示，也可随时在终端检查与升级：

### 1. 裸机 CLI 检查与升级

```bash
# 仅检查是否有新版本（可配合定时任务）
siyin update --check

# 查看最新版本说明与下载地址
siyin update
```

下载对应平台的最新 `siyin-linux-amd64` 覆盖 `/usr/local/bin/siyin` 后重启服务（`sudo systemctl restart siyin`）即可。

### 2. Docker Compose 升级

- 若使用远程镜像仓库（如 GHCR / 私有 Registry）：
  ```bash
  docker compose pull && docker compose up -d
  ```
- 若从本地 Git 仓库构建：
  ```bash
  git pull
  # 默认模式
  docker compose up -d --build
  # GPU 叠加层模式
  docker compose -f docker-compose.yml -f docker-compose.gpu.yml up -d --build
  ```

由于配置、Token、模型与 SQLite 作品库均保存在宿主机 `./data` 卷中，升级容器不会丢失任何数据。
