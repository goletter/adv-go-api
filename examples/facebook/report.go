package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"text/tabwriter"
	"time"
)

type FacebookReportResponse struct {
	Data   []FacebookReport `json:"data"`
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

type FacebookReport struct {
	AccountID         string                 `json:"account_id"`
	AccountName       string                 `json:"account_name"`
	CampaignID        string                 `json:"campaign_id"`
	CampaignName      string                 `json:"campaign_name"`
	DateStart         string                 `json:"date_start"`
	DateStop          string                 `json:"date_stop"`
	Reach             string                 `json:"reach"`
	Impressions       string                 `json:"impressions"`
	Frequency         string                 `json:"frequency"`
	Spend             string                 `json:"spend"`
	Clicks            string                 `json:"clicks"`
	CPC               string                 `json:"cpc"`
	Actions           []FacebookReportAction `json:"actions"`
	ActionValues      []FacebookReportAction `json:"action_values"`
	CostPerActionType []FacebookReportAction `json:"cost_per_action_type"`
}

type FacebookReportAction struct {
	ActionType string `json:"action_type"`
	Value      string `json:"value"`
}

func printReportActions(row FacebookReport) {
	// 三个列表的顺序和长度可能不同，按 action_type 对齐并保留首次出现的顺序。
	var actionTypes []string
	metrics := make(map[string][3]string)
	for column, actions := range [][]FacebookReportAction{row.Actions, row.ActionValues, row.CostPerActionType} {
		for _, action := range actions {
			values, exists := metrics[action.ActionType]
			if !exists {
				actionTypes = append(actionTypes, action.ActionType)
				values = [3]string{"-", "-", "-"}
			}
			values[column] = action.Value
			metrics[action.ActionType] = values
		}
	}
	if len(actionTypes) == 0 {
		return
	}

	table := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "action_type\tactions\taction_values\tcost_per_action_type")
	for _, name := range actionTypes {
		values := metrics[name]
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\n", name, values[0], values[1], values[2])
	}
	table.Flush()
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
		"since": "2026-12-28",
		"until": "2026-12-28",
	}
	a, _ := json.Marshal(timeRange)

	query.Set("access_token", accessToken)
	query.Set("fields", "account_name,account_id,campaign_id,campaign_name,date_start,date_stop,reach,impressions,frequency,spend,clicks,cpc,actions,action_values,cost_per_action_type")
	query.Set("level", "campaign")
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

	var result FacebookReportResponse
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
		fmt.Printf("\n账户名称: %s，账户ID: %s\n", row.AccountName, row.AccountID)
		fmt.Printf("广告系列名称: %s，广告系列ID: %s\n", row.CampaignName, row.CampaignID)
		fmt.Printf("开始日期: %s，结束日期: %s\n", row.DateStart, row.DateStop)
		fmt.Printf("覆盖人数: %s，展示次数: %s，频次: %s，花费: %s，点击次数: %s，单次点击费用: %s\n",
			row.Reach, row.Impressions, row.Frequency, row.Spend, row.Clicks, row.CPC)
		printReportActions(row)
	}
}
