package updater

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	maxManifestBytes = 4 << 20
	maxErrorBody     = 16 << 10
	progressInterval = 150 * time.Millisecond
	maxRedirects     = 5
)

var defaultStallTimeout = 20 * time.Second

// ErrManifestNotFound 表示远端尚未为指定通道签发清单（HTTP 404）。
var ErrManifestNotFound = errors.New("更新清单不存在 (HTTP 404)")

// ClientOptions 配置在线更新客户端。
type ClientOptions struct {
	BaseURL       string
	AppID         string
	Channel       string
	PublicKeys    map[string]ed25519.PublicKey
	HTTPClient    *http.Client
	AllowFallback bool
	UserAgent     string
}

// Client 负责对接 /v1/* 更新网关及 GitHub Releases 自动回退。
type Client struct {
	baseURL       string
	appID         string
	channel       string
	publicKeys    map[string]ed25519.PublicKey
	httpClient    *http.Client
	allowFallback bool
	userAgent     string
}

// ProgressEvent 描述下载与校验的实时进度。
type ProgressEvent struct {
	Target     string  `json:"target"`
	Stage      string  `json:"stage"`
	Source     string  `json:"source"`
	Message    string  `json:"message"`
	Downloaded int64   `json:"downloaded"`
	Total      int64   `json:"total"`
	Percent    float64 `json:"percent"`
}

// ManifestResult 表示清单拉取结果。
type ManifestResult struct {
	Payload     ManifestPayload
	ETag        string
	NotModified bool
	KeyID       string
}

type challengeResponse struct {
	ChallengeID string `json:"challengeId"`
	App         string `json:"app"`
	Asset       string `json:"asset"`
	Channel     string `json:"channel"`
	Nonce       string `json:"nonce"`
	Difficulty  int    `json:"difficulty"`
	ExpiresAt   int64  `json:"expiresAt"`
}

type ticketRequest struct {
	App           string `json:"app"`
	Channel       string `json:"channel"`
	ChallengeID   string `json:"challengeId"`
	Solution      string `json:"solution"`
	Asset         string `json:"asset"`
	ClientVersion string `json:"clientVersion"`
}

type ticketResponse struct {
	DownloadURL string `json:"downloadUrl"`
	ExpiresIn   int    `json:"expiresIn"`
	MaxUses     int    `json:"maxUses"`
}

type fallbackTriggerError struct {
	err error
}

func (e *fallbackTriggerError) Error() string { return e.err.Error() }
func (e *fallbackTriggerError) Unwrap() error { return e.err }

// NewClient 创建更新客户端实例。
func NewClient(opts ClientOptions) *Client {
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = ResolveBaseURL()
	}
	appID := strings.TrimSpace(opts.AppID)
	if appID == "" {
		appID = DefaultAppID
	}
	channel := strings.TrimSpace(opts.Channel)
	if channel == "" {
		channel = ResolveChannel()
	}
	httpClient := opts.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{
			Transport: &http.Transport{
				Proxy:                 http.ProxyFromEnvironment,
				DialContext:           (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
				TLSHandshakeTimeout:   10 * time.Second,
				ResponseHeaderTimeout: 15 * time.Second,
				IdleConnTimeout:       30 * time.Second,
			},
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= maxRedirects {
					return fmt.Errorf("重定向次数超过上限 (%d)", maxRedirects)
				}
				if !strings.EqualFold(req.URL.Scheme, "https") {
					for _, prev := range via {
						if strings.EqualFold(prev.URL.Scheme, "https") {
							return fmt.Errorf("拒绝 HTTPS 降级重定向至 %s", req.URL.Scheme)
						}
					}
				}
				return nil
			},
		}
	}
	ua := strings.TrimSpace(opts.UserAgent)
	if ua == "" {
		ua = "Srelm-Connector-Updater/1.0"
	}
	return &Client{
		baseURL:       baseURL,
		appID:         appID,
		channel:       channel,
		publicKeys:    opts.PublicKeys,
		httpClient:    httpClient,
		allowFallback: opts.AllowFallback,
		userAgent:     ua,
	}
}

