# CLAUDE.md

请先完整阅读根目录的 [AGENTS.md](AGENTS.md)，该文件包含本项目的架构地图、硬性红线、上游 `Arutoria2024/Siyin` 同步 SOP、功能开发 SOP 与强制验收门禁。

## 速查红线
1. **移动端 / WASM 零 SQLite**：`internal/api`、`internal/client`、`internal/uiapp` 严禁引入 `modernc.org/sqlite`、`workbench`、`runtime` 或 `gateway`；每次修改必须验证 `CGO_ENABLED=0 GOOS=js GOARCH=wasm go build ./cmd/siyin-app`。
2. **权限红线**：`/api/v1/admin/*` 与管理类 MCP 工具必须保持 `principal.CanAdmin(true)`（仅本机回环 + `admin` 角色）；Bot 一律使用 `client` 角色独立 Token。
3. **音频与契约**：保持 `si` 默认 `speed=0.88`、`sample_steps=4`（`>=1`）、48k→24k FIR 抗混叠重采样，以及 OpenAI `/v1/audio/speech`、GPT-SoVITS `/tts`、原生流式与 7 个 MCP 工具兼容。
4. **MyGo v1.0.0-beta.7**：使用 Signal 响应式 UI，非 `comparable` 类型监听用 `ui.Effect`，跨线程更新用 `ctx.Post(...)`，并用 `ui.NewTester` 验证 `1200x800` 与 `390x844`。
5. **提交前必跑**：`go vet ./...`、`go test -count=1 ./...` 与 `AGENTS.md` 第 4 节的 7 目标交叉编译。
