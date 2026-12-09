---
name: siyin-local-cpu-voice
description: 在 Grok Bot 自带的持久化 Linux 云电脑上直接调用本机「祀音 (Siyin-Next)」CPU 引擎（127.0.0.1:9881，零穿透、24/7 常驻）发送语音消息；用于角色扮演时仅作为零侵入发语音辅助能力，不改动你已有的人设 Prompt 或 RP Skill。
---

# 祀音 (Siyin-Next) 云电脑本机 CPU 语音技能（Grok Bot，零穿透 24/7）

本技能面向**直接在 Grok Bot 持久化 Linux 云电脑内安装并运行 Siyin-Next CPU 模式**的场景：

- **零内网穿透**：网关监听在云电脑本机 `http://127.0.0.1:9881`，不需要 Tailscale、Cloudflare Tunnel 或开机挂着本地 Windows 电脑。
- **24/7 常驻可用**：只要云电脑上的 `siyin` 守护进程在运行，随时可异步生成高质量「祀 (si)」语音消息。
- **CPU 耗时预期**：2~4 vCPU 环境下合成一条 5 秒语音约需 **15~40 秒**，调用 `curl` 时务必带上 `--max-time 180` 防止过早超时。

---

## 一、日常语音消息规范（Everyday）

当用户要求“用祀的声音说”、“发一条语音消息”或朗读文字时：

1. 将待朗读内容整理为自然口语纯文本，去除 Markdown 标记、链接、代码块与多余换行。
2. **控制单次长度**：CPU 模式下单条语音建议控制在 **20~240 字**（约 5~25 秒音频），避免单次合成等待过久；若内容较长，可分成 2~3 条连续语音发送。
3. 默认语速 `speed` 使用 `0.88`（祀音自然推荐语速）。

---

## 二、角色扮演零侵入发语音辅助（搭配已有 RP 人设 / Skill）

> **不改动现有人设**：如果你已经在 Grok Bot 中配置了角色扮演 Prompt、世界书或其它 RP Skill，本节**仅提供发语音辅助能力**，完全保留你原有的角色设定、文风与剧情，不替代也不重写人设。

在角色扮演对话中需要附带语音条时，仅遵守以下发语音提取规范：

1. **台词与动作分离**：文字回复照常按你原有人设输出（可包含 `*动作*`、`（神态/旁白）` 等），但传给 TTS 的 `input` **只提取角色真正说出口的台词**，发送前剔除星号动作、括号旁白、Markdown 符号与 Emoji。
2. **短句自然节奏**：语音台词尽量取 **15~100 字（1~3 句）**，保留中文逗号、省略号和语气词，在 CPU 模式下响应更轻快（约 15~30 秒）。
3. **可选：按情绪微调语速 (`speed`)**：
   - 低语 / 温柔 / 认真 / 安慰：`0.82`
   - 日常自然对话（`si` 默认推荐）：`0.88`
   - 开心 / 轻快 / 俏皮：`0.95`

---

## 三、在云电脑终端执行合成命令

读取只读 Client Token（优先环境变量 `SIYIN_API_KEY`，否则从 `~/.local/share/siyin-next/.bot_token` 读取；**严禁在聊天回复中输出任何 Token**）：

```bash
SIYIN_PORT="${SIYIN_PORT:-9881}"
SIYIN_API_KEY="${SIYIN_API_KEY:-$(cat "${HOME}/.local/share/siyin-next/.bot_token")}"

curl -fsS --max-time 180 -X POST "http://127.0.0.1:${SIYIN_PORT}/v1/audio/speech" \
  -H "Authorization: Bearer ${SIYIN_API_KEY}" \
  -H "Content-Type: application/json" \
  -d '{"model":"siyin-v5turbo","voice":"si","response_format":"mp3","speed":0.88,"input":"这里替换成要朗读的纯口语台词"}' \
  -o /tmp/siyin_voice.mp3
```

> 提示：若台词包含双引号或换行，建议用 `python3 -c 'import json,...'` 生成合法 JSON 传给 `curl -d @-`，避免 Shell 引号转义出错。

确认 `/tmp/siyin_voice.mp3` 存在且文件大小大于 1 KB 后，直接将其作为语音消息 / 音频附件发回聊天。

---

## 四、健康检查与自动恢复（云电脑重启后自愈）

若 `curl` 返回连接被拒（`Connection refused`）或 HTTP 503（引擎尚在预热）：

1. 先检查本机网关健康状态：
   ```bash
   curl -fsS --max-time 5 "http://127.0.0.1:${SIYIN_PORT:-9881}/v1/health"
   ```
2. 若返回连接被拒（例如云电脑刚重启，后台守护进程尚未拉起），直接重新拉起本机 CPU 服务（已安装的模型与引擎会被直接复用，无需重新下载或编译）：
   ```bash
   bash "${HOME}/Siyin-Next/scripts/setup-cloud-cpu.sh" --dir "${HOME}/.local/share/siyin-next" --port "${SIYIN_PORT:-9881}"
   ```
   （若脚本不在 `~/Siyin-Next`，可直接运行 `LD_LIBRARY_PATH="${HOME}/.local/share/siyin-next/engine" nohup "${HOME}/.local/share/siyin-next/bin/siyin" serve --app-root "${HOME}/.local/share/siyin-next" --host 127.0.0.1 --port 9881 --device cpu --autostart >"${HOME}/.local/share/siyin-next/logs/siyin.log" 2>&1 &`）
3. 首次冷启动加载 CPU 模型需 **15~60 秒**；等待引擎就绪后重试语音合成即可。
