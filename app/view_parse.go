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

func (a *BiliApp) renderParsePage() {
	tokSig := theme.Signal()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), s.Gap(12)).Children(func() {
		// Clean URL bar
		yui.Card().FillWidth().Padding(12).Gap(8).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				yui.Input(a.urlInput).
					Label("B 站链接").
					Placeholder("输入或粘贴 B 站链接 / BV / av / ep / ss / fid / au...").
					Icon(appIconLink()).
					Grow(1).
					OnSubmit(a.startParse)

				yui.Button("粘贴").Icon(appIconPaste()).OnClick(func() {
					if clip := strings.TrimSpace(readClipboard()); clip != "" {
						a.urlInput.Set(clip)
						a.startParse()
					} else {
						yui.ShowToast("剪贴板为空", "", yui.ToneNeutral)
					}
				})

				ui.Show(func() bool { return a.urlInput.Get() != "" }, func() {
					clearBtn := yui.IconButton("清空链接", yui.IconClose()).OnClick(func() {
						a.urlInput.Set("")
						a.parseError.Set("")
					})
					yui.Tooltip(clearBtn.Element(), "清空链接")
				})

				parseLabel := func() string {
					if a.parsing.Get() {
						return "解析中"
					}
					return "解析"
				}
				yui.PrimaryButton(parseLabel).Icon(yui.IconSend()).Loading(a.parsing).OnClick(a.startParse)
			})

			ui.Show(func() bool { return a.parseError.Get() != "" }, func() {
				yui.Alert("解析失败", a.parseError).Tone(yui.ToneDanger).Icon(yui.IconAlert()).FillWidth()
			})
		})

		ui.Show(a.parsing, func() {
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
			ui.DynamicOn(a.parsed.Get, func(m *bili.ParsedMedia) {
				if m == nil {
					yui.EmptyState("粘贴链接开始解析", "支持投稿、番剧、课程、收藏夹、UP 空间、合集与音频").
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
										a.urlInput.Set(clip)
										a.startParse()
									} else {
										yui.ShowToast("剪贴板为空", "", yui.ToneWarning)
									}
								})
								yui.Button("每周必看").Icon(yui.IconCalendar()).OnClick(func() {
									a.quickParse("https://www.bilibili.com/v/popular/weekly")
								})
								yui.GhostButton("历史记录").Icon(yui.IconClock()).OnClick(func() {
									a.quickParse("https://www.bilibili.com/account/history")
								})
							})
						})
					return
				}

				a.renderParsedHeader(m)
				a.renderEpisodeList()
			})
		})
	})
}

func (a *BiliApp) renderParsedHeader(m *bili.ParsedMedia) {
	tokSig := theme.Signal()
	selectedCount := ui.NewMemo(func() int {
		count := 0
		for _, ep := range a.episodes.Get() {
			if ep.selected.Get() {
				count++
			}
		}
		return count
	})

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

	countText := func() string {
		n := len(a.episodes.Get())
		total := a.parsedTotalItems.Get()
		if total > n {
			return fmt.Sprintf("%d / %d 项", n, total)
		}
		return fmt.Sprintf("%d 项", n)
	}

	yui.Card().FillWidth().Padding(14).Gap(12).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Align(s.Center)).Children(func() {
			// Cover thumbnail (16:10)
			ui.Box().
				Style(
					s.Width(160),
					s.Height(100),
					s.Overflow(s.Clip),
					s.Justify(s.Center),
					s.Align(s.Center),
					s.Dynamic(func() s.Attr {
						tok := tokSig.Get()
						return s.Of(s.Radius(tok.Radius.Control), s.Background(tok.BgMuted))
					}),
				).
				Children(func() {
					ui.DynamicOn(a.coverBitmap.Get, func(bmp *ui.Bitmap) {
						if bmp != nil {
							ui.Image(bmp).Style(s.Width(160), s.Height(100))
						} else {
							ui.Text(m.Category).Style(
								s.Dynamic(func() s.Attr {
									tok := tokSig.Get()
									return s.Of(s.FontSize(tok.Type.Caption), s.TextColor(tok.TextSecondary))
								}),
							)
						}
					})
				})

			// Title + metadata
			ui.Column().Style(s.Grow(1), s.Gap(6)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
					yui.Badge(m.Category).Tone(yui.ToneAccent).Size(yui.SizeSM).Pill()
					if m.BVID != "" {
						yui.Badge(m.BVID).Tone(yui.ToneNeutral).Size(yui.SizeSM).Mono()
					}
					yui.Badge(countText).Tone(yui.ToneNeutral).Size(yui.SizeSM)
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
					ui.Text(m.Author).Style(
						s.SingleLine(true),
						s.Dynamic(func() s.Attr {
							tok := tokSig.Get()
							return s.Of(s.FontSize(tok.Type.Caption), s.TextColor(tok.TextSecondary))
						}),
					)
				}
			})
		})

		yui.Divider()

		// Download options toolbar
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				if m.Kind == bili.KindAudio {
					yui.Badge("M4A 音频").Tone(yui.ToneSuccess).Size(yui.SizeSM).Pill()
				} else {
					yui.Dropdown(a.qualityIdx, qualityLabels).Size(yui.SizeSM).Width(128).OnChange(a.saveSettings)
					yui.Dropdown(a.codecIdx, codecLabels).Size(yui.SizeSM).Width(108).OnChange(a.saveSettings)
					yui.Dropdown(a.audioIdx, audioLabels).Size(yui.SizeSM).Width(124).OnChange(a.saveSettings)
					yui.Dropdown(a.formatIdx, formatLabels).Size(yui.SizeSM).Width(80).OnChange(a.saveSettings)
				}
			})

			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				yui.Checkbox(a.downloadCover, "封面").Size(yui.SizeSM).OnChange(a.saveSettings)
				if m.Kind != bili.KindAudio {
					yui.Checkbox(a.downloadDanmu, "弹幕").Size(yui.SizeSM).OnChange(a.saveSettings)
					yui.Checkbox(a.downloadSubtitle, "字幕").Size(yui.SizeSM).OnChange(a.saveSettings)
				}
				dlText := func() string { return fmt.Sprintf("下载 (%d)", selectedCount.Get()) }
				yui.PrimaryButton(dlText).
					Size(yui.SizeSM).
					Icon(yui.IconDownload()).
					Disabled(func() bool { return selectedCount.Get() == 0 }).
					OnClick(func() {
						var chosen []bili.EpisodeItem
						for _, ep := range a.episodes.Peek() {
							if ep.selected.Peek() {
								item := ep.item
								item.Selected = true
								chosen = append(chosen, item)
							}
						}
						a.enqueueEpisodes(chosen)
					})
			})
		})
	})
}

