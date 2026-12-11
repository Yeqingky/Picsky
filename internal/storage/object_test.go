package storage

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

type checkTimeoutError struct{}

func (checkTimeoutError) Error() string { return "查询对象超时" }

func (checkTimeoutError) Timeout() bool { return true }

func TestCheckObjectAbsentRetriesOnlyTimeouts(t *testing.T) {
	permissionErr := errors.New("查询失败: HTTP 403")
	cases := []struct {
		name      string
		results   []error
		want      error
		wantCalls int
	}{
		{
			name:      "对象不存在",
			results:   []error{fmt.Errorf("查询失败: %w", ErrNotFound)},
			wantCalls: 1,
		},
		{
			name:      "对象已存在",
			results:   []error{nil},
			want:      ErrObjectExists,
			wantCalls: 1,
		},
		{
			name:      "超时后确认不存在",
			results:   []error{checkTimeoutError{}, fmt.Errorf("查询失败: %w", ErrNotFound)},
			wantCalls: 2,
		},
		{
			name:      "超时达到上限",
			results:   []error{checkTimeoutError{}},
			want:      checkTimeoutError{},
			wantCalls: 3,
		},
		{
			name:      "上下文超时达到上限",
			results:   []error{context.DeadlineExceeded},
			want:      context.DeadlineExceeded,
			wantCalls: 3,
		},
		{
			name:      "其他错误不重试",
			results:   []error{permissionErr},
			want:      permissionErr,
			wantCalls: 1,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			calls := 0
			stat := func(context.Context, string) (ObjectInfo, error) {
				index := calls
				if index >= len(testCase.results) {
					index = len(testCase.results) - 1
				}
				calls++
				return ObjectInfo{}, testCase.results[index]
			}
			err := CheckObjectAbsent(context.Background(), stat, "image.png")
			if testCase.want == nil {
				if err != nil {
					t.Fatalf("不应返回错误: %v", err)
				}
			} else if !errors.Is(err, testCase.want) {
				t.Fatalf("错误 = %v, 期望 %v", err, testCase.want)
			}
			if calls != testCase.wantCalls {
				t.Fatalf("Stat 调用 %d 次, 期望 %d 次", calls, testCase.wantCalls)
			}
		})
	}
}
