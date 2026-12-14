package bili

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"
)

const DefaultUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

type QRGenerateResult struct {
	URL       string
	QRCodeKey string
}

type QRPollResult struct {
	Code    int    // 0=成功, 86101=未扫码, 86090=已扫码未确认, 86038=已过期
	Message string
	URL     string
}

// Client manages authenticated HTTP requests to Bilibili APIs.
type Client struct {
	mu      sync.RWMutex
	http    *http.Client
	cookies map[string]string
	imgKey  string
	subKey  string
	user    UserInfo
	proxy   string
}

func NewClient(cfg Config) *Client {
	c := &Client{
		cookies: make(map[string]string),
	}
	c.ApplyConfig(cfg)
	return c
}

func (c *Client) ApplyConfig(cfg Config) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if cfg.SESSDATA != "" {
		c.cookies["SESSDATA"] = cfg.SESSDATA
	}
	if cfg.BiliJCT != "" {
		c.cookies["bili_jct"] = cfg.BiliJCT
	}
	if cfg.DedeUserID != "" {
		c.cookies["DedeUserID"] = cfg.DedeUserID
	}
	if cfg.DedeUserIDMd5 != "" {
		c.cookies["DedeUserID__ckMd5"] = cfg.DedeUserIDMd5
	}
	if cfg.Buvid3 != "" {
		c.cookies["buvid3"] = cfg.Buvid3
	}
	if cfg.Buvid4 != "" {
		c.cookies["buvid4"] = cfg.Buvid4
	}
	c.proxy = strings.TrimSpace(cfg.ProxyURL)
	c.http = c.buildHTTPClientLocked(20 * time.Second)
}

func (c *Client) buildHTTPClientLocked(timeout time.Duration) *http.Client {
	tr := &http.Transport{
		MaxIdleConns:        48,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     60 * time.Second,
		Proxy:               http.ProxyFromEnvironment,
	}
	if c.proxy != "" {
		if u, err := url.Parse(c.proxy); err == nil && u.Scheme != "" && u.Host != "" {
			tr.Proxy = http.ProxyURL(u)
		}
	}
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
	}
}

// DownloadHTTPClient returns a client without a short overall timeout for large media streams.
func (c *Client) DownloadHTTPClient() *http.Client {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.buildHTTPClientLocked(0)
}

func (c *Client) cookieHeader() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if len(c.cookies) == 0 {
		return ""
	}
	var parts []string
	for k, v := range c.cookies {
		if v != "" {
			parts = append(parts, k+"="+v)
		}
	}
	return strings.Join(parts, "; ")
}

func (c *Client) ExportCookies() (sessdata, biliJct, dedeUserID, dedeUserIDMd5, buvid3, buvid4 string) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.cookies["SESSDATA"], c.cookies["bili_jct"], c.cookies["DedeUserID"],
		c.cookies["DedeUserID__ckMd5"], c.cookies["buvid3"], c.cookies["buvid4"]
}

func (c *Client) SetCookieString(raw string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "=") {
		// User pasted bare SESSDATA value
		c.cookies["SESSDATA"] = raw
		return
	}
	for _, part := range strings.Split(raw, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if k != "" && v != "" {
			c.cookies[k] = v
		}
	}
}

func (c *Client) ClearAuthCookies() {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.cookies, "SESSDATA")
	delete(c.cookies, "bili_jct")
	delete(c.cookies, "DedeUserID")
	delete(c.cookies, "DedeUserID__ckMd5")
	c.user = UserInfo{}
}

func (c *Client) User() UserInfo {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.user
}

func (c *Client) SetHeaders(req *http.Request) {
	req.Header.Set("User-Agent", DefaultUserAgent)
	req.Header.Set("Referer", "https://www.bilibili.com/")
	req.Header.Set("Origin", "https://www.bilibili.com")
	if ck := c.cookieHeader(); ck != "" {
		req.Header.Set("Cookie", ck)
	}
}

