package live

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

type QrLoginPhase string

const (
	QrPhaseIdle           QrLoginPhase = "idle"
	QrPhaseWaitingScan    QrLoginPhase = "waiting_scan"
	QrPhaseWaitingConfirm QrLoginPhase = "waiting_confirm"
	QrPhaseSuccess        QrLoginPhase = "success"
	QrPhaseExpired        QrLoginPhase = "expired"
	QrPhaseError          QrLoginPhase = "error"
)

const (
	defaultQrExpiry = 3 * time.Minute
	maxAuthResponse = 1 << 20
)

var (
	errAuthSessionInvalid = errors.New("B站登录会话已失效")
	errAuthTemporary      = errors.New("B站登录服务暂时不可用")
)

type AuthView struct {
	Phase     QrLoginPhase `json:"phase"`
	QrImage   string       `json:"qrImage"`
	Message   string       `json:"message"`
	Uname     string       `json:"uname"`
	UID       int64        `json:"uid"`
	ExpiresAt string       `json:"expiresAt"`
}

type AuthEndpoints struct {
	QrGenerate string
	QrPoll     string
	Nav        string
}

type AuthOptions struct {
	HTTPClient *http.Client
	Store      SessionStorage
	Endpoints  AuthEndpoints
	Getenv     func(string) string
	Now        func() time.Time
}

type NavData struct {
	IsLogin bool
	UID     int64
	Uname   string
	ImgURL  string
	SubURL  string
}

type AuthManager struct {
	mu sync.RWMutex

	client    *http.Client
	jar       *resettableJar
	store     SessionStorage
	endpoints AuthEndpoints
	getenv    func(string) string
	now       func() time.Time

	pollMu sync.Mutex

	generation uint64
	phase      QrLoginPhase
	qrImage    string
	message    string
	pollKey    string
	pollCount  int
	expiresAt  time.Time
	uname      string
	uid        int64
	source     string
	nav        NavData
}

type authGenerateResponse struct {
	Code int `json:"code"`
	Data struct {
		URL       string `json:"url"`
		QrcodeKey string `json:"qrcode_key"`
	} `json:"data"`
}

type authPollResponse struct {
	Code int `json:"code"`
	Data struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		URL     string `json:"url"`
	} `json:"data"`
}

type navResponse struct {
	Code int `json:"code"`
	Data struct {
		IsLogin bool   `json:"isLogin"`
		Mid     int64  `json:"mid"`
		Uname   string `json:"uname"`
		WbiImg  struct {
			ImgURL string `json:"img_url"`
			SubURL string `json:"sub_url"`
		} `json:"wbi_img"`
	} `json:"data"`
}

func DefaultAuthEndpoints() AuthEndpoints {
	return AuthEndpoints{
		QrGenerate: "https://passport.bilibili.com/x/passport-login/web/qrcode/generate?source=main-fe-header",
		QrPoll:     "https://passport.bilibili.com/x/passport-login/web/qrcode/poll",
		Nav:        "https://api.bilibili.com/x/web-interface/nav",
	}
}

func NewAuthManager(options AuthOptions) (*AuthManager, error) {
	store := options.Store
	if store == nil {
		defaultStore, err := DefaultSessionStore()
		if err != nil {
			return nil, fmt.Errorf("初始化会话存储失败")
		}
		store = defaultStore
	}
	endpoints := options.Endpoints
	defaults := DefaultAuthEndpoints()
	if endpoints.QrGenerate == "" {
		endpoints.QrGenerate = defaults.QrGenerate
	}
	if endpoints.QrPoll == "" {
		endpoints.QrPoll = defaults.QrPoll
	}
	if endpoints.Nav == "" {
		endpoints.Nav = defaults.Nav
	}
	getenv := options.Getenv
	if getenv == nil {
		getenv = func(key string) string {
			return strings.TrimSpace(os.Getenv(key))
		}
	}
	now := options.Now
	if now == nil {
		now = time.Now
	}

	baseClient := options.HTTPClient
	if baseClient == nil {
		baseClient = &http.Client{Timeout: 12 * time.Second}
	} else {
		clone := *baseClient
		baseClient = &clone
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("初始化 Cookie 容器失败")
	}
	initialJar := http.CookieJar(jar)
	if baseClient.Jar != nil {
		initialJar = baseClient.Jar
	}
	resettable := &resettableJar{jar: initialJar}
	baseClient.Jar = resettable

	return &AuthManager{
		client:    baseClient,
		jar:       resettable,
		store:     store,
		endpoints: endpoints,
		getenv:    getenv,
		now:       now,
		phase:     QrPhaseIdle,
		message:   "尚未登录",
	}, nil
}

