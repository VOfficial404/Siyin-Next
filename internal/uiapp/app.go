package uiapp

import (
	"bytes"
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Arutoria2024/Siyin-Next/internal/api"
	"github.com/Arutoria2024/Siyin-Next/internal/client"
	"github.com/Arutoria2024/Siyin-Next/internal/config"
	"github.com/egoist/mygo/audio"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type tabID int

const (
	tabStudio tabID = iota
	tabLibrary
	tabMonitor
	tabConnect
)

// Options configures a Siyin Native UI workbench instance.
type Options struct {
	StorePath      string
	DefaultBaseURL string
	DefaultToken   string
	DesktopHost    bool
	DisablePolling bool // true in deterministic headless UI tests
}

var (
	langOptions = []string{"auto", "zh", "en", "ja", "ko"}
	langLabels  = []string{"中英混合", "中文", "英文", "日语", "韩语"}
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

	// Reactive UI state
	tab        *ui.Signal[tabID]
	dark       *ui.Signal[bool]
	connected  *ui.Signal[bool]
	connErr    *ui.Signal[string]
	notice     *ui.Signal[string]
	baseURLSig *ui.Signal[string]

	// Studio inputs
	text        *ui.Signal[string]
	title       *ui.Signal[string]
	langIdx     *ui.Signal[int]
	speed       *ui.Signal[float64]
	srIdx       *ui.Signal[int]
	postprocess *ui.Signal[bool]
	streaming   *ui.Signal[bool]

	// Server snapshots
	status   *ui.Signal[client.WorkbenchStatus]
	tasks    *ui.Signal[[]api.TaskSummary]
	tokens   *ui.Signal[[]client.TokenSummary]
	network  *ui.Signal[client.NetworkStatus]
	profiles *ui.Signal[[]config.ClientProfile]
	activePf *ui.Signal[string]

	// Connection & token forms
	profName   *ui.Signal[string]
	profURL    *ui.Signal[string]
	profToken  *ui.Signal[string]
	newTokName *ui.Signal[string]
	newTokRole *ui.Signal[int]
	createdTok *ui.Signal[string]
	lanPortStr *ui.Signal[string]
}

// New creates a reactive Siyin-Next Native UI App.
func New(opts Options) *App {
	st := config.DefaultClientStore(opts.DefaultToken)
	if opts.StorePath != "" {
		if loaded, err := config.LoadClientStore(opts.StorePath, opts.DefaultToken); err == nil {
			st = loaded
		}
	}
	cur := st.Current()
	if opts.DefaultBaseURL != "" && cur.BaseURL == "" {
		cur.BaseURL = opts.DefaultBaseURL
	}
	if opts.DefaultToken != "" && cur.Token == "" {
		cur.Token = opts.DefaultToken
	}
	profs := append([]config.ClientProfile(nil), st.Profiles...)

	return &App{
		opts:       opts,
		store:      st,
		cli:        client.New(cur.BaseURL, cur.Token),
		tab:        ui.NewSignal(tabStudio),
		dark:       ui.NewSignal(false),
		connected:  ui.NewSignal(false),
		connErr:    ui.NewSignal(""),
		notice:     ui.NewSignal(""),
		baseURLSig: ui.NewSignal(cur.BaseURL),

		text:        ui.NewSignal(""),
		title:       ui.NewSignal(""),
		langIdx:     ui.NewSignal(0),
		speed:       ui.NewSignal(0.88),
		srIdx:       ui.NewSignal(0),
		postprocess: ui.NewSignal(true),
		streaming:   ui.NewSignal(false),

		status:   ui.NewSignalFunc(client.WorkbenchStatus{Voice: "si", Speed: 0.88, SampleRate: 24000}, nil),
		tasks:    ui.NewSignalFunc([]api.TaskSummary(nil), nil),
		tokens:   ui.NewSignalFunc([]client.TokenSummary(nil), nil),
		network:  ui.NewSignalFunc(client.NetworkStatus{Port: 9890}, nil),
		profiles: ui.NewSignalFunc(profs, nil),
		activePf: ui.NewSignal(st.Active),

		profName:   ui.NewSignal(cur.Name),
		profURL:    ui.NewSignal(cur.BaseURL),
		profToken:  ui.NewSignal(cur.Token),
		newTokName: ui.NewSignal("AstrBot"),
		newTokRole: ui.NewSignal(0),
		createdTok: ui.NewSignal(""),
		lanPortStr: ui.NewSignal("9890"),
	}
}

// Reusable styles built on MyGo's palette tokens (automatically adapt to light/dark themes).
var (
	stFill       = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background))
	stGrowFill   = s.Of(s.Grow(1), s.Height(s.Fill), s.MinWidth(0))
	stGrow       = s.Grow(1)
	stFullW      = s.Width(s.Fill)
	stSidebar    = s.Of(s.Width(220), s.Height(s.Fill), s.Background(s.Palette.Surface), s.Padding(16), s.Gap(8), s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border))
	stMainCol    = s.Of(s.Grow(1), s.Height(s.Fill), s.Padding(24), s.Gap(16), s.MinWidth(0))
	stMobHeader  = s.Of(s.Width(s.Fill), s.Padding(12, 14), s.Gap(8), s.Align(s.Center), s.Background(s.Palette.Surface), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border))
	stMobMain    = s.Of(s.Grow(1), s.Width(s.Fill), s.Padding(14), s.Gap(10), s.MinHeight(0))
	stMobBar     = s.Of(s.Width(s.Fill), s.Padding(8, 10), s.Gap(6), s.Background(s.Palette.Surface), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border))
	stCard       = s.Of(s.Width(s.Fill), s.Padding(16), s.Gap(12), s.Radius(12), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	stSubCard    = s.Of(s.Width(s.Fill), s.Padding(12), s.Gap(6), s.Radius(8), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	stNoticeCard = s.Of(s.Width(s.Fill), s.Padding(10, 14), s.Gap(8), s.Radius(8), s.Align(s.Center), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Accent))
	stBrand      = s.Of(s.FontSize(22), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
	stH1         = s.Of(s.FontSize(22), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
	stH2         = s.Of(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
	stBody       = s.Of(s.FontSize(13), s.TextColor(s.Palette.Text))
	stMuted      = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	stSmall      = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	stDanger     = s.Of(s.FontSize(12), s.TextColor(s.Palette.Danger))
	stWarn       = s.Of(s.FontSize(12), s.TextColor(s.Palette.Warning))
	stRowCenter  = s.Of(s.Gap(8), s.Align(s.Center))
	stRowGap     = s.Gap(8)
	stColGap     = s.Of(s.Width(s.Fill), s.Gap(14))
	stTextArea   = s.Of(s.Width(s.Fill), s.Height(170))
	stNavActive  = s.Of(s.Width(s.Fill), s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
	stNavIdle    = s.Width(s.Fill)
)

// View mounts the reactive UI tree once. Signal updates re-render only affected nodes.
func (a *App) View() {
	ctx := ui.Current()
	ctx.SetThemes(InkLightTheme(), InkDarkTheme())
	ctx.SetTheme(InkLightTheme())

	ui.Watch(a.dark.Get, func(isDark, _ bool) {
		if isDark {
			ctx.SetTheme(InkDarkTheme())
		} else {
			ctx.SetTheme(InkLightTheme())
		}
	})

	if !a.opts.DisablePolling {
		var schedule func()
		var cancelTimer func()
		schedule = func() {
			a.refreshAsync(ctx)
			cancelTimer = ctx.After(2500*time.Millisecond, schedule)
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
		return sz.Width > 0 && sz.Width < 760
	})

	ui.Box().Style(stFill).Children(func() {
		ui.Show(narrow,
			func() { a.buildMobile(ctx) },
			func() { a.buildDesktop(ctx) },
		)
	})
}

func (a *App) buildDesktop(ctx *ui.Context) {
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() {
		// Sidebar
		ui.Column().Style(stSidebar).Children(func() {
			ui.Row().Style(stRowCenter).Children(func() {
				ui.Text("祀音").Style(stBrand)
				ui.Badge("v2")
			})
			ui.Text("Siyin-Next · 祀专用音色").Style(stSmall)
			ui.Divider()

			a.navItem(ctx, tabStudio, "语音合成")
			a.navItem(ctx, tabLibrary, "作品库与队列")
			a.navItem(ctx, tabMonitor, "性能监控")
			a.navItem(ctx, tabConnect, "连接与接入")

			ui.Spacer()
			a.statusCard()
			ui.Button(func() string {
				if a.dark.Get() {
					return "切换浅色主题"
				}
				return "切换深色主题"
			}).Style(stFullW).OnClick(func() {
				a.dark.Update(func(v bool) bool { return !v })
			})
		})

		// Workspace area
		ui.Column().Style(stMainCol).Children(func() {
			a.noticeBanner()
			ui.ScrollView().Style(stGrowFill).Children(func() {
				a.buildActivePage(ctx, false)
			})
		})
	})
}

func (a *App) buildMobile(ctx *ui.Context) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() {
		// Compact mobile header
		ui.Row().Style(stMobHeader).Children(func() {
			ui.Text("祀音").Style(stBrand)
			ui.Badge(func() string {
				if !a.connected.Get() {
					return "离线"
				}
				if a.status.Get().EngineOK {
					return "在线"
				}
				return "待机"
			})
			ui.Spacer()
			ui.Button(func() string {
				if a.dark.Get() {
					return "明"
				}
				return "暗"
			}).OnClick(func() {
				a.dark.Update(func(v bool) bool { return !v })
			})
		})

		// Scrollable content
		ui.Column().Style(stMobMain).Children(func() {
			a.noticeBanner()
			ui.ScrollView().Style(s.Of(s.Grow(1), s.Width(s.Fill))).Children(func() {
				a.buildActivePage(ctx, true)
			})
		})

		// Bottom tab bar
		ui.Row().Style(stMobBar).Children(func() {
			a.mobileNavItem(ctx, tabStudio, "合成")
			a.mobileNavItem(ctx, tabLibrary, "作品")
			a.mobileNavItem(ctx, tabMonitor, "监控")
			a.mobileNavItem(ctx, tabConnect, "接入")
		})
	})
}

func (a *App) navItem(ctx *ui.Context, id tabID, label string) {
	ui.Button(label).Style(s.Dynamic(func() s.Attr {
		if a.tab.Get() == id {
			return stNavActive
		}
		return stNavIdle
	})).OnClick(func() {
		a.tab.Set(id)
		if !a.opts.DisablePolling {
			a.refreshAsync(ctx)
		}
	})
}

func (a *App) mobileNavItem(ctx *ui.Context, id tabID, label string) {
	ui.Button(label).Style(s.Dynamic(func() s.Attr {
		if a.tab.Get() == id {
			return s.Of(s.Grow(1), s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
		}
		return stGrow
	})).OnClick(func() {
		a.tab.Set(id)
		if !a.opts.DisablePolling {
			a.refreshAsync(ctx)
		}
	})
}

func (a *App) statusCard() {
	ui.Column().Style(stSubCard).Children(func() {
		ui.Text(func() string {
			if !a.connected.Get() {
				return "未连接服务端"
			}
			st := a.status.Get()
			if st.EngineOK {
				return "引擎就绪 · 祀"
			}
			if st.Starting {
				return "模型加载中…"
			}
			return "网关在线 · 引擎未启动"
		}).Style(s.Of(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent)))
		ui.Text(a.baseURLSig).Style(stSmall)
	})
}

func (a *App) noticeBanner() {
	ui.Show(func() bool { return a.notice.Get() != "" }, func() {
		ui.Row().Style(stNoticeCard).Children(func() {
			ui.Text(a.notice).Style(s.Of(s.Grow(1), s.FontSize(12), s.TextColor(s.Palette.Text)))
			ui.Button("关闭").OnClick(func() { a.notice.Set("") })
		})
	})
}

func (a *App) buildActivePage(ctx *ui.Context, narrow bool) {
	ui.Show(func() bool { return a.tab.Get() == tabStudio }, func() { a.buildStudio(ctx, narrow) })
	ui.Show(func() bool { return a.tab.Get() == tabLibrary }, func() { a.buildLibrary(ctx) })
	ui.Show(func() bool { return a.tab.Get() == tabMonitor }, func() { a.buildMonitor(ctx) })
	ui.Show(func() bool { return a.tab.Get() == tabConnect }, func() { a.buildConnect(ctx) })
}

func (a *App) buildStudio(ctx *ui.Context, narrow bool) {
	emptyText := func() bool { return strings.TrimSpace(a.text.Get()) == "" }

	ui.Column().Style(stColGap).Children(func() {
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Text("语音合成工作台").Style(stH1)
			ui.Text("默认音色：祀 (si) · GPT-SoVITS v5turbo · 抗混叠重采样 & 实时流式试听").Style(stMuted)
		})

		ui.Column().Style(stCard).Children(func() {
			ui.Row().Style(stRowCenter).Children(func() {
				ui.Text("合成文本").Style(stH2)
				ui.Spacer()
				ui.Text(func() string {
					return fmt.Sprintf("%d 字", len([]rune(strings.TrimSpace(a.text.Get()))))
				}).Style(stMuted)
			})
			ui.TextInput(a.title).Placeholder("可选：自定义作品标题（留空自动取首句）").Style(stFullW)
			ui.TextArea(a.text).Placeholder("在此输入中文、英文或中英混合正文…").Style(stTextArea)

			ui.Row().Style(stRowCenter).Children(func() {
				ui.Text("语言").Style(s.Of(s.FontSize(13), s.Width(48)))
				ui.Segmented(a.langIdx, langLabels...)
			})
			ui.Row().Style(stRowCenter).Children(func() {
				ui.Text("语速").Style(s.Of(s.FontSize(13), s.Width(48)))
				ui.StepSlider(a.speed, 0.60, 1.20, 0.02).Style(stGrow)
				ui.Text(func() string { return fmt.Sprintf("%.2fx", a.speed.Get()) }).Style(s.Of(s.FontSize(13), s.Width(48)))
			})
			ui.Row().Style(stRowCenter).Children(func() {
				ui.Text("采样率").Style(s.Of(s.FontSize(13), s.Width(48)))
				ui.Segmented(a.srIdx, "24 kHz", "48 kHz")
			})
			ui.Checkbox(a.postprocess, "成品自动执行呼吸音抑制与 EQ 后处理（保留原声母版）")

			ui.Divider()
			ui.Row().Style(stRowGap).Children(func() {
				ui.Show(a.streaming,
					func() {
						ui.Button("停止试听").OnClick(func() { a.stopPlayback() })
					},
					func() {
						ui.PrimaryButton("实时流式试听").Disabled(emptyText).OnClick(func() {
							a.startStreamListen(ctx)
						})
					},
				)
				ui.Button("加入作品库队列").Disabled(emptyText).OnClick(func() {
					a.submitTask(ctx)
				})
				if !narrow {
					ui.Spacer()
					ui.Button("清空").Disabled(emptyText).OnClick(func() {
						a.text.Set("")
						a.title.Set("")
					})
				}
			})
		})
	})
}

