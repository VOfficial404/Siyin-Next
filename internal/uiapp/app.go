package uiapp

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Arutoria2024/Siyin-Next/internal/api"
	"github.com/Arutoria2024/Siyin-Next/internal/client"
	"github.com/Arutoria2024/Siyin-Next/internal/config"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
)

type tabID int

const (
	tabStudio tabID = iota
	tabLibrary
	tabBot
	tabMonitor
	tabSettings
)

// Options configures a Siyin Native UI workbench instance.
type Options struct {
	StorePath      string
	DefaultBaseURL string
	DefaultToken   string
	DesktopHost    bool
	DisablePolling bool // true in deterministic headless UI tests
	SetThemeSource func(mygo.ThemeSource)
}

var (
	langOptions   = []string{"auto", "zh", "en", "ja", "ko"}
	langLabels    = []string{"混合", "中文", "英文", "日", "韩"}
	exportFormats = []string{"wav", "mp3", "opus", "flac", "m4a", "pcm"}
	exportLabels  = []string{"WAV", "MP3", "Opus", "FLAC", "M4A", "PCM"}
)

// App holds reactive Signals rendered by MyGo v1.0 Native UI (GPU-drawn, zero WebView).
type App struct {
	opts  Options
	store *config.ClientStore

	cliMu sync.RWMutex
	cli   *client.Client

	audioMu    sync.Mutex
	streamStop context.CancelFunc
	player     *audio.Player
	polling    bool

	// Injectable for headless tests; defaults to mygo.Dialog.Save.
	saveDialog func(mygo.SaveDialogOptions) (string, error)

	// Navigation & appearance (defaults to automatic OS light/dark tracking!)
	tab        *ui.Signal[tabID]
	themeMode  *ui.Signal[int] // 0=Auto(OS), 1=Light, 2=Dark
	connected  *ui.Signal[bool]
	connErr    *ui.Signal[string]
	notice     *ui.Signal[string]
	baseURLSig *ui.Signal[string]

	// Studio inputs
	text        *ui.Signal[string]
	title       *ui.Signal[string]
	voice       *ui.Signal[string]
	voices      *ui.Signal[[]string]
	langIdx     *ui.Signal[int]
	speed       *ui.Signal[float64]
	srIdx       *ui.Signal[int]
	postprocess *ui.Signal[bool]

	// Persistent bottom player dock state
	streaming   *ui.Signal[bool]
	nowTitle    *ui.Signal[string]
	nowSubtitle *ui.Signal[string]
	volume      *ui.Signal[float64]

	// Library & waveform detail state
	exportFmtIdx *ui.Signal[int]
	selectedID   *ui.Signal[string]
	selectedText *ui.Signal[string]
	waveform     *ui.Signal[[]float64]

	// Bot wizard & settings state
	botChoice         *ui.Signal[botTarget]
	botScopeIdx       *ui.Signal[int] // 0=local 127.0.0.1, 1=LAN/Docker, 2=Tailscale/Tunnel
	botModeIdx        *ui.Signal[int] // 0=SKILL.md / OpenAI, 1=MCP / GPT-SoVITS
	botUseCaseIdx     *ui.Signal[int] // 0=日常助手, 1=角色扮演 (RP)
	botToken          *ui.Signal[string]
	botTunnelURL      *ui.Signal[string]
	botRevealKey      *ui.Signal[bool]
	botShowFwCmd      *ui.Signal[bool]
	botShowTunnelCmd  *ui.Signal[bool]
	botTestOK         *ui.Signal[bool]
	botTestMsg        *ui.Signal[string]
	showInstallDrawer *ui.Signal[bool]
	showInstallNet    *ui.Signal[bool]
	defSpeedStr       *ui.Signal[string]
	defStepsStr       *ui.Signal[string]
	defPauseStr       *ui.Signal[string]

	// Server snapshots
	status   *ui.Signal[client.WorkbenchStatus]
	tasks    *ui.Signal[[]api.TaskSummary]
	tokens   *ui.Signal[[]client.TokenSummary]
	network  *ui.Signal[client.NetworkStatus]
	upstream *ui.Signal[api.UpstreamStatus]
	profiles *ui.Signal[[]config.ClientProfile]
	activePf *ui.Signal[string]

	// Connection, update & install forms
	profName             *ui.Signal[string]
	profURL              *ui.Signal[string]
	profToken            *ui.Signal[string]
	showManualProfile    *ui.Signal[bool]
	connectCode          *ui.Signal[string]
	lanPortStr           *ui.Signal[string]
	installMirrorOrProxy *ui.Signal[string]
	updateRepo           *ui.Signal[string]
	updateChecking       *ui.Signal[bool]
}

// New creates a reactive Siyin-Next Native UI App.
func New(opts Options) *App {
	loadAssets()

	st := config.DefaultClientStore(opts.DefaultToken)
	if opts.StorePath != "" {
		if loaded, err := config.LoadClientStore(opts.StorePath, opts.DefaultToken); err == nil {
			st = loaded
		}
	}
	cur := st.Current()
	if cur.IsLocal {
		synced := false
		if opts.DefaultBaseURL != "" && cur.BaseURL != opts.DefaultBaseURL {
			cur.BaseURL = opts.DefaultBaseURL
			synced = true
		}
		if opts.DefaultToken != "" && cur.Token != opts.DefaultToken {
			cur.Token = opts.DefaultToken
			synced = true
		}
		if synced {
			st.Upsert(cur)
			if opts.StorePath != "" {
				_ = config.SaveClientStore(opts.StorePath, st)
			}
		}
	} else {
		if opts.DefaultBaseURL != "" && cur.BaseURL == "" {
			cur.BaseURL = opts.DefaultBaseURL
		}
		if opts.DefaultToken != "" && cur.Token == "" {
			cur.Token = opts.DefaultToken
		}
	}
	profs := append([]config.ClientProfile(nil), st.Profiles...)

	return &App{
		opts:       opts,
		store:      st,
		cli:        client.New(cur.BaseURL, cur.Token),
		tab:        ui.NewSignal(tabStudio),
		themeMode:  ui.NewSignal(int(ThemeAuto)),
		connected:  ui.NewSignal(false),
		connErr:    ui.NewSignal(""),
		notice:     ui.NewSignal(""),
		baseURLSig: ui.NewSignal(cur.BaseURL),

		text:        ui.NewSignal(""),
		title:       ui.NewSignal(""),
		voice:       ui.NewSignal("si"),
		voices:      ui.NewSignalFunc([]string{"si"}, nil),
		langIdx:     ui.NewSignal(0),
		speed:       ui.NewSignal(0.88),
		srIdx:       ui.NewSignal(0),
		postprocess: ui.NewSignal(true),

		streaming:   ui.NewSignal(false),
		nowTitle:    ui.NewSignal("等待播放"),
		nowSubtitle: ui.NewSignal("输入文字试听，或从作品库选择"),
		volume:      ui.NewSignal(0.9),

		exportFmtIdx: ui.NewSignal(1),
		selectedID:   ui.NewSignal(""),
		selectedText: ui.NewSignal(""),
		waveform:     ui.NewSignalFunc([]float64(nil), nil),

		botChoice:         ui.NewSignal(botAstrBot),
		botScopeIdx:       ui.NewSignal(0),
		botModeIdx:        ui.NewSignal(0),
		botUseCaseIdx:     ui.NewSignal(0),
		botToken:          ui.NewSignal(""),
		botTunnelURL:      ui.NewSignal(""),
		botRevealKey:      ui.NewSignal(false),
		botShowFwCmd:      ui.NewSignal(false),
		botShowTunnelCmd:  ui.NewSignal(false),
		botTestOK:         ui.NewSignal(false),
		botTestMsg:        ui.NewSignal(""),
		showInstallDrawer: ui.NewSignal(false),
		showInstallNet:    ui.NewSignal(false),
		defSpeedStr:       ui.NewSignal("0.88"),
		defStepsStr:       ui.NewSignal("4"),
		defPauseStr:       ui.NewSignal("180"),

		status:   ui.NewSignalFunc(client.WorkbenchStatus{Voice: "si", Speed: 0.88, SampleRate: 24000}, nil),
		tasks:    ui.NewSignalFunc([]api.TaskSummary(nil), nil),
		tokens:   ui.NewSignalFunc([]client.TokenSummary(nil), nil),
		network:  ui.NewSignalFunc(client.NetworkStatus{Port: 9890}, nil),
		upstream: ui.NewSignalFunc(api.UpstreamStatus{Repo: "Arutoria2024/Siyin"}, nil),
		profiles: ui.NewSignalFunc(profs, nil),
		activePf: ui.NewSignal(st.Active),

		profName:             ui.NewSignal(cur.Name),
		profURL:              ui.NewSignal(cur.BaseURL),
		profToken:            ui.NewSignal(cur.Token),
		showManualProfile:    ui.NewSignal(false),
		connectCode:          ui.NewSignal(""),
		lanPortStr:           ui.NewSignal("9890"),
		installMirrorOrProxy: ui.NewSignal(""),
		updateRepo:           ui.NewSignal(""),
		updateChecking:       ui.NewSignal(false),
	}
}

