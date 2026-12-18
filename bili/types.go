package bili

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// QualityOption maps display labels to Bilibili qn/codec/audio IDs (aligned with Bili23-Downloader).
type QualityOption struct {
	ID    int
	Label string
}

var VideoQualityOptions = []QualityOption{
	{ID: 200, Label: "自动 (最高可用)"},
	{ID: 127, Label: "8K 超高清"},
	{ID: 126, Label: "杜比视界"},
	{ID: 125, Label: "HDR 真彩"},
	{ID: 122, Label: "4K SDR 增强"},
	{ID: 120, Label: "4K 超高清"},
	{ID: 116, Label: "1080P 60帧"},
	{ID: 112, Label: "1080P 高码率"},
	{ID: 80, Label: "1080P 高清"},
	{ID: 64, Label: "720P 准高清"},
	{ID: 32, Label: "480P 标清"},
	{ID: 16, Label: "360P 流畅"},
}

var VideoQualityPriority = []int{127, 126, 125, 122, 120, 116, 112, 100, 80, 64, 32, 16}

var VideoCodecOptions = []QualityOption{
	{ID: 20, Label: "自动优先"},
	{ID: 7, Label: "AVC / H.264"},
	{ID: 12, Label: "HEVC / H.265"},
	{ID: 13, Label: "AV1"},
}

var VideoCodecPriority = []int{7, 12, 13}

var AudioQualityOptions = []QualityOption{
	{ID: 30300, Label: "自动 (最高音质)"},
	{ID: 30251, Label: "Hi-Res 无损"},
	{ID: 30250, Label: "杜比全景声"},
	{ID: 30280, Label: "192K 高品质"},
	{ID: 30232, Label: "132K 标准"},
	{ID: 30216, Label: "64K 流畅"},
}

var AudioQualityPriority = []int{30251, 30250, 30280, 30232, 30216}

var OutputFormatOptions = []string{"mp4", "mkv"}

var SubtitleFormatOptions = []string{"srt", "ass", "lrc", "txt", "json"}

func VideoQualityLabel(id int) string {
	for _, opt := range VideoQualityOptions {
		if opt.ID == id {
			return opt.Label
		}
	}
	switch id {
	case 100:
		return "智能修复"
	default:
		return "未知画质"
	}
}

func VideoCodecLabel(id int) string {
	switch id {
	case 7:
		return "AVC"
	case 12:
		return "HEVC"
	case 13:
		return "AV1"
	case 20:
		return "自动"
	default:
		return "未知编码"
	}
}

func AudioQualityLabel(id int) string {
	for _, opt := range AudioQualityOptions {
		if opt.ID == id {
			return opt.Label
		}
	}
	return "默认音质"
}

// MediaKind identifies the Bilibili stream protocol for an episode.
type MediaKind string

const (
	KindVideo   MediaKind = "video"
	KindBangumi MediaKind = "bangumi"
	KindCheese  MediaKind = "cheese"
	KindAudio   MediaKind = "audio"
)

// UserInfo holds the authenticated Bilibili account state.
type UserInfo struct {
	IsLogin   bool
	UID       int64
	Username  string
	FaceURL   string
	VIPStatus int // 1 = 大会员
	VIPLabel  string
}

// EpisodeItem represents a single downloadable episode / part / audio track.
type EpisodeItem struct {
	Index    int
	Title    string
	SubTitle string
	Kind     MediaKind
	BVID     string
	AID      int64
	CID      int64
	EPID     int64
	SID      int64 // Audio song ID (au)
	Duration int   // seconds
	CoverURL string
	Badge    string
	Selected bool
}

// ParsedMedia represents the parsed result of any Bilibili URL or collection.
type ParsedMedia struct {
	Kind        MediaKind
	Category    string // 投稿视频 / 番剧 / 课程 / 收藏夹 / UP主空间 / 合集 / 稍后再看 / 历史记录 / 每周必看 / 音频
	Title       string
	Author      string
	Description string
	CoverURL    string
	BVID        string
	SeasonID    int64
	SourceURL   string
	Page        int
	TotalPages  int
	TotalItems  int
	Episodes    []EpisodeItem
}

// StreamCandidate represents a single video or audio stream URL set.
type StreamCandidate struct {
	ID        int
	CodecID   int
	Codecs    string
	Bandwidth int64
	Width     int
	Height    int
	FrameRate string
	URLs      []string
	Ext       string
}

