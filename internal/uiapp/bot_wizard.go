package uiapp

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/Arutoria2024/Siyin-Next/internal/client"
	"github.com/Arutoria2024/Siyin-Next/internal/config"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type botTarget int

const (
	botAstrBot botTarget = iota
	botGrokBot
	botMuse
	botMCP
	botMobile
)

type botMeta struct {
	ID       botTarget
	Name     string
	Tagline  string
	RoleHint string
}

var botTargets = []botMeta{
	{botAstrBot, "AstrBot", "QQ / 微信 / TG 多平台机器人", "支持 OpenAI TTS 与 GPT-SoVITS 双方式"},
	{botGrokBot, "Grok Bot", "自定义 OpenAI 语音或 MCP 机器人", "粘贴 .env 环境变量即可语音播报"},
	{botMuse, "Muse / Discord", "语音频道流式播报 Bot", "支持 Opus 与低延迟 PCM 流式推送"},
	{botMCP, "Claude / Cursor", "AI Agent MCP 语音工具", "本机 stdio 或远程 HTTP MCP 7 工具"},
	{botMobile, "手机 / 远程设备", "iOS / Android / 另一台电脑", "一条 siyin:// 连接码秒连工作台"},
}

// buildBotWizard renders an approachable, step-by-step interactive guide so a
// brand-new user can connect AstrBot / Grok Bot / Muse / MCP / Phone in under 1 minute.
func (a *App) buildBotWizard(ctx *ui.Context, narrow bool) {
	ui.Column().Style(stColGap).Children(func() {
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Text("Bot 与跨端接入向导").Style(stDisplay)
			ui.Text("跟着下面 3 步操作，即可把「祀」的声音接入 AstrBot、Grok Bot、Muse、AI Agent 或手机端。").Style(stMuted)
		})

		// ================================================================
		// STEP 1: Choose which Bot / Device you want to connect
		// ================================================================
		ui.Column().Style(stCard).Children(func() {
			a.stepHeader("1", "选择你要连接的 Bot 或设备", "点击下面对应卡片，下方会自动生成专属填表步骤与配置代码")
			ui.Row().Style(s.Of(s.Gap(8), s.Wrap(true))).Children(func() {
				for _, bm := range botTargets {
					item := bm
					ui.Column().Style(s.Dynamic(func() s.Attr {
						base := s.Of(s.Padding(12, 14), s.Gap(3), s.Radius(14), s.Cursor(s.CursorPointer), s.BorderWidth(1.5))
						if narrow {
							base = s.Of(base, s.Width(s.Fill))
						} else {
							base = s.Of(base, s.Width(172))
						}
						if a.botChoice.Get() == item.ID {
							return s.Of(base, s.Background(s.Palette.Accent), s.BorderColor(s.Palette.Accent))
						}
						return s.Of(base, s.Background(s.Palette.Background), s.BorderColor(s.Palette.Border), s.Hover(s.Background(s.Palette.SurfaceHover)))
					})).Role(ui.RoleButton).Focusable().Label(item.Name).OnClick(func() {
						a.botChoice.Set(item.ID)
						a.botTestMsg.Set("")
					}).Children(func() {
						ui.Text(item.Name).Style(s.Dynamic(func() s.Attr {
							if a.botChoice.Get() == item.ID {
								return s.Of(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(s.Palette.AccentText))
							}
							return s.Of(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
						}))
						ui.Text(item.Tagline).Style(s.Dynamic(func() s.Attr {
							if a.botChoice.Get() == item.ID {
								return s.Of(s.FontSize(11), s.TextColor(s.Palette.AccentText))
							}
							return stSmall
						}))
					})
				}
			})
		})

		// ================================================================
		// STEP 2: Network scope (Local vs LAN/Docker) + 1-Click Bot Token
		// ================================================================
		ui.Column().Style(stCard).Children(func() {
			a.stepHeader("2", "选择运行位置，并生成专属安全 Key", "每个 Bot 建议单独签发一个只读调用 Key（无法停服务或改设置，随时可吊销）")

			ui.Row().Style(stRow12).Children(func() {
				ui.Text("Bot 在哪运行？").Style(stBold13)
				ui.Segmented(a.botScopeIdx, "就在这台电脑 (127.0.0.1)", "Docker / 局域网其他设备")
			})

			// When user picks LAN/Docker, help them toggle LAN listener right here!
			ui.Show(func() bool { return a.botScopeIdx.Get() == 1 }, func() {
				ui.Column().Style(stQuietCard).Children(func() {
					ui.Row().Style(stRowC).Children(func() {
						ui.Text(func() string {
							n := a.network.Get()
							if n.Enabled && n.Listening {
								return fmt.Sprintf("✓ 局域网入口已开启，正在监听端口 %d", n.Port)
							}
							return "局域网入口尚未开启：跨设备或 Docker 容器需要开启后才能访问"
						}).Style(s.Dynamic(func() s.Attr {
							n := a.network.Get()
							if n.Enabled && n.Listening {
								return s.Of(stSuccess, s.Grow(1))
							}
							return s.Of(stWarn, s.Grow(1))
						}))
						ui.Show(func() bool { return a.status.Get().CanAdmin }, func() {
							ui.TextInput(a.lanPortStr).Style(s.Width(80))
							ui.PrimaryButton(func() string {
								if a.network.Get().Enabled {
									return "关闭局域网"
								}
								return "一键开启局域网"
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
											a.notice.Set("局域网设置失败：" + err.Error())
										} else if target {
											a.notice.Set(fmt.Sprintf("已开启局域网入口（端口 %d），现在其他设备/Docker 可用下方地址接入", port))
										} else {
											a.notice.Set("已关闭局域网入口")
										}
									})
									a.refreshAsync(ctx)
								}()
							})
						})
					})
					ui.Text(func() string {
						ips := a.status.Get().LANIPs
						if len(ips) == 0 {
							return "当前自动地址：" + a.effectiveBotBaseURL()
						}
						return fmt.Sprintf("检测到本机局域网 IP：%s（网卡 %s）→ 已自动填入下方配置", ips[0].Address, ips[0].Interface)
					}).Style(stSmall)

					// Windows Firewall status, 1-click UAC rule setup, and copyable admin PowerShell fallback
					ui.Show(func() bool { return a.network.Get().Firewall.State != "unsupported" }, func() {
						ui.Divider()
						ui.Row().Style(stRowC).Children(func() {
							ui.Text(func() string {
								n := a.network.Get()
								fw := n.Firewall
								port := fw.Port
								if port <= 0 {
									port = n.Port
								}
								if port <= 0 {
									port = 9890
								}
								if fw.State == "allowed" || fw.Enabled {
									return fmt.Sprintf("Windows 防火墙：Allowed（已放行局域网 TCP 端口 %d）", port)
								}
								return fmt.Sprintf("Windows 防火墙：未放行（端口 %d，跨设备访问前需放行）", port)
							}).Style(s.Dynamic(func() s.Attr {
								fw := a.network.Get().Firewall
								if fw.State == "allowed" || fw.Enabled {
									return s.Of(stSuccess, s.Grow(1))
								}
								return s.Of(stWarn, s.Grow(1))
							}))
							ui.Show(func() bool { return a.status.Get().CanAdmin }, func() {
								ui.Button(func() string {
									fw := a.network.Get().Firewall
									if fw.State == "allowed" || fw.Enabled {
										return "移除防火墙规则"
									}
									return "一键配置防火墙"
								}).OnClick(func() {
									cur := a.network.Peek().Firewall
									enable := !(cur.State == "allowed" || cur.Enabled)
									if enable {
										a.notice.Set("正在请求管理员权限配置 Windows 防火墙（仅放行局域网 LocalSubnet）…")
									} else {
										a.notice.Set("正在移除 Windows 防火墙局域网放行规则…")
									}
									go func() {
										fw, err := a.getClient().ApplyFirewall(context.Background(), enable)
										ctx.Post(func() {
											if err != nil {
												a.notice.Set("配置防火墙失败：" + err.Error())
												return
											}
											n := a.network.Peek()
											n.Firewall = fw
											a.network.Set(n)
											if fw.State == "allowed" || fw.Enabled {
												a.notice.Set("Windows 防火墙已放行局域网入站访问")
											} else if fw.Message != "" {
												a.notice.Set(fw.Message)
											} else {
												a.notice.Set("已更新 Windows 防火墙状态")
											}
										})
										a.refreshAsync(ctx)
									}()
								})
							})
						})

						ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
							ui.Row().Style(stRowC).Children(func() {
								ui.Text("管理员 PowerShell 手动放行命令（备选）：").Style(s.Of(stSmall, s.Grow(1)))
								ui.Button("复制命令").Label("复制防火墙 PowerShell 命令").OnClick(func() {
									ctx.WriteClipboard(a.effectiveFirewallCommand())
									a.notice.Set("已复制管理员 PowerShell 防火墙放行命令")
								})
							})
							ui.Column().Style(stCodeBox).Children(func() {
								ui.Text(a.effectiveFirewallCommand).Style(stSmall)
							})
						})
					})
				})
			})

			// One-click token minting for the chosen Bot!
			ui.Row().Style(stRow12).Children(func() {
				ui.Show(func() bool { return a.status.Get().CanAdmin },
					func() {
						ui.PrimaryButton(func() string {
							return "一键为 " + botTargets[a.botChoice.Get()].Name + " 生成专属 Key"
						}).OnClick(func() {
							name := botTargets[a.botChoice.Peek()].Name
							go func() {
								rec, err := a.getClient().CreateToken(context.Background(), name, config.RoleClient)
								ctx.Post(func() {
									if err != nil {
										a.notice.Set("生成 Key 失败：" + err.Error())
										return
									}
									a.botToken.Set(rec.Token)
									a.notice.Set("已为 " + name + " 生成专属 Key 并自动填入下方第 3 步配置！")
								})
								a.refreshAsync(ctx)
							}()
						})
					},
					func() {
						ui.Text("当前为远程连接，直接复用当前 Token，或在服务端电脑签发新 Key。").Style(stSmall)
					},
				)
				ui.Text(func() string {
					if tok := a.effectiveBotToken(); tok != "" && !strings.HasPrefix(tok, "<") {
						if len(tok) > 16 {
							return "当前已填入 Key：" + tok[:10] + "…" + tok[len(tok)-4:]
						}
						return "当前已填入 Key"
					}
					return "尚未生成专属 Key（点击左侧按钮一键生成，或手动填入）"
				}).Style(stMuted)
			})
		})

		// ================================================================
		// STEP 3: Exact copy-paste instructions + live connectivity test
		// ================================================================
		ui.Column().Style(stCard).Children(func() {
			a.stepHeader("3", "照着下面步骤复制粘贴，然后点测试验证", "地址与 Key 均已自动替换为你当前机器的真实值")

			ui.Show(func() bool { return a.botChoice.Get() == botAstrBot }, func() { a.guideAstrBot(ctx) })
			ui.Show(func() bool { return a.botChoice.Get() == botGrokBot }, func() { a.guideGrokBot(ctx) })
			ui.Show(func() bool { return a.botChoice.Get() == botMuse }, func() { a.guideMuse(ctx) })
			ui.Show(func() bool { return a.botChoice.Get() == botMCP }, func() { a.guideMCP(ctx) })
			ui.Show(func() bool { return a.botChoice.Get() == botMobile }, func() { a.guideMobile(ctx) })

			ui.Divider()
			ui.Row().Style(stRow12).Children(func() {
				ui.PrimaryButton("一键测试 Bot 接口连通性").OnClick(func() {
					u := a.effectiveBotBaseURL()
					tok := a.effectiveBotToken()
					a.botTestMsg.Set("正在使用该地址与 Key 测试 /v1/models 与 /v1/health…")
					go func() {
						ok, msg := client.TestBotConnection(context.Background(), u, tok)
						ctx.Post(func() {
							a.botTestOK.Set(ok)
							a.botTestMsg.Set(msg)
						})
					}()
				})
				ui.Show(func() bool { return a.botTestMsg.Get() != "" }, func() {
					ui.Text(a.botTestMsg).Style(s.Dynamic(func() s.Attr {
						if a.botTestOK.Get() {
							return s.Of(stSuccess, s.Grow(1))
						}
						return s.Of(stDanger, s.Grow(1))
					}))
				})
			})
		})

		// ================================================================
		// Advanced drawer: client server profile switching & token revocation
		// ================================================================
		ui.Column().Style(stCard).Children(func() {
			ui.Row().Style(stRowC).Children(func() {
				ui.Column().Style(s.Of(s.Grow(1), s.Gap(2))).Children(func() {
					ui.Text("高级：切换本客户端连接的服务端 / 管理已有 Token").Style(stH2)
					ui.Text("手机端或远程电脑可在此粘贴 siyin:// 连接码，管理员可在此吊销旧 Bot Key").Style(stSmall)
				})
				ui.Button(func() string {
					if a.showAdvanced.Get() {
						return "收起高级设置"
					}
					return "展开高级设置"
				}).OnClick(func() {
					a.showAdvanced.Update(func(v bool) bool { return !v })
				})
			})
			ui.Show(a.showAdvanced, func() {
				a.buildAdvancedConnAndTokens(ctx)
			})
		})
	})
}

