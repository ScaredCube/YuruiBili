package app

import (
	"fmt"
	"runtime"

	"github.com/ScaredCube/Yurui/motion"
	"github.com/ScaredCube/Yurui/theme"
	"github.com/ScaredCube/Yurui/yui"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yuruibili/bili"
)

// View is the top-level retained Yurui view function.
func (a *BiliApp) View() {
	tokensMemo := ui.NewMemo(func() theme.Tokens { return a.currentTokens() })
	initTok := tokensMemo.Peek()
	theme.Apply(initTok)
	tokSig := theme.Signal()
	a.syncWindowTheme(initTok)
	ui.Watch(tokensMemo.Get, func(tok, _ theme.Tokens) {
		theme.Apply(tok)
		a.syncWindowTheme(tok)
	})

	ui.Watch(a.loginOpen.Get, func(open, prev bool) {
		if prev && !open {
			a.stopQRPolling()
		}
	})

	ui.Column().
		Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Dynamic(func() s.Attr { return s.Background(tokSig.Get().BgCanvas) }),
		).
		Children(func() {
			a.renderTitleBar()

			yui.Split(a.sidebarWidth, func() {
				a.renderSidebar()
			}, func() {
				a.renderMainContent()
			}).Limits(196, 300).Reset(224).FillWidth().Grow(1)

			a.renderLoginDialog()
			a.renderFFmpegGuideDialog()
			yui.ToastViewport()
		})
}

func (a *BiliApp) renderTitleBar() {
	tokSig := theme.Signal()
	subtitle := ui.NewMemo(func() string {
		running, speed := a.activeDownloadCount()
		if running > 0 {
			return fmt.Sprintf("下载中 %d · %s/s", running, FormatBytes(speed))
		}
		if m := a.parsed.Get(); m != nil && a.activePage.Get() == PageParse {
			return m.Title
		}
		return ""
	})

	var winCtrl yui.WindowController
	if a.winRef != nil {
		winCtrl = a.winRef
	}

	yui.TitleBar("YuruiBili", subtitle, winCtrl).
		Maximized(a.maximized).
		Height(38).
		BorderBottom(true).
		Icon(func() {
			ui.Box().
				Style(
					s.Width(20),
					s.Height(20),
					s.Radius(6),
					s.Justify(s.Center),
					s.Align(s.Center),
					s.Dynamic(func() s.Attr { return s.Background(tokSig.Get().Accent) }),
				).
				Children(func() {
					ui.Text("B").Style(
						s.SingleLine(true),
						s.FontSize(12),
						s.FontWeight(700),
						s.Dynamic(func() s.Attr { return s.TextColor(tokSig.Get().AccentText) }),
					)
				})
		}).
		Trailing(func() {
			accountLabel := func() string {
				if u := a.user.Get(); u.IsLogin {
					return u.Username
				}
				return "登录"
			}
			yui.GhostButton(accountLabel).
				Size(yui.SizeSM).
				Icon(appIconUser()).
				OnClick(func() { a.openLoginDialog() })

			themeBtn := yui.GhostButton("外观").
				Size(yui.SizeSM).
				Icon(appIconPalette()).
				OnClick(func() { a.themePopOpen.Set(!a.themePopOpen.Peek()) })

			yui.Popover(themeBtn.Element(), a.themePopOpen, func(p *yui.PopoverScope) {
				p.Width(260).Frosted()
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
					ui.Text("模式").Style(
						s.Dynamic(func() s.Attr {
							tok := tokSig.Get()
							return s.Of(s.FontSize(tok.Type.Caption), s.TextColor(tok.TextSecondary))
						}),
					)
					yui.Tabs(a.modeTab, "深色", "浅色").Size(yui.SizeSM).OnChange(a.saveSettings)
				})
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
					ui.Text("配色").Style(
						s.Dynamic(func() s.Attr {
							tok := tokSig.Get()
							return s.Of(s.FontSize(tok.Type.Caption), s.TextColor(tok.TextSecondary))
						}),
					)
					yui.Dropdown(a.paletteIndex, a.paletteOptions()).Size(yui.SizeSM).Width(144).OnChange(a.saveSettings)
				})
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
					ui.Text("对比度").Style(
						s.Dynamic(func() s.Attr {
							tok := tokSig.Get()
							return s.Of(s.FontSize(tok.Type.Caption), s.TextColor(tok.TextSecondary))
						}),
					)
					yui.Tabs(a.contrastTab, "标准", "中", "高").Size(yui.SizeSM).OnChange(a.saveSettings)
				})
			}, ui.Placement{Side: ui.SideBottom, Align: s.End})
		})
}