// View mounts the reactive UI tree once. OS dark/light mode is followed automatically.
func (a *App) View() {
	loadAssets()
	ctx := ui.Current()

	// Register Siyin light & dark palettes so MyGo switches seamlessly with OS appearance!
	applyThemeMode(ctx, ThemeMode(a.themeMode.Peek()), a.opts.SetThemeSource)

	ui.Watch(a.themeMode.Get, func(m, _ int) {
		applyThemeMode(ctx, ThemeMode(m), a.opts.SetThemeSource)
	})
	ui.Watch(a.volume.Get, func(v, _ float64) {
		audio.SetVolume(v)
	})
	if repo := strings.TrimSpace(a.status.Peek().AppUpdate.Repo); repo != "" && strings.TrimSpace(a.updateRepo.Peek()) == "" {
		a.updateRepo.Set(repo)
	}
	ui.Watch(func() string { return a.status.Get().AppUpdate.Repo }, func(repo, _ string) {
		if r := strings.TrimSpace(repo); r != "" && strings.TrimSpace(a.updateRepo.Peek()) == "" {
			a.updateRepo.Set(r)
		}
	})

	// Global keyboard shortcut: Ctrl/Cmd + Enter to start streaming listen
	ui.Shortcut(ui.Cmd, ui.KeyEnter, func() {
		if a.tab.Peek() == tabStudio && strings.TrimSpace(a.text.Peek()) != "" {
			a.startStreamListen(ctx)
		}
	})

	if !a.opts.DisablePolling {
		var schedule func()
		var cancelTimer func()
		schedule = func() {
			a.refreshAsync(ctx)
			cancelTimer = ctx.After(2000*time.Millisecond, schedule)
		}
		schedule()
		ui.OnCleanup(func() {
			if cancelTimer != nil {
				cancelTimer()
			}
			a.stopPlayback()
		})
	}

	narrow := ui.NewMemo(func() bool {
		sz := ctx.Size().Get()
		return sz.Width > 0 && sz.Width < 840
	})

	ui.Box().Style(stRoot).Children(func() {
		ui.Show(narrow,
			func() { a.buildMobile(ctx) },
			func() { a.buildDesktop(ctx) },
		)
	})
}

func (a *App) buildDesktop(ctx *ui.Context) {
	tb := ctx.TitleBar()
	ui.Row().Style(stFullWH).Children(func() {
		// Unified full-height sidebar extending into integrated OS titlebar (NetEase/Linear style)
		ui.Column().Style(stSidebar).Children(func() {
			// Draggable top brand row with official Siyin logo.png
			ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
				b := tb.Get()
				h := max(b.Height, float32(48))
				leftPad := max(float32(6), b.Left)
				return s.Of(s.Width(s.Fill), s.Height(h), s.Padding(0, 6, 0, leftPad), s.Gap(10), s.Align(s.Center))
			})).Children(func() {
				if bmpLogo != nil {
					ui.Box().Style(stLogoBox).Children(func() {
						ui.Image(bmpLogo).Fit(ui.Cover).Style(stFullWH)
					})
				}
				ui.Column().Style(s.Gap(1)).Children(func() {
					ui.Text("祀音").Style(s.Of(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text)))
					ui.Text("Siyin-Next").Style(stSmall)
				})
			})

			ui.Box().Style(s.Height(8))

			// Primary vector-icon navigation
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(2))).Children(func() {
				a.navItem(ctx, tabStudio, "语音合成", svgStudio, "")
				a.navItem(ctx, tabLibrary, "作品库", svgLibrary, "tasks")
				a.navItem(ctx, tabBot, "接入 Bot", svgBot, "")
				a.navItem(ctx, tabMonitor, "性能监控", svgMonitor, "")
			})

			ui.Spacer()

			// Clean bottom Settings entry (replaces awkward bottom theme pill)
			ui.Divider()
			ui.Box().Style(s.Of(s.Width(s.Fill), s.Padding(4, 0, 0, 0))).Children(func() {
				a.navItem(ctx, tabSettings, "设置", svgSettings, "")
			})
		})

		// Right workspace: seamless integrated top bar + optional slim install strip + scrollable content + conditional dock
		ui.Column().Style(stGrowFill).Children(func() {
			a.buildTopBar(ctx, tb)
			a.firstRunInstallBanner(ctx)
			ui.Column().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.Padding(20, 24, 16, 24), s.Gap(12), s.MinHeight(0))).Children(func() {
				a.noticeBanner()
				ui.ScrollView().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))).Children(func() {
					a.buildActivePage(ctx, false)
				})
			})
			ui.Show(func() bool {
				t := a.tab.Get()
				return a.streaming.Get() || t == tabStudio || t == tabLibrary
			}, func() {
				a.buildPlayerDock(ctx)
			})
		})
	})
}

