package uiapp

import (
	"context"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"

	"github.com/VOfficial404/Siyin-Next/internal/client"
	"github.com/VOfficial404/Siyin-Next/internal/config"
	"github.com/egoist/mygo"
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
	ID      botTarget
	Name    string
	Tagline string
}

var botTargets = []botMeta{
	{botAstrBot, "AstrBot", "QQ / 微信 / TG 多平台机器人（OpenAI TTS / GPT-SoVITS）"},
	{botGrokBot, "Grok Bot", "云电脑本机 CPU（24/7 免穿透）或远端 GPU + Tailscale / MCP"},
	{botMuse, "Meta Muse", "云端安全虚拟机 AI Agent（SKILL.md + 远端 HTTP MCP）"},
	{botMCP, "Claude / Cursor", "本地 stdio 或远端 Streamable HTTP MCP 语音工具"},
	{botMobile, "手机 / 远程设备", "iOS / Android / 另一台电脑一键配对工作台"},
}

const (
	astrbotRPVoiceAddon = `【发语音附加规则（不改动既有人设与文风）】
1. 保持你原有的角色设定与文字回复不变，可继续保留 *动作* / （神态） 等旁白描写。
2. 仅在需要发出语音时，只把角色真正开口说的口语台词送入语音合成，跳过 *动作*、括号旁白、Markdown 与 Emoji。
3. 单条语音台词尽量控制在 1~3 句自然口语（约 15~120 字），善用逗号与省略号保留真实停顿感。`

	astrbotRPRegex = `(\*[^*]*\*|（[^）]*）|\([^)]*\)|【[^】]*】|\[[^\]]*\]|` + "`[^`]*`" + `)`

	cloudCPUInstallCmd = `curl -fsSL https://raw.githubusercontent.com/VOfficial404/Siyin-Next/main/scripts/setup-cloud-cpu.sh -o /tmp/setup-cloud-cpu.sh && bash /tmp/setup-cloud-cpu.sh --all`
)

// buildBotWizard renders a clean top-switcher + 2-column desktop layout (stacking on mobile)
// with equal-width controls, masked keys, and Everyday / Roleplay (RP) calling templates.
func (a *App) buildBotWizard(ctx *ui.Context, narrow bool) {
	ui.Column().Style(stColGap).Children(func() {
		// Top row: Target pills + Scenario toggle (日常助手 / 角色扮演 RP)
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(12), s.Wrap(true), s.Align(s.Center))).Children(func() {
			ui.Row().Style(s.Of(s.Gap(8), s.Wrap(true), s.Align(s.Center))).Children(func() {
				for _, bm := range botTargets {
					item := bm
					ui.Row().Style(s.Dynamic(func() s.Attr {
						if a.botChoice.Get() == item.ID {
							return stTabPillActive
						}
						return stTabPillIdle
					})).Role(ui.RoleButton).Focusable().Label(item.Name).OnClick(func() {
						a.botChoice.Set(item.ID)
						a.botModeIdx.Set(0)
						a.botTestMsg.Set("")
						if (item.ID == botGrokBot || item.ID == botMuse) && a.botScopeIdx.Peek() == 0 {
							a.botScopeIdx.Set(2)
						} else if item.ID == botMobile && a.botScopeIdx.Peek() == 0 {
							a.botScopeIdx.Set(1)
						}
					}).Children(func() {
						ui.Text(item.Name).Style(s.Dynamic(func() s.Attr {
							if a.botChoice.Get() == item.ID {
								return s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent))
							}
							return s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted))
						}))
					})
				}
			})

			ui.Spacer()

			ui.Show(func() bool { return a.botChoice.Get() != botMobile }, func() {
				ui.Box().Style(s.Width(216)).Children(func() {
					equalSegmented(a.botUseCaseIdx, "日常助手", "角色扮演 (RP)")
				})
			})
		})

		// Main 2-column split: Left = Connection & Key, Right = Ready-to-copy Config & RP Guide
		if narrow {
			a.buildBotLeftPanel(ctx)
			a.buildBotRightPanel(ctx)
		} else {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(16), s.Align(s.Start))).Children(func() {
				ui.Column().Style(s.Of(s.Width(356), s.Gap(12))).Children(func() {
					a.buildBotLeftPanel(ctx)
				})
				ui.Column().Style(stGrowZero).Children(func() {
					a.buildBotRightPanel(ctx)
				})
			})
		}
	})
}