func (a *BiliApp) renderSidebar() {
	tokSig := theme.Signal()
	ui.Column().
		Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Padding(10),
			s.Gap(6),
			s.Dynamic(func() s.Attr { return s.Background(tokSig.Get().BgSurface) }),
		).
		Children(func() {
			// Primary navigation
			ui.Text("导航").Style(
				s.FontSize(11),
				s.FontWeight(s.Semibold),
				s.Padding(2, 8),
				s.Dynamic(func() s.Attr { return s.TextColor(tokSig.Get().TextSecondary) }),
			)

			a.renderSidebarRow("nav-parse", yui.IconSearch, "视频解析", nil,
				func() bool { return a.activeNavKey.Get() == "parse" },
				func() { a.selectMainNav(PageParse) },
			)

			a.renderSidebarRow("nav-downloads", yui.IconDownload, "下载管理",
				func() string {
					if n := len(a.tasks.Get()); n > 0 {
						return fmt.Sprintf("%d", n)
					}
					return ""
				},
				func() bool { return a.activeNavKey.Get() == "downloads" },
				func() { a.selectMainNav(PageDownloads) },
			)

			a.renderSidebarRow("nav-settings", appIconSettings, "偏好设置", nil,
				func() bool { return a.activeNavKey.Get() == "settings" },
				func() { a.selectMainNav(PageSettings) },
			)

			yui.Divider()

			// Library section: Watch Later + Favlists
			ui.Row().
				Style(
					s.Width(s.Fill),
					s.Justify(s.SpaceBetween),
					s.Align(s.Center),
					s.Padding(0, 2, 0, 8),
					s.NoShrink(true),
				).
				Children(func() {
					ui.Text("我的收藏").Style(
						s.FontSize(11),
						s.FontWeight(s.Semibold),
						s.Dynamic(func() s.Attr { return s.TextColor(tokSig.Get().TextSecondary) }),
					)
					ui.Show(func() bool { return a.user.Get().IsLogin }, func() {
						refBtn := yui.IconButton("刷新收藏夹", appIconRefresh()).
							Size(yui.SizeSM).
							Disabled(a.favLoading).
							OnClick(a.refreshFavFolders)
						yui.Tooltip(refBtn.Element(), "刷新收藏夹")
					})
				})

			yui.Scroll().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
					watchRow := a.renderSidebarRow("lib-watchlater", yui.IconClock, "稍后再看", nil,
						func() bool { return a.activeNavKey.Get() == "watchlater" },
						a.openWatchLater,
					)
					watchMenuOpen := ui.NewSignal(false)
					yui.ContextMenu(watchRow, watchMenuOpen, func(m *yui.MenuScope) {
						m.ItemIcon(yui.IconPlay(), "解析稍后再看", a.openWatchLater)
						m.ItemIcon(yui.IconCopy(), "复制链接", func() {
							writeClipboard("https://www.bilibili.com/watchlater/#/list")
							yui.ShowToast("已复制", "稍后再看链接", yui.ToneNeutral)
						})
					})

					ui.Show(func() bool { return !a.user.Get().IsLogin }, func() {
						a.renderSidebarRow("lib-login-hint", appIconUser, "登录查看收藏夹", nil,
							func() bool { return false },
							a.openLoginDialog,
						)
					}, func() {
						ui.Show(func() bool { return a.favLoading.Get() && len(a.favFolders.Get()) == 0 }, func() {
							ui.Row().Style(s.Width(s.Fill), s.Padding(8, 10), s.Align(s.Center), s.Gap(8)).Children(func() {
								yui.Spinner()
								ui.Text("加载中...").Style(
									s.FontSize(11),
									s.Dynamic(func() s.Attr { return s.TextColor(tokSig.Get().TextSecondary) }),
								)
							})
						}, func() {
							ui.For(a.favFolders, func(f bili.FavFolder) int64 { return f.ID }, func(f bili.FavFolder) {
								fKey := fmt.Sprintf("fav:%d", f.ID)
								var trailing func() string
								if f.MediaCount > 0 {
									countStr := fmt.Sprintf("%d", f.MediaCount)
									trailing = func() string { return countStr }
								}
								favIcon := func() *ui.SVG {
									if a.activeNavKey.Get() == fKey {
										return yui.IconStarFilled()
									}
									return yui.IconStar()
								}
								row := a.renderSidebarRow(fKey, favIcon, f.Title, trailing,
									func() bool { return a.activeNavKey.Get() == fKey },
									func() { a.openFavFolder(f) },
								)

								menuOpen := ui.NewSignal(false)
								yui.ContextMenu(row, menuOpen, func(m *yui.MenuScope) {
									m.ItemIcon(yui.IconPlay(), "解析此收藏夹", func() { a.openFavFolder(f) })
									m.ItemIcon(yui.IconCopy(), "复制链接", func() {
										writeClipboard(f.URL)
										yui.ShowToast("已复制", f.Title, yui.ToneNeutral)
									})
									m.Separator()
									m.ItemIcon(appIconRefresh(), "刷新收藏夹列表", a.refreshFavFolders)
								})
							})
						})
					})
				})
			})

			yui.Divider()

			// Compact bottom status & account strip
			ui.Column().Style(s.Width(s.Fill), s.Padding(2, 4), s.Gap(6), s.NoShrink(true)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
					ui.Show(func() bool { return a.user.Get().IsLogin }, func() {
						ui.Text(func() string { return a.user.Get().Username }).Style(
							s.SingleLine(true),
							s.FontWeight(s.Semibold),
							s.Dynamic(func() s.Attr {
								tok := tokSig.Get()
								return s.Of(s.FontSize(tok.Type.Caption), s.TextColor(tok.TextPrimary))
							}),
						)
						ui.Show(func() bool { return a.user.Get().VIPStatus == 1 }, func() {
							yui.Badge("大会员").Tone(yui.ToneAccent).Size(yui.SizeSM).Icon(yui.IconStarFilled()).Pill()
						}, func() {
							yui.Badge("已登录").Tone(yui.ToneSuccess).Size(yui.SizeSM).Icon(yui.IconSuccess()).Pill()
						})
					}, func() {
						ui.Text("未登录").Style(
							s.SingleLine(true),
							s.Dynamic(func() s.Attr {
								tok := tokSig.Get()
								return s.Of(s.FontSize(tok.Type.Caption), s.TextColor(tok.TextSecondary))
							}),
						)
						yui.PrimaryButton("登录").Size(yui.SizeSM).Icon(appIconUser()).OnClick(a.openLoginDialog)
					})
				})

				ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
					ui.Show(func() bool {
						running, _ := a.activeDownloadCount()
						return running > 0
					}, func() {
						ui.Text(func() string {
							_, speed := a.activeDownloadCount()
							return fmt.Sprintf("下载中 · %s/s", FormatBytes(speed))
						}).Style(
							s.SingleLine(true),
							s.FontSize(11),
							s.FontWeight(s.Semibold),
							s.Dynamic(func() s.Attr { return s.TextColor(tokSig.Get().Accent) }),
						)
					}, func() {
						ui.Text("FFmpeg").Style(
							s.FontSize(11),
							s.Dynamic(func() s.Attr { return s.TextColor(tokSig.Get().TextSecondary) }),
						)
					})

					ffmpegState := func() int {
						if a.ffmpegDetected.Get() != "" {
							return 0
						}
						if a.ffmpegDownloading.Get() {
							return 1
						}
						return 2
					}
					ui.DynamicOn(ffmpegState, func(st int) {
						switch st {
						case 0:
							yui.Badge("就绪").Tone(yui.ToneSuccess).Size(yui.SizeSM).Icon(yui.IconSuccess())
						case 1:
							yui.Badge(func() string {
								return fmt.Sprintf("%.0f%%", a.ffmpegProgress.Get()*100)
							}).Tone(yui.ToneAccent).Size(yui.SizeSM)
						default:
							btnText := "安装"
							btnIcon := appIconTerminal()
							if runtime.GOOS == "windows" {
								btnText = "下载"
								btnIcon = yui.IconDownload()
							}
							yui.GhostButton(btnText).Size(yui.SizeSM).Icon(btnIcon).OnClick(func() {
								a.selectMainNav(PageSettings)
								a.triggerFFmpegSetup()
							})
						}
					})
				})
			})
		})
}

