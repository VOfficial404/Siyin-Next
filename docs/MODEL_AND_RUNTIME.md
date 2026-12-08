# 模型与运行时准备（跨平台）

本仓库仅包含源码与文档，不包含体积较大的 GGUF 模型权重、推理引擎二进制、Python 运行时与 FFmpeg。

如果你本机已经安装了原版 **[Arutoria2024/Siyin](https://github.com/Arutoria2024/Siyin)**，可以**直接复用其 `app/` 目录下的模型与运行时**，无需重复下载：

```bash
siyin serve --app-root "D:\你的原版祀音路径\app" --autostart
```

## 目录约定（相对 `--app-root`）

```text
<app-root>/
├── engine/
│   └── gsv_server(.exe) + ggml*.dll/.dylib/.so
├── models/
│   ├── gsv-ar-*.gguf / gsv-dit-f16all.gguf / gsv-cond-f16.gguf / ...
│   ├── voices/si/ (gsv-ar-si-*.gguf, ref_si.wav, manifest.json)
│   ├── frontend/  (g2pw/, bert_tokenizer/, fast_langdetect/)
│   └── nltk_data/
├── sidecar/       (本仓库已自带，亦兼容原版 frontend/ 路径)
├── tools/ffmpeg/  (可选，用于呼吸音抑制/EQ 后处理与 MP3/Opus/FLAC/AAC 导出)
└── out/workbench/ (自动生成：SQLite 作品库与音频文件)
```

## 平台后端说明

- **Windows**：默认使用 Vulkan 后端（`gsv_server.exe --device vulkan`），兼容 NVIDIA / AMD / Intel；NVIDIA 显卡自动启用显存/温度监控与 80°C 温控保护。
- **macOS**：默认使用 Metal 后端（`--device metal`），需自行编译对应 Apple Silicon / Intel 的 `gsv_server`。
- **Linux**：默认 Vulkan（或 CPU），适合 `siyin serve --lan --autostart` 无头服务器部署。
- **Android / iOS / WebAssembly**：纯客户端模式，不需准备本地模型，在 App 的「连接与接入」页填入服务端地址与 `client` Token 即可使用。

上游 `gsv.cpp v0.1.2` 文件锁定信息保留于 [runtime-lock.json](runtime-lock.json)。
