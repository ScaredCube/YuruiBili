package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/ScaredCube/Yurui/theme"
	"github.com/ScaredCube/Yurui/yui"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	qrcode "github.com/skip2/go-qrcode"

	"yuruibili/bili"
)

type NavPage int

const (
	PageParse NavPage = iota
	PageDownloads
	PageSettings
)

type TaskStatus int

const (
	StatusQueued TaskStatus = iota
	StatusDownloading
	StatusPaused
	StatusCompleted
	StatusFailed
)

type windowRef struct {
	win *mygo.Window
}

func (w *windowRef) Minimize() {
	if w != nil && w.win != nil {
		w.win.Minimize()
	}
}

func (w *windowRef) ToggleMaximize() {
	if w != nil && w.win != nil {
		w.win.ToggleMaximize()
	}
}

func (w *windowRef) IsMaximized() bool {
	if w != nil && w.win != nil {
		return w.win.IsMaximized()
	}
	return false
}

func (w *windowRef) Close() {
	if w != nil && w.win != nil {
		w.win.Close()
	}
}

type episodeRow struct {
	key      string
	item     bili.EpisodeItem
	selected *ui.Signal[bool]
}

func makeEpisodeRows(seq uint64, page int, items []bili.EpisodeItem) []episodeRow {
	rows := make([]episodeRow, len(items))
	for i, ep := range items {
		rows[i] = episodeRow{
			key:      fmt.Sprintf("%d-%d-%d-%s-%d-%d", seq, page, i, ep.BVID, ep.CID, ep.EPID),
			item:     ep,
			selected: ui.NewSignal(ep.Selected),
		}
	}
	return rows
}

// parseWorkspace holds an isolated parse view state so Home and Library
// (Watch Later / Favlists) never overwrite each other.
type parseWorkspace struct {
	urlInput         *ui.Signal[string]
	parsing          *ui.Signal[bool]
	pageLoading      *ui.Signal[bool]
	pageJumpIdx      *ui.Signal[int]
	parseSeq         uint64
	parseError       *ui.Signal[string]
	parsed           *ui.Signal[*bili.ParsedMedia]
	parsedPage       *ui.Signal[int]
	parsedTotalPages *ui.Signal[int]
	parsedTotalItems *ui.Signal[int]
	episodes         *ui.Signal[[]episodeRow]
	coverBitmap      *ui.Signal[*ui.Bitmap]
	episodeFilter    *ui.Signal[string]
}

func newParseWorkspace() *parseWorkspace {
	return &parseWorkspace{
		urlInput:         ui.NewSignal(""),
		parsing:          ui.NewSignal(false),
		pageLoading:      ui.NewSignal(false),
		pageJumpIdx:      ui.NewSignal(0),
		parseError:       ui.NewSignal(""),
		parsed:           ui.NewSignal[*bili.ParsedMedia](nil),
		parsedPage:       ui.NewSignal(1),
		parsedTotalPages: ui.NewSignal(1),
		parsedTotalItems: ui.NewSignal(0),
		episodes:         ui.NewSignalFunc([]episodeRow(nil), nil),
		coverBitmap:      ui.NewSignal[*ui.Bitmap](nil),
		episodeFilter:    ui.NewSignal(""),
	}
}

func (ws *parseWorkspace) setParsedMedia(media *bili.ParsedMedia, inPlace bool) {
	if media == nil {
		ws.parsed.Set(nil)
		ws.parsedPage.Set(1)
		ws.parsedTotalPages.Set(1)
		ws.parsedTotalItems.Set(0)
		ws.episodes.Set(nil)
		ws.pageJumpIdx.Set(0)
		return
	}
	page := media.Page
	if page < 1 {
		page = 1
	}
	totalPages := media.TotalPages
	if totalPages < 1 {
		totalPages = 1
	}
	cur := ws.parsed.Peek()
	if inPlace && cur != nil {
		cur.Episodes = media.Episodes
		cur.Page = page
		cur.TotalPages = totalPages
		cur.TotalItems = media.TotalItems
		if media.CoverURL != "" {
			cur.CoverURL = media.CoverURL
		}
	} else {
		ws.parsed.Set(media)
	}
	ws.episodes.Set(makeEpisodeRows(ws.parseSeq, page, media.Episodes))
	ws.parsedTotalPages.Set(totalPages)
	ws.parsedTotalItems.Set(media.TotalItems)
	ws.parsedPage.Set(page)
	ws.episodeFilter.Set("")
	ws.pageJumpIdx.Set(clampIdx(page-1, totalPages))
}

type DownloadTask struct {
	ID             string
	Title          string
	MediaTitle     string
	Episode        bili.EpisodeItem
	QualityID      int
	CodecID        int
	AudioID        int
	Format         string
	WantVideo      bool
	WantAudio      bool
	WantCover      bool
	WantDanmu      bool
	WantSubtitle   bool
	SubtitleFormat string
	OutputDir      string
	OutputPath     *ui.Signal[string]
	Status         *ui.Signal[TaskStatus]
	Stage          *ui.Signal[string]
	ProgressVal    *ui.Signal[float64] // [0, 1] or -1 for indeterminate
	Downloaded     *ui.Signal[int64]
	Total          *ui.Signal[int64]
	SpeedBPS       *ui.Signal[int64]
	ActualQual     *ui.Signal[int]
	ActualCodec    *ui.Signal[int]
	ActualAudio    *ui.Signal[int]
	Note           *ui.Signal[string]
	ErrorMsg       *ui.Signal[string]
	CreatedAt      time.Time
	cancel         context.CancelFunc
}

