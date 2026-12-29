package main

import (
	"fmt"
	"io"
	"net/http"
	"time"
)

func main() {
	const accessToken = ""
	req, err := http.NewRequest(http.MethodGet, "https://business-api.tiktok.com/open_api/v1.3/bc/asset/get/", nil)
	if err != nil {
		fmt.Printf("创建请求失败: %v\n", err)
		return
	}
	query := req.URL.Query()

	query.Set("bc_id", "7711618314941923334")
	query.Set("asset_type", "ADVERTISER")
	query.Set("page", "1")
	query.Set("page_size", "10")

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

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		fmt.Printf("读取响应失败: %v\n", err)
		return
	}

	// 打印 HTTP 状态码和原始响应
	fmt.Printf("HTTP Status: %d\n", resp.StatusCode)
	fmt.Printf("Response Body: %s\n", respBody)
}
