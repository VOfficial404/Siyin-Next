# Grok Bot 接入祀音 (Siyin-Next) 指南

> 适用于 **Grok Bot**（官方桌面 / 云端 Bot Computer，v1.7+ 原生支持 Tailscale、Private Skills 与 MCP Apps）。

因为 Grok Bot 运行在独立的 Bot Computer 上，**无法直接访问你 Windows 电脑的 `127.0.0.1`**。请按下面两步完成接入：

## 第一步：打通网络（推荐 Tailscale，其次 Cloudflare Tunnel）

- **方式 1（Grok Bot 原生 Tailscale，最安全）**：
  1. 在你的 Windows 电脑与 Grok Bot（`Settings → Computer → Tailscale`）登录同一个个人 Tailscale 账号。
  2. 在 Siyin-Next 的「接入 Bot」页开启局域网监听（默认端口 `9890`），并点「一键配置防火墙」。
  3. 在「隧道 / Tailscale」档位点击「填入 Tailscale」，地址形如 `http://100.x.y.z:9890`。
- **方式 2（Cloudflare 临时 HTTPS 隧道，零配置）**：
  ```powershell
  cloudflared tunnel --url http://127.0.0.1:9881
  ```
  将输出的 `https://xxx.trycloudflare.com` 填入 Siyin-Next 的「隧道 / Tailscale」输入框。

## 第二步：二选一完成接入

### 方案 A：导入 `SKILL.md`（推荐，直接发 MP3 语音消息）
1. 在 Siyin-Next「接入 Bot → Grok Bot」一键签发只读专属 Key，并点击「复制 SKILL.md」或「导出 SKILL.md」。
2. 在 Grok Bot 新建 Private Skill（或直接把内容发给 Grok Bot 让它保存为技能），即可说：“用祀的声音给我发一条语音问候”。

### 方案 B：Connect apps 接入远端 Streamable HTTP MCP
1. 在 Grok Bot 的 `Connect apps` 添加自定义 MCP：
   - URL: `<你的隧道或Tailscale地址>/mcp`
   - Header: `Authorization: Bearer <专属只读 Key>`
2. 调用 `tts_speak` 时可传 `format: "mp3"` 与 `return_audio: true` 直接返回标准 MCP 音频内容块，或用返回 JSON 中的 `audio_url` 带 Token 拉取音频文件。
