package bili

import (
	"compress/flate"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ProgressUpdate carries real-time download progress for UI rendering.
type ProgressUpdate struct {
	Stage      string
	Downloaded int64
	Total      int64
	SpeedBPS   int64
	Quality    int
	Codec      int
	Audio      int
}

// DownloadOptions configures a single episode download.
type DownloadOptions struct {
	OutputDir        string
	BaseFileName     string
	Format           string // "mp4" or "mkv"
	QualityID        int
	CodecID          int
	AudioID          int
	Threads          int
	FFmpegPath       string
	DownloadCover    bool
	DownloadDanmu    bool
	DownloadSubtitle bool
	SubtitleFormat   string // "srt", "ass", "lrc", "txt", "json"
}

// DownloadResult reports the final output path and any non-fatal note.
type DownloadResult struct {
	OutputPath    string
	ActualQuality int
	ActualCodec   int
	ActualAudio   int
	SubtitleCount int
	Note          string
}

// FindFFmpeg locates ffmpeg executable from custom path, app directory, or system PATH.
func FindFFmpeg(customPath string) string {
	if p := strings.TrimSpace(customPath); p != "" {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	dir := AppRunDir()
	for _, name := range []string{"ffmpeg.exe", "ffmpeg"} {
		cand := filepath.Join(dir, name)
		if info, err := os.Stat(cand); err == nil && !info.IsDir() {
			return cand
		}
	}
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		return p
	}
	return ""
}

// SanitizeFilename strips illegal Windows/macOS/Linux filename characters.
func SanitizeFilename(name string) string {
	replacer := strings.NewReplacer(
		"\\", "_",
		"/", "_",
		":", "：",
		"*", "_",
		"?", "？",
		"\"", "'",
		"<", "《",
		">", "》",
		"|", "_",
		"\r", " ",
		"\n", " ",
		"\t", " ",
	)
	out := strings.TrimSpace(replacer.Replace(name))
	out = strings.TrimRight(out, ". ")
	if out == "" {
		out = "bilibili_video"
	}
	if len([]rune(out)) > 110 {
		out = string([]rune(out)[:110])
	}
	return out
}

// DownloadEpisode performs stream resolution, multi-threaded download, optional cover/danmaku/subtitles, and FFmpeg merge.
func (c *Client) DownloadEpisode(ctx context.Context, ep EpisodeItem, opts DownloadOptions, onProgress func(ProgressUpdate)) (*DownloadResult, error) {
	if err := os.MkdirAll(opts.OutputDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建下载目录失败: %w", err)
	}
	if opts.Threads < 1 {
		opts.Threads = 4
	}
	if opts.Format != "mkv" {
		opts.Format = "mp4"
	}

	report := func(stage string, done, total, speed int64, q, codec, audio int) {
		if onProgress != nil {
			onProgress(ProgressUpdate{
				Stage:      stage,
				Downloaded: done,
				Total:      total,
				SpeedBPS:   speed,
				Quality:    q,
				Codec:      codec,
				Audio:      audio,
			})
		}
	}

	report("解析流地址", 0, 0, 0, 0, 0, 0)
	if err := c.ResolveEpisodeCID(ctx, &ep); err != nil {
		return nil, err
	}
	play, err := c.FetchPlayInfo(ctx, ep, opts.QualityID, opts.CodecID, opts.AudioID)
	if err != nil {
		return nil, err
	}

	safeName := SanitizeFilename(opts.BaseFileName)
	dlClient := c.DownloadHTTPClient()

	// Optional cover download
	if opts.DownloadCover && ep.CoverURL != "" {
		_ = c.downloadSimpleFile(ctx, dlClient, ep.CoverURL, filepath.Join(opts.OutputDir, safeName+".jpg"))
	}
	// Optional XML danmaku download
	if opts.DownloadDanmu && ep.CID > 0 {
		_ = c.downloadDanmakuXML(ctx, dlClient, ep.CID, filepath.Join(opts.OutputDir, safeName+".xml"))
	}
	// Optional CC/AI subtitle download
	subCount := 0
	if opts.DownloadSubtitle && ep.CID > 0 {
		if n, serr := c.DownloadSubtitles(ctx, ep, opts.OutputDir, safeName, opts.SubtitleFormat); serr == nil {
			subCount = n
		}
	}

	var notes []string
	if opts.DownloadSubtitle {
		if subCount > 0 {
			notes = append(notes, fmt.Sprintf("已保存 %d 条字幕", subCount))
		} else {
			notes = append(notes, "该视频无可用字幕")
		}
	}

	// Non-DASH fallback (single MP4 / FLV / M4A audio)
	if !play.IsDASH {
		outPath := filepath.Join(opts.OutputDir, safeName+"."+play.DirectExt)
		stage := "下载视频中"
		if play.IsAudioOnly {
			stage = "下载音频中"
		}
		err := c.downloadWithFailover(ctx, dlClient, play.DirectURLs, outPath, opts.Threads, func(done, total, speed int64) {
			report(stage, done, total, speed, play.ActualQuality, play.ActualCodec, play.ActualAudio)
		})
		if err != nil {
			return nil, err
		}
		return &DownloadResult{
			OutputPath:    outPath,
			ActualQuality: play.ActualQuality,
			ActualCodec:   play.ActualCodec,
			ActualAudio:   play.ActualAudio,
			SubtitleCount: subCount,
			Note:          strings.Join(notes, " · "),
		}, nil
	}

	// DASH mode: download video + audio, then mux with FFmpeg
	if play.VideoStream == nil {
		return nil, fmt.Errorf("未找到可用的视频轨道")
	}

	tmpID := fmt.Sprintf("%d_%d", ep.CID, time.Now().UnixNano()%100000)
	videoTmp := filepath.Join(opts.OutputDir, fmt.Sprintf(".%s_%s_video.%s", safeName, tmpID, play.VideoStream.Ext))
	audioTmp := ""
	if play.AudioStream != nil {
		audioTmp = filepath.Join(opts.OutputDir, fmt.Sprintf(".%s_%s_audio.%s", safeName, tmpID, play.AudioStream.Ext))
	}

	var videoBytes int64
	err = c.downloadWithFailover(ctx, dlClient, play.VideoStream.URLs, videoTmp, opts.Threads, func(done, total, speed int64) {
		videoBytes = total
		report("下载视频流", done, total, speed, play.ActualQuality, play.ActualCodec, play.ActualAudio)
	})
	if err != nil {
		_ = os.Remove(videoTmp)
		return nil, fmt.Errorf("下载视频流失败: %w", err)
	}

	if play.AudioStream != nil && len(play.AudioStream.URLs) > 0 {
		err = c.downloadWithFailover(ctx, dlClient, play.AudioStream.URLs, audioTmp, min(opts.Threads, 4), func(done, total, speed int64) {
			report("下载音频流", videoBytes+done, videoBytes+total, speed, play.ActualQuality, play.ActualCodec, play.ActualAudio)
		})
		if err != nil {
			_ = os.Remove(videoTmp)
			_ = os.Remove(audioTmp)
			return nil, fmt.Errorf("下载音频流失败: %w", err)
		}
	}

	ffmpegBin := FindFFmpeg(opts.FFmpegPath)
	outPath := filepath.Join(opts.OutputDir, safeName+"."+opts.Format)

	if ffmpegBin != "" {
		report("FFmpeg 混流封装", 1, 1, 0, play.ActualQuality, play.ActualCodec, play.ActualAudio)
		var args []string
		if audioTmp != "" {
			args = []string{"-y", "-i", videoTmp, "-i", audioTmp, "-c", "copy", "-strict", "unofficial", outPath}
		} else {
			args = []string{"-y", "-i", videoTmp, "-c", "copy", "-strict", "unofficial", outPath}
		}
		cmd := exec.CommandContext(ctx, ffmpegBin, args...)
		configureHideWindow(cmd)
		if out, err := cmd.CombinedOutput(); err != nil {
			return nil, fmt.Errorf("FFmpeg 合并失败: %v (%s)", err, tailString(string(out), 180))
		}
		_ = os.Remove(videoTmp)
		if audioTmp != "" {
			_ = os.Remove(audioTmp)
		}
		return &DownloadResult{
			OutputPath:    outPath,
			ActualQuality: play.ActualQuality,
			ActualCodec:   play.ActualCodec,
			ActualAudio:   play.ActualAudio,
			SubtitleCount: subCount,
			Note:          strings.Join(notes, " · "),
		}, nil
	}

	// No FFmpeg installed: gracefully save standalone tracks
	finalVideo := filepath.Join(opts.OutputDir, safeName+"_video.mp4")
	_ = os.Rename(videoTmp, finalVideo)
	if audioTmp != "" {
		audioExt := "m4a"
		if play.AudioStream.Ext == "flac" {
			audioExt = "flac"
		}
		finalAudio := filepath.Join(opts.OutputDir, safeName+"_audio."+audioExt)
		_ = os.Rename(audioTmp, finalAudio)
	}
	notes = append(notes, "未检测到 FFmpeg，已保存独立音视频轨")

	return &DownloadResult{
		OutputPath:    finalVideo,
		ActualQuality: play.ActualQuality,
		ActualCodec:   play.ActualCodec,
		ActualAudio:   play.ActualAudio,
		SubtitleCount: subCount,
		Note:          strings.Join(notes, " · "),
	}, nil
}

func (c *Client) downloadWithFailover(ctx context.Context, hc *http.Client, urls []string, destPath string, threads int, onProg func(done, total, speed int64)) error {
	if len(urls) == 0 {
		return fmt.Errorf("无可用下载节点")
	}
	var lastErr error
	for _, u := range urls {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := c.downloadFileMulti(ctx, hc, u, destPath, threads, onProg); err == nil {
			return nil
		} else {
			lastErr = err
		}
	}
	return lastErr
}

func (c *Client) downloadFileMulti(ctx context.Context, hc *http.Client, rawURL, destPath string, threads int, onProg func(done, total, speed int64)) error {
	probeReq, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	c.SetHeaders(probeReq)
	probeReq.Header.Set("Range", "bytes=0-0")

	probeResp, err := hc.Do(probeReq)
	if err != nil {
		return err
	}
	probeResp.Body.Close()

	if probeResp.StatusCode >= 400 {
		return fmt.Errorf("CDN 返回 HTTP %d", probeResp.StatusCode)
	}

	var totalSize int64
	rangeOK := false
	if probeResp.StatusCode == http.StatusPartialContent {
		cr := probeResp.Header.Get("Content-Range")
		if _, after, ok := strings.Cut(cr, "/"); ok && after != "*" {
			if sz, err := strconv.ParseInt(after, 10, 64); err == nil && sz > 0 {
				totalSize = sz
				rangeOK = true
			}
		}
	} else if probeResp.ContentLength > 0 {
		totalSize = probeResp.ContentLength
	}

	if !rangeOK || threads <= 1 || totalSize < 2<<20 {
		return c.downloadSingleStream(ctx, hc, rawURL, destPath, totalSize, onProg)
	}

	f, err := os.Create(destPath)
	if err != nil {
		return err
	}
	if err := f.Truncate(totalSize); err != nil {
		f.Close()
		return err
	}

	chunkSize := totalSize / int64(threads)
	var downloaded atomic.Int64
	var wg sync.WaitGroup
	errCh := make(chan error, threads)

	dlCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	stopTicker := make(chan struct{})
	go func() {
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		var lastBytes int64
		lastTime := time.Now()
		for {
			select {
			case <-stopTicker:
				return
			case <-dlCtx.Done():
				return
			case now := <-ticker.C:
				cur := downloaded.Load()
				dt := now.Sub(lastTime).Seconds()
				var speed int64
				if dt > 0 {
					speed = int64(float64(cur-lastBytes) / dt)
				}
				lastBytes = cur
				lastTime = now
				if onProg != nil {
					onProg(cur, totalSize, speed)
				}
			}
		}
	}()

	for i := 0; i < threads; i++ {
		start := int64(i) * chunkSize
		end := start + chunkSize - 1
		if i == threads-1 {
			end = totalSize - 1
		}
		wg.Add(1)
		go func(s, e int64) {
			defer wg.Done()
			if err := c.downloadRangeChunk(dlCtx, hc, rawURL, f, s, e, &downloaded); err != nil {
				cancel()
				errCh <- err
			}
		}(start, end)
	}

	wg.Wait()
	close(stopTicker)
	_ = f.Close()

	select {
	case err := <-errCh:
		_ = os.Remove(destPath)
		return err
	default:
	}

	if onProg != nil {
		onProg(totalSize, totalSize, 0)
	}
	return nil
}

func (c *Client) downloadRangeChunk(ctx context.Context, hc *http.Client, rawURL string, f *os.File, start, end int64, counter *atomic.Int64) error {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return err
		}
		c.SetHeaders(req)
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))

		resp, err := hc.Do(req)
		if err != nil {
			lastErr = err
			time.Sleep(time.Duration(attempt+1) * 400 * time.Millisecond)
			continue
		}
		if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			lastErr = fmt.Errorf("分片请求失败 HTTP %d", resp.StatusCode)
			time.Sleep(time.Duration(attempt+1) * 400 * time.Millisecond)
			continue
		}

		buf := make([]byte, 64*1024)
		offset := start
		var chunkErr error
		for {
			n, rerr := resp.Body.Read(buf)
			if n > 0 {
				if _, werr := f.WriteAt(buf[:n], offset); werr != nil {
					chunkErr = werr
					break
				}
				offset += int64(n)
				counter.Add(int64(n))
			}
			if rerr == io.EOF {
				break
			}
			if rerr != nil {
				chunkErr = rerr
				break
			}
		}
		resp.Body.Close()
		if chunkErr == nil {
			return nil
		}
		start = offset
		lastErr = chunkErr
		time.Sleep(time.Duration(attempt+1) * 400 * time.Millisecond)
	}
	return lastErr
}

