package telegraph

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yeqingky/Picsky/internal/storage"
)

func TestDriverSpec(t *testing.T) {
	spec, ok := storage.SpecOf(driverType)
	if !ok {
		t.Fatal("Telegraph 驱动未注册")
	}
	if spec.Label != "Telegraph" {
		t.Errorf("驱动名称 = %q", spec.Label)
	}
	if !spec.URLFromBackend {
		t.Error("Telegraph 应由后端分配直链")
	}
	if len(spec.Capabilities) != 1 || spec.Capabilities[0] != "upload" {
		t.Errorf("驱动应只声明上传能力: %v", spec.Capabilities)
	}
	if spec.Has(storage.CapDelete) || spec.Has(storage.CapList) || spec.Has(storage.CapRead) {
		t.Error("公开接口不应声明删除, 列举或读取能力")
	}
	if len(spec.ConfigFields) != 1 || spec.ConfigFields[0].Name != "endpoint" || !spec.ConfigFields[0].Required {
		t.Errorf("域名应为唯一必填配置: %+v", spec.ConfigFields)
	}
	if len(spec.SecretFields) != 0 {
		t.Error("无需登录时不应有密钥字段")
	}
}

func TestNewAdapterRequiresValidEndpoint(t *testing.T) {
	for _, endpoint := range []string{"", "img.example.com", "ftp://img.example.com", "https://"} {
		if _, err := newAdapter(storage.Options{Config: map[string]string{"endpoint": endpoint}}); err == nil {
			t.Errorf("endpoint %q 应被拒绝", endpoint)
		}
	}
}

func TestPutUploadsMultipartAndPrependsEndpoint(t *testing.T) {
	var (
		gotPath   string
		gotFile   string
		gotBody   string
		gotAuth   string
		gotMethod string
		gotUA     string
		gotOrigin string
		gotRef    string
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotMethod = r.Method
		gotAuth = r.Header.Get("Authorization")
		gotUA = r.Header.Get("User-Agent")
		gotOrigin = r.Header.Get("Origin")
		gotRef = r.Header.Get("Referer")
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("解析 multipart 失败: %v", err)
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			t.Errorf("缺少 file 字段: %v", err)
			return
		}
		defer file.Close()
		gotFile = header.Filename
		data, _ := io.ReadAll(file)
		gotBody = string(data)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"src":"/file/abc.jpg"}]`))
	}))
	defer server.Close()

	adapter := newTestAdapter(t, server.URL+"/")
	result, err := adapter.Put(context.Background(), "ab/cd/hash.jpg", strings.NewReader("image-bytes"), int64(len("image-bytes")), "image/jpeg")
	if err != nil {
		t.Fatalf("Put 失败: %v", err)
	}
	if gotMethod != http.MethodPost {
		t.Errorf("请求方法 = %q, 期望 POST", gotMethod)
	}
	if gotPath != "/upload" {
		t.Errorf("请求路径 = %q, 期望 /upload", gotPath)
	}
	if gotAuth != "" {
		t.Errorf("公开接口不应携带 Authorization: %q", gotAuth)
	}
	if !strings.HasPrefix(gotUA, "Mozilla/5.0") {
		t.Errorf("User-Agent = %q, 期望浏览器 UA", gotUA)
	}
	if gotOrigin != server.URL {
		t.Errorf("Origin = %q, 期望 %q", gotOrigin, server.URL)
	}
	if gotRef != server.URL+"/" {
		t.Errorf("Referer = %q, 期望 %q", gotRef, server.URL+"/")
	}
	if gotFile != "hash.jpg" {
		t.Errorf("上传文件名 = %q, 期望 hash.jpg", gotFile)
	}
	if gotBody != "image-bytes" {
		t.Errorf("上传内容 = %q", gotBody)
	}
	if result.URL != server.URL+"/file/abc.jpg" {
		t.Errorf("直链 = %q, 期望域名拼接返回路径", result.URL)
	}
}

func TestPutKeepsAbsoluteURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"src":"https://cdn.example.com/file/abc.jpg"}]`))
	}))
	defer server.Close()

	adapter := newTestAdapter(t, server.URL)
	result, err := adapter.Put(context.Background(), "hash.jpg", strings.NewReader("data"), 4, "image/jpeg")
	if err != nil {
		t.Fatalf("Put 失败: %v", err)
	}
	if result.URL != "https://cdn.example.com/file/abc.jpg" {
		t.Errorf("绝对直链 = %q, 期望保持原地址", result.URL)
	}
}

func TestPutReturnsHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		_, _ = w.Write([]byte(`{"error":"文件大小超过20MB限制"}`))
	}))
	defer server.Close()

	adapter := newTestAdapter(t, server.URL)
	_, err := adapter.Put(context.Background(), "hash.jpg", strings.NewReader("data"), 4, "image/jpeg")
	if err == nil || !strings.Contains(err.Error(), "文件大小超过20MB限制") {
		t.Fatalf("错误 = %v, 期望包含接口错误信息", err)
	}
}

func TestPutReportsCloudflareChallenge(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=UTF-8")
		w.Header().Set("CF-Mitigated", "challenge")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`<!DOCTYPE html><html><head><title>Just a moment...</title></head></html>`))
	}))
	defer server.Close()

	adapter := newTestAdapter(t, server.URL)
	_, err := adapter.Put(context.Background(), "hash.jpg", strings.NewReader("data"), 4, "image/jpeg")
	if err == nil || !strings.Contains(err.Error(), "Cloudflare") {
		t.Fatalf("错误 = %v, 期望明确提示 Cloudflare 拦截", err)
	}
}

func TestPutRejectsInvalidResponse(t *testing.T) {
	for name, body := range map[string]string{
		"非 JSON": "<html>error</html>",
		"空数组":    `[]`,
		"空路径":    `[{"src":""}]`,
		"无效路径":   `[{"src":"javascript:alert(1)"}]`,
		"错误对象":   `{"error":"上传失败"}`,
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(body))
			}))
			defer server.Close()
			adapter := newTestAdapter(t, server.URL)
			if _, err := adapter.Put(context.Background(), "hash.jpg", strings.NewReader("data"), 4, "image/jpeg"); err == nil {
				t.Fatal("无效响应应返回错误")
			}
		})
	}
}

func TestPutRejectsEmptyBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer server.Close()
	adapter := newTestAdapter(t, server.URL)
	if _, err := adapter.Put(context.Background(), "hash.jpg", strings.NewReader(""), 0, "image/jpeg"); err == nil {
		t.Fatal("空内容应被拒绝")
	}
}

func TestUnsupportedCapabilities(t *testing.T) {
	adapter := newTestAdapter(t, "https://img.example.com")
	if _, err := adapter.Stat(context.Background(), "hash.jpg"); err != storage.ErrNotSupported {
		t.Errorf("Stat 能力 = %v, 期望 ErrNotSupported", err)
	}
	if err := adapter.Delete(context.Background(), "hash.jpg"); err != storage.ErrNotSupported {
		t.Errorf("Delete 能力 = %v, 期望 ErrNotSupported", err)
	}
	if _, err := adapter.List(context.Background(), ""); err != storage.ErrNotSupported {
		t.Errorf("List 能力 = %v, 期望 ErrNotSupported", err)
	}
	if _, err := adapter.Read(context.Background(), "hash.jpg"); err != storage.ErrNotSupported {
		t.Errorf("Read 能力 = %v, 期望 ErrNotSupported", err)
	}
}

func TestTestUploadsProbeWithoutDelete(t *testing.T) {
	var uploads, deletes int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			uploads++
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"src":"/file/probe.png"}]`))
		case http.MethodDelete:
			deletes++
			http.Error(w, "not supported", http.StatusMethodNotAllowed)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	adapter := newTestAdapter(t, server.URL)
	if err := adapter.Test(context.Background(), "tests"); err != nil {
		t.Fatalf("连接测试失败: %v", err)
	}
	if uploads != 1 || deletes != 0 {
		t.Errorf("连接测试请求 = 上传 %d / 删除 %d, 期望 1 / 0", uploads, deletes)
	}
}

func newTestAdapter(t *testing.T, endpoint string) storage.Adapter {
	t.Helper()
	adapter, err := newAdapter(storage.Options{Config: map[string]string{"endpoint": endpoint}})
	if err != nil {
		t.Fatalf("创建适配器失败: %v", err)
	}
	return adapter
}
