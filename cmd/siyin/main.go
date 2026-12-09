package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Arutoria2024/Siyin-Next/internal/audio"
	"github.com/Arutoria2024/Siyin-Next/internal/client"
	"github.com/Arutoria2024/Siyin-Next/internal/config"
	"github.com/Arutoria2024/Siyin-Next/internal/gateway"
	"github.com/Arutoria2024/Siyin-Next/internal/runtime"
	"github.com/Arutoria2024/Siyin-Next/internal/tts"
	"github.com/Arutoria2024/Siyin-Next/internal/update"
	"github.com/Arutoria2024/Siyin-Next/internal/upstream"
	"github.com/Arutoria2024/Siyin-Next/internal/version"
	"github.com/Arutoria2024/Siyin-Next/internal/workbench"
	mygoaudio "github.com/egoist/mygo/audio"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}
	cmd := os.Args[1]
	args := os.Args[2:]

	var err error
	switch cmd {
	case "serve":
		err = cmdServe(args)
	case "speak", "tts":
		err = cmdSpeak(args)
	case "mcp":
		err = cmdMCP(args)
	case "tasks":
		err = cmdTasks(args)
	case "status":
		err = cmdStatus(args)
	case "doctor":
		err = cmdDoctor(args)
	case "setup":
		err = cmdSetup(args)
	case "sync":
		err = cmdSync(args)
	case "update":
		err = cmdUpdate(args)
	case "config":
		err = cmdConfig(args)
	case "version", "-v", "--version":
		if version.BuildTime != "" {
			fmt.Printf("siyin %s (%s, %s)\n", version.Version, version.Commit, version.BuildTime)
		} else {
			fmt.Printf("siyin %s (%s)\n", version.Version, version.Commit)
		}
		return
	case "help", "-h", "--help":
		printUsage()
		return
	default:
		fmt.Fprintf(os.Stderr, "未知子命令: %s\n\n", cmd)
		printUsage()
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Print(`Siyin-Next (祀音) CLI ` + version.Version + ` — 跨平台本地语音工作台与多协议 Bot 网关

用法:
  siyin <command> [flags]

核心子命令:
  serve     启动无头语音服务端（OpenAI TTS / GPT-SoVITS v2 / 原生流式 / 作品库 / HTTP MCP / Web 控制台）
  speak     合成语音到文件或直接流式播放（支持文本、-f 文件、stdin 管道）
  mcp       以 stdio JSON-RPC 模式运行 MCP 服务（供 Claude / Cursor / AI Agent 接入）
  tasks     管理作品库与队列（list / submit / show / cancel / retry / delete / export / pause）
  status    查看服务端健康、GPU、当前音色与队列状态
  doctor    诊断本地推理引擎、模型、text_sidecar、Python、FFmpeg 与 GPU 环境
  setup     一键从上游 Release 下载并安装推理引擎与「祀」音色模型（或挂载已有目录）
  sync      检查并同步上游 Arutoria2024/Siyin 的音色清单、sidecar 与运行时锁定
  update    检查 GitHub Releases 新版本并显示更新说明与升级指引
  config    管理本地/远程服务器 Profile 与分级 API Token
  version   显示版本号

示例:
  siyin serve --autostart --lan
  siyin serve --host 0.0.0.0 --port 9881 --allow-remote-admin
  siyin speak "你好，欢迎使用祀音。" -o hello.wav
  echo "Hello world" | siyin speak - --lang en --play
  siyin update --check
  siyin mcp
`)
}

func defaultAppRoot() string {
	if v := os.Getenv("SIYIN_APP_ROOT"); v != "" {
		return v
	}
	cwd, _ := os.Getwd()
	if _, err := os.Stat(filepath.Join(cwd, "app", "services", "config.json")); err == nil {
		return filepath.Join(cwd, "app")
	}
	return cwd
}

func defaultConfigPath(appRoot string) string {
	if v := os.Getenv("SIYIN_CONFIG"); v != "" {
		return v
	}
	cand := filepath.Join(appRoot, "services", "config.json")
	if _, err := os.Stat(cand); err == nil {
		return cand
	}
	return filepath.Join(appRoot, "siyin.json")
}

