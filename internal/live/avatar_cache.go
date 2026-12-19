package live

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultAvatarEndpoint   = "https://api.bilibili.com/x/web-interface/card"
	defaultAvatarTimeout    = 800 * time.Millisecond
	defaultAvatarMaxEntries = 2048
	defaultAvatarSuccessTTL = 6 * time.Hour
	defaultAvatarFailTTL    = 60 * time.Second
)

type AvatarResolverOptions struct {
	HTTPClient *http.Client
	Endpoint   string
	Now        func() time.Time
	MaxEntries int
	SuccessTTL time.Duration
	FailTTL    time.Duration
}

type avatarCacheEntry struct {
	url       string
	expiresAt time.Time
}

type inflightLookup struct {
	done chan struct{}
	url  string
}

// AvatarResolver 维护 UID -> 头像 URL 的有界内存缓存，并在事件未直接携带头像时
// 通过无凭据公开名片接口按需补全，避免任何网络抖动阻塞弹幕/礼物事件主链路。
type AvatarResolver struct {
	client     *http.Client
	endpoint   string
	now        func() time.Time
	maxEntries int
	successTTL time.Duration
	failTTL    time.Duration

	mu       sync.Mutex
	entries  map[int64]avatarCacheEntry
	inflight map[int64]*inflightLookup
}

func NewAvatarResolver(options AvatarResolverOptions) *AvatarResolver {
	var client *http.Client
	if options.HTTPClient == nil {
		client = &http.Client{Timeout: defaultAvatarTimeout}
	} else {
		clientCopy := *options.HTTPClient
		clientCopy.Jar = nil
		client = &clientCopy
	}
	endpoint := strings.TrimSpace(options.Endpoint)
	if endpoint == "" {
		endpoint = defaultAvatarEndpoint
	}
	now := options.Now
	if now == nil {
		now = time.Now
	}
	maxEntries := options.MaxEntries
	if maxEntries <= 0 {
		maxEntries = defaultAvatarMaxEntries
	}
	successTTL := options.SuccessTTL
	if successTTL <= 0 {
		successTTL = defaultAvatarSuccessTTL
	}
	failTTL := options.FailTTL
	if failTTL <= 0 {
		failTTL = defaultAvatarFailTTL
	}
	return &AvatarResolver{
		client:     client,
		endpoint:   endpoint,
		now:        now,
		maxEntries: maxEntries,
		successTTL: successTTL,
		failTTL:    failTTL,
		entries:    make(map[int64]avatarCacheEntry),
		inflight:   make(map[int64]*inflightLookup),
	}
}

func (r *AvatarResolver) Observe(uid int64, rawFace string) string {
	if r == nil || uid <= 0 {
		return ""
	}
	face := normalizeAvatarURL(rawFace)
	if face == "" {
		return ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.putLocked(uid, face, r.now().Add(r.successTTL))
	return face
}

func (r *AvatarResolver) Resolve(ctx context.Context, uid int64) string {
	if r == nil || uid <= 0 {
		return ""
	}
	now := r.now()

	r.mu.Lock()
	if entry, ok := r.entries[uid]; ok {
		if now.Before(entry.expiresAt) {
			r.mu.Unlock()
			return entry.url
		}
		delete(r.entries, uid)
	}
	if existing, ok := r.inflight[uid]; ok {
		r.mu.Unlock()
		select {
		case <-existing.done:
			return existing.url
		case <-ctx.Done():
			return ""
		}
	}
	call := &inflightLookup{done: make(chan struct{})}
	r.inflight[uid] = call
	r.mu.Unlock()

	type lookupOut struct {
		face string
		err  error
	}
	resCh := make(chan lookupOut, 1)
	go func() {
		// 使用独立后台超时执行实际拉取，避免首个调用方取消 ctx 污染并发等待者及负缓存。
		reqCtx, cancel := context.WithTimeout(context.Background(), defaultAvatarTimeout)
		defer cancel()
		face := r.fetchCardFace(reqCtx, uid)
		resCh <- lookupOut{face: face, err: reqCtx.Err()}
	}()

	var out lookupOut
	select {
	case out = <-resCh:
		ttl := r.failTTL
		if out.face != "" {
			ttl = r.successTTL
		}
		r.mu.Lock()
		if out.face != "" || out.err == nil {
			r.putLocked(uid, out.face, r.now().Add(ttl))
		}
		delete(r.inflight, uid)
		call.url = out.face
		close(call.done)
		r.mu.Unlock()
		return out.face
	case <-ctx.Done():
		// 当前调用方提前退出，由后台 goroutine 完成收尾并解除其他等待者。
		go func() {
			bgOut := <-resCh
			ttl := r.failTTL
			if bgOut.face != "" {
				ttl = r.successTTL
			}
			r.mu.Lock()
			if bgOut.face != "" || bgOut.err == nil {
				r.putLocked(uid, bgOut.face, r.now().Add(ttl))
			}
			delete(r.inflight, uid)
			call.url = bgOut.face
			close(call.done)
			r.mu.Unlock()
		}()
		return ""
	}
}

func (r *AvatarResolver) putLocked(uid int64, face string, expiresAt time.Time) {
	if _, exists := r.entries[uid]; !exists && len(r.entries) >= r.maxEntries {
		now := r.now()
		evicted := false
		for k, v := range r.entries {
			if !now.Before(v.expiresAt) {
				delete(r.entries, k)
				evicted = true
				break
			}
		}
		if !evicted {
			for k := range r.entries {
				delete(r.entries, k)
				break
			}
		}
	}
	r.entries[uid] = avatarCacheEntry{
		url:       face,
		expiresAt: expiresAt,
	}
}

func (r *AvatarResolver) fetchCardFace(ctx context.Context, uid int64) string {
	sep := "?"
	if strings.Contains(r.endpoint, "?") {
		sep = "&"
	}
	targetURL := fmt.Sprintf("%s%smid=%s&photo=false", r.endpoint, sep, strconv.FormatInt(uid, 10))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", browserUserAgent())
	req.Header.Set("Referer", "https://www.bilibili.com/")

	resp, err := r.client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}

	var payload struct {
		Code int `json:"code"`
		Data struct {
			Card struct {
				Face string `json:"face"`
			} `json:"card"`
		} `json:"data"`
	}
	if err := decodeLimitedJSON(resp.Body, &payload); err != nil || payload.Code != 0 {
		return ""
	}
	return normalizeAvatarURL(payload.Data.Card.Face)
}
