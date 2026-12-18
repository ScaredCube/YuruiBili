package app

import (
	"fmt"
	"strings"

	"github.com/ScaredCube/Yurui/theme"
	"github.com/ScaredCube/Yurui/yui"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yuruibili/bili"
)

func (a *BiliApp) renderParsePage(ws *parseWorkspace, isHome bool) {
	tokSig := theme.Signal()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), s.Gap(12)).Children(func() {
		// Home keeps the URL bar; Library views (Watch Later / Favlists) skip it for a cleaner workspace.
		if isHome {
			yui.Card().FillWidth().Padding(12).Gap(8).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					yui.Input(ws.urlInput).
						Label("B 站链接").
						Placeholder("输入或粘贴 B 站链接 / BV / av / ep / ss / fid / au...").
						Icon(appIconLink()).
						Grow(1).
						OnSubmit(func() { a.startParseIn(ws) })

					yui.Button("粘贴").Icon(appIconPaste()).OnClick(func() {
						if clip := strings.TrimSpace(readClipboard()); clip != "" {
							ws.urlInput.Set(clip)
							a.startParseIn(ws)
						} else {
							yui.ShowToast("剪贴板为空", "", yui.ToneNeutral)
						}
					})

					ui.Show(func() bool { return ws.urlInput.Get() != "" }, func() {
						clearBtn := yui.IconButton("清空链接", yui.IconClose()).OnClick(func() {
							ws.urlInput.Set("")
							ws.parseError.Set("")
						})
						yui.Tooltip(clearBtn.Element(), "清空链接")
					})

					parseLabel := func() string {
						if ws.parsing.Get() {
							return "解析中"
						}
						return "解析"
					}
					yui.PrimaryButton(parseLabel).Icon(yui.IconSend()).Loading(ws.parsing).OnClick(func() {
						a.startParseIn(ws)
					})
				})

				ui.Show(func() bool { return ws.parseError.Get() != "" }, func() {
					yui.Alert("解析失败", ws.parseError).Tone(yui.ToneDanger).Icon(yui.IconAlert()).FillWidth()
				})
			})
		} else {
			ui.Show(func() bool { return ws.parseError.Get() != "" }, func() {
				yui.Alert("加载失败", ws.parseError).Tone(yui.ToneDanger).Icon(yui.IconAlert()).FillWidth()
			})
		}

		ui.Show(ws.parsing, func() {
			ui.Column().
				Style(s.Width(s.Fill), s.Grow(1), s.Justify(s.Center), s.Align(s.Center), s.Gap(10)).
				Children(func() {
					yui.Spinner()
					ui.Text("正在解析...").Style(
						s.Dynamic(func() s.Attr {
							tok := tokSig.Get()
							return s.Of(s.FontSize(tok.Type.Caption), s.TextColor(tok.TextSecondary))
						}),
					)
				})
		}, func() {
			ui.DynamicOn(ws.parsed.Get, func(m *bili.ParsedMedia) {
				if m == nil {
					if !isHome {
						yui.EmptyState("选择收藏夹或稍后再看", "从左侧「我的收藏」打开后将在此独立显示").
							Icon(func() {
								yui.Icon(yui.IconStar()).Style(
									s.Width(26),
									s.Height(26),
									s.Dynamic(func() s.Attr { return s.TextColor(tokSig.Get().Accent) }),
								)
							}).
							FillWidth().
							Grow(1)
						return
					}
					yui.EmptyState("粘贴链接开始解析", "支持视频、音频、封面、弹幕与字幕自由组合或单独下载").
						Icon(func() {
							yui.Icon(yui.IconSearch()).Style(
								s.Width(26),
								s.Height(26),
								s.Dynamic(func() s.Attr { return s.TextColor(tokSig.Get().Accent) }),
							)
						}).
						FillWidth().
						Grow(1).
						Action(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
								yui.PrimaryButton("粘贴并解析").Icon(appIconPaste()).OnClick(func() {
									if clip := strings.TrimSpace(readClipboard()); clip != "" {
										ws.urlInput.Set(clip)
										a.startParseIn(ws)
									} else {
										yui.ShowToast("剪贴板为空", "", yui.ToneWarning)
									}
								})
								yui.Button("每周必看").Icon(yui.IconCalendar()).OnClick(func() {
									a.quickParseIn(ws, "https://www.bilibili.com/v/popular/weekly")
								})
								yui.GhostButton("历史记录").Icon(yui.IconClock()).OnClick(func() {
									a.quickParseIn(ws, "https://www.bilibili.com/account/history")
								})
							})
						})
					return
				}

				a.renderParsedHeader(ws, m, isHome)
				a.renderEpisodeList(ws)
			})
		})
	})
}