func (c *Client) manifestURL() string {
	if c.channel == "" || c.channel == "stable" {
		return fmt.Sprintf("%s/v1/apps/%s/manifest.json", c.baseURL, url.PathEscape(c.appID))
	}
	return fmt.Sprintf("%s/v1/apps/%s/channels/%s/manifest.json", c.baseURL, url.PathEscape(c.appID), url.PathEscape(c.channel))
}

// FetchManifest 拉取并验证 Ed25519 签名清单，支持 ETag 304 与防回滚检查。
func (c *Client) FetchManifest(ctx context.Context, etag string, lastGeneratedAt string) (ManifestResult, error) {
	if len(c.publicKeys) == 0 {
		return ManifestResult{}, fmt.Errorf("未配置内置 Ed25519 公钥，无法验证更新清单")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.manifestURL(), nil)
	if err != nil {
		return ManifestResult{}, err
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")
	if strings.TrimSpace(etag) != "" {
		req.Header.Set("If-None-Match", etag)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return ManifestResult{}, fmt.Errorf("请求更新清单失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		return ManifestResult{
			ETag:        etag,
			NotModified: true,
		}, nil
	}
	if resp.StatusCode == http.StatusNotFound {
		return ManifestResult{}, ErrManifestNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return ManifestResult{}, fmt.Errorf("更新清单响应异常: HTTP %d", resp.StatusCode)
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxManifestBytes+1))
	if err != nil {
		return ManifestResult{}, fmt.Errorf("读取更新清单失败: %w", err)
	}
	if int64(len(raw)) > maxManifestBytes {
		return ManifestResult{}, fmt.Errorf("更新清单大小超过限制 (%d MiB)", maxManifestBytes>>20)
	}

	env, payload, err := DecodeAndVerifyEnvelope(raw, c.publicKeys, c.appID)
	if err != nil {
		return ManifestResult{}, err
	}
	if payload.Channel != c.channel {
		return ManifestResult{}, fmt.Errorf("清单频道 %q 与预期 %q 不一致", payload.Channel, c.channel)
	}
	if err := CheckAntiRollback(payload.GeneratedAt, lastGeneratedAt); err != nil {
		return ManifestResult{}, err
	}

	nextETag := strings.TrimSpace(resp.Header.Get("ETag"))
	if nextETag == "" {
		nextETag = etag
	}
	return ManifestResult{
		Payload: payload,
		ETag:    nextETag,
		KeyID:   env.KeyID,
	}, nil
}

