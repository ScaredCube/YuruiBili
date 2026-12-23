package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/ScaredCube/Yurui/theme"
	"github.com/ScaredCube/Yurui/yui"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yuruibili/bili"
)

func (a *BiliApp) renderDownloadsPage() {
	tokSig := theme.Signal()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), s.Gap(12)).Children(func() {
		// Top action bar
		yui.Card().FillWidth().Padding(12).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(10)).Children(func() {
				yui.TabsWithIcons(a.dlFilterTab,
					yui.TabItem{Label: "全部", Icon: yui.IconPanelTop()},
					yui.TabItem{Label: "进行中", Icon: yui.IconDownload()},
					yui.TabItem{Label: "已完成", Icon: yui.IconSuccess()},
				).Size(yui.SizeSM)

				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					yui.Button("全部开始").Size(yui.SizeSM).Icon(yui.IconPlay()).OnClick(func() {
						for _, t := range a.tasks.Peek() {
							st := t.Status.Peek()
							if st == StatusPaused || st == StatusFailed {
								t.Status.Set(StatusQueued)
								t.Stage.Set("排队中")
								t.ErrorMsg.Set("")
							}
						}
						a.scheduleDownloads()
					})
					yui.Button("全部暂停").Size(yui.SizeSM).Icon(appIconPause()).OnClick(func() {
						for _, t := range a.tasks.Peek() {
							a.pauseTask(t)
						}
					})
					clearBtn := yui.GhostButton("清理已完成").Size(yui.SizeSM).Icon(yui.IconTrash()).OnClick(func() {
						a.clearCompletedPopOpen.Set(true)
					})
					yui.Popconfirm(
						clearBtn.Element(),
						a.clearCompletedPopOpen,
						"清理已完成任务？",
						ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 6, SwallowOutside: true},
					).
						Description("仅从任务列表移除，不会删除已下载的本地文件。").
						ConfirmText("清理").
						OnConfirm(func() {
							var kept []*DownloadTask
							for _, t := range a.tasks.Peek() {
								if t.Status.Peek() != StatusCompleted {
									kept = append(kept, t)
								}
							}
							a.tasks.Set(kept)
						})
					yui.PrimaryButton("打开目录").Size(yui.SizeSM).Icon(yui.IconFolderOpen()).OnClick(func() {
						OpenFolder(a.Cfg.DownloadDir)
					})
				})
			})
		})

		// Animated tab panels for task filter tabs
		yui.TabPanels(a.dlFilterTab, func(tab int) {
			visible := ui.NewMemoFunc(func() []*DownloadTask {
				all := a.tasks.Get()
				if tab == 0 {
					return all
				}
				var out []*DownloadTask
				for _, t := range all {
					st := t.Status.Get()
					if tab == 1 && (st == StatusQueued || st == StatusDownloading || st == StatusPaused) {
						out = append(out, t)
					} else if tab == 2 && st == StatusCompleted {
						out = append(out, t)
					}
				}
				return out
			}, nil)

			ui.Show(func() bool { return len(visible.Get()) == 0 }, func() {
				yui.EmptyState("暂无任务", "").
					Icon(func() {
						yui.Icon(yui.IconDownload()).Style(
							s.Width(26),
							s.Height(26),
							s.Dynamic(func() s.Attr { return s.TextColor(tokSig.Get().TextSecondary) }),
						)
					}).
					Fill().
					Action(func() {
						yui.PrimaryButton("去解析").Icon(yui.IconSearch()).OnClick(func() {
							a.selectMainNav(PageParse)
						})
					})
			}, func() {
				yui.Scroll().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
						ui.For(visible, func(t *DownloadTask) string { return t.ID }, a.renderTaskCard)
						ui.Box().Style(s.Height(16))
					})
				})
			})
		}).Fill()
	})
}

