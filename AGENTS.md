# AGENTS.md — Siyin-Next AI 自主维护手册

本文件是面向所有 AI 编码与运维 Agent（Claude Code / Codex / Antigravity / Cursor / GitHub Copilot 等）的唯一事实来源。任何修改、上游同步审查、Bug 修复、新协议接入或发版前，**必须先完整阅读本文件**。

---

## 1. 项目定位与仓库边界

- **非官方二改定位**：本项目 **Siyin-Next** 仅为基于 [Arutoria2024/Siyin](https://github.com/Arutoria2024/Siyin)（MIT License）的**非官方社区二次修改与衍生项目**，专注修改与扩展**跨平台客户端（MyGo Native UI）、内嵌 Web 控制台、统一 CLI（`siyin`）、多协议 Bot / MCP TTS 网关（AstrBot / Meta Muse / Grok Bot / OpenAI TTS / GPT-SoVITS v2 / ElevenLabs 风格流式 / 双模 MCP）以及服务器/云端部署脚本**。
- **上游边界与非侵入式 RP 定位**：底层推理引擎为 [KakaruHayate/gsv.cpp](https://github.com/KakaruHayate/gsv.cpp) + [GPT-SoVITS](https://github.com/RVC-Boss/GPT-SoVITS)，跨平台 GUI 使用 [MyGo](https://mygo.run/)（`github.com/egoist/mygo` v1.0.0-beta.7 纯 Go Native UI）。本仓库**不包含、不修改，也不主张**上游音色权重（`si`/「祀」）、参考音频、`gsv.cpp` 或 `GPT-SoVITS` 的版权；面向角色扮演（RP）场景时仅定位为**不改动用户现有人设 Prompt / 世界书 / Skill / MCP 的零侵入发语音辅助插件**（见 `docs/roleplay-guide.md`）。
- **控制面与推理面分离**：
  - 本仓库自有代码（Go）：`cmd/`、`internal/`、`integrations/`、`mygo.config.ts`、`.github/workflows/`
  - 上游同步受管路径（由 `upstream/lock.json` 与 `siyin sync` 管理）：`sidecar/`、`upstream/voices/`、`docs/runtime-lock.json`、`docs/人声呼吸抑制与EQ处理规范.md`、`docs/licenses/`
  - **永不入库**：GGUF 模型权重、`gsv_server` 二进制、Python 运行时、FFmpeg、`config.json` / `siyin.json`、真实 API Token、用户作品（`out/`、`*.sqlite`、`*.wav`、`dist/`、`bin/`）。

### 代码地图

| 路径 | 职责 | 依赖约束 |
|---|---|---|
| `internal/version/` | 构建版本元数据（`Version`/`Commit`/`BuildTime`/编译期锁定官方仓库 `Repo`）与 `CompareSemver` | 纯 Go 标准库（WASM 安全） |
| `internal/api/` | 共享零依赖 DTO（Task / GPU / Upstream / `AppUpdateStatus` / `UpdateConfigRequest`） | **严禁**引入第三方依赖或 SQLite |
| `internal/config/` | 配置加载、旧版迁移、`@APP_ROOT@` 展开、OS AppData / `portable.flag` / `sidecar/` 路径解析、`NetworkConfig.AllowRemoteAdmin`、`UpdateConfig`、动态扫描上游 `models/voices/*/manifest.json`、客户端 Profile 存储与 `EnsureLocalToken` | 纯 Go 标准库 |
| `internal/auth/` | 角色分级（`admin` / `client`）多 Token 鉴权、吊销、可信反代 `X-Forwarded-For`、限流与防爆破 | 纯 Go 标准库 |
| `internal/audio/` | WAV 读写、对称 63-tap Blackman-sinc 抗混叠重采样（48k→24k）、`PolishAndTranscodePCM` 单次管道融合 FFmpeg 后处理与多格式转码（含 `FindFFmpeg`/`AvailableFormats` 缓存与并发信号量）、音频标准化导入 | 仅 `internal/config` |
| `internal/tts/` | 中英不断词 `Segmenter`、`gsv.cpp` 客户端、流水线并发流式合成、跨进程 GPU 推理互斥锁 | 桌面/服务端 |
| `internal/runtime/` | 跨平台托管 `text_sidecar` → `gsv_server` → 加载音色、`ResolveDevice` 自动 GPU 探测与无 GPU 自动 CPU 回退（含 CPU 线程与慢启动超时策略）、按所有权安全停进程、分卷安装器（含镜像前缀/代理与 SHA-256 校验）、Windows 局域网防火墙规则管理、`nvidia-smi` 遥测与 `doctor` | 仅桌面/服务端 |
| `internal/workbench/` | 纯 Go SQLite（`modernc.org/sqlite`）作品库、断点续合、温控滞回（80°C/75°C）、非阻塞导出、波形与音频导入 | 仅桌面/服务端 |
| `internal/mcp/` | 零依赖 JSON-RPC 2.0 MCP（7 工具，stdio + Streamable HTTP 双模） | 服务端 |
| `internal/update/` | 非阻塞 GitHub Release 更新检测器（固定查询 `version.Repo`，12h 缓存 TTL、代理兼容、离线/404 优雅降级） | 服务端 / CLI |
| `internal/webpanel/` | 零外部 CDN 依赖内嵌 Server Web Control Panel（`//go:embed static/*`，挂载于 `/web/`） | 服务端（仅标准库） |
| `internal/gateway/` | 多协议 HTTP 网关（OpenAI TTS / GPT-SoVITS v2 / 原生流式 / 工作台 / 内嵌 `/web/` 控制台 / `/api/v1/update` 与管理接口 / `/mcp`）+ `--allow-remote-admin`、可选局域网与 TLS；含 `bot_compat_test.go` 全 Bot 协议一致性测试 | 服务端 |
| `internal/upstream/` | 上游 `Arutoria2024/Siyin` 更新检测（GitHub API）与安全路径同步 | 服务端 / CLI |
| `internal/client/` | 强类型 HTTP/流式客户端、`LivePCMDecoder`、`siyin://` 连接码编解码、防火墙/镜像安装与更新检查客户端方法 | **严禁**导入 `workbench`/`runtime`/`gateway`/`sqlite` |
| `internal/uiapp/` | MyGo v1.0 纯 Go Native UI（Signal 响应式、桌面 1280×840 / 移动自适应、平台 CJK 字体、GPU 图表、波形条、流式播放、导出保存对话框、顶栏更新轻提醒与设置页更新卡片、已保存服务端脱敏行、镜像输入与防火墙一键配置） | **严禁**导入 `workbench`/`runtime`/`gateway`/`sqlite` |
| `cmd/siyin/` | 单二进制跨平台 CLI（`serve` 含 `--device`/`SIYIN_DEVICE` 与 `--allow-remote-admin` / `setup` / `speak` / `mcp` / `tasks` / `status` / `doctor` / `sync` / `update` / `config`） | 桌面/服务器 |
| `cmd/siyin-app/` | MyGo 跨五端客户端入口（`host_desktop.go` 内嵌本地服务+托盘+AppData/便携模式+Windows 单实例互斥锁；`host_remote.go` 纯客户端供 `js/android/ios`） | 五端 + WASM |
| `scripts/` & `deploy/` | `gen_ico_from_logo.go`、`gen_winres.go`、`build-windows.ps1`、`setup-unix.sh`、`setup-cloud-cpu.sh`（Grok Bot 24/7 云电脑无 sudo CPU 安装）、`deploy-colab-gpu.sh` 与 `deploy/colab/Siyin_Next_Colab.ipynb`（按需云端 GPU Notebook，详见 `docs/cloud-and-cpu.md`） | 构建与云部署脚本 |
| `Dockerfile` / `docker/` / `docker-compose*.yml` | 多阶段 Linux 服务端容器构建、入口脚本、标准与 NVIDIA GPU Compose 编排（详阅 `docs/docker-server.md`） | 服务器容器部署 |
| `docs/` & 根文档 | 双语首页（`README.md` / `README.en.md`）、中英双语免责声明（`DISCLAIMER.md`）、架构总览（`docs/architecture.md`）、Bot 接入矩阵（`docs/bot-integrations.md`）、性能优化与基准（`docs/performance.md`）及各场景专题指南 | 文档与截图（`docs/images/`） |

---

## 2. 不可破坏的架构红线（Hard Invariants）

修改任何代码时，必须满足以下全部约束：

1. **移动端 / WASM 零 SQLite 隔离**：
   - `internal/version`、`internal/api`、`internal/client`、`internal/uiapp` 与 `cmd/siyin-app/host_remote.go` **绝对禁止**直接或间接引入 `modernc.org/sqlite`、`internal/workbench`、`internal/runtime`、`internal/gateway` 或 `internal/webpanel`。
   - 任何跨客户端/服务端复用的结构体必须放在 `internal/api/types.go`。
2. **安全与权限边界**：
   - 网关默认监听 `127.0.0.1`；严禁在无有效 Token 时监听非回环地址。
   - 所有 `/api/v1/admin/*`（启停服务、修改参数/参考音频、网络设置、签发/吊销 Token、更新配置、上游同步）及管理类 MCP 工具（`tts_set_params` / `tts_set_reference` / `tts_switch_voice`）**必须**校验 `principal.CanAdmin(!cfg.Network.AllowRemoteAdmin)`——默认 `AllowRemoteAdmin=false` 时强制要求 `admin` 角色且直连回环地址；仅当无头服务器/Docker 显式开启 `--allow-remote-admin`（`SIYIN_ALLOW_REMOTE_ADMIN=1`）时允许凭有效 `admin` Token 远程管理。
   - 内嵌 Web 控制台（`/web/`）仅下发静态前端资源不设 HTTP 鉴权，所有控制与数据 API 调用必须携带 Bearer Token；浏览器 `GET /`（`Accept: text/html`）重定向至 `/web/`，默认/JSON 客户端保持 JSON 服务发现不变。
   - `X-Forwarded-For` **仅**在直连对端命中 `network.trusted_proxies` 时采信，防止伪造 IP 绕过限流。
   - 停止本地进程时只终止由本实例托管的进程，**禁止**按 `python.exe` / `gsv_server.exe` 进程名全局查杀。
   - 更新检查源在编译期锁定为官方仓库 `version.Repo`（`VOfficial404/Siyin-Next`），`POST /api/v1/admin/update/config` 与 UI/CLI 禁止改写更新仓库（仅允许配置 `ignored_version` / `enabled`）。
   - 严禁在日志、提交记录、测试快照或 PR 正文中输出真实 API Token。
3. **音频与推理稳定性**：
   - 保留默认音色 `si` 的核心调优值：`speed_factor=0.88`、`sample_steps=4`（强制钳位 `>=1`，防止 DiT 0 步返回 HTTP 200 空体）、`text_split_method="cut0"`。
   - 保留 48kHz→24kHz 的抗混叠 FIR 低通滤波（18kHz 阻带衰减 >55 dB）与正确的 `1.0 → 0.0` 结尾淡出。
   - 后处理必须原子写且绝不覆盖原始音频（`raw_segments/`、`raw.wav` 独立保留）。
   - 作品库列表查询（`ListTasks`）与队列轮询禁止 `SELECT *` 读取长文 `text` 字段；导出不得阻塞正在进行的合成任务。
4. **外部协议与 Bot 契约兼容**：
   - 保持 OpenAI `/v1/audio/speech` + `/v1/models`、GPT-SoVITS v2 `/tts`、祀音原生 `/v1/text-to-speech/{voice}/stream`（含 `xi-api-key`、`pcm_24000`）+ `/v1/tts` + `/v1/tts/stream` 稳定可用。
   - 保留全部 7 个 MCP 工具名称不变：`tts_status`、`tts_list_voices`、`tts_speak`、`tts_set_params`、`tts_set_reference`、`tts_switch_voice`、`tts_warmup`。
5. **MyGo v1.0.0-beta.7 Native UI 规范**：
   - 使用声明式 Signal（`ui.NewSignal` / `ui.NewSignalFunc` / `ui.Show` / `ui.For`）。
   - 对非 `comparable` 类型（slice、含 slice/map 的 struct）监听重绘必须用 `ui.Effect`，不要用 `ui.Watch`。
   - 后台 goroutine 更新 UI Signal 必须通过 `ctx.Post(func() { ... })` 切回主线程。
   - UI 改动必须通过 `ui.NewTester` 同时验证桌面宽屏（`1200x800`）与移动窄屏（`390x844`）。
6. **上游归属、免责声明与非侵入式 RP 定位**：
   - 保留 `LICENSE`、`THIRD-PARTY-NOTICES.md`、`DISCLAIMER.md`、`README.md` 与 `README.en.md` 中的非官方二改定位、原仓库 `Arutoria2024/Siyin` 与上游组件出处声明以及完整免责声明；不得自行宣称第三方角色立绘、参考音频或模型权重已获公开商业再分发授权。
   - 任何面向 Bot 角色扮演（RP）的文档、UI 向导与 `SKILL*.md` 模板必须保持**零侵入发语音辅助**定位：只负责提取角色口语台词并调用 TTS 发语音，不得覆盖或重写用户已有的人设 Prompt、世界书或 RP Skill。

---

## 3. AI 自主维护标准作业流程（SOP）

### SOP A：处理上游同步 PR（`Arutoria2024/Siyin` 更新）

当 `.github/workflows/upstream-sync.yml` 自动提了 `chore/upstream-sync` PR，或用户要求“跟进上游更新”时，按以下顺序执行：

1. **检查上游变更范围**：
   - 对比 `upstream/lock.json` 前后 `commit` 与 `tag`，查看上游提交日志与变更文件（重点关注 `app/services/core.py`、`app/services/postprocess.py`、`app/frontend/`、`packaging/staging/app/models/voices/`、`docs/runtime-lock.json`、`docs/接入规范/`）。
2. **判断是否需要同步适配 Go 代码**：
   - **情况 1（仅 `sidecar/`、`upstream/voices/`、文档或小修）**：直接确认 `go vet ./...`、`go test -count=1 ./...` 和 7 目标交叉编译通过即可合并。
   - **情况 2（上游升级了 `gsv.cpp` 参数、新增语言/后处理滤波器参数、或发布了「通用音色版」）**：
     - 同步更新 `internal/tts/engine.go`（请求字段）、`internal/tts/segmenter.go`（语言白名单）、`internal/audio/postprocess.go`（滤镜链与参数边界）、`internal/config/voices.go`（新 manifest 字段）。
     - 为新增能力补充单元测试，更新 `docs/API_AND_MCP.md` 与 `docs/MODEL_AND_RUNTIME.md`。
   - **情况 3（上游引入破坏性接口变更或未知模型格式）**：在 PR 评论中列出具体不兼容点与推荐方案，**不要盲目强行合并**，等待人类确认。
3. **跑完第 4 节强制验收门禁后**，提交适配 commit 并更新 PR 描述（注明上游 tag/commit、适配点、实际执行的测试结果）。

### SOP B：日常功能开发与 Bug 修复

1. 修改前先定位所属包，遵守第 1 节目录地图与第 2 节红线。
2. 任何协议、鉴权、音频 DSP、队列或 UI 改动，必须补对应 `*_test.go` 回归测试（Mock Engine / `httptest` / `ui.NewTester`）。
3. 严禁修改 `sidecar/` 下游文件来绕过 Go 层问题（除非同步上游修复并在 `upstream/` 记录）。
4. 跑完第 4 节全部验收命令，再提交清晰、原子化的 commit（遵循 Conventional Commits：`feat:` / `fix:` / `chore:` / `docs:` / `refactor:`）。

### SOP C：新增或调整 Bot 接入支持（AstrBot / Muse / Grok Bot 等）

1. 优先复用现有标准协议（OpenAI `/v1/audio/speech`、GPT-SoVITS `/tts`、ElevenLabs 兼容流式、HTTP MCP），尽量不为了单个 Bot 增加碎片化私有端点。
2. 若新 Bot 需要特殊 header、字段别名或音频格式，在 `internal/gateway/server.go` 做兼容映射并补 `internal/gateway/server_test.go` 契约测试。
3. 在 `integrations/<bot-name>/` 下提供脱敏配置模板与 `README.md`，并在其中统一示范使用 `client` 角色独立 Token（严禁示范用 `admin` Token 给外部 Bot）；涉及角色扮演（RP）的辅助 Skill 必须遵循 `docs/roleplay-guide.md` 的零侵入发语音辅助规范。

### SOP D：发版与多平台构建

1. 确认 `go.mod` 模块路径、版本号（`internal/version/version.go` 的 `Version` 与 `mygo.config.ts` 的 `version`）一致；CI（`.github/workflows/release.yml`）与 `Dockerfile` 通过 `-ldflags` 注入 `internal/version.{Version,Commit,BuildTime}`。
2. 检查 `git status` 确保无模型、真实配置（`siyin.json` / `profiles.json`）、Token、临时音频、生成 `.syso` 或二进制残留。
3. 跑完第 4 节强制验收门禁与 7 目标交叉编译；Windows GUI 带高可见度多尺寸图标发布包使用 `scripts/build-windows.ps1`（修改 Logo 后可加 `-RegenIcon` 调用 `scripts/gen_ico_from_logo.go`，内部由 `scripts/gen_winres.go` 生成 `.syso` 并以 `-ldflags="-s -w -H=windowsgui"` 打包）；推送 `v*` 标签自动触发 `.github/workflows/release.yml` 产出全平台二进制与 `SHA256SUMS.txt`；服务器容器通过 `docker compose` / `docker-compose.gpu.yml` 构建发布（见 `docs/docker-server.md`）；移动端 `.apk`/`.ipa` 使用 `mygo build -platform <target>`。

---

## 4. 强制验收门禁（每次提交 / 合并前必跑）

在宣告任何任务完成前，AI **必须**实际执行以下命令并全部通过（禁止口头假设通过）：

```bash
# 1. 静态检查
go vet ./...

# 2. 全量单元测试（含抗混叠重采样、RBAC 越权回归、多协议网关、Web 控制台、更新检测、上游同步、MyGo 无头 UI 测试）
go test -count=1 ./...

# 3. 桌面与移动端/WASM 跨平台零 CGO 编译验证（尤其 js/wasm 用于防 SQLite 依赖泄漏！）
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o dist/siyin-windows-amd64.exe ./cmd/siyin
CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -o dist/siyin-darwin-arm64      ./cmd/siyin
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -o dist/siyin-linux-amd64       ./cmd/siyin
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o dist/siyin-app-windows-amd64.exe ./cmd/siyin-app
CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -o dist/siyin-app-darwin-arm64      ./cmd/siyin-app
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -o dist/siyin-app-linux-amd64       ./cmd/siyin-app
CGO_ENABLED=0 GOOS=js      GOARCH=wasm  go build -o dist/siyin-app.wasm              ./cmd/siyin-app

# 4. 秘密与大文件泄漏检查（确认待提交内容不含真实 token / sqlite / wav / gguf / exe）
git status --short
```

> **Windows 离线/代理提示**：如遇 `proxy.golang.org` 连接中断，可设置 `GOPROXY=https://goproxy.cn,https://proxy.golang.org,direct`。本机需要 Go `1.27.3+`。

---

## 5. 汇报约定

每次维护结束向用户汇报时，必须包含：
1. 实际修改的文件清单与关键变更；
2. 实际运行了哪些验证命令与真实通过结果（未验证项需明示，不得把旧结果当新结果）；
3. 若涉及上游同步或破坏性变更，明确指出需要用户关注或决策的点。