func (a *BiliApp) renderEpisodeList() {
	tokSig := theme.Signal()
	yui.Card().FillWidth().Grow(1).Padding(12).Gap(10).Children(func() {
		// Episode list toolbar
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
				yui.GhostButton("全选").Size(yui.SizeSM).OnClick(func() {
					for _, ep := range a.episodes.Peek() {
						ep.selected.Set(true)
					}
				})
				yui.GhostButton("反选").Size(yui.SizeSM).OnClick(func() {
					for _, ep := range a.episodes.Peek() {
						ep.selected.Set(!ep.selected.Peek())
					}
				})
				yui.GhostButton("清空").Size(yui.SizeSM).OnClick(func() {
					for _, ep := range a.episodes.Peek() {
						ep.selected.Set(false)
					}
				})
				ui.Show(a.pageLoading, func() {
					yui.Spinner()
				})
			})

			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.DynamicOn(a.parsedTotalPages.Get, func(totalPages int) {
					if totalPages <= 1 {
						return
					}
					prevBtn := yui.IconButton("上一页", yui.IconChevronLeft()).
						Variant(yui.VariantSecondary).
						Size(yui.SizeSM).
						Disabled(func() bool { return a.parsedPage.Get() <= 1 || a.pageLoading.Get() }).
						OnClick(func() { a.flipParsePage(a.parsedPage.Peek() - 1) })
					yui.Tooltip(prevBtn.Element(), "上一页")

					pageLabels := make([]string, totalPages)
					for i := 0; i < totalPages; i++ {
						pageLabels[i] = fmt.Sprintf("第 %d / %d 页", i+1, totalPages)
					}
					yui.Dropdown(a.pageJumpIdx, pageLabels).
						Size(yui.SizeSM).
						Width(108).
						Disabled(a.pageLoading).
						OnChange(func() {
							target := a.pageJumpIdx.Peek() + 1
							if target != a.parsedPage.Peek() {
								a.flipParsePage(target)
							}
						})

					nextBtn := yui.IconButton("下一页", yui.IconChevronRight()).
						Variant(yui.VariantSecondary).
						Size(yui.SizeSM).
						Disabled(func() bool { return a.parsedPage.Get() >= totalPages || a.pageLoading.Get() }).
						OnClick(func() { a.flipParsePage(a.parsedPage.Peek() + 1) })
					yui.Tooltip(nextBtn.Element(), "下一页")
				})

				yui.Input(a.episodeFilter).
					Label("筛选分集").
					Placeholder("筛选...").
					Icon(yui.IconSearch()).
					Size(yui.SizeSM).
					Width(156)
			})
		})

		yui.Divider()

		yui.TabPanels(a.parsedPage, func(pageIdx int) {
			lastRows := a.episodes.Peek()
			filtered := ui.NewMemoFunc(func() []episodeRow {
				if a.parsedPage.Get() == pageIdx {
					lastRows = a.episodes.Get()
				}
				filter := strings.ToLower(strings.TrimSpace(a.episodeFilter.Get()))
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
							ui.Row().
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
											a.enqueueEpisodes([]bili.EpisodeItem{ep.item})
										})
									})
								})
						})
					})
					ui.Box().Style(s.Height(12))
				})
			})
		}).Fill()
	})
}