func (a *App) buildBotLeftPanel(ctx *ui.Context) {
	ui.Column().Style(stPanel).Children(func() {
		// Section 1: Network reachability (Local / LAN / Tailscale & HTTPS Tunnel)
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
			ui.Text("运行位置与网络").Style(stH2)
			equalSegmented(a.botScopeIdx, "本机", "局域网", "远程隧道")

			ui.Show(func() bool { return a.botScopeIdx.Get() == 0 }, func() {
				ui.Text(func() string {
					return "使用本机回环地址 " + a.baseURLSig.Get() + "（仅本机进程可访问，适合本地 AstrBot / Claude Desktop）。"
				}).Style(stSmall)
			})

			ui.Show(func() bool { return a.botScopeIdx.Get() == 1 }, func() {
				a.buildBotLANControls(ctx)
			})

			ui.Show(func() bool { return a.botScopeIdx.Get() == 2 }, func() {
				a.buildBotTunnelControls(ctx)
			})
		})

		ui.Divider()

		// Section 2: Least-privilege Bot Key (masked by default)
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
			ui.Row().Style(stRowC).Children(func() {
				ui.Text("专属调用 Key").Style(s.Of(stH2, s.Grow(1)))
				ui.Button(func() string {
					if a.botRevealKey.Get() {
						return "隐藏明文"
					}
					return "显示明文"
				}).OnClick(func() {
					a.botRevealKey.Update(func(v bool) bool { return !v })
				})
			})
			ui.Text(func() string {
				tok := a.effectiveBotToken()
				if tok == "" || strings.HasPrefix(tok, "<") {
					return "尚未签发专属 Key（建议为每个 Bot 单独生成只读调用 Key）"
				}
				return "当前 Key：" + a.displayToken(tok)
			}).Style(stSmall)

			ui.Show(func() bool { return a.status.Get().CanAdmin },
				func() {
					ui.PrimaryButton(func() string {
						return "为 " + botTargets[a.botChoice.Get()].Name + " 生成专属 Key"
					}).Style(stFullW).OnClick(func() {
						name := botTargets[a.botChoice.Peek()].Name
						go func() {
							rec, err := a.getClient().CreateToken(context.Background(), name, config.RoleClient)
							ctx.Post(func() {
								if err != nil {
									a.notice.Set("生成 Key 失败：" + err.Error())
									return
								}
								a.botToken.Set(rec.Token)
								a.notice.Set("已为 " + name + " 签发只读调用 Key 并自动填入右侧配置")
							})
							a.refreshAsync(ctx)
						}()
					})
				},
				func() {
					ui.Text("当前为远程只读客户端，将复用当前连接 Token。").Style(stSmall)
				},
			)
		})

		ui.Divider()

		// Quiet pointer to the dedicated Settings page for profile switching & token revocation
		ui.Row().Style(stRowC).Children(func() {
			ui.Text("吊销旧 Key 或切换服务端？").Style(s.Of(stSmall, s.Grow(1)))
			ui.Button("前往设置").OnClick(func() { a.tab.Set(tabSettings) })
		})
	})
}

func (a *App) buildBotLANControls(ctx *ui.Context) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
		ui.Row().Style(stRowC).Children(func() {
			ui.Text(func() string {
				n := a.network.Get()
				if n.Enabled && n.Listening {
					return fmt.Sprintf("局域网已监听 :%d", n.Port)
				}
				return "局域网入口未开启"
			}).Style(s.Dynamic(func() s.Attr {
				n := a.network.Get()
				if n.Enabled && n.Listening {
					return s.Of(stSuccess, s.Grow(1))
				}
				return s.Of(stWarn, s.Grow(1))
			}))
			ui.Show(func() bool { return a.status.Get().CanAdmin }, func() {
				ui.TextInput(a.lanPortStr).Style(s.Width(68))
				ui.Button(func() string {
					if a.network.Get().Enabled {
						return "关闭"
					}
					return "开启局域网"
				}).OnClick(func() { a.toggleLANListener(ctx) })
			})
		})

		ui.Text(func() string {
			if ip, iface := a.detectPrivateLANIP(); ip != "" {
				return fmt.Sprintf("本机局域网 IP：%s（%s）", ip, iface)
			}
			return "未检测到私有局域网 IP，请检查网络连接"
		}).Style(stSmall)

		ui.Show(func() bool { return a.network.Get().Firewall.State != "unsupported" }, func() {
			ui.Divider()
			ui.Row().Style(stRowC).Children(func() {
				ui.Text(func() string {
					fw := a.network.Get().Firewall
					if fw.State == "allowed" || fw.Enabled {
						return "防火墙：已放行"
					}
					return "防火墙：未放行"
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
							return "移除规则"
						}
						return "一键配置防火墙"
					}).OnClick(func() { a.toggleWindowsFirewall(ctx) })
				})
				ui.Button(func() string {
					if a.botShowFwCmd.Get() {
						return "收起"
					}
					return "手动命令"
				}).OnClick(func() {
					a.botShowFwCmd.Update(func(v bool) bool { return !v })
				})
			})

			ui.Show(a.botShowFwCmd, func() {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
					ui.Column().Style(stCodeBox).Children(func() {
						ui.Text(a.effectiveFirewallCommand).Style(stSmall)
					})
					ui.Button("复制命令").Label("复制防火墙 PowerShell 命令").OnClick(func() {
						ctx.WriteClipboard(a.effectiveFirewallCommand())
						a.notice.Set("已复制管理员 PowerShell 防火墙放行命令")
					})
				})
			})
		})
	})
}

