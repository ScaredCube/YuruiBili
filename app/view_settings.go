package app

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/ScaredCube/Yurui/theme"
	"github.com/ScaredCube/Yurui/yui"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yuruibili/bili"
)

func (a *BiliApp) renderSettingsPage() {
	tokSig := theme.Signal()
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
	formatLabels := []string{"MP4 (.mp4)", "MKV (.mkv)"}
	subFmtLabels := make([]string, len(bili.SubtitleFormatOptions))
	for i, o := range bili.SubtitleFormatOptions {
		subFmtLabels[i] = strings.ToUpper(o) + " (." + o + ")"
	}

	captionStyle := s.Dynamic(func() s.Attr {
		tok := tokSig.Get()
		return s.Of(s.FontSize(tok.Type.Caption), s.TextColor(tok.TextSecondary))
	})

	yui.Scroll().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(16, 16, 36, 16), s.Gap(14)).Children(func() {
			// 1. Storage & FFmpeg
			yui.Card().FillWidth().Padding(16).Gap(12).Children(func() {
				yui.CardHeader("存储与 FFmpeg", "")

				yui.Field("下载目录", "", false, func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						yui.Input(a.downloadDir).Label("下载目录").Icon(yui.IconFolder()).Grow(1).OnChange(a.saveSettings)
						yui.Button("选择").Icon(yui.IconFolder()).OnClick(a.pickDownloadDir)
						yui.GhostButton("打开").Icon(appIconFolderOpen()).OnClick(func() {
							OpenFolder(a.downloadDir.Peek())
						})
					})
				})

				yui.Field("FFmpeg 路径", "", false, func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						yui.Input(a.ffmpegPath).
							Label("FFmpeg 路径").
							Placeholder("留空自动检测").
							Icon(yui.IconTerminal()).
							Grow(1).
							OnChange(a.saveSettings)
						yui.Button("浏览").Icon(appIconFolderOpen()).OnClick(a.pickFFmpegBinary)
						yui.GhostButton("检测").Icon(appIconRefresh()).OnClick(func() {
							detected := bili.FindFFmpeg(a.ffmpegPath.Peek())
							a.ffmpegDetected.Set(detected)
							if detected != "" {
								yui.ShowToast("FFmpeg 已就绪", detected, yui.ToneSuccess)
							} else {
								yui.ShowToast("未检测到 FFmpeg", "", yui.ToneWarning)
							}
						})
						if runtime.GOOS == "windows" {
							ui.Show(a.ffmpegDownloading, func() {
								yui.DangerButton("取消").Icon(yui.IconClose()).OnClick(a.cancelFFmpegDownload)
							}, func() {
								yui.PrimaryButton("一键下载").Icon(yui.IconDownload()).OnClick(a.triggerFFmpegSetup)
							})
						} else {
							yui.PrimaryButton("安装命令").Icon(yui.IconTerminal()).OnClick(a.triggerFFmpegSetup)
						}
					})
				})

				ui.Show(a.ffmpegDownloading, func() {
					metricText := func() string {
						if total := a.ffmpegTotal.Get(); total > 0 {
							metric := fmt.Sprintf("%s / %s", FormatBytes(a.ffmpegDownloaded.Get()), FormatBytes(total))
							if speed := a.ffmpegSpeedBPS.Get(); speed > 0 {
								metric += " · " + FormatBytes(speed) + "/s"
							}
							return metric
						}
						return fmt.Sprintf("%.1f%%", a.ffmpegProgress.Get()*100)
					}
					ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
							ui.Text(a.ffmpegStage).Style(
								s.SingleLine(true),
								s.FontSize(11),
								s.Dynamic(func() s.Attr { return s.TextColor(tokSig.Get().TextSecondary) }),
							)
							ui.Text(metricText).Style(
								s.SingleLine(true),
								s.FontSize(11),
								s.Dynamic(func() s.Attr { return s.TextColor(tokSig.Get().Accent) }),
							)
						})
						yui.Progress(a.ffmpegProgress).Tone(yui.ToneAccent).Size(yui.SizeSM).FillWidth()
					})
				})

				ui.Show(func() bool { return a.ffmpegError.Get() != "" }, func() {
					yui.Alert("下载失败", a.ffmpegError).Tone(yui.ToneDanger).Icon(yui.IconAlert()).FillWidth()
				})

				ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
					ui.Text("配置：" + bili.ConfigPath()).Style(
						s.SingleLine(true),
						s.FontSize(11),
						s.Dynamic(func() s.Attr { return s.TextColor(tokSig.Get().TextSecondary) }),
					)
					ui.Show(func() bool { return a.ffmpegDetected.Get() != "" }, func() {
						yui.Badge("FFmpeg 就绪").Tone(yui.ToneSuccess).Size(yui.SizeSM).Icon(yui.IconSuccess())
					}, func() {
						yui.Badge("未检测到 FFmpeg").Tone(yui.ToneWarning).Size(yui.SizeSM).Icon(yui.IconAlert())
					})
				})
			})

			// 2. Default Media & Subtitle Options
			yui.Card().FillWidth().Padding(16).Gap(12).Children(func() {
				yui.CardHeader("画质与字幕", "")

				ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Gap(6)).Children(func() {
						ui.Text("默认画质").Style(captionStyle)
						yui.Dropdown(a.qualityIdx, qualityLabels).FillWidth().OnChange(a.saveSettings)
					})
					ui.Column().Style(s.Grow(1), s.Gap(6)).Children(func() {
						ui.Text("默认编码").Style(captionStyle)
						yui.Dropdown(a.codecIdx, codecLabels).FillWidth().OnChange(a.saveSettings)
					})
				})

				ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Gap(6)).Children(func() {
						ui.Text("默认音质").Style(captionStyle)
						yui.Dropdown(a.audioIdx, audioLabels).FillWidth().OnChange(a.saveSettings)
					})
					ui.Column().Style(s.Grow(1), s.Gap(6)).Children(func() {
						ui.Text("封装格式").Style(captionStyle)
						yui.Dropdown(a.formatIdx, formatLabels).FillWidth().OnChange(a.saveSettings)
					})
				})

				ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
					ui.Column().Style(s.Width(220), s.Gap(6)).Children(func() {
						ui.Text("字幕格式").Style(captionStyle)
						yui.Dropdown(a.subtitleFmtIdx, subFmtLabels).FillWidth().OnChange(a.saveSettings)
					})
					ui.Row().Style(s.Grow(1), s.Gap(12), s.Padding(16, 0, 0, 8), s.Align(s.Center)).Children(func() {
						yui.Switch(a.downloadVideo, "视频").Size(yui.SizeSM).OnChange(a.saveSettings)
						yui.Switch(a.downloadAudio, "音频").Size(yui.SizeSM).OnChange(a.saveSettings)
						yui.Switch(a.downloadCover, "封面").Size(yui.SizeSM).OnChange(a.saveSettings)
						yui.Switch(a.downloadDanmu, "弹幕").Size(yui.SizeSM).OnChange(a.saveSettings)
						yui.Switch(a.downloadSubtitle, "字幕").Size(yui.SizeSM).OnChange(a.saveSettings)
					})
				})
			})

			// 3. Engine & Network
			yui.Card().FillWidth().Padding(16).Gap(12).Children(func() {
				yui.CardHeader("下载与网络", "")

				ui.Row().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
							ui.Text("单任务线程数").Style(captionStyle)
							ui.Text(func() string { return fmt.Sprintf("%.0f", a.threadsSlider.Get()) }).Style(
								s.FontWeight(s.Semibold),
								s.Dynamic(func() s.Attr {
									tok := tokSig.Get()
									return s.Of(s.FontSize(tok.Type.Caption), s.TextColor(tok.TextPrimary))
								}),
							)
						})
						yui.StepSlider(a.threadsSlider, 1, 16, 1).FillWidth().OnChange(a.saveSettings)
					})

					ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
							ui.Text("最大并发任务").Style(captionStyle)
							ui.Text(func() string { return fmt.Sprintf("%.0f", a.concurrentSlider.Get()) }).Style(
								s.FontWeight(s.Semibold),
								s.Dynamic(func() s.Attr {
									tok := tokSig.Get()
									return s.Of(s.FontSize(tok.Type.Caption), s.TextColor(tok.TextPrimary))
								}),
							)
						})
						yui.StepSlider(a.concurrentSlider, 1, 5, 1).FillWidth().OnChange(a.saveSettings)
					})
				})

				yui.Field("代理地址", "", false, func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						yui.Input(a.proxyURL).Label("代理地址").Placeholder("http://127.0.0.1:7890").Icon(appIconGlobe()).Grow(1)
						yui.Button("应用").Icon(yui.IconCheck()).OnClick(func() {
							a.saveSettings()
							yui.ShowToast("已保存代理设置", "", yui.ToneSuccess)
						})
					})
				})
			})

			ui.Box().Style(s.Height(16))
		})
	})
}
