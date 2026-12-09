# 云端部署、CPU 模式与按需 GPU 指南

> **非官方二改与使用提示**：**Siyin-Next** 仅为基于 [Arutoria2024/Siyin](https://github.com/Arutoria2024/Siyin)（MIT）的非官方社区二改项目，专注跨平台客户端、Web 控制台、CLI、Bot/MCP 网关与云端部署脚本（不包含、不修改上游音色权重与 `gsv.cpp` 引擎）。在云电脑、VPS 或 Google Colab 运行产生的算力费用、公网隧道安全与账号合规风险由部署者自行承担，详见 [README.md 免责声明](../README.md#disclaimer)。

**Siyin-Next** 支持从本地消费级显卡、无显卡纯 CPU 云电脑/VPS，到按需云端 GPU Notebook 的完整部署形态。本文帮助你根据**实时性要求、24/7 常驻需求与硬件预算**选择最合适的方案，并给出可直接执行的部署命令；如果你已有现成的角色扮演（RP）Prompt / Skill / MCP，部署好服务后可直接按 [角色扮演零侵入发语音辅助指南](roleplay-guide.md) 附加发语音能力。

---

## 一、四种部署方案全景对比

| 维度 | 1. 本地 PC / 工作站 GPU | 2. Linux VPS（CPU 或 GPU） | 3. Grok Bot 云电脑本机 CPU | 4. Google Colab 按需 GPU |
|---|---|---|---|---|
| **典型硬件** | Win Vulkan / macOS Metal / Linux CUDA·Vulkan | 2~8 vCPU 云服务器，或 AutoDL / RunPod / Vast.ai GPU | Grok Bot 持久化 Linux 云电脑（2~4 vCPU） | Colab 免费 T4 / Pro L4·A100 |
| **5 秒语音耗时** | **~0.6–1.5 秒** | GPU ~0.8 秒 / CPU ~15–40 秒 | **~15–40 秒**（异步语音很自然） | **~0.7–1.5 秒** |
| **磁盘占用** | ~3.2 GB（模型 + 引擎） | ~3.2 GB（含 Python 侧车） | ~3.2 GB（解压峰值 ~6 GB） | Google Drive 缓存 ~3.2 GB |
| **内存 / 显存** | ~2.5 GB VRAM + ~2 GB RAM | ~3.5 GB RAM（CPU 模式） | **~3.5 GB RAM** | 15 GB T4 VRAM（非常充裕） |
| **是否需要穿透** | 远端 Bot 需 Tailscale / Tunnel | 域名反代（Caddy/Nginx）或隧道 | **零穿透（`127.0.0.1:9881`）** | 内置 `cloudflared` 临时 HTTPS |
| **24/7 常驻稳定性** | 依赖本地电脑持续开机 | **极高**（systemd / Docker 常驻） | **极高**（跟随云电脑持久化） | **低（闲置/超时自动回收）** |
| **首次部署耗时** | Windows 桌面端一键下载 ~3 分钟 | 脚本 / Docker ~4–8 分钟 | 一键脚本 ~5–8 分钟 | 首次 ~5–8 分钟；Drive 缓存二次启动 **~15–30 秒** |
| **最适合场景** | 个人主力工作台、高频实时聊天 | 团队共享、公网 Bot 长期托管、Web 控制台 | **Grok Bot 24/7 省心语音/RP 陪伴** | **临时批量配音、零成本体验、无显卡应急** |

> **⚠️ 关于 Google Colab 实例回收的重要提示**：Google Colab 免费版与 Pro 实例在浏览器断开、闲置或达到单次运行时长上限后会被自动回收，且 `trycloudflare.com` 临时域名会随之变化。因此 Colab **非常适合临时高算力推理、批量配音与快速体验**；若你需要 **24/7 不间断在线的 Bot（Grok Bot / AstrBot / Meta Muse）**，请优先选择 **Grok Bot 云电脑本机 CPU 模式**、**Linux VPS** 或 **本地常开 PC**。

---

## 二、架构模式一览

```text
【架构 A：零穿透本机 CPU 模式（Grok Bot 云电脑 / 纯 CPU VPS）】

  Grok Bot Agent ──(curl http://127.0.0.1:9881, --max-time 180)──▶ siyin serve --device cpu
                                                                      ├── text_sidecar.py (ONNX, 无 PyTorch)
                                                                      └── gsv_server (GGML CPU AVX2/AVX-512/NEON)
  优点：零公网暴露、零隧道配置、不依赖本地 PC 开机、24/7 持久化常驻。


【架构 B：公网 HTTPS / Tailscale + GPU 加速模式（本地 PC / 云 GPU / Colab）】

  AstrBot / Grok Bot / Meta Muse / 手机 App
        │
        ▼  (Tailscale 内网 / Caddy HTTPS / cloudflared 临时隧道 + 只读 Client Token)
  siyin serve --device auto|cuda|vulkan --allow-remote-admin
        ├── /web/              离线内置 Web 控制台（管理员 Token 登录）
        ├── /v1/audio/speech   OpenAI TTS 兼容接口
        ├── /tts               GPT-SoVITS v2 兼容接口
        ├── /mcp               Streamable HTTP MCP 接口
        └── gsv_server (CUDA / Vulkan / Metal) + text_sidecar.py
  优点：~0.8 秒极速出声，多端（Web / 手机 / Bot）同时复用同一份 GPU 算力。
```

---

## 三、CPU 模式与自动回退机制

从当前版本起，Siyin-Next 的推理设备策略支持 `auto`、`cpu`、`vulkan`、`cuda`：

- **默认 `auto` 自动探测**：启动引擎时自动检测可用 GPU（CUDA / Vulkan / Metal）；**在无显卡的 Linux 服务器或云电脑上自动优雅回退到 `cpu` 模式**，不会因为缺少显卡驱动而直接崩溃退出。
- **显式指定设备**：
  - 命令行参数：`siyin serve --device cpu --autostart`（或 `--device cuda` / `--device vulkan` / `--device auto`）
  - 环境变量：`SIYIN_DEVICE=cpu`
  - 配置文件：`siyin.json` 中的 `engine.device` 与可选 `engine.threads`
- **云电脑长耗时容错**：CPU 模式下自动延长 `gsv_server` 模型加载等待（最多 180 秒）与网关推理超时，确保 2~4 vCPU 机器上 20~60 秒的语音合成请求不会中途断连。
- **CPU 性能贴士**：
  - 编译 `gsv.cpp` 时启用 `-DGGML_NATIVE=ON` 可自动利用宿主机的 **AVX2 / FMA / AVX-512 / ARM NEON** SIMD 指令集，实测比通用构建快 1.5~2.5 倍。
  - 单条异步语音控制在 **15~200 字**体验最佳；长文本建议使用作品库队列（`/api/v1/tasks` 或 Web 控制台）后台分段合成。

---

## 四、分步部署指南

### 方案 1：Grok Bot 持久化 Linux 云电脑（本机 CPU 一键部署）

无需 `sudo`，全部安装在用户目录（默认 `~/.local/share/siyin-next`）：

```bash
git clone --depth 1 https://github.com/VOfficial404/Siyin-Next.git ~/Siyin-Next
cd ~/Siyin-Next

# 一键编译 CPU gsv_server + 下载校验 Arutoria2024/Siyin v1.1.0 模型 + 创建 Python venv + 启动后台守护进程
bash scripts/setup-cloud-cpu.sh --build-gsv --download-models

# 国内网络可加镜像与 PyPI 源：
# bash scripts/setup-cloud-cpu.sh --all --mirror https://ghfast.top/ --pip-index https://pypi.tuna.tsinghua.edu.cn/simple
```

脚本会自动检测 CPU 核心数、AVX2/AVX-512/NEON 指令集、可用内存与磁盘，等待 `http://127.0.0.1:9881/v1/health` 就绪，签发只读 Bot Token 到 `~/.local/share/siyin-next/.bot_token`，并打印可直接粘贴给 Grok Bot 的 `SKILL.md` 片段。

- 完整 Grok Bot 技能文件见：[integrations/grok-bot/SKILL-local-cpu.md](../integrations/grok-bot/SKILL-local-cpu.md)
- 日常运维命令：
  ```bash
  bash ~/Siyin-Next/scripts/setup-cloud-cpu.sh --status
  bash ~/Siyin-Next/scripts/setup-cloud-cpu.sh --stop
  ```

---

### 方案 2：Google Colab 按需 GPU Notebook（推荐临时高算力 / 批量配音）

1. 在 Google Colab 中打开本仓库的 Notebook：[deploy/colab/Siyin_Next_Colab.ipynb](../deploy/colab/Siyin_Next_Colab.ipynb)。
2. 菜单选择 **代码执行程序 → 更改运行时类型 → GPU（T4 / L4 / A100）**。
3. 依次运行 4 个单元：
   - **单元 1**：检查 `nvidia-smi` 与 GPU 算力架构（如 T4=`75`、L4=`89`、A100=`80`），并可选挂载 Google Drive（`/content/drive/MyDrive/Siyin-Next`）持久化缓存。
   - **单元 2**：安装 `ffmpeg` / `cmake` / `ninja-build` 与 Python 文本侧车，按当前 GPU 架构编译/复用 CUDA 版 `gsv_server` 并下载校验 `Arutoria2024/Siyin` v1.1.0 模型。
   - **单元 3**：获取/编译 `siyin` Linux 二进制，生成随机管理员 Token。
   - **单元 4**：一键拉起 `siyin serve --device cuda --allow-remote-admin --autostart` 与 `cloudflared` 公网 HTTPS 隧道，自动打印：
     - **Web 控制面板链接**（`https://xxx.trycloudflare.com/web/`）与 Admin Token；
     - **手机/桌面端一键配对码**（`siyin://connect?...`）；
     - **AstrBot / Grok Bot / Meta Muse** 可直接粘贴的实时配置（使用独立只读 Client Token）。
4. **二次启动加速**：只要单元 1 开启了 Google Drive 缓存，以后重开 Colab 实例会自动命中 Drive 里的 `engine/gsv_server` 与 `models/`，并自动暂存到本地 SSD 运行目录避免 Drive FUSE `noexec` 与 SQLite 锁冲突，约 **15~30 秒**即可恢复服务。

---

### 方案 3：Kaggle / AutoDL / RunPod / Vast.ai 一键 GPU 脚本

在任意支持 CUDA 的云 GPU 终端执行一条命令即可自动识别平台持久化目录（如 AutoDL `/root/autodl-tmp/siyin-next`、RunPod/Vast.ai `/workspace/siyin-next`）并完成编译、模型下载与启动：

```bash
git clone --depth 1 https://github.com/VOfficial404/Siyin-Next.git /tmp/Siyin-Next
cd /tmp/Siyin-Next

# Colab / Kaggle / 默认开启 Cloudflare HTTPS 隧道：
bash scripts/deploy-colab-gpu.sh

# AutoDL / 国内云 GPU（加速镜像 + 关闭隧道直接暴露平台映射端口）：
bash scripts/deploy-colab-gpu.sh \
  --mirror https://ghfast.top/ \
  --pip-index https://pypi.tuna.tsinghua.edu.cn/simple \
  --host 0.0.0.0 --port 9881 --no-tunnel
```

停止后台进程：
```bash
bash scripts/deploy-colab-gpu.sh --stop
```

---

### 方案 4：Linux 服务器长期托管（裸机 CLI / Docker Compose）

如果你已有 24/7 长期运行的 Linux VPS 或 GPU 宿主机，推荐配合 `systemd` 或 `docker compose` + Caddy/Nginx HTTPS 反代运行，详见 [docs/docker-server.md](docker-server.md)。

---

## 五、安全、合规与密钥管理建议

1. **权限分层**：始终区分 **`admin` Token**（仅用于登录 `/web/` 控制台与管理引擎/密钥）和 **`client` Token**（只读合成权限，分发给 AstrBot / Grok Bot / Meta Muse / 手机端）。
2. **远程管理保护**：只有在受信任的 HTTPS 反代、Cloudflare Tunnel 或私密内网环境下才开启 `--allow-remote-admin`，不要把裸 HTTP + 弱密钥暴露在公网。
3. **本机云电脑零暴露**：在 Grok Bot 云电脑上运行 CPU 模式时，保持 `--host 127.0.0.1` 默认绑定即可，外部网络无法触达你的语音服务。
4. **公网与算力费用自担**：自建公网隧道、托管 Token 与云端 GPU/VPS 算力费用及合规使用责任均由部署者自行承担（参见 [README.md 免责声明](../README.md#disclaimer)）。