func resolveClient(profileName, baseURL, token string) (*client.Client, error) {
	storePath := config.DefaultClientStorePath()
	// Try to pick up local primary admin token automatically if local config exists.
	localTok := ""
	root := defaultAppRoot()
	if cfg, err := config.Load(defaultConfigPath(root), root); err == nil {
		localTok = cfg.PrimaryAdminToken()
	}
	st, err := config.LoadClientStore(storePath, localTok)
	if err != nil {
		return nil, err
	}
	prof := st.Current()
	if profileName != "" {
		found := false
		for _, p := range st.Profiles {
			if p.Name == profileName {
				prof = p
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("未找到配置 Profile: %s", profileName)
		}
	}
	if baseURL == "" {
		if env := os.Getenv("SIYIN_BASE_URL"); env != "" {
			baseURL = env
		} else {
			baseURL = prof.BaseURL
		}
	}
	if token == "" {
		if env := os.Getenv("SIYIN_API_KEY"); env != "" {
			token = env
		} else if prof.Token != "" {
			token = prof.Token
		} else if prof.IsLocal {
			token = localTok
		}
	}
	return client.New(baseURL, token), nil
}

func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	appRoot := fs.String("app-root", defaultAppRoot(), "应用根目录（包含 models/engine/sidecar）")
	cfgPath := fs.String("config", "", "配置文件路径（默认自动探测）")
	host := fs.String("host", "", "本地网关监听地址（默认 127.0.0.1）")
	port := fs.Int("port", 0, "本地网关端口（默认 9881）")
	lan := fs.Bool("lan", false, "同时开启局域网入口（强制 Token 鉴权）")
	lanPort := fs.Int("lan-port", 0, "局域网端口（默认 9890）")
	allowRemoteAdmin := fs.Bool("allow-remote-admin", false, "允许远程使用管理员 Token 调用管理接口（Docker/服务器模式）")
	device := fs.String("device", "", "推理设备: auto|cpu|vulkan|cuda（也可通过 SIYIN_DEVICE 环境变量指定）")
	autostart := fs.Bool("autostart", false, "启动时自动拉起本地 text_sidecar 与 gsv_server")
	tlsCert := fs.String("tls-cert", "", "可选 TLS 证书路径")
	tlsKey := fs.String("tls-key", "", "可选 TLS 私钥路径")
	_ = fs.Parse(args)

	cp := *cfgPath
	if cp == "" {
		cp = defaultConfigPath(*appRoot)
	}
	cfg, err := config.Load(cp, *appRoot)
	if err != nil {
		return err
	}
	if *host != "" {
		cfg.Gateway.Host = *host
	} else if envHost := strings.TrimSpace(os.Getenv("SIYIN_HOST")); envHost != "" {
		cfg.Gateway.Host = envHost
	}
	if *port > 0 {
		cfg.Gateway.Port = *port
	} else if envPort := strings.TrimSpace(os.Getenv("SIYIN_PORT")); envPort != "" {
		if p, perr := strconv.Atoi(envPort); perr == nil && p > 0 {
			cfg.Gateway.Port = p
		}
	}
	if *lan {
		cfg.Network.LANEnabled = true
	}
	if *lanPort > 0 {
		cfg.Network.LANPort = *lanPort
	}
	if *allowRemoteAdmin || isTruthyEnv("SIYIN_ALLOW_REMOTE_ADMIN") {
		cfg.Network.AllowRemoteAdmin = true
	}
	devOverride := strings.TrimSpace(*device)
	if devOverride == "" {
		devOverride = strings.TrimSpace(os.Getenv("SIYIN_DEVICE"))
	}
	if devOverride == "" {
		devOverride = strings.TrimSpace(os.Getenv("SIYIN_ENGINE_DEVICE"))
	}
	if devOverride != "" {
		if !config.IsValidDevice(devOverride) {
			return fmt.Errorf("无效的 --device / SIYIN_DEVICE 值 %q（支持 auto|cpu|vulkan|cuda|metal）", devOverride)
		}
		cfg.Engine.Device = strings.ToLower(devOverride)
	}
	if envTok := strings.TrimSpace(os.Getenv("SIYIN_ADMIN_TOKEN")); envTok != "" {
		ensureAdminToken(cfg, envTok)
	}
	if *tlsCert != "" && *tlsKey != "" {
		cfg.Network.TLSCert = *tlsCert
		cfg.Network.TLSKey = *tlsKey
	}
	if err := config.Save(cp, cfg); err != nil {
		fmt.Fprintf(os.Stderr, "[warn] 无法保存配置 %s: %v\n", cp, err)
	}

	mgr := runtime.NewManager(cfg)
	synth := tts.NewSynthesizer(cfg, nil)
	wb, err := workbench.Open(cfg, synth, mgr)
	if err != nil {
		return err
	}
	defer wb.Close()

	srv := gateway.New(cfg, cp, synth, wb, mgr)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := srv.Start(ctx); err != nil {
		return err
	}
	defer func() {
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shutCtx)
		mgr.Stop()
	}()

	scheme := "http"
	if cfg.Network.TLSCert != "" && cfg.Network.TLSKey != "" {
		scheme = "https"
	}
	fmt.Printf("祀音 Siyin-Next %s 服务端已启动\n", version.Version)
	fmt.Printf("  本地网关:   %s://%s:%d\n", scheme, cfg.Gateway.Host, cfg.Gateway.Port)
	fmt.Printf("  Web 控制台: %s://%s:%d/web/\n", scheme, cfg.Gateway.Host, cfg.Gateway.Port)
	if cfg.Network.AllowRemoteAdmin {
		fmt.Printf("  远程管理:   已开启（允许远程使用管理员 Token 管理服务）\n")
	}
	if cfg.Network.LANEnabled {
		mode := "强制鉴权，管理接口仅本机"
		if cfg.Network.AllowRemoteAdmin {
			mode = "强制鉴权，已允许远程管理员 Token"
		}
		fmt.Printf("  局域网口:   %s://0.0.0.0:%d（%s）\n", scheme, cfg.Network.LANPort, mode)
	}
	fmt.Printf("  OpenAI TTS: %s://%s:%d/v1/audio/speech\n", scheme, cfg.Gateway.Host, cfg.Gateway.Port)
	fmt.Printf("  GPT-SoVITS: %s://%s:%d/tts\n", scheme, cfg.Gateway.Host, cfg.Gateway.Port)
	fmt.Printf("  HTTP MCP:   %s://%s:%d/mcp\n", scheme, cfg.Gateway.Host, cfg.Gateway.Port)
	fmt.Printf("  推理设备:   %s (实际: %s)\n", cfg.Engine.Device, mgr.ResolveEngineDevice())
	fmt.Printf("  配置文件:   %s\n", cp)

	if *autostart {
		go func() {
			fmt.Println("[runtime] 正在后台拉起本地推理引擎与文本前端…")
			if err := mgr.Start(ctx); err != nil {
				fmt.Fprintf(os.Stderr, "[runtime] 启动本地引擎失败: %v\n", err)
				return
			}
			fmt.Println("[runtime] 本地推理引擎已就绪")
		}()
	}

	<-ctx.Done()
	fmt.Println("\n正在停止服务并释放托管子进程…")
	return nil
}

