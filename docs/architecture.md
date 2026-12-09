# Siyin-Next 系统架构说明

> **定位说明**：Siyin-Next 是基于 [Arutoria2024/Siyin](https://github.com/Arutoria2024/Siyin) 的非官方社区二改项目，负责控制面网关、跨平台客户端、Web 控制台与部署层；底层语音推理完全复用上游 `gsv.cpp` 与 `sidecar/text_sidecar.py`。

---

## 1. 整体拓扑与进程解耦（C/S 分离）

Siyin-Next 采用清晰的**客户端 / 控制面 / 推理面三层解耦**设计：

```text
  MyGo Native UI (Win / macOS / Linux / Android / iOS / WASM)
  Web 控制面板 (/web/) · siyin CLI · AstrBot / Grok Bot / Muse / MCP
                             │
                             │ HTTP/HTTPS (OpenAI TTS / GPT-SoVITS v2 / Stream / Workbench / MCP)
                             ▼
  ┌──────────────────────────────────────────────────────────────────┐
  │  Siyin-Next Go 控制面 (`internal/gateway` + `internal/workbench`) │
  │  · 回环监听: 127.0.0.1:9881（默认，含内嵌 /web/ 控制台）           │
  │  · 局域网监听: 0.0.0.0:9890（可选 --lan + 可选 TLS）               │
  │  · RBAC 多 Token · 抗混叠重采样 · 单通道 FFmpeg 融合 · SQLite WAL │
  └───────────────┬────────────────────────────────┬─────────────────┘
                  │ HTTP Keep-Alive                │ stdin/stdout 管道 (单次进程)
                  ▼                                ▼
     gsv_server (127.0.0.1:9880)             FFmpeg (可选)
     GGML Vulkan / CUDA / Metal / CPU        BreathGuard + EQ + 编码
                  │
                  ▼
     sidecar/text_sidecar.py (127.0.0.1:9882)
     GPT-SoVITS G2P / BERT 文本前端
```

- **桌面端自动托管**：`cmd/siyin-app/host_desktop.go` 在 Windows / macOS / Linux 上内嵌本地控制面服务、系统托盘与 Windows 单实例互斥锁（重复启动自动唤起已有窗口），用户打开 App 即可直接使用，也支持切换到任意远端网关。
- **数据目录解析**：默认遵循系统 AppData 规范（Windows `%LocalAppData%\Siyin-Next`、macOS `~/Library/Application Support/Siyin-Next`、Linux `~/.local/share/siyin-next`）；在可执行文件同目录放置 `portable.flag` 切换便携模式（`<exeDir>/data`），亦可通过 `--app-root` 或 `SIYIN_APP_ROOT` 指定已有原版 `Arutoria2024/Siyin` 目录。

---

## 2. MyGo Native UI 与移动端 / WASM 零 SQLite 边界

跨平台客户端由 **[MyGo](https://mygo.run/)**（`github.com/egoist/mygo` 纯 Go Native UI，GPU 渲染、零 WebView、无 CGO）构建，同一份代码覆盖 6 个平台：

- **自适应布局**：桌面宽屏（`1280×840`，左侧导航栏 + 系统托盘 + 平台原生 CJK 字体 + 自动亮暗主题）与移动窄屏（`390×844`，底部标签栏）共享同一套声明式 Signal 状态树。
- **严格依赖隔离（Hard Invariant）**：
  - 客户端层：`internal/version`、`internal/api`、`internal/client`、`internal/uiapp`、`cmd/siyin-app/host_remote.go`
  - 服务端层：`internal/workbench`（含 `modernc.org/sqlite`）、`internal/runtime`、`internal/gateway`、`internal/webpanel`
  - 客户端层**严禁**直接或间接引入 SQLite 或任何服务端包；所有跨端 DTO 集中于零依赖的 `internal/api`。每次 CI 都会通过 `GOOS=js GOARCH=wasm go build ./cmd/siyin-app` 验证零 SQLite 泄漏。
- **跨端音频播放**：通过 `mygo/audio` 与 `internal/client` 的 `LivePCMDecoder` 支持低延迟实时流式试听、作品回放及原生文件保存对话框。

---

## 3. Go 多协议网关与零依赖 Web 控制台

`internal/gateway` 将所有外部接口收敛至单个无 CGO Go 服务：

- **OpenAI TTS 兼容**：`POST /v1/audio/speech`、`GET /v1/models`（自动将 `alloy` 等占位音色映射为默认音色 `si`）。
- **GPT-SoVITS API v2 兼容**：`GET/POST /tts`（兼容 `?token=` 查询鉴权与社区插件扩展字段）。
- **祀音原生 & ElevenLabs 风格流式**：`POST /v1/text-to-speech/{voice}/stream`（兼容 `xi-api-key`、`pcm_24000`）、`POST /v1/tts`、`POST /v1/tts/stream`。
- **双模 MCP（7 工具）**：本机 `siyin mcp`（stdio）与远端 `POST /mcp`（Streamable HTTP），`tts_speak(return_audio=true)` 同时返回标准 MCP 音频块与带鉴权的 `/api/v1/mcp/audio/{id}` 下载路径。
- **内嵌 Web 控制台（`internal/webpanel`）**：通过 `//go:embed static/*` 打包零外部 CDN 依赖的静态前端，挂载于 `/web/`。浏览器携带 `Accept: text/html` 访问根路径 `/` 时自动跳转 `/web/`，API 客户端访问 `/` 保持 JSON 服务发现响应不变。

协议细节见 [API_AND_MCP.md](API_AND_MCP.md)。

---

## 4. 推理托管与音频流水线

- **设备自动探测与 CPU 回退（`internal/runtime`）**：`ResolveDevice` 支持 `auto`、`cuda`、`vulkan`、`metal`、`cpu`。无独立 GPU 时自动优雅回退 `cpu` 模式（配合 `OMP_NUM_THREADS` 与 180 秒冷启动 / 10 分钟慢合成超时兜底），健康探测间隔为 `150ms`。
- **进程所有权安全关停**：仅终止由当前实例启动并追踪的子进程，严禁按进程名全局查杀 `python` 或 `gsv_server`。
- **跨进程推理互斥锁（`internal/tts`）**：防止并发请求冲垮显存或打乱 `gsv_server` 状态；长文本通过中英不断词 `Segmenter` 分段并按序流式输出。
- **抗混叠与单通道 FFmpeg 融合（`internal/audio`）**：48kHz→24kHz 采用对称 63-tap Blackman-sinc 低通抗混叠 FIR（18kHz 阻带衰减 >55 dB），HTTP/MCP 同步接口采用单次管道 FFmpeg 融合后处理与转码，零磁盘临时 WAV I/O。详见 [performance.md](performance.md)。

---

## 5. SQLite WAL 作品库与温控队列

`internal/workbench` 使用纯 Go `modernc.org/sqlite` 持久化长文任务库（`<dataDir>/library.sqlite`）：

- **WAL 并发与崩溃恢复**：开启 `journal_mode=WAL`、`busy_timeout=15000`、`MaxOpenConns(4)`；启动时自动将异常中断的 `queued`/`running`/`stopping` 任务标记为 `interrupted`，支持断点续合。
- **轻量列表扫描与非阻塞导出**：`ListTasks` 与队列轮询不查询长文全文 `text` 字段；多格式导出不阻塞正在进行的语音合成。
- **原声隔离**：后处理采用原子写，始终保留原始分段与 `raw.wav`，绝不覆盖原始合成音频。
- **GPU 温控滞回**：通过 `nvidia-smi` 轮询温度，80°C 自动暂停队列、降至 75°C 恢复。

---

## 6. 安全模型、RBAC 与回环管理边界

`internal/auth` 实现角色分级多 Token 鉴权（热更新、独立命名与随时吊销）：

| 角色 | 典型用途 | 允许操作 | 限制 |
|---|---|---|---|
| `admin` | 本机桌面端 / 本机 CLI / 服务器管理员 | 全部接口与管理操作 | 默认仅允许 `127.0.0.1` / `::1` 直连访问 `/api/v1/admin/*` 与管理类 MCP 工具 |
| `client` | AstrBot / Grok Bot / Muse / 手机端 | TTS 合成、流式试听、作品库读写与导出、只读/合成 MCP | 严禁启停服务、修改参考音频/参数、变更网络或 Token |

- **远程管理显式开启**：仅当无头 Linux 或 Docker 显式启用 `--allow-remote-admin`（或 `SIYIN_ALLOW_REMOTE_ADMIN=1`）时，`principal.CanAdmin(!cfg.Network.AllowRemoteAdmin)` 才允许携带强 `admin` Token 远程管理。
- **反代防伪造与限流**：仅当直连对端命中 `network.trusted_proxies` 时采信 `X-Forwarded-For`，配合请求限流与防爆破。非回环监听无有效 Token 时拒绝启动。

---

## 7. 编译期锁定 GitHub 更新检测

`internal/version` + `internal/update` 提供非侵入式版本更新提醒：

- **仓库源不可篡改**：更新源在编译期锁定为 `version.Repo`（`Arutoria2024/Siyin-Next`）；`POST /api/v1/admin/update/config`、UI 与 CLI 仅允许修改 `enabled` 与 `ignored_version`，无法在运行时重定向至第三方仓库。
- **非阻塞与离线降级**：12 小时缓存 TTL、兼容 HTTP 代理、离线或 404 时静默降级，绝不阻断服务或桌面端启动。

---

## 8. 核心代码包地图

| 路径 | 职责 | 关键约束 |
|---|---|---|
| `internal/version/` | 版本元数据、编译期锁定 `Repo`、`CompareSemver` | 纯标准库（WASM 安全） |
| `internal/api/` | 跨端共享零依赖 DTO | 严禁引入 SQLite 或第三方库 |
| `internal/client/` | 强类型 HTTP/流式客户端、`LivePCMDecoder`、`siyin://` 编解码 | 严禁引入服务端包 |
| `internal/uiapp/` | MyGo Native UI（桌面 + 移动 + WASM 自适应） | 严禁引入服务端包 |
| `internal/config/` | 配置迁移、AppData/`portable.flag`、音色 manifest 扫描 | 纯标准库 |
| `internal/auth/` | `admin`/`client` RBAC、可信代理、限流 | 纯标准库 |
| `internal/audio/` | 对称 FIR 重采样、单通道 FFmpeg 融合、WAV/导出 | 仅依赖 `internal/config` |
| `internal/tts/` | 不断词分段、Keep-Alive 引擎客户端、流式流水线、推理锁 | 桌面/服务端 |
| `internal/runtime/` | 侧车与引擎托管、设备自动探测、分卷安装器、防火墙、遥测 | 桌面/服务端 |
| `internal/workbench/` | 纯 Go SQLite WAL 作品库、断点续合、温控、波形 | 桌面/服务端 |
| `internal/mcp/` | 零依赖 JSON-RPC 2.0 双模 MCP（7 工具） | 服务端 |
| `internal/webpanel/` | 零 CDN 内嵌 Web 控制面板（`/web/`） | 服务端（标准库） |
| `internal/gateway/` | 多协议 HTTP 网关与管理 API | 服务端 |
| `internal/update/` & `internal/upstream/` | 编译期锁定应用更新检查 / 上游资产安全同步 | 服务端 / CLI |
