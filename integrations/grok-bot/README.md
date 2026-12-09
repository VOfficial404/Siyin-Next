# Grok Bot 接入祀音 (Siyin-Next) 指南

> 适用于 **Grok Bot**（官方桌面 / 持久化 Linux 云端 Bot Computer，v1.7+ 原生支持 Private Skills、Tailscale 与 MCP Apps）。
> **定位说明**：Siyin-Next 是基于 [Arutoria2024/Siyin](https://github.com/Arutoria2024/Siyin) 的非官方社区二改客户端与多协议网关；以下 RP 模板均为**零侵入发语音辅助插件**，不会改动或覆盖你已有的人设 Prompt、世界书或其它 RP Skill（详阅 [docs/roleplay-guide.md](../../docs/roleplay-guide.md)）。

Siyin-Next 为 Grok Bot 提供**两种互补的接入模式**，你可以按自己的硬件与使用习惯二选一（甚至同时备着）：

| 对比项 | 模式一：云电脑本机 CPU 模式（推荐 24/7 常驻） | 模式二：远端 GPU 主机模式（极速响应） |
|---|---|---|
| **运行位置** | 直接装在 Grok Bot 自带的持久化 Linux 云电脑上 | 你的本地 Windows/Linux GPU 电脑或云 GPU |
| **网络配置** | **`127.0.0.1:9881` 直连，零内网穿透！** | 需 Tailscale 或 Cloudflare HTTPS 隧道 |
| **24/7 可用性** | **极高**（不依赖本地电脑开机） | 取决于你的本地电脑 / GPU 主机是否在线 |
| **5 秒语音耗时** | 约 **15~40 秒**（2~4 vCPU，异步语音很自然） | 约 **0.8~2 秒**（几乎实时） |
| **资源占用** | ~3.2 GB 磁盘 / ~3.5 GB 内存 | 云电脑零占用，算力在远端 GPU |
| **使用技能文件** | [SKILL-local-cpu.md](SKILL-local-cpu.md) | [SKILL.md](SKILL.md) / [SKILL-roleplay.md](SKILL-roleplay.md) |

---

## 模式一：在 Grok Bot 云电脑本机运行 CPU 模式（24/7 常驻、零穿透）

无需任何隧道，也不需要你的本地电脑保持开机，直接让 Grok Bot 在自己的 Linux 云电脑终端中一键安装并后台运行即可：

### 第一步：在 Grok Bot 云电脑终端一键部署

```bash
git clone --depth 1 https://github.com/Arutoria2024/Siyin-Next.git ~/Siyin-Next
cd ~/Siyin-Next

# 一键编译 Linux CPU 版 gsv_server + 下载校验 v1.1.0 模型 + 创建 Python venv + 后台常驻启动
# （国内网络环境可追加 --mirror https://ghfast.top/ 与 --pip-index https://pypi.tuna.tsinghua.edu.cn/simple）
bash scripts/setup-cloud-cpu.sh --build-gsv --download-models
```

脚本全程在用户态运行（**无需 `sudo` 也可优雅工作**），完成后会：
1. 自动检查 CPU 核心数、AVX2/AVX-512/NEON 指令集、可用内存与磁盘空间；
2. 以 `siyin serve --host 127.0.0.1 --port 9881 --device cpu --autostart` 启动后台守护进程（记录 PID 与日志）；
3. 自动签发一个只读 `client` Token 保存到 `~/.local/share/siyin-next/.bot_token`（权限 `600`），并打印开箱即用的本地 `SKILL.md` 片段。

常用维护命令：
```bash
bash ~/Siyin-Next/scripts/setup-cloud-cpu.sh --status   # 查看进程与 /v1/health
bash ~/Siyin-Next/scripts/setup-cloud-cpu.sh --stop     # 停止守护进程
```

### 第二步：导入本机 CPU 专用技能

将同目录的 [SKILL-local-cpu.md](SKILL-local-cpu.md) 添加为 Grok Bot 的 Private Skill（或直接把内容发给 Grok Bot 保存为技能）。该技能内置了：
- `http://127.0.0.1:9881` 本机直连与 `--max-time 180` 防超时配置；
- **日常语音**与 **RP 零侵入发语音辅助**双规范（不改动你已有的人设与剧情，仅在发语音时剥离 `*动作*` / 括号旁白，并可按情绪微调语速 `0.82 / 0.88 / 0.95`）；
- 云电脑重启后的健康检查与自动恢复指令。

---

## 模式二：连接你自己的本地 PC / 远端 GPU 主机（~0.8 秒极速响应）

如果你希望每条语音都在 **1 秒左右**生成（例如高频实时语音对话或长文朗读），可让 Grok Bot 通过加密内网或 HTTPS 隧道调用你本地 PC 或云端 GPU 上的 Siyin-Next：

### 第一步：打通网络（推荐 Tailscale，其次 Cloudflare Tunnel）

- **方式 1（Grok Bot 原生 Tailscale，最安全）**：
  1. 在你的 Windows / Linux GPU 电脑与 Grok Bot（`Settings → Computer → Tailscale`）登录同一个个人 Tailscale 账号。
  2. 在 Siyin-Next 的「接入 Bot」页开启局域网监听（默认端口 `9890`），并点「一键配置防火墙」。
  3. 在「隧道 / Tailscale」档位点击「填入 Tailscale」，地址形如 `http://100.x.y.z:9890`。
- **方式 2（Cloudflare 临时 HTTPS 隧道，零配置）**：
  ```powershell
  cloudflared tunnel --url http://127.0.0.1:9881
  ```
  将输出的 `https://xxx.trycloudflare.com` 填入 Siyin-Next 的「隧道 / Tailscale」输入框。
  > 也可在需要临时高算力时用 [Google Colab GPU Notebook](../../deploy/colab/Siyin_Next_Colab.ipynb) 秒起一个临时的公网 HTTPS GPU 节点。

### 第二步：二选一完成接入

#### 方案 A：导入 `SKILL.md`（推荐，直接发 MP3 语音消息）
1. 在 Siyin-Next「接入 Bot → Grok Bot」一键签发只读专属 Key，并点击「复制 SKILL.md」或「导出 SKILL.md」（日常版见 [SKILL.md](SKILL.md)，零侵入 RP 发语音辅助版见 [SKILL-roleplay.md](SKILL-roleplay.md)）。
2. 在 Grok Bot 新建 Private Skill（或直接把内容发给 Grok Bot 让它保存为技能）：
   - 日常场景可直接说：“用祀的声音给我发一条语音问候”；
   - 已有 RP 人设/Skill 的用户无需修改原设定，只需在需要时让角色附带语音条即可，完整技巧见 [docs/roleplay-guide.md](../../docs/roleplay-guide.md)。

#### 方案 B：Connect apps 接入远端 Streamable HTTP MCP
1. 在 Grok Bot 的 `Connect apps` 添加自定义 MCP：
   - URL：`<你的隧道或 Tailscale 地址>/mcp`
   - Header：`Authorization: Bearer <专属只读 Key>`
2. 调用 `tts_speak` 时可传 `format: "mp3"` 与 `return_audio: true` 直接返回标准 MCP 音频内容块，或用返回 JSON 中的 `audio_url` 带 Token 拉取音频文件。

---

> 更多跨平台部署对比（本地 GPU / Linux VPS / Grok Bot 云电脑 CPU / Google Colab 按需 GPU），请参阅 [docs/cloud-and-cpu.md](../../docs/cloud-and-cpu.md)。
