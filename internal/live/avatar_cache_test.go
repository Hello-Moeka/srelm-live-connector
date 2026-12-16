package live

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestAvatarResolverObserveResolveAndCache(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if got := r.URL.Query().Get("mid"); got != "20001" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":{"card":{"face":"http://i1.hdslb.com/bfs/face/20001.jpg"}}}`))
	}))
	defer srv.Close()

	now := time.Unix(1700000000, 0)
	resolver := NewAvatarResolver(AvatarResolverOptions{
		HTTPClient: srv.Client(),
		Endpoint:   srv.URL,
		Now:        func() time.Time { return now },
		SuccessTTL: time.Hour,
		FailTTL:    30 * time.Second,
	})

	// 1. Observe 后直接命中内存缓存，不发起网络请求
	if got := resolver.Observe(10001, "http://i0.hdslb.com/bfs/face/10001.jpg"); got != "https://i0.hdslb.com/bfs/face/10001.jpg" {
		t.Fatalf("Observe() = %q", got)
	}
	if got := resolver.Resolve(context.Background(), 10001); got != "https://i0.hdslb.com/bfs/face/10001.jpg" {
		t.Fatalf("Resolve(10001) = %q", got)
	}
	if hits.Load() != 0 {
		t.Fatalf("expected 0 HTTP hits after Observe, got %d", hits.Load())
	}

	// 2. 未观察过的 UID 会请求接口并缓存结果（升级为 https）
	if got := resolver.Resolve(context.Background(), 20001); got != "https://i1.hdslb.com/bfs/face/20001.jpg" {
		t.Fatalf("Resolve(20001) = %q", got)
	}
	if got := resolver.Resolve(context.Background(), 20001); got != "https://i1.hdslb.com/bfs/face/20001.jpg" {
		t.Fatalf("cached Resolve(20001) = %q", got)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 HTTP hit with caching, got %d", hits.Load())
	}

	// 3. 失败请求有负向缓存保护
	if got := resolver.Resolve(context.Background(), 99999); got != "" {
		t.Fatalf("Resolve(99999) = %q, want empty", got)
	}
	if got := resolver.Resolve(context.Background(), 99999); got != "" {
		t.Fatalf("Resolve(99999) second call = %q, want empty", got)
	}
	if hits.Load() != 2 {
		t.Fatalf("expected 2 total HTTP hits with negative cache, got %d", hits.Load())
	}

	// 4. 首个调用方立即取消 ctx，不应污染并发请求或写入负向缓存
	var slowHits atomic.Int32
	slowSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slowHits.Add(1)
		time.Sleep(40 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":{"card":{"face":"https://i2.hdslb.com/bfs/face/30001.jpg"}}}`))
	}))
	defer slowSrv.Close()

	slowResolver := NewAvatarResolver(AvatarResolverOptions{
		HTTPClient: slowSrv.Client(),
		Endpoint:   slowSrv.URL,
		SuccessTTL: time.Hour,
		FailTTL:    time.Minute,
	})
	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := slowResolver.Resolve(cancelledCtx, 30001); got != "" {
		t.Fatalf("cancelled ctx returned %q, want empty", got)
	}
	if got := slowResolver.Resolve(context.Background(), 30001); got != "https://i2.hdslb.com/bfs/face/30001.jpg" {
		t.Fatalf("subsequent Resolve after cancelled caller = %q", got)
	}
}