// DownloadAsset 下载、校验并返回缓存目录中已验证 SHA256 的 ZIP 路径。
func (c *Client) DownloadAsset(
	ctx context.Context,
	asset AssetSpec,
	clientVersion string,
	cacheDir string,
	onProgress func(ProgressEvent),
) (string, string, error) {
	if err := ValidateSafeFilename(asset.Filename); err != nil {
		return "", "", err
	}
	if asset.Size <= 0 {
		return "", "", fmt.Errorf("资产 %s 大小无效", asset.AssetID)
	}
	if !sha256Pattern.MatchString(asset.SHA256) {
		return "", "", fmt.Errorf("资产 %s 的 sha256 格式无效", asset.AssetID)
	}
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		return "", "", fmt.Errorf("创建更新缓存目录失败: %w", err)
	}

	finalPath := filepath.Join(cacheDir, asset.Filename)
	if ok, _ := verifyFileSizeAndSHA256(finalPath, asset.Size, asset.SHA256); ok {
		emitProgress(onProgress, ProgressEvent{
			Target:     asset.Target,
			Stage:      "verified",
			Source:     "cache",
			Message:    "已命中本地已校验缓存",
			Downloaded: asset.Size,
			Total:      asset.Size,
			Percent:    100,
		})
		return finalPath, "cache", nil
	}

	partPath := finalPath + ".part"
	var primaryErr error
	err := c.downloadFromPrimary(ctx, asset, clientVersion, partPath, onProgress)
	if err == nil {
		if err := finalizeDownloadedPart(partPath, finalPath, asset, "primary", onProgress); err != nil {
			return "", "", err
		}
		return finalPath, "primary", nil
	}
	primaryErr = err

	var fbErr *fallbackTriggerError
	if c.allowFallback && len(asset.FallbackURLs) > 0 && errors.As(primaryErr, &fbErr) {
		_ = os.Remove(partPath)
		var lastFallbackErr error
		for _, rawURL := range asset.FallbackURLs {
			if ctx.Err() != nil {
				return "", "", ctx.Err()
			}
			emitProgress(onProgress, ProgressEvent{
				Target:  asset.Target,
				Stage:   "fallback",
				Source:  "fallback",
				Message: "主更新源限流或不可用，正在切换 GitHub 备用源",
				Total:   asset.Size,
			})
			if err := c.downloadDirectURL(ctx, rawURL, asset, partPath, "fallback", onProgress); err != nil {
				lastFallbackErr = err
				_ = os.Remove(partPath)
				continue
			}
			if err := finalizeDownloadedPart(partPath, finalPath, asset, "fallback", onProgress); err != nil {
				lastFallbackErr = err
				continue
			}
			return finalPath, "fallback", nil
		}
		if lastFallbackErr != nil {
			return "", "", fmt.Errorf("主源下载失败 (%v)，且备用源全部失败: %w", primaryErr, lastFallbackErr)
		}
	}

	return "", "", primaryErr
}

func (c *Client) downloadFromPrimary(
	ctx context.Context,
	asset AssetSpec,
	clientVersion string,
	partPath string,
	onProgress func(ProgressEvent),
) error {
	emitProgress(onProgress, ProgressEvent{
		Target:  asset.Target,
		Stage:   "challenge",
		Source:  "primary",
		Message: "正在申请下载验证挑战",
		Total:   asset.Size,
	})
	ch, err := c.fetchChallenge(ctx, asset.AssetID)
	if err != nil {
		return err
	}

	emitProgress(onProgress, ProgressEvent{
		Target:  asset.Target,
		Stage:   "pow",
		Source:  "primary",
		Message: fmt.Sprintf("正在进行安全校验 (难度 %d)", ch.Difficulty),
		Total:   asset.Size,
	})
	solution, err := SolvePoW(ctx, ch.Nonce, asset.AssetID, ch.Difficulty)
	if err != nil {
		return fmt.Errorf("计算安全校验失败: %w", err)
	}

	ticket, err := c.requestTicket(ctx, ticketRequest{
		App:           c.appID,
		Channel:       c.channel,
		ChallengeID:   ch.ChallengeID,
		Solution:      solution,
		Asset:         asset.AssetID,
		ClientVersion: clientVersion,
	})
	if err != nil {
		return err
	}

	downloadURL, err := c.resolveTicketDownloadURL(ticket.DownloadURL)
	if err != nil {
		return err
	}

	maxUses := ticket.MaxUses
	if maxUses <= 0 {
		maxUses = 1
	}
	if maxUses > 5 {
		maxUses = 5
	}

	var lastErr error
	for attempt := 0; attempt < maxUses; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err := c.downloadWithRangeOnce(ctx, downloadURL, asset, partPath, "primary", onProgress)
		if err == nil {
			return nil
		}
		lastErr = err
		var fatal *fatalDownloadError
		if errors.As(err, &fatal) {
			return err
		}
		var serverReject *serverUnavailableError
		if errors.As(err, &serverReject) {
			return &fallbackTriggerError{err: err}
		}
	}
	if lastErr != nil {
		return &fallbackTriggerError{err: lastErr}
	}
	return nil
}

type fatalDownloadError struct {
	err error
}

func (e *fatalDownloadError) Error() string { return e.err.Error() }
func (e *fatalDownloadError) Unwrap() error { return e.err }

type serverUnavailableError struct {
	err error
}

