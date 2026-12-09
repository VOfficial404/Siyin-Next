<div align="center">

<img src="assets/logo.png" width="112" alt="Siyin-Next">

# Siyin-Next · 祀音

**基于 [Arutoria2024/Siyin](https://github.com/Arutoria2024/Siyin) 的非官方社区二改版——仅扩展跨平台客户端、Web 控制台、CLI、多协议 Bot 网关与部署工具，不分发上游模型与音色资产。**

Windows · macOS · Linux · Android · iOS · Web — Go 1.27 + MyGo 纯 Go 原生客户端与语音网关

简体中文 · [English](README.en.md)

[![CI](https://github.com/VOfficial404/Siyin-Next/actions/workflows/ci.yml/badge.svg)](https://github.com/VOfficial404/Siyin-Next/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-46786B.svg)](LICENSE)

<br>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/studio-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/images/studio-light.png">
  <img src="docs/images/studio-dark.png" width="760" alt="Siyin-Next Studio">
</picture>

</div>

## 核心功能

- **六端纯 Go 原生客户端** — 基于 [MyGo](https://mygo.run/) GPU 绘制（零 WebView、无 CGO），自适应桌面宽屏与移动窄屏，支持自动亮暗主题、流式试听与 `siyin://` 一键配对（[架构说明](docs/architecture.md)）。
- **多协议 Bot / MCP 语音网关** — 原生兼容 OpenAI TTS、GPT-SoVITS v2、ElevenLabs 风格流式与双模 MCP（stdio / Streamable HTTP），内置向导一键对接 AstrBot、Grok Bot、Meta Muse 与 Claude / Cursor（[接入总览](docs/bot-integrations.md)）。
- **零侵入角色扮演（RP）发语音外挂** — 绝不改动你已有的人设 Prompt、世界书或 RP Skill，仅负责剥离 `*动作*` / `（旁白）` 并将口语台词转为语音条（[RP 发语音指南](docs/roleplay-guide.md)）。
- **零依赖内嵌 Web 控制面板** — 服务端自带 `/web/` 控制面板（无外部 CDN），浏览器直接完成合成试听、作品库导出、GPU 监控与只读 Token 管理（[API 与 MCP](docs/API_AND_MCP.md)）。
- **全场景硬件部署（GPU / CPU / Docker / Colab）** — 默认 `--device auto` 无 GPU 自动回退 CPU，提供 Grok Bot 云电脑 24/7 本机 CPU 脚本、Google Colab 按需 GPU Notebook 与 Docker CUDA Compose（[Docker 部署](docs/docker-server.md) · [云端与 CPU](docs/cloud-and-cpu.md)）。
- **单通道融合音频管线** — 对称 63-tap Blackman-sinc 抗混叠重采样（48k→24k，>55 dB 阻带衰减）+ 单次管道 FFmpeg 呼吸抑制/EQ 与多格式转码，零磁盘临时文件，RTX 4070 热态 ~0.7–1.2s 出声（[性能基准](docs/performance.md)）。
- **RBAC 安全隔离与锁定更新提醒** — 严格区分 `admin`（默认仅本机回环）与可吊销的 `client` Token；编译期锁定官方 GitHub 仓库的非侵入新版本轻提醒。

<p align="center">
  <img src="docs/images/bot-wizard-dark.png" width="560" alt="Bot Integration Wizard">
  &nbsp;&nbsp;
  <img src="docs/images/mobile-studio.png" width="200" alt="Mobile Studio">
</p>

## 下载与安装

桌面图形客户端在 [GitHub Releases](https://github.com/VOfficial404/Siyin-Next/releases) 中同时提供**安装版**与**便携版**（均内置 GUI、`siyin` CLI 与 `sidecar/` 文本前端）：

- **安装版**：带系统快捷方式/菜单图标与标准卸载程序，配置、模型与作品库默认存放在系统用户目录（Windows `%LocalAppData%\Siyin-Next`、macOS `~/Library/Application Support/Siyin-Next`、Linux `~/.local/share/siyin-next`），重装或升级不丢数据。
- **便携版**：解压即用，内置 `portable.flag`，所有配置、模型与作品全保存在程序同级 `data/` 目录，不写系统盘，适合放移动硬盘或自定义目录。

| 平台 / 场景 | 安装版（推荐日常使用） | 便携版（解压即用） | 说明 |
|---|---|---|---|
| **Windows (x64)** | `Siyin-Next-Setup-windows-amd64.exe` | `Siyin-Next-Portable-windows-amd64.zip` | 免管理员权限用户级安装向导，可选桌面图标与 `PATH` |
| **macOS (Apple Silicon / Intel)** | `Siyin-Next-darwin-{arm64,amd64}.dmg` | `Siyin-Next-Portable-darwin-{arm64,amd64}.tar.gz` | `.dmg` 拖入「应用程序」即用；便携版自带 `portable.flag` |
| **Linux (x64 / arm64)** | `Siyin-Next-linux-{amd64,arm64}.deb` | `Siyin-Next-Portable-linux-{amd64,arm64}.tar.gz` | `.deb` 自动注册桌面图标与 `siyin`/`siyin-app` 命令 |
| **纯命令行 / 服务器单文件** | — | `siyin-{windows,darwin,linux}-*` | 轻量单二进制 CLI 与 Web 控制台，供服务器/云电脑/脚本调用 |
| **Linux 服务器 / Docker（含 CUDA）** | `docker compose up -d --build`（GPU 追加 `-f docker-compose.gpu.yml`） | — | 浏览器访问 `http://<host>:9881/web/`；详见 [docs/docker-server.md](docs/docker-server.md) |
| **Grok Bot 云电脑 / 纯 CPU VPS** | `bash scripts/setup-cloud-cpu.sh --build-gsv --download-models` | — | 免 `sudo`、`127.0.0.1:9881` 零穿透 24/7 常驻；详见 [docs/cloud-and-cpu.md](docs/cloud-and-cpu.md) |
| **Google Colab 按需 GPU** | 打开 [`deploy/colab/Siyin_Next_Colab.ipynb`](deploy/colab/Siyin_Next_Colab.ipynb) | — | T4 / L4 / A100 临时极速推理 + Drive 缓存与公网 HTTPS 隧道 |
| **Android / iOS / Web** | `mygo build -platform android\|ios` 或 `siyin-app.wasm` | — | 纯远程客户端（零 SQLite 依赖），粘贴 `siyin://` 配对码即用 |

## 快速开始

1. **准备上游模型与引擎**：已有原版 `Arutoria2024/Siyin` 可通过 `--app-root` 直接复用；首次安装可在桌面端向导拉取或运行 `siyin setup` / `scripts/setup-unix.sh`（[docs/MODEL_AND_RUNTIME.md](docs/MODEL_AND_RUNTIME.md)）。
2. **启动本地网关与 Web 控制台**：`siyin serve --autostart`（打开 `http://127.0.0.1:9881/web/`；局域网加 `--lan`）。
3. **签发只读 Bot Token**：`siyin config create-token --name "MyBot" --role client`。
4. **调用 OpenAI 兼容接口生成语音**：

```bash
curl -sS -X POST http://127.0.0.1:9881/v1/audio/speech \
  -H "Authorization: Bearer siyin_cli_your_token" \
  -H "Content-Type: application/json" \
  -d '{"model":"siyin-v5turbo","voice":"si","response_format":"mp3","speed":0.88,"input":"你好，欢迎使用祀音。"}' \
  -o hello.mp3
```

## 工作原理

```text
  MyGo Native UI (6 端) · Web (/web/) · CLI · AstrBot / Grok Bot / Muse / MCP
                                     │  OpenAI TTS / GPT-SoVITS v2 / Stream / MCP
                                     ▼
   ┌─────────────────────────────────────────────────────────────────────┐
   │  Siyin-Next Go 控制面 (127.0.0.1:9881 · 可选 LAN 9890 + TLS)        │
   │  RBAC 多 Token · 抗混叠重采样 · 单通道 FFmpeg 融合 · SQLite WAL     │
   └─────────────────────────┬──────────────────────────┬────────────────┘
                             ▼                          ▼
                gsv_server (:9880) ──▶ text_sidecar (:9882)   FFmpeg (管道)
```

详见 [docs/architecture.md](docs/architecture.md)。

## 文档目录

| 文档 | 说明 |
|---|---|
| [docs/architecture.md](docs/architecture.md) | 系统拓扑、MyGo / WASM 零 SQLite 边界、SQLite WAL、RBAC 与锁定更新检测 |
| [docs/bot-integrations.md](docs/bot-integrations.md) | AstrBot、Grok Bot、Meta Muse、Claude/Cursor MCP 与 `siyin://` 配对总览 |
| [docs/roleplay-guide.md](docs/roleplay-guide.md) | 已有 RP Prompt / Skill / MCP 的零侵入发语音辅助接入指南 |
| [docs/docker-server.md](docs/docker-server.md) | Linux 裸机 `systemd`、Docker Compose（CPU / CUDA）与 HTTPS 反代部署 |
| [docs/cloud-and-cpu.md](docs/cloud-and-cpu.md) | Grok Bot 云电脑纯 CPU 常驻、VPS 与 Google Colab 按需 GPU 选型 |
| [docs/performance.md](docs/performance.md) | 单通道 FFmpeg 融合、对称 FIR 重采样基准与 RTX 4070 实测数据 |
| [docs/MODEL_AND_RUNTIME.md](docs/MODEL_AND_RUNTIME.md) | 上游模型权重、`gsv_server` 引擎与 Python `sidecar/` 目录约定 |
| [docs/API_AND_MCP.md](docs/API_AND_MCP.md) | HTTP 多协议端点、鉴权规则与 7 个双模 MCP 工具规范 |
| [DISCLAIMER.md](DISCLAIMER.md) | 中英双语非官方二改声明与完整免责条款 |
| [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md) | 上游出处、第三方组件与模型/图像素材许可边界 |

## 本地构建

```bash
go vet ./... && go test -count=1 ./...
go build -o bin/siyin ./cmd/siyin
go build -o bin/siyin-app ./cmd/siyin-app
# Windows 无黑框多尺寸图标打包：
powershell -ExecutionPolicy Bypass -File .\scripts\build-windows.ps1
```

## 致谢

衷心感谢 **[Arutoria2024/Siyin（祀音）](https://github.com/Arutoria2024/Siyin)** 原作者的长期投入与开源分享。正是原作者在《明日方舟：终末地》角色「祀 (`si`)」专用音色微调、高质量参考音频筛选、语速（`0.88`）与采样步数（`4`）韵律调校、人声呼吸音抑制与 EQ 后处理规范，以及 Windows 一体化运行库打包上的大量心血，才让「祀音」拥有如此清澈、自然且富有角色神韵的声音表现。如果你喜欢「祀」的音色，诚挚欢迎前往原仓库 **[Arutoria2024/Siyin](https://github.com/Arutoria2024/Siyin)** 点一个 **⭐ Star** 支持原作者！

同时向以下构筑了本项目底层基石的开源项目与社区致以诚挚谢意：

- **[KakaruHayate/gsv.cpp](https://github.com/KakaruHayate/gsv.cpp)** — 高性能 C++/ggml 多后端（Vulkan / CUDA / Metal / CPU）语音推理引擎
- **[RVC-Boss/GPT-SoVITS](https://github.com/RVC-Boss/GPT-SoVITS)** — v5turbo 语音合成架构与文本前端（G2P）
- **[MyGo](https://mygo.run/)** — 纯 Go 无 CGO 跨平台原生 GPU UI 框架
- **[Lucide](https://lucide.dev)** — 清晰克制的开源线性图标集
- **[FFmpeg](https://ffmpeg.org/)** — 高性能音频滤镜链与多格式编码管线
- **[modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite)** — 纯 Go 无 CGO 的嵌入式 SQLite 驱动

<a id="disclaimer"></a>

## 声明与免责

- **非官方二改**：本项目与 `Arutoria2024/Siyin`、`gsv.cpp`、`GPT-SoVITS`、`MyGo` 及各 Bot 平台无官方隶属或背书关系，二改客户端与网关问题请在本仓库反馈。
- **不分发上游资产**：本仓库仅含控制面/客户端源码与文档，不提供、不修改也不主张上游音色权重（`si`）、参考音频与推理引擎版权。
- **合法合规使用**：仅限个人学习、研究与合法娱乐，严禁冒充他人、诈骗、诽谤或未经授权的商业配音，一切法律责任由使用者自负。
- **按现状提供与自建风险**：软件按 AS-IS 提供；开启 `--lan`、公网隧道、`--allow-remote-admin` 或云平台算力所产生的安全与费用风险由部署者自行承担。完整条款见 **[DISCLAIMER.md](DISCLAIMER.md)**。

## License

[MIT](LICENSE) · 上游致谢与组件许可见 [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md)
