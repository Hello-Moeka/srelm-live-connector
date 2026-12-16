package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	maxProxyAvatarBytes      = 1 << 20
	maxProxyCacheEntries     = 512
	maxProxyCacheTotalBytes  = 32 << 20
	proxyAvatarTTL           = 12 * time.Hour
	proxyAvatarFetchLimit    = 6 * time.Second
	maxProxyAvatarRedirects  = 3
)

type cachedAvatar struct {
	data        []byte
	contentType string
	expiresAt   time.Time
}

type avatarProxy struct {
	client *http.Client

	mu         sync.Mutex
	cache      map[string]cachedAvatar
	cacheBytes int
}

func isBlockedAvatarIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	return ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified() ||
		ip.IsMulticast()
}

func newAvatarProxy() *avatarProxy {
	dialer := &net.Dialer{Timeout: proxyAvatarFetchLimit}
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil || len(ips) == 0 {
				return nil, fmt.Errorf("failed to resolve avatar host %q", host)
			}
			for _, ipAddr := range ips {
				if isBlockedAvatarIP(ipAddr.IP) {
					return nil, fmt.Errorf("blocked non-public avatar ip for %q", host)
				}
			}
			var lastErr error
			for _, ipAddr := range ips {
				conn, derr := dialer.DialContext(ctx, network, net.JoinHostPort(ipAddr.IP.String(), port))
				if derr == nil {
					return conn, nil
				}
				lastErr = derr
			}
			if lastErr != nil {
				return nil, lastErr
			}
			return nil, errors.New("avatar dial failed")
		},
	}
	return &avatarProxy{
		client: &http.Client{
			Timeout:   proxyAvatarFetchLimit,
			Transport: transport,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) > maxProxyAvatarRedirects {
					return errors.New("too many avatar redirects")
				}
				normalized, ok := isAllowedAvatarURL(req.URL.String())
				if !ok {
					return errors.New("forbidden avatar redirect target")
				}
				if parsed, err := url.Parse(normalized); err == nil {
					req.URL = parsed
				}
				return nil
			},
		},
		cache: make(map[string]cachedAvatar),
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
	if parsed.User != nil {
		return "", false
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	port := parsed.Port()
	if port != "" && !((scheme == "https" && port == "443") || (scheme == "http" && port == "80")) {
		return "", false
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "" {
		return "", false
	}
	allowed := host == "hdslb.com" || strings.HasSuffix(host, ".hdslb.com")
	if !allowed {
		return "", false
	}
	if scheme == "http" {
		parsed.Scheme = "https"
		if parsed.Port() == "80" {
			parsed.Host = parsed.Hostname()
		}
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
		p.cacheBytes -= len(entry.data)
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
		if old, exists := p.cache[targetURL]; exists {
			p.cacheBytes -= len(old.data)
			delete(p.cache, targetURL)
		}
		for k, v := range p.cache {
			if now.After(v.expiresAt) {
				p.cacheBytes -= len(v.data)
				delete(p.cache, k)
			}
		}
		for len(p.cache) >= maxProxyCacheEntries || (len(p.cache) > 0 && p.cacheBytes+len(entry.data) > maxProxyCacheTotalBytes) {
			var oldestKey string
			var oldestTime time.Time
			for k, v := range p.cache {
				if oldestKey == "" || v.expiresAt.Before(oldestTime) {
					oldestKey = k
					oldestTime = v.expiresAt
				}
			}
			if oldestKey == "" {
				break
			}
			p.cacheBytes -= len(p.cache[oldestKey].data)
			delete(p.cache, oldestKey)
		}
		p.cache[targetURL] = entry
		p.cacheBytes += len(entry.data)
		p.mu.Unlock()
	}

	w.Header().Set("Content-Type", entry.contentType)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(entry.data)
}
