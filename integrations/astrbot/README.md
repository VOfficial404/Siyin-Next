# AstrBot 接入指南

Siyin-Next 同时原生兼容 **OpenAI TTS API** 与 **GPT-SoVITS API v2**，无需额外插件即可直接配置到 AstrBot。

## 前置步骤：为 AstrBot 签发独立只读调用 Token

在本机终端运行：

```bash
siyin config create-token --name "AstrBot" --role client
```

记下返回的 `siyin_cli_...` Token（该 Token 仅能合成语音与使用作品库，**无法**启停服务或修改配置，安全隔离）。

---

## 方式一：OpenAI TTS Provider（推荐，支持 MP3 / Opus / 自动中英混合）

在 AstrBot 面板 → **服务提供商 → TTS → 新增 OpenAI TTS**：

- **API Base URL**：`http://127.0.0.1:9881/v1`（局域网部署则填 `http://<服务电脑IP>:9890/v1`）
- **API Key**：填入刚签发的 `siyin_cli_...`
- **Model**：`siyin-v5turbo`（填 `tts-1` 或 `tts-1-hd` 也可自动兼容）
- **Voice**：`si`（即使保留 `alloy` 也会自动映射到默认音色 `si`）
- **格式**：`mp3` 或 `opus`（如果未安装 FFmpeg，可设为 `wav`）

参考配置见同目录 [provider_openai.json](provider_openai.json)。

---

## 方式二：GPT-SoVITS Provider

在 AstrBot 面板 → **服务提供商 → TTS → 新增 GPT-SoVITS**：

- **API 地址**：`http://127.0.0.1:9881/tts`（或局域网 `http://<IP>:9890/tts`）
- **Authorization Header**：`Bearer <你的 siyin_cli_... Token>`
- **text_lang**：`auto`（支持中英混合）
- **media_type**：`wav` 或 `mp3`

参考配置见 [provider_gptsovits.json](provider_gptsovits.json)。