func (a *App) stepHeader(num, title, subtitle string) {
	ui.Row().Style(stRow12).Children(func() {
		ui.Box().Style(stStepNo).Children(func() {
			ui.Text(num).Style(s.Of(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.AccentText)))
		})
		ui.Column().Style(s.Of(s.Grow(1), s.Gap(2))).Children(func() {
			ui.Text(title).Style(stH2)
			ui.Text(subtitle).Style(stSmall)
		})
	})
}

func (a *App) effectiveBotBaseURL() string {
	if a.botScopeIdx.Get() == 1 {
		port := a.network.Get().Port
		if port == 0 {
			port = 9890
		}
		if ips := a.status.Get().LANIPs; len(ips) > 0 {
			return fmt.Sprintf("http://%s:%d", ips[0].Address, port)
		}
		return fmt.Sprintf("http://<你的电脑局域网IP>:%d", port)
	}
	return a.baseURLSig.Get()
}

func (a *App) effectiveFirewallCommand() string {
	n := a.network.Get()
	if cmd := strings.TrimSpace(n.Firewall.Command); cmd != "" {
		return cmd
	}
	port := n.Firewall.Port
	if port <= 0 {
		port = n.Port
	}
	if port <= 0 {
		port = 9890
	}
	return fmt.Sprintf("New-NetFirewallRule -DisplayName '祀音 Next - 局域网 API' -Direction Inbound -Action Allow -Protocol TCP -LocalPort %d -RemoteAddress LocalSubnet", port)
}

