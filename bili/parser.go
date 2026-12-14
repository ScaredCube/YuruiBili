package bili

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	reB23       = regexp.MustCompile(`https?://(?:b23\.tv|bili2233\.cn)/[A-Za-z0-9]+`)
	reBV        = regexp.MustCompile(`(?i)(BV1[0-9A-Za-z]{9})`)
	reAV        = regexp.MustCompile(`(?i)(?:^|[^a-zA-Z0-9])av(\d+)`)
	reEP        = regexp.MustCompile(`(?i)(?:^|[^a-zA-Z0-9])ep(\d+)`)
	reSS        = regexp.MustCompile(`(?i)(?:^|[^a-zA-Z0-9])ss(\d+)`)
	reMD        = regexp.MustCompile(`(?i)(?:^|[^a-zA-Z0-9])md(\d+)`)
	reAU        = regexp.MustCompile(`(?i)(?:^|[^a-zA-Z0-9])au(\d+)`)
	reAM        = regexp.MustCompile(`(?i)(?:^|[^a-zA-Z0-9])am(\d+)`)
	reFID       = regexp.MustCompile(`[?&]fid=(\d+)`)
	reML        = regexp.MustCompile(`(?i)(?:^|[^a-zA-Z0-9])ml(\d+)`)
	reSpaceMID  = regexp.MustCompile(`space\.bilibili\.com/(\d+)`)
	reSpaceList = regexp.MustCompile(`space\.bilibili\.com/(\d+)/lists/(\d+)`)
	reListMID   = regexp.MustCompile(`bilibili\.com/list/(\d+)`)
	reSID       = regexp.MustCompile(`[?&]sid=(\d+)`)
	reWeeklyNum = regexp.MustCompile(`[?&]num=(\d+)`)
	rePageNum   = regexp.MustCompile(`[?&]p=(\d+)`)
	reQueryBVID = regexp.MustCompile(`[?&]bvid=(BV1[0-9A-Za-z]{9})`)
)

// ParseURL parses any supported Bilibili link or ID (page 1).
func (c *Client) ParseURL(ctx context.Context, rawInput string) (*ParsedMedia, error) {
	return c.ParseURLPage(ctx, rawInput, 1)
}

// ParseURLPage parses any supported Bilibili link or ID at a specific page number.
func (c *Client) ParseURLPage(ctx context.Context, rawInput string, page int) (*ParsedMedia, error) {
	if page < 1 {
		page = 1
	}
	input := strings.TrimSpace(rawInput)
	if input == "" {
		return nil, fmt.Errorf("请输入 B 站链接或 BV / av / ep / ss / au / ml 号")
	}

	// 1. Resolve b23.tv / bili2233.cn short link if present
	if m := reB23.FindString(input); m != "" {
		resolved, err := c.ResolveRedirect(ctx, m)
		if err != nil {
			return nil, fmt.Errorf("解析短链接失败: %w", err)
		}
		input = resolved
	}

	lower := strings.ToLower(input)

	// 2. Watch Later (稍后再看)
	if strings.Contains(lower, "watchlater") {
		return c.parseWatchLater(ctx, input, page)
	}

	// 3. History (历史记录)
	if strings.Contains(lower, "account/history") || lower == "history" {
		return c.parseHistory(ctx, input, page)
	}

	// 4. Popular Weekly (每周必看)
	if strings.Contains(lower, "popular/weekly") || lower == "weekly" {
		return c.parsePopularWeekly(ctx, input)
	}

	// 5. Cheese (课程)
	if strings.Contains(lower, "cheese/play") {
		if m := reEP.FindStringSubmatch(input); len(m) > 1 {
			epID, _ := strconv.ParseInt(m[1], 10, 64)
			return c.parseCheese(ctx, "ep_id="+m[1], epID, input)
		}
		if m := reSS.FindStringSubmatch(input); len(m) > 1 {
			return c.parseCheese(ctx, "season_id="+m[1], 0, input)
		}
	}

	// 6. Audio / Music Menu (音频 / 歌单)
	cleanedAudio := strings.ReplaceAll(input, "audio", "")
	if strings.Contains(lower, "bilibili.com/audio/") || reAU.MatchString(cleanedAudio) || reAM.MatchString(cleanedAudio) {
		if m := reAM.FindStringSubmatch(cleanedAudio); len(m) > 1 {
			sid, _ := strconv.ParseInt(m[1], 10, 64)
			return c.parseAudioMenu(ctx, sid, input)
		}
		if m := reAU.FindStringSubmatch(cleanedAudio); len(m) > 1 {
			sid, _ := strconv.ParseInt(m[1], 10, 64)
			return c.parseAudioSong(ctx, sid, input)
		}
	}

	// 7. Favlist (收藏夹)
	if strings.Contains(lower, "favlist") || strings.Contains(lower, "medialist/detail/ml") || reML.MatchString(input) {
		var fid string
		if m := reFID.FindStringSubmatch(input); len(m) > 1 {
			fid = m[1]
		} else if m := reML.FindStringSubmatch(input); len(m) > 1 {
			fid = m[1]
		}
		if fid != "" {
			return c.parseFavlist(ctx, fid, page, input)
		}
	}

	// 8. Space Collection / Series List (合集 / 系列列表)
	if m := reSpaceList.FindStringSubmatch(input); len(m) > 2 {
		mid, listID := m[1], m[2]
		if strings.Contains(lower, "type=series") {
			return c.parseSeriesList(ctx, mid, listID, page, input)
		}
		return c.parseSeasonList(ctx, mid, listID, page, input)
	}
	if m := reListMID.FindStringSubmatch(input); len(m) > 1 {
		mid := m[1]
		if sm := reSID.FindStringSubmatch(input); len(sm) > 1 {
			// Try season first, fallback to series
			if res, err := c.parseSeasonList(ctx, mid, sm[1], page, input); err == nil && len(res.Episodes) > 0 {
				return res, nil
			}
			return c.parseSeriesList(ctx, mid, sm[1], page, input)
		}
	}

	// 9. UP Space (UP主空间投稿)
	if m := reSpaceMID.FindStringSubmatch(input); len(m) > 1 {
		return c.parseSpace(ctx, m[1], page, input)
	}

	// 10. Bangumi (番剧 / 电影 / 纪录片)
	if m := reEP.FindStringSubmatch(input); len(m) > 1 {
		epID, _ := strconv.ParseInt(m[1], 10, 64)
		return c.parseBangumi(ctx, "ep_id="+m[1], epID, input)
	}
	if m := reSS.FindStringSubmatch(input); len(m) > 1 {
		return c.parseBangumi(ctx, "season_id="+m[1], 0, input)
	}
	if m := reMD.FindStringSubmatch(input); len(m) > 1 {
		ssID, err := c.mediaIDToSeasonID(ctx, m[1])
		if err != nil {
			return nil, err
		}
		return c.parseBangumi(ctx, fmt.Sprintf("season_id=%d", ssID), 0, input)
	}

	// 11. UGC Video (投稿视频 BV / av)
	var bvid string
	if m := reBV.FindStringSubmatch(input); len(m) > 1 {
		bvid = "BV" + m[1][2:]
	} else if m := reAV.FindStringSubmatch(input); len(m) > 1 {
		aid, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("无效的 av 号")
		}
		bvid = AIDToBVID(aid)
	}
	if bvid != "" {
		var pageHint int
		if pm := rePageNum.FindStringSubmatch(input); len(pm) > 1 {
			pageHint, _ = strconv.Atoi(pm[1])
		}
		return c.parseVideo(ctx, bvid, pageHint, input)
	}

	return nil, fmt.Errorf("无法识别的链接格式，支持投稿视频、番剧、课程、收藏夹、UP主空间、合集列表、稍后再看、历史记录、每周必看、音频/歌单及 b23.tv 短链")
}