func (c *Client) doJSON(ctx context.Context, method, rawURL string, body io.Reader, out any) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return nil, err
	}
	c.SetHeaders(req)
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}

	c.mu.RLock()
	hc := c.http
	c.mu.RUnlock()

	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	// Capture any Set-Cookie headers automatically
	if setCookies := resp.Cookies(); len(setCookies) > 0 {
		c.mu.Lock()
		for _, sc := range setCookies {
			if sc.Name != "" && sc.Value != "" {
				c.cookies[sc.Name] = sc.Value
			}
		}
		c.mu.Unlock()
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return resp, err
	}
	if resp.StatusCode >= 400 {
		return resp, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data[:min(len(data), 200)])))
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			return resp, fmt.Errorf("解析 JSON 失败: %w", err)
		}
	}
	return resp, nil
}

// InitSession fetches buvid3/buvid4 (if missing) and nav (WBI keys + user info).
func (c *Client) InitSession(ctx context.Context) (UserInfo, error) {
	c.mu.RLock()
	hasBuvid := c.cookies["buvid3"] != ""
	c.mu.RUnlock()
	if !hasBuvid {
		_ = c.FetchBuvid(ctx)
	}
	return c.FetchNav(ctx)
}

func (c *Client) FetchBuvid(ctx context.Context) error {
	var resp struct {
		Code int `json:"code"`
		Data struct {
			B3 string `json:"b_3"`
			B4 string `json:"b_4"`
		} `json:"data"`
	}
	_, err := c.doJSON(ctx, http.MethodGet, "https://api.bilibili.com/x/frontend/finger/spi", nil, &resp)
	if err != nil {
		return err
	}
	if resp.Code == 0 && resp.Data.B3 != "" {
		c.mu.Lock()
		c.cookies["buvid3"] = resp.Data.B3
		if resp.Data.B4 != "" {
			c.cookies["buvid4"] = resp.Data.B4
		}
		c.mu.Unlock()
	}
	return nil
}

func extractKeyStem(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	base := path.Base(u.Path)
	ext := path.Ext(base)
	return strings.TrimSuffix(base, ext)
}

// FetchNav refreshes WBI signing keys and returns current user info.
func (c *Client) FetchNav(ctx context.Context) (UserInfo, error) {
	var resp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			IsLogin   bool   `json:"isLogin"`
			Mid       int64  `json:"mid"`
			Uname     string `json:"uname"`
			Face      string `json:"face"`
			VipStatus int    `json:"vipStatus"`
			VipLabel  struct {
				Text string `json:"text"`
			} `json:"vip_label"`
			WbiImg struct {
				ImgURL string `json:"img_url"`
				SubURL string `json:"sub_url"`
			} `json:"wbi_img"`
		} `json:"data"`
	}
	_, err := c.doJSON(ctx, http.MethodGet, "https://api.bilibili.com/x/web-interface/nav", nil, &resp)
	if err != nil {
		return UserInfo{}, err
	}

	imgKey := extractKeyStem(resp.Data.WbiImg.ImgURL)
	subKey := extractKeyStem(resp.Data.WbiImg.SubURL)

	u := UserInfo{
		IsLogin:   resp.Data.IsLogin,
		UID:       resp.Data.Mid,
		Username:  resp.Data.Uname,
		FaceURL:   resp.Data.Face,
		VIPStatus: resp.Data.VipStatus,
		VIPLabel:  resp.Data.VipLabel.Text,
	}

	c.mu.Lock()
	if imgKey != "" && subKey != "" {
		c.imgKey = imgKey
		c.subKey = subKey
	}
	c.user = u
	c.mu.Unlock()

	return u, nil
}

func (c *Client) ensureWBIKeys(ctx context.Context) (string, string, error) {
	c.mu.RLock()
	ik, sk := c.imgKey, c.subKey
	c.mu.RUnlock()
	if len(ik)+len(sk) >= 64 {
		return ik, sk, nil
	}
	if _, err := c.FetchNav(ctx); err != nil {
		return "", "", fmt.Errorf("获取 WBI 密钥失败: %w", err)
	}
	c.mu.RLock()
	ik, sk = c.imgKey, c.subKey
	c.mu.RUnlock()
	if len(ik)+len(sk) < 64 {
		return "", "", fmt.Errorf("未能从 B 站接口获取 WBI 签名密钥")
	}
	return ik, sk, nil
}

