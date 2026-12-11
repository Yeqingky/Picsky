package s3

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yeqingky/Picsky/internal/storage"
)

type fakeS3 struct {
	mu      sync.Mutex
	objects map[string][]byte
}

func newFakeS3() *fakeS3 {
	return &fakeS3{objects: map[string][]byte{}}
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if req.Method == http.MethodGet && req.URL.Query().Get("list-type") == "2" {
		f.list(w, req)
		return
	}
	key, ok := strings.CutPrefix(req.URL.Path, "/test-bucket/")
	if !ok {
		http.NotFound(w, req)
		return
	}
	key = strings.TrimPrefix(key, "/")
	f.mu.Lock()
	defer f.mu.Unlock()
	switch req.Method {
	case http.MethodPut:
		data, err := io.ReadAll(req.Body)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		f.objects[key] = data
		w.WriteHeader(http.StatusOK)
	case http.MethodHead:
		data, exists := f.objects[key]
		if !exists {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
		w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
		w.WriteHeader(http.StatusOK)
	case http.MethodGet:
		data, exists := f.objects[key]
		if !exists {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	case http.MethodDelete:
		delete(f.objects, key)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (f *fakeS3) list(w http.ResponseWriter, req *http.Request) {
	prefix := req.URL.Query().Get("prefix")
	f.mu.Lock()
	defer f.mu.Unlock()
	type content struct {
		Key          string `xml:"Key"`
		LastModified string `xml:"LastModified"`
		Size         int64  `xml:"Size"`
	}
	type result struct {
		XMLName     xml.Name  `xml:"ListBucketResult"`
		Name        string    `xml:"Name"`
		Prefix      string    `xml:"Prefix"`
		KeyCount    int       `xml:"KeyCount"`
		MaxKeys     int       `xml:"MaxKeys"`
		IsTruncated bool      `xml:"IsTruncated"`
		Contents    []content `xml:"Contents"`
	}
	payload := result{Name: "test-bucket", Prefix: prefix, MaxKeys: 1000}
	for key, data := range f.objects {
		if !strings.HasPrefix(key, prefix) || strings.HasSuffix(key, "/") {
			continue
		}
		payload.Contents = append(payload.Contents, content{
			Key:          key,
			LastModified: time.Now().UTC().Format(time.RFC3339),
			Size:         int64(len(data)),
		})
	}
	payload.KeyCount = len(payload.Contents)
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>`))
	_ = xml.NewEncoder(w).Encode(payload)
}

func newTestAdapter(t *testing.T, endpoint, region, bucket, pathStyle string) storage.Adapter {
	t.Helper()
	adapter, err := newAdapter(storage.Options{
		Config: map[string]string{
			"endpoint":   endpoint,
			"region":     region,
			"bucket":     bucket,
			"path_style": pathStyle,
		},
		Secrets: map[string]string{
			"access_key": "access",
			"secret_key": "secret",
		},
	})
	if err != nil {
		t.Fatalf("创建 S3 适配器失败: %v", err)
	}
	return adapter
}

func TestSpecDeclaresS3CapabilitiesAndAddressingOptions(t *testing.T) {
	spec, ok := storage.SpecOf(driverType)
	if !ok {
		t.Fatal("未注册 s3 驱动")
	}
	for _, capability := range []storage.Capability{
		storage.CapUpload,
		storage.CapDelete,
		storage.CapOverwrite,
		storage.CapStat,
		storage.CapList,
		storage.CapRead,
	} {
		if !spec.Has(capability) {
			t.Errorf("S3 缺少能力: %v", capability.Names())
		}
	}
	if spec.Has(storage.CapPresign) {
		t.Error("S3 当前不应声明 presign 能力")
	}
	for _, mode := range []string{storage.DistributionLocal, storage.DistributionRemote} {
		if !spec.SupportsDistribution(mode) {
			t.Errorf("S3 应支持分发模式: %s", mode)
		}
	}
	if len(spec.ConfigFields) != 4 || len(spec.SecretFields) != 2 {
		t.Fatalf("S3 配置字段数量不正确: config=%d secret=%d", len(spec.ConfigFields), len(spec.SecretFields))
	}
	var addressing *storage.Field
	for index := range spec.ConfigFields {
		if spec.ConfigFields[index].Name == "path_style" {
			addressing = &spec.ConfigFields[index]
			break
		}
	}
	if addressing == nil {
		t.Fatal("缺少 path_style 配置")
	}
	if addressing.Type != "select" || len(addressing.Options) != 2 {
		t.Fatalf("path_style 必须是两项下拉配置: %+v", addressing)
	}
	if addressing.Options[0].Label != "Path Style(路径)" ||
		addressing.Options[1].Label != "Virtual Hosted Style(虚拟主机)" {
		t.Errorf("寻址方式选项文案不正确: %+v", addressing.Options)
	}
}

func TestS3ObjectOperationsAndPathStyle(t *testing.T) {
	fake := newFakeS3()
	server := httptest.NewServer(fake)
	defer server.Close()
	adapter := newTestAdapter(t, server.URL, "us-east-1", "test-bucket", pathStyle)
	fileAdapter := adapter.(storage.FileURLProvider)
	fileURL, err := fileAdapter.FileURL("a/b.png")
	if err != nil {
		t.Fatalf("FileURL 失败: %v", err)
	}
	if !strings.Contains(fileURL, "/test-bucket/a/b.png") {
		t.Fatalf("Path Style FileURL = %s", fileURL)
	}

	ctx := context.Background()
	content := []byte("fake image")
	if _, err := adapter.Put(ctx, "a/b.png", bytes.NewReader(content), int64(len(content)), "image/png"); err != nil {
		t.Fatalf("Put 失败: %v", err)
	}
	if _, err := adapter.Put(ctx, "a/b.png", bytes.NewReader([]byte("replacement")), int64(len("replacement")), "image/png"); !errors.Is(err, storage.ErrObjectExists) {
		t.Errorf("同名对象上传应返回 ErrObjectExists, 实际 %v", err)
	}
	info, err := adapter.Stat(ctx, "a/b.png")
	if err != nil {
		t.Fatalf("Stat 失败: %v", err)
	}
	if info.Size != int64(len(content)) {
		t.Errorf("Stat size = %d, 期望 %d", info.Size, len(content))
	}
	reader, err := adapter.Read(ctx, "a/b.png")
	if err != nil {
		t.Fatalf("Read 失败: %v", err)
	}
	data, _ := io.ReadAll(reader)
	_ = reader.Close()
	if !bytes.Equal(data, content) {
		t.Errorf("Read = %q, 期望 %q", data, content)
	}
	objects, err := adapter.List(ctx, "a")
	if err != nil {
		t.Fatalf("List 失败: %v", err)
	}
	if len(objects) != 1 || objects[0].Key != "a/b.png" {
		t.Fatalf("List = %+v", objects)
	}
	if err := adapter.Delete(ctx, "a/b.png"); err != nil {
		t.Fatalf("Delete 失败: %v", err)
	}
	if _, err := adapter.Stat(ctx, "a/b.png"); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("删除后 Stat 错误 = %v, 期望 ErrNotFound", err)
	}
	if err := adapter.Test(ctx, ""); err != nil {
		t.Fatalf("连接测试失败: %v", err)
	}
}

func TestS3FileURLAddressingStyles(t *testing.T) {
	pathAdapter := newTestAdapter(t, "https://s3.example.com/base/", "", "photos", pathStyle)
	pathURL, err := pathAdapter.(storage.FileURLProvider).FileURL("a/b.png")
	if err != nil {
		t.Fatalf("Path Style FileURL 失败: %v", err)
	}
	if pathURL != "https://s3.example.com/base/photos/a/b.png" {
		t.Errorf("Path Style FileURL = %s", pathURL)
	}
	virtualAdapter := newTestAdapter(t, "https://s3.example.com/base/", "", "photos", virtualStyle)
	virtualURL, err := virtualAdapter.(storage.FileURLProvider).FileURL("a/b.png")
	if err != nil {
		t.Fatalf("Virtual Hosted FileURL 失败: %v", err)
	}
	if virtualURL != "https://photos.s3.example.com/base/a/b.png" {
		t.Errorf("Virtual Hosted FileURL = %s", virtualURL)
	}
	awsPath := newTestAdapter(t, "", "", "photos", pathStyle)
	awsPathURL, err := awsPath.(storage.FileURLProvider).FileURL("a.png")
	if err != nil {
		t.Fatalf("AWS Path Style FileURL 失败: %v", err)
	}
	if awsPathURL != "https://s3.us-east-1.amazonaws.com/photos/a.png" {
		t.Errorf("AWS Path Style FileURL = %s", awsPathURL)
	}
	awsVirtual := newTestAdapter(t, "", "", "photos", virtualStyle)
	awsVirtualURL, err := awsVirtual.(storage.FileURLProvider).FileURL("a.png")
	if err != nil {
		t.Fatalf("AWS Virtual Hosted FileURL 失败: %v", err)
	}
	if awsVirtualURL != "https://photos.s3.us-east-1.amazonaws.com/a.png" {
		t.Errorf("AWS Virtual Hosted FileURL = %s", awsVirtualURL)
	}
}

func TestS3ConfigValidation(t *testing.T) {
	cases := []struct {
		name    string
		config  map[string]string
		secrets map[string]string
		wantErr bool
	}{
		{
			name:    "缺少存储桶",
			config:  map[string]string{"region": "us-east-1", "path_style": pathStyle},
			secrets: map[string]string{"access_key": "a", "secret_key": "s"},
			wantErr: true,
		},
		{
			name:    "非法寻址方式",
			config:  map[string]string{"bucket": "b", "path_style": "invalid"},
			secrets: map[string]string{"access_key": "a", "secret_key": "s"},
			wantErr: true,
		},
		{
			name:    "缺少凭据",
			config:  map[string]string{"bucket": "b", "path_style": pathStyle},
			secrets: map[string]string{"access_key": "a"},
			wantErr: true,
		},
		{
			name:    "非法地址",
			config:  map[string]string{"endpoint": "ftp://example.com", "bucket": "b", "path_style": pathStyle},
			secrets: map[string]string{"access_key": "a", "secret_key": "s"},
			wantErr: true,
		},
		{
			name:    "区域可留空",
			config:  map[string]string{"bucket": "b", "path_style": pathStyle},
			secrets: map[string]string{"access_key": "a", "secret_key": "s"},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := newAdapter(storage.Options{Config: testCase.config, Secrets: testCase.secrets})
			if testCase.wantErr && err == nil {
				t.Fatal("期望配置错误")
			}
			if !testCase.wantErr && err != nil {
				t.Fatalf("不应返回错误: %v", err)
			}
		})
	}
}