func (a *App) effectiveBotToken() string {
	if t := strings.TrimSpace(a.botToken.Get()); t != "" {
		return t
	}
	if t := strings.TrimSpace(a.profToken.Get()); t != "" {
		return t
	}
	return "<请点击上方第2步按钮生成专属Key>"
}

func (a *App) copyFieldRow(ctx *ui.Context, field, valueFnLabel string, valueFn func() string) {
	ui.Row().Style(s.Of(stQuietCard, s.Align(s.Center))).Children(func() {
		ui.Column().Style(s.Of(s.Grow(1), s.Gap(2))).Children(func() {
			ui.Text(field).Style(stSmall)
			ui.Text(valueFn).Style(stBold13)
		})
		ui.Button("复制").Label("复制 " + valueFnLabel).OnClick(func() {
			v := valueFn()
			ctx.WriteClipboard(v)
			a.notice.Set("已复制 " + field)
		})
	})
}

func (a *App) guideAstrBot(ctx *ui.Context) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
		ui.Text("操作路径：打开 AstrBot Web 面板 →「服务提供商」→「TTS 语音合成」→ 点击「+ 新增」→ 选择「OpenAI TTS」：").Style(stBody)
		a.copyFieldRow(ctx, "API Base URL（填到 Base URL 栏）", "AstrBot URL", func() string {
			return a.effectiveBotBaseURL() + "/v1"
		})
		a.copyFieldRow(ctx, "API Key（填到 API Key 栏）", "AstrBot Key", a.effectiveBotToken)
		a.copyFieldRow(ctx, "Model / Voice / 格式", "AstrBot Model", func() string {
			return "Model: siyin-v5turbo  |  Voice: si  |  Format: mp3（无 FFmpeg 时选 wav）"
		})
		ui.Text("也可以在 AstrBot 里选 GPT-SoVITS 提供商，地址填 " + a.effectiveBotBaseURL() + "/tts 并带上 Authorization: Bearer <Key>。").Style(stSmall)
	})
}