// PlayInfo holds resolved streams for an episode.
type PlayInfo struct {
	IsDASH        bool
	IsAudioOnly   bool
	VideoStream   *StreamCandidate
	AudioStream   *StreamCandidate
	DirectURLs    []string // fallback durl (MP4/FLV/M4A)
	DirectExt     string
	AvailQuality  []int
	ActualQuality int
	ActualCodec   int
	ActualAudio   int
}

// Config stores persistent user settings & cookies right in the executable's directory.
type Config struct {
	SESSDATA         string `json:"sessdata"`
	BiliJCT          string `json:"bili_jct"`
	DedeUserID       string `json:"dede_user_id"`
	DedeUserIDMd5    string `json:"dede_user_id_md5"`
	Buvid3           string `json:"buvid3"`
	Buvid4           string `json:"buvid4"`
	DownloadDir      string `json:"download_dir"`
	FFmpegPath       string `json:"ffmpeg_path"`
	QualityIndex     int    `json:"quality_index"`
	CodecIndex       int    `json:"codec_index"`
	AudioIndex       int    `json:"audio_index"`
	FormatIndex      int    `json:"format_index"` // 0 = mp4, 1 = mkv
	Threads          int    `json:"threads"`
	MaxConcurrent    int    `json:"max_concurrent"`
	DownloadVideo    bool   `json:"download_video"`
	DownloadAudio    bool   `json:"download_audio"`
	DownloadCover    bool   `json:"download_cover"`
	DownloadDanmu    bool   `json:"download_danmu"`
	DownloadSubtitle bool   `json:"download_subtitle"`
	SubtitleFormat   int    `json:"subtitle_format"` // 0=srt, 1=ass, 2=lrc, 3=txt, 4=json
	ProxyURL         string `json:"proxy_url"`
	ThemeDark        bool   `json:"theme_dark"`
	ThemePalette     int    `json:"theme_palette"`
	ThemeContrast    int    `json:"theme_contrast"`
}

// AppRunDir returns the directory containing the running executable (portable mode).
func AppRunDir() string {
	exe, err := os.Executable()
	if err == nil && exe != "" {
		if resolved, rerr := filepath.EvalSymlinks(exe); rerr == nil {
			exe = resolved
		}
		dir := filepath.Dir(exe)
		if dir != "" && dir != "." {
			return dir
		}
	}
	if wd, err := os.Getwd(); err == nil && wd != "" {
		return wd
	}
	return "."
}

// ConfigPath returns <run_dir>/config.json so nothing is written outside the program folder.
func ConfigPath() string {
	return filepath.Join(AppRunDir(), "config.json")
}

func DefaultConfig() Config {
	return Config{
		DownloadDir:      filepath.Join(AppRunDir(), "downloads"),
		QualityIndex:     0,
		CodecIndex:       0,
		AudioIndex:       0,
		FormatIndex:      0,
		Threads:          4,
		MaxConcurrent:    2,
		DownloadVideo:    true,
		DownloadAudio:    true,
		DownloadCover:    false,
		DownloadDanmu:    false,
		DownloadSubtitle: false,
		SubtitleFormat:   0, // srt
		ThemeDark:        true,
		ThemePalette:     1, // Sakura
		ThemeContrast:    0,
	}
}

func LoadConfig() Config {
	cfg := DefaultConfig()
	data, err := os.ReadFile(ConfigPath())
	if err != nil {
		return cfg
	}
	_ = json.Unmarshal(data, &cfg)
	if cfg.Threads < 1 {
		cfg.Threads = 4
	}
	if cfg.Threads > 16 {
		cfg.Threads = 16
	}
	if cfg.MaxConcurrent < 1 {
		cfg.MaxConcurrent = 2
	}
	if cfg.MaxConcurrent > 5 {
		cfg.MaxConcurrent = 5
	}
	if cfg.SubtitleFormat < 0 || cfg.SubtitleFormat >= len(SubtitleFormatOptions) {
		cfg.SubtitleFormat = 0
	}
	if strings.TrimSpace(cfg.DownloadDir) == "" {
		cfg.DownloadDir = DefaultConfig().DownloadDir
	}
	if !cfg.DownloadVideo && !cfg.DownloadAudio && !cfg.DownloadCover && !cfg.DownloadDanmu && !cfg.DownloadSubtitle {
		cfg.DownloadVideo = true
		cfg.DownloadAudio = true
	}
	return cfg
}

func SaveConfig(cfg Config) error {
	p := ConfigPath()
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o600)
}