func (a *App) buildBotTunnelControls(ctx *ui.Context) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
		ui.Text("云端 Bot（Grok Bot / Meta Muse）无法访问 127.0.0.1，需填写 Tailscale IP 或公网 HTTPS 隧道地址：").Style(stSmall)
		ui.TextInput(a.botTunnelURL).Placeholder("如 https://tts.example.com 或 http://100.x.y.z:9890").Style(stFullW)

		ui.Show(func() bool {
			ip, _ := a.detectTailscaleIP()
			return ip != ""
		}, func() {
			ui.Row().Style(stRowC).Children(func() {
				ui.Text(func() string {
					ip, _ := a.detectTailscaleIP()
					return "检测到 Tailscale：" + ip
				}).Style(s.Of(stSuccess, s.Grow(1)))
				ui.Button("填入 Tailscale").OnClick(func() {
					ip, _ := a.detectTailscaleIP()
					port := a.network.Peek().Port
					if port <= 0 {
						port = 9890
					}
					if ip != "" {
						a.botTunnelURL.Set(fmt.Sprintf("http://%s:%d", ip, port))
					}
				})
			})
		})

		ui.Show(func() bool {
			return a.status.Get().CanAdmin && !a.network.Get().Enabled
		}, func() {
			ui.Row().Style(stRowC).Children(func() {
				ui.Text("走 Tailscale IP 直连需先开启局域网监听").Style(s.Of(stSmall, s.Grow(1)))
				ui.Button("开启监听").OnClick(func() { a.toggleLANListener(ctx) })
			})
		})

		ui.Row().Style(stRowC).Children(func() {
			ui.Text("还没有公网隧道？").Style(s.Of(stSmall, s.Grow(1)))
			ui.Button(func() string {
				if a.botShowTunnelCmd.Get() {
					return "收起穿透命令"
				}
				return "穿透命令"
			}).OnClick(func() {
				a.botShowTunnelCmd.Update(func(v bool) bool { return !v })
			})
		})

		ui.Show(a.botShowTunnelCmd, func() {
			cfCmd := "cloudflared tunnel --url " + a.baseURLSig.Get()
			tsCmd := "tailscale funnel 9881"
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
				ui.Column().Style(stCodeBox).Children(func() {
					ui.Text("Cloudflare 临时 HTTPS 隧道（零配置）：").Style(stSmall)
					ui.Text(cfCmd).Style(stBody)
				})
				ui.Row().Style(stRowGap).Children(func() {
					ui.Button("复制 cloudflared").OnClick(func() {
						ctx.WriteClipboard(cfCmd)
						a.notice.Set("已复制 cloudflared 隧道命令")
					})
					ui.Button("复制 tailscale funnel").OnClick(func() {
						ctx.WriteClipboard(tsCmd)
						a.notice.Set("已复制 tailscale funnel 命令")
					})
				})
			})
		})
	})
}

func (a *App) buildBotRightPanel(ctx *ui.Context) {
	ui.Column().Style(stPanel).Children(func() {
		ui.Row().Style(stRow12).Children(func() {
			ui.Column().Style(s.Of(s.Grow(1), s.Gap(2))).Children(func() {
				ui.Text(func() string {
					name := botTargets[a.botChoice.Get()].Name
					if a.botChoice.Get() != botMobile && a.botUseCaseIdx.Get() == 1 {
						return name + " · 角色扮演 (RP) 语音配置"
					}
					return name + " 接入配置"
				}).Style(stH1)
				ui.Text(func() string { return botTargets[a.botChoice.Get()].Tagline }).Style(stMuted)
			})
		})

		ui.Show(func() bool { return a.botChoice.Get() == botAstrBot }, func() { a.guideAstrBot(ctx) })
		ui.Show(func() bool { return a.botChoice.Get() == botGrokBot }, func() { a.guideGrokBot(ctx) })
		ui.Show(func() bool { return a.botChoice.Get() == botMuse }, func() { a.guideMuse(ctx) })
		ui.Show(func() bool { return a.botChoice.Get() == botMCP }, func() { a.guideMCP(ctx) })
		ui.Show(func() bool { return a.botChoice.Get() == botMobile }, func() { a.guideMobile(ctx) })

		ui.Divider()

		ui.Row().Style(stRow12).Children(func() {
			ui.Button("一键测试 Bot 接口连通性").OnClick(func() {
				u := a.effectiveBotBaseURL()
				tok := a.effectiveBotToken()
				a.botTestMsg.Set("正在测试 " + u + "/v1/models 与 /v1/health…")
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
}

func (a *App) toggleLANListener(ctx *ui.Context) {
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
				a.notice.Set(fmt.Sprintf("已开启局域网监听（端口 %d）", port))
			} else {
				a.notice.Set("已关闭局域网监听")
			}
		})
		a.refreshAsync(ctx)
	}()
}

func (a *App) toggleWindowsFirewall(ctx *ui.Context) {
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
}

func isTailscaleIP(addr string) bool {
	ip := net.ParseIP(strings.TrimSpace(addr))
	if ip == nil {
		return false
	}
	ip4 := ip.To4()
	if ip4 == nil {
		return false
	}
	return ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127
}

func (a *App) detectTailscaleIP() (string, string) {
	for _, info := range a.status.Get().LANIPs {
		if isTailscaleIP(info.Address) || strings.Contains(strings.ToLower(info.Interface), "tailscale") {
			return info.Address, info.Interface
		}
	}
	return "", ""
}

func (a *App) detectPrivateLANIP() (string, string) {
	for _, info := range a.status.Get().LANIPs {
		if !isTailscaleIP(info.Address) {
			return info.Address, info.Interface
		}
	}
	if ips := a.status.Get().LANIPs; len(ips) > 0 {
		return ips[0].Address, ips[0].Interface
	}
	return "", ""
}

func (a *App) effectiveBotBaseURL() string {
	switch a.botScopeIdx.Get() {
	case 1:
		port := a.network.Get().Port
		if port == 0 {
			port = 9890
		}
		if ip, _ := a.detectPrivateLANIP(); ip != "" {
			return fmt.Sprintf("http://%s:%d", ip, port)
		}
		return fmt.Sprintf("http://<你的电脑局域网IP>:%d", port)
	case 2:
		if custom := strings.TrimRight(strings.TrimSpace(a.botTunnelURL.Get()), "/"); custom != "" {
			return custom
		}
		if ip, _ := a.detectTailscaleIP(); ip != "" {
			port := a.network.Get().Port
			if port == 0 {
				port = 9890
			}
			return fmt.Sprintf("http://%s:%d", ip, port)
		}
		return "https://<你的隧道域名或Tailscale地址>"
	default:
		return a.baseURLSig.Get()
	}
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
	return "<请点击左侧生成专属Key>"
}

func (a *App) displayToken(tok string) string {
	if a.botRevealKey.Get() || strings.HasPrefix(tok, "<") || len(tok) <= 14 {
		return tok
	}
	return tok[:10] + "••••••••" + tok[len(tok)-4:]
}

func (a *App) copyKVRow(ctx *ui.Context, field, label string, rawFn func() string, isSecret bool) {
	ui.Row().Style(s.Of(stKVRow, s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border))).Children(func() {
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(field).Style(stSmall)
			ui.Text(func() string {
				v := rawFn()
				if isSecret {
					return a.displayToken(v)
				}
				return v
			}).Style(stBold13)
		})
		ui.Button("复制").Label("复制 " + label).OnClick(func() {
			ctx.WriteClipboard(rawFn())
			a.notice.Set("已复制 " + field)
		})
	})
}

