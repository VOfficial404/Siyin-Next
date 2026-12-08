package uiapp

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/Arutoria2024/Siyin-Next/internal/api"
	"github.com/Arutoria2024/Siyin-Next/internal/client"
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

	// 1. Desktop Light Studio (1280x820)
	tt := ui.NewTester(app.View, 1280, 820)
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
	if err := tt.Click("接入 Bot"); err != nil {
		t.Fatalf("click '接入 Bot' failed: %v", err)
	}
	if !tt.HasText("Bot 与跨端接入向导") || !tt.HasText("一键测试 Bot 接口连通性") {
		t.Fatalf("expected bot setup wizard, got: %v", tt.Texts())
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