func cmdSpeak(args []string) error {
	fs := flag.NewFlagSet("speak", flag.ExitOnError)
	profile := fs.String("profile", "", "服务器 Profile 名称")
	baseURL := fs.String("url", "", "服务端地址（覆盖 Profile）")
	token := fs.String("token", "", "API Token（覆盖 Profile）")
	filePath := fs.String("f", "", "从 UTF-8 文本文件读取输入")
	outPath := fs.String("o", "", "输出音频路径（根据扩展名自动选格式，默认 siyin_out.wav）")
	format := fs.String("format", "", "输出格式: wav/mp3/opus/flac/aac/pcm")
	voice := fs.String("voice", "si", "音色 ID")
	speed := fs.Float64("speed", 0, "语速（默认使用服务端配置 0.88）")
	sr := fs.Int("sr", 24000, "采样率 24000 或 48000")
	lang := fs.String("lang", "auto", "正文语言: zh/en/auto/ja/ko 等")
	noPP := fs.Bool("no-postprocess", false, "关闭呼吸音抑制与 EQ 后处理（取原声）")
	play := fs.Bool("play", false, "直接流式播放到扬声器")
	_ = fs.Parse(args)

	var text string
	switch {
	case *filePath != "":
		b, err := os.ReadFile(*filePath)
		if err != nil {
			return err
		}
		text = strings.TrimSpace(string(b))
	case fs.NArg() > 0 && fs.Arg(0) == "-":
		b, err := io.ReadAll(os.Stdin)
		if err != nil {
			return err
		}
		text = strings.TrimSpace(string(b))
	case fs.NArg() > 0:
		text = strings.TrimSpace(strings.Join(fs.Args(), " "))
	default:
		return fmt.Errorf("请提供合成文本、-f 文件路径或 '-' 从标准输入读取")
	}
	if text == "" {
		return fmt.Errorf("输入文本为空")
	}

	c, err := resolveClient(*profile, *baseURL, *token)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Real-time streaming playback mode using MyGo cross-platform audio!
	if *play {
		dec := client.NewLivePCMDecoder(*sr)
		player := mygoaudio.NewPlayer(dec)
		donePlay := make(chan struct{})
		player.OnEnd(func() { close(donePlay) })
		defer player.Close()

		var savePCM []byte
		started := false
		start := time.Now()
		err := c.StreamPCM(ctx, text, *voice, *lang, *speed, *sr, func(chunk []byte) error {
			dec.PushPCM(chunk)
			if *outPath != "" {
				savePCM = append(savePCM, chunk...)
			}
			if !started {
				started = true
				fmt.Fprintf(os.Stderr, "首包到达: %dms，正在播放…\n", time.Since(start).Milliseconds())
				player.Play()
			}
			return nil
		})
		dec.Finish()
		if err != nil {
			return err
		}
		if started {
			select {
			case <-donePlay:
			case <-ctx.Done():
			}
		}
		if *outPath != "" {
			if err := audio.WriteWAVFile(*outPath, *sr, savePCM); err != nil {
				return err
			}
			fmt.Printf("已保存: %s\n", *outPath)
		}
		return nil
	}

	out := *outPath
	if out == "" {
		ext := *format
		if ext == "" {
			ext = "wav"
		}
		out = "siyin_out." + ext
	}
	fmtName := *format
	if fmtName == "" {
		fmtName = strings.TrimPrefix(strings.ToLower(filepath.Ext(out)), ".")
		if fmtName == "" {
			fmtName = "wav"
		}
	}
	var pp *bool
	if *noPP {
		f := false
		pp = &f
	}
	start := time.Now()
	data, _, err := c.Synthesize(ctx, text, *voice, fmtName, *lang, *speed, *sr, pp)
	if err != nil {
		return err
	}
	if err := os.WriteFile(out, data, 0o644); err != nil {
		return err
	}
	fmt.Printf("合成完成: %s (%d bytes, %dms)\n", out, len(data), time.Since(start).Milliseconds())
	return nil
}

