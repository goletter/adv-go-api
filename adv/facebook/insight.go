package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type FacebookInsightResponse struct {
	Data   []FacebookInsight `json:"data"`
	Paging struct {
		Cursors struct {
			Before string `json:"before"`
			After  string `json:"after"`
		} `json:"cursors"`
	} `json:"paging"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type FacebookInsight struct {
	AccountID   string `json:"account_id"`
	AccountName string `json:"account_name"`
	DateStart   string `json:"date_start"`
	DateStop    string `json:"date_stop"`
	Spend       string `json:"spend"`
}

func main() {
	var accessToken = ""
	req, err := http.NewRequest(http.MethodGet, "https://graph.facebook.com/v27.0/act_2726120147885969/insights", nil)
	if err != nil {
		fmt.Printf("创建请求失败: %v\n", err)
		return
	}
	query := req.URL.Query()

	timeRange := map[string]string{
		"since": "2026-12-12",
		"until": "2026-12-28",
	}
	a, _ := json.Marshal(timeRange)

	query.Set("access_token", accessToken)
	query.Set("fields", "account_name,account_id,spend,date_start,date_stop")
	query.Set("level", "account")
	query.Set("time_range", string(a))
	query.Set("time_increment", "1")
	query.Set("limit", "100")
	req.URL.RawQuery = query.Encode()

	client := &http.Client{
		Timeout: 30 * time.Second,
	}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Printf("GET 请求失败: %v\n", err)
		return
	}
	defer resp.Body.Close()

	var result FacebookInsightResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		fmt.Printf("解析 Facebook 报表响应失败 (HTTP %d): %v\n", resp.StatusCode, err)
		return
	}
	if result.Error != nil {
		fmt.Printf("查询 Facebook 报表失败 (HTTP %d, code=%d): %s\n",
			resp.StatusCode, result.Error.Code, result.Error.Message)
		return
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		fmt.Printf("查询 Facebook 报表失败 (HTTP %d)\n", resp.StatusCode)
		return
	}
	if len(result.Data) == 0 {
		fmt.Println("未返回报表数据")
		return
	}

	fmt.Printf("本页共 %d 条记录\n", len(result.Data))
	for _, row := range result.Data {
		fmt.Printf("账户名称: %s，账户ID: %s，开始日期: %s，结束日期: %s，花费: %s\n",
			row.AccountName, row.AccountID, row.DateStart, row.DateStop, row.Spend)
	}
}
