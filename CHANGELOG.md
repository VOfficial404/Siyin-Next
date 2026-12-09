# Changelog

All notable changes to **Siyin-Next** (unofficial community derivative of [Arutoria2024/Siyin](https://github.com/Arutoria2024/Siyin)) are documented in this file.

## [v0.1.1] - 2026-12-09

### Packaging & Distribution
- **Installer + Portable Dual Editions (Windows / macOS / Linux)**:
  - **Windows**: Graphical Inno Setup wizard (`Siyin-Next-Setup-windows-amd64.exe`, per-user install without UAC, optional desktop shortcut & `PATH` registration, AppData persistence) + Portable archive (`Siyin-Next-Portable-windows-amd64.zip` with `portable.flag` storing all data in `./data`).
  - **macOS**: Native `.dmg` disk image (`Siyin-Next-darwin-{arm64,amd64}.dmg` with `Siyin-Next.app`, generated `AppIcon.icns`, and `/Applications` shortcut) + Portable archive (`Siyin-Next-Portable-darwin-{arm64,amd64}.tar.gz`).
  - **Linux**: Native Debian package (`Siyin-Next-linux-{amd64,arm64}.deb` with `.desktop` launcher entry, hicolor icon, and `/usr/share/siyin-next/sidecar`) + Portable archive (`Siyin-Next-Portable-linux-{amd64,arm64}.tar.gz`).
  - Every desktop bundle includes GUI (`siyin-app`), CLI (`siyin`), and `sidecar/` text frontend out of the box; standalone `siyin-*` CLI binaries and `siyin-app.wasm` remain published alongside them.
- **Native Installed Sidecar Discovery**: Extended `config.LocateSidecarDir` to automatically locate `sidecar/` inside macOS `.app/Contents/Resources/sidecar` and Linux `/usr/share/siyin-next/sidecar`.

## [v0.1.0] - 2026-12-09

### Highlights
- **Cross-Platform Pure Go Native Client (MyGo v1.0.0-beta.7)**: Rebuilt the desktop & mobile/WASM UI in Go with automatic OS Dark/Light theme switching, integrated OS titlebar (`TitleBarHiddenInset`), enlarged borderless sidebar brand lockup, 7-size Windows taskbar icon, Settings page, and zero-SQLite mobile/WASM isolation.
- **Embedded Zero-CDN Server Web Control Panel (`/web/`)**: Full-featured browser console embedded directly into the `siyin` binary for headless Linux servers, Docker deployments, and Google Colab GPU sessions.
- **Unified Single-Binary CLI (`siyin`)**: Supports `serve`, `setup`, `speak`, `mcp`, `tasks`, `status`, `doctor`, `sync`, `update`, and `config`, with automatic GPU detection and transparent CPU fallback (`--device auto|cpu|vulkan|cuda`).
- **Multi-Protocol Bot & MCP Gateway**:
  - OpenAI TTS (`/v1/audio/speech`, `/v1/models`), GPT-SoVITS v2 (`/tts`), ElevenLabs-compatible streaming (`/v1/text-to-speech/{voice}/stream`), and dual-mode JSON-RPC 2.0 MCP (stdio + Streamable HTTP, 7 tools, `return_audio` base64 block & authenticated `/api/v1/mcp/audio/{id}` download).
  - Dedicated Bot Wizard and non-intrusive Roleplay (RP) voice add-on guides/skills for **AstrBot**, **Grok Bot** (including 24/7 Cloud-PC local CPU installer & Tailscale), **Meta Muse**, and **Claude / Cursor**.
- **Audio Pipeline & Runtime Performance**:
  - Fused 1-pass `stdin → stdout` FFmpeg post-processing + transcoding (`PolishAndTranscodePCM`, 0 temp files), symmetric 63-tap Blackman-sinc FIR anti-aliasing resampler (48kHz → 24kHz), cached `FindFFmpeg`/`AvailableFormats`, pooled HTTP keep-alive transport, and Windows cross-goroutine GPU mutex ownership fix.
  - Compressed embedded UI assets (-91.8%) with concurrent startup pre-decoding for faster cold launch.
- **Deployment & Maintenance Automation**:
  - Docker & NVIDIA GPU Compose (`Dockerfile`, `docker-compose.yml`, `docker-compose.gpu.yml`), Grok Bot Cloud-PC CPU script (`scripts/setup-cloud-cpu.sh`), and on-demand Google Colab GPU notebook (`deploy/colab/Siyin_Next_Colab.ipynb`).
  - Automated upstream sync workflow (`Arutoria2024/Siyin`), compile-time locked GitHub Release update checker, bilingual documentation (`README.md`, `README.en.md`, `DISCLAIMER.md`), and AI maintenance handbook (`AGENTS.md`).
