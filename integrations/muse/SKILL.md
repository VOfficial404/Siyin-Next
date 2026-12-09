---
name: siyin-voice
description: 使用本地「祀音 (Siyin-Next)」GPT-SoVITS v5turbo 引擎以「祀 (si)」音色合成中文/中英混合语音消息。
---

# 祀音 (Siyin-Next) 语音合成技能（Meta Muse）

当用户希望以「祀 (si)」的声音朗读回复或生成语音文件时：

1. 将要合成的回复精简为自然口语文本（去除代码块与 Markdown 符号，单次 <= 500 字）。
2. 在 Meta Muse Secure VM 终端通过公网 HTTPS 隧道调用 Siyin-Next OpenAI 兼容语音接口：

```bash
curl -sS -X POST "${SIYIN_BASE_URL}/v1/audio/speech" \
  -H "Authorization: Bearer ${SIYIN_API_KEY}" \
  -H "Content-Type: application/json" \
  -d '{"model":"siyin-v5turbo","voice":"si","response_format":"mp3","speed":0.88,"input":"这里替换成要朗读的文本"}' \
  -o /tmp/siyin_voice.mp3
```

3. 校验 `/tmp/siyin_voice.mp3` 文件大小大于 0 后，将音频返回给用户。
4. 若请求失败，先检查 `${SIYIN_BASE_URL}/v1/health` 是否在线，切勿泄露或打印完整 `SIYIN_API_KEY`。