func (a *App) buildTopBar(ctx *ui.Context, tb ui.Reader[ui.TitleBar]) {
	ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
		b := tb.Get()
		h := max(b.Height, float32(48))
		rightPad := max(float32(20), b.Right+12)
		return s.Of(stTopBar, s.Height(h), s.Padding(0, rightPad, 0, 24))
	})).Children(func() {
		ui.Text(func() string {
			switch a.tab.Get() {
			case tabStudio:
				return "语音合成"
			case tabLibrary:
				return "作品库"
			case tabBot:
				return "接入 Bot"
			case tabMonitor:
				return "性能监控"
			default:
				return "设置"
			}
		}).Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text)))

		ui.Spacer()

		// Gentle, non-intrusive new-version reminder pill (jumps straight to Settings)
		ui.Show(func() bool {
			upd := a.status.Get().AppUpdate
			return upd.HasUpdate && !upd.Ignored
		}, func() {
			ui.Row().Style(stUpdatePill).Role(ui.RoleButton).Focusable().Label("查看新版本").OnClick(func() {
				a.tab.Set(tabSettings)
			}).Children(func() {
				ui.Icon(svgUpdate).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(s.Palette.Accent)))
				ui.Text(func() string {
					v := strings.TrimSpace(a.status.Get().AppUpdate.LatestVersion)
					if v == "" {
						return "发现新版本"
					}
					return "新版本 " + v
				}).Style(stAccent)
			})
		})

		// Minimal 1-click theme cycle icon button (Auto / Light / Dark)
		ui.Row().Style(stIconBtn).Role(ui.RoleButton).Focusable().Label("切换外观主题").OnClick(func() {
			next := (a.themeMode.Peek() + 1) % 3
			a.themeMode.Set(next)
		}).Children(func() {
			ui.Show(func() bool { return ThemeMode(a.themeMode.Get()) == ThemeAuto }, func() {
				ui.Icon(svgContrastTheme).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(s.Palette.TextMuted)))
			})
			ui.Show(func() bool { return ThemeMode(a.themeMode.Get()) == ThemeLightMode }, func() {
				ui.Icon(svgSun).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(s.Palette.TextMuted)))
			})
			ui.Show(func() bool { return ThemeMode(a.themeMode.Get()) == ThemeDarkMode }, func() {
				ui.Icon(svgMoon).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(s.Palette.TextMuted)))
			})
		})

		// Quiet clickable status pill (clicking opens Settings when runtime missing, Monitor when ready)
		ui.Row().Style(s.Of(
			s.Padding(5, 11), s.Radius(99), s.Gap(8), s.Align(s.Center),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			s.Cursor(s.CursorPointer),
		)).Role(ui.RoleButton).Focusable().Label("引擎状态").OnClick(func() {
			st := a.status.Peek()
			if a.connected.Peek() && st.CanAdmin && !st.RuntimeReady {
				a.showInstallDrawer.Update(func(v bool) bool { return !v })
			} else {
				a.tab.Set(tabMonitor)
			}
		}).Children(func() {
			ui.Box().Style(s.Dynamic(func() s.Attr {
				col := s.Palette.Danger
				if a.connected.Get() {
					st := a.status.Get()
					if st.EngineOK {
						col = s.Palette.Success
					} else if st.Starting || st.RuntimeReady {
						col = s.Palette.Warning
					}
				}
				return s.Of(s.Width(7), s.Height(7), s.Radius(4), s.Background(col))
			}))
			ui.Text(func() string {
				if !a.connected.Get() {
					return "未连接服务端"
				}
				st := a.status.Get()
				if st.EngineOK {
					return "引擎已就绪"
				}
				if st.Starting {
					return "正在加载模型…"
				}
				if st.RuntimeReady {
					return "引擎待启动"
				}
				return "未安装引擎"
			}).Style(stMuted)
		})

		// One-click start engine right from top bar when runtime is installed but stopped
		ui.Show(func() bool {
			st := a.status.Get()
			return a.connected.Get() && st.CanAdmin && st.RuntimeReady && !st.EngineOK && !st.Starting
		}, func() {
			ui.PrimaryButton("启动引擎").OnClick(func() { a.triggerStartEngine(ctx) })
		})
	})
}

func (a *App) buildMobile(ctx *ui.Context) {
	ui.Column().Style(stFullWH).Children(func() {
		ui.Row().Style(stMobHeader).Children(func() {
			if bmpLogo != nil {
				ui.Box().Style(s.Of(s.Width(28), s.Height(28), s.Radius(7), s.Overflow(s.Clip))).Children(func() {
					ui.Image(bmpLogo).Fit(ui.Cover).Style(stFullWH)
				})
			}
			ui.Text("祀音").Style(s.Of(s.FontSize(16), s.FontWeight(s.Bold)))
			ui.Badge(func() string {
				if !a.connected.Get() {
					return "离线"
				}
				if a.status.Get().EngineOK {
					return "就绪"
				}
				return "待机"
			})
			ui.Spacer()
			ui.Button(func() string {
				switch ThemeMode(a.themeMode.Get()) {
				case ThemeAuto:
					return "自动"
				case ThemeLightMode:
					return "浅色"
				default:
					return "深色"
				}
			}).OnClick(func() {
				a.themeMode.Update(func(v int) int { return (v + 1) % 3 })
			})
		})

		ui.Column().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.Padding(12), s.Gap(10), s.MinHeight(0))).Children(func() {
			a.noticeBanner()
			a.firstRunInstallBanner(ctx)
			ui.ScrollView().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))).Children(func() {
				a.buildActivePage(ctx, true)
			})
		})

		ui.Show(a.streaming, func() {
			a.buildPlayerDock(ctx)
		})

		ui.Row().Style(stMobBar).Children(func() {
			a.mobileNavItem(ctx, tabStudio, "合成")
			a.mobileNavItem(ctx, tabLibrary, "作品")
			a.mobileNavItem(ctx, tabBot, "接 Bot")
			a.mobileNavItem(ctx, tabMonitor, "监控")
			a.mobileNavItem(ctx, tabSettings, "设置")
		})
	})
}

func (a *App) navItem(ctx *ui.Context, id tabID, label string, icon *ui.SVG, badge string) {
	ui.Row().Style(s.Dynamic(func() s.Attr {
		if a.tab.Get() == id {
			return stNavActive
		}
		return stNavIdle
	})).Role(ui.RoleButton).Focusable().Label(label).OnClick(func() {
		a.tab.Set(id)
		if !a.opts.DisablePolling {
			a.refreshAsync(ctx)
		}
	}).Children(func() {
		// Slim vertical accent indicator for active route
		ui.Box().Style(s.Dynamic(func() s.Attr {
			if a.tab.Get() == id {
				return s.Of(s.Width(3), s.Height(16), s.Radius(2), s.Background(s.Palette.Accent))
			}
			return s.Of(s.Width(3), s.Height(16), s.Background(s.Transparent))
		}))
		if icon != nil {
			ui.Icon(icon).Style(s.Dynamic(func() s.Attr {
				if a.tab.Get() == id {
					return s.Of(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent))
				}
				return s.Of(s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted))
			}))
		}
		ui.Text(label).Style(s.Dynamic(func() s.Attr {
			if a.tab.Get() == id {
				return s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.Grow(1), s.TextColor(s.Palette.Text))
			}
			return s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.Grow(1), s.TextColor(s.Palette.TextMuted))
		}))
		if badge == "tasks" {
			ui.Show(func() bool { return len(a.tasks.Get()) > 0 }, func() {
				ui.Text(func() string { return strconv.Itoa(len(a.tasks.Get())) }).Style(stSmall)
			})
		}
	})
}

func (a *App) mobileNavItem(ctx *ui.Context, id tabID, label string) {
	ui.Row().Style(s.Dynamic(func() s.Attr {
		base := s.Of(s.Grow(1), s.Padding(8, 6), s.Radius(10), s.Justify(s.Center), s.Align(s.Center), s.Cursor(s.CursorPointer))
		if a.tab.Get() == id {
			return s.Of(base, s.Background(s.Palette.Accent))
		}
		return s.Of(base, s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	})).Role(ui.RoleButton).Focusable().Label(label).OnClick(func() {
		a.tab.Set(id)
		if !a.opts.DisablePolling {
			a.refreshAsync(ctx)
		}
	}).Children(func() {
		ui.Text(label).Style(s.Dynamic(func() s.Attr {
			if a.tab.Get() == id {
				return s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(s.Palette.AccentText))
			}
			return s.Of(s.FontSize(13), s.TextColor(s.Palette.Text))
		}))
	})
}

func (a *App) noticeBanner() {
	ui.Show(func() bool { return a.notice.Get() != "" }, func() {
		ui.Row().Style(stNoticePill).Children(func() {
			ui.Text(a.notice).Style(s.Of(s.Grow(1), s.FontSize(12), s.TextColor(s.Palette.Text)))
			ui.Button("关闭").OnClick(func() { a.notice.Set("") })
		})
	})
}

