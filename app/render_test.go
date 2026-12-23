package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"yuruibili/bili"
)

func newDemoApp() *BiliApp {
	a := NewBiliApp()
	a.user.Set(bili.UserInfo{IsLogin: true, Username: "YuruiUser", UID: 10086, VIPStatus: 1})
	a.favFolders.Set([]bili.FavFolder{
		{ID: 101, MID: 10086, Title: "默认收藏夹", MediaCount: 42, URL: "https://space.bilibili.com/10086/favlist?fid=101"},
		{ID: 102, MID: 10086, Title: "4K 纪录片与风景", MediaCount: 18, URL: "https://space.bilibili.com/10086/favlist?fid=102"},
		{ID: 103, MID: 10086, Title: "音乐 Live 现场", MediaCount: 27, URL: "https://space.bilibili.com/10086/favlist?fid=103"},
	})
	a.homeWS.urlInput.Set("https://www.bilibili.com/video/BV17x411w7KC")
	a.homeWS.parseSeq = 1
	a.setParsedMedia(&bili.ParsedMedia{
		Kind:       bili.KindVideo,
		Category:   "投稿视频",
		Title:      "【官方MV】保加利亚妖王 Azis - Hop 4K 修复版",
		Author:     "哔哩哔哩精选",
		BVID:       "BV17x411w7KC",
		Page:       1,
		TotalPages: 5,
		TotalItems: 180,
		Episodes: []bili.EpisodeItem{
			{Index: 1, Title: "P1 主视频 4K 60帧", SubTitle: "P1 · BV17x411w7KC", Duration: 215, Selected: true},
			{Index: 2, Title: "P2 幕后花絮与制作访谈", SubTitle: "P2 · BV17x411w7KC", Duration: 482, Selected: true},
			{Index: 3, Title: "P3 现场 Live 版本", SubTitle: "P3 · BV17x411w7KC", Duration: 310, Badge: "会员", Selected: false},
		},
	}, false)
	a.tasks.Set([]*DownloadTask{
		{
			ID:          "t1",
			Title:       "【官方MV】保加利亚妖王 Azis - Hop - P01 主视频 4K 60帧",
			QualityID:   120,
			CodecID:     12,
			Format:      "mp4",
			WantVideo:   true,
			WantAudio:   true,
			WantCover:   true,
			WantDanmu:   true,
			OutputPath:  ui.NewSignal(""),
			Status:      ui.NewSignal(StatusDownloading),
			Stage:       ui.NewSignal("下载视频流"),
			ProgressVal: ui.NewSignal(0.56),
			Downloaded:  ui.NewSignal(int64(68 * 1024 * 1024)),
			Total:       ui.NewSignal(int64(120 * 1024 * 1024)),
			SpeedBPS:    ui.NewSignal(int64(14 * 1024 * 1024)),
			ActualQual:  ui.NewSignal(120),
			ActualCodec: ui.NewSignal(12),
			ActualAudio: ui.NewSignal(0),
			Note:        ui.NewSignal(""),
			ErrorMsg:    ui.NewSignal(""),
			CreatedAt:   time.Now(),
		},
		{
			ID:          "t2",
			Title:       "【官方MV】保加利亚妖王 Azis - Hop - P02 幕后花絮",
			QualityID:   80,
			CodecID:     7,
			Format:      "mkv",
			WantVideo:   true,
			WantAudio:   true,
			OutputPath:  ui.NewSignal("C:\\Users\\Demo\\Downloads\\YuruiBili\\P02.mkv"),
			Status:      ui.NewSignal(StatusCompleted),
			Stage:       ui.NewSignal("已完成"),
			ProgressVal: ui.NewSignal(1.0),
			Downloaded:  ui.NewSignal(int64(92 * 1024 * 1024)),
			Total:       ui.NewSignal(int64(92 * 1024 * 1024)),
			SpeedBPS:    ui.NewSignal(int64(0)),
			ActualQual:  ui.NewSignal(80),
			ActualCodec: ui.NewSignal(7),
			ActualAudio: ui.NewSignal(0),
			Note:        ui.NewSignal(""),
			ErrorMsg:    ui.NewSignal(""),
			CreatedAt:   time.Now(),
		},
	})
	return a
}

func previewOutputDir(t *testing.T) string {
	t.Helper()
	if dir := os.Getenv("YURUIBILI_PREVIEW_DIR"); dir != "" {
		return dir
	}
	return t.TempDir()
}

