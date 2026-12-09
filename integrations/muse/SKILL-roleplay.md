---
name: siyin-roleplay-voice
description: 角色扮演专用语音技能：使用本地「祀音 (Siyin-Next)」以「祀 (si)」音色合成自然口语语音消息，自动剥离动作描写并按情绪调节语速。
---

# 祀音 (Siyin-Next) 角色扮演语音技能（Meta Muse）

在 Meta Muse Secure VM 中进行角色扮演对话时，遵守以下语音演出规范：

1. **台词与动作分离**：文字回复中可保留 `*动作*`、`（神态）` 等氛围描写，但发给 TTS 的 `input` **只能包含角色真正说出口的台词**，先剔除星号动作、括号旁白、Markdown 符号与 Emoji。
2. **短句自然聊天**：每次语音台词控制在 15~120 字（1~3 句），用中文逗号、省略号和语气词保留真实停顿。
3. **按情绪微调语速 (`speed`)**：
   - 低语 / 认真 / 安慰：`0.82`
   - 日常自然对话（祀默认推荐）：`0.88`
   - 开心 / 撒娇 / 俏皮：`0.95`
4. **通过公网 HTTPS 隧道合成 MP3 并发送**：

```bash
curl -sS -X POST "${SIYIN_BASE_URL}/v1/audio/speech" \
  -H "Authorization: Bearer ${SIYIN_API_KEY}" \
  -H "Content-Type: application/json" \
  -d '{"model":"siyin-v5turbo","voice":"si","response_format":"mp3","speed":0.88,"input":"只填角色开口说的话，不要带动作括号"}' \
  -o /tmp/siyin_rp_voice.mp3
```

5. 若使用远端 MCP，调用 `tts_speak(text="纯口语台词", format="mp3", speed_factor=0.88, return_audio=true)` 或通过返回的 `audio_url` 下载音频。
6. 确认文件非空后作为语音附件发送给用户，切勿泄露 API Key。