func (t *DownloadTask) Progress() float64 {
	st := t.Status.Get()
	if st == StatusCompleted {
		return 1.0
	}
	if t.ProgressVal != nil {
		v := t.ProgressVal.Get()
		if v < 0 {
			if st == StatusDownloading {
				return -1
			}
			return 0
		}
		if v > 1 {
			return 1
		}
		return v
	}
	total := t.Total.Get()
	if total <= 0 {
		return 0
	}
	p := float64(t.Downloaded.Get()) / float64(total)
	if p < 0 {
		return 0
	}
	if p > 1 {
		return 1
	}
	return p
}

func (t *DownloadTask) HasMedia() bool {
	return t.WantVideo || t.WantAudio
}

func (t *DownloadTask) AssetTags() []string {
	var tags []string
	if t.Episode.Kind == bili.KindAudio {
		if t.WantAudio || t.WantVideo {
			tags = append(tags, "纯音频")
		}
	} else {
		switch {
		case t.WantVideo && t.WantAudio:
			tags = append(tags, "音视频")
		case t.WantVideo:
			tags = append(tags, "纯视频")
		case t.WantAudio:
			tags = append(tags, "纯音频")
		}
	}
	if t.WantCover {
		tags = append(tags, "封面")
	}
	if t.WantDanmu {
		tags = append(tags, "弹幕")
	}
	if t.WantSubtitle {
		tags = append(tags, "字幕")
	}
	return tags
}

// BiliApp holds the entire desktop application state.
type BiliApp struct {
	Win       *mygo.Window
	winRef    *windowRef
	maximized *ui.Signal[bool]
	Client    *bili.Client
	Cfg       bili.Config

	// Theme state
	modeTab      *ui.Signal[int] // 0 = Dark, 1 = Light
	paletteIndex *ui.Signal[int]
	contrastTab  *ui.Signal[int]
	themeSynced  bool
	lastDark     bool
	lastBgHex    string
	themePopOpen *ui.Signal[bool]

	// Navigation & Layout
	activePage   *ui.Signal[NavPage]
	activeNavKey *ui.Signal[string]
	sidebarMode  *ui.Signal[yui.SidebarMode]
	sidebarWidth *ui.Signal[float32]
	favFolders   *ui.Signal[[]bili.FavFolder]
	favLoading   *ui.Signal[bool]

	// Account & Login Dialog
	user              *ui.Signal[bili.UserInfo]
	loginOpen         *ui.Signal[bool]
	logoutPopOpen     *ui.Signal[bool]
	loginTab          *ui.Signal[int] // 0 = QR Code, 1 = Cookie
	cookieInput       *ui.Signal[string]
	qrBitmap          *ui.Signal[*ui.Bitmap]
	qrKey             string
	qrStatusText      *ui.Signal[string]
	qrStatusTone      *ui.Signal[yui.Tone]
	qrLoading         *ui.Signal[bool]
	qrCancel          context.CancelFunc
	authChecking      *ui.Signal[bool]
	ffmpegDetected    *ui.Signal[string]
	ffmpegDownloading *ui.Signal[bool]
	ffmpegProgress    *ui.Signal[float64]
	ffmpegDownloaded  *ui.Signal[int64]
	ffmpegTotal       *ui.Signal[int64]
	ffmpegStage       *ui.Signal[string]
	ffmpegSpeedBPS    *ui.Signal[int64]
	ffmpegError       *ui.Signal[string]
	ffmpegCancel      context.CancelFunc
	ffmpegGuideOpen   *ui.Signal[bool]

	// Isolated Parse Workspaces (Home vs Library collections)
	homeWS *parseWorkspace
	libWS  *parseWorkspace

	// Download Options (synced with Cfg defaults)
	qualityIdx       *ui.Signal[int]
	codecIdx         *ui.Signal[int]
	audioIdx         *ui.Signal[int]
	formatIdx        *ui.Signal[int]
	downloadVideo    *ui.Signal[bool]
	downloadAudio    *ui.Signal[bool]
	downloadCover    *ui.Signal[bool]
	downloadDanmu    *ui.Signal[bool]
	downloadSubtitle *ui.Signal[bool]
	subtitleFmtIdx   *ui.Signal[int]

	// Download Manager State
	tasks                 *ui.Signal[[]*DownloadTask]
	clearCompletedPopOpen *ui.Signal[bool]
	dlFilterTab *ui.Signal[int] // 0 = 全部, 1 = 进行中, 2 = 已完成
	taskSeq     int

	// Settings UI signals
	downloadDir      *ui.Signal[string]
	ffmpegPath       *ui.Signal[string]
	proxyURL         *ui.Signal[string]
	threadsSlider    *ui.Signal[float64]
	concurrentSlider *ui.Signal[float64]
}