func (a *App) guideGrokBot(ctx *ui.Context) {
	snippet := func() string {
		return fmt.Sprintf(`TTS_ENABLED=true
TTS_PROVIDER=openai
OPENAI_TTS_BASE_URL=%s/v1
OPENAI_TTS_API_KEY=%s
OPENAI_TTS_MODEL=siyin-v5turbo
OPENAI_TTS_VOICE=si
OPENAI_TTS_FORMAT=mp3
OPENAI_TTS_SPEED=0.88`, a.effectiveBotBaseURL(), a.effectiveBotToken())
	}
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
		ui.Text("操作路径：打开 Grok Bot 的 `.env` 或语音配置，粘贴以下整段环境变量后重启 Bot：").Style(stBody)
		ui.Column().Style(stCodeBox).Children(func() {
			ui.Text(snippet).Style(stBody)
		})
		ui.Row().Style(stRowGap).Children(func() {
			ui.Button("一键复制整段 .env 配置").OnClick(func() {
				ctx.WriteClipboard(snippet())
				a.notice.Set("已复制 Grok Bot .env 配置")
			})
		})
	})
}

func (a *App) guideMuse(ctx *ui.Context) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
		ui.Text("Muse / Discord 语音 Bot 支持两种接入：整句 Opus（省流量）或 ElevenLabs 风格流式 PCM（超低延迟）。").Style(stBody)
		a.copyFieldRow(ctx, "OpenAI TTS 地址（推荐配 format=opus）", "Muse OpenAI URL", func() string {
			return a.effectiveBotBaseURL() + "/v1/audio/speech"
		})
		a.copyFieldRow(ctx, "ElevenLabs 兼容实时流式地址（Header: xi-api-key）", "Muse Stream URL", func() string {
			return a.effectiveBotBaseURL() + "/v1/text-to-speech/si/stream?output_format=pcm_24000"
		})
		a.copyFieldRow(ctx, "API Key", "Muse Key", a.effectiveBotToken)
	})
}