func (a *App) buildLibrary(ctx *ui.Context) {
	ui.Column().Style(stColGap).Children(func() {
		ui.Row().Style(stRowCenter).Children(func() {
			ui.Column().Style(s.Of(s.Grow(1), s.Gap(2))).Children(func() {
				ui.Text("作品库与任务队列").Style(stH1)
				ui.Text(func() string {
					return fmt.Sprintf("共 %d 个作品 · 断点续合成 · 非阻塞多格式导出", len(a.tasks.Get()))
				}).Style(stMuted)
			})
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
							a.notice.Set("操作失败: " + err.Error())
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
			ui.Row().Style(stNoticeCard).Children(func() {
				ui.Text("GPU 温度 ≥ 80°C，队列已自动温控暂停，降至 75°C 后恢复。").Style(stWarn)
			})
		})

		ui.Show(func() bool { return len(a.tasks.Get()) == 0 },
			func() {
				ui.Column().Style(s.Of(stCard, s.Align(s.Center), s.Padding(32))).Children(func() {
					ui.Text("还没有作品").Style(stH2)
					ui.Text("在「语音合成」输入文字并加入作品库队列，或通过 CLI / Bot 提交任务。").Style(stMuted)
				})
			},
			func() {
				ui.For(a.tasks, func(t api.TaskSummary) string { return t.ID }, func(task api.TaskSummary) {
					a.taskCard(ctx, task)
				})
			},
		)
	})
}

