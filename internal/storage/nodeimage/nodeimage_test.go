package nodeimage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/yeqingky/Picsky/internal/storage"
)

func TestSpec(t *testing.T) {
	spec, ok := storage.SpecOf(driverType)
	if !ok {
		t.Fatal("驱动未注册")
	}
	if spec.Label != "Nodeimage" {
		t.Errorf("驱动名称 = %q", spec.Label)
	}
	if !spec.URLFromBackend {
		t.Error("Nodeimage 应由后端分配直链")
	}
	if spec.MaxFileSize != maxFileSize {
		t.Errorf("单文件上限 = %d, 期望 %d", spec.MaxFileSize, maxFileSize)
	}
	if len(spec.Formats) != 4 ||
		!containsFormat(spec.Formats, "jpeg") ||
		!containsFormat(spec.Formats, "png") ||
		!containsFormat(spec.Formats, "gif") ||
		!containsFormat(spec.Formats, "webp") {
		t.Errorf("格式声明不符: %v", spec.Formats)
	}
	if len(spec.ConfigFields) != 0 {
		t.Errorf("Nodeimage 不应有非敏感配置字段: %+v", spec.ConfigFields)
	}
	if len(spec.SecretFields) != 1 || spec.SecretFields[0].Name != "token" || !spec.SecretFields[0].Required {
		t.Errorf("Token 字段不符: %+v", spec.SecretFields)
	}
	if !spec.Has(storage.CapUpload) || !spec.Has(storage.CapDelete) || spec.Has(storage.CapStat) {
		t.Errorf("能力声明不符: %v", spec.Capabilities)
	}
	if spec.SupportsDistribution(storage.DistributionLocal) || !spec.SupportsDistribution(storage.DistributionRemote) {
		t.Errorf("分发模式不符: %v", spec.DistributionModes)
	}
}

func containsFormat(formats []string, target string) bool {
	for _, format := range formats {
		if format == target {
			return true
		}
	}
	return false
}

func TestNewAdapterRequiresToken(t *testing.T) {
	_, err := newAdapter(storage.Options{Secrets: map[string]string{"token": "  "}})
	if err == nil || !strings.Contains(err.Error(), "Token") {
		t.Fatalf("缺少 Token 应报错, 实际 %v", err)
	}
}

type fakeServer struct {
	mu          sync.Mutex
	uploads     int
	deletes     int
	lastToken   string
	lastField   string
	lastContent []byte
	lastDelete  string
}

func newFakeServer(t *testing.T) (*httptest.Server, *fakeServer) {
	t.Helper()
	state := &fakeServer{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		state.mu.Lock()
		state.lastToken = r.Header.Get("X-API-Key")
		state.mu.Unlock()
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/upload":
			state.mu.Lock()
			state.uploads++
			state.mu.Unlock()
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				http.Error(w, "bad multipart", http.StatusBadRequest)
				return
			}
			file, header, err := r.FormFile("image")
			if err != nil {
				http.Error(w, "missing image", http.StatusBadRequest)
				return
			}
			data, _ := io.ReadAll(file)
			_ = file.Close()
			state.mu.Lock()
			state.lastField = header.Filename
			state.lastContent = data
			state.mu.Unlock()
			writeJSON(w, map[string]any{
				"success":  true,
				"message":  "Image uploaded successfully",
				"image_id": "test-image-id",
				"filename": "test-image-id.png",
				"size":     len(data),
				"links": map[string]any{
					"direct": "https://cdn.nodeimage.com/i/test-image-id.png",
				},
			})
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/api/v1/delete/"):
			imageID := strings.TrimPrefix(r.URL.Path, "/api/v1/delete/")
			state.mu.Lock()
			state.deletes++
			state.lastDelete = imageID
			state.mu.Unlock()
			if imageID == "missing-id" {
				w.WriteHeader(http.StatusNotFound)
				writeJSON(w, map[string]any{"error": "图片不存在或已被删除", "code": "IMAGE_NOT_FOUND"})
				return
			}
			writeJSON(w, map[string]any{"success": true, "message": "删除成功"})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server, state
}

func writeJSON(w http.ResponseWriter, payload any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(payload)
}

func TestPutUploadsMultipartAndUsesBackendURL(t *testing.T) {
	server, state := newFakeServer(t)
	adapter := newWithBase(server.URL, "test-token")
	content := []byte("image-bytes")
	result, err := adapter.Put(context.Background(), "picsky/foo.png", bytes.NewReader(content), int64(len(content)), "image/png")
	if err != nil {
		t.Fatalf("Put 失败: %v", err)
	}
	if result.URL != "https://cdn.nodeimage.com/i/test-image-id.png" || result.ObjectKey != "test-image-id" {
		t.Errorf("PutResult = %+v", result)
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.lastToken != "test-token" {
		t.Errorf("X-API-Key = %q", state.lastToken)
	}
	if state.lastField != "image.png" {
		t.Errorf("上传字段文件名 = %q", state.lastField)
	}
	if !bytes.Equal(state.lastContent, content) {
		t.Errorf("上传内容不符: %q", state.lastContent)
	}
}

func TestPutRejectsOversizeAndTracksOverhead(t *testing.T) {
	adapter := newWithBase("https://api.nodeimage.com", "test-token")
	_, err := adapter.Put(context.Background(), "picsky/foo.png", strings.NewReader("x"), maxFileSize+1, "image/png")
	if err == nil || !strings.Contains(err.Error(), "单文件上限") {
		t.Fatalf("超限应报错, 实际 %v", err)
	}
}

func TestPutParsesSuccessFalseAndHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/upload" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]any{"success": false, "message": "unsupported image"})
	}))
	defer server.Close()
	adapter := newWithBase(server.URL, "test-token")
	_, err := adapter.Put(context.Background(), "picsky/foo.png", strings.NewReader("x"), 1, "image/png")
	if err == nil || !strings.Contains(err.Error(), "unsupported image") {
		t.Fatalf("上传错误不符: %v", err)
	}
}

func TestDeleteAndMissing(t *testing.T) {
	server, _ := newFakeServer(t)
	adapter := newWithBase(server.URL, "test-token")
	if err := adapter.Delete(context.Background(), "test-image-id"); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if err := adapter.Delete(context.Background(), "missing-id"); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("缺失图片删除错误 = %v, 期望 ErrNotFound", err)
	}
}

func TestTestUploadsAndDeletesProbe(t *testing.T) {
	server, _ := newFakeServer(t)
	adapter := newWithBase(server.URL, "test-token")
	if err := adapter.Test(context.Background(), "probe"); err != nil {
		t.Fatalf("连接测试失败: %v", err)
	}
}

func TestAdapterUnsupportedOperations(t *testing.T) {
	adapter := newWithBase("https://api.nodeimage.com", "test-token")
	if _, err := adapter.Stat(context.Background(), "x"); !errors.Is(err, storage.ErrNotSupported) {
		t.Errorf("Stat 错误 = %v", err)
	}
	if _, err := adapter.List(context.Background(), "x"); !errors.Is(err, storage.ErrNotSupported) {
		t.Errorf("List 错误 = %v", err)
	}
	if _, err := adapter.Read(context.Background(), "x"); !errors.Is(err, storage.ErrNotSupported) {
		t.Errorf("Read 错误 = %v", err)
	}
	if fmt.Sprint(adapter.Type()) != driverType {
		t.Errorf("驱动类型 = %s", adapter.Type())
	}
}
