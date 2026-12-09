# 性能优化与实测基准

Siyin-Next 在保持零 CGO、无外部推理结果缓存（每次请求均为真实合成、不以假缓存美化指标）的前提下，围绕**抗混叠 DSP、单通道 FFmpeg 融合、连接复用与进程探活**对控制面与音频管线做了系统级优化。

---

## 1. 音频与控制面核心优化

### 单通道管道 FFmpeg 融合（`PolishAndTranscodePCM`）
在 OpenAI TTS（`/v1/audio/speech`）、GPT-SoVITS v2（`/tts`）与 MCP（`tts_speak`）等同步请求路径中，控制面启用 `SkipPostprocess: true` 将重采样后的原始 PCM 直接送入单次 FFmpeg 管线：

- **零 FFmpeg 极速路径**：关闭后处理且目标为 `pcm` 时零拷贝直接返回；目标为 `wav` 时纯内存拼装 WAV 头，零子进程、零磁盘 I/O。
- **纯管道单次完成（`pipe:0 → pipe:1`）**：对 `pcm`、`wav`、`mp3`、`opus`、`ogg`、`flac`、`aac` 格式，通过标准输入喂入 `s16le` 原始 PCM，按需一次性串联 `-af` 呼吸抑制/EQ 滤镜与目标编码器，直接从标准输出流式回收编码字节——消除旧版「写临时 WAV → 后处理写盘 → 二次启动 FFmpeg 转码」的双进程与磁盘开销。
- **`m4a` 单通道兼容**：为确保各类播放器对 MP4 `moov` 头的兼容性，`m4a` 采用单次 `pipe:0 → 临时文件 (+faststart)` 编码（仍由两次 FFmpeg 降为一次）。
- **有界并发信号量**：使用 `max(2, min(4, runtime.NumCPU()/2))` 的并发信号量替代全局互斥锁，多核服务器可安全并行完成多个 Bot 的音频后处理与转码。
- **`PolishPCM` 管道化**：纯后处理路径同样改为 `s16le` `stdin → stdout` 管道，移除临时 WAV 读写。

### 对称 63-tap Blackman-sinc 抗混叠重采样（`internal/audio/resampler.go`）
48kHz → 24kHz 2× 抽取路径在保持 **18kHz 阻带衰减 >55 dB** 与相位线性度完全不变的前提下：
- 利用偶对称 FIR 系数 `taps[k] == taps[62-k]` 将内层乘法折叠为 `(win[k] + win[62-k]) * taps[k]`（乘法次数由 63 降至 32）。
- 通过限定切片 `win := buf[base:base+63]` 与 `_ = win[62]` 边界消除（BCE）提示，经 `-gcflags=-d=ssa/check_bce/debug=1` 验证内层热点循环 **0 次边界检查**。
- 预计算 2× 滤波器系数并预分配滚动缓冲区。

### FFmpeg 路径与编码器探测缓存（`internal/audio/postprocess.go`）
- **`FindFFmpeg(cfg)`**：采用结构体键控的并发安全缓存（60 秒 TTL），热命中 **0 字节分配、0 次 `os.Stat`/`exec.LookPath`**。
- **`AvailableFormats(ffmpegBin)`**：按解析后的 FFmpeg 路径缓存编码器能力列表，仅执行一次 `ffmpeg -encoders`，避免状态/健康接口重复拉起子进程。

### HTTP Keep-Alive 连接池与 150ms 快速探活
- **推理连接池（`internal/tts/engine.go`）**：为访问 `gsv_server` 的 `http.Transport` 配置 `MaxIdleConns: 16`、`MaxIdleConnsPerHost: 16`、`IdleConnTimeout: 90s`、`DisableCompression: true`，复用本地 TCP 连接消除逐段握手开销。
- **快速启动探活（`internal/runtime/manager.go`）**：将 `waitHealth` 轮询间隔从 `1s` 缩短至 `150ms`，显著降低引擎冷启动就绪后的额外等待延迟。

---

## 2. Go 微基准与 FFmpeg 融合实测

测试环境：`windows/amd64` · Go `1.27.3` · Intel Core i5-13600KF（20 线程）· FFmpeg `8.1` · 执行命令：

```bash
go test -bench=. -benchmem ./internal/audio ./internal/tts
```

| 基准项 | 优化前 | 优化后 | 提升 | 内存 / 分配 |
|---|---:|---:|---:|---|
| `BenchmarkResampler48kTo24k-20` | `572,376 ns/op` | **`277,490 ns/op`** | **2.06× 更快** | `245,859 B/op` · `12 allocs/op`（原 `246,629 B/op` · `14 allocs/op`） |
| `BenchmarkFindFFmpeg-20` | `1,578,048 ns/op` | **`23.81 ns/op`** | **~66,277× 更快** | **`0 B/op` · `0 allocs/op`**（原 `62,408 B/op` · `933 allocs/op`） |
| `BenchmarkWAVEncode-20` | — | **`54,694 ns/op`** | — | `98,352 B/op` · `3 allocs/op` |
| `BenchmarkSegmenter-20` | — | **`3,233 ns/op`** | — | `2,592 B/op` · `15 allocs/op` |
| 真实 FFmpeg 后处理+转码 MP3（1 秒 24kHz PCM，5 次均值） | `89.56 ms`（双进程+临时 WAV） | **`56.87 ms`**（单通道管道） | **1.57× 更快** | **0 个磁盘临时文件** |

---

## 3. 真实硬件端到端基准（RTX 4070 Vulkan E2E）

以下数据来自真实上游 `Arutoria2024/Siyin` v1.1.0 运行时（`ggml_vulkan` / NVIDIA GeForce RTX 4070，默认 `voice=si`、`speed=0.88`、`sample_steps=4`，开启 FFmpeg BreathGuard + EQ 后处理，无音频结果缓存）的端到端实测：

| 场景 / 接口 | 实测耗时 | 输出规格 | 实测 RTF |
|---|---|---|---|
| 引擎冷启动（`siyin serve --autostart` → `/v1/health` `ok=true`） | **3.46 – 3.75 s** | 显存增量 ~2.2 GB | — |
| OpenAI `POST /v1/audio/speech`（中英混合 WAV，热态） | **1,092 ms**（TTFB 1,091 ms） | 24kHz mono WAV（7.82 s） | **0.140**（~7.1× RT） |
| OpenAI `POST /v1/audio/speech`（中英混合 MP3，热态） | **1,169 ms** | 24kHz 160kbps MP3（7.87 s） | **0.149**（~6.7× RT） |
| OpenAI `POST /v1/audio/speech`（短句 RP MP3，`speed=0.88`） | **640 ms** | 24kHz MP3（3.70 s） | **0.173**（~5.8× RT） |
| GPT-SoVITS v2 `GET /tts` / `POST /tts`（WAV，热态） | **705 – 851 ms** | 24kHz mono WAV | **~0.13**（~7.5× RT） |
| Streamable HTTP MCP `POST /mcp`（`tts_speak` WAV） | **769 ms** | 24kHz mono WAV（5.88 s） | **0.131**（~7.6× RT） |

> **纯 CPU 模式参考**：在 2–4 vCPU 无独立显卡云电脑 / VPS（编译开启 `-DGGML_NATIVE=ON`）上，生成 5 秒语音约需 **15–40 秒**，适合 Grok Bot 异步语音陪伴与后台作品库队列合成，详见 [cloud-and-cpu.md](cloud-and-cpu.md)。
