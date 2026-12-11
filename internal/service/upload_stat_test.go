package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"

	"github.com/yeqingky/Picsky/internal/storage"
)

type statProbeAdapter struct {
	calls int
	stat  func(attempt int) error
}

func (a *statProbeAdapter) Type() string { return "stat-probe" }

func (a *statProbeAdapter) Capabilities() storage.Capability { return storage.CapStat }

func (a *statProbeAdapter) Put(context.Context, string, io.Reader, int64, string) (storage.PutResult, error) {
	return storage.PutResult{}, nil
}

func (a *statProbeAdapter) Stat(context.Context, string) (storage.ObjectInfo, error) {
	a.calls++
	return storage.ObjectInfo{}, a.stat(a.calls)
}

func (a *statProbeAdapter) Delete(context.Context, string) error { return nil }

func (a *statProbeAdapter) List(context.Context, string) ([]storage.ObjectInfo, error) {
	return nil, nil
}

func (a *statProbeAdapter) Read(context.Context, string) (io.ReadCloser, error) {
	return nil, storage.ErrNotSupported
}

func (a *statProbeAdapter) Test(context.Context, string) error { return nil }

type statTimeoutError struct{}

func (statTimeoutError) Error() string { return "查询对象超时" }

func (statTimeoutError) Timeout() bool { return true }

func TestStatObjectRetriesOnlyTimeouts(t *testing.T) {
	cases := []struct {
		name       string
		results    []error
		wantExists bool
		wantErr    bool
		wantCalls  int
	}{
		{
			name:       "超时后成功",
			results:    []error{statTimeoutError{}, nil},
			wantExists: true,
			wantCalls:  2,
		},
		{
			name:      "超时达到上限",
			results:   []error{statTimeoutError{}},
			wantErr:   true,
			wantCalls: statMaxAttempts,
		},
		{
			name:      "上下文超时达到上限",
			results:   []error{context.DeadlineExceeded},
			wantErr:   true,
			wantCalls: statMaxAttempts,
		},
		{
			name:      "其他状态不重试",
			results:   []error{errors.New("查询对象失败: HTTP 403")},
			wantErr:   true,
			wantCalls: 1,
		},
		{
			name:       "对象不存在",
			results:    []error{fmt.Errorf("查询对象失败: %w", storage.ErrNotFound)},
			wantExists: false,
			wantCalls:  1,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			adapter := &statProbeAdapter{
				stat: func(attempt int) error {
					index := attempt - 1
					if index >= len(testCase.results) {
						index = len(testCase.results) - 1
					}
					return testCase.results[index]
				},
			}
			upload := &Upload{log: slog.New(slog.NewTextHandler(io.Discard, nil))}
			exists, err := upload.statObject(context.Background(), adapter, "a.png")
			if exists != testCase.wantExists {
				t.Fatalf("exists = %v, 期望 %v", exists, testCase.wantExists)
			}
			if testCase.wantErr && err == nil {
				t.Fatal("期望返回错误")
			}
			if !testCase.wantErr && err != nil {
				t.Fatalf("不应返回错误: %v", err)
			}
			if adapter.calls != testCase.wantCalls {
				t.Fatalf("Stat 调用 %d 次, 期望 %d 次", adapter.calls, testCase.wantCalls)
			}
		})
	}
}
