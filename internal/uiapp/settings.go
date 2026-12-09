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

// buildSettings consolidates all global preferences into 4 calm sections:
// 1. 外观主题  2. 引擎、模型与上游同步  3. 默认合成参数  4. 服务端连接与安全密钥
func (a *App) buildSettings(ctx *ui.Context) {
	ui.Column().Style(stColGap).Children(func() {
		// ================================================================
		// 1. Appearance & Theme
		// ================================================================
		ui.Column().Style(stPanel).Children(func() {
			ui.Row().Style(stRow12).Children(func() {
				ui.Column().Style(s.Of(s.Grow(1), s.Gap(2))).Children(func() {
					ui.Text("外观与主题").Style(stH2)
					ui.Text("默认跟随操作系统自动切换深浅色，也可手动固定外观。").Style(stSmall)
				})
				ui.Box().Style(s.Width(260)).Children(func() {
					equalSegmented(a.themeMode, "跟随系统", "浅色", "深色")
				})
			})
		})

		// ================================================================
		// 2. Engine, Models & Upstream Sync
		// ================================================================
		ui.Show(func() bool { return a.status.Get().CanAdmin }, func() {
			ui.Column().Style(stPanel).Children(func() {
				ui.Row().Style(stRow12).Children(func() {
					ui.Column().Style(s.Of(s.Grow(1), s.Gap(2))).Children(func() {
						ui.Text("引擎、模型与上游同步").Style(stH2)
						ui.Text(func() string {
							st := a.status.Get()
							if st.Install.Active && st.Install.Message != "" {
								return st.Install.Message
							}
							if st.EngineOK {
								return "本地推理引擎运行中（Arutoria2024/Siyin 上游音色与运行时）"
							}
							if st.RuntimeReady {
								return "已检测到本地引擎与模型，随时可启动推理服务。"
							}
							return "尚未安装本地引擎与模型（约 2.8 GB），支持断点续传或挂载已有祀音目录。"
						}).Style(stSmall)
					})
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

				ui.Row().Style(stRowC).Children(func() {
					ui.Text("下载镜像 / 代理").Style(s.Of(stSmall, s.Width(104)))
					ui.TextInput(a.installMirrorOrProxy).Placeholder("可选镜像前缀或代理，如 https://ghfast.top/ 或 http://127.0.0.1:7890").Style(stGrow)
				})

				ui.Show(func() bool { return a.status.Get().Install.Active }, func() {
					ui.Meter(func() float64 {
						return a.status.Get().Install.Percent / 100.0
					}, 0, 1, nil).Style(stFullW)
				})

				ui.Divider()

				ui.Row().Style(stRow12).Children(func() {
					ui.Column().Style(s.Of(s.Grow(1), s.Gap(2))).Children(func() {
						ui.Text("上游追踪（Arutoria2024/Siyin）").Style(stBold13)
						ui.Text(func() string {
							u := a.upstream.Get()
							if u.Error != "" {
								return "检查失败：" + u.Error
							}
							if u.LatestCommit == "" {
								return "追踪上游音色清单与文本侧车更新，同步时始终保留本机 Token。"
							}
							cur, lat := u.CurrentCommit, u.LatestCommit
							if len(cur) > 7 {
								cur = cur[:7]
							}
							if len(lat) > 7 {
								lat = lat[:7]
							}
							if u.HasUpdate {
								return fmt.Sprintf("发现上游更新：%s (%s) → %s (%s) · %s", u.CurrentTag, cur, u.LatestTag, lat, u.CommitMessage)
							}
							return fmt.Sprintf("已与上游保持同步：%s (%s)", u.CurrentTag, cur)
						}).Style(stSmall)
					})
					ui.Row().Style(stRowGap).Children(func() {
						ui.Button("检查更新").OnClick(func() {
							a.notice.Set("正在查询 GitHub 上游 Arutoria2024/Siyin…")
							go func() {
								st, err := a.getClient().CheckUpstream(context.Background())
								ctx.Post(func() {
									if err != nil {
										a.notice.Set("检查上游失败：" + err.Error())
										return
									}
									a.upstream.Set(st)
									if st.HasUpdate {
										a.notice.Set("发现上游新版本 " + st.LatestTag + "，可点击「一键同步」")
									} else {
										a.notice.Set("当前已是上游最新版本")
									}
								})
							}()
						})
						ui.Button("一键同步").OnClick(func() {
							a.notice.Set("正在拉取上游 sidecar 与音色清单（保留本机 Token）…")
							go func() {
								res, err := a.getClient().SyncUpstream(context.Background())
								ctx.Post(func() {
									if err != nil {
										a.notice.Set("同步失败：" + err.Error())
										return
									}
									a.notice.Set(fmt.Sprintf("上游同步完成（新增音色 %d 个，已更新 %d 项）", res.VoicesAdded, len(res.CopiedPaths)))
								})
								a.refreshAsync(ctx)
							}()
						})
						ui.Button("扫描音色").OnClick(func() {
							go func() {
								added, voices, err := a.getClient().RescanVoices(context.Background())
								ctx.Post(func() {
									if err != nil {
										a.notice.Set("扫描失败：" + err.Error())
										return
									}
									if len(voices) > 0 {
										a.voices.Set(voices)
									}
									a.notice.Set(fmt.Sprintf("音色扫描完成：新增 %d 个，当前共 %d 个", added, len(voices)))
								})
							}()
						})
					})
				})
			})
		})

		// ================================================================
		// 3. Default Synthesis Parameters (Hot-reloaded to siyin.json)
		// ================================================================
		ui.Show(func() bool { return a.status.Get().CanAdmin }, func() {
			ui.Column().Style(stPanel).Children(func() {
				ui.Row().Style(stRow12).Children(func() {
					ui.Column().Style(s.Of(s.Grow(1), s.Gap(2))).Children(func() {
						ui.Text("默认合成参数").Style(stH2)
						ui.Text("保存后热生效至本地网关与所有 Bot/MCP 默认调用。").Style(stSmall)
					})
					ui.Button("保存默认参数").OnClick(func() {
						args := map[string]any{}
						if v, err := strconv.ParseFloat(strings.TrimSpace(a.defSpeedStr.Peek()), 64); err == nil && v >= 0.1 && v <= 4.0 {
							args["speed_factor"] = v
						}
						if v, err := strconv.Atoi(strings.TrimSpace(a.defStepsStr.Peek())); err == nil && v >= 1 && v <= 48 {
							args["sample_steps"] = v
						}
						if v, err := strconv.Atoi(strings.TrimSpace(a.defPauseStr.Peek())); err == nil && v >= 0 && v <= 5000 {
							args["segment_pause_ms"] = v
						}
						if len(args) == 0 {
							a.notice.Set("请输入有效的数值范围（语速 0.1~4.0，步数 1~48，停顿 0~5000 ms）")
							return
						}
						go func() {
							_, err := a.getClient().SetParams(context.Background(), args)
							ctx.Post(func() {
								if err != nil {
									a.notice.Set("保存参数失败：" + err.Error())
								} else {
									a.notice.Set("已保存并热重载默认合成参数")
								}
							})
							a.refreshAsync(ctx)
						}()
					})
				})

				ui.Row().Style(stRow12).Children(func() {
					ui.Column().Style(s.Of(s.Grow(1), s.Gap(4))).Children(func() {
						ui.Text("默认语速（推荐 0.88）").Style(stSmall)
						ui.TextInput(a.defSpeedStr).Placeholder("0.88").Style(stFullW)
					})
					ui.Column().Style(s.Of(s.Grow(1), s.Gap(4))).Children(func() {
						ui.Text("采样步数 sample_steps（默认 4）").Style(stSmall)
						ui.TextInput(a.defStepsStr).Placeholder("4").Style(stFullW)
					})
					ui.Column().Style(s.Of(s.Grow(1), s.Gap(4))).Children(func() {
						ui.Text("长文段间停顿 ms（默认 180）").Style(stSmall)
						ui.TextInput(a.defPauseStr).Placeholder("180").Style(stFullW)
					})
				})
			})
		})

		// ================================================================
		// 4. Server Profiles & API Token Management
		// ================================================================
		ui.Column().Style(stPanel).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text("服务端连接与安全密钥").Style(stH2)
				ui.Text("支持粘贴 siyin:// 连接码切换远程主机，管理员可在此查看并吊销已签发的 Bot Key。").Style(stSmall)
			})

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

			ui.Row().Style(s.Of(stRowGap, s.Wrap(true))).Children(func() {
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
				ui.Text("已签发的 API Token").Style(stBold13)
				ui.For(a.tokens, func(t client.TokenSummary) string { return t.ID }, func(tok client.TokenSummary) {
					ui.Row().Style(s.Of(stKVRow, s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border))).Children(func() {
						ui.Text(fmt.Sprintf("%s (%s)", tok.Name, tok.Role)).Style(s.Of(stBold13, s.Width(180)))
						ui.Text(tok.Preview).Style(s.Of(stSmall, s.Grow(1)))
						if tok.Revoked {
							ui.Text("已吊销").Style(stSmall)
						} else if tok.ID != "primary" {
							ui.Button("吊销").OnClick(func() {
								go func(id string) {
									err := a.getClient().RevokeToken(context.Background(), id)
									ctx.Post(func() {
										if err != nil {
											a.notice.Set("吊销失败：" + err.Error())
										} else {
											a.notice.Set("已吊销 Token：" + id)
										}
									})
									a.refreshAsync(ctx)
								}(tok.ID)
							})
						} else {
							ui.Text("主密钥").Style(stSmall)
						}
					})
				})
			})
		})
	})
}