func cmdMCP(args []string) error {
	fs := flag.NewFlagSet("mcp", flag.ExitOnError)
	profile := fs.String("profile", "", "服务器 Profile 名称")
	baseURL := fs.String("url", "", "服务端地址")
	token := fs.String("token", "", "API Token")
	_ = fs.Parse(args)

	c, err := resolveClient(*profile, *baseURL, *token)
	if err != nil {
		return err
	}

	// Stdio JSON-RPC bridge forwarding cleanly to the Siyin server's /mcp endpoint.
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		resp, err := c.CallMCP(ctx, []byte(line))
		if err != nil {
			// Return a valid JSON-RPC error instead of crashing the Agent connection.
			var req struct {
				ID any `json:"id"`
			}
			_ = json.Unmarshal([]byte(line), &req)
			errObj, _ := json.Marshal(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"error":   map[string]any{"code": -32000, "message": err.Error()},
			})
			_, _ = os.Stdout.Write(append(errObj, '\n'))
			continue
		}
		if len(resp) > 0 {
			if resp[len(resp)-1] != '\n' {
				resp = append(resp, '\n')
			}
			_, _ = os.Stdout.Write(resp)
		}
	}
	return scanner.Err()
}

func cmdTasks(args []string) error {
	if len(args) == 0 {
		args = []string{"list"}
	}
	sub := args[0]
	rest := args[1:]

	fs := flag.NewFlagSet("tasks "+sub, flag.ExitOnError)
	profile := fs.String("profile", "", "Profile 名称")
	baseURL := fs.String("url", "", "服务端地址")
	token := fs.String("token", "", "API Token")
	title := fs.String("title", "", "作品标题")
	file := fs.String("f", "", "从 TXT 文件提交")
	format := fs.String("format", "mp3", "导出格式")
	out := fs.String("o", "", "导出下载路径")
	lang := fs.String("lang", "auto", "正文语言")
	speed := fs.Float64("speed", 0, "语速")
	_ = fs.Parse(rest)

	c, err := resolveClient(*profile, *baseURL, *token)
	if err != nil {
		return err
	}
	ctx := context.Background()

	switch sub {
	case "list", "ls":
		tasks, err := c.ListTasks(ctx, 50)
		if err != nil {
			return err
		}
		if len(tasks) == 0 {
			fmt.Println("作品库暂无任务。")
			return nil
		}
		fmt.Printf("%-10s %-11s %-7s %-8s %s\n", "ID", "状态", "进度", "时长", "标题")
		for _, t := range tasks {
			fmt.Printf("%-10s %-11s %d/%-5d %6.1fs  %s\n",
				t.ID[:8], t.State, t.Done, t.Total, t.Duration, t.Title)
		}
		return nil

	case "submit":
		text := strings.TrimSpace(strings.Join(fs.Args(), " "))
		fname := ""
		if *file != "" {
			b, err := os.ReadFile(*file)
			if err != nil {
				return err
			}
			text = strings.TrimSpace(string(b))
			fname = filepath.Base(*file)
		}
		if text == "" {
			return fmt.Errorf("请提供文本或 -f 文件路径")
		}
		task, err := c.SubmitTask(ctx, workbench.SubmitRequest{
			Text: text, Title: *title, Filename: fname, TextLang: *lang, Speed: *speed,
		})
		if err != nil {
			return err
		}
		fmt.Printf("已入队: %s (%s, %d 段)\n", task.ID, task.Title, task.Total)
		return nil

	case "cancel":
		if fs.NArg() == 0 {
			return fmt.Errorf("请提供任务 ID")
		}
		return c.CancelTask(ctx, fs.Arg(0))

	case "retry":
		if fs.NArg() == 0 {
			return fmt.Errorf("请提供任务 ID")
		}
		return c.RetryTask(ctx, fs.Arg(0))

	case "delete", "rm":
		if fs.NArg() == 0 {
			return fmt.Errorf("请提供任务 ID")
		}
		return c.DeleteTask(ctx, fs.Arg(0))

	case "pause":
		paused, err := c.TogglePause(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("队列已暂停: %v\n", paused)
		return nil

	case "export":
		if fs.NArg() == 0 {
			return fmt.Errorf("请提供任务 ID")
		}
		id := fs.Arg(0)
		filename, err := c.ExportTask(ctx, id, *format)
		if err != nil {
			return err
		}
		data, err := c.DownloadTaskAudio(ctx, id, filename)
		if err != nil {
			return err
		}
		target := *out
		if target == "" {
			target = id[:8] + "." + *format
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return err
		}
		fmt.Printf("已导出: %s (%d bytes)\n", target, len(data))
		return nil

	default:
		return fmt.Errorf("未知 tasks 子命令: %s", sub)
	}
}

func cmdStatus(args []string) error {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	profile := fs.String("profile", "", "Profile 名称")
	baseURL := fs.String("url", "", "服务端地址")
	token := fs.String("token", "", "API Token")
	asJSON := fs.Bool("json", false, "输出 JSON")
	_ = fs.Parse(args)

	c, err := resolveClient(*profile, *baseURL, *token)
	if err != nil {
		return err
	}
	st, err := c.Status(context.Background())
	if err != nil {
		return err
	}
	if *asJSON {
		b, _ := json.MarshalIndent(st, "", "  ")
		fmt.Println(string(b))
		return nil
	}
	fmt.Printf("服务地址: %s\n", c.BaseURL)
	if st.AppVersion != "" {
		fmt.Printf("应用版本: %s\n", st.AppVersion)
	}
	fmt.Printf("引擎就绪: %v (启动中: %v)\n", st.EngineOK, st.Starting)
	fmt.Printf("当前音色: %s (语速 %.2f, 采样率 %dHz)\n", st.Voice, st.Speed, st.SampleRate)
	fmt.Printf("队列状态: paused=%v hot=%v current=%s\n", st.Paused, st.Hot, st.Current)
	fmt.Printf("局域网口: enabled=%v port=%d (管理员权限: %v)\n", st.LANEnabled, st.LANPort, st.CanAdmin)
	if st.GPU != nil {
		fmt.Printf("GPU 监控: %s | 显存 %d/%d MB | 负载 %d%% | 温度 %d°C\n",
			st.GPU.Name, st.GPU.VRAMUsedMB, st.GPU.VRAMTotalMB, st.GPU.UtilPct, st.GPU.TempC)
	}
	if st.AppUpdate.HasUpdate && !st.AppUpdate.Ignored {
		fmt.Printf("发现新版本: %s -> %s（运行 `siyin update` 查看详情，或访问 %s）\n",
			st.AppUpdate.CurrentVersion, st.AppUpdate.LatestVersion, st.AppUpdate.ReleaseURL)
	}
	return nil
}

func cmdDoctor(args []string) error {
	fs := flag.NewFlagSet("doctor", flag.ExitOnError)
	appRoot := fs.String("app-root", defaultAppRoot(), "应用根目录")
	_ = fs.Parse(args)

	cfg, err := config.Load(defaultConfigPath(*appRoot), *appRoot)
	if err != nil {
		return err
	}
	mgr := runtime.NewManager(cfg)
	items := mgr.Doctor()
	fmt.Printf("Siyin-Next 环境诊断 (AppRoot: %s)\n", cfg.AppRoot)
	for _, it := range items {
		mark := "✓"
		if !it.OK {
			mark = "✗"
		}
		fmt.Printf("  [%s] %-28s %s\n", mark, it.Name, it.Detail)
	}
	return nil
}

func cmdSetup(args []string) error {
	fs := flag.NewFlagSet("setup", flag.ExitOnError)
	appRoot := fs.String("app-root", defaultAppRoot(), "安装目标目录")
	attach := fs.String("attach", "", "挂载已有的原版祀音目录（免下载）")
	_ = fs.Parse(args)

	cp := defaultConfigPath(*appRoot)
	cfg, err := config.Load(cp, *appRoot)
	if err != nil {
		return err
	}
	if *attach != "" {
		cand := *attach
		if _, err := os.Stat(filepath.Join(cand, "app", "models")); err == nil {
			cand = filepath.Join(cand, "app")
		}
		if _, err := os.Stat(filepath.Join(cand, "models")); err != nil {
			return fmt.Errorf("未在 %s 找到 models/ 目录", cand)
		}
		cfg.ResolvePaths(cand)
		added := cfg.DiscoverUpstreamVoices(cand)
		if err := config.Save(cp, cfg); err != nil {
			return err
		}
		fmt.Printf("已挂载已有祀音目录：%s（发现音色 %d 个），配置已保存到 %s\n", cand, added, cp)
		return nil
	}

	mgr := runtime.NewManager(cfg)
	ins := runtime.NewInstaller(mgr)
	if st := ins.Status(); st.Ready {
		fmt.Println("本地推理引擎与「祀」音色模型均已就绪，无需重复下载。")
		return nil
	}
	fmt.Printf("开始从上游 Arutoria2024/Siyin 下载便携版运行环境到 %s（约 2.8 GB，支持断点续传）…\n", cfg.AppRoot)
	if err := ins.StartDownload(nil); err != nil {
		return err
	}
	for {
		time.Sleep(1 * time.Second)
		st := ins.Status()
		fmt.Printf("\r[%s] %-60s", st.Phase, st.Message)
		if !st.Active {
			fmt.Println()
			if st.Error != "" {
				return fmt.Errorf("%s", st.Error)
			}
			cfg.DiscoverUpstreamVoices(cfg.AppRoot)
			_ = config.Save(cp, cfg)
			fmt.Println("✓ 安装完成！现在可以运行 `siyin serve --autostart` 或打开桌面端使用。")
			return nil
		}
	}
}

func cmdSync(args []string) error {
	fs := flag.NewFlagSet("sync", flag.ExitOnError)
	repoRoot := fs.String("repo-root", defaultAppRoot(), "Siyin-Next 根目录")
	apply := fs.Bool("apply", false, "实际拉取并应用上游变更（默认仅检查）")
	fromDir := fs.String("from", "", "从本地已克隆的 Arutoria2024/Siyin 目录同步（离线模式）")
	_ = fs.Parse(args)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	if *fromDir != "" {
		res, err := upstream.SyncFromSource(*repoRoot, *fromDir, "", "")
		if err != nil {
			return err
		}
		fmt.Printf("已从本地目录 %s 同步完成，更新路径: %v\n", *fromDir, res.CopiedPaths)
		return nil
	}

	if !*apply {
		st, err := upstream.CheckUpdate(ctx, *repoRoot, "")
		if err != nil {
			return err
		}
		fmt.Printf("上游仓库: %s\n", st.Repo)
		fmt.Printf("  当前锁定: %s (%s)\n", st.CurrentTag, shortSHA(st.CurrentCommit))
		fmt.Printf("  上游最新: %s (%s) %s\n", st.LatestTag, shortSHA(st.LatestCommit), st.CommitMessage)
		if st.HasUpdate {
			fmt.Println("  状态: 发现上游更新！运行 `siyin sync --apply` 同步 sidecar、音色清单与运行时锁定。")
		} else {
			fmt.Println("  状态: 已与上游保持最新。")
		}
		return nil
	}

	res, err := upstream.SyncFromGit(ctx, *repoRoot)
	if err != nil {
		return err
	}
	fmt.Printf("同步完成: %s -> %s (tag=%s)\n  已更新: %v\n",
		shortSHA(res.PreviousCommit), shortSHA(res.NewCommit), res.Tag, res.CopiedPaths)
	return nil
}

func shortSHA(s string) string {
	if len(s) > 7 {
		return s[:7]
	}
	return s
}

func isTruthyEnv(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func ensureAdminToken(cfg *config.Config, token string) {
	for i := range cfg.Auth.Tokens {
		if cfg.Auth.Tokens[i].Token == token {
			cfg.Auth.Tokens[i].Role = config.RoleAdmin
			cfg.Auth.Tokens[i].Revoked = false
			cfg.Gateway.Token = token
			return
		}
	}
	rec := config.TokenRecord{
		ID:        "env-admin",
		Name:      "Server Admin Key (ENV)",
		Role:      config.RoleAdmin,
		Token:     token,
		CreatedAt: time.Now().Unix(),
	}
	cfg.Auth.Tokens = append([]config.TokenRecord{rec}, cfg.Auth.Tokens...)
	cfg.Gateway.Token = token
}

func cmdUpdate(args []string) error {
	fs := flag.NewFlagSet("update", flag.ExitOnError)
	_ = fs.Bool("check", true, "检查 GitHub Releases 最新版本")
	appRoot := fs.String("app-root", defaultAppRoot(), "应用根目录（用于读取本地配置）")
	_ = fs.Parse(args)

	updateCfg := config.UpdateConfig{
		Enabled:            true,
		Repo:               version.Repo,
		CheckIntervalHours: 12,
	}
	if cfg, err := config.Load(defaultConfigPath(*appRoot), *appRoot); err == nil {
		updateCfg = cfg.Update
		updateCfg.Enabled = true
	}
	// Always lock update repository to the compile-time constant.
	updateCfg.Repo = version.Repo

	chk := update.NewChecker(updateCfg, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()

	st := chk.Check(ctx, true)
	fmt.Printf("Siyin-Next 当前版本: %s (%s)\n", st.CurrentVersion, version.Commit)
	fmt.Printf("检查仓库: %s\n", st.Repo)
	if st.Error != "" {
		fmt.Printf("检查结果: %s\n", st.Error)
		fmt.Printf("手动查看 Releases: https://github.com/%s/releases\n", st.Repo)
		return nil
	}
	fmt.Printf("最新版本: %s\n", st.LatestVersion)
	if st.HasUpdate {
		fmt.Println("状态: 发现新版本！")
	} else {
		fmt.Println("状态: 当前已是最新版本。")
	}
	if st.ReleaseNotes != "" {
		fmt.Printf("\n更新说明:\n%s\n", st.ReleaseNotes)
	}
	if st.ReleaseURL != "" {
		fmt.Printf("\n下载地址: %s\n", st.ReleaseURL)
	}
	fmt.Println("Docker 升级命令: docker compose pull && docker compose up -d")
	return nil
}

func cmdConfig(args []string) error {
	if len(args) == 0 {
		args = []string{"profiles"}
	}
	sub := args[0]
	rest := args[1:]
	storePath := config.DefaultClientStorePath()
	st, err := config.LoadClientStore(storePath, "")
	if err != nil {
		return err
	}

	switch sub {
	case "profiles":
		fmt.Printf("客户端配置: %s (当前激活: %s)\n", storePath, st.Active)
		for _, p := range st.Profiles {
			mark := " "
			if p.Name == st.Active {
				mark = "*"
			}
			fmt.Printf("  %s %-12s %s\n", mark, p.Name, p.BaseURL)
		}
		return nil

	case "add-profile":
		fs := flag.NewFlagSet("add-profile", flag.ExitOnError)
		name := fs.String("name", "", "Profile 名称（如 home / server）")
		u := fs.String("url", "", "服务端 URL（如 http://192.168.1.10:9890）")
		tok := fs.String("token", "", "API Token")
		_ = fs.Parse(rest)
		if *name == "" || *u == "" {
			return fmt.Errorf("需要 --name 和 --url")
		}
		st.Upsert(config.ClientProfile{Name: *name, BaseURL: *u, Token: *tok, Voice: "si"})
		st.Active = *name
		return config.SaveClientStore(storePath, st)

	case "use":
		if len(rest) == 0 {
			return fmt.Errorf("请指定 Profile 名称")
		}
		st.Active = rest[0]
		return config.SaveClientStore(storePath, st)

	case "tokens":
		c, err := resolveClient("", "", "")
		if err != nil {
			return err
		}
		toks, err := c.ListTokens(context.Background())
		if err != nil {
			return err
		}
		for _, t := range toks {
			fmt.Printf("  %-10s %-6s revoked=%-5v %-20s %s\n", t.ID, t.Role, t.Revoked, t.Name, t.Preview)
		}
		return nil

	case "create-token":
		fs := flag.NewFlagSet("create-token", flag.ExitOnError)
		name := fs.String("name", "Bot Client", "Token 名称（如 AstrBot / Muse / iPhone）")
		role := fs.String("role", "client", "角色: client 或 admin")
		_ = fs.Parse(rest)
		c, err := resolveClient("", "", "")
		if err != nil {
			return err
		}
		rec, err := c.CreateToken(context.Background(), *name, config.Role(*role))
		if err != nil {
			return err
		}
		fmt.Printf("已创建 Token（仅展示一次，请妥善保存）:\n  ID:    %s\n  Name:  %s\n  Role:  %s\n  Token: %s\n",
			rec.ID, rec.Name, rec.Role, rec.Token)
		return nil

	case "revoke-token":
		if len(rest) == 0 {
			return fmt.Errorf("请指定要吊销的 Token ID")
		}
		c, err := resolveClient("", "", "")
		if err != nil {
			return err
		}
		return c.RevokeToken(context.Background(), rest[0])

	default:
		return fmt.Errorf("未知 config 子命令: %s", sub)
	}
}