func (a *App) taskCard(ctx *ui.Context, task api.TaskSummary) {
	ui.Column().Style(stCard).Children(func() {
		ui.Row().Style(stRowCenter).Children(func() {
			ui.Text(task.Title).Style(s.Of(s.FontSize(14), s.FontWeight(s.Bold), s.Grow(1)))
			ui.Badge(stateLabel(task.State))
		})
		ui.Text(fmt.Sprintf("音色 %s · %s · %.2fx · %dHz · %d/%d 段 · %.1fs",
			task.Voice, task.TextLang, task.Speed, task.SampleRate, task.Done, task.Total, task.Duration)).Style(stSmall)
		if task.Error != "" {
			ui.Text("错误: " + task.Error).Style(stDanger)
		}
		ui.Row().Style(stRowGap).Children(func() {
			if task.State == "completed" {
				ui.PrimaryButton("播放").OnClick(func() { a.playTaskAudio(ctx, task.ID) })
				ui.Button("导出 MP3").OnClick(func() { a.exportTask(ctx, task.ID, "mp3") })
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
				ui.Button("断点续合").OnClick(func() {
					go func(id string) {
						_ = a.getClient().RetryTask(context.Background(), id)
						a.refreshAsync(ctx)
					}(task.ID)
				})
			}
			ui.Spacer()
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
}

func (a *App) buildMonitor(ctx *ui.Context) {
	ui.Column().Style(stColGap).Children(func() {
		ui.Row().Style(stRowCenter).Children(func() {
			ui.Column().Style(s.Of(s.Grow(1), s.Gap(2))).Children(func() {
				ui.Text("性能与推理服务监控").Style(stH1)
				ui.Text("实时 GPU / 显存 / 温度监控，本机管理员可一键启停本地引擎").Style(stMuted)
			})
			ui.Show(func() bool { return a.status.Get().CanAdmin }, func() {
				ui.Row().Style(stRowGap).Children(func() {
					ui.PrimaryButton("启动本地引擎").Disabled(func() bool {
						st := a.status.Get()
						return st.EngineOK || st.Starting
					}).OnClick(func() {
						go func() {
							err := a.getClient().StartService(context.Background())
							ctx.Post(func() {
								if err != nil {
									a.notice.Set("启动失败: " + err.Error())
								} else {
									a.notice.Set("已触发 text_sidecar 与 gsv_server 启动，首次加载约 1 分钟…")
								}
							})
							a.refreshAsync(ctx)
						}()
					})
					ui.Button("停止引擎").OnClick(func() {
						go func() {
							err := a.getClient().StopService(context.Background())
							ctx.Post(func() {
								if err != nil {
									a.notice.Set("停止失败: " + err.Error())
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

		ui.Column().Style(stCard).Children(func() {
			ui.Text(func() string {
				if !a.connected.Get() {
					return "状态：未连接服务端"
				}
				st := a.status.Get()
				if st.EngineOK {
					return "状态：运行中（引擎就绪）"
				}
				if st.Starting {
					return "状态：正在加载模型…"
				}
				return "状态：网关在线，本地推理引擎未启动"
			}).Style(stH2)

			ui.Text(func() string {
				st := a.status.Get()
				return fmt.Sprintf("默认音色：%s · 语速：%.2f · 采样率：%d Hz", st.Voice, st.Speed, st.SampleRate)
			}).Style(stMuted)

			ui.Divider()
			ui.Show(func() bool { return a.status.Get().GPU != nil },
				func() {
					ui.Text(func() string {
						g := a.status.Get().GPU
						if g == nil {
							return ""
						}
						return fmt.Sprintf("GPU：%s · 温度 %d°C · 显存 %d / %d MB · 负载 %d%%",
							g.Name, g.TempC, g.VRAMUsedMB, g.VRAMTotalMB, g.UtilPct)
					}).Style(stBody)
					ui.Meter(func() float64 {
						g := a.status.Get().GPU
						if g == nil || g.VRAMTotalMB == 0 {
							return 0
						}
						return float64(g.VRAMUsedMB) / float64(g.VRAMTotalMB)
					}, 0, 1, nil).Style(stFullW)
					ui.Meter(func() float64 {
						g := a.status.Get().GPU
						if g == nil {
							return 0
						}
						return float64(g.UtilPct) / 100.0
					}, 0, 1, nil).Style(stFullW)
				},
				func() {
					ui.Text("当前服务端未上报 NVIDIA GPU 遥测（macOS Metal / AMD / Intel / 远程模式正常合成不受影响）。").Style(stMuted)
				},
			)
		})
	})
}

func (a *App) buildConnect(ctx *ui.Context) {
	ui.Column().Style(stColGap).Children(func() {
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Text("连接、局域网与 Bot 接入").Style(stH1)
			ui.Text("跨五端切换本地/远程服务端；为 AstrBot / Muse / Grok Bot 管理独立 Token").Style(stMuted)
		})

		// Profile card
		ui.Column().Style(stCard).Children(func() {
			ui.Text("服务端连接配置").Style(stH2)
			ui.Row().Style(stRowGap).Children(func() {
				ui.For(a.profiles, func(p config.ClientProfile) string { return p.Name }, func(p config.ClientProfile) {
					ui.Button(p.Name).OnClick(func() { a.switchProfile(ctx, p) })
				})
			})
			ui.TextInput(a.profName).Placeholder("配置名（如 local / home-pc）").Style(stFullW)
			ui.TextInput(a.profURL).Placeholder("服务端地址（如 http://127.0.0.1:9881 或 http://192.168.1.10:9890）").Style(stFullW)
			ui.TextInput(a.profToken).Placeholder("API Token (Bearer)").Style(stFullW)
			ui.PrimaryButton("保存并连接").OnClick(func() {
				p := config.ClientProfile{
					Name:    strings.TrimSpace(a.profName.Peek()),
					BaseURL: strings.TrimRight(strings.TrimSpace(a.profURL.Peek()), "/"),
					Token:   strings.TrimSpace(a.profToken.Peek()),
					Voice:   "si",
				}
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
			})
		})

		// Bot API quick endpoints
		ui.Column().Style(stCard).Children(func() {
			ui.Text("Bot 与外部生态接入地址").Style(stH2)
			ui.Text(func() string { return "OpenAI TTS (AstrBot / Muse / Grok Bot): " + a.baseURLSig.Get() + "/v1/audio/speech" }).Style(stBody)
			ui.Text(func() string { return "GPT-SoVITS v2 (AstrBot): " + a.baseURLSig.Get() + "/tts" }).Style(stBody)
			ui.Text(func() string { return "ElevenLabs / 流式 PCM: " + a.baseURLSig.Get() + "/v1/text-to-speech/si/stream" }).Style(stBody)
			ui.Text(func() string { return "Streamable HTTP MCP: " + a.baseURLSig.Get() + "/mcp" }).Style(stBody)
		})

		// Admin-only LAN & RBAC token management
		ui.Show(func() bool { return a.status.Get().CanAdmin }, func() {
			ui.Column().Style(stCard).Children(func() {
				ui.Text("局域网共享与分级 Token 管理（仅本机管理员）").Style(stH2)
				ui.Row().Style(stRowCenter).Children(func() {
					ui.Text(func() string {
						n := a.network.Get()
						return fmt.Sprintf("局域网入口：%v（监听中：%v）", n.Enabled, n.Listening)
					}).Style(s.Of(s.FontSize(13), s.Grow(1)))
					ui.TextInput(a.lanPortStr).Style(s.Width(90))
					ui.Button(func() string {
						if a.network.Get().Enabled {
							return "关闭局域网"
						}
						return "开启局域网"
					}).OnClick(func() {
						port, _ := strconv.Atoi(strings.TrimSpace(a.lanPortStr.Peek()))
						if port == 0 {
							port = 9890
						}
						target := !a.network.Peek().Enabled
						go func() {
							err := a.getClient().SetNetwork(context.Background(), target, port, nil)
							ctx.Post(func() {
								if err != nil {
									a.notice.Set("网络设置失败: " + err.Error())
								} else {
									a.notice.Set(fmt.Sprintf("局域网设置已保存 (enabled=%v, port=%d)", target, port))
								}
							})
							a.refreshAsync(ctx)
						}()
					})
				})

				ui.Divider()
				ui.Text("签发独立调用 Token").Style(stBody)
				ui.Row().Style(stRowGap).Children(func() {
					ui.TextInput(a.newTokName).Placeholder("备注（如 AstrBot / iPhone）").Style(stGrow)
					ui.Segmented(a.newTokRole, "client (调用)", "admin (管理)")
					ui.PrimaryButton("签发").OnClick(func() {
						role := config.RoleClient
						if a.newTokRole.Peek() == 1 {
							role = config.RoleAdmin
						}
						name := strings.TrimSpace(a.newTokName.Peek())
						go func() {
							rec, err := a.getClient().CreateToken(context.Background(), name, role)
							ctx.Post(func() {
								if err != nil {
									a.notice.Set("签发失败: " + err.Error())
									return
								}
								a.createdTok.Set(rec.Token)
								a.notice.Set("新 Token 已签发（仅展示一次，请立即复制保存）")
							})
							a.refreshAsync(ctx)
						}()
					})
				})

				ui.Show(func() bool { return a.createdTok.Get() != "" }, func() {
					ui.Row().Style(stNoticeCard).Children(func() {
						ui.Text(a.createdTok).Style(s.Of(s.Grow(1), s.FontSize(12), s.FontWeight(s.Bold)))
						ui.Button("复制").OnClick(func() {
							ctx.WriteClipboard(a.createdTok.Peek())
							a.notice.Set("已复制 Token 到剪贴板")
						})
					})
				})

				ui.For(a.tokens, func(t client.TokenSummary) string { return t.ID }, func(tok client.TokenSummary) {
					ui.Row().Style(stRowCenter).Children(func() {
						ui.Text(fmt.Sprintf("%s (%s)", tok.Name, tok.Role)).Style(s.Of(s.FontSize(12), s.FontWeight(s.Bold), s.Width(140)))
						ui.Text(tok.Preview).Style(s.Of(stSmall, s.Grow(1)))
						if tok.Revoked {
							ui.Badge("已吊销")
						} else if tok.ID != "primary" {
							ui.Button("吊销").OnClick(func() {
								go func(id string) {
									err := a.getClient().RevokeToken(context.Background(), id)
									ctx.Post(func() {
										if err != nil {
											a.notice.Set("吊销失败: " + err.Error())
										} else {
											a.notice.Set("已吊销 Token: " + id)
										}
									})
									a.refreshAsync(ctx)
								}(tok.ID)
							})
						}
					})
				})
			})
		})
	})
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
			if st.CanAdmin {
				a.tokens.Set(toks)
				a.network.Set(netSt)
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

	rctx, cancel := context.WithCancel(context.Background())
	dec := client.NewLivePCMDecoder(sr)
	p := audio.NewPlayer(dec)

	a.audioMu.Lock()
	a.streamStop = cancel
	a.player = p
	a.audioMu.Unlock()
	a.streaming.Set(true)
	a.notice.Set("正在连接流式语音引擎…")

	cli := a.getClient()
	go func() {
		started := false
		t0 := time.Now()
		err := cli.StreamPCM(rctx, text, "si", lang, speed, sr, func(chunk []byte) error {
			dec.PushPCM(chunk)
			if !started {
				started = true
				p.Play()
				ms := time.Since(t0).Milliseconds()
				ctx.Post(func() { a.notice.Set(fmt.Sprintf("正在实时试听（首包 %dms）", ms)) })
			}
			return nil
		})
		dec.Finish()
		if err != nil && rctx.Err() == nil {
			ctx.Post(func() { a.notice.Set("流式合成失败: " + err.Error()) })
		}
		p.OnEnd(func() {
			ctx.Post(func() { a.streaming.Set(false) })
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
		Voice:       "si",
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
				a.notice.Set("提交失败: " + err.Error())
			} else {
				a.notice.Set(fmt.Sprintf("已入队「%s」（%d 段）", task.Title, task.Total))
			}
		})
		a.refreshAsync(ctx)
	}()
}

func (a *App) playTaskAudio(ctx *ui.Context, id string) {
	a.stopPlayback()
	a.notice.Set("正在加载作品音频…")
	cli := a.getClient()
	go func() {
		data, err := cli.DownloadTaskAudio(context.Background(), id, "master.wav")
		if err != nil {
			ctx.Post(func() { a.notice.Set("读取音频失败: " + err.Error()) })
			return
		}
		p, err := audio.OpenStream(bytes.NewReader(data))
		if err != nil {
			ctx.Post(func() { a.notice.Set("解码音频失败: " + err.Error()) })
			return
		}
		a.audioMu.Lock()
		a.player = p
		a.audioMu.Unlock()
		p.OnEnd(func() { ctx.Post(func() { a.streaming.Set(false) }) })
		p.Play()
		ctx.Post(func() {
			a.streaming.Set(true)
			a.notice.Set("正在播放作品")
		})
	}()
}

func (a *App) exportTask(ctx *ui.Context, id, format string) {
	cli := a.getClient()
	go func() {
		file, err := cli.ExportTask(context.Background(), id, format)
		ctx.Post(func() {
			if err != nil {
				a.notice.Set("导出失败: " + err.Error())
			} else {
				a.notice.Set("已生成导出文件：" + file)
			}
		})
	}()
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