// --- UGC Video ---

func (c *Client) parseVideo(ctx context.Context, bvid string, pageHint int, sourceURL string) (*ParsedMedia, error) {
	ik, sk, err := c.ensureWBIKeys(ctx)
	if err != nil {
		return nil, err
	}
	query, err := SignWBI(map[string]string{"bvid": bvid}, ik, sk)
	if err != nil {
		return nil, err
	}

	apiURL := "https://api.bilibili.com/x/web-interface/wbi/view?" + query
	var resp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			BVID        string `json:"bvid"`
			AID         int64  `json:"aid"`
			CID         int64  `json:"cid"`
			Title       string `json:"title"`
			Desc        string `json:"desc"`
			Pic         string `json:"pic"`
			Duration    int    `json:"duration"`
			RedirectURL string `json:"redirect_url"`
			Owner       struct {
				Name string `json:"name"`
			} `json:"owner"`
			Pages []struct {
				CID      int64  `json:"cid"`
				Page     int    `json:"page"`
				Part     string `json:"part"`
				Duration int    `json:"duration"`
			} `json:"pages"`
			UGCSeason *struct {
				Title    string `json:"title"`
				Sections []struct {
					Title    string `json:"title"`
					Episodes []struct {
						AID   int64  `json:"aid"`
						BVID  string `json:"bvid"`
						CID   int64  `json:"cid"`
						Title string `json:"title"`
						Arc   struct {
							Pic      string `json:"pic"`
							Duration int    `json:"duration"`
						} `json:"arc"`
					} `json:"episodes"`
				} `json:"sections"`
			} `json:"ugc_season"`
		} `json:"data"`
	}

	_, err = c.doJSON(ctx, http.MethodGet, apiURL, nil, &resp)
	if err != nil {
		return nil, err
	}
	if resp.Code != 0 {
		return nil, fmt.Errorf("获取视频信息失败 (%d): %s", resp.Code, resp.Message)
	}

	if resp.Data.RedirectURL != "" && (reEP.MatchString(resp.Data.RedirectURL) || reSS.MatchString(resp.Data.RedirectURL)) {
		return c.ParseURL(ctx, resp.Data.RedirectURL)
	}

	media := &ParsedMedia{
		Kind:        KindVideo,
		Category:    "投稿视频",
		Title:       resp.Data.Title,
		Author:      resp.Data.Owner.Name,
		Description: resp.Data.Desc,
		CoverURL:    normalizePicURL(resp.Data.Pic),
		BVID:        resp.Data.BVID,
		SourceURL:   sourceURL,
		Page:        1,
		TotalPages:  1,
	}

	if len(resp.Data.Pages) > 1 {
		for _, p := range resp.Data.Pages {
			title := p.Part
			if title == "" {
				title = fmt.Sprintf("%s P%d", resp.Data.Title, p.Page)
			}
			selected := pageHint == 0 || pageHint == p.Page
			media.Episodes = append(media.Episodes, EpisodeItem{
				Index:    p.Page,
				Title:    title,
				SubTitle: fmt.Sprintf("P%d · %s", p.Page, resp.Data.BVID),
				Kind:     KindVideo,
				BVID:     resp.Data.BVID,
				AID:      resp.Data.AID,
				CID:      p.CID,
				Duration: p.Duration,
				CoverURL: media.CoverURL,
				Selected: selected,
			})
		}
	} else if resp.Data.UGCSeason != nil && len(resp.Data.UGCSeason.Sections) > 0 {
		media.Category = "合集 · " + resp.Data.UGCSeason.Title
		idx := 1
		for _, sec := range resp.Data.UGCSeason.Sections {
			for _, ep := range sec.Episodes {
				pic := normalizePicURL(ep.Arc.Pic)
				if pic == "" {
					pic = media.CoverURL
				}
				media.Episodes = append(media.Episodes, EpisodeItem{
					Index:    idx,
					Title:    ep.Title,
					SubTitle: ep.BVID,
					Kind:     KindVideo,
					BVID:     ep.BVID,
					AID:      ep.AID,
					CID:      ep.CID,
					Duration: ep.Arc.Duration,
					CoverURL: pic,
					Selected: ep.BVID == resp.Data.BVID,
				})
				idx++
			}
		}
	}

	if len(media.Episodes) == 0 {
		media.Episodes = []EpisodeItem{
			{
				Index:    1,
				Title:    resp.Data.Title,
				SubTitle: resp.Data.BVID,
				Kind:     KindVideo,
				BVID:     resp.Data.BVID,
				AID:      resp.Data.AID,
				CID:      resp.Data.CID,
				Duration: resp.Data.Duration,
				CoverURL: media.CoverURL,
				Selected: true,
			},
		}
	}
	media.TotalItems = len(media.Episodes)
	return media, nil
}

// --- Bangumi ---

func (c *Client) mediaIDToSeasonID(ctx context.Context, mediaID string) (int64, error) {
	apiURL := "https://api.bilibili.com/pgc/review/user?media_id=" + url.QueryEscape(mediaID)
	var resp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Result  struct {
			Media struct {
				SeasonID int64 `json:"season_id"`
			} `json:"media"`
		} `json:"result"`
	}
	_, err := c.doJSON(ctx, http.MethodGet, apiURL, nil, &resp)
	if err != nil {
		return 0, err
	}
	if resp.Code != 0 {
		return 0, fmt.Errorf("解析 md%s 失败 (%d): %s", mediaID, resp.Code, resp.Message)
	}
	return resp.Result.Media.SeasonID, nil
}

func bangumiTypeName(t int) string {
	switch t {
	case 1:
		return "番剧"
	case 2:
		return "电影"
	case 3:
		return "纪录片"
	case 4:
		return "国创"
	case 5:
		return "电视剧"
	case 7:
		return "综艺"
	default:
		return "剧集"
	}
}