func (e *serverUnavailableError) Error() string { return e.err.Error() }
func (e *serverUnavailableError) Unwrap() error { return e.err }

func (c *Client) fetchChallenge(ctx context.Context, assetID string) (challengeResponse, error) {
	u := fmt.Sprintf(
		"%s/v1/challenge?app=%s&asset=%s&channel=%s",
		c.baseURL,
		url.QueryEscape(c.appID),
		url.QueryEscape(assetID),
		url.QueryEscape(c.channel),
	)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return challengeResponse{}, err
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return challengeResponse{}, &fallbackTriggerError{err: fmt.Errorf("请求 challenge 失败: %w", err)}
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return challengeResponse{}, &fallbackTriggerError{err: fmt.Errorf("challenge 接口受限或不可用: HTTP %d", resp.StatusCode)}
	}
	if resp.StatusCode != http.StatusOK {
		msg := readBriefBody(resp.Body)
		return challengeResponse{}, fmt.Errorf("获取 challenge 失败 (HTTP %d): %s", resp.StatusCode, msg)
	}
	var out challengeResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&out); err != nil {
		return challengeResponse{}, fmt.Errorf("解析 challenge 响应失败: %w", err)
	}
	if out.ChallengeID == "" || out.Nonce == "" || out.Difficulty <= 0 {
		return challengeResponse{}, fmt.Errorf("challenge 响应缺少必要字段")
	}
	return out, nil
}

func (c *Client) requestTicket(ctx context.Context, body ticketRequest) (ticketResponse, error) {
	rawBody, err := json.Marshal(body)
	if err != nil {
		return ticketResponse{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/ticket", bytes.NewReader(rawBody))
	if err != nil {
		return ticketResponse{}, err
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return ticketResponse{}, &fallbackTriggerError{err: fmt.Errorf("申请下载票据失败: %w", err)}
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return ticketResponse{}, &fallbackTriggerError{err: fmt.Errorf("主下载通道限流或繁忙 (HTTP %d)", resp.StatusCode)}
	}
	if resp.StatusCode != http.StatusOK {
		msg := readBriefBody(resp.Body)
		return ticketResponse{}, fmt.Errorf("票据校验失败 (HTTP %d): %s", resp.StatusCode, msg)
	}
	var out ticketResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&out); err != nil {
		return ticketResponse{}, fmt.Errorf("解析票据响应失败: %w", err)
	}
	if strings.TrimSpace(out.DownloadURL) == "" {
		return ticketResponse{}, fmt.Errorf("票据响应缺少 downloadUrl")
	}
	return out, nil
}

func (c *Client) resolveTicketDownloadURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "/") && !strings.HasPrefix(trimmed, "//") {
		return c.baseURL + trimmed, nil
	}
	baseParsed, err := url.Parse(c.baseURL)
	if err != nil {
		return "", err
	}
	targetParsed, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("downloadUrl 无效: %w", err)
	}
	if !strings.EqualFold(baseParsed.Scheme, targetParsed.Scheme) || !strings.EqualFold(baseParsed.Host, targetParsed.Host) {
		return "", fmt.Errorf("拒绝跨源 downloadUrl: %s", trimmed)
	}
	return targetParsed.String(), nil
}

func (c *Client) downloadDirectURL(
	ctx context.Context,
	rawURL string,
	asset AssetSpec,
	partPath string,
	source string,
	onProgress func(ProgressEvent),
) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Host == "" {
		return fmt.Errorf("非法备用下载地址: %q", rawURL)
	}
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err := c.downloadWithRangeOnce(ctx, u.String(), asset, partPath, source, onProgress)
		if err == nil {
			return nil
		}
		lastErr = err
		if _, statErr := os.Stat(partPath); statErr != nil {
			break
		}
	}
	return lastErr
}

