package uiapp

import (
	"bytes"
	"context"
	"fmt"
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
	langOptions   = []string{"auto", "zh", "en", "ja", "ko"}
	langLabels    = []string{"中英混合", "中文", "英文", "日语", "韩语"}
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
	voice       *ui.Signal[string]
	voices      *ui.Signal[[]string]
	langIdx     *ui.Signal[int]
	speed       *ui.Signal[float64]
	srIdx       *ui.Signal[int]
	postprocess *ui.Signal[bool]
	streaming   *ui.Signal[bool]

	// Library & waveform detail state
	exportFmtIdx *ui.Signal[int]
	selectedID   *ui.Signal[string]
	selectedText *ui.Signal[string]
	waveform     *ui.Signal[[]float64]

	// Server snapshots
	status   *ui.Signal[client.WorkbenchStatus]
	tasks    *ui.Signal[[]api.TaskSummary]
	tokens   *ui.Signal[[]client.TokenSummary]
	network  *ui.Signal[client.NetworkStatus]
	upstream *ui.Signal[api.UpstreamStatus]
	profiles *ui.Signal[[]config.ClientProfile]
	activePf *ui.Signal[string]

	// Connection, pairing code & token forms
	profName    *ui.Signal[string]
	profURL     *ui.Signal[string]
	profToken   *ui.Signal[string]
	connectCode *ui.Signal[string]
	newTokName  *ui.Signal[string]
	newTokRole  *ui.Signal[int]
	createdTok  *ui.Signal[string]
	lanPortStr  *ui.Signal[string]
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
		voice:       ui.NewSignal("si"),
		voices:      ui.NewSignalFunc([]string{"si"}, nil),
		langIdx:     ui.NewSignal(0),
		speed:       ui.NewSignal(0.88),
		srIdx:       ui.NewSignal(0),
		postprocess: ui.NewSignal(true),
		streaming:   ui.NewSignal(false),

		exportFmtIdx: ui.NewSignal(1), // default MP3
		selectedID:   ui.NewSignal(""),
		selectedText: ui.NewSignal(""),
		waveform:     ui.NewSignalFunc([]float64(nil), nil),

		status:   ui.NewSignalFunc(client.WorkbenchStatus{Voice: "si", Speed: 0.88, SampleRate: 24000}, nil),
		tasks:    ui.NewSignalFunc([]api.TaskSummary(nil), nil),
		tokens:   ui.NewSignalFunc([]client.TokenSummary(nil), nil),
		network:  ui.NewSignalFunc(client.NetworkStatus{Port: 9890}, nil),
		upstream: ui.NewSignalFunc(api.UpstreamStatus{Repo: "Arutoria2024/Siyin"}, nil),
		profiles: ui.NewSignalFunc(profs, nil),
		activePf: ui.NewSignal(st.Active),

		profName:    ui.NewSignal(cur.Name),
		profURL:     ui.NewSignal(cur.BaseURL),
		profToken:   ui.NewSignal(cur.Token),
		connectCode: ui.NewSignal(""),
		newTokName:  ui.NewSignal("AstrBot"),
		newTokRole:  ui.NewSignal(0),
		createdTok:  ui.NewSignal(""),
		lanPortStr:  ui.NewSignal("9890"),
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

		ui.Column().Style(stMobMain).Children(func() {
			a.noticeBanner()
			ui.ScrollView().Style(s.Of(s.Grow(1), s.Width(s.Fill))).Children(func() {
				a.buildActivePage(ctx, true)
			})
		})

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
				return "引擎就绪 · " + st.Voice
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
			ui.Text("复用原仓库音色配置 · GPT-SoVITS v5turbo · 抗混叠重采样 & 实时流式试听").Style(stMuted)
		})

		ui.Column().Style(stCard).Children(func() {
			ui.Row().Style(stRowCenter).Children(func() {
				ui.Text("合成文本").Style(stH2)
				ui.Spacer()
				ui.Button("导入 TXT").OnClick(func() { a.importTextFile(ctx) })
				ui.Text(func() string {
					return fmt.Sprintf("%d 字", len([]rune(strings.TrimSpace(a.text.Get()))))
				}).Style(stMuted)
			})
			ui.TextInput(a.title).Placeholder("可选：自定义作品标题（留空自动取首句）").Style(stFullW)
			ui.TextArea(a.text).Placeholder("在此输入中文、英文或中英混合正文，或点击右上角「导入 TXT」…").Style(stTextArea)

			// Show discovered upstream voices when more than 1 is available.
			ui.Show(func() bool { return len(a.voices.Get()) > 1 }, func() {
				ui.Row().Style(stRowCenter).Children(func() {
					ui.Text("音色").Style(s.Of(s.FontSize(13), s.Width(48)))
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

		// Global export format selector
		ui.Row().Style(stRowCenter).Children(func() {
			ui.Text("导出格式").Style(stMuted)
			ui.Segmented(a.exportFmtIdx, exportLabels...)
		})

		ui.Show(func() bool { return a.status.Get().Hot }, func() {
			ui.Row().Style(stNoticeCard).Children(func() {
				ui.Text("GPU 温度 ≥ 80°C，队列已自动温控暂停，降至 75°C 后恢复。").Style(stWarn)
			})
		})

		// Waveform + full text preview drawer for selected task
		ui.Show(func() bool { return a.selectedID.Get() != "" }, func() {
			ui.Column().Style(stCard).Children(func() {
				ui.Row().Style(stRowCenter).Children(func() {
					ui.Text("作品波形与正文预览").Style(stH2)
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
					barW := max(1.5, step*0.65)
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
				ui.Column().Style(s.Of(stCard, s.Align(s.Center), s.Padding(32))).Children(func() {
					ui.Text("还没有作品").Style(stH2)
					ui.Text("在「语音合成」输入文字并加入作品库队列，或点击「导入音频」导入本地音频转换格式。").Style(stMuted)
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
		voiceLabel := task.Voice
		if task.SourceType == "import" {
			voiceLabel = "导入音频"
		}
		ui.Text(fmt.Sprintf("%s · %s · %.2fx · %dHz · %d/%d 段 · %.1fs",
			voiceLabel, task.TextLang, task.Speed, task.SampleRate, task.Done, task.Total, task.Duration)).Style(stSmall)
		if task.Error != "" {
			ui.Text("错误: " + task.Error).Style(stDanger)
		}
		ui.Row().Style(stRowGap).Children(func() {
			if task.State == "completed" {
				ui.PrimaryButton("播放").OnClick(func() { a.playTaskAudio(ctx, task.ID) })
				ui.Button("波形/详情").OnClick(func() { a.inspectTask(ctx, task.ID) })
				ui.Button(func() string {
					return "导出 " + exportLabels[a.exportFmtIdx.Get()]
				}).OnClick(func() {
					a.exportTask(ctx, task.ID, exportFormats[a.exportFmtIdx.Peek()])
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
				ui.Text("实时 GPU / 显存 / 温度监控与 15 分钟负载曲线，支持本机管理员启停引擎与同步上游").Style(stMuted)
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

		// 15-minute GPU utilization polyline chart drawn natively on GPU via MyGo ui/chart
		ui.Column().Style(stCard).Children(func() {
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

		// Upstream Arutoria2024/Siyin sync card (local admin)
		ui.Show(func() bool { return a.status.Get().CanAdmin }, func() {
			ui.Column().Style(stCard).Children(func() {
				ui.Text("上游追踪与音色同步（Arutoria2024/Siyin）").Style(stH2)
				ui.Text(func() string {
					u := a.upstream.Get()
					if u.Error != "" {
						return "检查失败：" + u.Error
					}
					if u.LatestCommit == "" {
						return "追踪上游仓库 Arutoria2024/Siyin 的音色清单、sidecar 与运行时锁定，点击检查更新。"
					}
					cur := u.CurrentCommit
					if len(cur) > 7 {
						cur = cur[:7]
					}
					lat := u.LatestCommit
					if len(lat) > 7 {
						lat = lat[:7]
					}
					if u.HasUpdate {
						return fmt.Sprintf("发现上游更新：%s (%s) → %s (%s) · %s", u.CurrentTag, cur, u.LatestTag, lat, u.CommitMessage)
					}
					return fmt.Sprintf("已与上游同步：%s (%s)", u.CurrentTag, cur)
				}).Style(stMuted)
				ui.Row().Style(stRowGap).Children(func() {
					ui.Button("检查上游更新").OnClick(func() {
						a.notice.Set("正在查询 GitHub 上游 Arutoria2024/Siyin…")
						go func() {
							st, err := a.getClient().CheckUpstream(context.Background())
							ctx.Post(func() {
								if err != nil {
									a.notice.Set("检查上游失败: " + err.Error())
									return
								}
								a.upstream.Set(st)
								if st.HasUpdate {
									a.notice.Set("发现上游新版本 " + st.LatestTag + "，可点击「一键同步上游」")
								} else {
									a.notice.Set("当前已是上游最新版本")
								}
							})
						}()
					})
					ui.PrimaryButton("一键同步上游").OnClick(func() {
						a.notice.Set("正在拉取上游 sidecar / 音色清单 / 运行时锁定（保留本机 Token）…")
						go func() {
							res, err := a.getClient().SyncUpstream(context.Background())
							ctx.Post(func() {
								if err != nil {
									a.notice.Set("同步上游失败: " + err.Error())
									return
								}
								a.notice.Set(fmt.Sprintf("上游同步完成（新增音色 %d 个，已更新 %d 项）", res.VoicesAdded, len(res.CopiedPaths)))
							})
							a.refreshAsync(ctx)
						}()
					})
					ui.Button("重新扫描音色").OnClick(func() {
						go func() {
							added, voices, err := a.getClient().RescanVoices(context.Background())
							ctx.Post(func() {
								if err != nil {
									a.notice.Set("扫描音色失败: " + err.Error())
									return
								}
								if len(voices) > 0 {
									a.voices.Set(voices)
								}
								a.notice.Set(fmt.Sprintf("音色扫描完成：新增 %d 个，共 %d 个 (%s)", added, len(voices), strings.Join(voices, ", ")))
							})
						}()
					})
				})
			})
		})
	})
}

func (a *App) buildConnect(ctx *ui.Context) {
	ui.Column().Style(stColGap).Children(func() {
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Text("连接、局域网与 Bot 接入").Style(stH1)
			ui.Text("跨五端切换本地/远程服务端；支持连接码一键导入与 AstrBot / Muse / Grok Bot 分级 Token 管理").Style(stMuted)
		})

		// Profile + one-click connect code card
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
			ui.Row().Style(stRowGap).Children(func() {
				ui.PrimaryButton("保存并连接").OnClick(func() {
					a.applyProfile(ctx, config.ClientProfile{
						Name:    strings.TrimSpace(a.profName.Peek()),
						BaseURL: strings.TrimRight(strings.TrimSpace(a.profURL.Peek()), "/"),
						Token:   strings.TrimSpace(a.profToken.Peek()),
						Voice:   "si",
					})
				})
				ui.Button("复制连接码").OnClick(func() {
					code := client.EncodeConnectCode(a.profName.Peek(), a.profURL.Peek(), a.profToken.Peek())
					ctx.WriteClipboard(code)
					a.notice.Set("已复制连接码（可粘贴到手机端或另一台设备一键导入）")
				})
			})
			ui.Divider()
			ui.Row().Style(stRowGap).Children(func() {
				ui.TextInput(a.connectCode).Placeholder("粘贴 siyin://connect?... 连接码一键导入").Style(stGrow)
				ui.Button("导入连接码").OnClick(func() {
					p, err := client.DecodeConnectCode(a.connectCode.Peek())
					if err != nil {
						a.notice.Set(err.Error())
						return
					}
					a.connectCode.Set("")
					a.applyProfile(ctx, p)
				})
			})
		})

		// Bot API quick endpoints with one-click copy
		ui.Column().Style(stCard).Children(func() {
			ui.Text("Bot 与外部生态接入地址（一键复制）").Style(stH2)
			a.endpointCopyRow(ctx, "OpenAI TTS (AstrBot / Muse / Grok Bot)", func() string { return a.baseURLSig.Get() + "/v1/audio/speech" })
			a.endpointCopyRow(ctx, "GPT-SoVITS v2 (AstrBot)", func() string { return a.baseURLSig.Get() + "/tts" })
			a.endpointCopyRow(ctx, "ElevenLabs / 流式 PCM", func() string { return a.baseURLSig.Get() + "/v1/text-to-speech/si/stream" })
			a.endpointCopyRow(ctx, "Streamable HTTP MCP", func() string { return a.baseURLSig.Get() + "/mcp" })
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
						ui.Button("复制 Token").OnClick(func() {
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

func (a *App) endpointCopyRow(ctx *ui.Context, label string, urlFn func() string) {
	ui.Row().Style(stRowCenter).Children(func() {
		ui.Column().Style(s.Of(s.Grow(1), s.Gap(2))).Children(func() {
			ui.Text(label).Style(stSmall)
			ui.Text(urlFn).Style(stBody)
		})
		ui.Button("复制").Label("复制 " + label).OnClick(func() {
			u := urlFn()
			ctx.WriteClipboard(u)
			a.notice.Set("已复制：" + u)
		})
	})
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
			Title: "选择要合成的文本文件",
			Filters: []mygo.FileFilter{
				{Name: "文本文件", Extensions: []string{"txt", "md"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		raw, err := os.ReadFile(paths[0])
		if err != nil {
			ctx.Post(func() { a.notice.Set("读取文本失败: " + err.Error()) })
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
			Title: "选择要导入的本地音频",
			Filters: []mygo.FileFilter{
				{Name: "音频文件", Extensions: []string{"wav", "mp3", "flac", "m4a", "ogg", "opus"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		raw, err := os.ReadFile(paths[0])
		if err != nil {
			ctx.Post(func() { a.notice.Set("读取音频失败: " + err.Error()) })
			return
		}
		ctx.Post(func() { a.notice.Set("正在导入并标准化音频…") })
		task, err := a.getClient().ImportAudio(context.Background(), filepath.Base(paths[0]), raw)
		ctx.Post(func() {
			if err != nil {
				a.notice.Set("导入失败: " + err.Error())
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
	a.notice.Set("正在连接流式语音引擎…")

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