func (a *AuthManager) Restore(ctx context.Context) AuthView {
	a.mu.Lock()
	a.generation++
	generation := a.generation
	a.mu.Unlock()

	session, err := a.store.Load()
	if err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			return a.restoreEnvironment(ctx, generation)
		}
		if !a.handleCorruptSession(generation) {
			return a.AuthStatus()
		}
		return a.restoreEnvironment(ctx, generation)
	}
	if len(session.Cookies) == 0 {
		if a.deleteSessionIfCurrent(generation) {
			return a.restoreEnvironment(ctx, generation)
		}
		return a.AuthStatus()
	}

	if !a.populateSessionCookies(generation, session.Cookies) {
		return a.AuthStatus()
	}
	nav, err := a.fetchNav(ctx, generation)
	if !a.isGeneration(generation) {
		return a.AuthStatus()
	}
	if err == nil && nav.IsLogin {
		a.mu.Lock()
		if generation != a.generation {
			view := a.viewLocked()
			a.mu.Unlock()
			return view
		}
		a.phase = QrPhaseSuccess
		a.message = "会话已恢复"
		a.uname = safeText(nav.Uname, 80)
		a.uid = nav.UID
		a.source = "session"
		a.nav = nav
		a.pollKey = ""
		a.pollCount = 0
		a.qrImage = ""
		a.expiresAt = time.Time{}
		view := a.viewLocked()
		a.mu.Unlock()
		return view
	}

	if errors.Is(err, errAuthSessionInvalid) || (err == nil && !nav.IsLogin) {
		if !a.invalidateSession(generation) {
			return a.AuthStatus()
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		if generation != a.generation {
			return a.viewLocked()
		}
		a.phase = QrPhaseExpired
		a.message = "登录会话已失效，请重新扫码登录"
		a.uname = ""
		a.uid = 0
		a.source = ""
		a.nav = NavData{}
		a.pollKey = ""
		a.pollCount = 0
		a.qrImage = ""
		a.expiresAt = time.Time{}
		return a.viewLocked()
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if generation != a.generation {
		return a.viewLocked()
	}
	a.phase = QrPhaseError
	a.message = "登录会话暂时无法校验，请检查网络后重试"
	a.pollKey = ""
	a.pollCount = 0
	a.qrImage = ""
	a.expiresAt = time.Time{}
	return a.viewLocked()
}

func (a *AuthManager) StartQrLogin(ctx context.Context) (AuthView, error) {
	a.mu.Lock()
	a.generation++
	generation := a.generation
	a.jar.Reset()
	a.phase = QrPhaseIdle
	a.qrImage = ""
	a.message = "正在生成二维码"
	a.pollKey = ""
	a.pollCount = 0
	a.expiresAt = time.Time{}
	a.uname = ""
	a.uid = 0
	a.source = ""
	a.nav = NavData{}
	a.mu.Unlock()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.endpoints.QrGenerate, nil)
	if err != nil {
		return a.fail(generation, "无法创建二维码请求")
	}
	req.Header.Set("User-Agent", browserUserAgent())
	req.Header.Set("Referer", "https://www.bilibili.com/")
	resp, err := a.clientFor(generation).Do(req)
	if err != nil {
		return a.fail(generation, "二维码生成失败，请检查网络")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return a.fail(generation, "二维码服务暂不可用")
	}
	var payload authGenerateResponse
	if err := decodeLimitedJSON(resp.Body, &payload); err != nil || payload.Code != 0 ||
		payload.Data.URL == "" || payload.Data.QrcodeKey == "" {
		return a.fail(generation, "二维码响应无效")
	}
	png, err := qrcode.Encode(payload.Data.URL, qrcode.Medium, 320)
	if err != nil {
		return a.fail(generation, "二维码图像生成失败")
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if generation != a.generation {
		return a.viewLocked(), nil
	}
	a.phase = QrPhaseWaitingScan
	a.qrImage = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
	a.message = "请使用 B站手机客户端扫码"
	a.pollKey = payload.Data.QrcodeKey
	a.pollCount = 0
	a.expiresAt = a.now().Add(defaultQrExpiry)
	return a.viewLocked(), nil
}

func (a *AuthManager) PollQrLogin(ctx context.Context) (AuthView, error) {
	a.pollMu.Lock()
	defer a.pollMu.Unlock()

	a.mu.RLock()
	generation := a.generation
	key := a.pollKey
	phase := a.phase
	pollCount := a.pollCount
	expiresAt := a.expiresAt
	a.mu.RUnlock()
	if key == "" || phase == QrPhaseSuccess || phase == QrPhaseExpired || phase == QrPhaseError {
		return a.AuthStatus(), nil
	}
	if pollCount >= 150 || (!expiresAt.IsZero() && !a.now().Before(expiresAt)) {
		return a.updatePoll(generation, QrPhaseExpired, "二维码已过期，请重新生成", true)
	}
	a.mu.Lock()
	if generation == a.generation && a.pollKey == key {
		a.pollCount++
	}
	a.mu.Unlock()

	endpoint, err := url.Parse(a.endpoints.QrPoll)
	if err != nil {
		return a.fail(generation, "二维码轮询地址无效")
	}
	query := endpoint.Query()
	query.Set("qrcode_key", key)
	query.Set("source", "main-fe-header")
	endpoint.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return a.fail(generation, "无法创建二维码轮询请求")
	}
	req.Header.Set("User-Agent", browserUserAgent())
	req.Header.Set("Referer", "https://www.bilibili.com/")
	resp, err := a.clientFor(generation).Do(req)
	if err != nil {
		return a.fail(generation, "二维码状态查询失败，请检查网络")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return a.fail(generation, "二维码状态服务暂不可用")
	}
	var payload authPollResponse
	if err := decodeLimitedJSON(resp.Body, &payload); err != nil || payload.Code != 0 {
		return a.fail(generation, "二维码状态响应无效")
	}
	if !a.isGeneration(generation) {
		return a.AuthStatus(), nil
	}

	switch payload.Data.Code {
	case 86101:
		return a.updatePoll(generation, QrPhaseWaitingScan, "等待扫码", false)
	case 86090:
		return a.updatePoll(generation, QrPhaseWaitingConfirm, "已扫码，请在手机上确认登录", false)
	case 86038:
		return a.updatePoll(generation, QrPhaseExpired, "二维码已过期，请重新生成", true)
	case 0:
		if payload.Data.URL != "" {
			if !a.setLoginCookies(generation, payload.Data.URL) {
				return a.AuthStatus(), nil
			}
		}
		return a.completeLogin(ctx, generation)
	default:
		return a.updatePoll(
			generation,
			QrPhaseError,
			fmt.Sprintf("二维码登录失败（%d）", payload.Data.Code),
			true,
		)
	}
}