// firstRunInstallBanner renders a slim (~40px) non-intrusive top strip on Studio/Monitor
// (never blocking Bot/Library unless user explicitly clicks the top-right status pill),
// with mirror/proxy folded cleanly inside an expandable network option row.
func (a *App) firstRunInstallBanner(ctx *ui.Context) {
	showStrip := func() bool {
		if !a.connected.Get() {
			return false
		}
		st := a.status.Get()
		if !st.CanAdmin || (st.RuntimeReady && !st.Install.Active) {
			return false
		}
		if st.Install.Active || a.showInstallDrawer.Get() {
			return true
		}
		t := a.tab.Get()
		return t == tabStudio || t == tabMonitor
	}
	ui.Show(showStrip, func() {
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			ui.Row().Style(stInstallStrip).Children(func() {
				ui.Box().Style(s.Of(s.Width(6), s.Height(6), s.Radius(3), s.Background(s.Palette.Warning)))
				ui.Text(func() string {
					ins := a.status.Get().Install
					if ins.Message != "" {
						return ins.Message
					}
					return "尚未安装本地「祀」推理引擎与音色模型（约 2.8 GB）"
				}).Style(s.Of(stMuted, s.Grow(1)))

				ui.Show(func() bool { return a.status.Get().Install.Active },
					func() {
						ui.Button("取消下载").OnClick(func() {
							go func() {
								_ = a.getClient().CancelRuntimeInstall(context.Background())
								a.refreshAsync(ctx)
							}()
						})
					},
					func() {
						ui.Row().Style(stRowGap).Children(func() {
							ui.Button(func() string {
								if a.showInstallNet.Get() {
									return "收起网络选项"
								}
								return "镜像 / 代理"
							}).OnClick(func() {
								a.showInstallNet.Update(func(v bool) bool { return !v })
							})
							ui.Button("选择已有目录").OnClick(func() { a.pickAndAttachRuntimeDir(ctx) })
							ui.PrimaryButton("一键下载引擎与模型").OnClick(func() {
								opts := parseInstallMirrorOrProxy(a.installMirrorOrProxy.Peek())
								a.notice.Set("正在从上游 Release 下载便携运行时包（支持断点续传）…")
								go func() {
									_, err := a.getClient().StartRuntimeInstallWithOptions(context.Background(), opts)
									if err != nil {
										ctx.Post(func() { a.notice.Set("无法启动下载：" + err.Error()) })
									}
									a.refreshAsync(ctx)
								}()
							})
						})
					},
				)
			})

			ui.Show(func() bool { return !a.status.Get().Install.Active && a.showInstallNet.Get() }, func() {
				ui.Row().Style(stInstallDrawer).Children(func() {
					ui.Text("高级网络选项：").Style(stSmall)
					ui.TextInput(a.installMirrorOrProxy).Placeholder("可选 GitHub 镜像前缀或代理，如 https://ghfast.top/ 或 http://127.0.0.1:7890").Style(stGrow)
				})
			})

			ui.Show(func() bool { return a.status.Get().Install.Active }, func() {
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Padding(0, 24, 8, 24), s.Background(s.Palette.Surface), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border))).Children(func() {
					ui.Meter(func() float64 {
						return a.status.Get().Install.Percent / 100.0
					}, 0, 1, nil).Style(stFullW)
				})
			})
		})
	})
}

func (a *App) buildActivePage(ctx *ui.Context, narrow bool) {
	ui.Show(func() bool { return a.tab.Get() == tabStudio }, func() { a.buildStudio(ctx, narrow) })
	ui.Show(func() bool { return a.tab.Get() == tabLibrary }, func() { a.buildLibrary(ctx) })
	ui.Show(func() bool { return a.tab.Get() == tabBot }, func() { a.buildBotWizard(ctx, narrow) })
	ui.Show(func() bool { return a.tab.Get() == tabMonitor }, func() { a.buildMonitor(ctx) })
	ui.Show(func() bool { return a.tab.Get() == tabSettings }, func() { a.buildSettings(ctx) })
}

// buildStudio delivers a focused, unhurried studio layout:
// Left: spacious writing canvas (no competing top hero banner).
// Right: ONE unified focal panel with「祀」visual art fading seamlessly into synthesis controls.
func (a *App) buildStudio(ctx *ui.Context, narrow bool) {
	emptyText := func() bool { return strings.TrimSpace(a.text.Get()) == "" }

	if narrow {
		ui.Column().Style(stColGap).Children(func() {
			a.buildStudioWriterCard(ctx, emptyText)
			a.buildStudioSideCards(ctx)
		})
		return
	}
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(20), s.Align(s.Start))).Children(func() {
		ui.Column().Style(stGrowZero).Children(func() {
			a.buildStudioWriterCard(ctx, emptyText)
		})
		ui.Column().Style(s.Of(s.Width(308), s.Gap(16))).Children(func() {
			a.buildStudioSideCards(ctx)
		})
	})
}

func (a *App) buildStudioWriterCard(ctx *ui.Context, emptyText func() bool) {
	ui.Column().Style(stPanel).Children(func() {
		ui.Row().Style(stRowC).Children(func() {
			ui.Text("合成文本").Style(stH2)
			ui.Spacer()
			ui.Button("导入 TXT").OnClick(func() { a.importTextFile(ctx) })
			ui.Button("清空").Disabled(emptyText).OnClick(func() {
				a.text.Set("")
				a.title.Set("")
			})
		})

		ui.TextInput(a.title).Placeholder("作品标题（可选，留空自动按首句命名）").Style(stFullW)
		ui.TextArea(a.text).Placeholder("在这里输入或粘贴需要合成的文字… 支持中文、英文及中英混合，长文将自动分段流式合成。").Style(s.Of(s.Width(s.Fill), s.Height(336)))

		// Quiet sample phrases inline
		ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center), s.Wrap(true))).Children(func() {
			ui.Text("示例：").Style(stSmall)
			for _, sample := range []struct{ label, txt string }{
				{"中文问候", "你好，我是祀，欢迎来到本地语音工作台。"},
				{"中英混合", "Hello，今天的工作台状态很稳定，随时可以开始合成。"},
			} {
				sp := sample
				ui.Button(sp.label).OnClick(func() {
					a.text.Set(sp.txt)
				})
			}
		})

		ui.Divider()

		ui.Row().Style(stRowC).Children(func() {
			ui.Text(func() string {
				n := len([]rune(strings.TrimSpace(a.text.Get())))
				est := float64(n) / 4.5
				return fmt.Sprintf("%d 字 · 预计 %.1f 秒 · Ctrl+Enter 试听", n, est)
			}).Style(s.Of(stSmall, s.Grow(1)))

			ui.Show(a.streaming,
				func() {
					ui.Button("停止播放").OnClick(func() { a.stopPlayback() })
				},
				func() {
					ui.Button("实时试听").Disabled(emptyText).OnClick(func() {
						a.startStreamListen(ctx)
					})
				},
			)
			ui.PrimaryButton("开始合成").Disabled(emptyText).OnClick(func() {
				a.submitTask(ctx)
			})
		})
	})
}

