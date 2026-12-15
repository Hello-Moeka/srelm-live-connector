package main

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	maxProxyAvatarBytes   = 1 << 20
	maxProxyCacheEntries  = 512
	proxyAvatarTTL        = 12 * time.Hour
	proxyAvatarFetchLimit = 6 * time.Second
)

type cachedAvatar struct {
	data        []byte
	contentType string
	expiresAt   time.Time
}

type avatarProxy struct {
	client *http.Client

	mu    sync.Mutex
	cache map[string]cachedAvatar
}

func newAvatarProxy() *avatarProxy {
	return &avatarProxy{
		client: &http.Client{Timeout: proxyAvatarFetchLimit},
		cache:  make(map[string]cachedAvatar),
	}
}

func isAllowedAvatarURL(raw string) (string, bool) {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" || len(cleaned) > 512 {
		return "", false
	}
	if strings.HasPrefix(cleaned, "//") {
		cleaned = "https:" + cleaned
	}
	parsed, err := url.Parse(cleaned)
	if err != nil || parsed == nil {
		return "", false
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "" {
		return "", false
	}
	allowed := host == "hdslb.com" ||
		strings.HasSuffix(host, ".hdslb.com") ||
		host == "bilibili.com" ||
		strings.HasSuffix(host, ".bilibili.com")
	if !allowed {
		return "", false
	}
	if scheme == "http" && (host == "hdslb.com" || strings.HasSuffix(host, ".hdslb.com")) {
		parsed.Scheme = "https"
		cleaned = parsed.String()
	}
	return cleaned, true
}

func BuildProxyAvatarURL(rawFace string) string {
	normalized, ok := isAllowedAvatarURL(rawFace)
	if !ok {
		return ""
	}
	return "/api/avatar?url=" + url.QueryEscape(normalized)
}

func (p *avatarProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	rawURL := r.URL.Query().Get("url")
	targetURL, ok := isAllowedAvatarURL(rawURL)
	if !ok {
		http.Error(w, "forbidden avatar host", http.StatusForbidden)
		return
	}

	now := time.Now()
	p.mu.Lock()
	entry, hit := p.cache[targetURL]
	if hit && now.After(entry.expiresAt) {
		delete(p.cache, targetURL)
		hit = false
	}
	p.mu.Unlock()

	if !hit {
		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, targetURL, nil)
		if err != nil {
			http.Error(w, "bad url", http.StatusBadRequest)
			return
		}
		// 仅使用通用浏览器 UA，不附带 B 站受限 Referer，避免图片 CDN 返回 403
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/126.0.0.0 Safari/537.36")

		resp, err := p.client.Do(req)
		if err != nil {
			http.Error(w, "upstream fetch failed", http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			http.Error(w, "upstream returned non-200", http.StatusBadGateway)
			return
		}

		body, err := io.ReadAll(io.LimitReader(resp.Body, maxProxyAvatarBytes+1))
		if err != nil || len(body) == 0 || len(body) > maxProxyAvatarBytes {
			http.Error(w, "invalid avatar payload", http.StatusBadGateway)
			return
		}
		ct := strings.TrimSpace(resp.Header.Get("Content-Type"))
		if !strings.HasPrefix(strings.ToLower(ct), "image/") {
			ct = http.DetectContentType(body)
		}
		if !strings.HasPrefix(strings.ToLower(ct), "image/") {
			http.Error(w, "not an image", http.StatusBadGateway)
			return
		}

		entry = cachedAvatar{
			data:        body,
			contentType: ct,
			expiresAt:   now.Add(proxyAvatarTTL),
		}
		p.mu.Lock()
		if len(p.cache) >= maxProxyCacheEntries {
			for k, v := range p.cache {
				if now.After(v.expiresAt) {
					delete(p.cache, k)
					break
				}
			}
			if len(p.cache) >= maxProxyCacheEntries {
				for k := range p.cache {
					delete(p.cache, k)
					break
				}
			}
		}
		p.cache[targetURL] = entry
		p.mu.Unlock()
	}

	w.Header().Set("Content-Type", entry.contentType)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(entry.data)
}
