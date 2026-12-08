package uiapp

import (
	"testing"

	"github.com/Arutoria2024/Siyin-Next/internal/api"
	"github.com/Arutoria2024/Siyin-Next/internal/client"
	"github.com/egoist/mygo/ui"
)

func TestDesktopAndMobileResponsiveNavigationAndCharts(t *testing.T) {
	app := New(Options{
		DefaultBaseURL: "http://127.0.0.1:9881",
		DefaultToken:   "test-token",
		DisablePolling: true,
	})
	// Seed realistic GPU history so the 15-min chart polyline renders during headless test.
	g1, g2, g3 := 18, 62, 45
	app.status.Set(client.WorkbenchStatus{
		EngineOK:   true,
		Voice:      "si",
		Speed:      0.88,
		SampleRate: 24000,
		CanAdmin:   true,
		GPU:        &api.GPUInfo{Name: "RTX 4070", UtilPct: 45, VRAMUsedMB: 2850, VRAMTotalMB: 12282, TempC: 54},
		History: []api.LoadPoint{
			{TS: 1, GPU: &g1},
			{TS: 2, GPU: &g2},
			{TS: 3, GPU: &g3},
		},
	})

	// 1. Desktop wide viewport (1200x800)
	tt := ui.NewTester(app.View, 1200, 800)
	if !tt.HasText("语音合成工作台") || !tt.HasText("导入 TXT") {
		t.Fatalf("expected studio heading & TXT import button, got: %v", tt.Texts())
	}
	if err := tt.Click("作品库与队列"); err != nil {
		t.Fatalf("click library nav failed: %v", err)
	}
	if !tt.HasText("导入音频") || !tt.HasText("Opus") {
		t.Fatalf("expected audio import & export format bar, got: %v", tt.Texts())
	}
	if err := tt.Click("性能监控"); err != nil {
		t.Fatalf("click monitor nav failed: %v", err)
	}
	if !tt.HasText("最近 15 分钟 GPU 负载曲线 (%)") || !tt.HasText("检查上游更新") {
		t.Fatalf("expected GPU chart & upstream sync card, got: %v", tt.Texts())
	}
	if err := tt.Click("连接与接入"); err != nil {
		t.Fatalf("click connect nav failed: %v", err)
	}
	if !tt.HasText("复制连接码") || !tt.HasText("导入连接码") {
		t.Fatalf("expected connect code buttons, got: %v", tt.Texts())
	}

	// 2. Mobile narrow viewport (390x844 — iPhone / Android dimensions)
	tt.Resize(390, 844)
	if err := tt.Click("监控"); err != nil {
		t.Fatalf("click mobile bottom nav '监控' failed: %v", err)
	}
	if !tt.HasText("性能与推理服务监控") {
		t.Fatalf("expected monitor heading on mobile view, got: %v", tt.Texts())
	}
}