func (c *Client) downloadSingleStream(ctx context.Context, hc *http.Client, rawURL, destPath string, totalHint int64, onProg func(done, total, speed int64)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	c.SetHeaders(req)
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("下载失败 HTTP %d", resp.StatusCode)
	}
	total := resp.ContentLength
	if total <= 0 {
		total = totalHint
	}

	f, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer f.Close()

	buf := make([]byte, 64*1024)
	var done int64
	var lastDone int64
	lastTick := time.Now()

	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				return werr
			}
			done += int64(n)
			now := time.Now()
			if dt := now.Sub(lastTick).Seconds(); dt >= 0.25 {
				speed := int64(float64(done-lastDone) / dt)
				lastDone = done
				lastTick = now
				if onProg != nil {
					onProg(done, total, speed)
				}
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	if onProg != nil {
		onProg(done, max(done, total), 0)
	}
	return nil
}

func (c *Client) downloadSimpleFile(ctx context.Context, hc *http.Client, rawURL, destPath string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	c.SetHeaders(req)
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	f, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, resp.Body)
	return err
}

func (c *Client) downloadDanmakuXML(ctx context.Context, hc *http.Client, cid int64, destPath string) error {
	u := fmt.Sprintf("https://comment.bilibili.com/%d.xml", cid)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	c.SetHeaders(req)
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var reader io.Reader = resp.Body
	if strings.EqualFold(resp.Header.Get("Content-Encoding"), "deflate") {
		fr := flate.NewReader(resp.Body)
		defer fr.Close()
		reader = fr
	}
	f, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, reader)
	return err
}

func tailString(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxLen {
		return s
	}
	return s[len(s)-maxLen:]
}