func (a *App) saveSkillFile(ctx *ui.Context, defaultName, content string) {
	saveFn := a.saveDialog
	if saveFn == nil {
		saveFn = mygo.Dialog.Save
	}
	go func() {
		p, err := saveFn(mygo.SaveDialogOptions{
			Title:             "导出 SKILL.md 技能文件",
			DefaultPath:       defaultName,
			Filters:           []mygo.FileFilter{{Name: "Markdown Skill", Extensions: []string{"md"}}},
			CreateDirectories: true,
		})
		if err != nil {
			ctx.Post(func() { a.notice.Set("打开保存窗口失败：" + err.Error()) })
			return
		}
		if strings.TrimSpace(p) == "" {
			return
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			ctx.Post(func() { a.notice.Set("保存 SKILL.md 失败：" + err.Error()) })
			return
		}
		ctx.Post(func() { a.notice.Set("已导出技能文件：" + p) })
	}()
}

// guideAstrBot supports Everyday TTS setup + Roleplay (RP) prompt, stage-direction filter regex, and trigger presets.
func (a *App) guideAstrBot(ctx *ui.Context) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
		equalSegmented(a.botModeIdx, "OpenAI TTS（推荐）", "GPT-SoVITS / 插件")

		ui.Show(func() bool { return a.botModeIdx.Get() == 0 }, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
				ui.Text("打开 AstrBot WebUI →「配置」→「服务提供商」→「TTS」→ 新增「OpenAI TTS」（或 Universal TTS 插件）：").Style(stMuted)
				a.copyKVRow(ctx, "API Base URL", "AstrBot URL", func() string { return a.effectiveBotBaseURL() + "/v1" }, false)
				a.copyKVRow(ctx, "API Key", "AstrBot Key", a.effectiveBotToken, true)
				a.copyKVRow(ctx, "Model / Voice / Format", "AstrBot Params", func() string {
					return "Model: siyin-v5turbo  ·  Voice: si  ·  Format: mp3（无 FFmpeg 时选 wav）"
				}, false)
			})
		})

		ui.Show(func() bool { return a.botModeIdx.Get() == 1 }, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
				ui.Text("在 AstrBot 内置 GSV 提供商或 `astrbot_plugin_GPT_SoVITS` 插件中填写以下地址：").Style(stMuted)
				a.copyKVRow(ctx, "GPT-SoVITS v2 端点", "AstrBot GSV URL", func() string {
					return a.effectiveBotBaseURL() + "/tts"
				}, false)
				a.copyKVRow(ctx, "带 Token 参数 URL（供不支持 Header 的旧插件）", "AstrBot Token URL", func() string {
					return a.effectiveBotBaseURL() + "/tts?token=" + a.effectiveBotToken()
				}, true)
			})
		})

		// Roleplay (RP) non-intrusive voice-sending add-on for AstrBot
		ui.Show(func() bool { return a.botUseCaseIdx.Get() == 1 }, func() {
			ui.Divider()
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
				ui.Text("角色扮演 (RP) 发语音附加包（不改原有人设）").Style(stH2)
				ui.Text("无需改动你已有的人设 Prompt，仅在末尾追加以下发语音辅助规则（只朗读口语台词，跳过 *动作*/括号旁白）。推荐触发：私聊 prob=100 · 群聊 prob=35 · cooldown=5s · text_limit=180 · 语速 0.88x（低语 0.82 / 俏皮 0.95）。").Style(stSmall)
				a.copyKVRow(ctx, "可选：过滤 *动作* / （旁白）防念出正则（填进 TTS 插件过滤规则）", "AstrBot RP 正则", func() string {
					return astrbotRPRegex
				}, false)
				ui.Column().Style(stCodeBox).Children(func() {
					ui.Text("发语音附加规则（无需改动既有人设，仅在 System Prompt 末尾追加）：").Style(stSmall)
					ui.Text(astrbotRPVoiceAddon).Style(stSmall)
				})
				ui.Row().Style(stRowGap).Children(func() {
					ui.PrimaryButton("复制发语音附加规则").OnClick(func() {
						ctx.WriteClipboard(astrbotRPVoiceAddon)
						a.notice.Set("已复制 AstrBot 发语音附加规则（直接追加到既有人设末尾即可）")
					})
				})
			})
		})
	})
}