func (a *App) guideMCP(ctx *ui.Context) {
	snippet := func() string {
		return fmt.Sprintf(`{
  "mcpServers": {
    "gsv-tts": {
      "type": "http",
      "url": "%s/mcp",
      "headers": {
        "Authorization": "Bearer %s"
      }
    }
  }
}`, a.effectiveBotBaseURL(), a.effectiveBotToken())
	}
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
		ui.Text("把下面 JSON 粘贴到 Claude Desktop / Cursor / 支持 MCP 的 Agent 配置中，即可直接调用 tts_speak 等 7 个语音工具：").Style(stBody)
		ui.Column().Style(stCodeBox).Children(func() {
			ui.Text(snippet).Style(stBody)
		})
		ui.Row().Style(stRowGap).Children(func() {
			ui.Button("复制 Streamable HTTP MCP 配置").OnClick(func() {
				ctx.WriteClipboard(snippet())
				a.notice.Set("已复制 HTTP MCP 配置 JSON")
			})
			ui.Button("复制本机 stdio CLI 命令").OnClick(func() {
				ctx.WriteClipboard("siyin mcp")
				a.notice.Set("已复制命令：siyin mcp")
			})
		})
	})
}

func (a *App) guideMobile(ctx *ui.Context) {
	codeFn := func() string {
		return client.EncodeConnectCode("home-pc", a.effectiveBotBaseURL(), a.effectiveBotToken())
	}
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
		ui.Text("在手机（Android / iOS）或另一台电脑上打开 Siyin-Next →「接入 Bot」→ 展开底部高级设置 → 粘贴下方连接码即可一键配对：").Style(stBody)
		a.copyFieldRow(ctx, "跨端一键连接码（请先在第 2 步切到「局域网」并开启 9890）", "连接码", codeFn)
	})
}

func (a *App) buildAdvancedConnAndTokens(ctx *ui.Context) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12), s.Padding(8, 0, 0, 0))).Children(func() {
		ui.Divider()
		ui.Text("切换本客户端连接的服务端（支持粘贴 siyin:// 连接码）").Style(stBold13)
		ui.Row().Style(stRowGap).Children(func() {
			ui.TextInput(a.connectCode).Placeholder("粘贴 siyin://connect?... 连接码一键导入").Style(stGrow)
			ui.PrimaryButton("导入连接码").OnClick(func() {
				p, err := client.DecodeConnectCode(a.connectCode.Peek())
				if err != nil {
					a.notice.Set(err.Error())
					return
				}
				a.connectCode.Set("")
				a.applyProfile(ctx, p)
			})
		})
		ui.Row().Style(stRowGap).Children(func() {
			ui.For(a.profiles, func(p config.ClientProfile) string { return p.Name }, func(p config.ClientProfile) {
				ui.Button(p.Name).OnClick(func() { a.switchProfile(ctx, p) })
			})
		})
		ui.Row().Style(stRowGap).Children(func() {
			ui.TextInput(a.profName).Placeholder("名称").Style(s.Width(110))
			ui.TextInput(a.profURL).Placeholder("服务端 URL").Style(stGrow)
			ui.TextInput(a.profToken).Placeholder("Token").Style(stGrow)
			ui.Button("保存并切换").OnClick(func() {
				a.applyProfile(ctx, config.ClientProfile{
					Name:    strings.TrimSpace(a.profName.Peek()),
					BaseURL: strings.TrimRight(strings.TrimSpace(a.profURL.Peek()), "/"),
					Token:   strings.TrimSpace(a.profToken.Peek()),
					Voice:   "si",
				})
			})
		})

		ui.Show(func() bool { return a.status.Get().CanAdmin }, func() {
			ui.Divider()
			ui.Text("已签发的 API Token 列表（可随时吊销）").Style(stBold13)
			ui.For(a.tokens, func(t client.TokenSummary) string { return t.ID }, func(tok client.TokenSummary) {
				ui.Row().Style(stRowC).Children(func() {
					ui.Text(fmt.Sprintf("%s (%s)", tok.Name, tok.Role)).Style(s.Of(stBold13, s.Width(160)))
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
}
