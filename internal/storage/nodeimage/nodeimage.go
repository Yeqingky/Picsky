// Package nodeimage 实现 Nodeimage 图床驱动.
// Nodeimage 由后端分配图片 ID 与直链, 因此只支持远程分发.
package nodeimage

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
	driverType = "nodeimage"

	defaultAPIBase = "https://api.nodeimage.com"

	// maxRequestBody 是 API 反向代理接受的请求体上限: 实测为 50 MiB.
	maxRequestBody = 50 << 20
	// maxFileSize 为 multipart 报文预留 1 KiB, 避免文件本身触及请求体上限.
	maxFileSize = maxRequestBody - 1<<10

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
		Label:             "Nodeimage",
		Capabilities:      []string{"upload", "delete"},
		DistributionModes: []string{storage.DistributionRemote},
		ConfigFields:      []storage.Field{},
		SecretFields: []storage.Field{
			{Name: "token", Label: "Token", Required: true},
		},
		URLFromBackend: true,
		MaxFileSize:    maxFileSize,
		Formats:        []string{"jpeg", "png", "gif", "webp"},
	}, newAdapter)
}

type adapter struct {
	apiBase string
	token   string
	client  *http.Client
}

func newAdapter(opts storage.Options) (storage.Adapter, error) {
	token := strings.TrimSpace(opts.Secrets["token"])
	if token == "" {
		return nil, errors.New("Nodeimage Token 必填")
	}
	return newWithBase(defaultAPIBase, token), nil
}

// newWithBase 供测试替换 API 地址.
func newWithBase(apiBase, token string) *adapter {
	return &adapter{
		apiBase: strings.TrimRight(apiBase, "/"),
		token:   token,
		client: &http.Client{
			Timeout: 5 * time.Minute,
		},
	}
}

func (a *adapter) Type() string { return driverType }

// Capabilities 声明上传与删除; 后端不提供对象查询, 列举与读取.
func (a *adapter) Capabilities() storage.Capability {
	return storage.CapUpload | storage.CapDelete
}