func (a *App) buildAgentSkillMarkdown(agentName string, roleplay, masked bool) string {
	base := a.effectiveBotBaseURL()
	tok := a.effectiveBotToken()
	if masked {
		tok = a.displayToken(tok)
	}
	if roleplay {
		return fmt.Sprintf("---\nname: siyin-voice-addon\ndescription: 纯发语音附加技能（不改原有人设与剧情）：配合你已有的 RP Prompt / Skill / MCP 使用，仅在需要发语音条时剥离 *动作*/（旁白）、按情绪选语速并以「祀 (si)」音色合成 MP3 发送。\n---\n\n# 祀音 (Siyin-Next) 纯发语音附加技能（%s · RP 共存版）\n\n> **非侵入式外挂**：本技能不改动你已有的人设 Prompt、剧情或已有 Skill，仅在需要发语音条时负责把角色口语台词转成 MP3 发送。\n\n触发发语音条时，仅需遵守以下语音辅助规范：\n\n1. **只朗读口语台词（台词与动作分离）**：保留你原有 RP 输出中的 `*动作*`、`（旁白）` 等描写，但传给 TTS 的 `input` **只能包含角色真正说出口的台词**，务必先跳过星号动作、括号旁白、Markdown 符号与 Emoji。\n2. **短句自然节奏**：单条语音台词控制在 15~120 字（1~3 句），用中文逗号、省略号和语气词保留真实停顿感。\n3. **可选：按情绪微调语速 (`speed`)**：\n   - 低语 / 认真 / 安慰：`0.82`\n   - 日常自然对话（祀默认推荐）：`0.88`\n   - 开心 / 撒娇 / 俏皮：`0.95`\n4. **在终端合成 MP3 语音条并发送**：\n\n```bash\ncurl -sS -X POST \"%s/v1/audio/speech\" \\\n  -H \"Authorization: Bearer %s\" \\\n  -H \"Content-Type: application/json\" \\\n  -d '{\"model\":\"siyin-v5turbo\",\"voice\":\"si\",\"response_format\":\"mp3\",\"speed\":0.88,\"input\":\"只填角色开口说的话，不要带动作括号\"}' \\\n  -o /tmp/siyin_rp_voice.mp3\n```\n\n5. 若使用 MCP，调用 `tts_speak(text=\"纯口语台词\", format=\"mp3\", speed_factor=0.88, return_audio=true)` 或用返回的 `audio_url` 拉取音频。\n6. 检查音频文件非空后作为语音消息发回聊天，切勿在回复中泄露 API Key。",
			agentName, base, tok)
	}
	return fmt.Sprintf("---\nname: siyin-voice\ndescription: 使用本地「祀音 (Siyin-Next)」GPT-SoVITS v5turbo 引擎以「祀 (si)」音色合成中文/中英混合语音消息。\n---\n\n# 祀音 (Siyin-Next) 语音合成技能（%s）\n\n当用户要求“用祀的声音说”、“发一条语音消息”或朗读回复时，按以下步骤生成音频并作为语音附件发送：\n\n1. 将要朗读的文本精简为自然口语（单次不超过 500 字，去掉 Markdown 符号）。\n2. 在你的电脑/虚拟机终端执行以下命令合成 MP3 语音文件：\n\n```bash\ncurl -sS -X POST \"%s/v1/audio/speech\" \\\n  -H \"Authorization: Bearer %s\" \\\n  -H \"Content-Type: application/json\" \\\n  -d '{\"model\":\"siyin-v5turbo\",\"voice\":\"si\",\"response_format\":\"mp3\",\"speed\":0.88,\"input\":\"这里填入要合成的中文或中英混合文本\"}' \\\n  -o /tmp/siyin_voice.mp3\n```\n\n3. 检查 `/tmp/siyin_voice.mp3` 文件非空后，直接作为语音消息/音频文件发回聊天。\n4. 若连接失败，先执行 `curl -sS -H \"Authorization: Bearer %s\" \"%s/v1/health\"` 确认本机祀音服务与隧道在线。",
		agentName, base, tok, tok, base)
}

func (a *App) buildRemoteMCPJSON(masked bool) string {
	tok := a.effectiveBotToken()
	if masked {
		tok = a.displayToken(tok)
	}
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
}`, a.effectiveBotBaseURL(), tok)
}

func (a *App) buildGrokLocalCPUSkillMarkdown(roleplay bool) string {
	if roleplay {
		return `---
name: siyin-voice-addon-cpu
description: Grok Bot 云电脑本机 CPU 纯发语音附加技能（24/7 免穿透，不改原有人设与剧情）：直连本机 127.0.0.1:9881，仅在需要发语音条时剥离 *动作*/（旁白）并以「祀 (si)」音色合成 MP3 发送。
---

# 祀音 (Siyin-Next) 云电脑本机 CPU 纯发语音附加技能（Grok Bot · RP 共存版）

> **非侵入式外挂**：本技能不改动你已有的人设 Prompt、剧情或已有 Skill，仅在需要发语音条时负责把角色口语台词转成 MP3 发送；直连运行在 Grok Bot 自身 Linux 云电脑内的 Siyin-Next CPU 服务（` + "`http://127.0.0.1:9881`" + `），无需公网隧道或 Tailscale，24/7 常驻不掉线。

