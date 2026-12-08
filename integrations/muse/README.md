# Muse / Discord 语音 Bot 接入指南

对于支持 OpenAI TTS 或 ElevenLabs 流式 TTS 的 Muse / Discord 语音机器人，均可直接将 TTS 端点指向 Siyin-Next。

## 1. 签发独立 Token

```bash
siyin config create-token --name "Muse" --role client
```

## 2. OpenAI TTS 方式（适合整句推送到语音频道）

- **Endpoint**: `POST http://<HOST>:<PORT>/v1/audio/speech`
- **Header**: `Authorization: Bearer <TOKEN>`
- **Body**:
```json
{
  "model": "tts-1",
  "voice": "si",
  "input": "你好，我是祀。",
  "response_format": "opus",
  "speed": 0.88
}
```

## 3. 低延迟流式 PCM / ElevenLabs 兼容方式（适合边生成边播放）

- **Endpoint**: `POST http://<HOST>:<PORT>/v1/text-to-speech/si/stream?output_format=pcm_24000`
- **Header**: `xi-api-key: <TOKEN>`（或 `Authorization: Bearer <TOKEN>`）
- **Body**: `{"text": "你好，正在实时流式播报。", "text_lang": "auto"}`
- **返回**: Chunked `audio/pcm`（24kHz / s16le / mono，48,000 bytes/s），可直接喂给语音管线。

配置示例见 [tts-config.json](tts-config.json)。