func (a *App) buildStudioSideCards(ctx *ui.Context) {
	// Single unified inspector panel: one visual moment of「祀」blending seamlessly into parameters
	ui.Column().Style(stPanelFlush).Children(func() {
		// Top focal artwork with smooth vertical fade into Surface (zero hard seam!)
		ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(136), s.Position(s.Relative), s.Overflow(s.Clip))).Children(func() {
			if bmpBanner != nil {
				ui.Image(bmpBanner).Fit(ui.Cover).ObjectPosition(0.56, 0.30).Style(s.Of(
					s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
				))
			}
			fade := ui.Box().Style(s.Of(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0)))
			fade.Draw(func(p *ui.Painter, r ui.Rect) {
				const steps = 40
				sliceH := r.H / steps
				base := ctx.Theme().Surface
				for i := 0; i < steps; i++ {
					t := float32(i) / float32(steps-1)
					// Keep upper artwork vivid, then smooth S-curve fade to solid Surface behind avatar/title
					var alpha float32
					if t > 0.22 {
						u := min(float32(1.0), (t-0.22)/0.68)
						alpha = u * u * (3 - 2*u)
					}
					c := s.RGBA(base.R, base.G, base.B, alpha)
					y := r.Y + float32(i)*sliceH
					p.Line(r.X, y+sliceH/2, r.X+r.W, y+sliceH/2, sliceH+1, c)
				}
			})
			ui.Row().Style(s.Of(
				s.Position(s.Absolute), s.Left(16), s.Right(16), s.Bottom(12),
				s.Gap(10), s.Align(s.Center),
			)).Children(func() {
				if bmpCharacter != nil {
					ui.Box().Style(s.Of(s.Width(40), s.Height(40), s.Radius(20), s.Overflow(s.Clip), s.BorderWidth(1.5), s.BorderColor(s.Palette.Surface))).Children(func() {
						ui.Image(bmpCharacter).Fit(ui.Cover).ObjectPosition(0.5, 0.38).Style(stFullWH)
					})
				}
				ui.Column().Style(s.Of(s.Grow(1), s.Gap(2))).Children(func() {
					ui.Text(func() string { return "祀 · " + a.voice.Get() }).Style(s.Of(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text)))
					ui.Text("GPT-SoVITS v5turbo · 默认 0.88x").Style(stSmall)
				})
			})
		})

		// Synthesis controls (cleanly stacked inside the same surface, zero nested boxes)
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 16, 18, 16), s.Gap(12))).Children(func() {
			ui.Show(func() bool { return len(a.voices.Get()) > 1 }, func() {
				ui.Column().Style(s.Gap(6)).Children(func() {
					ui.Text("音色切换").Style(stSmall)
					ui.Row().Style(s.Of(s.Gap(6), s.Wrap(true))).Children(func() {
						ui.For(a.voices, func(v string) string { return v }, func(v string) {
							ui.Button(v).Style(s.Dynamic(func() s.Attr {
								if a.voice.Get() == v {
									return s.Of(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
								}
								return s.Of()
							})).OnClick(func() { a.voice.Set(v) })
						})
					})
				})
				ui.Divider()
			})

			ui.Column().Style(s.Gap(6)).Children(func() {
				ui.Row().Style(stRowC).Children(func() {
					ui.Text("语速").Style(stBold13)
					ui.Spacer()
					ui.Text(func() string { return fmt.Sprintf("%.2fx", a.speed.Get()) }).Style(stAccent)
					ui.Button("推荐").OnClick(func() { a.speed.Set(0.88) })
				})
				ui.StepSlider(a.speed, 0.60, 1.20, 0.02).Style(stFullW)
			})

			ui.Column().Style(s.Gap(6)).Children(func() {
				ui.Text("正文语言").Style(stBold13)
				equalSegmented(a.langIdx, langLabels...)
			})

			ui.Column().Style(s.Gap(6)).Children(func() {
				ui.Text("采样率").Style(stBold13)
				equalSegmented(a.srIdx, "24 kHz", "48 kHz")
			})

			ui.Divider()
			ui.Checkbox(a.postprocess, "呼吸音抑制与 EQ 后处理")
		})
	})
}

// buildPlayerDock renders the persistent bottom audio bar (matching original Siyin's calm dock).
func (a *App) buildPlayerDock(ctx *ui.Context) {
	ui.Row().Style(stPlayerDock).Children(func() {
		ui.Show(a.streaming,
			func() {
				ui.PrimaryButton("■ 停止").OnClick(func() { a.stopPlayback() })
			},
			func() {
				ui.Button("▶ 试听").Disabled(func() bool { return strings.TrimSpace(a.text.Get()) == "" }).OnClick(func() {
					a.startStreamListen(ctx)
				})
			},
		)

		ui.Column().Style(s.Of(s.Width(244), s.Gap(3), s.Justify(s.Center))).Children(func() {
			ui.Text(a.nowTitle).Style(stBold13)
			ui.Text(a.nowSubtitle).Style(stSmall)
		})

		// Inline delicate waveform bars in player dock
		dockWave := ui.Box().Style(s.Of(s.Grow(1), s.Height(32), s.Radius(8), s.Background(s.Palette.Background), s.Padding(4)))
		dockWave.Draw(func(p *ui.Painter, r ui.Rect) {
			peaks := a.waveform.Peek()
			if len(peaks) == 0 {
				p.Line(r.X+8, r.Y+r.H/2, r.X+r.W-8, r.Y+r.H/2, 1.5, s.Palette.Border)
				return
			}
			const bars = 64
			step := (r.W - 12) / float32(bars)
			barW := min(float32(3.0), max(float32(1.5), step*0.48))
			midY := r.Y + r.H/2
			for i := 0; i < bars; i++ {
				srcIdx := i * len(peaks) / bars
				pk := peaks[srcIdx]
				h := max(float32(3), float32(pk)*(r.H-8))
				x := r.X + 6 + float32(i)*step + step/2
				p.Line(x, midY-h/2, x, midY+h/2, barW, s.Palette.Accent)
			}
		})
		ui.Effect(func() {
			_ = a.waveform.Get()
			dockWave.Repaint()
		})

		ui.Text("音量").Style(stSmall)
		ui.StepSlider(a.volume, 0, 1, 0.05).Style(s.Width(96))
	})
}

func (a *App) buildLibrary(ctx *ui.Context) {
	ui.Column().Style(stColGap).Children(func() {
		ui.Row().Style(stRow12).Children(func() {
			ui.Row().Style(stRowC).Children(func() {
				ui.Text("导出格式").Style(stMuted)
				ui.Box().Style(s.Width(360)).Children(func() {
					equalSegmented(a.exportFmtIdx, exportLabels...)
				})
			})
			ui.Spacer()
			ui.Button("导入音频").OnClick(func() { a.importAudioFile(ctx) })
			ui.Button(func() string {
				if a.status.Get().Paused {
					return "恢复队列"
				}
				return "暂停队列"
			}).OnClick(func() {
				go func() {
					p, err := a.getClient().TogglePause(context.Background())
					ctx.Post(func() {
						if err != nil {
							a.notice.Set("操作失败：" + err.Error())
						} else if p {
							a.notice.Set("队列已暂停")
						} else {
							a.notice.Set("队列已恢复")
						}
					})
					a.refreshAsync(ctx)
				}()
			})
			ui.Button("刷新").OnClick(func() { a.refreshAsync(ctx) })
		})

		ui.Show(func() bool { return a.status.Get().Hot }, func() {
			ui.Row().Style(stNoticePill).Children(func() {
				ui.Text("GPU 温度 ≥ 80°C，队列已自动温控暂停，降至 75°C 后自动恢复。").Style(stWarn)
			})
		})

		ui.Show(func() bool { return a.selectedID.Get() != "" }, func() {
			ui.Column().Style(stPanel).Children(func() {
				ui.Row().Style(stRowC).Children(func() {
					ui.Text("波形与正文预览").Style(stH2)
					ui.Spacer()
					ui.Button("收起").OnClick(func() { a.selectedID.Set("") })
				})
				wfBox := ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(72), s.Radius(8), s.Background(s.Palette.Background), s.Padding(6)))
				wfBox.Draw(func(p *ui.Painter, r ui.Rect) {
					peaks := a.waveform.Peek()
					if len(peaks) == 0 {
						return
					}
					step := r.W / float32(len(peaks))
					barW := max(1.5, step*0.62)
					midY := r.Y + r.H/2
					for i, pk := range peaks {
						h := max(2, float32(pk)*(r.H-8))
						x := r.X + float32(i)*step + barW/2
						p.Line(x, midY-h/2, x, midY+h/2, barW, s.Palette.Accent)
					}
				})
				ui.Effect(func() {
					_ = a.waveform.Get()
					wfBox.Repaint()
				})
				ui.Show(func() bool { return a.selectedText.Get() != "" }, func() {
					ui.Text(a.selectedText).Style(stMuted)
				})
			})
		})

		ui.Show(func() bool { return len(a.tasks.Get()) == 0 },
			func() {
				ui.Column().Style(s.Of(stPanel, s.Align(s.Center), s.Padding(44), s.Gap(8))).Children(func() {
					ui.Text("作品库还是空的").Style(stH1)
					ui.Text("在「语音合成」输入文字点击「开始合成」，或点右上角「导入音频」。").Style(stMuted)
				})
			},
			func() {
				// Single clean surface container with hairline-separated rows (zero stacked thick cards)
				ui.Column().Style(stPanelFlush).Children(func() {
					ui.For(a.tasks, func(t api.TaskSummary) string { return t.ID }, func(task api.TaskSummary) {
						a.taskRow(ctx, task)
					})
				})
			},
		)
	})
}