func (a *BiliApp) renderTaskCard(t *DownloadTask) {
	tokSig := theme.Signal()
	qualLabel := func() string {
		id := t.ActualQual.Get()
		if id == 0 {
			id = t.QualityID
		}
		return bili.VideoQualityLabel(id)
	}
	codecLabel := func() string {
		id := t.ActualCodec.Get()
		if id == 0 {
			id = t.CodecID
		}
		return bili.VideoCodecLabel(id)
	}
	audioLabel := func() string {
		id := t.ActualAudio.Get()
		if id == 0 {
			id = t.AudioID
		}
		return bili.AudioQualityLabel(id)
	}

	yui.Card().FillWidth().Padding(14).Gap(8).Children(func() {
		// Header row: title + badges + actions
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				ui.Text(t.Title).Style(
					s.SingleLine(true),
					s.FontWeight(s.Semibold),
					s.Dynamic(func() s.Attr {
						tok := tokSig.Get()
						return s.Of(s.FontSize(tok.Type.Body), s.TextColor(tok.TextPrimary))
					}),
				)
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.DynamicOn(t.Status.Get, func(st TaskStatus) {
						statusTone := yui.ToneNeutral
						statusIcon := yui.IconClock()
						switch st {
						case StatusDownloading:
							statusTone = yui.ToneAccent
							statusIcon = yui.IconDownload()
						case StatusCompleted:
							statusTone = yui.ToneSuccess
							statusIcon = yui.IconSuccess()
						case StatusFailed:
							statusTone = yui.ToneDanger
							statusIcon = yui.IconAlert()
						case StatusPaused:
							statusTone = yui.ToneWarning
							statusIcon = appIconPause()
						}
						yui.Badge(t.Stage).Tone(statusTone).Size(yui.SizeSM).Icon(statusIcon).Pill()
					})

					if tags := t.AssetTags(); len(tags) > 0 {
						yui.Badge(strings.Join(tags, " + ")).Tone(yui.ToneNeutral).Size(yui.SizeSM)
					}

					if t.WantVideo && t.Episode.Kind != bili.KindAudio {
						yui.Badge(qualLabel).Tone(yui.ToneNeutral).Size(yui.SizeSM)
						yui.Badge(codecLabel).Tone(yui.ToneNeutral).Size(yui.SizeSM).Mono()
						yui.Badge(strings.ToUpper(t.Format)).Tone(yui.ToneNeutral).Size(yui.SizeSM).Mono()
					} else if t.WantAudio || t.Episode.Kind == bili.KindAudio {
						yui.Badge(audioLabel).Tone(yui.ToneNeutral).Size(yui.SizeSM)
						yui.Badge("M4A").Tone(yui.ToneNeutral).Size(yui.SizeSM).Mono()
					}
				})
			})

			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.DynamicOn(func() int {
					switch t.Status.Get() {
					case StatusDownloading, StatusQueued:
						return 0
					case StatusPaused:
						return 1
					case StatusFailed:
						return 2
					case StatusCompleted:
						return 3
					default:
						return -1
					}
				}, func(kind int) {
					switch kind {
					case 0:
						yui.Button("暂停").Size(yui.SizeSM).Icon(appIconPause()).OnClick(func() { a.pauseTask(t) })
					case 1:
						yui.PrimaryButton("继续").Size(yui.SizeSM).Icon(yui.IconPlay()).OnClick(func() { a.resumeTask(t) })
					case 2:
						yui.PrimaryButton("重试").Size(yui.SizeSM).Icon(appIconRefresh()).OnClick(func() { a.resumeTask(t) })
					case 3:
						yui.Button("打开目录").Size(yui.SizeSM).Icon(yui.IconFolderOpen()).OnClick(func() {
							dir := t.OutputDir
							if out := t.OutputPath.Peek(); out != "" {
								dir = filepath.Dir(out)
							}
							OpenFolder(dir)
						})
					}
				})
				delBtn := yui.IconButton("删除任务", yui.IconTrash()).Size(yui.SizeSM).OnClick(func() {
					a.removeTask(t.ID)
				})
				yui.Tooltip(delBtn.Element(), "删除任务")
			})
		})

		// Progress row: single mounted bar (smooth animation, no recreate flicker) + percentage readout
		pctText := func() string {
			st := t.Status.Get()
			if st == StatusCompleted {
				return "100%"
			}
			p := t.Progress()
			if p < 0 {
				return "处理中"
			}
			if st == StatusQueued && p == 0 {
				return "等待"
			}
			return fmt.Sprintf("%.0f%%", p*100)
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			pr := yui.Progress(t.Progress).Size(yui.SizeMD)
			pr.Element().Style(s.Grow(1))
			ui.Effect(func() {
				tone := yui.ToneAccent
				switch t.Status.Get() {
				case StatusCompleted:
					tone = yui.ToneSuccess
				case StatusFailed:
					tone = yui.ToneDanger
				case StatusPaused:
					tone = yui.ToneWarning
				case StatusQueued:
					tone = yui.ToneNeutral
				}
				pr.Tone(tone)
			})
			ui.Text(pctText).Style(
				s.SingleLine(true),
				s.Width(44),
				s.AlignSelf(s.Center),
				s.Font("monospace"),
				s.FontWeight(s.Semibold),
				s.FontSize(12),
				s.Dynamic(func() s.Attr {
					tok := tokSig.Get()
					col := tok.TextSecondary
					switch t.Status.Get() {
					case StatusDownloading:
						col = tok.Accent
					case StatusCompleted:
						col = tok.Success
					case StatusFailed:
						col = tok.Danger
					case StatusPaused:
						col = tok.Warning
					}
					return s.TextColor(col)
				}),
			)
		})

		// Footer metrics row
		leftText := func() string {
			if total := t.Total.Get(); total > 0 {
				return fmt.Sprintf("%s / %s", FormatBytes(t.Downloaded.Get()), FormatBytes(total))
			}
			if t.Status.Get() == StatusDownloading {
				return t.Stage.Get()
			}
			return ""
		}
		rightText := func() string {
			if t.Status.Get() == StatusDownloading {
				if speed := t.SpeedBPS.Get(); speed > 0 {
					right := FormatBytes(speed) + "/s"
					total := t.Total.Get()
					dl := t.Downloaded.Get()
					if total > dl {
						etaSec := int((total - dl) / speed)
						right += " · 剩余 " + FormatDuration(etaSec)
					}
					return right
				}
			}
			if note := t.Note.Get(); note != "" {
				return note
			}
			if out := t.OutputPath.Get(); out != "" {
				return filepath.Base(out)
			}
			return ""
		}

		ui.Show(func() bool { return leftText() != "" || rightText() != "" }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
				ui.Text(leftText).Style(
					s.SingleLine(true),
					s.FontSize(11),
					s.Dynamic(func() s.Attr { return s.TextColor(tokSig.Get().TextSecondary) }),
				)
				ui.Show(func() bool { return rightText() != "" }, func() {
					ui.Text(rightText).Style(
						s.SingleLine(true),
						s.FontSize(11),
						s.Dynamic(func() s.Attr { return s.TextColor(tokSig.Get().TextSecondary) }),
					)
				})
			})
		})

		ui.Show(func() bool { return t.ErrorMsg.Get() != "" }, func() {
			yui.Alert("错误", t.ErrorMsg).Tone(yui.ToneDanger).Icon(yui.IconAlert()).FillWidth()
		})
	})
}