// renderSidebarRow follows Yurui Lab Workbench's animated sidebar row style:
// smooth color fade on hover/select, spring-animated left accent pill, vector icon, and list transition.
func (a *BiliApp) renderSidebarRow(key string, iconFn func() *ui.SVG, label string, trailing func() string, selected func() bool, onClick func()) ui.Element {
	tokSig := theme.Signal()
	isSel := ui.NewMemo(selected)
	selP := ui.AnimateTo(func() float32 {
		if isSel.Get() {
			return 1
		}
		return 0
	}, motion.TabSlide)

	row := ui.Row().
		Key(key).
		Style(
			s.Width(s.Fill),
			s.Height(32),
			s.Padding(0, 8, 0, 6),
			s.Gap(7),
			s.Align(s.Center),
			s.Cursor(s.CursorPointer),
			motion.ListItemTransition(),
			motion.ColorTransition(),
			s.Dynamic(func() s.Attr {
				tok := tokSig.Get()
				rad := s.Radius(tok.Radius.Control)
				if isSel.Get() {
					return s.Of(rad, s.Background(tok.BgMuted))
				}
				return s.Of(rad, s.Background(s.Transparent), s.Hover(s.Background(tok.BgHover)))
			}),
		).
		OnClick(func() {
			if onClick != nil {
				onClick()
			}
		}).
		Children(func() {
			ui.Box().Style(
				s.Width(3),
				s.Radius(1.5),
				s.NoShrink(true),
				s.Dynamic(func() s.Attr {
					tok := tokSig.Get()
					p := selP.Get()
					if p < 0 {
						p = 0
					}
					return s.Of(s.Height(14*p), s.Background(tok.Accent.Alpha(min(1, p))))
				}),
			)

			if iconFn != nil {
				yui.Icon(iconFn).Style(
					s.Width(14),
					s.Height(14),
					s.NoShrink(true),
					s.Dynamic(func() s.Attr {
						tok := tokSig.Get()
						if isSel.Get() {
							return s.TextColor(tok.Accent)
						}
						return s.TextColor(tok.TextSecondary)
					}),
				)
			}

			ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
				ui.Text(label).Style(
					s.SingleLine(true),
					s.Dynamic(func() s.Attr {
						tok := tokSig.Get()
						if isSel.Get() {
							return s.Of(s.FontSize(tok.Type.Body), s.FontWeight(s.Semibold), s.TextColor(tok.TextPrimary))
						}
						return s.Of(s.FontSize(tok.Type.Body), s.FontWeight(500), s.TextColor(tok.TextSecondary))
					}),
				)
				if trailing != nil {
					ui.Show(func() bool { return trailing() != "" }, func() {
						ui.Text(trailing).Style(
							s.SingleLine(true),
							s.FontSize(11),
							s.Dynamic(func() s.Attr { return s.TextColor(tokSig.Get().TextSecondary) }),
						)
					})
				}
			})
		})

	return row
}

