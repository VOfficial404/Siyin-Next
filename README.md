# Siyin-Next · 祀音（跨平台重构版）

> **上游出处声明**：本项目衍生并重构自开源项目 **[Arutoria2024/Siyin（祀音）](https://github.com/Arutoria2024/Siyin)**（MIT License），在其本地语音工作台的产品设计、参数调优（角色「祀」/ `si` 默认语速 `0.88`、采样步数 `4`）、后处理规范与 `gsv.cpp` / `GPT-SoVITS` 集成方案基础上，使用 **Go 1.27 + [MyGo](https://mygo.run/) 纯 Go Native UI** 全面重构为跨五端、支持 CLI 与多协议 Bot 接入的新一代版本。

[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go)](https://go.dev/)
[![UI](https://img.shields.io/badge/UI-MyGo%20Native%20UI-46786B)](https://mygo.run/)
[![Platforms](https://img.shields.io/badge/Platforms-Win%20%7C%20macOS%20%7C%20Linux%20%7C%20Android%20%7C%20iOS%20%7C%20Web-2f6f4f)](#跨平台构建)
[![License](https://img.shields.io/badge/License-MIT-46786B)](LICENSE)

---

## ✨ 相对原版的核心优化

1. **C/S 解耦 + 桌面本地托管，覆盖五端与浏览器**
   - 客户端使用 **MyGo 纯 Go Native UI（GPU 绘制、零 WebView、无 CGO）** 编写，自适应桌面宽屏（侧边栏 + 系统托盘、平台原生 CJK 字体、自动亮暗主题）与移动端窄屏（底部导航栏），同源编译支持 **Windows / macOS / Linux / Android / iOS / WebAssembly**。
   - Windows 桌面端通过纯 Go 脚本 `scripts/gen_ico_from_logo.go` 从官方 Logo 生成 7 尺寸（`16`–`256px`）高可见度任务栏图标，桌面端与 Web 端均提供非侵入式 **GitHub Release 新版本轻提醒**（顶栏胶囊 + 设置页更新卡片，固定绑定官方仓库 `Arutoria2024/Siyin-Next`，支持忽略指定版本）。
   - 音频播放采用 MyGo 内置跨平台 `mygo/audio`，支持实时流式 PCM 试听、作品回放与原生保存对话框导出。
   - 桌面端自动内嵌/托管本地服务端与推理进程，支持 Windows 单实例防多开（自动唤起已有窗口）；默认数据目录遵循系统 AppData 规范（Windows `%LocalAppData%\Siyin-Next`、macOS `~/Library/Application Support/Siyin-Next`、Linux `~/.local/share/siyin-next`），在可执行文件同级放置 `portable.flag` 可切换便携模式（`<exeDir>/data`），亦可通过 `SIYIN_APP_ROOT` 覆盖。
   - 内置一键下载运行时并支持自定义镜像前缀 / HTTP 代理加速（如 `https://ghfast.top/`、`http://127.0.0.1:7890`），Bot 向导集成 Windows 防火墙一键放行局域网规则（附可复制管理员 PowerShell 命令回退）。
2. **Go 统一重写控制面 + 零依赖内嵌 Web 控制台 + 单文件跨平台 CLI (`siyin`)**
   - 网关、SQLite 作品库、进程托管、双模 MCP、版本更新检测（`internal/version` + `internal/update`）与 CLI 统一为纯 Go 代码（仅保留 `gsv.cpp` C++ 引擎与 Python `sidecar/` 文本前端）。
   - 内嵌零外部 CDN 依赖的 **Server Web Control Panel（`/web/`）**，支持语音合成、作品库播放/导出、Bot 接入向导、GPU 监控、Token 管理与 GitHub 更新检查；浏览器访问根路径 `/` 自动跳转 `/web/`，API 客户端保持 JSON 发现响应不变。
   - 提供完整 CLI：`siyin serve / setup / speak / mcp / tasks / status / doctor / sync / update / config`，支持管道输入、终端实时流式播放、**无 GPU 自动回退 CPU 推理**（`--device auto|cpu|vulkan|cuda` / `SIYIN_DEVICE`，内置 10 分钟 CPU 合成超时兜底）与服务器 Docker / Cloud PC / Google Colab GPU 一键部署。
3. **全面兼容 AI Bot 与 Agent 生态（AstrBot / Muse / Grok Bot / Claude / Cursor）**
   - **OpenAI TTS 兼容**：`POST /v1/audio/speech`（`mp3`/`opus`/`wav`/`pcm`/`flac`/`aac`，自动映射 `alloy` 等占位音色到 `si`）与 `GET /v1/models`。
   - **GPT-SoVITS API v2 兼容**：`GET/POST /tts`。
   - **祀音原生 / ElevenLabs 风格流式接口**：`POST /v1/text-to-speech/{voice}/stream`（兼容 `xi-api-key` 与 `pcm_24000`）、`POST /v1/tts`、`POST /v1/tts/stream`。
   - **双模 MCP**：本地 `siyin mcp`（stdio）+ 远程 `POST /mcp`（Streamable HTTP），完整保留 7 个工具。
4. **核心质量与安全修复**
   - **修复 48k→24k 混叠失真**：用 63-tap Blackman-sinc 低通抗混叠 FIR 重采样器替代原版无滤波线性抽取，同时修复原版结尾淡出方向反转的 Bug。
   - **修复局域网权限越权 + 角色分级多 Token**：严格分离 `admin`（默认仅本机回环可启停服务、修改参考音频/参数/网络/密钥；无头 Linux/Docker 服务器可显式传入 `--allow-remote-admin` 配合强 Admin Token 开启远程管理）与 `client`（可为 AstrBot / Muse / Grok Bot / 手机端分别签发独立 Token 并随时吊销），支持可信反代白名单（防 `X-Forwarded-For` 伪造）与可选 TLS。
   - **修复作品库扫描与导出阻塞**：列表查询与队列轮询不再读取 50 万字全文，导出操作不阻塞正在合成的任务。

---

## 🧱 架构总览

```text
  MyGo Native UI 客户端 (Win / macOS / Linux / Android / iOS / WASM)
  siyin CLI (speak / tasks / status / mcp)
  AstrBot / Muse / Grok Bot / AI Agents
                      │
          OpenAI TTS / GPT-SoVITS v2 / Native Stream / Workbench API / HTTP MCP
                      ▼
       ┌─────────────────────────────────────────────┐
       │  Siyin-Next Go 控制面 (gateway + workbench) │
       │  · 127.0.0.1:9881 (默认回环)                │
       │  · 0.0.0.0:9890   (可选局域网 + 可选 TLS)   │
       │  · RBAC 多 Token / 抗混叠重采样 / SQLite    │
       └──────────────┬──────────────────┬───────────┘
                      │                  │ (FFmpeg 呼吸抑制/EQ/转码)
                      ▼                  ▼
        gsv_server (127.0.0.1:9880)   FFmpeg
                      │
                      ▼
       sidecar/text_sidecar.py (127.0.0.1:9882)
```

---

## 🚀 快速开始

### 1. 环境准备

- **Go 1.27.3+**（用于编译控制面、CLI 与 MyGo Native UI）
- **模型与推理引擎**：本仓库仅含源码与文档，不含 GGUF 模型与 `gsv_server` 二进制；Windows 可在桌面端内一键安装（支持镜像前缀/代理）或运行 `siyin setup`；macOS / Linux 可使用 [`scripts/setup-unix.sh`](scripts/setup-unix.sh) 辅助检查环境与下载模型；已有原版祀音目录可通过 `--app-root` 或 `SIYIN_APP_ROOT` 直接复用。详见 [docs/MODEL_AND_RUNTIME.md](docs/MODEL_AND_RUNTIME.md)。

### 2. 编译 CLI 与桌面客户端

```bash
# 编译统一 CLI
go build -o bin/siyin ./cmd/siyin

# 编译 MyGo 纯 Go Native UI 桌面端（Windows / macOS / Linux 自动匹配当前系统）
go build -o bin/siyin-app ./cmd/siyin-app
```

Windows 下推荐使用内置打包脚本生成**无黑框且带高可见度祀音任务栏图标**的 GUI 可执行文件（`scripts/gen_ico_from_logo.go` 从 `assets/logo.png` 生成 7 尺寸 `.ico`，纯 Go `scripts/gen_winres.go` 生成 `.syso`，零外部依赖）：

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\build-windows.ps1
# 如需在修改 assets/logo.png 后重新生成多尺寸 .ico：
powershell -ExecutionPolicy Bypass -File .\scripts\build-windows.ps1 -RegenIcon
```

### 3. 启动服务与 CLI 使用

```bash
# 诊断本机模型、引擎、sidecar、FFmpeg 与 GPU 环境
./bin/siyin doctor

# 检查并同步上游 Arutoria2024/Siyin 的音色清单、sidecar 与运行时锁定（不覆盖本机 Token）
./bin/siyin sync
./bin/siyin sync --apply

# 启动无头服务端（默认监听 127.0.0.1:9881 并开放内嵌 Web 控制台 /web/；
# 加 --lan 开启局域网 9890；加 --autostart 自动拉起本地引擎；服务器远程管理可加 --allow-remote-admin）
./bin/siyin serve --autostart --lan

# 检查 GitHub Release 新版本（离线或未发版时友好提示，不阻断启动）
./bin/siyin update --check

# 为 AstrBot / Muse / Grok Bot / 手机端签发独立 client Token
./bin/siyin config create-token --name "AstrBot" --role client

# 合成语音到文件或直接流式播放
./bin/siyin speak "你好，欢迎使用祀音。" -o hello.wav
echo "Hello from Siyin-Next!" | ./bin/siyin speak - --lang en --play

# 作品库队列操作
./bin/siyin tasks submit -f novel.txt --title "第一章"
./bin/siyin tasks list
./bin/siyin tasks export <TASK_ID> --format mp3 -o ch1.mp3
```

### 4. Docker / Linux 服务器部署（含 Web 控制台与 NVIDIA GPU）

本仓库内置多阶段 `Dockerfile`、`docker-compose.yml` 与 NVIDIA GPU 叠加配置 `docker-compose.gpu.yml`，启动后浏览器直接访问 `http://<server>:9881/web/` 即可使用内嵌 Web 控制台（配合 `--allow-remote-admin` / `SIYIN_ALLOW_REMOTE_ADMIN=1` 与 `SIYIN_ADMIN_TOKEN` 进行远程管理）：

```bash
# 标准部署（默认轻量模式，可对接外部推理后端或挂载模型到 ./data）
docker compose up -d --build

# NVIDIA GPU 部署（含 CUDA 构建 gsv.cpp + sidecar 环境与 GPU 透传）
docker compose -f docker-compose.yml -f docker-compose.gpu.yml up -d --build
```

完整无头 Linux、`systemd`、HTTPS 反向代理（Caddy / Nginx / Cloudflare Tunnel / Tailscale Funnel）与升级指南见 **[docs/docker-server.md](docs/docker-server.md)**。

### 5. 无 GPU 云电脑（Grok Bot 24/7 本机 CPU）与 Google Colab 按需 GPU

- **Grok Bot 云电脑 / 纯 CPU VPS（24/7 零隧道，推荐长期 Bot）**：`siyin serve` 默认 `--device auto`，在无独立 GPU 时自动检测并回退 `cpu` 后端（配合 `OMP_NUM_THREADS` 与 10 分钟慢速推理超时兜底）。运行 [`scripts/setup-cloud-cpu.sh`](scripts/setup-cloud-cpu.sh) 即可免 `sudo` 完成安装、启动 `127.0.0.1:9881` 服务并自动签发只读 Bot Token（现成模板见 [`integrations/grok-bot/SKILL-local-cpu.md`](integrations/grok-bot/SKILL-local-cpu.md)）。
- **Google Colab / 按需云端 GPU（<1s 极速推理，适合临时调试与短时体验）**：打开 [`deploy/colab/Siyin_Next_Colab.ipynb`](deploy/colab/Siyin_Next_Colab.ipynb) 或在 Kaggle / AutoDL / RunPod 运行 [`scripts/deploy-colab-gpu.sh`](scripts/deploy-colab-gpu.sh)，支持 Google Drive 缓存 + 本地 SSD 暂存与 Cloudflare Tunnel 临时 HTTPS 入口（注意 Colab 闲置/超时会回收实例，24/7 Bot 请优先选用本机 CPU 或常驻服务器）。

完整部署选型与硬件权衡见 **[docs/cloud-and-cpu.md](docs/cloud-and-cpu.md)**。

---

## 🤖 Bot 与 Agent 接入模板

开箱即用的配置文件与说明已整理在 `integrations/`：

- **AstrBot**（OpenAI TTS / GPT-SoVITS 双方案）：[integrations/astrbot/README.md](integrations/astrbot/README.md)
- **Muse / Discord 语音 Bot**（OpenAI Opus / ElevenLabs 流式 PCM）：[integrations/muse/README.md](integrations/muse/README.md)
- **Grok Bot**（OpenAI TTS / 远程 HTTP MCP）：[integrations/grok-bot/README.md](integrations/grok-bot/README.md)
- **MCP（Claude Desktop / Cursor / 远程 Agent）**：[integrations/mcp/](integrations/mcp/)

完整 HTTP API 与 MCP 协议规范见 [docs/API_AND_MCP.md](docs/API_AND_MCP.md)。

---

## 📱 跨平台构建（MyGo）

桌面端无需 CGO，可在任意宿主机直接交叉编译：

```bash
# Windows / macOS / Linux 交叉编译（纯 Go，零 CGO）
GOOS=windows GOARCH=amd64 go build -o dist/siyin-app-windows-amd64.exe ./cmd/siyin-app
GOOS=darwin  GOARCH=arm64 go build -o dist/siyin-app-darwin-arm64      ./cmd/siyin-app
GOOS=linux   GOARCH=amd64 go build -o dist/siyin-app-linux-amd64       ./cmd/siyin-app

# WebAssembly（编译纯 Go Native UI 到浏览器 WebGL 2）
GOOS=js GOARCH=wasm go build -o dist/siyin-app.wasm ./cmd/siyin-app

# iOS / Android（需对应 Xcode / Android NDK，使用 mygo CLI）
mygo build -platform ios
mygo build -platform android
```

推送 `v*` 标签将自动触发 [`.github/workflows/release.yml`](.github/workflows/release.yml) 执行全量测试、多平台交叉编译（含 Windows `-H=windowsgui` 图标嵌入）、生成 `SHA256SUMS.txt` 并发布 GitHub Release。

---

## ⚡ 实测性能基准（RTX 4070 Vulkan E2E）

基于真实上游 `Arutoria2024/Siyin` v1.1.0 便携运行时（`ggml_vulkan` / NVIDIA GeForce RTX 4070，默认 `voice=si`、`speed=0.88`、开启 FFmpeg BreathGuard+EQ 后处理）端到端实测：

| 场景 / 接口 | 耗时 (TTFB / Total) | 输出规格 | 实测 RTF |
|---|---|---|---|
| 引擎冷启动 (`/v1/health` `ok: true`) | **3.75 s** | 显存增量 ~2.2 GB | — |
| OpenAI `POST /v1/audio/speech` (中英混合 WAV，热态) | **1,091 / 1,092 ms** | 24kHz mono WAV (7.82 s) | **0.140** (~7.1× RT) |
| OpenAI `POST /v1/audio/speech` (中英混合 MP3，热态) | **1,169 / 1,169 ms** | 24kHz 160kbps MP3 (7.87 s) | **0.149** (~6.7× RT) |
| GPT-SoVITS v2 `GET /tts` (WAV) | **851 / 851 ms** | 24kHz mono WAV (6.38 s) | **0.133** (~7.5× RT) |
| Streamable HTTP MCP `POST /mcp` (`tts_speak`) | **769 ms** (含 174 ms 后处理) | 24kHz mono WAV (5.88 s) | **0.131** (~7.6× RT) |

---

## 🧪 运行测试

```bash
go test -count=1 ./...
```

测试覆盖全部 14 个核心包：
- `internal/audio`：48k→24k 抗混叠 FIR 滤波衰减验证（>55dB 阻带抑制）、WAV 往返、后处理参数边界校验
- `internal/auth`：多 Token 角色分级、吊销、`X-Forwarded-For` 可信代理防伪造
- `internal/client`：`siyin://` 连接码编解码、`LivePCMDecoder` 流式播放、Bot 连通性检测与更新检查 API
- `internal/config`：原版 `config.json` 迁移、`@APP_ROOT@` 解析、跨平台 AppData/`portable.flag`/`sidecar/` 定位、`AllowRemoteAdmin`/`UpdateConfig` 默认与兼容、本地 Token 自动同步与端口冲突校验
- `internal/gateway`：OpenAI `/v1/audio/speech`、GPT-SoVITS `/tts`（含 `?token=` 与社区插件扩展字段）、原生流式、局域网越权拦截（403）与 `AllowRemoteAdmin` 开关、`/web/` 内嵌控制台路由、`/api/v1/update` 固定官方更新源防篡改校验、防火墙/镜像参数管理接口、HTTP MCP（含 `return_audio=true` 音频块与 `/api/v1/mcp/audio/{id}` 下载）、全套 Bot 协议一致性测试（`bot_compat_test.go`）与 SQLite 作品库全流程
- `internal/mcp`：stdio + Streamable HTTP 双模 JSON-RPC 生命周期、7 工具注册与 admin 权限隔离
- `internal/runtime`：分卷 ZIP 下载、SHA-256 校验与损坏清理、HTTP Range 断点续传、镜像前缀/代理安全校验、`sidecar/` 与捆绑 FFmpeg 诊断及防火墙规则辅助
- `internal/tts`：中英混合不断词分段、流水线有序输出与奇数字节对齐
- `internal/uiapp`：MyGo `ui.NewTester` 无头桌面（1280×840）/移动端（390×844）响应式交互、顶栏更新轻提醒胶囊、已保存服务端脱敏行、导出保存对话框、镜像/代理表单与防火墙按钮测试
- `internal/update`：GitHub Release 异步更新检测、12h 缓存 TTL、仓库格式校验与离线/404 优雅降级
- `internal/upstream`：上游更新检测与安全路径同步
- `internal/version`：语义化版本号注入与 `CompareSemver` 比较（含 `v` 前缀、预发布与 `dev`）
- `internal/webpanel`：零依赖内嵌 Web 控制台（`/web/` 路由、无 CDN 校验、主题配色与静态资源头验证）
- `internal/workbench`：长文切分、异步合成、取消与断点续合、WAV 导入、波形峰谷与非阻塞导出

---

## 🙏 致谢与许可

- 原项目：**[Arutoria2024/Siyin（祀音）](https://github.com/Arutoria2024/Siyin)**（MIT）
- 跨平台框架：**[MyGo](https://mygo.run/)**（[egoist/mygo](https://github.com/egoist/mygo)，MIT）
- 推理后端：**[gsv.cpp](https://github.com/KakaruHayate/gsv.cpp)**（MIT）与 **[GPT-SoVITS](https://github.com/RVC-Boss/GPT-SoVITS)**（MIT）

自有代码以 [MIT License](LICENSE) 发布。第三方组件、模型与沿用的图标/图像素材授权请务必参阅 [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md)。