func NewBiliApp() *BiliApp {
	cfg := bili.LoadConfig()
	modeTab := 0
	if !cfg.ThemeDark {
		modeTab = 1
	}
	return &BiliApp{
		maximized:         ui.NewSignal(false),
		Client:            bili.NewClient(cfg),
		Cfg:               cfg,
		modeTab:           ui.NewSignal(modeTab),
		paletteIndex:      ui.NewSignal(cfg.ThemePalette),
		contrastTab:       ui.NewSignal(cfg.ThemeContrast),
		themePopOpen:      ui.NewSignal(false),
		activePage:        ui.NewSignal(PageParse),
		activeNavKey:      ui.NewSignal("parse"),
		sidebarMode:       ui.NewSignal(yui.SidebarExpanded),
		sidebarWidth:      ui.NewSignal(float32(224)),
		favFolders:        ui.NewSignalFunc([]bili.FavFolder(nil), nil),
		favLoading:        ui.NewSignal(false),
		user:              ui.NewSignal(bili.UserInfo{}),
		loginOpen:         ui.NewSignal(false),
		logoutPopOpen:     ui.NewSignal(false),
		loginTab:          ui.NewSignal(0),
		cookieInput:       ui.NewSignal(""),
		qrBitmap:          ui.NewSignal[*ui.Bitmap](nil),
		qrStatusText:      ui.NewSignal("请使用哔哩哔哩 App 扫码登录"),
		qrStatusTone:      ui.NewSignal(yui.ToneNeutral),
		qrLoading:         ui.NewSignal(false),
		authChecking:      ui.NewSignal(false),
		ffmpegDetected:    ui.NewSignal(bili.FindFFmpeg(cfg.FFmpegPath)),
		ffmpegDownloading: ui.NewSignal(false),
		ffmpegProgress:    ui.NewSignal(0.0),
		ffmpegDownloaded:  ui.NewSignal(int64(0)),
		ffmpegTotal:       ui.NewSignal(int64(0)),
		ffmpegStage:       ui.NewSignal(""),
		ffmpegSpeedBPS:    ui.NewSignal(int64(0)),
		ffmpegError:       ui.NewSignal(""),
		ffmpegGuideOpen:   ui.NewSignal(false),
		homeWS:            newParseWorkspace(),
		libWS:             newParseWorkspace(),
		qualityIdx:        ui.NewSignal(clampIdx(cfg.QualityIndex, len(bili.VideoQualityOptions))),
		codecIdx:          ui.NewSignal(clampIdx(cfg.CodecIndex, len(bili.VideoCodecOptions))),
		audioIdx:          ui.NewSignal(clampIdx(cfg.AudioIndex, len(bili.AudioQualityOptions))),
		formatIdx:         ui.NewSignal(clampIdx(cfg.FormatIndex, len(bili.OutputFormatOptions))),
		downloadVideo:     ui.NewSignal(cfg.DownloadVideo),
		downloadAudio:     ui.NewSignal(cfg.DownloadAudio),
		downloadCover:     ui.NewSignal(cfg.DownloadCover),
		downloadDanmu:     ui.NewSignal(cfg.DownloadDanmu),
		downloadSubtitle:  ui.NewSignal(cfg.DownloadSubtitle),
		subtitleFmtIdx:    ui.NewSignal(clampIdx(cfg.SubtitleFormat, len(bili.SubtitleFormatOptions))),
		tasks:                 ui.NewSignalFunc([]*DownloadTask(nil), nil),
		clearCompletedPopOpen: ui.NewSignal(false),
		dlFilterTab:       ui.NewSignal(0),
		downloadDir:       ui.NewSignal(cfg.DownloadDir),
		ffmpegPath:        ui.NewSignal(cfg.FFmpegPath),
		proxyURL:          ui.NewSignal(cfg.ProxyURL),
		threadsSlider:     ui.NewSignal(float64(cfg.Threads)),
		concurrentSlider:  ui.NewSignal(float64(cfg.MaxConcurrent)),
	}
}

// EnableWindowController prepares a deferred WindowController wrapper before NewWindow constructs the retained view.
func (a *BiliApp) EnableWindowController() {
	if a.winRef == nil {
		a.winRef = &windowRef{}
	}
}

// AttachWindow binds the live MyGo window to the controller and synchronizes maximize and appearance state.
func (a *BiliApp) AttachWindow(win *mygo.Window) {
	a.Win = win
	if a.winRef != nil {
		a.winRef.win = win
	}
	win.Update(func() {
		a.maximized.Set(win.IsMaximized())
		a.syncWindowTheme(ui.Untrack(a.currentTokens))
	})
	win.OnMaximize(func() {
		win.Update(func() { a.maximized.Set(true) })
	})
	win.OnUnmaximize(func() {
		win.Update(func() { a.maximized.Set(false) })
	})
}

func (a *BiliApp) activeWS() *parseWorkspace {
	key := a.activeNavKey.Peek()
	if key == "watchlater" || strings.HasPrefix(key, "fav:") {
		return a.libWS
	}
	return a.homeWS
}

func (a *BiliApp) setParsedMedia(media *bili.ParsedMedia, inPlace bool) {
	a.homeWS.setParsedMedia(media, inPlace)
}

// navPageIndex maps the active sidebar selection to a sequential index for yui.TabPanels transitions.
func (a *BiliApp) navPageIndex() int {
	key := a.activeNavKey.Get()
	switch key {
	case "parse", "":
		return 0
	case "downloads":
		return 1
	case "settings":
		return 2
	case "watchlater":
		return 3
	default:
		for i, f := range a.favFolders.Get() {
			if key == fmt.Sprintf("fav:%d", f.ID) {
				return 4 + i
			}
		}
		return int(a.activePage.Get())
	}
}

func (a *BiliApp) selectMainNav(page NavPage) {
	a.activePage.Set(page)
	switch page {
	case PageParse:
		a.activeNavKey.Set("parse")
	case PageDownloads:
		a.activeNavKey.Set("downloads")
	case PageSettings:
		a.activeNavKey.Set("settings")
	}
}

func (a *BiliApp) openWatchLater() {
	a.activePage.Set(PageParse)
	a.activeNavKey.Set("watchlater")
	a.quickParseIn(a.libWS, "https://www.bilibili.com/watchlater/#/list")
}

func (a *BiliApp) openFavFolder(f bili.FavFolder) {
	a.activePage.Set(PageParse)
	a.activeNavKey.Set(fmt.Sprintf("fav:%d", f.ID))
	a.quickParseIn(a.libWS, f.URL)
}

