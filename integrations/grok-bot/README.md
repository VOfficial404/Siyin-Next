# Grok Bot 接入指南

Grok Bot（以及所有支持自定义 OpenAI TTS Base URL 或 MCP 的对话机器人）可以通过以下两种方式接入 Siyin-Next：

## 方式一：OpenAI 兼容语音接口（推荐）

先签发专属 Token：

```bash
siyin config create-token --name "GrokBot" --role client
```

在 Grok Bot 的环境变量或配置中填入（模板见 [tts-env.example](tts-env.example)）：

```env
TTS_PROVIDER=openai
OPENAI_TTS_BASE_URL=http://127.0.0.1:9881/v1
OPENAI_TTS_API_KEY=siyin_cli_xxxxxxxxxxxxxxxx
OPENAI_TTS_MODEL=siyin-v5turbo
OPENAI_TTS_VOICE=si
OPENAI_TTS_FORMAT=mp3
OPENAI_TTS_SPEED=0.88
```

若 Grok Bot 运行在另一台主机或 Docker 容器内，请先开启 Siyin-Next 局域网监听（`siyin serve --lan`），并将 URL 改为 `http://<宿主机IP>:9890/v1`。

## 方式二：通过 Streamable HTTP MCP 让 Bot 主动调用语音工具

如果 Grok Bot 支持远程 MCP Server，直接配置：

- **URL**: `http://<HOST>:<PORT>/mcp`
- **Header**: `Authorization: Bearer <siyin_cli_... Token>`

即可获得 `tts_status`、`tts_list_voices`、`tts_speak`、`tts_warmup` 等只读/合成工具（管理类工具自动隔离拦截）。