func (c *Client) downloadWithRangeOnce(
	ctx context.Context,
	downloadURL string,
	asset AssetSpec,
	partPath string,
	source string,
	onProgress func(ProgressEvent),
) error {
	var offset int64
	if info, err := os.Stat(partPath); err == nil {
		if info.Size() == asset.Size {
			if ok, _ := verifyFileSizeAndSHA256(partPath, asset.Size, asset.SHA256); ok {
				return nil
			}
			_ = os.Remove(partPath)
		} else if info.Size() > 0 && info.Size() < asset.Size {
			offset = info.Size()
		} else {
			_ = os.Remove(partPath)
		}
	}

	reqCtx, cancelReq := context.WithCancel(ctx)
	defer cancelReq()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", c.userAgent)
	if offset > 0 {
		req.Header.Set("Range", "bytes="+strconv.FormatInt(offset, 10)+"-")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("下载请求失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return &serverUnavailableError{err: fmt.Errorf("下载服务繁忙 (HTTP %d)", resp.StatusCode)}
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		return &fatalDownloadError{err: fmt.Errorf("下载失败: HTTP %d (%s)", resp.StatusCode, readBriefBody(resp.Body))}
	}

	openFlags := os.O_CREATE | os.O_WRONLY
	if resp.StatusCode == http.StatusPartialContent && offset > 0 {
		if !validContentRangeStart(resp.Header.Get("Content-Range"), offset, asset.Size) {
			return fmt.Errorf("服务端 Content-Range 与断点偏移 %d 不一致", offset)
		}
		openFlags |= os.O_APPEND
	} else {
		offset = 0
		openFlags |= os.O_TRUNC
	}

	f, err := os.OpenFile(partPath, openFlags, 0644)
	if err != nil {
		return err
	}

	stallTimeout := defaultStallTimeout
	if stallTimeout <= 0 {
		stallTimeout = 20 * time.Second
	}
	checkInterval := time.Second
	if stallTimeout/4 < checkInterval && stallTimeout/4 > 0 {
		checkInterval = stallTimeout / 4
	}
	var lastProgressNano atomic.Int64
	lastProgressNano.Store(time.Now().UnixNano())
	var stalled atomic.Bool
	stopWatchdog := make(chan struct{})
	watchdogDone := make(chan struct{})
	go func() {
		defer close(watchdogDone)
		ticker := time.NewTicker(checkInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stopWatchdog:
				return
			case <-reqCtx.Done():
				return
			case <-ticker.C:
				last := lastProgressNano.Load()
				if time.Since(time.Unix(0, last)) >= stallTimeout {
					stalled.Store(true)
					cancelReq()
					_ = resp.Body.Close()
					return
				}
			}
		}
	}()
	defer func() {
		close(stopWatchdog)
		<-watchdogDone
	}()

	remaining := asset.Size - offset
	limited := io.LimitReader(resp.Body, remaining+1)
	written := offset
	buf := make([]byte, 32*1024)
	lastTick := time.Now()
	sourceLabel := "国内高速源"
	if source == "fallback" {
		sourceLabel = "GitHub 备用源"
	}

	emitProgress(onProgress, ProgressEvent{
		Target:     asset.Target,
		Stage:      "downloading",
		Source:     source,
		Message:    "正在从" + sourceLabel + "下载",
		Downloaded: written,
		Total:      asset.Size,
		Percent:    calcPercent(written, asset.Size),
	})

	var copyErr error
	for {
		n, readErr := limited.Read(buf)
		if n > 0 {
			lastProgressNano.Store(time.Now().UnixNano())
			if written+int64(n) > asset.Size {
				copyErr = fmt.Errorf("下载文件大小超过清单声明上限 (%d 字节)", asset.Size)
				break
			}
			if _, writeErr := f.Write(buf[:n]); writeErr != nil {
				copyErr = writeErr
				break
			}
			written += int64(n)
			if time.Since(lastTick) >= progressInterval {
				lastTick = time.Now()
				emitProgress(onProgress, ProgressEvent{
					Target:     asset.Target,
					Stage:      "downloading",
					Source:     source,
					Message:    "正在从" + sourceLabel + "下载",
					Downloaded: written,
					Total:      asset.Size,
					Percent:    calcPercent(written, asset.Size),
				})
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			if stalled.Load() && ctx.Err() == nil {
				copyErr = fmt.Errorf("下载流读取空闲超时 (%s)", stallTimeout)
			} else {
				copyErr = readErr
			}
			break
		}
	}
	closeErr := f.Close()
	if copyErr != nil {
		if strings.Contains(copyErr.Error(), "大小超过") {
			_ = os.Remove(partPath)
			return &fatalDownloadError{err: copyErr}
		}
		return fmt.Errorf("读取下载流中断: %w", copyErr)
	}
	if closeErr != nil {
		return &fatalDownloadError{err: closeErr}
	}
	if written < asset.Size {
		return fmt.Errorf("下载提前结束: 已接收 %d / %d 字节", written, asset.Size)
	}
	return nil
}

func finalizeDownloadedPart(partPath, finalPath string, asset AssetSpec, source string, onProgress func(ProgressEvent)) error {
	emitProgress(onProgress, ProgressEvent{
		Target:     asset.Target,
		Stage:      "verifying",
		Source:     source,
		Message:    "正在校验文件大小与 SHA-256",
		Downloaded: asset.Size,
		Total:      asset.Size,
		Percent:    100,
	})
	ok, err := verifyFileSizeAndSHA256(partPath, asset.Size, asset.SHA256)
	if err != nil || !ok {
		_ = os.Remove(partPath)
		if err != nil {
			return fmt.Errorf("校验更新包失败: %w", err)
		}
		return fmt.Errorf("更新包校验失败：大小或 SHA-256 与签名清单不一致")
	}
	_ = os.Remove(finalPath)
	if err := os.Rename(partPath, finalPath); err != nil {
		_ = os.Remove(partPath)
		return fmt.Errorf("保存更新包失败: %w", err)
	}
	emitProgress(onProgress, ProgressEvent{
		Target:     asset.Target,
		Stage:      "verified",
		Source:     source,
		Message:    "更新包校验完成",
		Downloaded: asset.Size,
		Total:      asset.Size,
		Percent:    100,
	})
	return nil
}

func verifyFileSizeAndSHA256(path string, expectedSize int64, expectedSHA string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return false, err
	}
	if info.Size() != expectedSize {
		return false, nil
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return false, err
	}
	actual := hex.EncodeToString(h.Sum(nil))
	return strings.EqualFold(actual, expectedSHA), nil
}

