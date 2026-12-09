---
name: siyin-voice
description: 使用本地「祀音 (Siyin-Next)」GPT-SoVITS v5turbo 引擎以「祀 (si)」音色合成中文/中英混合语音消息。
---

# 祀音 (Siyin-Next) 语音合成技能（Grok Bot）

当用户要求“用祀的声音说”、“发语音回复”或朗读一段内容时：

1. 将文本整理为适合口语播报的纯文本（去掉 Markdown 标记与多余换行，单次建议不超过 500 字）。
2. 在 Grok Bot 的 Bot Computer 终端调用本地祀音网关（通过 Tailscale 或公网 HTTPS 隧道）：

```bash
curl -sS -X POST "${SIYIN_BASE_URL}/v1/audio/speech" \
  -H "Authorization: Bearer ${SIYIN_API_KEY}" \
  -H "Content-Type: application/json" \
  -d '{"model":"siyin-v5turbo","voice":"si","response_format":"mp3","speed":0.88,"input":"这里替换成要朗读的文本"}' \
  -o /tmp/siyin_voice.mp3
```

3. 确认 `/tmp/siyin_voice.mp3` 非空后，将音频文件作为语音消息/附件发回聊天。
4. 若请求超时或连接被拒，先执行 `curl -sS -H "Authorization: Bearer ${SIYIN_API_KEY}" "${SIYIN_BASE_URL}/v1/health"` 检查 Tailscale 或隧道连通性，并提示用户确认本机 Siyin-Next 已启动。
