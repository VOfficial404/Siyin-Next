<div align="center">

<img src="assets/logo.png" width="112" alt="Siyin-Next">

# Siyin-Next · 祀音

**An unofficial community modification of [Arutoria2024/Siyin](https://github.com/Arutoria2024/Siyin) — extending only the cross-platform client, Web Control Panel, CLI, multi-protocol Bot gateway, and deployment tooling; upstream models and voice assets are not distributed.**

Windows · macOS · Linux · Android · iOS · Web — Pure-Go Native UI (Go 1.27 + MyGo) & Voice Gateway

[简体中文](README.md) · English

[![CI](https://github.com/VOfficial404/Siyin-Next/actions/workflows/ci.yml/badge.svg)](https://github.com/VOfficial404/Siyin-Next/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-46786B.svg)](LICENSE)

<br>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/studio-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/images/studio-light.png">
  <img src="docs/images/studio-dark.png" width="760" alt="Siyin-Next Studio">
</picture>

</div>

## Features

- **Cross-platform pure-Go native app** — Built with [MyGo](https://mygo.run/) GPU rendering (no WebView, zero CGO), adapting across desktop and mobile with auto light/dark themes, live streaming playback, and `siyin://` one-click pairing ([Architecture](docs/architecture.md)).
- **Multi-protocol Bot & MCP voice gateway** — Speaks OpenAI TTS, GPT-SoVITS v2, ElevenLabs-style streaming, and dual-mode MCP (stdio + Streamable HTTP) with built-in wizards for AstrBot, Grok Bot, Meta Muse, and Claude / Cursor ([Bot Integrations](docs/bot-integrations.md)).
- **Non-intrusive roleplay (RP) voice add-on** — Never rewrites your existing persona prompt, lorebook, or RP skill; strips `*actions*` / parenthetical stage directions and voices only spoken dialogue ([RP Guide](docs/roleplay-guide.md)).
- **Zero-CDN embedded Web Control Panel** — Served directly at `/web/` for browser synthesis, library export, GPU telemetry, and scoped read-only token management ([API & MCP](docs/API_AND_MCP.md)).
- **Flexible hardware deployment (GPU / CPU / Docker / Colab)** — `--device auto` falls back cleanly to CPU when no GPU is present, alongside 24/7 Grok Bot cloud-PC CPU setup, Google Colab GPU notebook, and Docker CUDA Compose ([Docker](docs/docker-server.md) · [Cloud & CPU](docs/cloud-and-cpu.md)).
- **Fused single-pass audio pipeline** — Symmetric 63-tap Blackman-sinc anti-aliasing resampler (48k→24k, >55 dB stopband attenuation) plus single-pass piped FFmpeg BreathGuard/EQ and transcoding with zero temp WAV I/O, reaching ~0.7–1.2s warm latency on RTX 4070 ([Performance](docs/performance.md)).
- **Scoped RBAC & locked update alerts** — Strictly separates loopback-only `admin` controls from revocable `client` tokens, paired with non-blocking update notices locked at compile time to the official GitHub repository.

<p align="center">
  <img src="docs/images/bot-wizard-dark.png" width="560" alt="Bot Integration Wizard">
  &nbsp;&nbsp;
  <img src="docs/images/mobile-studio.png" width="200" alt="Mobile Studio">
</p>

## Installation

Desktop GUI builds on [GitHub Releases](https://github.com/VOfficial404/Siyin-Next/releases) are shipped in both **Installer** and **Portable** editions (each bundles the GUI app, `siyin` CLI, and `sidecar/` text frontend):

- **Installer edition**: Registers app shortcuts/launcher icons and a standard uninstaller; user config, models, and library live in OS AppData (Windows `%LocalAppData%\Siyin-Next`, macOS `~/Library/Application Support/Siyin-Next`, Linux `~/.local/share/siyin-next`) so upgrades never wipe your data.
- **Portable edition**: Extract and run anywhere; includes `portable.flag` so all settings, models, and outputs stay inside `./data` next to the binary without touching OS AppData.

| Target | Installer (Recommended) | Portable (Extract & Run) | Notes |
|---|---|---|---|
| **Windows (x64)** | `Siyin-Next-Setup-windows-amd64.exe` | `Siyin-Next-Portable-windows-amd64.zip` | Per-user Inno Setup wizard (no UAC needed), optional desktop icon & `PATH` |
| **macOS (Apple Silicon / Intel)** | `Siyin-Next-darwin-{arm64,amd64}.dmg` | `Siyin-Next-Portable-darwin-{arm64,amd64}.tar.gz` | Drag `Siyin-Next.app` into `/Applications`; portable archive includes `portable.flag` |
| **Linux (x64 / arm64)** | `Siyin-Next-linux-{amd64,arm64}.deb` | `Siyin-Next-Portable-linux-{amd64,arm64}.tar.gz` | `.deb` installs `/usr/bin/siyin-app`, `/usr/bin/siyin`, desktop entry & icon |
| **Standalone CLI / Headless** | — | `siyin-{windows,darwin,linux}-*` | Single-binary CLI + embedded `/web/` panel for servers & scripts |
| **Linux Server / Docker (incl. CUDA)** | `docker compose up -d --build` (add `-f docker-compose.gpu.yml` for GPU) | — | Open `http://<host>:9881/web/`; see [docs/docker-server.md](docs/docker-server.md) |
| **Grok Bot Cloud PC / CPU VPS** | `bash scripts/setup-cloud-cpu.sh --build-gsv --download-models` | — | Rootless `127.0.0.1:9881` 24/7 mode with zero tunneling; see [docs/cloud-and-cpu.md](docs/cloud-and-cpu.md) |
| **Google Colab On-Demand GPU** | Open [`deploy/colab/Siyin_Next_Colab.ipynb`](deploy/colab/Siyin_Next_Colab.ipynb) | — | Fast T4 / L4 / A100 inference with Drive caching & temporary HTTPS tunnel |
| **Android / iOS / Web** | `mygo build -platform android\|ios` or `siyin-app.wasm` | — | Thin remote client (zero SQLite); connect via a `siyin://` pairing URI |

## Quick Start

1. **Prepare upstream models & engine**: Reuse an existing `Arutoria2024/Siyin` directory via `--app-root`, or pull upstream runtime assets via the desktop wizard, `siyin setup`, or `scripts/setup-unix.sh` ([docs/MODEL_AND_RUNTIME.md](docs/MODEL_AND_RUNTIME.md)).
2. **Start the gateway & Web panel**: `siyin serve --autostart` (visit `http://127.0.0.1:9881/web/`; add `--lan` for LAN access).
3. **Mint a read-only Bot token**: `siyin config create-token --name "MyBot" --role client`.
4. **Synthesize speech via the OpenAI-compatible API**:

```bash
curl -sS -X POST http://127.0.0.1:9881/v1/audio/speech \
  -H "Authorization: Bearer siyin_cli_your_token" \
  -H "Content-Type: application/json" \
  -d '{"model":"siyin-v5turbo","voice":"si","response_format":"mp3","speed":0.88,"input":"Hello from Siyin-Next!"}' \
  -o hello.mp3
```

## How It Works

```text
  MyGo Native UI (6 targets) · Web (/web/) · CLI · AstrBot / Grok Bot / Muse / MCP
                                      │  OpenAI TTS / GPT-SoVITS v2 / Stream / MCP
                                      ▼
   ┌──────────────────────────────────────────────────────────────────────┐
   │  Siyin-Next Go Control Plane (127.0.0.1:9881 · optional LAN 9890)    │
   │  Scoped RBAC · Anti-Aliased Resampler · Fused FFmpeg · SQLite WAL    │
   └─────────────────────────┬───────────────────────────┬────────────────┘
                             ▼                           ▼
                gsv_server (:9880) ──▶ text_sidecar (:9882)   FFmpeg (piped)
```

See [docs/architecture.md](docs/architecture.md) for full details.

## Documentation

| Document | Description |
|---|---|
| [docs/architecture.md](docs/architecture.md) | C/S decoupling, MyGo/WASM zero-SQLite boundary, SQLite WAL, RBAC & locked update checker |
| [docs/bot-integrations.md](docs/bot-integrations.md) | Protocol matrix for AstrBot, Grok Bot, Meta Muse, Claude/Cursor MCP & `siyin://` pairing |
| [docs/roleplay-guide.md](docs/roleplay-guide.md) | Non-intrusive RP voice add-on rules & templates for existing prompts/skills |
| [docs/docker-server.md](docs/docker-server.md) | Headless Linux `systemd`, Docker Compose (CPU/CUDA) & HTTPS reverse proxy guide |
| [docs/cloud-and-cpu.md](docs/cloud-and-cpu.md) | 24/7 Grok Bot cloud-PC CPU setup, VPS & Google Colab on-demand GPU guide |
| [docs/performance.md](docs/performance.md) | Fused FFmpeg pipeline, symmetric FIR benchmarks & RTX 4070 E2E numbers |
| [docs/MODEL_AND_RUNTIME.md](docs/MODEL_AND_RUNTIME.md) | Upstream weights, `gsv_server` runtime & Python `sidecar/` directory layout |
| [docs/API_AND_MCP.md](docs/API_AND_MCP.md) | Multi-protocol HTTP endpoints, auth headers & 7 dual-mode MCP tools |
| [DISCLAIMER.md](DISCLAIMER.md) | Complete bilingual Unofficial Derivative Notice & Legal Disclaimer |
| [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md) | Upstream attribution, third-party components & asset license boundaries |

## Build From Source

```bash
go vet ./... && go test -count=1 ./...
go build -o bin/siyin ./cmd/siyin
go build -o bin/siyin-app ./cmd/siyin-app
# Windows GUI build with multi-size taskbar icon (no console window):
powershell -ExecutionPolicy Bypass -File .\scripts\build-windows.ps1
```

## Acknowledgements

Heartfelt thanks to the original creator of **[Arutoria2024/Siyin](https://github.com/Arutoria2024/Siyin)** for their dedication and generous open-source work. Siyin-Next builds directly upon the craft they poured into fine-tuning the dedicated *Arknights: Endfield* "Si" (`si`) voice model, curating reference audio, dialing in natural prosody (`0.88` speed, `4` sampling steps), authoring the vocal breath-suppression & EQ finishing specification, and packaging the all-in-one Windows runtime. If you love the "Si" voice, please visit **[Arutoria2024/Siyin](https://github.com/Arutoria2024/Siyin)** and leave a **⭐ Star** to support the original author!

Warm thanks as well to the open-source projects powering Siyin-Next under the hood:

- **[KakaruHayate/gsv.cpp](https://github.com/KakaruHayate/gsv.cpp)** — High-performance C++/ggml multi-backend (Vulkan / CUDA / Metal / CPU) inference engine
- **[RVC-Boss/GPT-SoVITS](https://github.com/RVC-Boss/GPT-SoVITS)** — v5turbo synthesis architecture and multilingual G2P text frontend
- **[MyGo](https://mygo.run/)** — Pure-Go, zero-CGO cross-platform native GPU UI framework
- **[Lucide](https://lucide.dev)** — Clean open-source line icon set
- **[FFmpeg](https://ffmpeg.org/)** — Audio filter chain and multi-format transcoding pipeline
- **[modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite)** — Pure-Go, zero-CGO embedded SQLite driver

## Notes & Disclaimer

- **Unofficial derivative**: Not affiliated with or endorsed by `Arutoria2024/Siyin`, `gsv.cpp`, `GPT-SoVITS`, `MyGo`, or any Bot platform. Report derivative client/gateway issues here rather than upstream.
- **No upstream assets bundled**: This repository contains only control-plane/client code and docs—never upstream voice weights (`si`), reference audio, or inference binaries.
- **Lawful use only**: Strictly for personal learning, research, and lawful entertainment. Impersonation, fraud, defamation, and unauthorized commercial voice-over are prohibited; users bear sole legal liability.
- **AS-IS & self-hosting responsibility**: Provided without warranty. Enabling `--lan`, public tunnels, `--allow-remote-admin`, or cloud GPU/CPU hosting carries security and cost responsibilities borne solely by the deployer. Read the full **[DISCLAIMER.md](DISCLAIMER.md)**.

## License

[MIT](LICENSE) · Upstream attributions & asset boundaries in [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md)
