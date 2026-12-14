package bili

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// FFmpegInstallCmd describes a package manager installation command for Linux/macOS.
type FFmpegInstallCmd struct {
	Manager string
	Distro  string
	Command string
}

// FFmpegInstallCommands returns recommended FFmpeg install commands for the given GOOS.
func FFmpegInstallCommands(goos string) []FFmpegInstallCmd {
	switch goos {
	case "darwin":
		return []FFmpegInstallCmd{
			{Manager: "Homebrew", Distro: "macOS 推荐", Command: "brew install ffmpeg"},
			{Manager: "MacPorts", Distro: "macOS", Command: "sudo port install ffmpeg"},
		}
	case "linux":
		return []FFmpegInstallCmd{
			{Manager: "APT", Distro: "Debian / Ubuntu", Command: "sudo apt update && sudo apt install -y ffmpeg"},
			{Manager: "Pacman", Distro: "Arch / Manjaro", Command: "sudo pacman -S --needed ffmpeg"},
			{Manager: "DNF", Distro: "Fedora / RHEL", Command: "sudo dnf install -y ffmpeg"},
			{Manager: "Zypper", Distro: "openSUSE", Command: "sudo zypper install -y ffmpeg"},
			{Manager: "Nix", Distro: "NixOS / Nix", Command: "nix profile install nixpkgs#ffmpeg"},
			{Manager: "APK", Distro: "Alpine", Command: "sudo apk add ffmpeg"},
		}
	default:
		return nil
	}
}

// FFmpegProgress reports live progress while downloading and extracting ffmpeg.exe on Windows.
type FFmpegProgress struct {
	Stage      string
	Downloaded int64
	Total      int64
	SpeedBPS   int64
}

var windowsFFmpegMirrors = []string{
	"https://www.gyan.dev/ffmpeg/builds/ffmpeg-release-essentials.zip",
	"https://github.com/BtbN/FFmpeg-Builds/releases/download/latest/ffmpeg-master-latest-win64-gpl.zip",
}

// DownloadWindowsFFmpeg downloads a Windows x64 FFmpeg archive into targetDir,
// extracts ONLY ffmpeg.exe into targetDir, and deletes the downloaded archive and any temp files.
func (c *Client) DownloadWindowsFFmpeg(ctx context.Context, targetDir string, onProgress func(FFmpegProgress)) (string, error) {
	if targetDir == "" {
		targetDir = AppRunDir()
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return "", fmt.Errorf("创建目录失败: %w", err)
	}

	tmpZip := filepath.Join(targetDir, ".ffmpeg-download.tmp.zip")
	defer os.Remove(tmpZip)

	var lastErr error
	downloaded := false
	for idx, dlURL := range windowsFFmpegMirrors {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		stage := "正在下载 FFmpeg"
		if idx > 0 {
			stage = "切换备用镜像下载 FFmpeg"
		}
		if onProgress != nil {
			onProgress(FFmpegProgress{Stage: stage})
		}
		if err := c.downloadFileWithProgress(ctx, dlURL, tmpZip, stage, onProgress); err != nil {
			lastErr = err
			_ = os.Remove(tmpZip)
			continue
		}
		downloaded = true
		break
	}
	if !downloaded {
		if lastErr == nil {
			lastErr = fmt.Errorf("所有镜像均下载失败")
		}
		return "", lastErr
	}

	if onProgress != nil {
		onProgress(FFmpegProgress{Stage: "正在提取 ffmpeg.exe...", Downloaded: 1, Total: 1})
	}
	exePath, err := extractOnlyFFmpegExe(tmpZip, targetDir)
	if err != nil {
		return "", err
	}
	return exePath, nil
}

func (c *Client) downloadFileWithProgress(ctx context.Context, dlURL, destPath, stage string, onProgress func(FFmpegProgress)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dlURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", DefaultUserAgent)

	c.mu.RLock()
	tr := c.http.Transport
	c.mu.RUnlock()
	dlClient := &http.Client{Transport: tr}
	resp, err := dlClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	f, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer f.Close()

	total := resp.ContentLength
	var written int64
	buf := make([]byte, 64*1024)
	lastTick := time.Now()
	var lastBytes int64

	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, wErr := f.Write(buf[:n]); wErr != nil {
				return wErr
			}
			written += int64(n)
			now := time.Now()
			if elapsed := now.Sub(lastTick); elapsed >= 180*time.Millisecond {
				speed := int64(float64(written-lastBytes) / elapsed.Seconds())
				if onProgress != nil {
					onProgress(FFmpegProgress{
						Stage:      stage,
						Downloaded: written,
						Total:      total,
						SpeedBPS:   speed,
					})
				}
				lastTick = now
				lastBytes = written
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return readErr
		}
	}
	if onProgress != nil {
		onProgress(FFmpegProgress{
			Stage:      stage,
			Downloaded: written,
			Total:      total,
		})
	}
	return f.Close()
}

// extractOnlyFFmpegExe extracts strictly ffmpeg.exe from zipPath into targetDir, ignoring all other files.
func extractOnlyFFmpegExe(zipPath, targetDir string) (string, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", fmt.Errorf("解压 FFmpeg 压缩包失败: %w", err)
	}
	defer zr.Close()

	var targetFile *zip.File
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if strings.EqualFold(filepath.Base(f.Name), "ffmpeg.exe") {
			targetFile = f
			break
		}
	}
	if targetFile == nil {
		return "", fmt.Errorf("压缩包内未找到 ffmpeg.exe")
	}

	rc, err := targetFile.Open()
	if err != nil {
		return "", fmt.Errorf("读取 ffmpeg.exe 失败: %w", err)
	}
	defer rc.Close()

	tmpExe := filepath.Join(targetDir, ".ffmpeg.exe.tmp")
	defer os.Remove(tmpExe)

	out, err := os.OpenFile(tmpExe, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return "", fmt.Errorf("写入 ffmpeg.exe 失败: %w", err)
	}
	if _, err := io.Copy(out, rc); err != nil {
		_ = out.Close()
		return "", fmt.Errorf("提取 ffmpeg.exe 失败: %w", err)
	}
	if err := out.Close(); err != nil {
		return "", err
	}

	finalPath := filepath.Join(targetDir, "ffmpeg.exe")
	_ = os.Remove(finalPath)
	if err := os.Rename(tmpExe, finalPath); err != nil {
		return "", fmt.Errorf("保存 ffmpeg.exe 失败: %w", err)
	}
	return finalPath, nil
}
