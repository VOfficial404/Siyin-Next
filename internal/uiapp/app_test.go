package uiapp

import (
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/Arutoria2024/Siyin-Next/internal/api"
	"github.com/Arutoria2024/Siyin-Next/internal/client"
	"github.com/Arutoria2024/Siyin-Next/internal/config"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func savePNG(t *testing.T, img *ui.Tester, path string) {
	t.Helper()
	if path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create png %s: %v", path, err)
	}
	defer f.Close()
	if err := png.Encode(f, img.Image()); err != nil {
		t.Fatalf("encode png %s: %v", path, err)
	}
}

func TestRedesignedUIAutoDarkBotWizardAndMobile(t *testing.T) {
	app := New(Options{
		DefaultBaseURL: "http://127.0.0.1:9881",
		DefaultToken:   "siyin_adm_demo1234567890",
		DisablePolling: true,
	})
	g1, g2, g3 := 18, 62, 45
	app.connected.Set(true)
	app.status.Set(client.WorkbenchStatus{
		EngineOK:     true,
		RuntimeReady: true,
		Voice:        "si",
		Speed:        0.88,
		SampleRate:   24000,
		CanAdmin:     true,
		AppVersion:   "v0.2.0",
		AppUpdate: api.AppUpdateStatus{
			CurrentVersion: "v0.2.0",
			LatestVersion:  "v0.3.0",
			HasUpdate:      true,
			Repo:           "Arutoria2024/Siyin-Next",
			ReleaseURL:     "https://github.com/Arutoria2024/Siyin-Next/releases/tag/v0.3.0",
			ReleaseNotes:   "- 全新多尺寸高清「祀」任务栏图标\n- 内置服务端 Web 控制面板 (/web/)\n- 支持 Docker / NVIDIA GPU 一键部署",
		},
		GPU:          &api.GPUInfo{Name: "NVIDIA GeForce RTX 4070", UtilPct: 45, VRAMUsedMB: 2850, VRAMTotalMB: 12282, TempC: 54},
		History:      []api.LoadPoint{{TS: 1, GPU: &g1}, {TS: 2, GPU: &g2}, {TS: 3, GPU: &g3}},
		LANIPs: []api.LocalIPInfo{
			{Interface: "WLAN", Address: "192.168.1.18"},
			{Interface: "Tailscale", Address: "100.88.12.34"},
		},
	})
	app.waveform.Set([]float64{0.1, 0.35, 0.7, 0.9, 0.55, 0.3, 0.8, 0.6, 0.25, 0.5, 0.85, 0.4, 0.2})

	snapDir := os.Getenv("SIYIN_UI_SNAPSHOT_DIR")

	// 1. Desktop Light Studio (1280x840) — single focal visual card, zero hero clutter
	tt := ui.NewTester(app.View, 1280, 840)
	if !tt.HasText("合成文本") || !tt.HasText("开始合成") {
		t.Fatalf("expected redesigned studio writer & CTA, got: %v", tt.Texts())
	}
	if snapDir != "" {
		savePNG(t, tt, filepath.Join(snapDir, "desktop-studio-light.png"))
	}

	// 2. Automatic OS Dark Mode switch (pure neutral graphite, zero green swamp)
	tt.SetDark(true)
	if snapDir != "" {
		savePNG(t, tt, filepath.Join(snapDir, "desktop-studio-dark.png"))
	}

	// 3. Redesigned 2-column Bot Wizard (Dark mode, matching user's real screenshot context!)
	app.network.Set(client.NetworkStatus{
		Enabled:   true,
		Port:      9890,
		Listening: true,
		Firewall: api.FirewallStatus{
			State:   "missing",
			Enabled: false,
			Port:    9890,
			Command: "New-NetFirewallRule -Name 'SiYinNext-LAN-demo' -Direction Inbound -Action Allow -Protocol TCP -LocalPort 9890 -RemoteAddress LocalSubnet",
		},
	})
	if err := tt.Click("接入 Bot"); err != nil {
		t.Fatalf("click '接入 Bot' failed: %v", err)
	}
	if !tt.HasText("AstrBot 接入配置") || !tt.HasText("一键测试 Bot 接口连通性") {
		t.Fatalf("expected redesigned 2-column bot wizard, got: %v", tt.Texts())
	}
	// API key must be masked by default!
	if tt.HasText("siyin_adm_demo1234567890") {
		t.Fatalf("expected API key to be masked by default in Bot Wizard")
	}
	if err := tt.Click("局域网"); err != nil {
		t.Fatalf("click LAN scope failed: %v", err)
	}
	if !tt.HasText("一键配置防火墙") || !tt.HasText("手动命令") {
		t.Fatalf("expected inline firewall controls in LAN section, got: %v", tt.Texts())
	}
	if snapDir != "" {
		savePNG(t, tt, filepath.Join(snapDir, "desktop-bot-astrbot-dark.png"))
	}

	// Switch to Grok Bot: default 24/7 Cloud-Computer Local CPU mode + Remote SKILL.md + RP mode
	app.botScopeIdx.Set(0)
	if err := tt.Click("Grok Bot"); err != nil {
		t.Fatalf("click Grok Bot tab failed: %v", err)
	}
	if app.botScopeIdx.Peek() != 2 {
		t.Fatalf("expected Grok Bot to auto-select Tunnel/Tailscale scope (2), got %d", app.botScopeIdx.Peek())
	}
	if !tt.HasText("云电脑本机 CPU") || !tt.HasText("复制本机 CPU SKILL.md") || !tt.HasText("检测到 Tailscale：100.88.12.34") {
		t.Fatalf("expected Grok Bot Cloud-Computer Local CPU mode + Tailscale detection, got: %v", tt.Texts())
	}
	if !tt.HasText("http://127.0.0.1:9881/v1/audio/speech") || !tt.HasText("--max-time 180") || !tt.HasText("setup-cloud-cpu.sh") {
		t.Fatalf("expected local 127.0.0.1:9881 CPU SKILL.md and setup-cloud-cpu.sh in Grok Bot CPU mode, got: %v", tt.Texts())
	}
	if err := tt.Click("角色扮演 (RP)"); err != nil {
		t.Fatalf("click RP scenario toggle failed: %v", err)
	}
	if !tt.HasText("复制本机 CPU RP SKILL.md") || !tt.HasText("siyin-voice-addon-cpu") {
		t.Fatalf("expected non-intrusive RP local CPU voice-addon SKILL.md in RP mode, got: %v", tt.Texts())
	}
	if err := tt.Click("远端 SKILL.md"); err != nil {
		t.Fatalf("click Grok Bot remote SKILL.md mode failed: %v", err)
	}
	if !tt.HasText("复制 RP SKILL.md") || !tt.HasText("siyin-voice-addon") {
		t.Fatalf("expected non-intrusive remote RP voice-addon SKILL.md in RP mode, got: %v", tt.Texts())
	}
	if snapDir != "" {
		savePNG(t, tt, filepath.Join(snapDir, "desktop-bot-grok-rp-dark.png"))
	}

	// Switch to Meta Muse
	if err := tt.Click("Meta Muse"); err != nil {
		t.Fatalf("click Meta Muse tab failed: %v", err)
	}
	if !tt.HasText("Meta Muse · 角色扮演 (RP) 语音配置") || !tt.HasText("复制 RP SKILL.md") || !tt.HasText("siyin-voice-addon") {
		t.Fatalf("expected Meta Muse non-intrusive RP voice-addon SKILL.md guide, got: %v", tt.Texts())
	}

	// Switch back to AstrBot while still in RP mode to verify appendable voice-addon rule
	if err := tt.Click("AstrBot"); err != nil {
		t.Fatalf("click AstrBot tab in RP mode failed: %v", err)
	}
	if !tt.HasText("复制发语音附加规则") || !tt.HasText("角色扮演 (RP) 发语音附加包（不改原有人设）") {
		t.Fatalf("expected AstrBot non-intrusive RP voice-addon rule button, got: %v", tt.Texts())
	}

	// Monitor page (3 stat tiles + chart)
	if err := tt.Click("性能监控"); err != nil {
		t.Fatalf("click monitor tab failed: %v", err)
	}
	if !tt.HasText("GPU 温度") || !tt.HasText("显存占用") || !tt.HasText("GPU 计算负载") {
		t.Fatalf("expected 3 GPU stat tiles, got: %v", tt.Texts())
	}
	if snapDir != "" {
		savePNG(t, tt, filepath.Join(snapDir, "desktop-monitor-dark.png"))
	}

	// Settings page (6 compact sections, masked profile tokens by default)
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("click settings tab failed: %v", err)
	}
	if !tt.HasText("外观与主题") || !tt.HasText("应用版本与 GitHub 更新") || !tt.HasText("默认合成参数") || !tt.HasText("服务端连接与安全密钥") {
		t.Fatalf("expected compact Settings sections with GitHub update card, got: %v", tt.Texts())
	}
	if !tt.HasText("关于与致谢") || !tt.HasText("访问原项目 Arutoria2024/Siyin") {
		t.Fatalf("expected upstream attribution card in Settings, got: %v", tt.Texts())
	}
	if tt.HasText("保存仓库") {
		t.Fatalf("expected GitHub update repo to be locked (no '保存仓库' button), got: %v", tt.Texts())
	}
	if !tt.HasText("更新源：Arutoria2024/Siyin-Next（固定官方源）") {
		t.Fatalf("expected locked read-only update repo text, got: %v", tt.Texts())
	}
	if tt.HasText("siyin_adm_demo1234567890") {
		t.Fatalf("expected raw plaintext token hidden by default on Settings page")
	}
	if snapDir != "" {
		savePNG(t, tt, filepath.Join(snapDir, "desktop-settings-dark.png"))
	}

	// 4. Mobile narrow viewport (390x844)
	tt.SetDark(false)
	tt.Resize(390, 844)
	if err := tt.Click("合成"); err != nil {
		t.Fatalf("click mobile studio tab failed: %v", err)
	}
	if snapDir != "" {
		savePNG(t, tt, filepath.Join(snapDir, "mobile-studio.png"))
	}
}

