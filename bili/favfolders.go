package bili

import (
	"context"
	"fmt"
	"net/http"
)

// FavFolder represents a single Bilibili favorite folder owned by the user.
type FavFolder struct {
	ID         int64  `json:"id"`
	MID        int64  `json:"mid"`
	Title      string `json:"title"`
	MediaCount int    `json:"media_count"`
	URL        string `json:"url"`
}

// FetchUserFavFolders returns all created favorite folders for the given UID.
func (c *Client) FetchUserFavFolders(ctx context.Context, uid int64) ([]FavFolder, error) {
	if uid <= 0 {
		return nil, nil
	}
	apiURL := fmt.Sprintf("https://api.bilibili.com/x/v3/fav/folder/created/list-all?up_mid=%d", uid)
	var resp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    *struct {
			Count int `json:"count"`
			List  []struct {
				ID         int64  `json:"id"`
				MID        int64  `json:"mid"`
				Title      string `json:"title"`
				MediaCount int    `json:"media_count"`
			} `json:"list"`
		} `json:"data"`
	}
	if _, err := c.doJSON(ctx, http.MethodGet, apiURL, nil, &resp); err != nil {
		return nil, err
	}
	if resp.Code != 0 {
		return nil, fmt.Errorf("获取收藏夹列表失败 (%d): %s", resp.Code, resp.Message)
	}
	if resp.Data == nil {
		return nil, nil
	}
	out := make([]FavFolder, 0, len(resp.Data.List))
	for _, it := range resp.Data.List {
		mid := it.MID
		if mid == 0 {
			mid = uid
		}
		out = append(out, FavFolder{
			ID:         it.ID,
			MID:        mid,
			Title:      it.Title,
			MediaCount: it.MediaCount,
			URL:        fmt.Sprintf("https://space.bilibili.com/%d/favlist?fid=%d", mid, it.ID),
		})
	}
	return out, nil
}
