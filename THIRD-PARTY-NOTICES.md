# 第三方组件、上游出处与素材归属（Third-Party Notices）

本项目 **Siyin-Next** 衍生并重构自开源项目 **[Arutoria2024/Siyin（祀音）](https://github.com/Arutoria2024/Siyin)**（MIT License），在其本地语音工作台的产品设计、参数调优经验、`sidecar` 文本前端集成与后处理规范基础上，使用 Go 与 MyGo 重写为跨平台（Windows / macOS / Linux / Android / iOS / WebAssembly）+ CLI + 多协议 Bot 网关版本。

本仓库自有代码以 [LICENSE](LICENSE)（MIT）发布。下列上游与第三方组件、素材各自受其原许可约束，分发前请逐项核对授权状态。

## 上游项目与代码依赖

| 组件 | 位置 / 引用 | 许可 | 来源 |
|---|---|---|---|
| **Siyin（祀音）原仓库** | 架构蓝本、默认音色参数、`sidecar/`、`assets/`、`docs/人声呼吸抑制与EQ处理规范.md` | MIT | [Arutoria2024/Siyin](https://github.com/Arutoria2024/Siyin) |
| **MyGo** | Go 模块依赖 `github.com/egoist/mygo` | MIT | [egoist/mygo](https://github.com/egoist/mygo) / [mygo.run](https://mygo.run/) |
| **GPT-SoVITS 文本前端（G2P）** | `sidecar/frontend/GPT_SoVITS/text/` | MIT | [RVC-Boss/GPT-SoVITS](https://github.com/RVC-Boss/GPT-SoVITS) |
| **modernc.org/sqlite** | Go 模块依赖（纯 Go 无 CGO SQLite） | BSD-3-Clause | [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite) |
| **FFmpeg（ffmpeg / ffprobe）** | 外部运行时依赖（**未随源码提供**） | GPL v3 / LGPL | [ffmpeg.org](https://ffmpeg.org/) |

## 推理引擎与模型（未随源码提供）

| 项目 | 说明 | 许可 / 来源 |
|---|---|---|
| **gsv.cpp 推理引擎**（`gsv_server` 及 ggml 动态库） | 预编译或自行编译的 C++/ggml Vulkan/Metal/CPU 引擎 | [KakaruHayate/gsv.cpp](https://github.com/KakaruHayate/gsv.cpp)（MIT，许可副本见 `docs/licenses/`） |
| **GGUF 模型权重**（AR / DiT / Cond / BERT / HuBERT / RefCode / Vocoder） | 运行时 `models/*.gguf` | Hugging Face `KakaruHayate/GSV.CPP` 等上游发布页；权重与训练数据许可需单独核对 |
| **G2PW / BERT tokenizer / NLTK 数据** | 运行时 `models/frontend/`、`models/nltk_data/` | 各自上游（G2PW、bert-base-chinese、NLTK） |

## 图像 / 音频素材

| 素材 | 位置 | 说明 |
|---|---|---|
| 角色头像 | `assets/images/character.jpg` | 沿用自原仓库 `Arutoria2024/Siyin`，参考人物图，来源与再分发授权需**单独确认** |
| 应用图标 | `assets/logo.png`、`assets/icons/si-voice.ico` | 沿用自原仓库 `Arutoria2024/Siyin` |
| 水墨背景图 | `assets/images/{banner,ink,ink-landscape-*}.{jpg,png}` | 沿用自原仓库 `Arutoria2024/Siyin` |
| 参考音频 | `models/voices/si/ref_si.wav`（**未随源码提供**） | 音色参考音频，来源与授权需单独确认 |

> **声明**：本文件仅做归属登记，不代表上述第三方素材（尤其是角色立绘、图标与参考音频）已获得面向公众的商业或公开发行授权。「代码开源」不等同于全部素材已获再分发授权。本项目与 `Arutoria2024/Siyin`、`gsv.cpp`、`GPT-SoVITS`、`MyGo` 等上游项目无官方隶属或背书关系。