func (a *BiliApp) refreshFavFolders() {
	u := a.user.Peek()
	if !u.IsLogin || u.UID <= 0 {
		a.favFolders.Set(nil)
		a.favLoading.Set(false)
		return
	}
	uid := u.UID
	a.favLoading.Set(true)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		folders, err := a.Client.FetchUserFavFolders(ctx, uid)
		a.runOnUI(func() {
			a.favLoading.Set(false)
			if err == nil {
				a.favFolders.Set(folders)
			}
		})
	}()
}

// StartAsyncInit refreshes buvid3, WBI keys, login state, and user favlists in the background on launch.
func (a *BiliApp) StartAsyncInit() {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		u, err := a.Client.InitSession(ctx)
		if err != nil {
			return
		}
		a.syncCookiesToConfig()
		var folders []bili.FavFolder
		if u.IsLogin && u.UID > 0 {
			folders, _ = a.Client.FetchUserFavFolders(ctx, u.UID)
		}
		a.runOnUI(func() {
			a.user.Set(u)
			a.favFolders.Set(folders)
		})
	}()
}

func (a *BiliApp) runOnUI(fn func()) {
	if a.Win != nil {
		a.Win.Update(fn)
	}
}

func (a *BiliApp) syncCookiesToConfig() {
	s, j, d, dm, b3, b4 := a.Client.ExportCookies()
	a.Cfg.SESSDATA = s
	a.Cfg.BiliJCT = j
	a.Cfg.DedeUserID = d
	a.Cfg.DedeUserIDMd5 = dm
	a.Cfg.Buvid3 = b3
	a.Cfg.Buvid4 = b4
	_ = bili.SaveConfig(a.Cfg)
}

func (a *BiliApp) saveSettings() {
	a.Cfg.DownloadDir = a.downloadDir.Peek()
	a.Cfg.FFmpegPath = a.ffmpegPath.Peek()
	a.Cfg.ProxyURL = a.proxyURL.Peek()
	a.Cfg.QualityIndex = a.qualityIdx.Peek()
	a.Cfg.CodecIndex = a.codecIdx.Peek()
	a.Cfg.AudioIndex = a.audioIdx.Peek()
	a.Cfg.FormatIndex = a.formatIdx.Peek()
	a.Cfg.DownloadVideo = a.downloadVideo.Peek()
	a.Cfg.DownloadAudio = a.downloadAudio.Peek()
	a.Cfg.DownloadCover = a.downloadCover.Peek()
	a.Cfg.DownloadDanmu = a.downloadDanmu.Peek()
	a.Cfg.DownloadSubtitle = a.downloadSubtitle.Peek()
	a.Cfg.SubtitleFormat = clampIdx(a.subtitleFmtIdx.Peek(), len(bili.SubtitleFormatOptions))
	a.Cfg.Threads = int(a.threadsSlider.Peek())
	a.Cfg.MaxConcurrent = int(a.concurrentSlider.Peek())
	a.Cfg.ThemeDark = a.modeTab.Peek() == 0
	a.Cfg.ThemePalette = a.paletteIndex.Peek()
	a.Cfg.ThemeContrast = a.contrastTab.Peek()
	a.ffmpegDetected.Set(bili.FindFFmpeg(a.Cfg.FFmpegPath))
	a.Client.ApplyConfig(a.Cfg)
	_ = bili.SaveConfig(a.Cfg)
}

func (a *BiliApp) currentContrast() theme.ContrastLevel {
	switch a.contrastTab.Get() {
	case 1:
		return theme.ContrastMedium
	case 2:
		return theme.ContrastHigh
	default:
		return theme.ContrastStandard
	}
}

func (a *BiliApp) currentTokens() theme.Tokens {
	dark := a.modeTab.Get() == 0
	presets := theme.AllPresets()
	preset := theme.PresetSakura
	idx := a.paletteIndex.Get()
	if idx >= 0 && idx < len(presets) {
		preset = presets[idx]
	}
	return theme.Build(preset, dark, a.currentContrast())
}

func (a *BiliApp) paletteOptions() []string {
	presets := theme.AllPresets()
	opts := make([]string, len(presets))
	for i, p := range presets {
		opts[i] = p.String()
	}
	return opts
}

func (a *BiliApp) syncWindowTheme(tok theme.Tokens) {
	if a.Win == nil {
		return
	}
	if !a.themeSynced || a.lastDark != tok.IsDark {
		a.lastDark = tok.IsDark
		if tok.IsDark {
			mygo.Theme.SetSource(mygo.ThemeDark)
		} else {
			mygo.Theme.SetSource(mygo.ThemeLight)
		}
	}
	bgHex := fmt.Sprintf("#%02X%02X%02X", tok.BgCanvas.R, tok.BgCanvas.G, tok.BgCanvas.B)
	if !a.themeSynced || a.lastBgHex != bgHex {
		a.lastBgHex = bgHex
		_ = a.Win.SetBackgroundColor(bgHex)
	}
	a.themeSynced = true
}

// --- Parsing ---

func (a *BiliApp) startParse() {
	a.parsePageIn(a.homeWS, 1, false)
}

func (a *BiliApp) startParseIn(ws *parseWorkspace) {
	a.parsePageIn(ws, 1, false)
}

func (a *BiliApp) quickParse(target string) {
	a.quickParseIn(a.homeWS, target)
}

func (a *BiliApp) quickParseIn(ws *parseWorkspace, target string) {
	ws.urlInput.Set(target)
	a.parsePageIn(ws, 1, false)
}

// flipParsePage flips to another page of the current collection without reloading the whole page,
// refreshing only the cover image and bottom video list.
func (a *BiliApp) flipParsePage(ws *parseWorkspace, page int) {
	if ws.parsed.Peek() == nil {
		a.parsePageIn(ws, page, false)
		return
	}
	a.parsePageIn(ws, page, true)
}

