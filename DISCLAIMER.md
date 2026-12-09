# 免责声明与非官方二改说明 · Disclaimer & Unofficial Derivative Notice

> [中文声明](#zh) · [English Disclaimer](#en)

---

<a id="zh"></a>

## 简体中文

在使用、编译、部署或二次分发 **Siyin-Next** 前，请仔细阅读并确认以下全部条款：

### 1. 非官方社区二改与无隶属关系
- 本项目 **Siyin-Next** 仅为基于开源项目 **[Arutoria2024/Siyin（祀音）](https://github.com/Arutoria2024/Siyin)**（MIT License）的**非官方社区二次修改与衍生扩展项目**，与原项目作者及 **[gsv.cpp](https://github.com/KakaruHayate/gsv.cpp)**、**[GPT-SoVITS](https://github.com/RVC-Boss/GPT-SoVITS)**、**[MyGo](https://mygo.run/)**、AstrBot、Grok Bot、Meta Muse 等上游或生态平台**无任何官方隶属、合作或背书关系**。
- 如遇到本二改版客户端、Web 控制台、CLI、Bot/MCP 网关或部署脚本相关问题，**请在本项目提交反馈，切勿直接归咎或打扰上游原项目作者**；涉及上游模型本身或原版软件的问题，请查阅对应上游仓库。

### 2. 二改范围与上游资产归属
- 本仓库**仅聚焦于外围工程与客户端层面的二改扩展**——包括跨平台纯 Go 客户端（MyGo Native UI）、内嵌 Web 控制面板、统一 CLI、多协议 Bot / MCP 语音网关与服务器/云端部署工具。
- 本仓库**不包含、不分发、不修改，也不主张**任何上游音色模型权重（如 `si` /「祀」）、参考音频、`gsv.cpp` 推理引擎或 `GPT-SoVITS` 模型的版权；上述上游模型、引擎与沿用图像素材的全部权利均归各自原作者与权利人所有。

### 3. 合法合规使用边界
- 本项目仅限**个人学习、技术研究与合法合规的个人娱乐**用途。
- **严禁**将本项目（及配合加载的任何语音模型与音色）用于以下行为：
  - 冒充他人身份、电信网络诈骗、敲诈勒索、虚假信息传播、诽谤造谣；
  - 生成或传播色情低俗、暴力血腥、仇恨煽动或任何违反所在地区法律法规与公序良俗的内容；
  - 未经权利人明确书面授权的商业配音、公开商业分发，或任何侵犯他人声音权、肖像权、隐私权、名誉权与著作权的行为。
- 因使用者生成、保存、传播或滥用音频内容所产生的一切法律责任与后果，均由**使用者本人自行承担**，与本仓库维护者、贡献者及上游原作者无关。

### 4. 原样提供与责任限制（AS-IS）
- 本软件按**「现状」（AS-IS）**提供，不附带任何明示或暗示的担保，包括但不限于适销性、特定用途适用性、持续可用性、无故障或不侵权担保。
- 在适用法律允许的最大范围内，无论何种情况，本仓库作者与贡献者均不对因使用或无法使用本软件所导致的任何直接、间接、附带、特殊或后果性损失（包括但不限于数据丢失、硬件损耗、算力成本或业务中断）承担任何责任。

### 5. 自建部署、公网暴露与算力费用责任
- 若部署者自行开启局域网监听（`--lan`）、公网反向代理或隧道（Caddy / Nginx / Cloudflare Tunnel / Tailscale Funnel）、远程管理员模式（`--allow-remote-admin` / `SIYIN_ALLOW_REMOTE_ADMIN=1`）、对外签发或托管 API Token，或在第三方云平台（VPS / AutoDL / RunPod / Google Colab / 云电脑等）部署运行本项目，由此产生的**网络安全风险、接口暴露、密钥泄露、账号合规限制及云端算力/流量费用**均由部署者自行评估并承担全部责任。

### 6. 开源许可边界
- 本仓库自有 Go 源码与文档以 **[MIT License](LICENSE)** 发布。
- 所对接的上游音色权重、参考音频、`gsv.cpp`、`GPT-SoVITS`、`FFmpeg` 及沿用的角色图像素材各自受其原许可协议与版权声明约束。**「控制面与客户端代码开源」绝不等同于全部上游模型与素材已获公开再分发或商业使用授权**，使用或再分发前请务必逐项核对 **[THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md)**。

---

<a id="en"></a>

## English

Please read and acknowledge all of the following terms before using, building, deploying, or redistributing **Siyin-Next**:

### 1. Unofficial Community Modification & Non-Affiliation
- **Siyin-Next** is strictly an **unofficial community secondary modification and derivative project** based on **[Arutoria2024/Siyin](https://github.com/Arutoria2024/Siyin)** (MIT License). It has **no official affiliation, partnership, or endorsement** from the upstream authors of Siyin, **[gsv.cpp](https://github.com/KakaruHayate/gsv.cpp)**, **[GPT-SoVITS](https://github.com/RVC-Boss/GPT-SoVITS)**, **[MyGo](https://mygo.run/)**, AstrBot, Grok Bot, or Meta Muse.
- Please report issues related to this derivative's client, Web Control Panel, CLI, Bot/MCP gateway, or deployment tooling **in this repository only**—do not blame or burden upstream authors for changes introduced here.

### 2. Scope of Modification & Upstream Ownership
- This repository focuses **solely on client and peripheral engineering extensions**: the cross-platform pure-Go native UI (MyGo), embedded Web Control Panel, unified CLI, multi-protocol Bot/MCP voice gateway, and server/cloud deployment tooling.
- This repository **does not bundle, distribute, alter, or claim copyright over** upstream voice weights (such as `si`), reference audio, the `gsv.cpp` inference engine, or `GPT-SoVITS`. All rights to upstream models, engines, and reused visual assets remain with their respective original authors and rights holders.

### 3. Lawful & Compliant Use Boundaries
- This project is intended strictly for **personal learning, technical research, and lawful personal entertainment**.
- You are **strictly prohibited** from using this software (or any voice model loaded with it) for:
  - Impersonation, telecom/online fraud, extortion, disinformation, or defamation;
  - Generating or distributing obscene, hateful, violent, or otherwise unlawful content under applicable local laws;
  - Unauthorized commercial voice-over, public commercial redistribution, or any infringement of another person's voice rights, portrait rights, privacy, reputation, or copyright.
- **Users bear sole legal liability** for all audio generated, stored, transmitted, or misused with this software. Neither the maintainers of this repository nor upstream authors assume responsibility for user-generated content.

### 4. Provided "AS-IS" & Limitation of Liability
- This software is provided **"AS-IS"**, without warranty of any kind, express or implied, including but not limited to merchantability, fitness for a particular purpose, uninterrupted availability, or non-infringement.
- To the maximum extent permitted by applicable law, the authors and contributors shall not be liable for any direct, indirect, incidental, special, or consequential damages (including data loss, hardware wear, compute costs, or service interruption) arising from the use or inability to use this software.

### 5. Self-Hosting, Public Exposure, Tokens & Cloud Costs
- If you enable LAN listening (`--lan`), public reverse proxies or tunnels (Caddy, Nginx, Cloudflare Tunnel, Tailscale Funnel), remote administration (`--allow-remote-admin` / `SIYIN_ALLOW_REMOTE_ADMIN=1`), external API token issuance/hosting, or third-party cloud platforms (VPS, AutoDL, RunPod, Google Colab, cloud computers), **you assume full responsibility** for network security, credential protection, platform compliance, and all compute or bandwidth charges.

### 6. License Boundaries
- Original Go source code and documentation in this repository are licensed under the **[MIT License](LICENSE)**.
- Upstream voice weights, reference audio, `gsv.cpp`, `GPT-SoVITS`, `FFmpeg`, and reused character artwork remain governed by their own licenses and copyright notices. **Open-source client/gateway code does not grant public redistribution or commercial rights for upstream models or third-party assets.** Review **[THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md)** carefully before redistributing or using them.
