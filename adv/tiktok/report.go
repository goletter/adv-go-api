package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"time"
)

type TikTokReportResponse struct {
	Code      int64  `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
	Data      struct {
		List     []TikTokReport `json:"list"`
		PageInfo struct {
			PageSize    int `json:"page_size"`
			TotalPage   int `json:"total_page"`
			Page        int `json:"page"`
			TotalNumber int `json:"total_number"`
		} `json:"page_info"`
	} `json:"data"`
}

type TikTokReport struct {
	Metrics struct {
		CampaignName        string `json:"campaign_name"`
		Reach               string `json:"reach"`
		Impressions         string `json:"impressions"`
		Frequency           string `json:"frequency"`
		Cpc                 string `json:"cpc"`
		Purchase            string `json:"purchase"`
		CostPerPurchase     string `json:"cost_per_purchase"`
		TotalActivePayRoas  string `json:"total_active_pay_roas"`
		Registration        string `json:"registration"`
		CostPerRegistration string `json:"cost_per_registration"`
		Spend               string `json:"spend"`
		Clicks              string `json:"clicks"`
		AdvertiserName      string `json:"advertiser_name"`
	} `json:"metrics"`
	Dimensions struct {
		CampaignId  string `json:"campaign_id"`
		StatTimeDay string `json:"stat_time_day"`
	} `json:"dimensions"`
}

func main() {
	raw := flag.Bool("raw", false, "仅打印 HTTP 状态码和原始响应")
	flag.Parse()

	const advertiserID = "7693089973374599176"
	const accessToken = ""
	req, err := http.NewRequest(http.MethodGet, "https://business-api.tiktok.com/open_api/v1.3/report/integrated/get/", nil)
	if err != nil {
		fmt.Printf("创建请求失败: %v\n", err)
		return
	}
	query := req.URL.Query()

	// AUCTION_CAMPAIGN 按广告系列分组，advertiser_id 只用于指定查询账户。
	dimensions := []string{
		"campaign_id",
		"stat_time_day",
	}
	dimensionsJSON, _ := json.Marshal(dimensions)

	metrics := []string{
		"spend",
		"campaign_name",
		"advertiser_name",
		"reach",
		"impressions",
		"frequency",
		"clicks",
		"cpc",
		"purchase",
		"cost_per_purchase",
		"total_active_pay_roas",
		"registration",
		"cost_per_registration",
	}
	metricsJSON, _ := json.Marshal(metrics)

	query.Set("advertiser_id", advertiserID)
	query.Set("report_type", "BASIC")
	query.Set("data_level", "AUCTION_CAMPAIGN")
	query.Set("dimensions", string(dimensionsJSON))
	query.Set("metrics", string(metricsJSON))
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
	defer resp.Body.Close()

	if *raw {
		respBody, err := io.ReadAll(resp.Body)
		if err != nil {
			fmt.Printf("读取响应失败: %v\n", err)
			return
		}
		fmt.Printf("HTTP Status: %d\n", resp.StatusCode)
		fmt.Printf("Response Body: %s\n", respBody)
		return
	}

	var result TikTokReportResponse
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
		m := row.Metrics
		fmt.Printf("\n账户名称: %s，账户ID: %s，日期: %s\n", m.AdvertiserName, advertiserID, row.Dimensions.StatTimeDay)
		fmt.Printf("广告系列名称: %s，广告系列ID: %s\n", m.CampaignName, row.Dimensions.CampaignId)
		fmt.Printf("花费: %s，覆盖人数: %s，展示次数: %s，频次: %s，点击次数: %s，CPC: %s\n",
			m.Spend, m.Reach, m.Impressions, m.Frequency, m.Clicks, m.Cpc)
		fmt.Printf("购买次数: %s，CPP: %s，ROAS: %s，完成注册次数: %s，注册成本: %s\n",
			m.Purchase, m.CostPerPurchase, m.TotalActivePayRoas, m.Registration, m.CostPerRegistration)
	}
}
