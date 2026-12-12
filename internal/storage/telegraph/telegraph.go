// Package telegraph 实现 Telegraph 图床的公开上传驱动.
// 站点仅需配置域名, 上传接口无需鉴权; 后端返回相对路径, 由驱动拼接为绝对直链.
package telegraph

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/yeqingky/Picsky/internal/storage"
)

const (
	driverType = "telegraph"

	// maxResponseBytes 限制响应体读取, 防止异常后端拖垮进程.
	maxResponseBytes = 1 << 20
)

// probePNG 是连接测试使用的 1x1 PNG.
var probePNG = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d,
	0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89, 0x00, 0x00, 0x00,
	0x0d, 0x49, 0x44, 0x41, 0x54, 0x78, 0xda, 0x63, 0xfc, 0xcf, 0xc0, 0x50,
	0x0f, 0x00, 0x04, 0x85, 0x01, 0x80, 0x84, 0xa9, 0x8c, 0x21, 0x00, 0x00,
	0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
}

func init() {
	storage.Register(storage.Spec{
		Type:              driverType,
		Label:             "Telegraph",
		Capabilities:      []string{"upload"},
		DistributionModes: []string{storage.DistributionRemote},
		ConfigFields: []storage.Field{
			{Name: "endpoint", Label: "域名", Required: true, Placeholder: "https://img.example.com"},
		},
		SecretFields:   []storage.Field{},
		URLFromBackend: true,
	}, newAdapter)
}

type adapter struct {
	endpoint *url.URL
	client   *http.Client
}

func newAdapter(opts storage.Options) (storage.Adapter, error) {
	raw := strings.TrimSpace(opts.Config["endpoint"])
	if raw == "" {
		return nil, errors.New("Telegraph 域名 (endpoint) 必填")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("Telegraph 域名非法: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, errors.New("Telegraph 域名必须以 http:// 或 https:// 开头")
	}
	if parsed.Host == "" {
		return nil, errors.New("Telegraph 域名缺少主机名")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	parsed.RawPath = ""
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return &adapter{
		endpoint: parsed,
		client: &http.Client{
			Timeout: 5 * time.Minute,
		},
	}, nil
}

func (a *adapter) Type() string { return driverType }

// Capabilities 只声明上传能力: 公开接口不提供删除, 查询, 列举与读取.
func (a *adapter) Capabilities() storage.Capability { return storage.CapUpload }

// Put 以 multipart 上传文件, 返回域名拼接后的后端路径.
func (a *adapter) Put(ctx context.Context, key string, body io.Reader, size int64, contentType string) (storage.PutResult, error) {
	if err := storage.ValidateObjectKey(key); err != nil {
		return storage.PutResult{}, err
	}
	if size <= 0 {
		return storage.PutResult{}, errors.New("上传内容为空")
	}
	contentType = strings.TrimSpace(contentType)
	if contentType == "" || strings.ContainsAny(contentType, "\r\n") {
		contentType = "application/octet-stream"
	}

	boundary, err := storage.RandomString(24)
	if err != nil {
		return storage.PutResult{}, fmt.Errorf("生成 multipart 边界失败: %w", err)
	}
	boundary = "----Picsky" + boundary
	filename := sanitizeFilename(path.Base(key))
	preamble := "--" + boundary + "\r\n" +
		`Content-Disposition: form-data; name="file"; filename="` + filename + `"` + "\r\n" +
		"Content-Type: " + contentType + "\r\n\r\n"
	epilogue := "\r\n--" + boundary + "--\r\n"
	payload := io.MultiReader(
		strings.NewReader(preamble),
		io.LimitReader(body, size),
		strings.NewReader(epilogue),
	)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.uploadURL(), payload)
	if err != nil {
		return storage.PutResult{}, err
	}
	req.ContentLength = int64(len(preamble)) + size + int64(len(epilogue))
	req.Header.Set("Content-Type", "multipart/form-data; boundary="+boundary)
	req.Header.Set("Accept", "application/json")

	resp, err := a.client.Do(req)
	if err != nil {
		return storage.PutResult{}, fmt.Errorf("Telegraph 上传失败: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return storage.PutResult{}, fmt.Errorf("读取 Telegraph 响应失败: %w", err)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return storage.PutResult{}, fmt.Errorf("Telegraph 上传失败: HTTP %d: %s", resp.StatusCode, responseMessage(data))
	}

	var result []struct {
		Src string `json:"src"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return storage.PutResult{}, fmt.Errorf("解析 Telegraph 响应失败: %w", err)
	}
	if len(result) == 0 || strings.TrimSpace(result[0].Src) == "" {
		return storage.PutResult{}, fmt.Errorf("Telegraph 未返回文件路径: %s", responseMessage(data))
	}
	resolved, err := a.resolveURL(strings.TrimSpace(result[0].Src))
	if err != nil {
		return storage.PutResult{}, fmt.Errorf("Telegraph 返回的文件路径无效: %w", err)
	}
	return storage.PutResult{URL: resolved}, nil
}

func (a *adapter) Stat(context.Context, string) (storage.ObjectInfo, error) {
	return storage.ObjectInfo{}, storage.ErrNotSupported
}

func (a *adapter) Delete(context.Context, string) error {
	return storage.ErrNotSupported
}

func (a *adapter) List(context.Context, string) ([]storage.ObjectInfo, error) {
	return nil, storage.ErrNotSupported
}

func (a *adapter) Read(context.Context, string) (io.ReadCloser, error) {
	return nil, storage.ErrNotSupported
}

// Test 上传一张探测图片; 公开接口不支持删除, 探测对象会保留.
func (a *adapter) Test(ctx context.Context, prefix string) error {
	suffix, err := storage.RandomString(8)
	if err != nil {
		return err
	}
	key := storage.NormalizeObjectKey(prefix, "picsky-probe-"+suffix+".png")
	_, err = a.Put(ctx, key, bytes.NewReader(probePNG), int64(len(probePNG)), "image/png")
	return err
}

// uploadURL 返回域名下的 /upload 接口.
func (a *adapter) uploadURL() string {
	target := *a.endpoint
	target.Path = strings.TrimRight(target.Path, "/") + "/upload"
	target.RawPath = ""
	target.RawQuery = ""
	target.Fragment = ""
	return target.String()
}

// resolveURL 把后端返回的相对路径补全为绝对直链.
func (a *adapter) resolveURL(raw string) (string, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if !parsed.IsAbs() {
		parsed = a.endpoint.ResolveReference(parsed)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", errors.New("路径必须以 http:// 或 https:// 开头")
	}
	if parsed.Host == "" {
		return "", errors.New("路径缺少主机名")
	}
	return parsed.String(), nil
}

// responseMessage 提取接口错误文本; 非 JSON 响应截断后返回.
func responseMessage(data []byte) string {
	var payload struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(data, &payload) == nil {
		if value := strings.TrimSpace(payload.Error); value != "" {
			return value
		}
		if value := strings.TrimSpace(payload.Message); value != "" {
			return value
		}
	}
	return snippet(data)
}

// sanitizeFilename 去掉会破坏 multipart 头的字符.
func sanitizeFilename(name string) string {
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == "/" {
		return "image"
	}
	replacer := strings.NewReplacer("\\", "_", "\"", "_", "\r", "_", "\n", "_")
	return replacer.Replace(name)
}

// snippet 截断响应体, 用于错误信息.
func snippet(data []byte) string {
	value := strings.Join(strings.Fields(string(data)), " ")
	if runes := []rune(value); len(runes) > 200 {
		value = string(runes[:200])
	}
	if value == "" {
		value = "响应为空"
	}
	return value
}
