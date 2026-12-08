package uiapp

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDesktopAndMobileResponsiveNavigation(t *testing.T) {
	app := New(Options{
		DefaultBaseURL: "http://127.0.0.1:9881",
		DefaultToken:   "test-token",
		DisablePolling: true,
	})

	// 1. Desktop wide viewport (1200x800)
	tt := ui.NewTester(app.View, 1200, 800)
	if !tt.HasText("语音合成工作台") {
		t.Fatalf("expected studio heading on initial desktop frame, got texts: %v", tt.Texts())
	}
	if err := tt.Click("作品库与队列"); err != nil {
		t.Fatalf("click library nav failed: %v", err)
	}
	if !tt.HasText("作品库与任务队列") {
		t.Fatalf("expected library heading after click, got: %v", tt.Texts())
	}
	if err := tt.Click("连接与接入"); err != nil {
		t.Fatalf("click connect nav failed: %v", err)
	}
	if !tt.HasText("连接、局域网与 Bot 接入") {
		t.Fatalf("expected connect heading after click, got: %v", tt.Texts())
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
