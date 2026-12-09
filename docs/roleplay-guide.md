# 角色扮演 (RP) 语音调用指南（AstrBot / Grok Bot / Meta Muse）

把本地「祀音 (Siyin-Next)」接入 Bot 玩角色扮演时，想要语音像真人聊天一样自然、不念出奇怪的动作符号，核心在于 **「动作与台词分离」+「情绪语速微调」+「短句语音条节奏」**。

---

## 一、 通用四大黄金法则

1. **剥离舞台动作与旁白**
   - 角色回复文字可以保留 `*轻轻歪头*`、`（小声叹气）`、`【系统提示】` 等氛围感内容，但发给 TTS 的文本**必须只保留角色真正开口说的话**。
   - 否则模型会把 `*轻笑*` 生硬念成“星号轻笑星号”或破坏语气。
2. **控制单条语音长度（15~120 字）**
   - 1~3 句口语（约 3~15 秒语音条）沉浸感最强，且 RTX 4070 热态合成耗时仅 ~0.8 秒（~7× 实时）。
3. **善用情绪 → 语速 (`speed`) 映射**
   - `0.80 ~ 0.84`：低语、安慰、认真倾听、温柔念诗
   - `0.88`：「祀 (si)」官方推荐默认语速，最自然日常对话
   - `0.93 ~ 0.98`：开心、俏皮、吐槽、轻快回应
4. **自然停顿与中英混合**
   - 用中文逗号、省略号（`……`）、语气词（“嗯”、“嘛”、“呀”）制造自然停顿；中英混合默认 `text_lang=auto` 即可无缝切换，切勿在台词里塞入 Markdown 列表或 Emoji。

---

## 二、 AstrBot（QQ / 微信 / Telegram 角色扮演）

1. **TTS 服务商配置**：在 AstrBot WebUI → `配置 → 服务提供商 → TTS` 选择 `OpenAI TTS`（或 `Universal TTS` 插件），填入 Siyin-Next 的 Base URL (`http://<host>:<port>/v1`)、专属只读 Key、`model=siyin-v5turbo`、`voice=si`、`format=mp3`。
2. **防念出动作清洗正则**（填进 TTS 插件过滤规则）：
   ```regex
   (\*[^*]*\*|（[^）]*）|\([^)]*\)|【[^】]*】|\[[^\]]*\]|`[^`]*`)
   ```
3. **触发频率建议**：
   - 私聊 RP 搭子：`prob = 100`、`cooldown = 3`、`text_limit = 180`
   - 群聊防刷屏：`prob = 30 ~ 50`、`cooldown = 8`、`text_limit = 150`
4. **附加到人格 System Prompt**：
   ```text
   你正在进行沉浸式角色扮演。你的文字回复可以包含简短的动作/神态描写（用 *动作* 或 （神态） 包裹），但开口说出的台词必须自然口语化：
   1. 每次发言的口语台词控制在 1~3 句（30~120 字），避免大段书面说明或 Markdown 列表。
   2. 适当使用中文逗号、省略号和语气词，让语音停顿更像真人聊天。
   3. 不要在口语台词里夹杂动作括号、Emoji 或代码符号。
   ```

---

## 三、 Grok Bot（Bot Computer + Tailscale / 隧道）

- **最简方式**：在 Siyin-Next 的 `接入 Bot → Grok Bot` 顶部切换到 **「角色扮演 (RP)」**，一键复制或导出 `SKILL-roleplay.md`（完整模板见 [integrations/grok-bot/SKILL-roleplay.md](../integrations/grok-bot/SKILL-roleplay.md)），导入 Grok Bot 的 Private Skills。
- **使用方式**：
  - 在 Grok Bot `Settings → Computer → Tailscale` 连入个人 Tailscale 后，聊天里直接设定人设并说「以后用祀的声音发语音条陪我聊」即可。
  - Grok Bot 会把动作描写留在文字气泡里，同时调用本地祀音生成纯口语 MP3 语音消息发回。

---

## 四、 Meta Muse（云端 Secure VM）

- **网络打通**：用 `cloudflared tunnel --url http://127.0.0.1:9881` 或 `tailscale funnel 9881` 获得 HTTPS 地址并填入 Siyin-Next `接入 Bot → 隧道 / Tailscale`。
- **导入技能**：切换至 **「角色扮演 (RP)」** 模式复制/导出 [integrations/muse/SKILL-roleplay.md](../integrations/muse/SKILL-roleplay.md) 导入 Muse Skills，或在远端 MCP 中调用 `tts_speak(text="纯台词", format="mp3", speed_factor=0.88, return_audio=true)`。