func (a *App) taskRow(ctx *ui.Context, task api.TaskSummary) {
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(14, 18), s.Gap(6),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border),
	)).Children(func() {
		ui.Row().Style(stRow12).Children(func() {
			ui.Column().Style(s.Of(s.Grow(1), s.Gap(3))).Children(func() {
				ui.Row().Style(stRowC).Children(func() {
					ui.Text(task.Title).Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text)))
					ui.Text(stateLabel(task.State)).Style(stSmall)
				})
				voiceLabel := "祀 · " + task.Voice
				if task.SourceType == "import" {
					voiceLabel = "导入音频"
				}
				ui.Text(fmt.Sprintf("%s · %s · %.2fx · %d Hz · %d/%d 段 · %.1fs",
					voiceLabel, task.TextLang, task.Speed, task.SampleRate, task.Done, task.Total, task.Duration)).Style(stSmall)
			})
			ui.Row().Style(stRowGap).Children(func() {
				if task.State == "completed" {
					ui.PrimaryButton("播放").OnClick(func() { a.playTaskAudio(ctx, task) })
					ui.Button("波形").OnClick(func() { a.inspectTask(ctx, task.ID) })
					ui.Button(func() string {
						return "导出 " + exportLabels[a.exportFmtIdx.Get()]
					}).OnClick(func() {
						a.exportTask(ctx, task, exportFormats[a.exportFmtIdx.Peek()])
					})
				}
				if task.State == "running" || task.State == "queued" {
					ui.Button("取消").OnClick(func() {
						go func(id string) {
							_ = a.getClient().CancelTask(context.Background(), id)
							a.refreshAsync(ctx)
						}(task.ID)
					})
				}
				if task.State == "failed" || task.State == "interrupted" || task.State == "cancelled" {
					ui.Button("续合").OnClick(func() {
						go func(id string) {
							_ = a.getClient().RetryTask(context.Background(), id)
							a.refreshAsync(ctx)
						}(task.ID)
					})
				}
				if task.State != "running" && task.State != "stopping" {
					ui.Button("删除").OnClick(func() {
						go func(id string) {
							_ = a.getClient().DeleteTask(context.Background(), id)
							a.refreshAsync(ctx)
						}(task.ID)
					})
				}
			})
		})
		if task.Error != "" {
			ui.Text("错误：" + task.Error).Style(stDanger)
		}
	})
}

func (a *App) buildMonitor(ctx *ui.Context) {
	ui.Column().Style(stColGap).Children(func() {
		ui.Row().Style(stRow12).Children(func() {
			ui.Text(func() string {
				if g := a.status.Get().GPU; g != nil {
					return g.Name
				}
				return "本机引擎与硬件遥测"
			}).Style(s.Of(stH2, s.Grow(1)))
			ui.Show(func() bool { return a.status.Get().CanAdmin }, func() {
				ui.Row().Style(stRowGap).Children(func() {
					ui.PrimaryButton("启动引擎").Disabled(func() bool {
						st := a.status.Get()
						return st.EngineOK || st.Starting
					}).OnClick(func() { a.triggerStartEngine(ctx) })
					ui.Button("停止引擎").OnClick(func() {
						go func() {
							err := a.getClient().StopService(context.Background())
							ctx.Post(func() {
								if err != nil {
									a.notice.Set("停止失败：" + err.Error())
								} else {
									a.notice.Set("已停止本机托管推理进程")
								}
							})
							a.refreshAsync(ctx)
						}()
					})
				})
			})
		})

		// 3 crisp equal stat tiles (unslop stat-card rhythm above one wide chart)
		ui.Show(func() bool { return a.status.Get().GPU != nil },
			func() {
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
					ui.Column().Style(stStatTile).Children(func() {
						ui.Text("GPU 温度").Style(stSmall)
						ui.Text(func() string {
							if g := a.status.Get().GPU; g != nil {
								return fmt.Sprintf("%d°C", g.TempC)
							}
							return "—"
						}).Style(stStatNum)
						ui.Text("温控阈值 80°C").Style(stSmall)
					})
					ui.Column().Style(stStatTile).Children(func() {
						ui.Text("显存占用").Style(stSmall)
						ui.Text(func() string {
							if g := a.status.Get().GPU; g != nil {
								return fmt.Sprintf("%.1f / %.1f GB", float64(g.VRAMUsedMB)/1024.0, float64(g.VRAMTotalMB)/1024.0)
							}
							return "—"
						}).Style(stStatNum)
						ui.Meter(func() float64 {
							g := a.status.Get().GPU
							if g == nil || g.VRAMTotalMB == 0 {
								return 0
							}
							return float64(g.VRAMUsedMB) / float64(g.VRAMTotalMB)
						}, 0, 1, nil).Style(stFullW)
					})
					ui.Column().Style(stStatTile).Children(func() {
						ui.Text("GPU 计算负载").Style(stSmall)
						ui.Text(func() string {
							if g := a.status.Get().GPU; g != nil {
								return fmt.Sprintf("%d%%", g.UtilPct)
							}
							return "—"
						}).Style(stStatNum)
						ui.Meter(func() float64 {
							g := a.status.Get().GPU
							if g == nil {
								return 0
							}
							return float64(g.UtilPct) / 100.0
						}, 0, 1, nil).Style(stFullW)
					})
				})
			},
			func() {
				ui.Box().Style(stPanel).Children(func() {
					ui.Text("当前主机未上报 NVIDIA GPU 遥测（macOS Metal / AMD / Intel / 远程模式正常合成不受影响）。").Style(stMuted)
				})
			},
		)

		ui.Column().Style(stPanel).Children(func() {
			ui.Text("最近 15 分钟 GPU 负载曲线 (%)").Style(stH2)
			yAxis := chart.NewLinear(0, 100)
			xAxis := chart.NewLinear(-15, 0)
			yTicks := yAxis.Ticks(5)
			chart.Plot(chart.Axes{Left: yTicks, Bottom: xAxis.Ticks(4), Gap: 8}, func(area ui.Element) {
				area.Label("15 minute GPU utilization chart")
				area.Draw(func(p *ui.Painter, r ui.Rect) {
					for _, tk := range yTicks {
						p.Line(r.X, chart.Y(r, tk.At), r.X+r.W, chart.Y(r, tk.At), 1, s.Palette.Border)
					}
					hist := a.status.Peek().History
					var pts [][2]float32
					n := len(hist)
					for i, pt := range hist {
						if pt.GPU != nil {
							fx := float32(i) / float32(max(n-1, 1))
							fy := float32(*pt.GPU) / 100.0
							pts = append(pts, [2]float32{chart.X(r, fx), chart.Y(r, fy)})
						}
					}
					if len(pts) >= 2 {
						p.Clip(r, 0, func() {
							p.StrokePolyline(pts, 2, s.Palette.Accent)
						})
					}
				})
				ui.Effect(func() {
					_ = a.status.Get()
					area.Repaint()
				})
			}).Style(s.Of(s.Width(s.Fill), s.Height(180)))
		})

		// Quiet footer link pointing to Settings for upstream/model management
		ui.Show(func() bool { return a.status.Get().CanAdmin }, func() {
			ui.Row().Style(s.Of(stPanel, s.Align(s.Center))).Children(func() {
				ui.Text("引擎安装、镜像代理与上游 Arutoria2024/Siyin 同步已统一收拢至「设置」。").Style(s.Of(stSmall, s.Grow(1)))
				ui.Button("前往设置").OnClick(func() { a.tab.Set(tabSettings) })
			})
		})
	})
}

