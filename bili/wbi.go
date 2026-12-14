package bili

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Exact mixinKeyEncTab from Bili23-Downloader (src/util/parse/parser/base.py).
var mixinKeyEncTab = []int{
	46, 47, 18, 2, 53, 8, 23, 32, 15, 50, 10, 31, 58, 3, 45, 35, 27, 43, 5, 49,
	33, 9, 42, 19, 29, 28, 14, 39, 12, 38, 41, 13, 37, 48, 7, 16, 24, 55, 40,
	61, 26, 17, 0, 1, 60, 51, 30, 4, 22, 25, 54, 21, 56, 59, 6, 63, 57, 62, 11,
	36, 20, 34, 44, 52,
}

func getMixinKey(orig string) string {
	var b strings.Builder
	b.Grow(32)
	for _, idx := range mixinKeyEncTab {
		if idx < len(orig) {
			b.WriteByte(orig[idx])
			if b.Len() == 32 {
				break
			}
		}
	}
	return b.String()
}

func sanitizeWbiValue(v string) string {
	var b strings.Builder
	b.Grow(len(v))
	for i := 0; i < len(v); i++ {
		switch v[i] {
		case '!', '\'', '(', ')', '*':
			continue
		default:
			b.WriteByte(v[i])
		}
	}
	return b.String()
}

// SignWBI signs query parameters using Bilibili's WBI algorithm.
func SignWBI(params map[string]string, imgKey, subKey string) (string, error) {
	orig := imgKey + subKey
	if len(orig) < 64 {
		return "", fmt.Errorf("WBI 签名密钥未就绪，请检查网络连接")
	}
	mixinKey := getMixinKey(orig)

	cloned := make(map[string]string, len(params)+1)
	for k, v := range params {
		cloned[k] = sanitizeWbiValue(v)
	}
	cloned["wts"] = strconv.FormatInt(time.Now().Unix(), 10)

	keys := make([]string, 0, len(cloned))
	for k := range cloned {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var parts []string
	for _, k := range keys {
		parts = append(parts, url.QueryEscape(k)+"="+url.QueryEscape(cloned[k]))
	}
	query := strings.Join(parts, "&")

	sum := md5.Sum([]byte(query + mixinKey))
	wRid := hex.EncodeToString(sum[:])

	return query + "&w_rid=" + wRid, nil
}

// AIDToBVID converts a numeric av ID to its BV ID (exact algorithm from Bili23-Downloader).
func AIDToBVID(aid int64) string {
	const (
		xorCode  int64 = 23442827791579
		maxAID   int64 = 1 << 51
		alphabet       = "FcwAPNKTMug3GV5Lj7EJnHpWsx4tb8haYeviqBz6rkCy12mUSDQX9RdoZf"
	)
	encodeMap := []int{8, 7, 0, 5, 1, 3, 2, 4, 6}
	bvid := make([]byte, 9)
	tmp := (maxAID | aid) ^ xorCode
	base := int64(len(alphabet))
	for i := 0; i < len(encodeMap); i++ {
		bvid[encodeMap[i]] = alphabet[tmp%base]
		tmp /= base
	}
	return "BV1" + string(bvid)
}
