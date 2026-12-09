# Bot、AI Agent 与多端接入总览

Siyin-Next 通过单一控制面同时暴露 **OpenAI TTS**、**GPT-SoVITS v2**、**祀音原生 / ElevenLabs 风格流式** 与 **双模 MCP（stdio + Streamable HTTP）**，桌面端与 Web 控制台的 **「接入 Bot」向导** 可一键生成脱敏配置与专属只读密钥。

<p align="center">
  <img src="images/bot-wizard-dark.png" width="720" alt="Siyin-Next Bot Integration Wizard">
</p>

---

## 1. 接入协议与平台矩阵

| 目标平台 / 客户端 | 推荐协议 | 网络路径 | 角色扮演 (RP) 支持 | 详细指南与模板 |
|---|---|---|---|---|
| **AstrBot** | OpenAI TTS (`/v1/audio/speech`) 或 GPT-SoVITS (`/tts`) | 本机 / 局域网 / 反代 | 3 行追加规则 + 可选动作清洗正则 | [integrations/astrbot/README.md](../integrations/astrbot/README.md) |
| **Grok Bot（云电脑本机 CPU）** | OpenAI TTS (`SKILL.md` + `curl`) | `127.0.0.1:9881`（零穿透，24/7） | 零侵入纯发语音 Skill | [integrations/grok-bot/README.md](../integrations/grok-bot/README.md) |
| **Grok Bot（远端 GPU）** | OpenAI TTS (`SKILL.md`) 或 HTTP MCP (`/mcp`) | Tailscale（推荐）或 HTTPS 隧道 | 零侵入纯发语音 Skill / MCP | [integrations/grok-bot/SKILL-roleplay.md](../integrations/grok-bot/SKILL-roleplay.md) |
| **Meta Muse** | OpenAI TTS (`SKILL.md`) 或 HTTP MCP (`/mcp`) | Cloudflare Tunnel / Tailscale Funnel | 零侵入纯发语音 Skill / MCP | [integrations/muse/README.md](../integrations/muse/README.md) |
| **Claude Desktop / Cursor** | 本地 stdio MCP (`siyin mcp`) 或远端 HTTP MCP (`/mcp`) | 本机 stdio / HTTPS | 追加发语音规则调用 `tts_speak` | [integrations/mcp/](../integrations/mcp/) · [API_AND_MCP.md](API_AND_MCP.md) |
| **手机 / 远端桌面 / Web** | Workbench + 原生流式 API | 局域网 / Tailscale / HTTPS | 完整工作台 + 实时试听 | 下方 `siyin://` 一键配对 |

---

## 2. 安全前提：始终为外部 Bot 签发只读 `client` Token

严禁将 `admin` Token 填入外部 Bot 或云端 Skill。先为每个 Bot 签发独立 `client` Token（仅可合成语音与读写作品库，无法修改服务参数、启停引擎或管理密钥，且支持随时单独吊销）：

```bash
siyin config create-token --name "AstrBot" --role client
siyin config create-token --name "GrokBot" --role client
```

> 也可直接在桌面端或 Web 控制台的 **「接入 Bot」** 页点击 **「生成专属 Key」**。

---

## 3. 各平台快速要点

### AstrBot
- **方式一（推荐）**：在 AstrBot 新增 **OpenAI TTS** Provider，填入 `http://<host>:<port>/v1`、`siyin_cli_...`、`model: siyin-v5turbo`、`voice: si`、`format: mp3`（参考 [provider_openai.json](../integrations/astrbot/provider_openai.json)）。
- **方式二**：使用 **GPT-SoVITS** Provider 指向 `http://<host>:<port>/tts`（同时支持 `Authorization: Bearer` 与 `?token=` 查询参数，参考 [provider_gptsovits.json](../integrations/astrbot/provider_gptsovits.json)）。

### Grok Bot（双模式互补）
- **24/7 省心常驻（云电脑本机 CPU，零穿透）**：在 Grok Bot Linux 云电脑运行 `bash scripts/setup-cloud-cpu.sh --build-gsv --download-models`，直连 `127.0.0.1:9881` 并导入 [SKILL-local-cpu.md](../integrations/grok-bot/SKILL-local-cpu.md)。硬件选型详见 [cloud-and-cpu.md](cloud-and-cpu.md)。
- **<1 秒极速响应（远端 GPU）**：通过 Grok Bot 原生 **Tailscale** 或 Cloudflare HTTPS 隧道连接本地 PC / 云 GPU，导入 [SKILL.md](../integrations/grok-bot/SKILL.md) / [SKILL-roleplay.md](../integrations/grok-bot/SKILL-roleplay.md)，或在 `Connect apps` 直接挂载 `<你的地址>/mcp`。

### Meta Muse
- 通过 `cloudflared tunnel --url http://127.0.0.1:9881` 或 `tailscale funnel 9881` 暴露 HTTPS 地址，导入 [integrations/muse/SKILL.md](../integrations/muse/SKILL.md) / [SKILL-roleplay.md](../integrations/muse/SKILL-roleplay.md)（配置模板见 [tts-config.json](../integrations/muse/tts-config.json)）。
- 或直接挂载远端 Streamable HTTP MCP（`/mcp`），调用 `tts_speak(text, format="mp3", return_audio=true)` 返回标准 MCP 音频内容块及可鉴权下载的 `audio_url`。

### Claude Desktop / Cursor / 自定义 Agent（MCP）
- **本机 stdio**：直接执行 `siyin mcp`，模板见 [integrations/mcp/stdio_mcp.json](../integrations/mcp/stdio_mcp.json)。
- **远端 HTTP**：连接 `POST /mcp` 并携带 `Authorization: Bearer <client-token>`，模板见 [integrations/mcp/http_mcp.json](../integrations/mcp/http_mcp.json)。
- 全部 7 个工具与 RBAC 权限划分见 [API_AND_MCP.md](API_AND_MCP.md)。

### 手机端与远端客户端（`siyin://` 一键配对）
- 在桌面端或 Web 控制台开启局域网监听（`9890`）或配置反代/隧道后，进入 **「接入 Bot → 手机 / 远程设备」** 生成带只读 `client` Token 的 `siyin://connect?...` 配对码。
- 在 Android / iOS / 远端桌面 / WebAssembly 客户端粘贴该配对码即可完成连接，客户端以纯远程模式运行（零本地模型、零 SQLite 依赖）。

---

## 4. 角色扮演（RP）零侵入发语音辅助

如果你已经拥有自己打磨好的人设 Prompt、世界书 / Lorebook、RP Skill 或专属 MCP，**无需改动原有设定**。Siyin-Next 仅作为可插拔的「发语音外挂」剥离 `*动作*` / `（旁白）` 并朗读角色口语台词，支持按情绪微调语速（`0.82` / `0.88` / `0.95`）。

完整 3~5 行追加规则、AstrBot 清洗正则与 Grok Bot / Muse 共存模板见 **[docs/roleplay-guide.md](roleplay-guide.md)**。