// GenerateQRCode requests a new login QR code from Bilibili passport API.
func (c *Client) GenerateQRCode(ctx context.Context) (QRGenerateResult, error) {
	u := "https://passport.bilibili.com/x/passport-login/web/qrcode/generate?source=main-fe-header&go_url=https%3A%2F%2Fwww.bilibili.com%2F&web_location=333.1007"
	var resp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			URL       string `json:"url"`
			QRCodeKey string `json:"qrcode_key"`
		} `json:"data"`
	}
	_, err := c.doJSON(ctx, http.MethodGet, u, nil, &resp)
	if err != nil {
		return QRGenerateResult{}, err
	}
	if resp.Code != 0 {
		return QRGenerateResult{}, fmt.Errorf("获取二维码失败 (%d): %s", resp.Code, resp.Message)
	}
	return QRGenerateResult{
		URL:       resp.Data.URL,
		QRCodeKey: resp.Data.QRCodeKey,
	}, nil
}

// PollQRCode checks the scan status of a QR code login session.
func (c *Client) PollQRCode(ctx context.Context, key string) (QRPollResult, error) {
	u := "https://passport.bilibili.com/x/passport-login/web/qrcode/poll?qrcode_key=" + url.QueryEscape(key)
	var resp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			URL     string `json:"url"`
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"data"`
	}
	_, err := c.doJSON(ctx, http.MethodGet, u, nil, &resp)
	if err != nil {
		return QRPollResult{}, err
	}
	if resp.Code != 0 {
		return QRPollResult{}, fmt.Errorf("轮询扫码状态失败 (%d): %s", resp.Code, resp.Message)
	}

	// On success, also parse fallback cookies from Data.URL query params if Set-Cookie missed any
	if resp.Data.Code == 0 && resp.Data.URL != "" {
		if parsed, err := url.Parse(resp.Data.URL); err == nil {
			q := parsed.Query()
			c.mu.Lock()
			for _, k := range []string{"SESSDATA", "bili_jct", "DedeUserID", "DedeUserID__ckMd5"} {
				if v := q.Get(k); v != "" {
					c.cookies[k] = v
				}
			}
			c.mu.Unlock()
		}
	}

	return QRPollResult{
		Code:    resp.Data.Code,
		Message: resp.Data.Message,
		URL:     resp.Data.URL,
	}, nil
}

// Logout signs out from Bilibili and clears local auth cookies.
func (c *Client) Logout(ctx context.Context) {
	c.mu.RLock()
	jct := c.cookies["bili_jct"]
	c.mu.RUnlock()
	if jct != "" {
		form := url.Values{"biliCSRF": {jct}}
		_, _ = c.doJSON(ctx, http.MethodPost, "https://passport.bilibili.com/login/exit/v2", strings.NewReader(form.Encode()), nil)
	}
	c.ClearAuthCookies()
}

// FetchImage downloads and decodes a remote JPEG/PNG image (e.g. cover thumbnail or avatar).
func (c *Client) FetchImage(ctx context.Context, rawURL string) (image.Image, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil, fmt.Errorf("empty image url")
	}
	if strings.HasPrefix(rawURL, "//") {
		rawURL = "https:" + rawURL
	} else if strings.HasPrefix(rawURL, "http://") {
		rawURL = "https://" + strings.TrimPrefix(rawURL, "http://")
	}

	decodeOnce := func(targetURL string) (image.Image, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
		if err != nil {
			return nil, err
		}
		c.SetHeaders(req)
		c.mu.RLock()
		hc := c.http
		c.mu.RUnlock()

		resp, err := hc.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
		if err != nil {
			return nil, err
		}
		img, _, err := image.Decode(bytes.NewReader(data))
		return img, err
	}

	img, err := decodeOnce(rawURL)
	if err == nil {
		return img, nil
	}
	if strings.Contains(rawURL, "hdslb.com") {
		base := rawURL
		if idx := strings.Index(base, "@"); idx > 0 {
			base = base[:idx]
		}
		if img2, err2 := decodeOnce(base + "@480w_300h_1c.jpg"); err2 == nil {
			return img2, nil
		}
	}
	return nil, err
}

// ResolveRedirect follows a b23.tv short link to its final destination URL.
func (c *Client) ResolveRedirect(ctx context.Context, rawURL string) (string, error) {
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		rawURL = "https://" + rawURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	c.SetHeaders(req)
	c.mu.RLock()
	hc := c.http
	c.mu.RUnlock()

	resp, err := hc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.Request != nil && resp.Request.URL != nil {
		return resp.Request.URL.String(), nil
	}
	return rawURL, nil
}