func (a *BiliApp) renderParsedHeader(ws *parseWorkspace, m *bili.ParsedMedia, isHome bool) {
	tokSig := theme.Signal()
	selectedCount := ui.NewMemo(func() int {
		count := 0
		for _, ep := range ws.episodes.Get() {
			if ep.selected.Get() {
				count++
			}
		}
		return count
	})

	isAudio := m.Kind == bili.KindAudio
	wantVideo := func() bool { return !isAudio && a.downloadVideo.Get() }
	wantAudio := func() bool { return a.downloadAudio.Get() || isAudio }
	wantCover := func() bool { return a.downloadCover.Get() }
	wantDanmu := func() bool { return !isAudio && a.downloadDanmu.Get() }
	wantSub := func() bool { return !isAudio && a.downloadSubtitle.Get() }

	assetGroupCount := ui.NewMemo(func() int {
		n := 0
		if wantVideo() || wantAudio() {
			n++
		}
		if wantCover() {
			n++
		}
		if wantDanmu() {
			n++
		}
		if wantSub() {
			n++
		}
		return n
	})

	hasAnyContent := ui.NewMemo(func() bool {
		return assetGroupCount.Get() > 0
	})

	dlText := func() string {
		n := selectedCount.Get()
		v := wantVideo()
		au := wantAudio()
		switch {
		case v && au:
			return fmt.Sprintf("下载 (%d)", n)
		case v:
			return fmt.Sprintf("下载视频 (%d)", n)
		case au:
			return fmt.Sprintf("下载音频 (%d)", n)
		case assetGroupCount.Get() > 0:
			return fmt.Sprintf("下载资源 (%d)", n)
		default:
			return fmt.Sprintf("下载 (%d)", n)
		}
	}

	qualityLabels := make([]string, len(bili.VideoQualityOptions))
	for i, o := range bili.VideoQualityOptions {
		qualityLabels[i] = o.Label
	}
	codecLabels := make([]string, len(bili.VideoCodecOptions))
	for i, o := range bili.VideoCodecOptions {
		codecLabels[i] = o.Label
	}
	audioLabels := make([]string, len(bili.AudioQualityOptions))
	for i, o := range bili.AudioQualityOptions {
		audioLabels[i] = o.Label
	}
	formatLabels := []string{"MP4", "MKV"}
	subFmtLabels := make([]string, len(bili.SubtitleFormatOptions))
	for i, o := range bili.SubtitleFormatOptions {
		subFmtLabels[i] = strings.ToUpper(o)
	}

	countText := func() string {
		n := len(ws.episodes.Get())
		total := ws.parsedTotalItems.Get()
		if total > n {
			return fmt.Sprintf("%d / %d 项", n, total)
		}
		return fmt.Sprintf("%d 项", n)
	}

	captionStyle := s.Dynamic(func() s.Attr {
		tok := tokSig.Get()
		return s.Of(s.FontSize(tok.Type.Caption), s.TextColor(tok.TextSecondary))
	})

	yui.Card().FillWidth().Padding(14).Gap(10).Children(func() {
		// Top row: cover thumbnail + metadata (+ refresh button for library collections)
		ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Align(s.Center)).Children(func() {
			ui.Box().
				Style(
					s.Width(148),
					s.Height(92),
					s.NoShrink(true),
					s.Overflow(s.Clip),
					s.Justify(s.Center),
					s.Align(s.Center),
					s.Dynamic(func() s.Attr {
						tok := tokSig.Get()
						return s.Of(s.Radius(tok.Radius.Control), s.Background(tok.BgMuted))
					}),
				).
				Children(func() {
					ui.DynamicOn(ws.coverBitmap.Get, func(bmp *ui.Bitmap) {
						if bmp != nil {
							ui.Image(bmp).Style(s.Width(148), s.Height(92))
						} else {
							ui.Text(m.Category).Style(captionStyle)
						}
					})
				})

			ui.Column().Style(s.Grow(1), s.Gap(5)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						yui.Badge(m.Category).Tone(yui.ToneAccent).Size(yui.SizeSM).Pill()
						if m.BVID != "" {
							yui.Badge(m.BVID).Tone(yui.ToneNeutral).Size(yui.SizeSM).Mono()
						}
						yui.Badge(countText).Tone(yui.ToneNeutral).Size(yui.SizeSM)
					})
					if !isHome {
						refBtn := yui.IconButton("刷新列表", appIconRefresh()).
							Size(yui.SizeSM).
							Disabled(ws.parsing).
							OnClick(func() { a.startParseIn(ws) })
						yui.Tooltip(refBtn.Element(), "刷新列表")
					}
				})
				ui.Text(m.Title).Style(
					s.SingleLine(true),
					s.FontWeight(s.Semibold),
					s.Dynamic(func() s.Attr {
						tok := tokSig.Get()
						return s.Of(s.FontSize(tok.Type.Title), s.TextColor(tok.TextPrimary))
					}),
				)
				if m.Author != "" {
					ui.Text(m.Author).Style(s.SingleLine(true), captionStyle)
				}
			})
		})

		yui.Divider()

		// Row 1: Freely combinable download content toggles + primary download button
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Text("内容").Style(s.NoShrink(true), s.FontWeight(s.Semibold), captionStyle)
				if isAudio {
					yui.Badge("M4A 音频").Tone(yui.ToneSuccess).Size(yui.SizeSM).Pill()
					yui.Checkbox(a.downloadCover, "封面").Size(yui.SizeSM).OnChange(a.saveSettings)
				} else {
					yui.Checkbox(a.downloadVideo, "视频").Size(yui.SizeSM).OnChange(a.saveSettings)
					yui.Checkbox(a.downloadAudio, "音频").Size(yui.SizeSM).OnChange(a.saveSettings)
					yui.Checkbox(a.downloadCover, "封面").Size(yui.SizeSM).OnChange(a.saveSettings)
					yui.Checkbox(a.downloadDanmu, "弹幕").Size(yui.SizeSM).OnChange(a.saveSettings)
					yui.Checkbox(a.downloadSubtitle, "字幕").Size(yui.SizeSM).OnChange(a.saveSettings)
				}
			})

			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Show(func() bool { return assetGroupCount.Get() >= 2 }, func() {
					yui.Badge("自动建文件夹").Tone(yui.ToneNeutral).Size(yui.SizeSM).Icon(yui.IconFolder())
				})
				yui.PrimaryButton(dlText).
					Size(yui.SizeSM).
					Icon(yui.IconDownload()).
					Disabled(func() bool { return selectedCount.Get() == 0 || !hasAnyContent.Get() }).
					OnClick(func() {
						var chosen []bili.EpisodeItem
						for _, ep := range ws.episodes.Peek() {
							if ep.selected.Peek() {
								item := ep.item
								item.Selected = true
								chosen = append(chosen, item)
							}
						}
						a.enqueueEpisodes(ws, chosen)
					})
			})
		})

		// Row 2: Contextual parameters (only shown for selected asset types)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text("参数").Style(s.NoShrink(true), s.FontWeight(s.Semibold), captionStyle)

			ui.Show(wantVideo, func() {
				yui.Dropdown(a.qualityIdx, qualityLabels).Size(yui.SizeSM).Width(132).OnChange(a.saveSettings)
				yui.Dropdown(a.codecIdx, codecLabels).Size(yui.SizeSM).Width(112).OnChange(a.saveSettings)
				yui.Dropdown(a.formatIdx, formatLabels).Size(yui.SizeSM).Width(78).OnChange(a.saveSettings)
			})
			ui.Show(wantAudio, func() {
				yui.Dropdown(a.audioIdx, audioLabels).Size(yui.SizeSM).Width(128).OnChange(a.saveSettings)
			})
			ui.Show(wantSub, func() {
				yui.Dropdown(a.subtitleFmtIdx, subFmtLabels).Size(yui.SizeSM).Width(78).OnChange(a.saveSettings)
			})
			ui.Show(func() bool { return !wantVideo() && !wantAudio() && !wantSub() }, func() {
				ui.Show(hasAnyContent, func() {
					ui.Text("仅保存所选的附加资源文件").Style(s.SingleLine(true), captionStyle)
				}, func() {
					ui.Text("请至少勾选一项要下载的内容").Style(
						s.SingleLine(true),
						s.Dynamic(func() s.Attr {
							tok := tokSig.Get()
							return s.Of(s.FontSize(tok.Type.Caption), s.TextColor(tok.Danger))
						}),
					)
				})
			})
		})
	})
}

