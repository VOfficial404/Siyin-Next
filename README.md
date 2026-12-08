# Siyin-Next · 祀音（跨平台重构版）

> **上游出处声明**：本项目衍生并重构自开源项目 **[Arutoria2024/Siyin（祀音）](https://github.com/Arutoria2024/Siyin)**（MIT License），在其本地语音工作台的产品设计、参数调优（角色「祀」/ `si` 默认语速 `0.88`、采样步数 `4`）、后处理规范与 `gsv.cpp` / `GPT-SoVITS` 集成方案基础上，使用 **Go 1.27 + [MyGo](https://mygo.run/) 纯 Go Native UI** 全面重构为跨五端、支持 CLI 与多协议 Bot 接入的新一代版本。

[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go)](https://go.dev/)
[![UI](https://img.shields.io/badge/UI-MyGo%20Native%20UI-46786B)](https://mygo.run/)
[![Platforms](https://img.shields.io/badge/Platforms-Win%20%7C%20macOS%20%7C%20Linux%20%7C%20Android%20%7C%20iOS%20%7C%20Web-2f6f4f)](#跨平台构建)
[![License](https://img.shields.io/badge/License-MIT-46786B)](LICENSE)

---

## ✨ 相对原版的核心优化

1. **C/S 解耦 + 桌面本地托管，覆盖五端与浏览器**
   - 客户端使用 **MyGo 纯 Go Native UI（GPU 绘制、零 WebView、无 CGO）** 编写，自适应桌面宽屏（侧边栏 + 系统托盘）与移动端窄屏（底部导航栏），同源编译支持 **Windows / macOS / Linux / Android / iOS / WebAssembly**。
   - 音频播放采用 MyGo 内置跨平台 `mygo/audio`，支持实时流式 PCM 试听与作品回放。
   - 桌面端自动内嵌/托管本地服务端与推理进程；移动端与远程桌面端作为轻量客户端直连局域网或 HTTPS 服务端。
2. **Go 统一重写控制面 + 单文件跨平台 CLI (`siyin`)**
   - 网关、SQLite 作品库、进程托管、双模 MCP 与 CLI 统一为纯 Go 代码（仅保留 `gsv.cpp` C++ 引擎与 Python `sidecar/` 文本前端）。
   - 提供完整 CLI：`siyin serve / speak / mcp / tasks / status / doctor / config`，支持管道输入与终端实时流式播放。
3. **全面兼容 AI Bot 与 Agent 生态（AstrBot / Muse / Grok Bot / Claude / Cursor）**
   - **OpenAI TTS 兼容**：`POST /v1/audio/speech`（`mp3`/`opus`/`wav`/`pcm`/`flac`/`aac`，自动映射 `alloy` 等占位音色到 `si`）与 `GET /v1/models`。
   - **GPT-SoVITS API v2 兼容**：`GET/POST /tts`。
   - **祀音原生 / ElevenLabs 风格流式接口**：`POST /v1/text-to-speech/{voice}/stream`（兼容 `xi-api-key` 与 `pcm_24000`）、`POST /v1/tts`、`POST /v1/tts/stream`。
   - **双模 MCP**：本地 `siyin mcp`（stdio）+ 远程 `POST /mcp`（Streamable HTTP），完整保留 7 个工具。
4. **核心质量与安全修复**
   - **修复 48k→24k 混叠失真**：用 63-tap Blackman-sinc 低通抗混叠 FIR 重采样器替代原版无滤波线性抽取，同时修复原版结尾淡出方向反转的 Bug。
   - **修复局域网权限越权 + 角色分级多 Token**：严格分离 `admin`（仅本机回环可启停服务、修改参考音频/参数/网络/密钥）与 `client`（可为 AstrBot / Muse / Grok Bot / 手机端分别签发独立 Token 并随时吊销），支持可信反代白名单（防 `X-Forwarded-For` 伪造）与可选 TLS。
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
- **模型与推理引擎**：本仓库仅含源码与文档，不含 GGUF 模型与 `gsv_server` 二进制；如果已有原版祀音安装目录，可直接复用其 `app/models`、`app/engine`、`app/tools/ffmpeg`，通过 `--app-root` 或 `SIYIN_APP_ROOT` 指向即可。详见 [docs/MODEL_AND_RUNTIME.md](docs/MODEL_AND_RUNTIME.md)。

### 2. 编译 CLI 与桌面客户端

```bash
# 编译统一 CLI
go build -o bin/siyin ./cmd/siyin

# 编译 MyGo 纯 Go Native UI 桌面端（Windows / macOS / Linux 自动匹配当前系统）
go build -o bin/siyin-app ./cmd/siyin-app
```

### 3. 启动服务与 CLI 使用

```bash
# 诊断本机模型、引擎、sidecar、FFmpeg 与 GPU 环境
./bin/siyin doctor

# 检查并同步上游 Arutoria2024/Siyin 的音色清单、sidecar 与运行时锁定（不覆盖本机 Token）
./bin/siyin sync
./bin/siyin sync --apply

# 启动无头服务端（默认仅监听 127.0.0.1:9881；加 --lan 开启局域网 9890；加 --autostart 自动拉起本地引擎）
./bin/siyin serve --autostart --lan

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

---

## 🧪 运行测试

```bash
go test -v ./...
```

测试覆盖：
- `internal/audio`：48k→24k 抗混叠 FIR 滤波衰减验证（>55dB 阻带抑制）、WAV 往返、后处理参数边界校验
- `internal/auth`：多 Token 角色分级、吊销、`X-Forwarded-For` 可信代理防伪造
- `internal/config`：原版 `config.json` 迁移与 `@APP_ROOT@` 解析、端口冲突校验
- `internal/tts`：中英混合不断词分段、流水线有序输出与奇数字节对齐
- `internal/gateway`：OpenAI `/v1/audio/speech`、GPT-SoVITS `/tts`、原生流式、局域网越权拦截（403）、HTTP MCP 与 SQLite 作品库全流程
- `internal/uiapp`：MyGo `ui.NewTester` 无头桌面/移动端响应式交互测试

---

## 🙏 致谢与许可

- 原项目：**[Arutoria2024/Siyin（祀音）](https://github.com/Arutoria2024/Siyin)**（MIT）
- 跨平台框架：**[MyGo](https://mygo.run/)**（[egoist/mygo](https://github.com/egoist/mygo)，MIT）
- 推理后端：**[gsv.cpp](https://github.com/KakaruHayate/gsv.cpp)**（MIT）与 **[GPT-SoVITS](https://github.com/RVC-Boss/GPT-SoVITS)**（MIT）

自有代码以 [MIT License](LICENSE) 发布。第三方组件、模型与沿用的图标/图像素材授权请务必参阅 [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md)。