1. **只朗读口语台词（台词与动作分离）**：保留你原有 RP 输出中的 ` + "`*动作*`" + `、` + "`（旁白）`" + ` 等描写，但传给 TTS 的 ` + "`input`" + ` **只能包含角色真正说出口的台词**，务必先跳过星号动作、括号旁白、Markdown 符号与 Emoji。
2. **短句适配 CPU 推理速度**：CPU 模式下 5 秒语音约需 15~40 秒，单条语音台词建议控制在 15~80 字（1~2 句），并务必带上 ` + "`--max-time 180`" + ` 防止超时。
3. **可选：按情绪微调语速 (` + "`speed`" + `)**：
   - 低语 / 认真 / 安慰：` + "`0.82`" + `
   - 日常自然对话（祀默认推荐）：` + "`0.88`" + `
   - 开心 / 撒娇 / 俏皮：` + "`0.95`" + `
4. **在云电脑本机终端合成 MP3 语音条并发送**：

` + "```bash" + `
TOKEN="${SIYIN_API_KEY:-${SIYIN_TOKEN:-$(cat "$HOME/.local/share/siyin-next/.bot_token" 2>/dev/null || echo '<填入云电脑启动时打印的Token>')}}"
curl -sS --max-time 180 -X POST "http://127.0.0.1:9881/v1/audio/speech" \
  -H "Authorization: Bearer ${TOKEN}" \
  -H "Content-Type: application/json" \
  -d '{"model":"siyin-v5turbo","voice":"si","response_format":"mp3","speed":0.88,"input":"只填角色开口说的话，不要带动作括号"}' \
  -o /tmp/siyin_rp_voice.mp3
` + "```" + `

5. 检查 ` + "`/tmp/siyin_rp_voice.mp3`" + ` 非空后直接作为语音消息发回聊天，切勿在回复中泄露 Token。
6. 若本机服务未启动，先执行 ` + "`curl -sS \"http://127.0.0.1:9881/v1/health\"`" + ` 或重新运行 ` + "`bash scripts/setup-cloud-cpu.sh`" + `。`
	}
	return `---
name: siyin-voice-cpu
description: Grok Bot 云电脑本机 CPU 语音技能（24/7 免穿透）：直连本机 127.0.0.1:9881 以「祀 (si)」音色合成中文/中英混合语音消息。
---

# 祀音 (Siyin-Next) 云电脑本机 CPU 语音技能（Grok Bot）

本技能直连运行在 Grok Bot 自身 Linux 云电脑内的 Siyin-Next CPU 服务（` + "`http://127.0.0.1:9881`" + `），无需公网隧道或 Tailscale，24/7 常驻不掉线。

1. 将要朗读的文本精简为自然口语（CPU 模式 5 秒语音约 15~40 秒，建议单次不超过 120 字，去掉 Markdown 符号）。
2. 在云电脑本机终端执行以下命令合成 MP3 语音文件（务必保留 ` + "`--max-time 180`" + `）：

` + "```bash" + `
TOKEN="${SIYIN_API_KEY:-${SIYIN_TOKEN:-$(cat "$HOME/.local/share/siyin-next/.bot_token" 2>/dev/null || echo '<填入云电脑启动时打印的Token>')}}"
curl -sS --max-time 180 -X POST "http://127.0.0.1:9881/v1/audio/speech" \
  -H "Authorization: Bearer ${TOKEN}" \
  -H "Content-Type: application/json" \
  -d '{"model":"siyin-v5turbo","voice":"si","response_format":"mp3","speed":0.88,"input":"这里填入要合成的中文或中英混合文本"}' \
  -o /tmp/siyin_voice.mp3
` + "```" + `

3. 检查 ` + "`/tmp/siyin_voice.mp3`" + ` 文件非空后，直接作为语音消息/音频附件发回聊天。
4. 若连接失败，先执行 ` + "`curl -sS \"http://127.0.0.1:9881/v1/health\"`" + ` 检查云电脑本机祀音服务状态，必要时重新运行 ` + "`bash scripts/setup-cloud-cpu.sh`" + `。`
}