func (a *BiliApp) parsePageIn(ws *parseWorkspace, page int, inPlace bool) {
	raw := strings.TrimSpace(ws.urlInput.Peek())
	if raw == "" {
		yui.ShowToast("请输入链接", "支持视频、番剧、课程、收藏夹、UP空间与音频链接。", yui.ToneWarning)
		return
	}
	if ws.parsing.Peek() || ws.pageLoading.Peek() {
		return
	}
	if page < 1 {
		page = 1
	}

	ws.parseSeq++
	seq := ws.parseSeq
	ws.parseError.Set("")
	prevCoverURL := ""
	hadCover := ws.coverBitmap.Peek() != nil
	existing := ws.parsed.Peek()
	if inPlace && existing != nil {
		ws.pageLoading.Set(true)
		prevCoverURL = existing.CoverURL
	} else {
		inPlace = false
		ws.parsing.Set(true)
		ws.coverBitmap.Set(nil)
		hadCover = false
		ws.pageJumpIdx.Set(0)
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		media, err := a.Client.ParseURLPage(ctx, raw, page)

		a.runOnUI(func() {
			if ws.parseSeq != seq {
				return
			}
			if inPlace {
				ws.pageLoading.Set(false)
			} else {
				ws.parsing.Set(false)
			}
			if err != nil {
				ws.parseError.Set(err.Error())
				curPage := ws.parsedPage.Peek()
				if curPage > 0 {
					ws.pageJumpIdx.Set(clampIdx(curPage-1, ws.parsedTotalPages.Peek()))
				}
				return
			}
			ws.setParsedMedia(media, inPlace)
		})

		if err == nil && media != nil && media.CoverURL != "" && (!inPlace || media.CoverURL != prevCoverURL || !hadCover) {
			if img, imgErr := a.Client.FetchImage(ctx, media.CoverURL); imgErr == nil && img != nil {
				bmp := ui.NewBitmap(img)
				a.runOnUI(func() {
					if ws.parseSeq == seq {
						ws.coverBitmap.Set(bmp)
					}
				})
			}
		}
	}()
}

// --- QR Code & Cookie Login ---

func (a *BiliApp) openLoginDialog() {
	a.loginOpen.Set(true)
	if a.loginTab.Peek() == 0 && !a.user.Peek().IsLogin {
		a.startQRCodeLogin()
	}
}

func (a *BiliApp) stopQRPolling() {
	if a.qrCancel != nil {
		a.qrCancel()
		a.qrCancel = nil
	}
}

func (a *BiliApp) startQRCodeLogin() {
	a.stopQRPolling()
	a.qrLoading.Set(true)
	a.qrBitmap.Set(nil)
	a.qrStatusText.Set("正在获取登录二维码...")
	a.qrStatusTone.Set(yui.ToneNeutral)

	ctx, cancel := context.WithCancel(context.Background())
	a.qrCancel = cancel

	go func() {
		res, err := a.Client.GenerateQRCode(ctx)
		if err != nil {
			a.runOnUI(func() {
				a.qrLoading.Set(false)
				a.qrStatusText.Set("获取二维码失败: " + err.Error())
				a.qrStatusTone.Set(yui.ToneDanger)
			})
			return
		}
		qr, err := qrcode.New(res.URL, qrcode.Medium)
		if err != nil {
			a.runOnUI(func() {
				a.qrLoading.Set(false)
				a.qrStatusText.Set("渲染二维码失败")
				a.qrStatusTone.Set(yui.ToneDanger)
			})
			return
		}
		img := qr.Image(200)
		bmp := ui.NewBitmap(img)

		a.runOnUI(func() {
			a.qrLoading.Set(false)
			a.qrKey = res.QRCodeKey
			a.qrBitmap.Set(bmp)
			a.qrStatusText.Set("请使用哔哩哔哩 App 扫码登录")
			a.qrStatusTone.Set(yui.ToneAccent)
		})

		ticker := time.NewTicker(1500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				poll, err := a.Client.PollQRCode(ctx, res.QRCodeKey)
				if err != nil {
					continue
				}
				switch poll.Code {
				case 0:
					u, _ := a.Client.FetchNav(ctx)
					a.syncCookiesToConfig()
					var folders []bili.FavFolder
					if u.IsLogin && u.UID > 0 {
						folders, _ = a.Client.FetchUserFavFolders(ctx, u.UID)
					}
					a.runOnUI(func() {
						a.user.Set(u)
						a.favFolders.Set(folders)
						a.qrStatusText.Set("登录成功")
						a.qrStatusTone.Set(yui.ToneSuccess)
						a.loginOpen.Set(false)
						a.stopQRPolling()
					})
					return
				case 86090:
					a.runOnUI(func() {
						a.qrStatusText.Set("已扫描，请在手机端确认")
						a.qrStatusTone.Set(yui.ToneWarning)
					})
				case 86038:
					a.runOnUI(func() {
						a.qrStatusText.Set("二维码已过期，请刷新")
						a.qrStatusTone.Set(yui.ToneDanger)
					})
					return
				}
			}
		}
	}()
}