func (a *BiliApp) renderMainContent() {
	tokSig := theme.Signal()
	navIdx := ui.NewMemo(a.navPageIndex)
	ui.Column().
		Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Dynamic(func() s.Attr { return s.Background(tokSig.Get().BgCanvas) }),
		).
		Children(func() {
			yui.TabPanels(navIdx, func(idx int) {
				switch idx {
				case 1:
					a.renderDownloadsPage()
				case 2:
					a.renderSettingsPage()
				default:
					a.renderParsePage()
				}
			}).Fill()
		})
}

func (a *BiliApp) renderLoginDialog() {
	tokSig := theme.Signal()
	yui.Dialog(a.loginOpen, func(d *yui.DialogScope) {
		d.Width(400)
		ui.Show(func() bool { return a.user.Get().IsLogin }, func() {
			d.Header("Bilibili 账号", "")
			d.Body(func() {
				yui.Card().FillWidth().Padding(14).Gap(6).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
						ui.Text(func() string { return a.user.Get().Username }).Style(
							s.FontWeight(s.Semibold),
							s.Dynamic(func() s.Attr {
								tok := tokSig.Get()
								return s.Of(s.FontSize(tok.Type.Title), s.TextColor(tok.TextPrimary))
							}),
						)
						ui.Show(func() bool { return a.user.Get().VIPStatus == 1 }, func() {
							yui.Badge("大会员").Tone(yui.ToneAccent).Icon(yui.IconStarFilled()).Pill()
						}, func() {
							yui.Badge("正式会员").Tone(yui.ToneSuccess).Icon(yui.IconSuccess()).Pill()
						})
					})
					ui.Text(func() string { return fmt.Sprintf("UID %d", a.user.Get().UID) }).Style(
						s.Dynamic(func() s.Attr {
							tok := tokSig.Get()
							return s.Of(s.FontSize(tok.Type.Caption), s.TextColor(tok.TextSecondary))
						}),
					)
				})
			})
			d.Footer(func() {
				yui.DangerButton("退出登录").Icon(appIconLogOut()).OnClick(func() {
					a.logout()
					d.Close()
				})
				yui.PrimaryButton("完成").Icon(yui.IconCheck()).OnClick(d.Close)
			})
		}, func() {
			d.Header("登录 Bilibili", "")
			d.Body(func() {
				yui.TabsWithIcons(a.loginTab,
					yui.TabItem{Label: "扫码登录", Icon: appIconQRCode()},
					yui.TabItem{Label: "Cookie", Icon: appIconKey()},
				).FullWidth().OnChange(func() {
					if a.loginTab.Peek() == 0 {
						a.startQRCodeLogin()
					} else {
						a.stopQRPolling()
					}
				})

				yui.TabPanels(a.loginTab, func(tab int) {
					if tab == 0 {
						ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(12, 0), s.Gap(10)).Children(func() {
							ui.Box().
								Style(
									s.Width(204),
									s.Height(204),
									s.Background(s.Hex("#FFFFFF")),
									s.Justify(s.Center),
									s.Align(s.Center),
									s.Dynamic(func() s.Attr { return s.Radius(tokSig.Get().Radius.Container) }),
								).
								Children(func() {
									ui.Show(a.qrLoading, func() {
										yui.Spinner()
									}, func() {
										ui.DynamicOn(a.qrBitmap.Get, func(bmp *ui.Bitmap) {
											if bmp != nil {
												ui.Image(bmp).Style(s.Width(188), s.Height(188))
											} else {
												ui.Text("点击刷新").Style(
													s.TextColor(s.Hex("#555555")),
													s.Dynamic(func() s.Attr { return s.FontSize(tokSig.Get().Type.Caption) }),
												)
											}
										})
									})
								})
							ui.DynamicOn(a.qrStatusTone.Get, func(tone yui.Tone) {
								yui.Badge(a.qrStatusText).Tone(tone).Pill()
							})
							yui.Button("刷新二维码").Size(yui.SizeSM).Icon(appIconRefresh()).OnClick(a.startQRCodeLogin)
						})
					} else {
						ui.Column().Style(s.Width(s.Fill), s.Padding(8, 0), s.Gap(10)).Children(func() {
							yui.Field("SESSDATA / Cookie", "", false, func() {
								yui.Input(a.cookieInput).
									Label("SESSDATA / Cookie").
									Placeholder("粘贴 SESSDATA=... 或完整 Cookie").
									Icon(appIconKey()).
									Password().
									FillWidth().
									OnSubmit(a.loginWithCookie)
							})
							ui.Show(func() bool {
								return a.qrStatusTone.Get() == yui.ToneDanger && a.qrStatusText.Get() != ""
							}, func() {
								yui.Alert("验证失败", a.qrStatusText).Tone(yui.ToneDanger).Icon(yui.IconAlert()).FillWidth()
							})
						})
					}
				})
			})
			d.Footer(func() {
				yui.Button("取消").OnClick(func() {
					a.stopQRPolling()
					d.Close()
				})
				ui.Show(func() bool { return a.loginTab.Get() == 1 }, func() {
					yui.PrimaryButton("登录").Icon(yui.IconCheck()).Loading(a.authChecking).OnClick(a.loginWithCookie)
				})
			})
		})
	})
}