func TestPlatformFontAndDarkTheme(t *testing.T) {
	light := InkLightTheme()
	dark := InkDarkTheme()
	wantFont := ""
	switch runtime.GOOS {
	case "windows":
		wantFont = "Microsoft YaHei UI"
	case "darwin":
		wantFont = "PingFang SC"
	}
	if light.Font != wantFont || dark.Font != wantFont {
		t.Fatalf("expected Font=%q on %s, got light=%q dark=%q", wantFont, runtime.GOOS, light.Font, dark.Font)
	}
	if dark.Surface == dark.Background || dark.Border == dark.Surface {
		t.Fatalf("expected distinct dark surface/border contrast: bg=%v surface=%v border=%v", dark.Background, dark.Surface, dark.Border)
	}
}

func TestLocalProfileAutoSyncsDefaultToken(t *testing.T) {
	dir := t.TempDir()
	storePath := filepath.Join(dir, "profiles.json")
	st := &config.ClientStore{
		Active: "local",
		Profiles: []config.ClientProfile{
			{Name: "local", BaseURL: "http://127.0.0.1:9881", Token: "stale_local_token", Voice: "si", IsLocal: true},
			{Name: "remote", BaseURL: "http://192.168.1.9:9890", Token: "remote_tok", Voice: "si", IsLocal: false},
		},
	}
	if err := config.SaveClientStore(storePath, st); err != nil {
		t.Fatalf("save client store: %v", err)
	}

	app := New(Options{
		StorePath:      storePath,
		DefaultBaseURL: "http://127.0.0.1:9881",
		DefaultToken:   "fresh_local_token",
		DisablePolling: true,
	})
	if got := app.getClient().Token; got != "fresh_local_token" {
		t.Fatalf("expected local profile token synced to fresh_local_token, got %q", got)
	}
	reloaded, err := config.LoadClientStore(storePath, "")
	if err != nil {
		t.Fatalf("reload store: %v", err)
	}
	if got := reloaded.Current().Token; got != "fresh_local_token" {
		t.Fatalf("expected persisted local token fresh_local_token, got %q", got)
	}

	reloaded.Active = "remote"
	if err := config.SaveClientStore(storePath, reloaded); err != nil {
		t.Fatalf("save remote active store: %v", err)
	}
	appRemote := New(Options{
		StorePath:      storePath,
		DefaultBaseURL: "http://127.0.0.1:9881",
		DefaultToken:   "another_local_token",
		DisablePolling: true,
	})
	if got := appRemote.getClient().Token; got != "remote_tok" {
		t.Fatalf("expected remote profile token preserved, got %q", got)
	}
}

