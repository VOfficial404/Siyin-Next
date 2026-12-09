package uiapp

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/VOfficial404/Siyin-Next/internal/api"
	"github.com/VOfficial404/Siyin-Next/internal/client"
	"github.com/VOfficial404/Siyin-Next/internal/config"
	"github.com/VOfficial404/Siyin-Next/internal/version"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// buildSettings consolidates global preferences into compact, breathable sections:
// 1. 外观与主题  2. 应用版本与 GitHub 更新  3. 引擎、模型与上游同步
// 4. 默认合成参数  5. 服务端连接与安全密钥  6. 关于与致谢
func (a *App) buildSettings(ctx *ui.Context) {
	ui.Column().Style(stSettingsCol).Children(func() {
		// ================================================================
		// 1. Appearance & Theme
		// ================================================================
		ui.Column().Style(stSettingsPanel).Children(func() {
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
		// 2. App Version & GitHub Release Update
		// ================================================================
		a.buildAppUpdateCard(ctx)

		// ================================================================
		// 3. Engine, Models & Upstream Sync
		// ================================================================
		ui.Show(func() bool { return a.status.Get().CanAdmin }, func() {
			ui.Column().Style(stSettingsPanel).Children(func() {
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
		// 4. Default Synthesis Parameters (Hot-reloaded to siyin.json)
		// ================================================================
		ui.Show(func() bool { return a.status.Get().CanAdmin }, func() {
			ui.Column().Style(stSettingsPanel).Children(func() {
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
		// 5. Server Profiles & API Token Management
		// ================================================================
		ui.Column().Style(stSettingsPanel).Children(func() {
			ui.Row().Style(stRow12).Children(func() {
				ui.Column().Style(s.Of(s.Grow(1), s.Gap(2))).Children(func() {
					ui.Text("服务端连接与安全密钥").Style(stH2)
					ui.Text("粘贴 siyin:// 连接码或切换已保存主机；Token 默认脱敏展示，不暴露明文。").Style(stSmall)
				})
				ui.Button(func() string {
					if a.showManualProfile.Get() {
						return "收起手动配置"
					}
					return "手动添加 / 编辑服务端"
				}).OnClick(func() {
					a.showManualProfile.Update(func(v bool) bool { return !v })
				})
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

			// Compact selectable saved server profile rows with masked token preview
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
				ui.For(a.profiles, func(p config.ClientProfile) string { return p.Name }, func(p config.ClientProfile) {
					prof := p
					ui.Row().Style(s.Dynamic(func() s.Attr {
						if a.activePf.Get() == prof.Name {
							return stProfileRowActive
						}
						return stProfileRowIdle
					})).Role(ui.RoleButton).Focusable().Label("切换服务端 " + prof.Name).OnClick(func() {
						a.switchProfile(ctx, prof)
					}).Children(func() {
						ui.Text(prof.Name).Style(s.Of(stBold13, s.Width(92)))
						ui.Text(prof.BaseURL).Style(s.Of(stSmall, s.Grow(1)))
						ui.Text(maskTokenPreview(prof.Token)).Style(stSmall)
						ui.Show(func() bool { return a.activePf.Get() == prof.Name }, func() {
							ui.Text("当前").Style(stAccent)
						})
					})
				})
			})

			// Raw manual profile form is hidden by default so plaintext tokens stay private
			ui.Show(a.showManualProfile, func() {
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
						a.showManualProfile.Set(false)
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

		// ================================================================
		// 6. About & Upstream Attribution
		// ================================================================
		ui.Column().Style(stSettingsPanel).Children(func() {
			ui.Row().Style(stRow12).Children(func() {
				ui.Text("关于与致谢").Style(s.Of(stH2, s.Grow(1)))
				ui.Button("访问原项目 Arutoria2024/Siyin").OnClick(func() {
					const upstreamURL = "https://github.com/Arutoria2024/Siyin"
					ctx.OpenURLThen(upstreamURL, func(err error) {
						if err != nil {
							ctx.WriteClipboard(upstreamURL)
							a.notice.Set("已复制原项目链接（请粘贴到浏览器打开）：" + upstreamURL)
							return
						}
						a.notice.Set("已在浏览器中打开原项目：" + upstreamURL)
					})
				})
			})
			ui.Text("本项目为 Arutoria2024/Siyin 的非官方客户端与网关二改版。特别致谢原作者在「祀 (si)」音色微调、参考音频筛选与后处理调优上的付出，以及 gsv.cpp、GPT-SoVITS 与 MyGo 开源社区。").Style(stSmall)
		})
	})
}

func (a *App) buildAppUpdateCard(ctx *ui.Context) {
	currentVersion := func() string {
		st := a.status.Get()
		if v := strings.TrimSpace(st.AppVersion); v != "" {
			return v
		}
		if v := strings.TrimSpace(st.AppUpdate.CurrentVersion); v != "" {
			return v
		}
		return "dev"
	}

	lockedRepo := func(peek bool) string {
		var upd api.AppUpdateStatus
		if peek {
			upd = a.status.Peek().AppUpdate
		} else {
			upd = a.status.Get().AppUpdate
		}
		if r := strings.TrimSpace(upd.Repo); r != "" {
			return r
		}
		return version.Repo
	}

	releaseURL := func() string {
		upd := a.status.Peek().AppUpdate
		if u := strings.TrimSpace(upd.ReleaseURL); u != "" {
			return u
		}
		return "https://github.com/" + lockedRepo(true) + "/releases"
	}

	ui.Column().Style(stSettingsPanel).Children(func() {
		ui.Row().Style(stRow12).Children(func() {
			ui.Column().Style(s.Of(s.Grow(1), s.Gap(3))).Children(func() {
				ui.Row().Style(stRowC).Children(func() {
					ui.Text("应用版本与 GitHub 更新").Style(stH2)
					ui.Text(func() string { return "当前 " + currentVersion() }).Style(stSmall)
					ui.Show(func() bool {
						upd := a.status.Get().AppUpdate
						return upd.HasUpdate && strings.TrimSpace(upd.LatestVersion) != ""
					}, func() {
						ui.Row().Style(s.Of(
							s.Padding(2, 8), s.Radius(99), s.Gap(4), s.Align(s.Center),
							s.Background(s.Palette.Background),
							s.BorderWidth(1), s.BorderColor(s.Palette.Accent),
						)).Children(func() {
							ui.Icon(svgUpdate).Style(s.Of(s.Width(12), s.Height(12), s.TextColor(s.Palette.Accent)))
							ui.Text(func() string {
								upd := a.status.Get().AppUpdate
								if upd.Ignored {
									return "最新 " + upd.LatestVersion + "（已忽略）"
								}
								return "新版本 " + upd.LatestVersion
							}).Style(stAccent)
						})
					})
				})
				ui.Text(func() string {
					upd := a.status.Get().AppUpdate
					if upd.Error != "" {
						return "检查失败：" + upd.Error
					}
					if upd.HasUpdate && upd.LatestVersion != "" {
						if upd.Ignored {
							return fmt.Sprintf("发现新版本 %s（已设为忽略提醒），可随时前往 GitHub 下载更新。", upd.LatestVersion)
						}
						return fmt.Sprintf("GitHub 发布页有新版本 %s 可用（当前 %s）。", upd.LatestVersion, currentVersion())
					}
					if upd.LatestVersion != "" {
						return fmt.Sprintf("当前已是最新版本（GitHub 最新：%s）。", upd.LatestVersion)
					}
					return "温和检查 GitHub Releases 新版本，绝不强制弹窗或静默覆盖安装。"
				}).Style(stSmall)
			})

			ui.Row().Style(stRowGap).Children(func() {
				ui.Button(func() string {
					if a.updateChecking.Get() {
						return "检查中…"
					}
					return "检查新版本"
				}).Disabled(a.updateChecking).OnClick(func() {
					a.updateChecking.Set(true)
					a.notice.Set("正在检查 GitHub 最新版本…")
					go func() {
						var upd api.AppUpdateStatus
						var err error
						if a.status.Peek().CanAdmin {
							upd, err = a.getClient().CheckAppUpdate(context.Background())
						} else {
							upd, err = a.getClient().GetAppUpdate(context.Background())
						}
						ctx.Post(func() {
							a.updateChecking.Set(false)
							if err != nil {
								a.notice.Set("检查新版本失败：" + err.Error())
								return
							}
							a.applyAppUpdate(upd)
							if upd.Error != "" {
								a.notice.Set("检查新版本失败：" + upd.Error)
							} else if upd.HasUpdate {
								a.notice.Set("发现新版本 " + upd.LatestVersion + "，可前往 GitHub 下载")
							} else {
								a.notice.Set("当前已是最新版本 " + currentVersion())
							}
						})
					}()
				})

				ui.Show(func() bool {
					upd := a.status.Get().AppUpdate
					return upd.HasUpdate || strings.TrimSpace(upd.ReleaseURL) != "" || lockedRepo(false) != ""
				}, func() {
					ui.Show(func() bool { return a.status.Get().AppUpdate.HasUpdate },
						func() {
							ui.PrimaryButton("前往 GitHub 下载").OnClick(func() {
								a.openReleaseURL(ctx, releaseURL())
							})
						},
						func() {
							ui.Button("前往 GitHub 下载").OnClick(func() {
								a.openReleaseURL(ctx, releaseURL())
							})
						},
					)
				})

				ui.Show(func() bool {
					st := a.status.Get()
					return st.CanAdmin && st.AppUpdate.HasUpdate && !st.AppUpdate.Ignored && strings.TrimSpace(st.AppUpdate.LatestVersion) != ""
				}, func() {
					ui.Button("忽略此版本").OnClick(func() {
						ver := strings.TrimSpace(a.status.Peek().AppUpdate.LatestVersion)
						go func() {
							upd, err := a.getClient().SetUpdateConfig(context.Background(), api.UpdateConfigRequest{
								IgnoredVersion: &ver,
							})
							ctx.Post(func() {
								if err != nil {
									a.notice.Set("忽略版本失败：" + err.Error())
									return
								}
								a.applyAppUpdate(upd)
								a.notice.Set("已忽略版本 " + ver + " 的提醒")
							})
						}()
					})
				})

				ui.Show(func() bool {
					st := a.status.Get()
					return st.CanAdmin && st.AppUpdate.Ignored
				}, func() {
					ui.Button("取消忽略").OnClick(func() {
						empty := ""
						go func() {
							upd, err := a.getClient().SetUpdateConfig(context.Background(), api.UpdateConfigRequest{
								IgnoredVersion: &empty,
							})
							ctx.Post(func() {
								if err != nil {
									a.notice.Set("恢复提醒失败：" + err.Error())
									return
								}
								a.applyAppUpdate(upd)
								a.notice.Set("已恢复新版本提醒")
							})
						}()
					})
				})
			})
		})

		// Optional release notes excerpt when an update is available
		ui.Show(func() bool {
			upd := a.status.Get().AppUpdate
			return upd.HasUpdate && strings.TrimSpace(upd.ReleaseNotes) != ""
		}, func() {
			ui.Column().Style(stCodeBox).Children(func() {
				ui.Text("更新摘要").Style(stSmall)
				ui.Text(func() string {
					return trimReleaseNotes(a.status.Get().AppUpdate.ReleaseNotes, 220)
				}).Style(stMuted)
			})
		})

		// Locked official GitHub repository (strictly read-only)
		ui.Text(func() string {
			return "更新源：" + lockedRepo(false) + "（固定官方源）"
		}).Style(stSmall)
	})
}

func (a *App) applyAppUpdate(upd api.AppUpdateStatus) {
	st := a.status.Peek()
	st.AppUpdate = upd
	if upd.CurrentVersion != "" && st.AppVersion == "" {
		st.AppVersion = upd.CurrentVersion
	}
	a.status.Set(st)
}

func (a *App) openReleaseURL(ctx *ui.Context, rawURL string) {
	u := strings.TrimSpace(rawURL)
	if u == "" {
		a.notice.Set("暂未获取到 GitHub 发布页地址。")
		return
	}
	ctx.OpenURLThen(u, func(err error) {
		if err != nil {
			ctx.WriteClipboard(u)
			a.notice.Set("已复制 GitHub 发布页链接（请粘贴到浏览器打开）：" + u)
			return
		}
		a.notice.Set("已在浏览器中打开 GitHub 发布页：" + u)
	})
}

// maskTokenPreview returns a safe non-plaintext preview of a saved profile token.
func maskTokenPreview(tok string) string {
	t := strings.TrimSpace(tok)
	if t == "" {
		return "无 Token"
	}
	if len(t) <= 8 {
		return "••••••••"
	}
	if len(t) <= 14 {
		return t[:4] + "••••" + t[len(t)-2:]
	}
	return t[:8] + "••••" + t[len(t)-4:]
}

func trimReleaseNotes(notes string, maxRunes int) string {
	lines := strings.Split(strings.ReplaceAll(strings.TrimSpace(notes), "\r\n", "\n"), "\n")
	var kept []string
	for _, ln := range lines {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		kept = append(kept, ln)
		if len(kept) >= 4 {
			break
		}
	}
	out := strings.Join(kept, "\n")
	r := []rune(out)
	if len(r) > maxRunes {
		return string(r[:maxRunes]) + "…"
	}
	return out
}