func (c *Client) parseBangumi(ctx context.Context, param string, targetEP int64, sourceURL string) (*ParsedMedia, error) {
	apiURL := "https://api.bilibili.com/pgc/view/web/season?" + param
	var resp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Result  struct {
			SeasonID int64  `json:"season_id"`
			Title    string `json:"title"`
			Evaluate string `json:"evaluate"`
			Cover    string `json:"cover"`
			Type     int    `json:"type"`
			UpInfo   struct {
				Uname string `json:"uname"`
			} `json:"up_info"`
			Episodes []struct {
				ID        int64  `json:"id"`
				AID       int64  `json:"aid"`
				BVID      string `json:"bvid"`
				CID       int64  `json:"cid"`
				Title     string `json:"title"`
				LongTitle string `json:"long_title"`
				ShareCopy string `json:"share_copy"`
				Cover     string `json:"cover"`
				Duration  int    `json:"duration"`
				Badge     string `json:"badge"`
			} `json:"episodes"`
		} `json:"result"`
	}

	_, err := c.doJSON(ctx, http.MethodGet, apiURL, nil, &resp)
	if err != nil {
		return nil, err
	}
	if resp.Code != 0 {
		return nil, fmt.Errorf("获取番剧信息失败 (%d): %s", resp.Code, resp.Message)
	}

	author := resp.Result.UpInfo.Uname
	if author == "" {
		author = "哔哩哔哩番剧"
	}
	media := &ParsedMedia{
		Kind:        KindBangumi,
		Category:    bangumiTypeName(resp.Result.Type),
		Title:       resp.Result.Title,
		Author:      author,
		Description: resp.Result.Evaluate,
		CoverURL:    normalizePicURL(resp.Result.Cover),
		SeasonID:    resp.Result.SeasonID,
		SourceURL:   sourceURL,
		Page:        1,
		TotalPages:  1,
	}

	for i, ep := range resp.Result.Episodes {
		title := ep.Title
		if ep.LongTitle != "" {
			title = strings.TrimSpace(ep.Title + " " + ep.LongTitle)
		}
		if title == "" {
			title = ep.ShareCopy
		}
		durSec := ep.Duration / 1000
		if ep.Duration > 0 && durSec == 0 {
			durSec = ep.Duration
		}
		selected := targetEP == 0 || targetEP == ep.ID
		media.Episodes = append(media.Episodes, EpisodeItem{
			Index:    i + 1,
			Title:    title,
			SubTitle: fmt.Sprintf("ep%d · %s", ep.ID, ep.BVID),
			Kind:     KindBangumi,
			BVID:     ep.BVID,
			AID:      ep.AID,
			CID:      ep.CID,
			EPID:     ep.ID,
			Duration: durSec,
			CoverURL: normalizePicURL(ep.Cover),
			Badge:    ep.Badge,
			Selected: selected,
		})
	}
	media.TotalItems = len(media.Episodes)
	return media, nil
}

// --- Cheese (课程) ---

func (c *Client) parseCheese(ctx context.Context, param string, targetEP int64, sourceURL string) (*ParsedMedia, error) {
	apiURL := "https://api.bilibili.com/pugv/view/web/season/v2?" + param
	var resp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			SeasonID int64  `json:"season_id"`
			Title    string `json:"title"`
			Subtitle string `json:"subtitle"`
			Cover    string `json:"cover"`
			UpInfo   struct {
				Uname string `json:"uname"`
			} `json:"up_info"`
			Episodes []struct {
				ID       int64  `json:"id"`
				AID      int64  `json:"aid"`
				CID      int64  `json:"cid"`
				Title    string `json:"title"`
				Duration int    `json:"duration"`
				Status   int    `json:"status"`
				Label    string `json:"label"`
			} `json:"episodes"`
		} `json:"data"`
	}

	if _, err := c.doJSON(ctx, http.MethodGet, apiURL, nil, &resp); err != nil {
		return nil, err
	}
	if resp.Code != 0 {
		return nil, fmt.Errorf("获取课程信息失败 (%d): %s", resp.Code, resp.Message)
	}

	media := &ParsedMedia{
		Kind:        KindCheese,
		Category:    "课程",
		Title:       resp.Data.Title,
		Author:      resp.Data.UpInfo.Uname,
		Description: resp.Data.Subtitle,
		CoverURL:    normalizePicURL(resp.Data.Cover),
		SeasonID:    resp.Data.SeasonID,
		SourceURL:   sourceURL,
		Page:        1,
		TotalPages:  1,
	}

	for i, ep := range resp.Data.Episodes {
		selected := targetEP == 0 || targetEP == ep.ID
		media.Episodes = append(media.Episodes, EpisodeItem{
			Index:    i + 1,
			Title:    ep.Title,
			SubTitle: fmt.Sprintf("课程 ep%d · av%d", ep.ID, ep.AID),
			Kind:     KindCheese,
			AID:      ep.AID,
			CID:      ep.CID,
			EPID:     ep.ID,
			Duration: ep.Duration,
			CoverURL: media.CoverURL,
			Badge:    ep.Label,
			Selected: selected,
		})
	}
	media.TotalItems = len(media.Episodes)
	return media, nil
}

// --- Audio / Music Menu (au / am) ---

func (c *Client) parseAudioSong(ctx context.Context, sid int64, sourceURL string) (*ParsedMedia, error) {
	apiURL := fmt.Sprintf("https://www.bilibili.com/audio/music-service-c/web/song/info?sid=%d", sid)
	var resp struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			ID       int64  `json:"id"`
			Title    string `json:"title"`
			Author   string `json:"author"`
			Uname    string `json:"uname"`
			Intro    string `json:"intro"`
			Cover    string `json:"cover"`
			Duration int    `json:"duration"`
		} `json:"data"`
	}
	if _, err := c.doJSON(ctx, http.MethodGet, apiURL, nil, &resp); err != nil {
		return nil, err
	}
	if resp.Code != 0 {
		return nil, fmt.Errorf("获取音频信息失败 (%d): %s", resp.Code, resp.Msg)
	}
	author := resp.Data.Author
	if author == "" {
		author = resp.Data.Uname
	}
	cover := normalizePicURL(resp.Data.Cover)
	return &ParsedMedia{
		Kind:        KindAudio,
		Category:    "音频",
		Title:       resp.Data.Title,
		Author:      author,
		Description: resp.Data.Intro,
		CoverURL:    cover,
		SourceURL:   sourceURL,
		Page:        1,
		TotalPages:  1,
		TotalItems:  1,
		Episodes: []EpisodeItem{
			{
				Index:    1,
				Title:    resp.Data.Title,
				SubTitle: fmt.Sprintf("au%d · M4A", sid),
				Kind:     KindAudio,
				SID:      sid,
				Duration: resp.Data.Duration,
				CoverURL: cover,
				Selected: true,
			},
		},
	}, nil
}

