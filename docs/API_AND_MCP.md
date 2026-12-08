# Siyin-Next HTTP API 与 MCP 协议规范

## 1. 鉴权与角色边界

Siyin-Next 使用**角色分级 + 多 Token**（支持热更新与吊销）：

| 角色 | 适用场景 | 权限 |
|---|---|---|
| `admin` | 本机桌面端 / 本机 CLI | 全部 API；其中 `/api/v1/admin/*` 与管理类 MCP 工具**仅限本机回环地址（127.0.0.1 / ::1）**调用 |
| `client` | AstrBot / Muse / Grok Bot / 手机端 / 远程 CLI | TTS 合成、流式试听、作品库读写与导出、只读/合成类 MCP 工具；**禁止**启停服务、修改参考音频/参数、管理网络与 Token |

支持的请求头（推荐优先使用 `Authorization`）：
- `Authorization: Bearer <TOKEN>`
- `X-Auth-Token: <TOKEN>`
- `xi-api-key: <TOKEN>`（ElevenLabs 客户端兼容）

---

## 2. OpenAI TTS 兼容端点

- `GET /v1/models`：返回 `siyin-v5turbo`、`tts-1`、`tts-1-hd`、`gpt-4o-mini-tts`。
- `POST /v1/audio/speech`：

```json
{
  "model": "siyin-v5turbo",
  "input": "Hello, 欢迎使用祀音。",
  "voice": "si",
  "response_format": "mp3",
  "speed": 0.88,
  "text_lang": "auto",
  "postprocess": true
}
```

- `response_format` 支持：`mp3`、`opus`、`ogg`、`aac`、`flac`、`wav`、`pcm`。
- 传入 OpenAI 默认占位音色（如 `alloy`、`nova`）时自动回退至配置的默认音色 `si`。

---

## 3. GPT-SoVITS API v2 兼容端点

- `GET /tts` 或 `POST /tts`
- 参数：`text`、`text_lang`（默认 `auto`）、`speed_factor`（默认 `0.88`）、`media_type`（`wav`/`raw`/`mp3`/`ogg`/`aac`）、`streaming_mode`（`true`/`false`）、`postprocess`。

---

## 4. 祀音原生 & ElevenLabs 风格流式接口

- `POST /v1/text-to-speech/{voice_id}/stream?output_format=pcm&sample_rate=24000`
  - 兼容 `output_format=pcm | pcm_s16le | pcm_24000 | pcm_48000 | wav`。
  - 流式实时输出原始 PCM（不经整轨后处理），响应头含 `X-Sample-Rate`、`X-Channels`、`X-Format`、`X-Voice`。
- `POST /v1/tts`：返回完整 WAV（默认按配置启用呼吸抑制与 EQ 后处理，可传 `"postprocess": false` 取原声）。
- `POST /v1/tts/stream`：兼容旧版流式接口。
- `GET /v1/health`、`GET /v1/voices`：健康与音色列表（局域网/远程访问要求携带 Token）。

---

## 5. 工作台与管理接口

### 工作台（`client` / `admin` 均可用）
- `GET /api/v1/status`
- `GET /api/v1/tasks`（列表仅返回元数据，不含长文全文）
- `POST /api/v1/tasks`（入队异步合成任务）
- `GET /api/v1/tasks/{id}`（含全文） / `DELETE /api/v1/tasks/{id}`
- `POST /api/v1/tasks/{id}/cancel` | `retry` | `export`
- `GET /api/v1/tasks/{id}/waveform` | `audio/{filename}`
- `POST /api/v1/queue/pause`

### 管理员接口（仅本机回环 + `admin` Token，否则返回 `403`）
- `GET /api/v1/admin/tokens` / `POST /api/v1/admin/tokens` / `POST /api/v1/admin/tokens/revoke`
- `GET /api/v1/admin/network` / `POST /api/v1/admin/network`
- `POST /api/v1/admin/service/start` | `stop`
- `POST /api/v1/admin/params` | `reference`

---

## 6. 双模 MCP（stdio + Streamable HTTP）

- **stdio**：运行 `siyin mcp`（直接配置到 Claude Desktop / Cursor 等本机 Agent）。
- **Streamable HTTP**：`POST /mcp`（携带 Bearer Token，供远程 Agent / Bot 调用）。
- 完整提供 7 个工具：
  1. `tts_status`
  2. `tts_list_voices`
  3. `tts_speak`
  4. `tts_warmup`
  5. `tts_set_params`（仅本机 admin）
  6. `tts_set_reference`（仅本机 admin）
  7. `tts_switch_voice`（仅本机 admin）