func (a *AuthManager) AuthStatus() AuthView {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.viewLocked()
}

func (a *AuthManager) NavData() NavData {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.nav
}

func (a *AuthManager) CookiesForURLs(urls []string) []*http.Cookie {
	var cookies []*http.Cookie
	seen := map[string]bool{}
	a.mu.RLock()
	defer a.mu.RUnlock()
	for _, raw := range urls {
		parsed, err := url.Parse(raw)
		if err != nil {
			continue
		}
		for _, cookie := range a.jar.Cookies(parsed) {
			key := parsed.Host + "\x00" + cookie.Name + "\x00" + cookie.Value
			if seen[key] {
				continue
			}
			seen[key] = true
			cookies = append(cookies, cookie)
		}
	}
	return cookies
}

func (a *AuthManager) Logout() (AuthView, error) {
	a.mu.Lock()
	a.generation++
	a.phase = QrPhaseIdle
	a.qrImage = ""
	a.message = "已退出登录"
	a.pollKey = ""
	a.pollCount = 0
	a.expiresAt = time.Time{}
	a.uname = ""
	a.uid = 0
	a.source = ""
	a.nav = NavData{}
	view := a.viewLocked()
	a.jar.Reset()
	a.mu.Unlock()

	err := a.store.Delete()

	if err != nil {
		return view, fmt.Errorf("登录状态已清除，但本地会话删除失败")
	}
	return view, nil
}