func (c *Client) parseAudioMenu(ctx context.Context, sid int64, sourceURL string) (*ParsedMedia, error) {
	infoURL := fmt.Sprintf("https://www.bilibili.com/audio/music-service-c/web/menu/info?sid=%d", sid)
	var infoResp struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			Title string `json:"title"`
			Uname string `json:"uname"`
			Intro string `json:"intro"`
			Cover string `json:"cover"`
		} `json:"data"`
	}
	_, _ = c.doJSON(ctx, http.MethodGet, infoURL, nil, &infoResp)

	listURL := fmt.Sprintf("https://www.bilibili.com/audio/music-service-c/web/song/of-menu?sid=%d&pn=1&ps=100", sid)
	var listResp struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			Data []struct {
				ID       int64  `json:"id"`
				Title    string `json:"title"`
				Author   string `json:"author"`
				Cover    string `json:"cover"`
				Duration int    `json:"duration"`
			} `json:"data"`
		} `json:"data"`
	}
	if _, err := c.doJSON(ctx, http.MethodGet, listURL, nil, &listResp); err != nil {
		return nil, err
	}
	if listResp.Code != 0 {
		return nil, fmt.Errorf("获取歌单列表失败 (%d): %s", listResp.Code, listResp.Msg)
	}

	title := infoResp.Data.Title
	if title == "" {
		title = fmt.Sprintf("音频歌单 am%d", sid)
	}
	media := &ParsedMedia{
		Kind:        KindAudio,
		Category:    "音频歌单",
		Title:       title,
		Author:      infoResp.Data.Uname,
		Description: infoResp.Data.Intro,
		CoverURL:    normalizePicURL(infoResp.Data.Cover),
		SourceURL:   sourceURL,
		Page:        1,
		TotalPages:  1,
	}
	for i, s := range listResp.Data.Data {
		media.Episodes = append(media.Episodes, EpisodeItem{
			Index:    i + 1,
			Title:    s.Title,
			SubTitle: fmt.Sprintf("au%d · %s", s.ID, s.Author),
			Kind:     KindAudio,
			SID:      s.ID,
			Duration: s.Duration,
			CoverURL: normalizePicURL(s.Cover),
			Selected: true,
		})
	}
	media.TotalItems = len(media.Episodes)
	return media, nil
}

// --- Favlist (收藏夹) ---

func (c *Client) parseFavlist(ctx context.Context, mediaID string, page int, sourceURL string) (*ParsedMedia, error) {
	const ps = 40
	q := url.Values{
		"media_id":     {mediaID},
		"pn":           {strconv.Itoa(page)},
		"ps":           {strconv.Itoa(ps)},
		"order":        {"mtime"},
		"type":         {"0"},
		"tid":          {"0"},
		"platform":     {"web"},
		"web_location": {"333.1387"},
	}
	apiURL := "https://api.bilibili.com/x/v3/fav/resource/list?" + q.Encode()
	var resp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Info struct {
				Title      string `json:"title"`
				Intro      string `json:"intro"`
				Cover      string `json:"cover"`
				MediaCount int    `json:"media_count"`
				Upper      struct {
					Name string `json:"name"`
				} `json:"upper"`
			} `json:"info"`
			Medias []struct {
				ID       int64  `json:"id"`
				Title    string `json:"title"`
				Cover    string `json:"cover"`
				Duration int    `json:"duration"`
				BVID     string `json:"bvid"`
				Upper    struct {
					Name string `json:"name"`
				} `json:"upper"`
			} `json:"medias"`
		} `json:"data"`
	}
	if _, err := c.doJSON(ctx, http.MethodGet, apiURL, nil, &resp); err != nil {
		return nil, err
	}
	if resp.Code != 0 {
		return nil, fmt.Errorf("获取收藏夹失败 (%d): %s", resp.Code, resp.Message)
	}

	totalPages := max(1, int(math.Ceil(float64(resp.Data.Info.MediaCount)/float64(ps))))
	media := &ParsedMedia{
		Kind:        KindVideo,
		Category:    "收藏夹",
		Title:       resp.Data.Info.Title,
		Author:      resp.Data.Info.Upper.Name,
		Description: resp.Data.Info.Intro,
		CoverURL:    normalizePicURL(resp.Data.Info.Cover),
		SourceURL:   sourceURL,
		Page:        page,
		TotalPages:  totalPages,
		TotalItems:  resp.Data.Info.MediaCount,
	}
	firstCover := ""
	for i, m := range resp.Data.Medias {
		if m.BVID == "" || m.Title == "已失效视频" {
			continue
		}
		cov := normalizePicURL(m.Cover)
		if firstCover == "" && cov != "" {
			firstCover = cov
		}
		media.Episodes = append(media.Episodes, EpisodeItem{
			Index:    (page-1)*ps + i + 1,
			Title:    m.Title,
			SubTitle: fmt.Sprintf("%s · %s", m.BVID, m.Upper.Name),
			Kind:     KindVideo,
			BVID:     m.BVID,
			AID:      m.ID,
			Duration: m.Duration,
			CoverURL: cov,
			Selected: false,
		})
	}
	if firstCover != "" {
		media.CoverURL = firstCover
	}
	return media, nil
}

// --- UP Space (UP主空间) ---

func (c *Client) parseSpace(ctx context.Context, mid string, page int, sourceURL string) (*ParsedMedia, error) {
	const ps = 40
	ik, sk, err := c.ensureWBIKeys(ctx)
	if err != nil {
		return nil, err
	}
	signed, err := SignWBI(map[string]string{
		"pn":               strconv.Itoa(page),
		"ps":               strconv.Itoa(ps),
		"tid":              "0",
		"special_type":     "",
		"order":            "pubdate",
		"mid":              mid,
		"index":            "0",
		"keyword":          "",
		"order_avoided":    "true",
		"platform":         "web",
		"web_location":     "333.1387",
		"dm_img_list":      "[]",
		"dm_img_str":       "V2ViR0wgMS4wIChPcGVuR0wgRVMgMi4wIENocm9taXVtKQ",
		"dm_cover_img_str": "QU5HTEUgKE5WSURJQSwgTlZJRElBIEdlRm9yY2UgUlRYIDQwNjAgTGFwdG9wIEdQVSAoMHgwMDAwMjhFMCkgRGlyZWN0M0QxMSB2c181XzAgcHNfNV8wLCBEM0QxMSlHb29nbGUgSW5jLiAoTlZJRElBKQ",
		"dm_img_inter":     `{"ds":[],"wh":[3688,4546,12],"of":[119,238,119]}`,
	}, ik, sk)
	if err != nil {
		return nil, err
	}

	apiURL := "https://api.bilibili.com/x/space/wbi/arc/search?" + signed
	var resp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			List struct {
				Vlist []struct {
					AID    int64  `json:"aid"`
					BVID   string `json:"bvid"`
					Title  string `json:"title"`
					Author string `json:"author"`
					Pic    string `json:"pic"`
					Length string `json:"length"`
				} `json:"vlist"`
			} `json:"list"`
			Page struct {
				Count int `json:"count"`
			} `json:"page"`
		} `json:"data"`
	}
	if _, err := c.doJSON(ctx, http.MethodGet, apiURL, nil, &resp); err != nil {
		return nil, err
	}
	if resp.Code != 0 {
		return nil, fmt.Errorf("获取 UP 主空间投稿失败 (%d): %s", resp.Code, resp.Message)
	}

	author := "UP主 " + mid
	cover := ""
	if len(resp.Data.List.Vlist) > 0 {
		if resp.Data.List.Vlist[0].Author != "" {
			author = resp.Data.List.Vlist[0].Author
		}
		cover = normalizePicURL(resp.Data.List.Vlist[0].Pic)
	}
	totalPages := max(1, int(math.Ceil(float64(resp.Data.Page.Count)/float64(ps))))
	media := &ParsedMedia{
		Kind:       KindVideo,
		Category:   "UP主空间",
		Title:      author + " 的投稿视频",
		Author:     author,
		CoverURL:   cover,
		SourceURL:  sourceURL,
		Page:       page,
		TotalPages: totalPages,
		TotalItems: resp.Data.Page.Count,
	}
	for i, v := range resp.Data.List.Vlist {
		media.Episodes = append(media.Episodes, EpisodeItem{
			Index:    (page-1)*ps + i + 1,
			Title:    v.Title,
			SubTitle: v.BVID,
			Kind:     KindVideo,
			BVID:     v.BVID,
			AID:      v.AID,
			Duration: parseClockDuration(v.Length),
			CoverURL: normalizePicURL(v.Pic),
			Selected: false,
		})
	}
	return media, nil
}