func (a *BiliApp) loginWithCookie() {
	raw := strings.TrimSpace(a.cookieInput.Peek())
	if raw == "" {
		yui.ShowToast("Cookie 不能为空", "请粘贴 SESSDATA 或完整 Cookie。", yui.ToneWarning)
		return
	}
	a.authChecking.Set(true)
	a.Client.SetCookieString(raw)

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		u, err := a.Client.FetchNav(ctx)
		var folders []bili.FavFolder
		if err == nil && u.IsLogin && u.UID > 0 {
			folders, _ = a.Client.FetchUserFavFolders(ctx, u.UID)
		}
		a.runOnUI(func() {
			a.authChecking.Set(false)
			if err != nil || !u.IsLogin {
				a.Client.ClearAuthCookies()
				a.user.Set(bili.UserInfo{})
				a.favFolders.Set(nil)
				a.qrStatusText.Set("Cookie 无效或已过期")
				a.qrStatusTone.Set(yui.ToneDanger)
				return
			}
			a.user.Set(u)
			a.favFolders.Set(folders)
			a.cookieInput.Set("")
			a.syncCookiesToConfig()
			a.loginOpen.Set(false)
		})
	}()
}

func (a *BiliApp) logout() {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		a.Client.Logout(ctx)
		a.syncCookiesToConfig()
		a.runOnUI(func() {
			a.user.Set(bili.UserInfo{})
			a.favFolders.Set(nil)
			key := a.activeNavKey.Peek()
			if key == "watchlater" || strings.HasPrefix(key, "fav:") {
				a.selectMainNav(PageParse)
			}
		})
	}()
	yui.ShowToast("已退出登录", "已清除本地登录凭证。", yui.ToneNeutral)
}

// --- Download Queue & Scheduler ---

func (a *BiliApp) enqueueEpisodes(ws *parseWorkspace, eps []bili.EpisodeItem) {
	if len(eps) == 0 {
		yui.ShowToast("未选择内容", "请至少勾选一项。", yui.ToneWarning)
		return
	}
	wantVideo := a.downloadVideo.Peek()
	wantAudio := a.downloadAudio.Peek()
	wantCover := a.downloadCover.Peek()
	wantDanmu := a.downloadDanmu.Peek()
	wantSubtitle := a.downloadSubtitle.Peek()
	if !wantVideo && !wantAudio && !wantCover && !wantDanmu && !wantSubtitle {
		yui.ShowToast("未选择下载内容", "请至少勾选视频、音频、封面、弹幕或字幕之一。", yui.ToneWarning)
		return
	}

	a.saveSettings()
	qOpt := bili.VideoQualityOptions[a.qualityIdx.Peek()]
	cOpt := bili.VideoCodecOptions[a.codecIdx.Peek()]
	aOpt := bili.AudioQualityOptions[a.audioIdx.Peek()]
	fmtStr := bili.OutputFormatOptions[a.formatIdx.Peek()]
	subFmt := bili.SubtitleFormatOptions[clampIdx(a.subtitleFmtIdx.Peek(), len(bili.SubtitleFormatOptions))]

	mediaTitle := ""
	if ws != nil {
		if parsed := ws.parsed.Peek(); parsed != nil {
			mediaTitle = parsed.Title
		}
	}

	list := append([]*DownloadTask(nil), a.tasks.Peek()...)
	for _, ep := range eps {
		a.taskSeq++
		title := ep.Title
		if mediaTitle != "" && len(eps) > 1 && !strings.Contains(title, mediaTitle) {
			title = fmt.Sprintf("%s - P%02d %s", mediaTitle, ep.Index, ep.Title)
		}
		epVideo := wantVideo && ep.Kind != bili.KindAudio
		epAudio := wantAudio
		if ep.Kind == bili.KindAudio && !epAudio && wantVideo {
			epAudio = true
		}
		epDanmu := wantDanmu && ep.Kind != bili.KindAudio
		epSub := wantSubtitle && ep.Kind != bili.KindAudio
		taskFmt := fmtStr
		if ep.Kind == bili.KindAudio || (!epVideo && epAudio) {
			taskFmt = "m4a"
		}
		task := &DownloadTask{
			ID:             fmt.Sprintf("dl-%d-%d", time.Now().UnixMilli(), a.taskSeq),
			Title:          title,
			MediaTitle:     mediaTitle,
			Episode:        ep,
			QualityID:      qOpt.ID,
			CodecID:        cOpt.ID,
			AudioID:        aOpt.ID,
			Format:         taskFmt,
			WantVideo:      epVideo,
			WantAudio:      epAudio,
			WantCover:      wantCover,
			WantDanmu:      epDanmu,
			WantSubtitle:   epSub,
			SubtitleFormat: subFmt,
			OutputDir:      a.Cfg.DownloadDir,
			OutputPath:     ui.NewSignal(""),
			Status:         ui.NewSignal(StatusQueued),
			Stage:          ui.NewSignal("排队中"),
			ProgressVal:    ui.NewSignal(0.0),
			Downloaded:     ui.NewSignal(int64(0)),
			Total:          ui.NewSignal(int64(0)),
			SpeedBPS:       ui.NewSignal(int64(0)),
			ActualQual:     ui.NewSignal(0),
			ActualCodec:    ui.NewSignal(0),
			ActualAudio:    ui.NewSignal(0),
			Note:           ui.NewSignal(""),
			ErrorMsg:       ui.NewSignal(""),
			CreatedAt:      time.Now(),
		}
		list = append([]*DownloadTask{task}, list...)
	}
	a.tasks.Set(list)

	a.scheduleDownloads()
	yui.ShowToast("已加入下载队列", fmt.Sprintf("新增 %d 个任务。", len(eps)), yui.ToneSuccess)
	a.selectMainNav(PageDownloads)
}

func (a *BiliApp) scheduleDownloads() {
	list := a.tasks.Peek()
	running := 0
	for _, t := range list {
		if t.Status.Peek() == StatusDownloading {
			running++
		}
	}
	limit := a.Cfg.MaxConcurrent
	if limit < 1 {
		limit = 2
	}
	for i := len(list) - 1; i >= 0 && running < limit; i-- {
		t := list[i]
		if t.Status.Peek() == StatusQueued {
			a.startTask(t)
			running++
		}
	}
}

