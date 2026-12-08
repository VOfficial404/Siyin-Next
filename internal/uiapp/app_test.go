package uiapp

import (
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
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
		GPU:          &api.GPUInfo{Name: "NVIDIA GeForce RTX 4070", UtilPct: 45, VRAMUsedMB: 2850, VRAMTotalMB: 12282, TempC: 54},
		History:      []api.LoadPoint{{TS: 1, GPU: &g1}, {TS: 2, GPU: &g2}, {TS: 3, GPU: &g3}},
		LANIPs:       []api.LocalIPInfo{{Interface: "WLAN", Address: "192.168.1.18"}},
	})
	app.waveform.Set([]float64{0.1, 0.35, 0.7, 0.9, 0.55, 0.3, 0.8, 0.6, 0.25, 0.5, 0.85, 0.4, 0.2})

	snapDir := os.Getenv("SIYIN_UI_SNAPSHOT_DIR")

	// 1. Desktop Light Studio (1280x840)
	tt := ui.NewTester(app.View, 1280, 840)
	if !tt.HasText("熟悉的声音，即刻生成。") || !tt.HasText("开始合成") {
		t.Fatalf("expected redesigned studio hero & CTA, got: %v", tt.Texts())
	}
	if snapDir != "" {
		savePNG(t, tt, filepath.Join(snapDir, "desktop-studio-light.png"))
	}

	// 2. Automatic OS Dark Mode switch (simulated OS dark appearance!)
	tt.SetDark(true)
	if snapDir != "" {
		savePNG(t, tt, filepath.Join(snapDir, "desktop-studio-dark.png"))
	}

	// 3. Step-by-step Bot Wizard tab (switch back to light for crisp inspection)
	tt.SetDark(false)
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
	if !tt.HasText("Bot 与跨端接入向导") || !tt.HasText("一键测试 Bot 接口连通性") {
		t.Fatalf("expected bot setup wizard, got: %v", tt.Texts())
	}
	if err := tt.Click("Docker / 局域网其他设备"); err != nil {
		t.Fatalf("click LAN scope failed: %v", err)
	}
	if !tt.HasText("一键配置防火墙") || !tt.HasText("复制命令") {
		t.Fatalf("expected firewall controls in LAN section, got: %v", tt.Texts())
	}
	if err := tt.Click("Grok Bot"); err != nil {
		t.Fatalf("click Grok Bot card failed: %v", err)
	}
	if !tt.HasText("一键复制整段 .env 配置") {
		t.Fatalf("expected Grok Bot .env instructions, got: %v", tt.Texts())
	}
	if snapDir != "" {
		savePNG(t, tt, filepath.Join(snapDir, "desktop-bot-wizard.png"))
	}

	// 4. Mobile narrow viewport (390x844)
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

	// Non-local active profile must keep its own token untouched.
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
	if !strings.HasSuffix(gotOpts.DefaultPath, ".mp3") {
		t.Fatalf("expected .mp3 default path, got %q", gotOpts.DefaultPath)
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

	tt := ui.NewTester(app.View, 1280, 840)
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