// --- Space Season & Series Lists (合集与系列) ---

func (c *Client) parseSeasonList(ctx context.Context, mid, seasonID string, page int, sourceURL string) (*ParsedMedia, error) {
	const ps = 30
	q := url.Values{
		"mid":          {mid},
		"season_id":    {seasonID},
		"sort_reverse": {"false"},
		"page_size":    {strconv.Itoa(ps)},
		"page_num":     {strconv.Itoa(page)},
		"web_location": {"333.1387"},
	}
	apiURL := "https://api.bilibili.com/x/polymer/web-space/seasons_archives_list?" + q.Encode()
	var resp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Meta struct {
				Name        string `json:"name"`
				Description string `json:"description"`
				Cover       string `json:"cover"`
				Total       int    `json:"total"`
			} `json:"meta"`
			Page struct {
				Total int `json:"total"`
			} `json:"page"`
			Archives []struct {
				AID      int64  `json:"aid"`
				BVID     string `json:"bvid"`
				Title    string `json:"title"`
				Pic      string `json:"pic"`
				Duration int    `json:"duration"`
			} `json:"archives"`
		} `json:"data"`
	}
	if _, err := c.doJSON(ctx, http.MethodGet, apiURL, nil, &resp); err != nil {
		return nil, err
	}
	if resp.Code != 0 {
		return nil, fmt.Errorf("获取合集列表失败 (%d): %s", resp.Code, resp.Message)
	}
	total := resp.Data.Page.Total
	if total == 0 {
		total = resp.Data.Meta.Total
	}
	totalPages := max(1, int(math.Ceil(float64(total)/float64(ps))))
	media := &ParsedMedia{
		Kind:        KindVideo,
		Category:    "订阅合集",
		Title:       resp.Data.Meta.Name,
		Description: resp.Data.Meta.Description,
		CoverURL:    normalizePicURL(resp.Data.Meta.Cover),
		SourceURL:   sourceURL,
		Page:        page,
		TotalPages:  totalPages,
		TotalItems:  total,
	}
	for i, a := range resp.Data.Archives {
		media.Episodes = append(media.Episodes, EpisodeItem{
			Index:    (page-1)*ps + i + 1,
			Title:    a.Title,
			SubTitle: a.BVID,
			Kind:     KindVideo,
			BVID:     a.BVID,
			AID:      a.AID,
			Duration: a.Duration,
			CoverURL: normalizePicURL(a.Pic),
			Selected: false,
		})
	}
	return media, nil
}

func (c *Client) parseSeriesList(ctx context.Context, mid, seriesID string, page int, sourceURL string) (*ParsedMedia, error) {
	const ps = 30
	q := url.Values{
		"mid":          {mid},
		"current_mid":  {"0"},
		"series_id":    {seriesID},
		"only_normal":  {"true"},
		"sort":         {"desc"},
		"ps":           {strconv.Itoa(ps)},
		"pn":           {strconv.Itoa(page)},
		"web_location": {"333.1387"},
	}
	apiURL := "https://api.bilibili.com/x/series/archives?" + q.Encode()
	var resp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Page struct {
				Total int `json:"total"`
			} `json:"page"`
			Archives []struct {
				AID      int64  `json:"aid"`
				BVID     string `json:"bvid"`
				Title    string `json:"title"`
				Pic      string `json:"pic"`
				Duration int    `json:"duration"`
			} `json:"archives"`
		} `json:"data"`
	}
	if _, err := c.doJSON(ctx, http.MethodGet, apiURL, nil, &resp); err != nil {
		return nil, err
	}
	if resp.Code != 0 {
		return nil, fmt.Errorf("获取视频系列失败 (%d): %s", resp.Code, resp.Message)
	}

	title := "视频系列 " + seriesID
	desc := ""
	var metaResp struct {
		Code int `json:"code"`
		Data struct {
			Meta struct {
				Name        string `json:"name"`
				Description string `json:"description"`
			} `json:"meta"`
		} `json:"data"`
	}
	if _, err := c.doJSON(ctx, http.MethodGet, "https://api.bilibili.com/x/series/series?series_id="+seriesID, nil, &metaResp); err == nil && metaResp.Code == 0 && metaResp.Data.Meta.Name != "" {
		title = metaResp.Data.Meta.Name
		desc = metaResp.Data.Meta.Description
	}

	cover := ""
	if len(resp.Data.Archives) > 0 {
		cover = normalizePicURL(resp.Data.Archives[0].Pic)
	}
	totalPages := max(1, int(math.Ceil(float64(resp.Data.Page.Total)/float64(ps))))
	media := &ParsedMedia{
		Kind:        KindVideo,
		Category:    "视频系列",
		Title:       title,
		Description: desc,
		CoverURL:    cover,
		SourceURL:   sourceURL,
		Page:        page,
		TotalPages:  totalPages,
		TotalItems:  resp.Data.Page.Total,
	}
	for i, a := range resp.Data.Archives {
		media.Episodes = append(media.Episodes, EpisodeItem{
			Index:    (page-1)*ps + i + 1,
			Title:    a.Title,
			SubTitle: a.BVID,
			Kind:     KindVideo,
			BVID:     a.BVID,
			AID:      a.AID,
			Duration: a.Duration,
			CoverURL: normalizePicURL(a.Pic),
			Selected: false,
		})
	}
	return media, nil
}

