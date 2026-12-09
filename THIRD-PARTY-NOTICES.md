# 第三方组件、上游出处与素材归属（Third-Party Notices）

> **致谢（Acknowledgements）**：由衷感谢 **[Arutoria2024/Siyin（祀音）](https://github.com/Arutoria2024/Siyin)** 原作者在「祀 (`si`)」专用音色微调、参考音频筛选、语速与韵律调校、人声呼吸抑制/EQ 后处理规范以及 Windows 一体化运行库打包上的倾力投入——如果您喜欢「祀」的音色，欢迎前往原仓库点一个 **⭐ Star** 支持原作者！同时诚挚致谢 **[gsv.cpp](https://github.com/KakaruHayate/gsv.cpp)**、**[GPT-SoVITS](https://github.com/RVC-Boss/GPT-SoVITS)**、**[MyGo](https://mygo.run/)**、**[Lucide](https://lucide.dev)**、**[FFmpeg](https://ffmpeg.org/)** 与 **[modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite)** 等开源项目为本生态奠定的坚实基础。

本项目 **Siyin-Next** 仅为基于开源项目 **[Arutoria2024/Siyin（祀音）](https://github.com/Arutoria2024/Siyin)**（MIT License）的**非官方社区二次修改与衍生扩展项目**，严格聚焦于修改与扩展**跨平台客户端（Go + MyGo Native UI）、内嵌 Web 控制台、单文件 CLI、多协议 Bot/MCP 网关以及服务器/云端部署脚本**。

本仓库**不包含、不修改，也不主张**任何上游音色模型权重（`si` /「祀」）、参考音频、`gsv.cpp` 推理引擎或 `GPT-SoVITS` 的版权；上述核心推理组件与模型/素材的全部权利均归各自原作者所有。

本仓库自有代码以 [LICENSE](LICENSE)（MIT）发布。下列上游与第三方组件、素材各自受其原许可协议约束，使用或再分发前请逐项核对授权状态。

## 上游项目与代码依赖

| 组件 | 位置 / 引用 | 许可 | 来源 |
|---|---|---|---|
| **Siyin（祀音）原仓库** | 架构蓝本、默认音色参数、`sidecar/`、`assets/`、`docs/人声呼吸抑制与EQ处理规范.md` | MIT | [Arutoria2024/Siyin](https://github.com/Arutoria2024/Siyin) |
| **MyGo** | Go 模块依赖 `github.com/egoist/mygo` | MIT | [egoist/mygo](https://github.com/egoist/mygo) / [mygo.run](https://mygo.run/) |
| **Lucide** | 原生界面线性 SVG 图标集（`internal/uiapp/icons.go`） | ISC | [lucide.dev](https://lucide.dev) |
| **GPT-SoVITS 文本前端（G2P）** | `sidecar/frontend/GPT_SoVITS/text/` | MIT | [RVC-Boss/GPT-SoVITS](https://github.com/RVC-Boss/GPT-SoVITS) |
| **modernc.org/sqlite** | Go 模块依赖（纯 Go 无 CGO SQLite） | BSD-3-Clause | [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite) |
| **FFmpeg（ffmpeg / ffprobe）** | 外部运行时依赖（**未随源码提供**） | GPL v3 / LGPL | [ffmpeg.org](https://ffmpeg.org/) |

## 推理引擎与模型（未随源码提供）

| 项目 | 说明 | 许可 / 来源 |
|---|---|---|
| **gsv.cpp 推理引擎**（`gsv_server` 及 ggml 动态库） | 预编译或自行编译的 C++/ggml Vulkan/CUDA/Metal/CPU 引擎 | [KakaruHayate/gsv.cpp](https://github.com/KakaruHayate/gsv.cpp)（MIT，许可副本见 `docs/licenses/`） |
| **GGUF 模型权重**（AR / DiT / Cond / BERT / HuBERT / RefCode / Vocoder 等） | 运行时 `models/*.gguf`（本仓库不随源码分发，也不做修改） | 上游发布页（如 `Arutoria2024/Siyin`、`KakaruHayate/GSV.CPP`）；权重与训练数据许可需单独核对 |
| **G2PW / BERT tokenizer / NLTK 数据** | 运行时 `models/frontend/`、`models/nltk_data/` | 各自上游（G2PW、bert-base-chinese、NLTK） |

## 图像 / 音频素材

| 素材 | 位置 | 说明 |
|---|---|---|
| 角色头像 | `assets/images/character.jpg` | 沿用自原仓库 `Arutoria2024/Siyin`，参考人物图，来源与再分发授权需**单独确认** |
| 应用图标 | `assets/logo.png`、`assets/icons/si-voice.ico` | 沿用自原仓库 `Arutoria2024/Siyin` |
| 水墨背景图 | `assets/images/{banner,ink,ink-landscape-*}.{jpg,png}` | 沿用自原仓库 `Arutoria2024/Siyin` |
| 参考音频 | `models/voices/si/ref_si.wav`（**未随源码提供**） | 音色参考音频，版权归原权利人所有，来源与授权需单独确认 |

> **声明**：
> 1. 本文件仅作上游出处与归属登记，不代表上述第三方素材（尤其是角色立绘、图标、音色权重与参考音频）已获得面向公众的商业或公开发行授权。「控制面代码开源」不等同于全部素材与模型已获再分发或商用授权。
> 2. **Siyin-Next** 与 `Arutoria2024/Siyin`、`gsv.cpp`、`GPT-SoVITS`、`MyGo` 等上游项目**无任何官方隶属、合作或背书关系**。本二改客户端、网关与部署脚本问题请在本项目反馈，切勿直接归咎上游作者。完整使用边界见 [README.md 免责声明](README.md#disclaimer)。
