//go:build !js && !android && !ios

package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"os"
	"path/filepath"
	goruntime "runtime"
	"time"

	"github.com/Arutoria2024/Siyin-Next/internal/config"
	"github.com/Arutoria2024/Siyin-Next/internal/gateway"
	"github.com/Arutoria2024/Siyin-Next/internal/runtime"
	"github.com/Arutoria2024/Siyin-Next/internal/tts"
	"github.com/Arutoria2024/Siyin-Next/internal/uiapp"
	"github.com/Arutoria2024/Siyin-Next/internal/workbench"
	"github.com/egoist/mygo"
)

const desktopWindowTitle = "祀音 · Siyin-Next"

type hostRuntime struct {
	srv          *gateway.Server
	wb           *workbench.Service
	mgr          *runtime.Manager
	tray         *mygo.Tray
	instanceLock singleInstanceLock
	quitting     bool
}

func initHost() (*hostRuntime, uiapp.Options) {
	instanceLock, alreadyRunning := acquireSingleInstance(desktopWindowTitle)
	if alreadyRunning {
		os.Exit(0)
	}

	appRoot := config.ResolveAppRoot()
	if err := os.MkdirAll(appRoot, 0o755); err != nil {
		log.Printf("[desktop] app root mkdir warning: %v", err)
	}
	cfgPath := config.ResolveConfigPath(appRoot)
	cfg, err := config.Load(cfgPath, appRoot)
	if err != nil {
		log.Printf("[desktop] config load warning: %v", err)
		cfg = config.Default(appRoot)
		cfg.EnsureBootstrap()
	}
	if cfg.Paths.SidecarDir == "" || !fileExists(filepath.Join(cfg.Paths.SidecarDir, "text_sidecar.py")) {
		if sidecarDir := config.LocateSidecarDir(appRoot); sidecarDir != "" {
			cfg.Paths.SidecarDir = sidecarDir
		}
	}
	if err := config.Save(cfgPath, cfg); err != nil {
		log.Printf("[desktop] config save warning: %v", err)
	}

	storePath := config.DefaultClientStorePath()
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", cfg.Gateway.Port)
	adminToken := cfg.PrimaryAdminToken()
	if st, err := config.LoadClientStore(storePath, adminToken); err == nil {
		if st.EnsureLocalToken(baseURL, adminToken) {
			if err := config.SaveClientStore(storePath, st); err != nil {
				log.Printf("[desktop] client store sync warning: %v", err)
			}
		}
	}

	h := &hostRuntime{
		instanceLock: instanceLock,
	}
	mgr := runtime.NewManager(cfg)
	synth := tts.NewSynthesizer(cfg, nil)
	wb, err := workbench.Open(cfg, synth, mgr)
	if err == nil {
		srv := gateway.New(cfg, cfgPath, synth, wb, mgr)
		if err := srv.Start(context.Background()); err != nil {
			// Port 9881 may already be served by `siyin serve`; attach as client cleanly!
			log.Printf("[desktop] local gateway already active or unavailable (%v); running in client mode", err)
			_ = wb.Close()
		} else {
			h.srv = srv
			h.wb = wb
			h.mgr = mgr
		}
	}

	opts := uiapp.Options{
		StorePath:      storePath,
		DefaultBaseURL: baseURL,
		DefaultToken:   adminToken,
		DesktopHost:    true,
	}
	return h, opts
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func (h *hostRuntime) attachWindow(win *mygo.Window) {
	win.OnClose(func(e *mygo.CloseEvent) {
		if !h.quitting && h.tray != nil {
			e.PreventDefault()
			win.Hide()
		}
	})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		h.quitting = true
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		if h.tray != nil {
			h.tray.Destroy()
		}
		h.shutdownGatewayOnly()
		if h.instanceLock != nil {
			h.instanceLock.Release()
		}
	})

	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: "打开祀音工作台", Click: func(*mygo.MenuItem, *mygo.Window) { win.Show(); win.Focus() }},
		mygo.Separator(),
		{Label: "停止本地引擎并退出", Click: func(*mygo.MenuItem, *mygo.Window) {
			h.quitting = true
			if h.mgr != nil {
				h.mgr.Stop()
			}
			mygo.App.Quit()
		}},
		{Label: "退出应用", Click: func(*mygo.MenuItem, *mygo.Window) {
			h.quitting = true
			mygo.App.Quit()
		}},
	})
	tray, err := mygo.NewTray(mygo.TrayOptions{
		Icon:           buildTrayPNG(),
		IconIsTemplate: goruntime.GOOS == "darwin",
		ToolTip:        "祀音 · Siyin-Next 语音工作台",
		Menu:           menu,
	})
	if err == nil {
		h.tray = tray
		if goruntime.GOOS != "linux" {
			tray.OnClick(func() {
				if win.IsVisible() {
					win.Hide()
				} else {
					win.Show()
					win.Focus()
				}
			})
		}
	}
}

func (h *hostRuntime) shutdownGatewayOnly() {
	if h.srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		h.srv.Shutdown(ctx)
		cancel()
	}
	if h.wb != nil {
		_ = h.wb.Close()
	}
}

func buildTrayPNG() []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	ink := color.NRGBA{R: 70, G: 120, B: 107, A: 255}
	if goruntime.GOOS == "darwin" {
		ink = color.NRGBA{R: 0, G: 0, B: 0, A: 255}
	}
	// Minimalist sound-wave glyph for crisp system tray legibility.
	bars := []image.Rectangle{
		image.Rect(5, 12, 8, 20),
		image.Rect(11, 7, 14, 25),
		image.Rect(17, 4, 20, 28),
		image.Rect(23, 10, 26, 22),
	}
	for _, r := range bars {
		draw.Draw(img, r, image.NewUniform(ink), image.Point{}, draw.Src)
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}