func (a *AuthManager) completeLogin(ctx context.Context, generation uint64) (AuthView, error) {
	nav, err := a.fetchNav(ctx, generation)
	if err != nil || !nav.IsLogin {
		if errors.Is(err, errAuthTemporary) {
			return a.updatePoll(generation, QrPhaseError, "登录确认暂时失败，请检查网络后重试", false)
		}
		return a.updatePoll(generation, QrPhaseError, "登录确认未通过，请重新扫码", true)
	}
	if !a.isGeneration(generation) {
		return a.AuthStatus(), nil
	}

	now := a.now().UTC()
	session := StoredSession{
		Version:         1,
		Uname:           safeText(nav.Uname, 80),
		UID:             nav.UID,
		LoggedInAt:      now.Format(time.RFC3339),
		LastValidatedAt: now.Format(time.RFC3339),
	}

	a.mu.Lock()
	if generation != a.generation {
		a.mu.Unlock()
		return a.viewLocked(), nil
	}
	session.Cookies = collectSessionCookies(a.jar)
	a.mu.Unlock()

	saveErr := a.store.Save(session)

	a.mu.Lock()
	defer a.mu.Unlock()
	if generation != a.generation {
		return a.viewLocked(), nil
	}
	a.phase = QrPhaseSuccess
	a.message = "登录成功"
	if saveErr != nil {
		a.message = "登录成功，但本地会话未能安全保存"
	}
	a.uname = session.Uname
	a.uid = session.UID
	a.source = "qr"
	a.nav = nav
	a.pollKey = ""
	a.pollCount = 0
	a.qrImage = ""
	a.expiresAt = time.Time{}
	return a.viewLocked(), nil
}

func (a *AuthManager) fetchNav(ctx context.Context, generation uint64) (NavData, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.endpoints.Nav, nil)
	if err != nil {
		return NavData{}, fmt.Errorf("%w: %v", errAuthTemporary, err)
	}
	req.Header.Set("User-Agent", browserUserAgent())
	req.Header.Set("Referer", "https://www.bilibili.com/")
	resp, err := a.clientFor(generation).Do(req)
	if err != nil {
		return NavData{}, fmt.Errorf("%w: %v", errAuthTemporary, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return NavData{}, fmt.Errorf("%w: nav status %d", errAuthSessionInvalid, resp.StatusCode)
		}
		return NavData{}, fmt.Errorf("%w: nav status %d", errAuthTemporary, resp.StatusCode)
	}
	var payload navResponse
	if err := decodeLimitedJSON(resp.Body, &payload); err != nil {
		return NavData{}, fmt.Errorf("%w: %v", errAuthTemporary, err)
	}
	if payload.Code == -101 || (payload.Code == 0 && !payload.Data.IsLogin) {
		return NavData{}, errAuthSessionInvalid
	}
	if payload.Code != 0 {
		return NavData{}, fmt.Errorf("%w: nav code %d", errAuthTemporary, payload.Code)
	}
	if !payload.Data.IsLogin || payload.Data.Mid <= 0 {
		return NavData{}, errAuthSessionInvalid
	}
	return NavData{
		IsLogin: true,
		UID:     payload.Data.Mid,
		Uname:   safeText(payload.Data.Uname, 80),
		ImgURL:  payload.Data.WbiImg.ImgURL,
		SubURL:  payload.Data.WbiImg.SubURL,
	}, nil
}

// RefreshNav 在长连接跨日重连等场景下重新拉取 WBI 密钥与账号状态并同步内存 NavData。
func (a *AuthManager) RefreshNav(ctx context.Context) (NavData, error) {
	a.mu.RLock()
	gen := a.generation
	phase := a.phase
	a.mu.RUnlock()
	if phase != QrPhaseSuccess {
		return NavData{}, fmt.Errorf("未处于已登录状态")
	}
	nav, err := a.fetchNav(ctx, gen)
	if err != nil {
		return NavData{}, err
	}
	a.mu.Lock()
	if a.generation == gen {
		a.nav = nav
		if nav.Uname != "" {
			a.uname = nav.Uname
		}
	}
	a.mu.Unlock()
	return nav, nil
}