func (a *App) triggerStartEngine(ctx *ui.Context) {
	go func() {
		err := a.getClient().StartService(context.Background())
		ctx.Post(func() {
			if err != nil {
				a.notice.Set("启动引擎失败：" + err.Error())
			} else {
				a.notice.Set("正在后台启动 text_sidecar 与 gsv_server，首次加载约 1 分钟…")
			}
		})
		a.refreshAsync(ctx)
	}()
}

func (a *App) pickAndAttachRuntimeDir(ctx *ui.Context) {
	go func() {
		dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:     "选择原版祀音根目录（或其 app 子目录）",
			Directory: true,
		})
		if err != nil || len(dirs) == 0 {
			return
		}
		err = a.getClient().AttachRuntimeDir(context.Background(), dirs[0])
		ctx.Post(func() {
			if err != nil {
				a.notice.Set("挂载目录失败：" + err.Error())
			} else {
				a.notice.Set("已成功挂载已有祀音目录！点击顶部「启动语音引擎」即可开始合成。")
			}
		})
		a.refreshAsync(ctx)
	}()
}

func (a *App) applyProfile(ctx *ui.Context, p config.ClientProfile) {
	if p.Name == "" {
		p.Name = "remote"
	}
	a.store.Upsert(p)
	a.store.Active = p.Name
	if a.opts.StorePath != "" {
		_ = config.SaveClientStore(a.opts.StorePath, a.store)
	}
	a.profiles.Set(append([]config.ClientProfile(nil), a.store.Profiles...))
	a.switchProfile(ctx, p)
	a.notice.Set("已切换至服务端：" + p.BaseURL)
}

func (a *App) getClient() *client.Client {
	a.cliMu.RLock()
	defer a.cliMu.RUnlock()
	return a.cli
}

func (a *App) switchProfile(ctx *ui.Context, p config.ClientProfile) {
	a.cliMu.Lock()
	a.cli = client.New(p.BaseURL, p.Token)
	a.cliMu.Unlock()
	a.activePf.Set(p.Name)
	a.baseURLSig.Set(p.BaseURL)
	a.profName.Set(p.Name)
	a.profURL.Set(p.BaseURL)
	a.profToken.Set(p.Token)
	if !a.opts.DisablePolling {
		a.refreshAsync(ctx)
	}
}

func (a *App) refreshAsync(ctx *ui.Context) {
	a.audioMu.Lock()
	if a.polling {
		a.audioMu.Unlock()
		return
	}
	a.polling = true
	a.audioMu.Unlock()

	cli := a.getClient()
	go func() {
		defer func() {
			a.audioMu.Lock()
			a.polling = false
			a.audioMu.Unlock()
		}()
		rctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()

		st, err := cli.Status(rctx)
		if err != nil {
			ctx.Post(func() {
				a.connected.Set(false)
				a.connErr.Set(err.Error())
			})
			return
		}
		tasks, _ := cli.ListTasks(rctx, 100)
		var voices []string
		if vm, verr := cli.Voices(rctx); verr == nil {
			if arr, ok := vm["voices"].([]any); ok {
				for _, item := range arr {
					if m, ok := item.(map[string]any); ok {
						if name, ok := m["name"].(string); ok && name != "" {
							voices = append(voices, name)
						}
					}
				}
			}
		}
		var toks []client.TokenSummary
		var netSt client.NetworkStatus
		if st.CanAdmin {
			toks, _ = cli.ListTokens(rctx)
			netSt, _ = cli.GetNetwork(rctx)
		}
		ctx.Post(func() {
			a.connected.Set(true)
			a.connErr.Set("")
			a.status.Set(st)
			a.tasks.Set(tasks)
			if len(voices) > 0 {
				a.voices.Set(voices)
			}
			if st.CanAdmin {
				a.tokens.Set(toks)
				a.network.Set(netSt)
			}
		})
	}()
}

func (a *App) importTextFile(ctx *ui.Context) {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:   "选择要合成的文本文件",
			Filters: []mygo.FileFilter{{Name: "文本文件", Extensions: []string{"txt", "md"}}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		raw, err := os.ReadFile(paths[0])
		if err != nil {
			ctx.Post(func() { a.notice.Set("读取文本失败：" + err.Error()) })
			return
		}
		base := strings.TrimSuffix(filepath.Base(paths[0]), filepath.Ext(paths[0]))
		ctx.Post(func() {
			a.title.Set(base)
			a.text.Set(strings.TrimSpace(string(raw)))
			a.notice.Set("已导入文稿：" + filepath.Base(paths[0]))
		})
	}()
}

func (a *App) importAudioFile(ctx *ui.Context) {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:   "选择要导入的本地音频",
			Filters: []mygo.FileFilter{{Name: "音频文件", Extensions: []string{"wav", "mp3", "flac", "m4a", "ogg", "opus"}}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		raw, err := os.ReadFile(paths[0])
		if err != nil {
			ctx.Post(func() { a.notice.Set("读取音频失败：" + err.Error()) })
			return
		}
		ctx.Post(func() { a.notice.Set("正在导入并标准化音频…") })
		task, err := a.getClient().ImportAudio(context.Background(), filepath.Base(paths[0]), raw)
		ctx.Post(func() {
			if err != nil {
				a.notice.Set("导入失败：" + err.Error())
			} else {
				a.notice.Set("已导入作品：" + task.Title)
			}
		})
		a.refreshAsync(ctx)
	}()
}

func (a *App) inspectTask(ctx *ui.Context, id string) {
	a.selectedID.Set(id)
	a.selectedText.Set("正在加载波形与正文…")
	cli := a.getClient()
	go func() {
		peaks, _ := cli.Waveform(context.Background(), id)
		detail, _ := cli.GetTask(context.Background(), id)
		ctx.Post(func() {
			a.waveform.Set(peaks)
			if detail.Text != "" {
				r := []rune(detail.Text)
				if len(r) > 400 {
					a.selectedText.Set(string(r[:400]) + "…")
				} else {
					a.selectedText.Set(detail.Text)
				}
			} else {
				a.selectedText.Set("（导入的本地音频，无合成正文）")
			}
		})
	}()
}

func (a *App) stopPlayback() {
	a.audioMu.Lock()
	cancel := a.streamStop
	p := a.player
	a.streamStop = nil
	a.player = nil
	a.audioMu.Unlock()
	if cancel != nil {
		cancel()
	}
	if p != nil {
		p.Close()
	}
	a.streaming.Set(false)
}