func (a *BiliApp) renderFFmpegGuideDialog() {
	tokSig := theme.Signal()
	yui.Dialog(a.ffmpegGuideOpen, func(d *yui.DialogScope) {
		d.Width(500)
		title := "安装 FFmpeg"
		if runtime.GOOS == "darwin" {
			title = "macOS 安装 FFmpeg"
		} else if runtime.GOOS == "linux" {
			title = "Linux 安装 FFmpeg"
		}
		d.Header(title, "选择对应包管理器命令复制到终端执行，安装后点击「检测」即可。")
		d.Body(func() {
			cmds := bili.FFmpegInstallCommands(runtime.GOOS)
			if len(cmds) == 0 {
				cmds = bili.FFmpegInstallCommands("linux")
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				for _, item := range cmds {
					cmd := item
					yui.Card().FillWidth().Padding(10).Gap(6).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
								yui.Badge(cmd.Manager).Tone(yui.ToneAccent).Size(yui.SizeSM).Icon(appIconTerminal()).Mono()
								ui.Text(cmd.Distro).Style(
									s.FontSize(11),
									s.Dynamic(func() s.Attr { return s.TextColor(tokSig.Get().TextSecondary) }),
								)
							})
							yui.Button("复制").Size(yui.SizeSM).Icon(yui.IconCopy()).OnClick(func() {
								writeClipboard(cmd.Command)
								yui.ShowToast("已复制命令", cmd.Manager, yui.ToneSuccess)
							})
						})
						ui.Text(cmd.Command).Style(
							s.SingleLine(true),
							s.Font("monospace"),
							s.FontSize(12),
							s.Dynamic(func() s.Attr { return s.TextColor(tokSig.Get().TextPrimary) }),
						)
					})
				}
			})
		})
		d.Footer(func() {
			yui.PrimaryButton("关闭").OnClick(d.Close)
		})
	})
}