func (a *AuthManager) restoreEnvironment(ctx context.Context, generation uint64) AuthView {
	sessdata := strings.TrimSpace(a.getenv("BILI_SESSDATA"))
	if sessdata == "" {
		a.mu.Lock()
		defer a.mu.Unlock()
		if generation != a.generation {
			return a.viewLocked()
		}
		a.phase = QrPhaseIdle
		a.message = "尚未登录"
		a.source = ""
		a.uname = ""
		a.uid = 0
		a.nav = NavData{}
		return a.viewLocked()
	}

	a.mu.Lock()
	if generation != a.generation {
		view := a.viewLocked()
		a.mu.Unlock()
		return view
	}
	a.jar.Reset()
	setCookieForHost(a.jar, "api.bilibili.com", "SESSDATA", sessdata)
	setCookieForHost(a.jar, "live.bilibili.com", "SESSDATA", sessdata)
	if navURL, err := url.Parse(a.endpoints.Nav); err == nil && navURL.Hostname() != "" {
		setCookieForHost(a.jar, navURL.Hostname(), "SESSDATA", sessdata)
	}
	a.mu.Unlock()

	nav, err := a.fetchNav(ctx, generation)

	a.mu.Lock()
	defer a.mu.Unlock()
	if generation != a.generation {
		return a.viewLocked()
	}
	a.qrImage = ""
	a.pollKey = ""
	a.pollCount = 0
	a.expiresAt = time.Time{}
	if err != nil || !nav.IsLogin {
		if errors.Is(err, errAuthSessionInvalid) || (err == nil && !nav.IsLogin) {
			a.jar.Reset()
			a.phase = QrPhaseExpired
			a.message = "环境变量中的 B站会话无效"
		} else {
			a.phase = QrPhaseError
			a.message = "环境变量中的 B站会话暂时无法校验，请检查网络后重试"
		}
		a.uname = ""
		a.uid = 0
		a.source = "environment"
		a.nav = NavData{}
		return a.viewLocked()
	}
	a.phase = QrPhaseSuccess
	a.message = "已使用只读环境会话"
	a.uname = safeText(nav.Uname, 80)
	a.uid = nav.UID
	a.source = "environment"
	a.nav = nav
	return a.viewLocked()
}

func (a *AuthManager) populateSessionCookies(generation uint64, cookies []SessionCookie) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if generation != a.generation {
		return false
	}
	a.jar.Reset()
	setSessionCookies(a.jar, cookies)
	return true
}

func (a *AuthManager) deleteSessionIfCurrent(generation uint64) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if generation != a.generation {
		return false
	}
	_ = a.store.Delete()
	return true
}

func (a *AuthManager) handleCorruptSession(generation uint64) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if generation != a.generation {
		return false
	}
	if quarantiner, ok := a.store.(interface {
		QuarantineCorrupt() (string, error)
	}); ok {
		_, _ = quarantiner.QuarantineCorrupt()
	} else {
		_ = a.store.Delete()
	}
	return true
}

func (a *AuthManager) invalidateSession(generation uint64) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if generation != a.generation {
		return false
	}
	a.jar.Reset()
	_ = a.store.Delete()
	return true
}

func (a *AuthManager) setLoginCookies(generation uint64, rawURL string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if generation != a.generation {
		return false
	}
	setCookiesFromLoginURL(a.jar, rawURL)
	return true
}

func (a *AuthManager) clientFor(generation uint64) *http.Client {
	client := *a.client
	client.Jar = generationJar{manager: a, generation: generation}
	return &client
}

func (a *AuthManager) updatePoll(
	generation uint64,
	phase QrLoginPhase,
	message string,
	invalidate bool,
) (AuthView, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if generation != a.generation {
		return a.viewLocked(), nil
	}
	a.phase = phase
	a.message = message
	if invalidate {
		a.generation++
		a.pollKey = ""
		a.pollCount = 0
		a.expiresAt = time.Time{}
	}
	return a.viewLocked(), nil
}

func (a *AuthManager) fail(generation uint64, message string) (AuthView, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if generation != a.generation {
		return a.viewLocked(), nil
	}
	a.phase = QrPhaseError
	a.message = safeText(message, 120)
	a.qrImage = ""
	a.pollKey = ""
	a.pollCount = 0
	a.expiresAt = time.Time{}
	return a.viewLocked(), fmt.Errorf("%s", a.message)
}

func (a *AuthManager) viewLocked() AuthView {
	expiresAt := ""
	if !a.expiresAt.IsZero() {
		expiresAt = a.expiresAt.UTC().Format(time.RFC3339)
	}
	return AuthView{
		Phase:     a.phase,
		QrImage:   a.qrImage,
		Message:   a.message,
		Uname:     a.uname,
		UID:       a.uid,
		ExpiresAt: expiresAt,
	}
}