// --- Watch Later (稍后再看) ---

func (c *Client) parseWatchLater(ctx context.Context, sourceURL string, page int) (*ParsedMedia, error) {
	if !c.User().IsLogin {
		return nil, fmt.Errorf("解析「稍后再看」需要先登录 B 站账号")
	}
	const ps = 20
	ik, sk, err := c.ensureWBIKeys(ctx)
	if err != nil {
		return nil, err
	}
	signed, err := SignWBI(map[string]string{
		"pn":           strconv.Itoa(page),
		"ps":           strconv.Itoa(ps),
		"viewed":       "0",
		"key":          "",
		"asc":          "false",
		"need_split":   "true",
		"web_location": "333.881",
	}, ik, sk)
	if err != nil {
		return nil, err
	}
	apiURL := "https://api.bilibili.com/x/v2/history/toview/web?" + signed
	var resp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Count int `json:"count"`
			List  []struct {
				AID      int64  `json:"aid"`
				BVID     string `json:"bvid"`
				CID      int64  `json:"cid"`
				Title    string `json:"title"`
				Pic      string `json:"pic"`
				Duration int    `json:"duration"`
				Owner    struct {
					Name string `json:"name"`
				} `json:"owner"`
			} `json:"list"`
		} `json:"data"`
	}
	if _, err := c.doJSON(ctx, http.MethodGet, apiURL, nil, &resp); err != nil {
		return nil, err
	}
	if resp.Code != 0 {
		return nil, fmt.Errorf("获取稍后再看失败 (%d): %s", resp.Code, resp.Message)
	}

	targetBV := ""
	if m := reQueryBVID.FindStringSubmatch(sourceURL); len(m) > 1 {
		targetBV = m[1]
	}

	cover := ""
	if len(resp.Data.List) > 0 {
		cover = normalizePicURL(resp.Data.List[0].Pic)
	}
	totalPages := max(1, int(math.Ceil(float64(resp.Data.Count)/float64(ps))))
	media := &ParsedMedia{
		Kind:       KindVideo,
		Category:   "稍后再看",
		Title:      "我的稍后再看列表",
		Author:     c.User().Username,
		CoverURL:   cover,
		SourceURL:  sourceURL,
		Page:       page,
		TotalPages: totalPages,
		TotalItems: resp.Data.Count,
	}
	for i, v := range resp.Data.List {
		media.Episodes = append(media.Episodes, EpisodeItem{
			Index:    (page-1)*ps + i + 1,
			Title:    v.Title,
			SubTitle: fmt.Sprintf("%s · %s", v.BVID, v.Owner.Name),
			Kind:     KindVideo,
			BVID:     v.BVID,
			AID:      v.AID,
			CID:      v.CID,
			Duration: v.Duration,
			CoverURL: normalizePicURL(v.Pic),
			Selected: targetBV != "" && strings.EqualFold(v.BVID, targetBV),
		})
	}
	return media, nil
}

// --- History (历史记录) ---

func (c *Client) parseHistory(ctx context.Context, sourceURL string, page int) (*ParsedMedia, error) {
	if !c.User().IsLogin {
		return nil, fmt.Errorf("解析「历史记录」需要先登录 B 站账号")
	}
	const ps = 20
	q := url.Values{
		"pn":               {strconv.Itoa(page)},
		"keyword":          {""},
		"business":         {"archive"},
		"add_time_start":   {"0"},
		"add_time_end":     {"0"},
		"arc_max_duration": {"0"},
		"arc_min_duration": {"0"},
		"device_type":      {"0"},
		"web_location":     {"333.1391"},
	}
	apiURL := "https://api.bilibili.com/x/web-interface/history/search?" + q.Encode()
	var resp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Page struct {
				Total int `json:"total"`
			} `json:"page"`
			List []struct {
				Title      string `json:"title"`
				Cover      string `json:"cover"`
				AuthorName string `json:"author_name"`
				Duration   int    `json:"duration"`
				History    struct {
					OID  int64  `json:"oid"`
					BVID string `json:"bvid"`
					CID  int64  `json:"cid"`
				} `json:"history"`
			} `json:"list"`
		} `json:"data"`
	}
	if _, err := c.doJSON(ctx, http.MethodGet, apiURL, nil, &resp); err != nil {
		return nil, err
	}
	if resp.Code != 0 {
		return nil, fmt.Errorf("获取历史记录失败 (%d): %s", resp.Code, resp.Message)
	}

	cover := ""
	if len(resp.Data.List) > 0 {
		cover = normalizePicURL(resp.Data.List[0].Cover)
	}
	totalPages := max(1, int(math.Ceil(float64(resp.Data.Page.Total)/float64(ps))))
	media := &ParsedMedia{
		Kind:       KindVideo,
		Category:   "历史记录",
		Title:      "我的观看历史",
		Author:     c.User().Username,
		CoverURL:   cover,
		SourceURL:  sourceURL,
		Page:       page,
		TotalPages: totalPages,
		TotalItems: resp.Data.Page.Total,
	}
	for i, v := range resp.Data.List {
		if v.History.BVID == "" {
			continue
		}
		media.Episodes = append(media.Episodes, EpisodeItem{
			Index:    (page-1)*ps + i + 1,
			Title:    v.Title,
			SubTitle: fmt.Sprintf("%s · %s", v.History.BVID, v.AuthorName),
			Kind:     KindVideo,
			BVID:     v.History.BVID,
			AID:      v.History.OID,
			CID:      v.History.CID,
			Duration: v.Duration,
			CoverURL: normalizePicURL(v.Cover),
			Selected: false,
		})
	}
	return media, nil
}

// --- Popular Weekly (每周必看) ---