func (a *BiliApp) startTask(t *DownloadTask) {
	ctx, cancel := context.WithCancel(context.Background())
	t.cancel = cancel
	t.Status.Set(StatusDownloading)
	t.Stage.Set("准备中")
	if t.ProgressVal != nil {
		t.ProgressVal.Set(-1)
	}
	t.Downloaded.Set(0)
	t.Total.Set(0)
	t.ErrorMsg.Set("")
	t.Note.Set("")

	subFmt := t.SubtitleFormat
	if subFmt == "" {
		subFmt = bili.SubtitleFormatOptions[clampIdx(a.Cfg.SubtitleFormat, len(bili.SubtitleFormatOptions))]
	}
	opts := bili.DownloadOptions{
		OutputDir:        t.OutputDir,
		BaseFileName:     t.Title,
		Format:           t.Format,
		QualityID:        t.QualityID,
		CodecID:          t.CodecID,
		AudioID:          t.AudioID,
		Threads:          a.Cfg.Threads,
		FFmpegPath:       a.Cfg.FFmpegPath,
		DownloadVideo:    t.WantVideo,
		DownloadAudio:    t.WantAudio,
		DownloadCover:    t.WantCover,
		DownloadDanmu:    t.WantDanmu,
		DownloadSubtitle: t.WantSubtitle,
		SubtitleFormat:   subFmt,
	}

	go func() {
		res, err := a.Client.DownloadEpisode(ctx, t.Episode, opts, func(u bili.ProgressUpdate) {
			a.runOnUI(func() {
				if t.Status.Peek() != StatusDownloading {
					return
				}
				t.Stage.Set(u.Stage)
				if t.ProgressVal != nil {
					t.ProgressVal.Set(u.Progress)
				}
				if u.Total > 0 {
					t.Downloaded.Set(u.Downloaded)
					t.Total.Set(u.Total)
				} else if u.Progress < 0 {
					t.Downloaded.Set(0)
					t.Total.Set(0)
				}
				t.SpeedBPS.Set(u.SpeedBPS)
				if u.Quality > 0 {
					t.ActualQual.Set(u.Quality)
				}
				if u.Codec > 0 {
					t.ActualCodec.Set(u.Codec)
				}
				if u.Audio > 0 {
					t.ActualAudio.Set(u.Audio)
				}
			})
		})

		a.runOnUI(func() {
			t.cancel = nil
			t.SpeedBPS.Set(0)
			if err != nil {
				if ctx.Err() == context.Canceled {
					t.Status.Set(StatusPaused)
					t.Stage.Set("已暂停")
					if t.ProgressVal != nil && t.ProgressVal.Peek() < 0 {
						t.ProgressVal.Set(0)
					}
				} else {
					t.Status.Set(StatusFailed)
					t.Stage.Set("失败")
					t.ErrorMsg.Set(err.Error())
					if t.ProgressVal != nil && t.ProgressVal.Peek() < 0 {
						t.ProgressVal.Set(0)
					}
				}
			} else if res != nil {
				t.Status.Set(StatusCompleted)
				t.Stage.Set("已完成")
				if t.ProgressVal != nil {
					t.ProgressVal.Set(1.0)
				}
				t.OutputPath.Set(res.OutputPath)
				t.ActualQual.Set(res.ActualQuality)
				t.ActualCodec.Set(res.ActualCodec)
				t.ActualAudio.Set(res.ActualAudio)
				t.Note.Set(res.Note)
				if total := t.Total.Peek(); total > 0 {
					t.Downloaded.Set(total)
				}
			}
			a.scheduleDownloads()
		})
	}()
}

func (a *BiliApp) pauseTask(t *DownloadTask) {
	st := t.Status.Peek()
	if st == StatusDownloading && t.cancel != nil {
		t.cancel()
		t.Status.Set(StatusPaused)
		t.Stage.Set("暂停中")
	} else if st == StatusQueued {
		t.Status.Set(StatusPaused)
		t.Stage.Set("已暂停")
	}
}

func (a *BiliApp) resumeTask(t *DownloadTask) {
	st := t.Status.Peek()
	if st == StatusPaused || st == StatusFailed {
		t.Status.Set(StatusQueued)
		t.Stage.Set("排队中")
		t.ErrorMsg.Set("")
		a.scheduleDownloads()
	}
}

func (a *BiliApp) removeTask(id string) {
	list := a.tasks.Peek()
	for i, t := range list {
		if t.ID == id {
			if t.cancel != nil {
				t.cancel()
			}
			next := make([]*DownloadTask, 0, len(list)-1)
			next = append(next, list[:i]...)
			next = append(next, list[i+1:]...)
			a.tasks.Set(next)
			a.scheduleDownloads()
			return
		}
	}
}

func (a *BiliApp) activeDownloadCount() (running int, totalSpeed int64) {
	for _, t := range a.tasks.Get() {
		if t.Status.Get() == StatusDownloading {
			running++
			totalSpeed += t.SpeedBPS.Get()
		}
	}
	return running, totalSpeed
}

// --- FFmpeg One-Click Setup (Windows Download / Linux & macOS Guide) ---