func (a *App) startStreamListen(ctx *ui.Context) {
	a.stopPlayback()
	sr := 24000
	if a.srIdx.Peek() == 1 {
		sr = 48000
	}
	lang := langOptions[a.langIdx.Peek()]
	text := strings.TrimSpace(a.text.Peek())
	speed := a.speed.Peek()
	voice := a.voice.Peek()

	rctx, cancel := context.WithCancel(context.Background())
	dec := client.NewLivePCMDecoder(sr)
	p := audio.NewPlayer(dec)

	a.audioMu.Lock()
	a.streamStop = cancel
	a.player = p
	a.audioMu.Unlock()
	a.streaming.Set(true)
	a.nowTitle.Set("实时流式试听 · 祀")
	a.nowSubtitle.Set("正在连接语音引擎…")

	cli := a.getClient()
	go func() {
		started := false
		t0 := time.Now()
		err := cli.StreamPCM(rctx, text, voice, lang, speed, sr, func(chunk []byte) error {
			dec.PushPCM(chunk)
			if !started {
				started = true
				p.Play()
				ms := time.Since(t0).Milliseconds()
				ctx.Post(func() {
					a.nowSubtitle.Set(fmt.Sprintf("正在实时播放（首包 %dms）", ms))
				})
			}
			return nil
		})
		dec.Finish()
		if err != nil && rctx.Err() == nil {
			ctx.Post(func() {
				a.notice.Set("流式合成失败：" + err.Error())
				a.nowSubtitle.Set("合成失败，请检查引擎状态")
			})
		}
		p.OnEnd(func() {
			ctx.Post(func() {
				a.streaming.Set(false)
				a.nowSubtitle.Set("试听结束")
			})
		})
		if !started {
			ctx.Post(func() { a.stopPlayback() })
		}
	}()
}

func (a *App) submitTask(ctx *ui.Context) {
	sr := 24000
	if a.srIdx.Peek() == 1 {
		sr = 48000
	}
	pp := a.postprocess.Peek()
	req := api.SubmitRequest{
		Text:        strings.TrimSpace(a.text.Peek()),
		Title:       strings.TrimSpace(a.title.Peek()),
		Voice:       a.voice.Peek(),
		Speed:       a.speed.Peek(),
		SampleRate:  sr,
		TextLang:    langOptions[a.langIdx.Peek()],
		Postprocess: &pp,
	}
	cli := a.getClient()
	go func() {
		task, err := cli.SubmitTask(context.Background(), req)
		ctx.Post(func() {
			if err != nil {
				a.notice.Set("提交失败：" + err.Error())
			} else {
				a.notice.Set(fmt.Sprintf("已加入合成队列：「%s」（%d 段）", task.Title, task.Total))
			}
		})
		a.refreshAsync(ctx)
	}()
}

func (a *App) playTaskAudio(ctx *ui.Context, task api.TaskSummary) {
	a.stopPlayback()
	a.nowTitle.Set(task.Title)
	a.nowSubtitle.Set("正在加载作品音频…")
	cli := a.getClient()
	go func() {
		peaks, _ := cli.Waveform(context.Background(), task.ID)
		data, err := cli.DownloadTaskAudio(context.Background(), task.ID, "master.wav")
		if err != nil {
			ctx.Post(func() {
				a.notice.Set("读取音频失败：" + err.Error())
				a.nowSubtitle.Set("读取失败")
			})
			return
		}
		p, err := audio.OpenStream(bytes.NewReader(data))
		if err != nil {
			ctx.Post(func() { a.notice.Set("解码音频失败：" + err.Error()) })
			return
		}
		a.audioMu.Lock()
		a.player = p
		a.audioMu.Unlock()
		p.OnEnd(func() {
			ctx.Post(func() {
				a.streaming.Set(false)
				a.nowSubtitle.Set(fmt.Sprintf("播放完毕 · %.1fs", task.Duration))
			})
		})
		p.Play()
		ctx.Post(func() {
			a.waveform.Set(peaks)
			a.streaming.Set(true)
			a.nowSubtitle.Set(fmt.Sprintf("正在播放 · %.1fs", task.Duration))
		})
	}()
}

func (a *App) exportTask(ctx *ui.Context, task api.TaskSummary, format string) {
	cli := a.getClient()
	saveFn := a.saveDialog
	if saveFn == nil {
		saveFn = mygo.Dialog.Save
	}
	a.notice.Set("正在生成并下载 " + strings.ToUpper(format) + " 导出文件…")
	go func() {
		file, err := cli.ExportTask(context.Background(), task.ID, format)
		if err != nil {
			ctx.Post(func() { a.notice.Set("导出失败：" + err.Error()) })
			return
		}
		data, err := cli.DownloadTaskAudio(context.Background(), task.ID, file)
		if err != nil {
			ctx.Post(func() { a.notice.Set("下载导出文件失败：" + err.Error()) })
			return
		}
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(file)), ".")
		if ext == "" {
			ext = strings.ToLower(strings.TrimSpace(format))
		}
		if ext == "" {
			ext = "wav"
		}
		base := sanitizeExportFilename(task.Title)
		if base == "" {
			base = sanitizeExportFilename(task.ID)
		}
		if base == "" {
			base = "siyin-export"
		}
		savePath, err := saveFn(mygo.SaveDialogOptions{
			Title:       "保存导出音频",
			DefaultPath: base + "." + ext,
			Filters: []mygo.FileFilter{
				{Name: strings.ToUpper(ext) + " 音频文件", Extensions: []string{ext}},
			},
			CreateDirectories: true,
		})
		if err != nil {
			ctx.Post(func() { a.notice.Set("打开保存对话框失败：" + err.Error()) })
			return
		}
		if strings.TrimSpace(savePath) == "" {
			ctx.Post(func() { a.notice.Set("已取消保存（服务端已生成：" + file + "）") })
			return
		}
		if err := os.WriteFile(savePath, data, 0o644); err != nil {
			ctx.Post(func() { a.notice.Set("写入文件失败：" + err.Error()) })
			return
		}
		ctx.Post(func() { a.notice.Set("已导出并保存到：" + savePath) })
	}()
}

func parseInstallMirrorOrProxy(raw string) api.InstallOptions {
	v := strings.TrimSpace(raw)
	if v == "" {
		return api.InstallOptions{}
	}
	u, err := url.Parse(v)
	if err != nil {
		return api.InstallOptions{MirrorPrefix: v}
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme == "socks5" || scheme == "socks5h" {
		return api.InstallOptions{ProxyURL: v}
	}
	host := strings.ToLower(u.Hostname())
	isLoopbackOrIP := host == "localhost" || net.ParseIP(host) != nil
	hasNoPath := u.Path == "" || u.Path == "/"
	if (u.Port() != "" && hasNoPath && !strings.HasSuffix(v, "/")) || (isLoopbackOrIP && u.Port() != "") {
		return api.InstallOptions{ProxyURL: v}
	}
	return api.InstallOptions{MirrorPrefix: v}
}

func sanitizeExportFilename(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range name {
		switch {
		case r < 32 || r == '<' || r == '>' || r == ':' || r == '"' || r == '/' || r == '\\' || r == '|' || r == '?' || r == '*':
			b.WriteByte('_')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.Trim(strings.TrimSpace(b.String()), ".")
	if len([]rune(out)) > 80 {
		out = string([]rune(out)[:80])
	}
	return out
}

func stateLabel(st string) string {
	switch st {
	case "queued":
		return "排队中"
	case "running":
		return "合成中"
	case "stopping":
		return "正在取消"
	case "completed":
		return "已完成"
	case "failed":
		return "失败"
	case "cancelled":
		return "已取消"
	case "interrupted":
		return "已中断"
	default:
		return st
	}
}