func emitProgress(cb func(ProgressEvent), ev ProgressEvent) {
	if cb != nil {
		cb(ev)
	}
}

func calcPercent(done, total int64) float64 {
	if total <= 0 {
		return 0
	}
	p := float64(done) * 100 / float64(total)
	if p > 100 {
		return 100
	}
	return p
}

func validContentRangeStart(header string, expectedOffset, totalSize int64) bool {
	trimmed := strings.TrimSpace(header)
	if !strings.HasPrefix(strings.ToLower(trimmed), "bytes ") {
		return false
	}
	rest := strings.TrimSpace(trimmed[len("bytes "):])
	slash := strings.IndexByte(rest, '/')
	if slash <= 0 {
		return false
	}
	rangePart := strings.TrimSpace(rest[:slash])
	totalPart := strings.TrimSpace(rest[slash+1:])
	dash := strings.IndexByte(rangePart, '-')
	if dash <= 0 {
		return false
	}
	start, err := strconv.ParseInt(strings.TrimSpace(rangePart[:dash]), 10, 64)
	if err != nil || start != expectedOffset {
		return false
	}
	end, err := strconv.ParseInt(strings.TrimSpace(rangePart[dash+1:]), 10, 64)
	if err != nil || end < start {
		return false
	}
	if totalPart != "*" {
		total, err := strconv.ParseInt(totalPart, 10, 64)
		if err != nil || total != totalSize {
			return false
		}
	}
	return true
}

func readBriefBody(r io.Reader) string {
	b, err := io.ReadAll(io.LimitReader(r, maxErrorBody))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