func (a *BiliApp) triggerFFmpegSetup() {
	if runtime.GOOS != "windows" {
		a.ffmpegGuideOpen.Set(true)
		return
	}
	if a.ffmpegDownloading.Peek() {
		return
	}
	a.ffmpegDownloading.Set(true)
	a.ffmpegProgress.Set(0)
	a.ffmpegDownloaded.Set(0)
	a.ffmpegTotal.Set(0)
	a.ffmpegSpeedBPS.Set(0)
	a.ffmpegStage.Set("准备下载 FFmpeg...")
	a.ffmpegError.Set("")

	ctx, cancel := context.WithCancel(context.Background())
	a.ffmpegCancel = cancel

	go func() {
		exePath, err := a.Client.DownloadWindowsFFmpeg(ctx, bili.AppRunDir(), func(p bili.FFmpegProgress) {
			a.runOnUI(func() {
				if !a.ffmpegDownloading.Peek() {
					return
				}
				a.ffmpegStage.Set(p.Stage)
				a.ffmpegDownloaded.Set(p.Downloaded)
				a.ffmpegTotal.Set(p.Total)
				a.ffmpegSpeedBPS.Set(p.SpeedBPS)
				if p.Total > 0 {
					prog := float64(p.Downloaded) / float64(p.Total)
					if prog > 1 {
						prog = 1
					}
					a.ffmpegProgress.Set(prog)
				}
			})
		})

		a.runOnUI(func() {
			a.ffmpegDownloading.Set(false)
			a.ffmpegCancel = nil
			a.ffmpegSpeedBPS.Set(0)
			if err != nil {
				if ctx.Err() == context.Canceled {
					a.ffmpegStage.Set("")
					a.ffmpegError.Set("")
				} else {
					a.ffmpegError.Set(err.Error())
				}
				return
			}
			a.ffmpegProgress.Set(1)
			a.ffmpegStage.Set("")
			a.ffmpegError.Set("")
			a.ffmpegPath.Set("")
			a.ffmpegDetected.Set(exePath)
			a.saveSettings()
		})
	}()
	yui.ShowToast("开始下载 FFmpeg", "完成后将仅保留 ffmpeg.exe 并自动清理压缩包。", yui.ToneAccent)
}

func (a *BiliApp) cancelFFmpegDownload() {
	if a.ffmpegCancel != nil {
		a.ffmpegCancel()
		a.ffmpegCancel = nil
	}
	a.ffmpegDownloading.Set(false)
	a.ffmpegSpeedBPS.Set(0)
}

// --- Native Folder Picker, Clipboard & OS Helpers ---

func readClipboard() string {
	if c := ui.Current(); c != nil {
		return c.Clipboard().Text()
	}
	return ""
}

func writeClipboard(text string) {
	if c := ui.Current(); c != nil {
		c.Clipboard().SetText(text)
	}
}

func (a *BiliApp) pickDownloadDir() {
	win := a.Win
	cur := a.downloadDir.Peek()
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:            win,
			Title:             "选择下载目录",
			DefaultPath:       cur,
			Directory:         true,
			CreateDirectories: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		chosen := paths[0]
		a.runOnUI(func() {
			a.downloadDir.Set(chosen)
			a.saveSettings()
		})
	}()
}

func (a *BiliApp) pickFFmpegBinary() {
	win := a.Win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: win,
			Title:  "选择 FFmpeg 可执行文件",
		})
		if err != nil || len(paths) == 0 {
			return
		}
		chosen := paths[0]
		a.runOnUI(func() {
			a.ffmpegPath.Set(chosen)
			a.saveSettings()
		})
	}()
}

func OpenURL(rawURL string) {
	u := strings.TrimSpace(rawURL)
	if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
		return
	}
	switch runtime.GOOS {
	case "windows":
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
	case "darwin":
		_ = exec.Command("open", u).Start()
	default:
		_ = exec.Command("xdg-open", u).Start()
	}
}

func episodeBVID(ep bili.EpisodeItem) string {
	if ep.BVID != "" {
		return ep.BVID
	}
	if ep.AID > 0 {
		return bili.AIDToBVID(ep.AID)
	}
	return ""
}

func episodeWebURL(ep bili.EpisodeItem) string {
	switch ep.Kind {
	case bili.KindAudio:
		if ep.SID > 0 {
			return fmt.Sprintf("https://www.bilibili.com/audio/au%d", ep.SID)
		}
	case bili.KindBangumi:
		if ep.EPID > 0 {
			return fmt.Sprintf("https://www.bilibili.com/bangumi/play/ep%d", ep.EPID)
		}
	case bili.KindCheese:
		if ep.EPID > 0 {
			return fmt.Sprintf("https://www.bilibili.com/cheese/play/ep%d", ep.EPID)
		}
	}
	if bvid := episodeBVID(ep); bvid != "" {
		return "https://www.bilibili.com/video/" + bvid
	}
	if ep.AID > 0 {
		return fmt.Sprintf("https://www.bilibili.com/video/av%d", ep.AID)
	}
	return ""
}

func OpenFolder(dir string) {
	if dir == "" {
		return
	}
	_ = os.MkdirAll(dir, 0o755)
	abs, err := filepath.Abs(dir)
	if err == nil {
		dir = abs
	}
	switch runtime.GOOS {
	case "windows":
		_ = exec.Command("explorer.exe", dir).Start()
	case "darwin":
		_ = exec.Command("open", dir).Start()
	default:
		_ = exec.Command("xdg-open", dir).Start()
	}
}

// --- Formatting Helpers ---

func FormatDuration(sec int) string {
	if sec <= 0 {
		return "--:--"
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

func FormatBytes(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024.0)
	case n < 1024*1024*1024:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024.0*1024.0))
	default:
		return fmt.Sprintf("%.2f GB", float64(n)/(1024.0*1024.0*1024.0))
	}
}

func clampIdx(v, length int) int {
	if v < 0 || v >= length {
		return 0
	}
	return v
}
