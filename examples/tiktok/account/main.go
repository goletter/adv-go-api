package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type TikTokAdvertiserResponse struct {
	Code      int64  `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
	Data      struct {
		List []TikTokAdvertiser `json:"list"`
	} `json:"data"`
}

type TikTokAdvertiser struct {
	AdvertiserAccountType string      `json:"advertiser_account_type"`
	AdvertiserID          string      `json:"advertiser_id"`
	Balance               json.Number `json:"balance"`
	Company               string      `json:"company"`
	Country               string      `json:"country"`
	CreateTime            int64       `json:"create_time"`
	Currency              string      `json:"currency"`
	Description           string      `json:"description"`
	DisplayTimezone       string      `json:"display_timezone"`
	Industry              string      `json:"industry"`
	IndustryID            string      `json:"industry_id"`
	Language              string      `json:"language"`
	LicenseNo             string      `json:"license_no"`
	Name                  string      `json:"name"`
	PromotionArea         string      `json:"promotion_area"`
	Role                  string      `json:"role"`
	Status                string      `json:"status"`
	Timezone              string      `json:"timezone"`
}

func main() {
	const accessToken = ""
	req, err := http.NewRequest(http.MethodGet, "https://business-api.tiktok.com/open_api/v1.3/advertiser/info/", nil)
	if err != nil {
		fmt.Printf("创建请求失败: %v\n", err)
		return
	}
	query := req.URL.Query()

	advertiserIDs := []string{
		"7678697981037821973",
	}

	b, err := json.Marshal(advertiserIDs)
	if err != nil {
		fmt.Printf("编码广告主 ID 失败: %v\n", err)
		return
	}

	query.Set("advertiser_ids", string(b))
	req.URL.RawQuery = query.Encode()
	req.Header.Set("Access-Token", accessToken)

	client := &http.Client{
		Timeout: 30 * time.Second,
	}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Printf("GET 请求失败: %v\n", err)
		return
	}
	defer func(Body io.ReadCloser) { _ = Body.Close() }(resp.Body)

	var result TikTokAdvertiserResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		fmt.Printf("解析 TikTok 响应失败 (HTTP %d): %v\n", resp.StatusCode, err)
		return
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || result.Code != 0 {
		fmt.Printf("查询广告主失败 (HTTP %d, code=%d, request_id=%s): %s\n",
			resp.StatusCode, result.Code, result.RequestID, result.Message)
		return
	}
	if len(result.Data.List) == 0 {
		fmt.Printf("未返回广告主信息 (request_id=%s)\n", result.RequestID)
		return
	}
	for _, advertiser := range result.Data.List {
		fmt.Printf("广告主 ID: %s，名称: %s，状态: %s，余额: %s %s\n",
			advertiser.AdvertiserID, advertiser.Name, advertiser.Status, advertiser.Balance, advertiser.Currency)
	}
}
