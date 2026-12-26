package notifyx

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestAckHugeResponseRejected 回归（runtime#187）：成功响应不再无上限整包
// 解码——超 maxAckBody 的 JSON 必须按拉取失败返回明确错误，而不是整包进内存。
func TestAckHugeResponseRejected(t *testing.T) {
	// 远超 64 KiB 的合法 JSON（旧实现会成功解出 ack=null）。
	pad := strings.Repeat("x", maxAckBody+1024)
	body := `{"ack":null,"pad":"` + pad + `"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, body)
	}))
	defer srv.Close()

	start := time.Now()
	ack, err := HTTPAckEndpoint(srv.URL)(context.Background(), "s")
	if err == nil {
		t.Fatalf("超大 ack 响应应返回错误（上限 %d 字节），实得 ack=%+v", maxAckBody, ack)
	}
	if ack != nil {
		t.Fatalf("超限响应不得给出 ack: %+v", ack)
	}
	if !strings.Contains(err.Error(), "上限") {
		t.Fatalf("错误应明确说明超限，实得: %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("超限响应应及时失败，耗时 %v", time.Since(start))
	}
}

// TestHTTPSinkBoundedDrainOnInfinite2xx 回归（runtime#187）：2xx 响应即使
// 无穷流也只在 drainLimit 内排空即返回，不随无超时 Client 永久挂住。
func TestHTTPSinkBoundedDrainOnInfinite2xx(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		if flusher != nil {
			flusher.Flush()
		}
		chunk := []byte(strings.Repeat("x", 4096))
		for {
			if _, err := w.Write(chunk); err != nil {
				return
			}
			if flusher != nil {
				flusher.Flush()
			}
			select {
			case <-r.Context().Done():
				return
			case <-release:
				return
			default:
			}
		}
	}))
	defer srv.Close()
	defer close(release) // LIFO：先放行 handler 再关服务器

	// 注入无 Timeout 的 Client（issue 场景）：旧实现的 io.Copy 会一直读到
	// ctx 取消；这里给 3s 兜底，固定实现应远早于此返回。
	sink := NewHTTPSink(srv.URL)
	sink.Client = &http.Client{}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	start := time.Now()
	if err := sink.Notify(ctx, Payload{Event: EventTaskComplete}); err != nil {
		t.Fatalf("2xx 应视为送达: %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("2xx 排空应受 %d 字节上限约束及时返回，耗时 %v", drainLimit, elapsed)
	}
}
