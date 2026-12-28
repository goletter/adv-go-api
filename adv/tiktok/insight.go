package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type TikTokInsightResponse struct {
	Code      int64  `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
	Data      struct {
		List     []TikTokInsight `json:"list"`
		PageInfo struct {
			PageSize    int `json:"page_size"`
			TotalPage   int `json:"total_page"`
			Page        int `json:"page"`
			TotalNumber int `json:"total_number"`
		} `json:"page_info"`
	} `json:"data"`
}

type TikTokInsight struct {
	Metrics struct {
		Impressions    string `json:"impressions"`
		Spend          string `json:"spend"`
		Clicks         string `json:"clicks"`
		AdvertiserName string `json:"advertiser_name"`
	} `json:"metrics"`
	Dimensions struct {
		AdvertiserId string `json:"advertiser_id"`
		StatTimeDay  string `json:"stat_time_day"`
	} `json:"dimensions"`
}

func main() {
	const accessToken = ""
	req, err := http.NewRequest(http.MethodGet, "https://business-api.tiktok.com/open_api/v1.3/report/integrated/get/", nil)
	if err != nil {
		fmt.Printf("创建请求失败: %v\n", err)
		return
	}
	query := req.URL.Query()

	dimensions := []string{
		"advertiser_id",
		"stat_time_day",
	}
	a, _ := json.Marshal(dimensions)

	metrics := []string{
		"spend",
		"impressions",
		"clicks",
		"advertiser_name",
	}
	b, _ := json.Marshal(metrics)

	query.Set("advertiser_id", "7693089973374599176")
	query.Set("report_type", "BASIC")
	query.Set("data_level", "AUCTION_ADVERTISER")
	query.Set("dimensions", string(a))
	query.Set("metrics", string(b))
	query.Set("start_date", "2026-12-10")
	query.Set("end_date", "2026-12-28")
	query.Set("page", "1")
	query.Set("page_size", "100")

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

	var result TikTokInsightResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		fmt.Printf("解析 TikTok 报表响应失败 (HTTP %d): %v\n", resp.StatusCode, err)
		return
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || result.Code != 0 {
		fmt.Printf("查询 TikTok 报表失败 (HTTP %d, code=%d, request_id=%s): %s\n",
			resp.StatusCode, result.Code, result.RequestID, result.Message)
		return
	}
	if len(result.Data.List) == 0 {
		fmt.Printf("未返回报表数据 (request_id=%s)\n", result.RequestID)
		return
	}

	page := result.Data.PageInfo
	fmt.Printf("第 %d/%d 页，共 %d 条记录\n", page.Page, page.TotalPage, page.TotalNumber)
	for _, row := range result.Data.List {
		fmt.Printf("账户名称: %s，账户ID: %s，日期: %s，花费: %s，展示: %s，点击: %s\n",
			row.Metrics.AdvertiserName, row.Dimensions.AdvertiserId, row.Dimensions.StatTimeDay, row.Metrics.Spend, row.Metrics.Impressions, row.Metrics.Clicks)
	}
}