func (c *Client) parsePopularWeekly(ctx context.Context, sourceURL string) (*ParsedMedia, error) {
	num := ""
	if m := reWeeklyNum.FindStringSubmatch(sourceURL); len(m) > 1 {
		num = m[1]
	}
	if num == "" {
		var listResp struct {
			Code int `json:"code"`
			Data struct {
				List []struct {
					Number int `json:"number"`
				} `json:"list"`
			} `json:"data"`
		}
		if _, err := c.doJSON(ctx, http.MethodGet, "https://api.bilibili.com/x/web-interface/popular/series/list", nil, &listResp); err == nil && len(listResp.Data.List) > 0 {
			num = strconv.Itoa(listResp.Data.List[0].Number)
		} else {
			return nil, fmt.Errorf("无法获取最新一期每周必看期号")
		}
	}

	ik, sk, err := c.ensureWBIKeys(ctx)
	if err != nil {
		return nil, err
	}
	signed, err := SignWBI(map[string]string{
		"number":       num,
		"web_location": "333.934",
	}, ik, sk)
	if err != nil {
		return nil, err
	}
	apiURL := "https://api.bilibili.com/x/web-interface/popular/series/one?" + signed
	var resp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Config struct {
				Name    string `json:"name"`
				Subject string `json:"subject"`
			} `json:"config"`
			List []struct {
				AID      int64  `json:"aid"`
				BVID     string `json:"bvid"`
				CID      int64  `json:"cid"`
				Title    string `json:"title"`
				Pic      string `json:"pic"`
				Duration int    `json:"duration"`
				Owner    struct {
					Name string `json:"name"`
				} `json:"owner"`
			} `json:"list"`
		} `json:"data"`
	}
	if _, err := c.doJSON(ctx, http.MethodGet, apiURL, nil, &resp); err != nil {
		return nil, err
	}
	if resp.Code != 0 {
		return nil, fmt.Errorf("获取每周必看失败 (%d): %s", resp.Code, resp.Message)
	}

	cover := ""
	if len(resp.Data.List) > 0 {
		cover = normalizePicURL(resp.Data.List[0].Pic)
	}
	title := resp.Data.Config.Name
	if resp.Data.Config.Subject != "" {
		title += " · " + resp.Data.Config.Subject
	}
	media := &ParsedMedia{
		Kind:       KindVideo,
		Category:   "每周必看",
		Title:      title,
		Author:     "哔哩哔哩热门",
		CoverURL:   cover,
		SourceURL:  sourceURL,
		Page:       1,
		TotalPages: 1,
		TotalItems: len(resp.Data.List),
	}
	for i, v := range resp.Data.List {
		media.Episodes = append(media.Episodes, EpisodeItem{
			Index:    i + 1,
			Title:    v.Title,
			SubTitle: fmt.Sprintf("%s · %s", v.BVID, v.Owner.Name),
			Kind:     KindVideo,
			BVID:     v.BVID,
			AID:      v.AID,
			CID:      v.CID,
			Duration: v.Duration,
			CoverURL: normalizePicURL(v.Pic),
			Selected: false,
		})
	}
	return media, nil
}

// --- PlayURL Resolver ---

// ResolveEpisodeCID ensures CID and AID are populated for video episodes parsed from list endpoints.
func (c *Client) ResolveEpisodeCID(ctx context.Context, ep *EpisodeItem) error {
	if ep.Kind != KindVideo || ep.CID > 0 || ep.BVID == "" {
		return nil
	}
	ik, sk, err := c.ensureWBIKeys(ctx)
	if err != nil {
		return err
	}
	q, err := SignWBI(map[string]string{"bvid": ep.BVID}, ik, sk)
	if err != nil {
		return err
	}
	var resp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			AID int64 `json:"aid"`
			CID int64 `json:"cid"`
		} `json:"data"`
	}
	if _, err := c.doJSON(ctx, http.MethodGet, "https://api.bilibili.com/x/web-interface/wbi/view?"+q, nil, &resp); err != nil {
		return err
	}
	if resp.Code != 0 {
		return fmt.Errorf("补全视频 CID 失败 (%d): %s", resp.Code, resp.Message)
	}
	ep.CID = resp.Data.CID
	if ep.AID == 0 {
		ep.AID = resp.Data.AID
	}
	return nil
}

