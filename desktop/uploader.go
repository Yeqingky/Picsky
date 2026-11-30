package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"time"
)

type DriverInfo struct {
	Type  string `json:"type"`
	Label string `json:"label"`
}

func apiBase(baseURL string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if strings.HasSuffix(base, "/api/v1") {
		return base
	}
	return base + "/api/v1"
}

func endpoint(baseURL, path string) string {
	return apiBase(baseURL) + path
}

func uploadPNG(profile Profile, png []byte, filename string) (string, error) {
	if profile.BaseURL == "" {
		return "", fmt.Errorf("未配置服务地址")
	}
	if profile.APIKey == "" {
		return "", fmt.Errorf("未配置 API Key")
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	header := make(map[string][]string)
	header["Content-Disposition"] = []string{fmt.Sprintf(`form-data; name="file"; filename="%s"`, filename)}
	header["Content-Type"] = []string{"image/png"}
	part, err := writer.CreatePart(textproto.MIMEHeader(header))
	if err != nil {
		return "", fmt.Errorf("构造上传请求失败: %w", err)
	}
	if _, err := part.Write(png); err != nil {
		return "", fmt.Errorf("构造上传请求失败: %w", err)
	}
	if profile.PolicyID != nil {
		if err := writer.WriteField("policy_id", fmt.Sprintf("%d", *profile.PolicyID)); err != nil {
			return "", fmt.Errorf("构造上传请求失败: %w", err)
		}
	}
	if err := writer.Close(); err != nil {
		return "", fmt.Errorf("构造上传请求失败: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, endpoint(profile.BaseURL, "/upload"), &body)
	if err != nil {
		return "", fmt.Errorf("构造上传请求失败: %w", err)
	}
	req.Header.Set("X-API-Key", profile.APIKey)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp, err := httpClient().Do(req)
	if err != nil {
		return "", fmt.Errorf("上传请求失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", responseError(resp)
	}
	var payload struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&payload); err != nil {
		return "", fmt.Errorf("解析上传响应失败: %w", err)
	}
	if payload.URL == "" {
		return "", fmt.Errorf("上传响应缺少 url")
	}
	return payload.URL, nil
}

func fetchDrivers(profile Profile) ([]DriverInfo, error) {
	if profile.BaseURL == "" {
		return nil, fmt.Errorf("未配置服务地址")
	}
	if profile.APIKey == "" {
		return nil, fmt.Errorf("未配置 API Key")
	}
	req, err := http.NewRequest(http.MethodGet, endpoint(profile.BaseURL, "/drivers"), nil)
	if err != nil {
		return nil, fmt.Errorf("请求驱动列表失败: %w", err)
	}
	req.Header.Set("X-API-Key", profile.APIKey)
	resp, err := httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求驱动列表失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, responseError(resp)
	}
	var payload struct {
		Drivers []DriverInfo `json:"drivers"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&payload); err != nil {
		return nil, fmt.Errorf("解析驱动列表失败: %w", err)
	}
	return payload.Drivers, nil
}

func responseError(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var payload struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(body, &payload)
	message := strings.TrimSpace(payload.Message)
	if message == "" {
		message = strings.TrimSpace(string(body))
		if len(message) > 200 {
			message = message[:200]
		}
	}
	if message == "" {
		return fmt.Errorf("HTTP %s", resp.Status)
	}
	return fmt.Errorf("HTTP %s: %s", resp.Status, message)
}

func httpClient() *http.Client {
	return &http.Client{Timeout: 45 * time.Second}
}