func TestExportTaskDownloadsAndSavesViaDialog(t *testing.T) {
	wantBytes := []byte("ID3mock-mp3-audio-payload")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/tasks/t1/export":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{
				"file": "export.mp3",
				"url":  "/api/v1/tasks/t1/audio/export.mp3",
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/tasks/t1/audio/export.mp3":
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write(wantBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	outPath := filepath.Join(t.TempDir(), "saved.mp3")
	var gotOpts mygo.SaveDialogOptions
	done := make(chan struct{}, 1)

	app := New(Options{
		DefaultBaseURL: srv.URL,
		DefaultToken:   "tok",
		DisablePolling: true,
	})
	app.saveDialog = func(opts mygo.SaveDialogOptions) (string, error) {
		gotOpts = opts
		return outPath, nil
	}
	app.connected.Set(true)
	app.tab.Set(tabLibrary)
	app.exportFmtIdx.Set(1) // MP3
	app.tasks.Set([]api.TaskSummary{{
		ID:         "t1",
		Title:      "早安:问候/测试",
		Voice:      "si",
		Speed:      0.88,
		SampleRate: 24000,
		TextLang:   "auto",
		State:      "completed",
		Done:       1,
		Total:      1,
		Duration:   3.2,
	}})

	tt := ui.NewTester(app.View, 1280, 840)
	if err := tt.Click("导出 MP3"); err != nil {
		t.Fatalf("click export button: %v", err)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(outPath); err == nil {
			select {
			case done <- struct{}{}:
			default:
			}
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	select {
	case <-done:
	default:
		t.Fatalf("timed out waiting for exported file at %s", outPath)
	}

	gotBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read saved file: %v", err)
	}
	if string(gotBytes) != string(wantBytes) {
		t.Fatalf("saved bytes mismatch: got %q want %q", string(gotBytes), string(wantBytes))
	}
	if gotOpts.DefaultPath != "早安_问候_测试.mp3" {
		t.Fatalf("unexpected default save filename: %q", gotOpts.DefaultPath)
	}
}

func TestParseInstallMirrorOrProxyAndBannerRequest(t *testing.T) {
	if got := parseInstallMirrorOrProxy(""); got != (api.InstallOptions{}) {
		t.Fatalf("empty input: got %+v", got)
	}
	if got := parseInstallMirrorOrProxy("https://ghfast.top/"); got.MirrorPrefix != "https://ghfast.top/" || got.ProxyURL != "" {
		t.Fatalf("mirror prefix: got %+v", got)
	}
	if got := parseInstallMirrorOrProxy("http://127.0.0.1:7890"); got.ProxyURL != "http://127.0.0.1:7890" || got.MirrorPrefix != "" {
		t.Fatalf("http proxy: got %+v", got)
	}
	if got := parseInstallMirrorOrProxy("socks5://127.0.0.1:1080"); got.ProxyURL != "socks5://127.0.0.1:1080" || got.MirrorPrefix != "" {
		t.Fatalf("socks5 proxy: got %+v", got)
	}

	gotCh := make(chan api.InstallOptions, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/admin/runtime/install":
			var opts api.InstallOptions
			_ = json.NewDecoder(r.Body).Decode(&opts)
			gotCh <- opts
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(api.InstallProgress{Active: true, Phase: "querying"})
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()

	app := New(Options{
		DefaultBaseURL: srv.URL,
		DefaultToken:   "tok",
		DisablePolling: true,
	})
	app.connected.Set(true)
	app.status.Set(client.WorkbenchStatus{CanAdmin: true, RuntimeReady: false})
	app.installMirrorOrProxy.Set("https://ghfast.top/")

	// Slim install strip appears on Studio, NOT blocking Bot Wizard by default
	tt := ui.NewTester(app.View, 1280, 840)
	if !tt.HasText("一键下载引擎与模型") {
		t.Fatalf("expected slim install strip on Studio")
	}
	if err := tt.Click("一键下载引擎与模型"); err != nil {
		t.Fatalf("click install button: %v", err)
	}
	select {
	case opts := <-gotCh:
		if opts.MirrorPrefix != "https://ghfast.top/" || opts.ProxyURL != "" {
			t.Fatalf("unexpected install options sent: %+v", opts)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for POST /api/v1/admin/runtime/install")
	}

	// Switching to Bot tab when not actively downloading should NOT block screen with install strip
	app.status.Set(client.WorkbenchStatus{CanAdmin: true, RuntimeReady: false})
	if err := tt.Click("接入 Bot"); err != nil {
		t.Fatalf("click bot tab: %v", err)
	}
	if tt.HasText("一键下载引擎与模型") {
		t.Fatalf("expected install strip hidden on Bot tab unless explicitly expanded")
	}
}

func TestBotWizardFirewallApplyButton(t *testing.T) {
	gotCh := make(chan bool, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/admin/network/firewall":
			var body struct {
				Enabled bool `json:"enabled"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			gotCh <- body.Enabled
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(api.FirewallStatus{
				State:   "allowed",
				Enabled: true,
				Port:    9890,
				Command: "New-NetFirewallRule ...",
			})
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()

	app := New(Options{
		DefaultBaseURL: srv.URL,
		DefaultToken:   "tok",
		DisablePolling: true,
	})
	app.connected.Set(true)
	app.tab.Set(tabBot)
	app.botScopeIdx.Set(1)
	app.status.Set(client.WorkbenchStatus{CanAdmin: true, RuntimeReady: true})
	app.network.Set(client.NetworkStatus{
		Enabled:   true,
		Port:      9890,
		Listening: true,
		Firewall:  api.FirewallStatus{State: "missing", Enabled: false, Port: 9890},
	})

	tt := ui.NewTester(app.View, 1280, 840)
	if err := tt.Click("一键配置防火墙"); err != nil {
		t.Fatalf("click apply firewall button: %v", err)
	}
	select {
	case enabled := <-gotCh:
		if !enabled {
			t.Fatal("expected enabled=true on firewall apply")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for POST /api/v1/admin/network/firewall")
	}
}

func TestUpdatePillVisibilityAndSettingsTokenMasking(t *testing.T) {
	checkCh := make(chan struct{}, 1)
	cfgCh := make(chan api.UpdateConfigRequest, 2)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/admin/update/check":
			select {
			case checkCh <- struct{}{}:
			default:
			}
			_ = json.NewEncoder(w).Encode(api.AppUpdateStatus{
				CurrentVersion: "v0.2.0",
				LatestVersion:  "v0.3.1",
				HasUpdate:      true,
				Repo:           "Arutoria2024/Siyin-Next",
				ReleaseURL:     "https://github.com/Arutoria2024/Siyin-Next/releases/tag/v0.3.1",
				ReleaseNotes:   "Bug fixes and polish",
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/admin/update/config":
			var req api.UpdateConfigRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			cfgCh <- req
			ignored := req.IgnoredVersion != nil && *req.IgnoredVersion == "v0.3.1"
			const repo = "Arutoria2024/Siyin-Next"
			_ = json.NewEncoder(w).Encode(api.AppUpdateStatus{
				CurrentVersion: "v0.2.0",
				LatestVersion:  "v0.3.1",
				HasUpdate:      true,
				Ignored:        ignored,
				IgnoredVersion: func() string {
					if req.IgnoredVersion != nil {
						return *req.IgnoredVersion
					}
					return ""
				}(),
				Repo:       repo,
				ReleaseURL: "https://github.com/" + repo + "/releases/tag/v0.3.1",
			})
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()

	app := New(Options{
		DefaultBaseURL: srv.URL,
		DefaultToken:   "siyin_adm_demo1234567890",
		DisablePolling: true,
	})
	app.connected.Set(true)
	app.status.Set(client.WorkbenchStatus{
		EngineOK:     true,
		RuntimeReady: true,
		CanAdmin:     true,
		AppVersion:   "v0.2.0",
		AppUpdate: api.AppUpdateStatus{
			CurrentVersion: "v0.2.0",
			LatestVersion:  "v0.3.0",
			HasUpdate:      true,
			Ignored:        false,
			Repo:           "Arutoria2024/Siyin-Next",
			ReleaseURL:     "https://github.com/Arutoria2024/Siyin-Next/releases/tag/v0.3.0",
			ReleaseNotes:   "Highlight note",
		},
	})

	tt := ui.NewTester(app.View, 1280, 840)

	// 1. Update reminder pill appears when HasUpdate && !Ignored
	if !tt.HasText("新版本 v0.3.0") {
		t.Fatalf("expected top-bar update pill '新版本 v0.3.0', got: %v", tt.Texts())
	}

	// 2. Clicking the top-bar pill jumps straight to Settings
	if err := tt.Click("新版本 v0.3.0"); err != nil {
		t.Fatalf("click top-bar update pill: %v", err)
	}
	if app.tab.Peek() != tabSettings {
		t.Fatalf("expected clicking update pill to switch to tabSettings, got %v", app.tab.Peek())
	}

	// 3. Settings page locks GitHub update repo (read-only) and hides raw plaintext token by default
	if tt.HasText("保存仓库") {
		t.Fatalf("expected no '保存仓库' button on Settings page (update repo must be locked)")
	}
	if !tt.HasText("更新源：Arutoria2024/Siyin-Next（固定官方源）") {
		t.Fatalf("expected locked read-only update repo text on Settings page, got: %v", tt.Texts())
	}
	if tt.HasText("siyin_adm_demo1234567890") {
		t.Fatalf("expected Settings page to hide raw token plaintext by default")
	}
	if !tt.HasText("手动添加 / 编辑服务端") {
		t.Fatalf("expected manual server toggle button on Settings page, got: %v", tt.Texts())
	}
	if err := tt.Click("手动添加 / 编辑服务端"); err != nil {
		t.Fatalf("click manual profile toggle: %v", err)
	}
	if !app.showManualProfile.Peek() || !tt.HasText("保存并切换") {
		t.Fatalf("expected manual profile edit form to open after clicking toggle")
	}

	// 4. Test GitHub update actions: download, check, ignore, plus upstream attribution link
	tt.Resize(1280, 1400)
	if err := tt.Click("访问原项目 Arutoria2024/Siyin"); err != nil {
		t.Fatalf("click open upstream repo button: %v", err)
	}
	urls := tt.OpenedURLs()
	if len(urls) == 0 || urls[len(urls)-1] != "https://github.com/Arutoria2024/Siyin" {
		t.Fatalf("unexpected opened upstream URLs: %v", urls)
	}
	tt.Resize(1280, 840)

	if err := tt.Click("前往 GitHub 下载"); err != nil {
		t.Fatalf("click open GitHub release button: %v", err)
	}
	urls = tt.OpenedURLs()
	if len(urls) == 0 || urls[len(urls)-1] != "https://github.com/Arutoria2024/Siyin-Next/releases/tag/v0.3.0" {
		t.Fatalf("unexpected opened release URLs: %v", urls)
	}

	if err := tt.Click("检查新版本"); err != nil {
		t.Fatalf("click check app update: %v", err)
	}
	select {
	case <-checkCh:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for POST /api/v1/admin/update/check")
	}

	// Pump Tester frames so ctx.Post applies v0.3.1
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if app.status.Peek().AppUpdate.LatestVersion == "v0.3.1" {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if app.status.Peek().AppUpdate.LatestVersion != "v0.3.1" {
		t.Fatalf("expected LatestVersion=v0.3.1 after check, got %q", app.status.Peek().AppUpdate.LatestVersion)
	}
	if err := tt.Click("忽略此版本"); err != nil {
		t.Fatalf("click ignore version: %v", err)
	}
	select {
	case req := <-cfgCh:
		if req.IgnoredVersion == nil || *req.IgnoredVersion != "v0.3.1" {
			t.Fatalf("expected IgnoredVersion=v0.3.1, got %+v", req)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for POST /api/v1/admin/update/config")
	}

	// Pump frame so ignored status applies from server response, then verify top-bar pill hides on Studio
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if app.status.Peek().AppUpdate.Ignored {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !app.status.Peek().AppUpdate.Ignored {
		t.Fatal("expected AppUpdate.Ignored=true after clicking ignore")
	}
	app.tab.Set(tabStudio)
	tt.Frame()
	if tt.HasText("新版本 v0.3.1") || tt.HasText("新版本 v0.3.0") {
		t.Fatalf("expected top-bar update pill hidden when Ignored=true, got: %v", tt.Texts())
	}
}