func savePreview(t *testing.T, a *BiliApp, name string) {
	t.Helper()
	img := ui.Render(a.View, 1120, 740, 1.0)
	outPath := filepath.Join(previewOutputDir(t), name)
	f, err := os.Create(outPath)
	if err != nil {
		t.Fatalf("create %s: %v", outPath, err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode %s: %v", outPath, err)
	}
	t.Logf("Saved preview: %s", outPath)
}

func TestRenderPreviews(t *testing.T) {
	a := newDemoApp()
	a.selectMainNav(PageParse)
	savePreview(t, a, "preview_parse.png")

	a.selectMainNav(PageDownloads)
	savePreview(t, a, "preview_downloads.png")

	a.selectMainNav(PageSettings)
	savePreview(t, a, "preview_settings.png")
}

func TestReactiveGraphZeroDiagnostics(t *testing.T) {
	a := newDemoApp()
	a.EnableWindowController()
	tt := ui.NewTester(a.View, 1120, 740)
	defer tt.Close()

	// Switch across pages, toggle theme mode, open appearance popover, and toggle login dialog.
	a.selectMainNav(PageDownloads)
	tt.Frame()
	a.selectMainNav(PageSettings)
	tt.Frame()
	a.modeTab.Set(1)
	tt.Frame()
	a.themePopOpen.Set(true)
	tt.Frame()
	a.themePopOpen.Set(false)
	a.loginOpen.Set(true)
	tt.Frame()
	a.logoutPopOpen.Set(true)
	tt.Frame()
	a.logoutPopOpen.Set(false)
	a.loginOpen.Set(false)
	a.maximized.Set(true)
	tt.Frame()


	// Also test logged-out login dialog (QR + Cookie tabs), in-place page flip, and task state transition.
	a.user.Set(bili.UserInfo{})
	a.loginOpen.Set(true)
	a.loginTab.Set(1)
	tt.Frame()
	a.loginOpen.Set(false)
	tt.Frame()

	a.selectMainNav(PageParse)
	tt.Frame()
	a.libWS.setParsedMedia(&bili.ParsedMedia{Kind: bili.KindVideo, Category: "收藏夹", Title: "独立收藏夹"}, false)
	if a.homeWS.parsed.Peek().Title == a.libWS.parsed.Peek().Title {
		t.Fatalf("home and library workspaces must stay isolated")
	}
	a.setParsedMedia(&bili.ParsedMedia{
		Kind:       bili.KindVideo,
		Category:   "投稿视频",
		Title:      "【官方MV】保加利亚妖王 Azis - Hop 4K 修复版",
		Page:       2,
		TotalPages: 5,
		TotalItems: 180,
		Episodes: []bili.EpisodeItem{
			{Index: 4, Title: "P4 第2页测试", Duration: 180, Selected: true},
		},
	}, true)
	tt.Frame()
	a.homeWS.episodeFilter.Set("第2页")
	tt.Frame()

	if tasks := a.tasks.Peek(); len(tasks) > 0 {
		tasks[0].Downloaded.Set(120 * 1024 * 1024)
		tasks[0].Status.Set(StatusCompleted)
		tasks[0].Stage.Set("已完成")
	}
	a.selectMainNav(PageDownloads)
	a.dlFilterTab.Set(2)
	a.clearCompletedPopOpen.Set(true)
	tt.Frame()
	a.clearCompletedPopOpen.Set(false)
	tt.Frame()
	a.ffmpegGuideOpen.Set(true)
	tt.Frame()
	a.ffmpegGuideOpen.Set(false)
	tt.Frame()

	// Save popover preview aligned to right edge of appearance button
	a.modeTab.Set(0)
	a.selectMainNav(PageParse)
	a.themePopOpen.Set(true)
	tt.Advance(350 * time.Millisecond)
	tt.Frame()
	popImg := tt.Image()
	if pf, err := os.Create(filepath.Join(previewOutputDir(t), "preview_popover.png")); err == nil {
		_ = png.Encode(pf, popImg)
		_ = pf.Close()
	}
	a.themePopOpen.Set(false)
	tt.Frame()

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("Untracked reads: %v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Errorf("StaticEffects: %v", se)
	}
	if ow := tt.OwnedWrites(); len(ow) > 0 {
		t.Errorf("OwnedWrites: %v", ow)
	}
	if dm := tt.DisposedMemos(); len(dm) > 0 {
		t.Errorf("DisposedMemos: %v", dm)
	}
}