func (a *BiliApp) renderEpisodeList(ws *parseWorkspace) {
	tokSig := theme.Signal()
	yui.Card().FillWidth().Grow(1).Padding(12).Gap(10).Children(func() {
		// Episode list toolbar
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
				yui.GhostButton("全选").Size(yui.SizeSM).OnClick(func() {
					for _, ep := range ws.episodes.Peek() {
						ep.selected.Set(true)
					}
				})
				yui.GhostButton("反选").Size(yui.SizeSM).OnClick(func() {
					for _, ep := range ws.episodes.Peek() {
						ep.selected.Set(!ep.selected.Peek())
					}
				})
				yui.GhostButton("清空").Size(yui.SizeSM).OnClick(func() {
					for _, ep := range ws.episodes.Peek() {
						ep.selected.Set(false)
					}
				})
				ui.Show(ws.pageLoading, func() {
					yui.Spinner()
				})
			})

			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.DynamicOn(ws.parsedTotalPages.Get, func(totalPages int) {
					if totalPages <= 1 {
						return
					}
					prevBtn := yui.IconButton("上一页", yui.IconChevronLeft()).
						Variant(yui.VariantSecondary).
						Size(yui.SizeSM).
						Disabled(func() bool { return ws.parsedPage.Get() <= 1 || ws.pageLoading.Get() }).
						OnClick(func() { a.flipParsePage(ws, ws.parsedPage.Peek()-1) })
					yui.Tooltip(prevBtn.Element(), "上一页")

					pageLabels := make([]string, totalPages)
					for i := 0; i < totalPages; i++ {
						pageLabels[i] = fmt.Sprintf("第 %d / %d 页", i+1, totalPages)
					}
					yui.Dropdown(ws.pageJumpIdx, pageLabels).
						Size(yui.SizeSM).
						Width(108).
						Disabled(ws.pageLoading).
						OnChange(func() {
							target := ws.pageJumpIdx.Peek() + 1
							if target != ws.parsedPage.Peek() {
								a.flipParsePage(ws, target)
							}
						})

					nextBtn := yui.IconButton("下一页", yui.IconChevronRight()).
						Variant(yui.VariantSecondary).
						Size(yui.SizeSM).
						Disabled(func() bool { return ws.parsedPage.Get() >= totalPages || ws.pageLoading.Get() }).
						OnClick(func() { a.flipParsePage(ws, ws.parsedPage.Peek()+1) })
					yui.Tooltip(nextBtn.Element(), "下一页")
				})

				yui.Input(ws.episodeFilter).
					Label("筛选分集").
					Placeholder("筛选...").
					Icon(yui.IconSearch()).
					Size(yui.SizeSM).
					Width(156)
			})
		})

		yui.Divider()

		yui.TabPanels(ws.parsedPage, func(pageIdx int) {
			lastRows := ws.episodes.Peek()
			filtered := ui.NewMemoFunc(func() []episodeRow {
				if ws.parsedPage.Get() == pageIdx {
					lastRows = ws.episodes.Get()
				}
				filter := strings.ToLower(strings.TrimSpace(ws.episodeFilter.Get()))
				if filter == "" {
					return lastRows
				}
				out := make([]episodeRow, 0, len(lastRows))
				for _, ep := range lastRows {
					if strings.Contains(strings.ToLower(ep.item.Title), filter) ||
						strings.Contains(strings.ToLower(ep.item.SubTitle), filter) {
						out = append(out, ep)
					}
				}
				return out
			}, nil)

			yui.Scroll().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					ui.Show(func() bool { return len(filtered.Get()) == 0 }, func() {
						yui.EmptyState("无匹配内容", "").
							Icon(func() {
								yui.Icon(yui.IconSearch()).Style(
									s.Width(22),
									s.Height(22),
									s.Dynamic(func() s.Attr { return s.TextColor(tokSig.Get().TextSecondary) }),
								)
							}).
							Compact().
							FillWidth()
					}, func() {
						ui.For(filtered, func(ep episodeRow) string { return ep.key }, func(ep episodeRow) {
							row := ui.Row().
								Style(
									s.Width(s.Fill),
									s.Padding(8, 10),
									s.Align(s.Center),
									s.Justify(s.SpaceBetween),
									s.Gap(10),
									s.Dynamic(func() s.Attr {
										tok := tokSig.Get()
										bg := tok.BgCanvas
										if ep.selected.Get() {
											bg = tok.BgMuted
										}
										return s.Of(s.Radius(tok.Radius.Control), s.Background(bg))
									}),
								).
								Children(func() {
									ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(10)).Children(func() {
										yui.Checkbox(ep.selected, "").Label(ep.item.Title).Size(yui.SizeSM)
										ui.Text(fmt.Sprintf("P%02d", ep.item.Index)).Style(
											s.SingleLine(true),
											s.FontWeight(s.Semibold),
											s.Width(34),
											s.Dynamic(func() s.Attr {
												tok := tokSig.Get()
												return s.Of(s.FontSize(tok.Type.Caption), s.TextColor(tok.Accent))
											}),
										)
										ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
											ui.Text(ep.item.Title).Style(
												s.SingleLine(true),
												s.Dynamic(func() s.Attr {
													tok := tokSig.Get()
													return s.Of(s.FontSize(tok.Type.Body), s.TextColor(tok.TextPrimary))
												}),
											)
											if ep.item.SubTitle != "" {
												ui.Text(ep.item.SubTitle).Style(
													s.SingleLine(true),
													s.FontSize(11),
													s.Dynamic(func() s.Attr { return s.TextColor(tokSig.Get().TextSecondary) }),
												)
											}
										})
									})

									ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
										if ep.item.Badge != "" {
											yui.Badge(ep.item.Badge).Tone(yui.ToneWarning).Size(yui.SizeSM).Pill()
										}
										ui.Text(FormatDuration(ep.item.Duration)).Style(
											s.SingleLine(true),
											s.Dynamic(func() s.Attr {
												tok := tokSig.Get()
												return s.Of(s.FontSize(tok.Type.Caption), s.TextColor(tok.TextSecondary))
											}),
										)
										yui.GhostButton("下载").Size(yui.SizeSM).Icon(yui.IconDownload()).OnClick(func() {
											a.enqueueEpisodes(ws, []bili.EpisodeItem{ep.item})
										})
									})
								})

							menuOpen := ui.NewSignal(false)
							bvid := episodeBVID(ep.item)
							webURL := episodeWebURL(ep.item)
							yui.ContextMenu(row, menuOpen, func(m *yui.MenuScope) {
								m.ItemIcon(yui.IconCopy(), "复制标题", func() {
									writeClipboard(ep.item.Title)
									yui.ShowToast("已复制标题", ep.item.Title, yui.ToneNeutral)
								})
								if bvid != "" {
									m.ItemIcon(yui.IconCopy(), "复制 BV 号", func() {
										writeClipboard(bvid)
										yui.ShowToast("已复制 BV 号", bvid, yui.ToneNeutral)
									})
								}
								if webURL != "" {
									m.Separator()
									m.ItemIcon(appIconGlobe(), "浏览器打开", func() {
										OpenURL(webURL)
									})
								}
							})
						})
					})
					ui.Box().Style(s.Height(12))
				})
			})
		}).Fill()
	})
}
