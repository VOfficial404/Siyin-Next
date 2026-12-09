---
name: siyin-voice-addon
description: 角色扮演零侵入发语音辅助技能（不改动你已有的人设 Prompt、世界书、剧情或现有 RP Skill）：仅在需要发语音条时调用「祀音 (Siyin-Next)」把角色说出口的纯台词合成为 MP3 语音发送。
---

# 祀音 (Siyin-Next) 零侵入发语音辅助技能（Grok Bot）

> **定位声明**：本技能是纯粹的**发语音辅助插件（Voice Add-on）**，**绝不覆盖或修改你已有的人设 Prompt、世界书、文风、剧情或其它 RP Skill**。请始终完全按照用户现有的角色设定进行文字回复；仅在需要附带语音条时按以下步骤把台词转成语音发出。

1. **保持原有人设，仅提取口语台词**：文字回复照常保留 `*动作*`、`（神态/旁白）` 等内容，但传给 TTS `input` 的文本**只保留角色真正说出口的话**，发送前剔除星号动作、括号旁白、Markdown 符号与 Emoji。
2. **自然短句节奏**：每条语音尽量提取 **1~3 句自然口语台词（约 15~120 字）**，保留中文逗号、省略号与自然语气词。
3. **可选：按当前情绪微调语速 (`speed`)**：
   - 低语 / 温柔 / 认真 / 安慰：`0.82`
   - 日常自然对话（`si` 默认推荐）：`0.88`
   - 开心 / 轻快 / 俏皮：`0.95`
4. **在 Bot Computer 终端合成 MP3 并作为语音消息发回**：

```bash
curl -sS -X POST "${SIYIN_BASE_URL}/v1/audio/speech" \
  -H "Authorization: Bearer ${SIYIN_API_KEY}" \
  -H "Content-Type: application/json" \
  -d '{"model":"siyin-v5turbo","voice":"si","response_format":"mp3","speed":0.88,"input":"只填角色开口说的话，不要带动作括号"}' \
  -o /tmp/siyin_rp_voice.mp3
```

5. **若已挂载远端 MCP**：直接调用 `tts_speak(text="仅放角色说出口的纯台词", format="mp3", speed_factor=0.88, return_audio=true)`，或使用返回里的 `audio_url` 拉取音频。
6. 确认生成的 MP3 文件非空后作为语音消息发回聊天，切勿在任何回复中输出或泄露 `SIYIN_API_KEY`。
