package notifyx

import (
	"context"
	"testing"
	"time"
)

// TestBackoffBounds backoff 边界（runtime#188）：正常正退避不变；负/零/溢出
// 输入均安全归一，结果恒为正（不产生负 sleep 紧循环）。
func TestBackoffBounds(t *testing.T) {
	// 正常缺省与自定义正退避保持不变。
	if got := backoff(500*time.Millisecond, 30*time.Second, 1); got != 500*time.Millisecond {
		t.Fatalf("缺省 attempt1 = %v, want 500ms", got)
	}
	if got := backoff(500*time.Millisecond, 30*time.Second, 2); got != time.Second {
		t.Fatalf("缺省 attempt2 = %v, want 1s", got)
	}
	if got := backoff(500*time.Millisecond, 30*time.Second, 8); got != 30*time.Second {
		t.Fatalf("缺省封顶 = %v, want 30s", got)
	}
	for attempt, want := range map[int]time.Duration{1: 5 * time.Millisecond, 2: 10 * time.Millisecond, 3: 15 * time.Millisecond, 4: 15 * time.Millisecond} {
		if got := backoff(5*time.Millisecond, 15*time.Millisecond, attempt); got != want {
			t.Fatalf("自定义 attempt%d = %v, want %v", attempt, got, want)
		}
	}

	bad := []struct{ base, max time.Duration }{
		{-1, -1},
		{0, 0},
		{-time.Second, -time.Second},
		{0, -1},
		{-1, 0},
		{5 * time.Millisecond, 0},       // max 零值归一为缺省 30s
		{0, 15 * time.Millisecond},      // base 零值归一为缺省 500ms，max 钳到 base
		{10 * time.Second, time.Second}, // max < base 钳到 base
	}
	for _, tc := range bad {
		for _, attempt := range []int{-1, 0, 1, 2, 3} {
			if got := backoff(tc.base, tc.max, attempt); got <= 0 {
				t.Fatalf("backoff(%v, %v, %d) = %v，不得为非正（负 sleep 紧循环）", tc.base, tc.max, attempt, got)
			}
		}
	}

	// 溢出保护：超大 base 翻倍不得回绕成负值/零值。
	overflowBase := time.Duration(1) << 62
	maxDelay := time.Duration(1<<63 - 1)
	if got := backoff(overflowBase, maxDelay, 3); got <= 0 || got > maxDelay {
		t.Fatalf("溢出边界 backoff = %v, want (0, %v]", got, maxDelay)
	}
}

// TestWithNotifyRetryNormalizesInvalid 校验构造期安全归一（runtime#188）。
func TestWithNotifyRetryNormalizesInvalid(t *testing.T) {
	noop := SinkFunc(func(context.Context, Payload) error { return nil })
	def := NewNotifier(noop)
	if def.maxAttempts != 3 || def.baseDelay != 500*time.Millisecond || def.maxDelay != 30*time.Second {
		t.Fatalf("缺省重试参数漂移: attempts=%d base=%v max=%v", def.maxAttempts, def.baseDelay, def.maxDelay)
	}

	cases := []struct {
		name                string
		maxAttempts         int
		baseDelay, maxDelay time.Duration
		wantAttempts        int
		wantBase, wantMax   time.Duration
	}{
		{"负退避", 3, -1, -1, 3, 500 * time.Millisecond, 30 * time.Second},
		{"零退避", 0, 0, 0, 1, 500 * time.Millisecond, 30 * time.Second},
		{"max 零值", 3, time.Second, 0, 3, time.Second, 30 * time.Second},
		{"max 小于 base", 3, 5 * time.Second, time.Second, 3, 5 * time.Second, 5 * time.Second},
		{"正常自定义", 4, 5 * time.Millisecond, 15 * time.Millisecond, 4, 5 * time.Millisecond, 15 * time.Millisecond},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			n := NewNotifier(noop, WithNotifyRetry(tc.maxAttempts, tc.baseDelay, tc.maxDelay))
			if n.maxAttempts != tc.wantAttempts || n.baseDelay != tc.wantBase || n.maxDelay != tc.wantMax {
				t.Fatalf("WithNotifyRetry(%d,%v,%v) = attempts:%d base:%v max:%v, want %d/%v/%v",
					tc.maxAttempts, tc.baseDelay, tc.maxDelay, n.maxAttempts, n.baseDelay, n.maxDelay,
					tc.wantAttempts, tc.wantBase, tc.wantMax)
			}
		})
	}
}
