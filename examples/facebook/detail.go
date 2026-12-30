package main

import (
	"fmt"
	"io"
	"net/http"
	"time"
)

func main() {
	var accessToken = ""
	req, err := http.NewRequest(http.MethodGet, "https://graph.facebook.com/v27.0/act_1626203479271937", nil)
	if err != nil {
		fmt.Printf("创建请求失败: %v\n", err)
		return
	}
	query := req.URL.Query()
	query.Set("access_token", accessToken)
	query.Set("fields", "id,name,spend_cap,amount_spent,balance,currency,account_status,timezone_offset_hours_utc")
	req.URL.RawQuery = query.Encode()
	// req.Header.Set("Authorization", "Bearer "+accessToken)

	client := &http.Client{
		Timeout: 30 * time.Second,
	}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Printf("GET 请求失败: %v\n", err)
		return
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		fmt.Printf("读取响应失败: %v\n", err)
		return
	}

	// 打印 HTTP 状态码和原始响应
	fmt.Printf("HTTP Status: %d\n", resp.StatusCode)
	fmt.Printf("Response Body: %s\n", respBody)
}