func (a *App) guideGrokBot(ctx *ui.Context) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
		equalSegmented(a.botModeIdx, "云电脑本机 CPU", "远端 SKILL.md", "远端 MCP")

		ui.Show(func() bool { return a.botModeIdx.Get() == 0 }, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
				ui.Text("Google Colab 会定时回收算力；24/7 常驻 Grok Bot 可直接在自己的 Linux 云电脑本机跑 CPU 模式（零穿透、免配置 Tailscale，5 秒语音约 15~40 秒；若追求 <1 秒极速，请切到「远端 SKILL.md」连本机 GPU + Tailscale）。").Style(stMuted)

				ui.Column().Style(stCodeBox).Children(func() {
					ui.Text("1. 在 Grok Bot 云电脑终端一键安装并后台启动 CPU 模式（也可在克隆的仓库目录执行 bash scripts/setup-cloud-cpu.sh --all）：").Style(stSmall)
					ui.Text(cloudCPUInstallCmd).Style(stBody)
				})
				ui.Row().Style(stRowGap).Children(func() {
					ui.Button("复制一键安装命令").OnClick(func() {
						ctx.WriteClipboard(cloudCPUInstallCmd)
						a.notice.Set("已复制云电脑 CPU 一键安装命令（scripts/setup-cloud-cpu.sh --all）")
					})
					ui.Button("复制仓库本地命令").OnClick(func() {
						ctx.WriteClipboard("bash scripts/setup-cloud-cpu.sh --all")
						a.notice.Set("已复制 bash scripts/setup-cloud-cpu.sh --all")
					})
				})

				ui.Text(func() string {
					if a.botUseCaseIdx.Get() == 1 {
						return "2. 新建 Private Skill 粘贴下方「纯发语音附加 SKILL.md（RP 共存版）」：不改动你已有的人设 Prompt、剧情或已有 Skill，仅在需要发语音条时生效（直连 127.0.0.1:9881，已配 --max-time 180 与可选情绪语速）："
					}
					return "2. 在 Grok Bot 新建 Private Skill 粘贴下方「云电脑本机 CPU SKILL.md」（直连 127.0.0.1:9881，已配 --max-time 180）："
				}).Style(stMuted)
				ui.Column().Style(stCodeBox).Children(func() {
					ui.Text(func() string {
						return a.buildGrokLocalCPUSkillMarkdown(a.botUseCaseIdx.Get() == 1)
					}).Style(stSmall)
				})
				ui.Row().Style(stRowGap).Children(func() {
					ui.PrimaryButton(func() string {
						if a.botUseCaseIdx.Get() == 1 {
							return "复制本机 CPU RP SKILL.md"
						}
						return "复制本机 CPU SKILL.md"
					}).OnClick(func() {
						rp := a.botUseCaseIdx.Peek() == 1
						ctx.WriteClipboard(a.buildGrokLocalCPUSkillMarkdown(rp))
						a.notice.Set("已复制 Grok Bot 云电脑本机 CPU SKILL.md（127.0.0.1:9881）")
					})
					ui.Button("导出 SKILL.md").OnClick(func() {
						rp := a.botUseCaseIdx.Peek() == 1
						name := "SKILL-local-cpu.md"
						if rp {
							name = "SKILL-local-cpu-roleplay.md"
						}
						a.saveSkillFile(ctx, name, a.buildGrokLocalCPUSkillMarkdown(rp))
					})
				})
			})
		})

		ui.Show(func() bool { return a.botModeIdx.Get() == 1 }, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
				ui.Text("1. 在 Grok Bot「Settings → Computer → Tailscale」连入你的个人 Tailscale（或左侧填公网 HTTPS 隧道），直连本机 GPU 享受 <1 秒极速合成。").Style(stMuted)
				ui.Text(func() string {
					if a.botUseCaseIdx.Get() == 1 {
						return "2. 新建 Private Skill 粘贴下方「纯发语音附加 SKILL.md（RP 共存版）」：不改动你已有的人设 Prompt、剧情或已有 Skill，仅在需要发语音条时把口语台词转成 MP3 发送："
					}
					return "2. 在 Grok Bot 新建 Private Skill（或直接发给 Bot 让它保存为技能）："
				}).Style(stMuted)
				ui.Column().Style(stCodeBox).Children(func() {
					ui.Text(func() string {
						return a.buildAgentSkillMarkdown("Grok Bot", a.botUseCaseIdx.Get() == 1, !a.botRevealKey.Get())
					}).Style(stSmall)
				})
				ui.Row().Style(stRowGap).Children(func() {
					ui.PrimaryButton(func() string {
						if a.botUseCaseIdx.Get() == 1 {
							return "复制 RP SKILL.md"
						}
						return "复制 SKILL.md"
					}).OnClick(func() {
						rp := a.botUseCaseIdx.Peek() == 1
						ctx.WriteClipboard(a.buildAgentSkillMarkdown("Grok Bot", rp, false))
						a.notice.Set("已复制 Grok Bot 专属 SKILL.md（含真实地址与 Key）")
					})
					ui.Button("导出 SKILL.md").OnClick(func() {
						rp := a.botUseCaseIdx.Peek() == 1
						name := "SKILL.md"
						if rp {
							name = "SKILL-roleplay.md"
						}
						a.saveSkillFile(ctx, name, a.buildAgentSkillMarkdown("Grok Bot", rp, false))
					})
				})
			})
		})

		ui.Show(func() bool { return a.botModeIdx.Get() == 2 }, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
				ui.Text(func() string {
					if a.botUseCaseIdx.Get() == 1 {
						return "在 Grok Bot 中通过「Connect apps」添加自定义 Streamable HTTP MCP。不改动你已有的人设 Prompt / Skill，仅在需要发语音条时把剥离 `*动作*`/`（旁白）` 后的纯口语台词传给 `tts_speak(format=\"mp3\", speed_factor=0.88, return_audio=true)`（可选语速：低语 0.82 / 日常 0.88 / 俏皮 0.95）："
					}
					return "在 Grok Bot 中通过「Connect apps」添加自定义 Streamable HTTP MCP。调用 `tts_speak` 可传 `format: \"mp3\"` 与 `return_audio: true` 直接拿标准音频块："
				}).Style(stMuted)
				a.copyKVRow(ctx, "MCP Endpoint URL", "Grok MCP URL", func() string { return a.effectiveBotBaseURL() + "/mcp" }, false)
				a.copyKVRow(ctx, "Authorization Header", "Grok MCP Auth", func() string { return "Bearer " + a.effectiveBotToken() }, true)
				ui.Column().Style(stCodeBox).Children(func() {
					ui.Text(func() string { return a.buildRemoteMCPJSON(!a.botRevealKey.Get()) }).Style(stSmall)
				})
				ui.Row().Style(stRowGap).Children(func() {
					ui.PrimaryButton("复制 MCP JSON").OnClick(func() {
						ctx.WriteClipboard(a.buildRemoteMCPJSON(false))
						a.notice.Set("已复制 Grok Bot HTTP MCP 配置")
					})
				})
			})
		})
	})
}