func (a *AuthManager) isGeneration(generation uint64) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return generation == a.generation
}

type resettableJar struct {
	mu  sync.RWMutex
	jar http.CookieJar
}

// generationJar prevents a response from an obsolete login operation from
// writing cookies into the live jar after logout or a newer QR login starts.
type generationJar struct {
	manager    *AuthManager
	generation uint64
}

func (j generationJar) Cookies(u *url.URL) []*http.Cookie {
	j.manager.mu.RLock()
	defer j.manager.mu.RUnlock()
	if j.generation != j.manager.generation {
		return nil
	}
	return j.manager.jar.Cookies(u)
}

func (j generationJar) SetCookies(u *url.URL, cookies []*http.Cookie) {
	j.manager.mu.Lock()
	defer j.manager.mu.Unlock()
	if j.generation != j.manager.generation {
		return
	}
	j.manager.jar.SetCookies(u, cookies)
}

func (j *resettableJar) Cookies(u *url.URL) []*http.Cookie {
	j.mu.RLock()
	defer j.mu.RUnlock()
	if j.jar == nil {
		return nil
	}
	return j.jar.Cookies(u)
}

func (j *resettableJar) SetCookies(u *url.URL, cookies []*http.Cookie) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.jar != nil {
		j.jar.SetCookies(u, cookies)
	}
}

func (j *resettableJar) Reset() {
	j.mu.Lock()
	defer j.mu.Unlock()
	jar, _ := cookiejar.New(nil)
	j.jar = jar
}

func collectSessionCookies(jar http.CookieJar) []SessionCookie {
	hosts := []string{
		"https://api.bilibili.com/",
		"https://passport.bilibili.com/",
		"https://www.bilibili.com/",
		"https://live.bilibili.com/",
	}
	var out []SessionCookie
	seen := map[string]bool{}
	for _, raw := range hosts {
		parsed, _ := url.Parse(raw)
		for _, cookie := range jar.Cookies(parsed) {
			key := parsed.Hostname() + "\x00" + cookie.Name + "\x00" + cookie.Value
			if cookie.Name == "" || cookie.Value == "" || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, SessionCookie{
				Host:     parsed.Hostname(),
				Name:     cookie.Name,
				Value:    cookie.Value,
				Path:     cookie.Path,
				Secure:   cookie.Secure,
				HttpOnly: cookie.HttpOnly,
			})
		}
	}
	return out
}

func setSessionCookies(jar http.CookieJar, cookies []SessionCookie) {
	for _, cookie := range cookies {
		if cookie.Host == "" || cookie.Name == "" {
			continue
		}
		setCookieForHost(jar, cookie.Host, cookie.Name, cookie.Value)
	}
}

func setCookieForHost(jar http.CookieJar, host, name, value string) {
	parsed, err := url.Parse("https://" + host + "/")
	if err != nil {
		return
	}
	jar.SetCookies(parsed, []*http.Cookie{{
		Name:     name,
		Value:    value,
		Path:     "/",
		Secure:   true,
		HttpOnly: true,
	}})
}

func setCookiesFromLoginURL(jar http.CookieJar, raw string) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return
	}
	for _, host := range []string{"api.bilibili.com", "live.bilibili.com"} {
		for _, key := range []string{"SESSDATA", "bili_jct", "DedeUserID", "DedeUserID__ckMd5"} {
			if value := parsed.Query().Get(key); value != "" {
				setCookieForHost(jar, host, key, value)
			}
		}
	}
}

func decodeLimitedJSON(reader io.Reader, target any) error {
	limited := io.LimitReader(reader, maxAuthResponse+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return err
	}
	if len(data) > maxAuthResponse {
		return errors.New("response too large")
	}
	return json.Unmarshal(data, target)
}

func safeText(value string, limit int) string {
	value = strings.TrimSpace(strings.ToValidUTF8(value, ""))
	if limit > 0 && len(value) > limit {
		cut := limit
		for cut > 0 && (value[cut]&0xc0) == 0x80 {
			cut--
		}
		value = value[:cut]
	}
	return value
}

func browserUserAgent() string {
	return "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 " +
		"(KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
}
