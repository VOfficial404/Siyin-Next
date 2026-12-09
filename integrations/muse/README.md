# Meta Muse 接入祀音 (Siyin-Next) 指南

> 适用于 **Meta Muse** 个人 AI Agent（运行于云端 Secure VM，原生支持 Agent Skills `SKILL.md` 与远端 MCP 连接器）。
> **定位说明**：Siyin-Next 是基于 [Arutoria2024/Siyin](https://github.com/Arutoria2024/Siyin) 的非官方社区二改客户端与多协议网关；角色扮演模板为**零侵入发语音辅助插件**，不改动你已有的人设 Prompt 或 RP Skill（详阅 [docs/roleplay-guide.md](../../docs/roleplay-guide.md)）。

## 第一步：建立公网 HTTPS 隧道

Meta Muse 运行在云端隔离虚拟机中，需要公网 HTTPS 地址连回你的本地 Windows 电脑：

```powershell
# 使用 Cloudflare Tunnel 快速映射本地 9881 端口（无需公网 IP）
cloudflared tunnel --url http://127.0.0.1:9881
```

或在已安装 Tailscale 的环境下使用 `tailscale funnel 9881`，然后把得到的 `https://...` 地址填入 Siyin-Next「接入 Bot → 隧道 / Tailscale」。

## 第二步：签发只读 Key 并二选一接入

### 方案 A：导入 `SKILL.md`（推荐）
- 在 Siyin-Next「接入 Bot → Meta Muse」点击「为 Meta Muse 生成专属 Key」，然后「复制 SKILL.md」或「导出 SKILL.md」导入 Muse Skills / Muse Code。
- 提供两套脱敏模板：日常语音版 [SKILL.md](SKILL.md) 与**零侵入 RP 发语音辅助版** [SKILL-roleplay.md](SKILL-roleplay.md)（与你已有的人设/世界书/RP Skill 和平共存，仅负责把角色口语台词转成 MP3 发出）。

### 方案 B：配置远端 Streamable HTTP MCP
- Endpoint: `https://<你的隧道域名>/mcp`
- Header: `Authorization: Bearer <专属只读 Key>`
- 支持 `tts_speak(text, format="mp3", return_audio=true)` 返回标准 MCP `audio` 内容块，同时返回可鉴权下载的 `audio_url`（`/api/v1/mcp/audio/{id}`），彻底避开云端虚拟机无法访问 Windows 本地路径的问题。
- 若搭配已有 RP Prompt 使用，可在原 Prompt 末尾追加 [docs/roleplay-guide.md](../../docs/roleplay-guide.md) 中的 3~5 行发语音规则，模型即可在保持原有人设的前提下自动提取纯口语台词调用 `tts_speak`。