// Put 上传图片, 返回后端分配的图片 ID 与直链.
func (a *adapter) Put(ctx context.Context, key string, body io.Reader, size int64, contentType string) (storage.PutResult, error) {
	if err := storage.ValidateObjectKey(key); err != nil {
		return storage.PutResult{}, err
	}
	if size <= 0 {
		return storage.PutResult{}, errors.New("上传内容为空")
	}
	if size > maxFileSize {
		return storage.PutResult{}, fmt.Errorf("文件超过 Nodeimage 单文件上限 %d 字节", maxFileSize)
	}
	contentType = strings.TrimSpace(contentType)
	if !strings.HasPrefix(strings.ToLower(contentType), "image/") || strings.ContainsAny(contentType, "\r\n") {
		return storage.PutResult{}, errors.New("Nodeimage 驱动只支持图片")
	}

	boundary, err := storage.RandomString(24)
	if err != nil {
		return storage.PutResult{}, fmt.Errorf("生成 multipart 边界失败: %w", err)
	}
	boundary = "----Picsky" + boundary
	filename := sanitizeFilename("image" + strings.ToLower(path.Ext(key)))
	preamble := "--" + boundary + "\r\n" +
		`Content-Disposition: form-data; name="image"; filename="` + filename + `"` + "\r\n" +
		"Content-Type: " + contentType + "\r\n\r\n"
	epilogue := "\r\n--" + boundary + "--\r\n"
	payload := io.MultiReader(
		strings.NewReader(preamble),
		io.LimitReader(body, size),
		strings.NewReader(epilogue),
	)
	bodyLen := int64(len(preamble)) + size + int64(len(epilogue))
	if bodyLen > maxRequestBody {
		return storage.PutResult{}, fmt.Errorf("Nodeimage 请求体超过 50 MiB 上限: %d 字节", bodyLen)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.apiBase+"/api/upload", payload)
	if err != nil {
		return storage.PutResult{}, err
	}
	req.ContentLength = bodyLen
	req.Header.Set("Content-Type", "multipart/form-data; boundary="+boundary)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-API-Key", a.token)

	resp, err := a.client.Do(req)
	if err != nil {
		return storage.PutResult{}, fmt.Errorf("Nodeimage 上传失败: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return storage.PutResult{}, fmt.Errorf("读取 Nodeimage 响应失败: %w", err)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return storage.PutResult{}, fmt.Errorf("Nodeimage 上传失败: HTTP %d: %s", resp.StatusCode, responseMessage(data))
	}
	var result struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
		ImageID string `json:"image_id"`
		Size    int64  `json:"size"`
		Links   struct {
			Direct string `json:"direct"`
		} `json:"links"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return storage.PutResult{}, fmt.Errorf("解析 Nodeimage 响应失败: %w", err)
	}
	if !result.Success || strings.TrimSpace(result.ImageID) == "" {
		message := strings.TrimSpace(result.Message)
		if message == "" {
			message = responseMessage(data)
		}
		return storage.PutResult{}, fmt.Errorf("Nodeimage 上传失败: %s", message)
	}
	imageID := strings.TrimSpace(result.ImageID)
	if err := storage.ValidateObjectKey(imageID); err != nil {
		return storage.PutResult{}, fmt.Errorf("Nodeimage 返回的图片 ID 无效: %w", err)
	}
	link := strings.TrimSpace(result.Links.Direct)
	if err := validateLink(link); err != nil {
		return storage.PutResult{}, fmt.Errorf("Nodeimage 返回的直链无效: %w", err)
	}
	return storage.PutResult{URL: link, ObjectKey: imageID}, nil
}

func (a *adapter) Stat(context.Context, string) (storage.ObjectInfo, error) {
	return storage.ObjectInfo{}, storage.ErrNotSupported
}

// Delete 按图片 ID 删除 Nodeimage 对象.
func (a *adapter) Delete(ctx context.Context, key string) error {
	imageID := strings.TrimSpace(key)
	if err := storage.ValidateObjectKey(imageID); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, a.apiBase+"/api/v1/delete/"+url.PathEscape(imageID), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-API-Key", a.token)
	resp, err := a.client.Do(req)
	if err != nil {
		return fmt.Errorf("Nodeimage 删除失败: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("读取 Nodeimage 删除响应失败: %w", err)
	}
	if resp.StatusCode == http.StatusNotFound {
		return storage.ErrNotFound
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("Nodeimage 删除失败: HTTP %d: %s", resp.StatusCode, responseMessage(data))
	}
	var result struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
		Error   string `json:"error"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return fmt.Errorf("解析 Nodeimage 删除响应失败: %w", err)
	}
	if !result.Success {
		message := strings.TrimSpace(result.Error)
		if message == "" {
			message = strings.TrimSpace(result.Message)
		}
		if message == "" {
			message = responseMessage(data)
		}
		return fmt.Errorf("Nodeimage 删除失败: %s", message)
	}
	return nil
}

func (a *adapter) List(context.Context, string) ([]storage.ObjectInfo, error) {
	return nil, storage.ErrNotSupported
}

func (a *adapter) Read(context.Context, string) (io.ReadCloser, error) {
	return nil, storage.ErrNotSupported
}

// Test 上传并删除一个探测图片.
func (a *adapter) Test(ctx context.Context, prefix string) error {
	suffix, err := storage.RandomString(8)
	if err != nil {
		return err
	}
	key := storage.NormalizeObjectKey(prefix, "picsky-probe-"+suffix+".png")
	result, err := a.Put(ctx, key, bytes.NewReader(probePNG), int64(len(probePNG)), "image/png")
	if err != nil {
		return err
	}
	return a.Delete(ctx, result.ObjectKey)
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

// validateLink 校验公开直链必须是带主机名的 http(s) 地址.
func validateLink(raw string) error {
	if raw == "" {
		return errors.New("直链为空")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return errors.New("直链必须以 http:// 或 https:// 开头")
	}
	if parsed.Host == "" {
		return errors.New("直链缺少主机名")
	}
	return nil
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