func (a *App) guideMuse(ctx *ui.Context) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
		equalSegmented(a.botModeIdx, "SKILL.md 技能（推荐）", "远端 HTTP MCP 连接器")

		ui.Show(func() bool { return a.botModeIdx.Get() == 0 }, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
				ui.Text("1. Meta Muse 运行在云端 Secure VM，请先在左侧「远程隧道」填入公网 HTTPS 隧道地址（推荐 cloudflared）。").Style(stMuted)
				ui.Text(func() string {
					if a.botUseCaseIdx.Get() == 1 {
						return "2. 将下方「纯发语音附加 SKILL.md（RP 共存版）」导入 Muse Skills：不改动你已有的人设 Prompt、剧情或已有 Skill，仅在需要发语音条时把口语台词转成 MP3 发送："
					}
					return "2. 将下方标准 Agent Skill（SKILL.md）导入 Muse Skills 或 Muse Code："
				}).Style(stMuted)
				ui.Column().Style(stCodeBox).Children(func() {
					ui.Text(func() string {
						return a.buildAgentSkillMarkdown("Meta Muse", a.botUseCaseIdx.Get() == 1, !a.botRevealKey.Get())
					}).Style(stSmall)
				})
				ui.Row().Style(stRowGap).Children(func() {
					ui.PrimaryButton(func() string {
						if a.botUseCaseIdx.Get() == 1 {
							return "复制 RP SKILL.md"
						}
						return "复制 SKILL.md"
					}).OnClick(func() {
						rp := a.botUseCaseIdx.Peek() == 1
						ctx.WriteClipboard(a.buildAgentSkillMarkdown("Meta Muse", rp, false))
						a.notice.Set("已复制 Meta Muse 专属 SKILL.md（含真实地址与 Key）")
					})
					ui.Button("导出 SKILL.md").OnClick(func() {
						rp := a.botUseCaseIdx.Peek() == 1
						name := "SKILL.md"
						if rp {
							name = "SKILL-roleplay.md"
						}
						a.saveSkillFile(ctx, name, a.buildAgentSkillMarkdown("Meta Muse", rp, false))
					})
				})
			})
		})

		ui.Show(func() bool { return a.botModeIdx.Get() == 1 }, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
				ui.Text(func() string {
					if a.botUseCaseIdx.Get() == 1 {
						return "在 Meta Muse / Muse Code 中配置远端 Streamable HTTP MCP。不改动你已有的人设 Prompt / Skill，仅在需要发语音条时把剥离 `*动作*`/`（旁白）` 后的纯口语台词传给 `tts_speak(format=\"mp3\", speed_factor=0.88, return_audio=true)`（可选语速：0.82 / 0.88 / 0.95）："
					}
					return "在 Meta Muse / Muse Code 中配置远端 Streamable HTTP MCP。调用 `tts_speak` 支持 `return_audio: true` 与鉴权 `audio_url` 下载："
				}).Style(stMuted)
				a.copyKVRow(ctx, "MCP Endpoint URL", "Muse MCP URL", func() string { return a.effectiveBotBaseURL() + "/mcp" }, false)
				a.copyKVRow(ctx, "Authorization Header", "Muse MCP Auth", func() string { return "Bearer " + a.effectiveBotToken() }, true)
				ui.Column().Style(stCodeBox).Children(func() {
					ui.Text(func() string { return a.buildRemoteMCPJSON(!a.botRevealKey.Get()) }).Style(stSmall)
				})
				ui.Row().Style(stRowGap).Children(func() {
					ui.PrimaryButton("复制 MCP JSON").OnClick(func() {
						ctx.WriteClipboard(a.buildRemoteMCPJSON(false))
						a.notice.Set("已复制 Meta Muse HTTP MCP 配置")
					})
				})
			})
		})
	})
}

func (a *App) guideMCP(ctx *ui.Context) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
		ui.Text("粘贴到 Claude Desktop / Cursor / Antigravity 的 MCP 配置中，可直接调用 `tts_speak` 等 7 个语音工具（支持 `format` 与 `return_audio`）：").Style(stMuted)
		ui.Column().Style(stCodeBox).Children(func() {
			ui.Text(func() string { return a.buildRemoteMCPJSON(!a.botRevealKey.Get()) }).Style(stSmall)
		})
		ui.Show(func() bool { return a.botUseCaseIdx.Get() == 1 }, func() {
			ui.Text("RP 发语音附加提示：无需改动你已有的人设 Prompt / Skill，仅在需要发语音条时把剥离 `*动作*` 与 `（旁白）` 后的纯口语台词传入 `tts_speak(text=..., format=\"mp3\", speed_factor=0.88)`（可选语速：0.82 / 0.88 / 0.95）。").Style(stSmall)
		})
		ui.Row().Style(stRowGap).Children(func() {
			ui.PrimaryButton("复制 Streamable HTTP MCP 配置").OnClick(func() {
				ctx.WriteClipboard(a.buildRemoteMCPJSON(false))
				a.notice.Set("已复制 HTTP MCP 配置 JSON")
			})
			ui.Button("复制本机 stdio 命令").OnClick(func() {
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
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
		ui.Text("在手机（Android / iOS）或另一台电脑上打开 Siyin-Next →「设置」→「服务端连接与安全密钥」→ 粘贴下方连接码一键配对：").Style(stMuted)
		a.copyKVRow(ctx, "跨端一键连接码（请先在左侧切到局域网或隧道）", "连接码", codeFn, true)
	})
}
