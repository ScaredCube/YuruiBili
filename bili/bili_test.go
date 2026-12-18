package bili

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAIDToBVID(t *testing.T) {
	got := AIDToBVID(170001)
	want := "BV17x411w7KC"
	if got != want {
		t.Fatalf("AIDToBVID(170001) = %q, want %q", got, want)
	}
}

func TestSignWBI(t *testing.T) {
	imgKey := "7cd084941338484aae1ad9425b84077c"
	subKey := "4932caff0ff746eab6f01bf08b70ac45"
	q, err := SignWBI(map[string]string{"bvid": "BV17x411w7KC"}, imgKey, subKey)
	if err != nil {
		t.Fatalf("SignWBI error: %v", err)
	}
	if len(q) < 40 {
		t.Fatalf("unexpected signed query: %q", q)
	}
}

func TestSanitizeFilename(t *testing.T) {
	got := SanitizeFilename(`test:a/b\c*d?e"f<g>h|i`)
	if got == "" {
		t.Fatal("empty sanitized filename")
	}
}

func TestPortableConfigPath(t *testing.T) {
	runDir := AppRunDir()
	cfgPath := ConfigPath()
	want := filepath.Join(runDir, "config.json")
	if cfgPath != want {
		t.Fatalf("ConfigPath() = %q, want %q", cfgPath, want)
	}
}

func TestConvertSubtitleFormats(t *testing.T) {
	payload := SubtitlePayload{
		Body: []SubtitleBodyItem{
			{From: 1.25, To: 3.5, Content: "第一行字幕"},
			{From: 4.0, To: 6.75, Content: "Second line"},
		},
	}
	for _, tc := range []struct {
		format string
		expect string
	}{
		{"srt", "00:00:01,250 --> 00:00:03,500"},
		{"ass", "Dialogue: 0,0:00:01.25,0:00:03.50,Default,,0,0,0,,第一行字幕"},
		{"lrc", "[00:01.25]第一行字幕"},
		{"txt", "第一行字幕\nSecond line"},
		{"json", `"content": "第一行字幕"`},
	} {
		out, ext := ConvertSubtitle(payload, "测试标题", tc.format)
		if ext != tc.format {
			t.Fatalf("ConvertSubtitle(%s) ext = %q, want %q", tc.format, ext, tc.format)
		}
		if !strings.Contains(out, tc.expect) {
			t.Fatalf("ConvertSubtitle(%s) output missing %q:\n%s", tc.format, tc.expect, out)
		}
	}
}

func TestLiveBiliParse(t *testing.T) {
	client := NewClient(DefaultConfig())
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	if _, err := client.InitSession(ctx); err != nil {
		t.Logf("InitSession skipped/failed in sandbox: %v", err)
		return
	}
	media, err := client.ParseURL(ctx, "https://www.bilibili.com/video/BV17x411w7KC")
	if err != nil {
		t.Logf("Live ParseURL note: %v", err)
		return
	}
	t.Logf("Parsed live video: title=%q author=%q episodes=%d", media.Title, media.Author, len(media.Episodes))
	if len(media.Episodes) == 0 {
		t.Fatal("expected at least 1 episode")
	}
	play, err := client.FetchPlayInfo(ctx, media.Episodes[0], 200, 20, 30300)
	if err != nil {
		t.Logf("Live FetchPlayInfo note: %v", err)
		return
	}
	t.Logf("PlayInfo: isDASH=%v quality=%d codec=%d audio=%d", play.IsDASH, play.ActualQuality, play.ActualCodec, play.ActualAudio)

	weekly, err := client.ParseURL(ctx, "https://www.bilibili.com/v/popular/weekly")
	if err != nil {
		t.Logf("Live Popular Weekly note: %v", err)
		return
	}
	t.Logf("Parsed live weekly: title=%q episodes=%d", weekly.Title, len(weekly.Episodes))
	if len(weekly.Episodes) == 0 {
		t.Fatal("expected at least 1 weekly episode")
	}
}

func TestExtractOnlyFFmpegExe(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "sample.zip")
	zf, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(zf)
	for name, body := range map[string]string{
		"ffmpeg-9.1-essentials_build/README.txt":        "readme",
		"ffmpeg-9.1-essentials_build/bin/ffmpeg.exe":    "MZ-FAKE-FFMPEG",
		"ffmpeg-9.1-essentials_build/bin/ffprobe.exe":   "MZ-FAKE-FFPROBE",
		"ffmpeg-9.1-essentials_build/bin/ffplay.exe":    "MZ-FAKE-FFPLAY",
	} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	_ = zw.Close()
	_ = zf.Close()

	outDir := t.TempDir()
	exePath, err := extractOnlyFFmpegExe(zipPath, outDir)
	if err != nil {
		t.Fatalf("extractOnlyFFmpegExe error: %v", err)
	}
	entries, err := os.ReadDir(outDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "ffmpeg.exe" {
		t.Fatalf("expected only ffmpeg.exe in %s, got %d entries", outDir, len(entries))
	}
	data, _ := os.ReadFile(exePath)
	if string(data) != "MZ-FAKE-FFMPEG" {
		t.Fatalf("unexpected ffmpeg.exe content: %q", string(data))
	}
}

func TestFFmpegInstallCommands(t *testing.T) {
	linuxCmds := FFmpegInstallCommands("linux")
	if len(linuxCmds) < 5 {
		t.Fatalf("expected >=5 linux package managers, got %d", len(linuxCmds))
	}
	macCmds := FFmpegInstallCommands("darwin")
	if len(macCmds) < 2 {
		t.Fatalf("expected >=2 macOS package managers, got %d", len(macCmds))
	}
}

func TestShouldWrapInFolder(t *testing.T) {
	ep := EpisodeItem{Kind: KindVideo, Title: "demo"}
	cases := []struct {
		name string
		opts DownloadOptions
		want bool
	}{
		{"video+audio muxed", DownloadOptions{OutputDir: "dl", DownloadVideo: true, DownloadAudio: true}, false},
		{"audio only", DownloadOptions{OutputDir: "dl", DownloadAudio: true}, false},
		{"subtitle only", DownloadOptions{OutputDir: "dl", DownloadSubtitle: true}, false},
		{"cover+danmu", DownloadOptions{OutputDir: "dl", DownloadCover: true, DownloadDanmu: true}, true},
		{"video+audio+sub", DownloadOptions{OutputDir: "dl", DownloadVideo: true, DownloadAudio: true, DownloadSubtitle: true}, true},
		{"audio+cover", DownloadOptions{OutputDir: "dl", DownloadAudio: true, DownloadCover: true}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.opts.ShouldWrapInFolder(ep); got != tc.want {
				t.Fatalf("ShouldWrapInFolder() = %v, want %v", got, tc.want)
			}
			dir := tc.opts.ResolveTargetDir(ep, "demo")
			if tc.want && dir != "dl/demo" && dir != `dl\demo` {
				t.Fatalf("expected wrapped folder, got %q", dir)
			}
			if !tc.want && dir != "dl" {
				t.Fatalf("expected flat dir, got %q", dir)
			}
		})
	}
}
