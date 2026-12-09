# 角色扮演 (RP) 零侵入发语音辅助接入指南

> **定位说明（零侵入发语音插件）**：正在玩角色扮演（RP）的你，大概率**已经有了自己打磨好的人设 Prompt、世界书 / Lorebook、RP Skill 或专属 MCP**。
> **Siyin-Next（非官方二改客户端/网关）绝不会替你重写角色、干涉人设或改动剧情**——它只是一个**可插拔的发语音辅助能力（Voice Add-on）**：在你现有 RP 体系保持 100% 不变的前提下，把角色真正说出口的台词转成自然语音条发出。

---

## 一、通用追加规则（3~5 行，直接贴到你已有 Prompt / Skill 末尾）

不需要改动你原来的人设、世界观或文风，只需在现有 System Prompt 或 RP Skill 末尾追加下面这几行即可：

```text
【语音发送辅助规则（不改动现有人设与剧情）】
- 文字回复继续完全按现有人设、文风与动作描写输出。
- 仅在需要附带语音条时调用祀音 TTS：发给 TTS 的文本只提取角色真正开口说的口语台词，跳过 `*动作*`、（神态/旁白）、【系统提示】、Markdown 符号与 Emoji。
- 单条语音尽量取 1~3 句自然短台词（约 15~120 字）；可按当前语气微调 speed（低语/温柔 0.82，日常默认 0.88，轻快/俏皮 0.95）。
```

### 可选：情绪 → 语速 (`speed`) 速查表

| 角色当下语气 | 推荐 `speed` | 适用场景 |
|---|---|---|
| 低语 / 温柔 / 认真 | `0.82`（`0.80~0.84`） | 轻声安慰、睡前闲聊、情绪低落或认真倾听 |
| 日常自然对话 | `0.88`（`si` 默认推荐） | 绝大多数聊天与剧情对话，最贴近自然口语 |
| 开心 / 轻快 / 俏皮 | `0.95`（`0.93~0.98`） | 吐槽、撒娇、兴奋分享、节奏明快的互动 |

> **说明**：中英混合台词保持默认 `text_lang=auto` 即可；用中文逗号、省略号（`……`）和自然语气词即可带来呼吸停顿，无需改写你的原始文风。

---

## 二、AstrBot（保留原有人设，仅附加发语音规则 + 可选动作过滤正则）

AstrBot 已有独立的人格（Persona）配置，接入祀音只需挂接 TTS 服务商并可选开启清洗正则，完全不碰你的角色设定：

1. **接入 TTS 服务商**：在 AstrBot WebUI → `配置 → 服务提供商 → TTS` 选择 `OpenAI TTS`（或 `Universal TTS` 插件），填入：
   - Base URL：`http://<host>:<port>/v1`
   - API Key：在 Siyin-Next 签发的只读 `client` Token
   - Model：`siyin-v5turbo`，Voice：`si`，Format：`mp3`
2. **可选：防念出动作/旁白的清洗正则**（填入 TTS 插件过滤规则，无需修改 LLM 输出习惯）：
   ```regex
   (\*[^*]*\*|（[^）]*）|\([^)]*\)|【[^】]*】|\[[^\]]*\]|`[^`]*`)
   ```
3. **可选：触发频率参考**：
   - 私聊语音陪伴：`prob = 100`、`cooldown = 3`、`text_limit = 180`
   - 群聊防刷屏：`prob = 30 ~ 50`、`cooldown = 8`、`text_limit = 150`
4. **可选：在已有 Persona 末尾追加发语音辅助规则**（保留你原本全部人设，仅在最后贴上）：
   ```text
   【发语音辅助规则】保持你原有的人设、语气与动作描写不变。若本轮需要转为语音，仅朗读角色开口说出的口语台词，避免把 *动作*、（旁白）、Markdown 符号或 Emoji 混入台词正文中；单次口语台词尽量自然简短（1~3 句，约 15~120 字）。
   ```

---

## 三、Grok Bot（轻量纯发语音辅助 Skill / MCP，与已有 RP 体系和平共存）

无论你在 Grok Bot 里已经配置了自定义指令、世界书还是其它 RP Skill，都只需额外导入一个**纯发语音辅助 Skill**（或挂载远端 MCP）即可：

- **方案 A：云电脑本机 CPU 模式（24/7 常驻、零穿透）**
  - 按 [integrations/grok-bot/README.md](../integrations/grok-bot/README.md) 运行 `scripts/setup-cloud-cpu.sh` 后，导入 [integrations/grok-bot/SKILL-local-cpu.md](../integrations/grok-bot/SKILL-local-cpu.md)。
  - 其中的 RP 章节只负责「提取纯口语台词 → 调用 `http://127.0.0.1:9881/v1/audio/speech`（`--max-time 180`）→ 发送 MP3 语音条」，不干预你的角色扮演指令。
- **方案 B：远端 GPU 主机（~0.8 秒极速响应，Tailscale / Cloudflare Tunnel）**
  - 在 Siyin-Next 桌面端或 Web 控制台 `接入 Bot → Grok Bot` 切到 **「角色扮演 (RP)」**，复制/导出纯发语音辅助技能（源码模板见 [integrations/grok-bot/SKILL-roleplay.md](../integrations/grok-bot/SKILL-roleplay.md)），导入 Grok Bot 的 Private Skills。
- **方案 C：远端 Streamable HTTP MCP（最轻量、不占 Skill 位）**
  - 在 Grok Bot `Connect apps` 接入 `<你的地址>/mcp`（Header：`Authorization: Bearer <只读 client Token>`）。
  - 只需在你已有 RP Prompt 末尾加上第一节的 3~5 行追加规则，模型就会在合适时机直接调用：
    ```json
    tts_speak(text="这里仅放角色说出口的纯台词", format="mp3", speed_factor=0.88, return_audio=true)
    ```

---

## 四、Meta Muse（纯发语音辅助 Skill / 远端 MCP）

Meta Muse 运行在云端 Secure VM 中，先通过 `cloudflared tunnel --url http://127.0.0.1:9881` 或 `tailscale funnel 9881` 暴露 HTTPS 地址并填入 Siyin-Next `接入 Bot → 隧道 / Tailscale`：

- **导入纯发语音辅助 Skill**：在 `接入 Bot → Meta Muse` 切到 **「角色扮演 (RP)」**，复制/导出 [integrations/muse/SKILL-roleplay.md](../integrations/muse/SKILL-roleplay.md) 导入 Muse Skills——它只提供语音合成与台词清洗规则，不修改你现有的任何角色设定。
- **或直接挂载远端 MCP**：连接 `https://<你的隧道域名>/mcp` 并携带只读 `client` Token，搭配第一节的追加规则调用 `tts_speak(text="纯台词", format="mp3", speed_factor=0.88, return_audio=true)`，即可直接返回标准 MCP 音频块或通过 `audio_url` 拉取 MP3。

---

> **合规提示**：Siyin-Next 仅为 [Arutoria2024/Siyin](https://github.com/Arutoria2024/Siyin) 的非官方社区二改客户端/网关工具，语音合成仅限个人合法合规使用，详情请查阅 [README.md 免责声明](../README.md#disclaimer)。