// FetchPlayInfo fetches DASH/MP4/FLV/M4A streams for a given episode and selects the best matching quality/codec/audio.
func (c *Client) FetchPlayInfo(ctx context.Context, ep EpisodeItem, qualityID, codecID, audioID int) (*PlayInfo, error) {
	// Audio (au) endpoint
	if ep.Kind == KindAudio {
		apiURL := fmt.Sprintf("https://www.bilibili.com/audio/music-service-c/web/url?sid=%d&privilege=2&quality=2", ep.SID)
		var resp struct {
			Code int    `json:"code"`
			Msg  string `json:"msg"`
			Data struct {
				CDNs []string `json:"cdns"`
			} `json:"data"`
		}
		if _, err := c.doJSON(ctx, http.MethodGet, apiURL, nil, &resp); err != nil {
			return nil, err
		}
		if resp.Code != 0 || len(resp.Data.CDNs) == 0 {
			return nil, fmt.Errorf("获取音频流失败 (%d): %s", resp.Code, resp.Msg)
		}
		return &PlayInfo{
			IsDASH:      false,
			IsAudioOnly: true,
			DirectURLs:  resp.Data.CDNs,
			DirectExt:   "m4a",
			ActualAudio: 30280,
		}, nil
	}

	if err := c.ResolveEpisodeCID(ctx, &ep); err != nil {
		return nil, err
	}

	reqQN := qualityID
	if reqQN == 200 || reqQN <= 0 {
		reqQN = 127
	}

	var apiURL string
	switch ep.Kind {
	case KindBangumi:
		q := url.Values{}
		if ep.BVID != "" {
			q.Set("bvid", ep.BVID)
		}
		if ep.EPID > 0 {
			q.Set("ep_id", strconv.FormatInt(ep.EPID, 10))
		}
		q.Set("cid", strconv.FormatInt(ep.CID, 10))
		q.Set("qn", strconv.Itoa(reqQN))
		q.Set("fnver", "0")
		q.Set("fnval", "143312")
		q.Set("fourk", "1")
		apiURL = "https://api.bilibili.com/pgc/player/web/playurl?" + q.Encode()
	case KindCheese:
		q := url.Values{}
		q.Set("avid", strconv.FormatInt(ep.AID, 10))
		q.Set("cid", strconv.FormatInt(ep.CID, 10))
		q.Set("qn", strconv.Itoa(reqQN))
		q.Set("fnver", "0")
		q.Set("fnval", "16")
		q.Set("fourk", "1")
		q.Set("ep_id", strconv.FormatInt(ep.EPID, 10))
		apiURL = "https://api.bilibili.com/pugv/player/web/playurl?" + q.Encode()
	default:
		ik, sk, err := c.ensureWBIKeys(ctx)
		if err != nil {
			return nil, err
		}
		signed, err := SignWBI(map[string]string{
			"bvid":  ep.BVID,
			"cid":   strconv.FormatInt(ep.CID, 10),
			"qn":    strconv.Itoa(reqQN),
			"fnver": "0",
			"fnval": "4048",
			"fourk": "1",
		}, ik, sk)
		if err != nil {
			return nil, err
		}
		apiURL = "https://api.bilibili.com/x/player/wbi/playurl?" + signed
	}

	type dashStream struct {
		ID        int      `json:"id"`
		BaseURL   string   `json:"baseUrl"`
		BaseURL2  string   `json:"base_url"`
		BackupURL []string `json:"backupUrl"`
		Backup2   []string `json:"backup_url"`
		Bandwidth int64    `json:"bandwidth"`
		Codecs    string   `json:"codecs"`
		Width     int      `json:"width"`
		Height    int      `json:"height"`
		FrameRate string   `json:"frameRate"`
		CodecID   int      `json:"codecid"`
	}
	type playPayload struct {
		Quality       int    `json:"quality"`
		Format        string `json:"format"`
		AcceptQuality []int  `json:"accept_quality"`
		Dash          *struct {
			Video []dashStream `json:"video"`
			Audio []dashStream `json:"audio"`
			Dolby *struct {
				Audio []dashStream `json:"audio"`
			} `json:"dolby"`
			Flac *struct {
				Audio *dashStream `json:"audio"`
			} `json:"flac"`
		} `json:"dash"`
		Durl []struct {
			URL       string   `json:"url"`
			BackupURL []string `json:"backup_url"`
		} `json:"durl"`
	}

	var resp struct {
		Code    int          `json:"code"`
		Message string       `json:"message"`
		Data    *playPayload `json:"data"`
		Result  *playPayload `json:"result"`
	}

	_, err := c.doJSON(ctx, http.MethodGet, apiURL, nil, &resp)
	if err != nil {
		return nil, err
	}
	if resp.Code != 0 {
		return nil, fmt.Errorf("获取播放地址失败 (%d): %s", resp.Code, resp.Message)
	}

	payload := resp.Data
	if payload == nil {
		payload = resp.Result
	}
	if payload == nil {
		return nil, fmt.Errorf("B 站未返回有效的媒体流数据")
	}

	collectURLs := func(ds dashStream) []string {
		var urls []string
		if ds.BaseURL != "" {
			urls = append(urls, ds.BaseURL)
		} else if ds.BaseURL2 != "" {
			urls = append(urls, ds.BaseURL2)
		}
		urls = append(urls, ds.BackupURL...)
		urls = append(urls, ds.Backup2...)
		return urls
	}

	info := &PlayInfo{
		AvailQuality: payload.AcceptQuality,
	}

	if payload.Dash != nil && len(payload.Dash.Video) > 0 {
		info.IsDASH = true
		vMap := make(map[int]map[int]StreamCandidate)
		var qList []int
		qSeen := make(map[int]bool)

		for _, v := range payload.Dash.Video {
			if _, ok := vMap[v.ID]; !ok {
				vMap[v.ID] = make(map[int]StreamCandidate)
			}
			if !qSeen[v.ID] {
				qSeen[v.ID] = true
				qList = append(qList, v.ID)
			}
			vMap[v.ID][v.CodecID] = StreamCandidate{
				ID:        v.ID,
				CodecID:   v.CodecID,
				Codecs:    v.Codecs,
				Bandwidth: v.Bandwidth,
				Width:     v.Width,
				Height:    v.Height,
				FrameRate: v.FrameRate,
				URLs:      collectURLs(v),
				Ext:       "m4s",
			}
		}
		sort.Slice(qList, func(i, j int) bool { return qList[i] > qList[j] })
		info.AvailQuality = qList

		chosenQ := 0
		if qualityID == 200 || qualityID <= 0 {
			for _, pq := range VideoQualityPriority {
				if qSeen[pq] {
					chosenQ = pq
					break
				}
			}
		} else if qSeen[qualityID] {
			chosenQ = qualityID
		}
		if chosenQ == 0 && len(qList) > 0 {
			chosenQ = qList[0]
		}

		if codecs, ok := vMap[chosenQ]; ok {
			var chosen *StreamCandidate
			if codecID != 20 && codecID > 0 {
				if sc, exists := codecs[codecID]; exists {
					cp := sc
					chosen = &cp
				}
			}
			if chosen == nil {
				for _, pc := range VideoCodecPriority {
					if sc, exists := codecs[pc]; exists {
						cp := sc
						chosen = &cp
						break
					}
				}
			}
			if chosen == nil {
				for _, sc := range codecs {
					cp := sc
					chosen = &cp
					break
				}
			}
			if chosen != nil {
				info.VideoStream = chosen
				info.ActualQuality = chosen.ID
				info.ActualCodec = chosen.CodecID
			}
		}

		aMap := make(map[int]StreamCandidate)
		if payload.Dash.Flac != nil && payload.Dash.Flac.Audio != nil {
			a := *payload.Dash.Flac.Audio
			aMap[30251] = StreamCandidate{
				ID:        30251,
				Codecs:    a.Codecs,
				Bandwidth: a.Bandwidth,
				URLs:      collectURLs(a),
				Ext:       "flac",
			}
		}
		if payload.Dash.Dolby != nil && len(payload.Dash.Dolby.Audio) > 0 {
			a := payload.Dash.Dolby.Audio[0]
			aMap[30250] = StreamCandidate{
				ID:        30250,
				Codecs:    a.Codecs,
				Bandwidth: a.Bandwidth,
				URLs:      collectURLs(a),
				Ext:       "m4a",
			}
		}
		for _, a := range payload.Dash.Audio {
			if _, exists := aMap[a.ID]; !exists {
				aMap[a.ID] = StreamCandidate{
					ID:        a.ID,
					Codecs:    a.Codecs,
					Bandwidth: a.Bandwidth,
					URLs:      collectURLs(a),
					Ext:       "m4s",
				}
			}
		}

		var chosenA *StreamCandidate
		if audioID != 30300 && audioID > 0 {
			if sc, ok := aMap[audioID]; ok {
				cp := sc
				chosenA = &cp
			}
		}
		if chosenA == nil {
			for _, pa := range AudioQualityPriority {
				if sc, ok := aMap[pa]; ok {
					cp := sc
					chosenA = &cp
					break
				}
			}
		}
		if chosenA == nil {
			for _, sc := range aMap {
				cp := sc
				chosenA = &cp
				break
			}
		}
		if chosenA != nil {
			info.AudioStream = chosenA
			info.ActualAudio = chosenA.ID
		}

		return info, nil
	}

	if len(payload.Durl) > 0 {
		var urls []string
		urls = append(urls, payload.Durl[0].URL)
		urls = append(urls, payload.Durl[0].BackupURL...)
		ext := "mp4"
		if strings.HasPrefix(payload.Format, "flv") {
			ext = "flv"
		}
		info.IsDASH = false
		info.DirectURLs = urls
		info.DirectExt = ext
		info.ActualQuality = payload.Quality
		info.ActualCodec = 7
		return info, nil
	}

	return nil, fmt.Errorf("未找到可用的视频流（可能需要登录大会员或购买课程）")
}

func normalizePicURL(u string) string {
	u = strings.TrimSpace(u)
	if strings.HasPrefix(u, "//") {
		return "https:" + u
	}
	if strings.HasPrefix(u, "http://") {
		return "https://" + strings.TrimPrefix(u, "http://")
	}
	return u
}

func parseClockDuration(s string) int {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) == 2 {
		m, _ := strconv.Atoi(parts[0])
		sec, _ := strconv.Atoi(parts[1])
		return m*60 + sec
	}
	if len(parts) == 3 {
		h, _ := strconv.Atoi(parts[0])
		m, _ := strconv.Atoi(parts[1])
		sec, _ := strconv.Atoi(parts[2])
		return h*3600 + m*60 + sec
	}
	return 0
}
