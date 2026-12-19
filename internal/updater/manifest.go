package updater

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	CurrentSchemaVersion  = 1
	AppTypeDesktopModular = "desktop-modular"

	ChannelStable = "stable"
	ChannelBeta   = "beta"

	StabilityStable = "stable"
	StabilityBeta   = "beta"
)

// NormalizeChannel 规范化并校验更新通道白名单（仅允许 stable 与 beta；空值归为 stable）。
func NormalizeChannel(raw string) (string, error) {
	ch := strings.ToLower(strings.TrimSpace(raw))
	if ch == "" {
		return ChannelStable, nil
	}
	switch ch {
	case ChannelStable, ChannelBeta:
		return ch, nil
	default:
		return "", fmt.Errorf("不支持的更新通道 %q（仅允许 stable 或 beta）", raw)
	}
}

var (
	appIDPattern    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}[a-z0-9]?$`)
	channelPattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,30}[a-z0-9]?$`)
	filenamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,127}$`)
	sha256Pattern   = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Envelope 是带 Ed25519 签名的清单一级封装。
type Envelope struct {
	KeyID           string `json:"keyId"`
	PayloadBase64   string `json:"payloadBase64"`
	SignatureBase64 string `json:"signatureBase64"`
}

// ManifestPayload 是解码后的 Srelm desktop-modular 清单主体。
type ManifestPayload struct {
	SchemaVersion int                      `json:"schemaVersion"`
	AppID         string                   `json:"appId"`
	DisplayName   string                   `json:"displayName"`
	AppType       string                   `json:"appType"`
	Channel       string                   `json:"channel"`
	GeneratedAt   string                   `json:"generatedAt"`
	Summary       string                   `json:"summary,omitempty"`
	Base          *BaseRelease             `json:"base,omitempty"`
	Plugins       map[string]PluginRelease `json:"plugins,omitempty"`
}

// BaseRelease 描述 Srelm 底座主程序包及可选安装程序。
type BaseRelease struct {
	Version            string          `json:"version"`
	PluginAPIVersion   int             `json:"pluginApiVersion"`
	EventSchemaVersion int             `json:"eventSchemaVersion"`
	AssetID            string          `json:"assetId"`
	Filename           string          `json:"filename"`
	Size               int64           `json:"size"`
	SHA256             string          `json:"sha256"`
	Changelog          string          `json:"changelog,omitempty"`
	FallbackURLs       []string        `json:"fallbackUrls,omitempty"`
	Installer          *InstallerAsset `json:"installer,omitempty"`
	Stability          string          `json:"stability,omitempty"`
	YankedVersions     []string        `json:"yankedVersions,omitempty"`
}

// EffectiveStability 返回归一化后的稳定性标记（缺省为 stable）。
func (b *BaseRelease) EffectiveStability() string {
	if b != nil && strings.TrimSpace(b.Stability) == StabilityBeta {
		return StabilityBeta
	}
	return StabilityStable
}

// IsBeta 判断当前底座条目是否标记为测试版。
func (b *BaseRelease) IsBeta() bool {
	return b != nil && b.EffectiveStability() == StabilityBeta
}

// IsVersionYanked 判断给定本地底座版本是否命中签名清单中的撤回列表。
func (b *BaseRelease) IsVersionYanked(version string) bool {
	if b == nil {
		return false
	}
	return versionMatchesList(version, b.YankedVersions)
}

// InstallerAsset 描述门户页展示的桌面端安装程序（如 Setup.exe）。
type InstallerAsset struct {
	AssetID      string   `json:"assetId"`
	Filename     string   `json:"filename"`
	Size         int64    `json:"size"`
	SHA256       string   `json:"sha256"`
	FallbackURLs []string `json:"fallbackUrls,omitempty"`
}

// PluginRelease 描述独立子进程插件发布包。
type PluginRelease struct {
	DisplayName        string   `json:"displayName"`
	Version            string   `json:"version"`
	PluginAPIVersion   int      `json:"pluginApiVersion"`
	EventSchemaVersion int      `json:"eventSchemaVersion"`
	MinBaseVersion     string   `json:"minBaseVersion"`
	AssetID            string   `json:"assetId"`
	Filename           string   `json:"filename"`
	Size               int64    `json:"size"`
	SHA256             string   `json:"sha256"`
	Changelog          string   `json:"changelog,omitempty"`
	FallbackURLs       []string `json:"fallbackUrls,omitempty"`
	LicenseRequired    bool     `json:"licenseRequired,omitempty"`
	PurchaseURL        string   `json:"purchaseUrl,omitempty"`
	ConsoleURL         string   `json:"consoleUrl,omitempty"`
	Stability          string   `json:"stability,omitempty"`
	YankedVersions     []string `json:"yankedVersions,omitempty"`
}

// EffectiveStability 返回归一化后的稳定性标记（缺省为 stable）。
func (p PluginRelease) EffectiveStability() string {
	if strings.TrimSpace(p.Stability) == StabilityBeta {
		return StabilityBeta
	}
	return StabilityStable
}

// IsBeta 判断当前插件条目是否标记为测试版。
func (p PluginRelease) IsBeta() bool {
	return p.EffectiveStability() == StabilityBeta
}

// IsVersionYanked 判断给定本地插件版本是否命中签名清单中的撤回列表。
func (p PluginRelease) IsVersionYanked(version string) bool {
	return versionMatchesList(version, p.YankedVersions)
}

func versionMatchesList(version string, list []string) bool {
	if len(list) == 0 || strings.TrimSpace(version) == "" {
		return false
	}
	target, err := ParseSemVer(version, true)
	if err != nil {
		return false
	}
	for _, raw := range list {
		yv, err := ParseSemVer(raw, true)
		if err != nil {
			continue
		}
		if target.Compare(yv) == 0 {
			return true
		}
	}
	return false
}

func validateStability(fieldName, s string) error {
	switch strings.TrimSpace(s) {
	case "", StabilityStable, StabilityBeta:
		return nil
	default:
		return fmt.Errorf("%s %q 无效（仅允许 stable 或 beta）", fieldName, s)
	}
}

func validateYankedVersions(fieldName string, list []string) error {
	for _, v := range list {
		if _, err := ParseSemVer(v, false); err != nil {
			return fmt.Errorf("%s 包含无效版本号 %q: %w", fieldName, v, err)
		}
	}
	return nil
}

// AssetSpec 表示下载器统一消费的受保护资产信息。
type AssetSpec struct {
	Target       string
	AssetID      string
	Filename     string
	Size         int64
	SHA256       string
	FallbackURLs []string
}

// AssetSpec 返回底座 ZIP 下载规格。
func (b *BaseRelease) AssetSpec() AssetSpec {
	return AssetSpec{
		Target:       "base",
		AssetID:      b.AssetID,
		Filename:     b.Filename,
		Size:         b.Size,
		SHA256:       b.SHA256,
		FallbackURLs: append([]string(nil), b.FallbackURLs...),
	}
}

// AssetSpec 返回插件 ZIP 下载规格。
func (p PluginRelease) AssetSpec(name string) AssetSpec {
	return AssetSpec{
		Target:       name,
		AssetID:      p.AssetID,
		Filename:     p.Filename,
		Size:         p.Size,
		SHA256:       p.SHA256,
		FallbackURLs: append([]string(nil), p.FallbackURLs...),
	}
}

// DecodeAndVerifyEnvelope 解析签名信封、执行 Fail-Closed Ed25519 验签并校验 Payload。
func DecodeAndVerifyEnvelope(raw []byte, pubKeys map[string]ed25519.PublicKey, expectedAppID ...string) (Envelope, ManifestPayload, error) {
	var env Envelope
	var payload ManifestPayload

	if len(pubKeys) == 0 {
		return env, payload, fmt.Errorf("未提供受信任的 Ed25519 公钥")
	}
	if err := decodeSingleJSON(raw, &env); err != nil {
		return env, payload, fmt.Errorf("解析签名信封失败: %w", err)
	}
	if strings.TrimSpace(env.KeyID) == "" {
		return env, payload, fmt.Errorf("签名信封缺少 keyId")
	}

	payloadBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(env.PayloadBase64))
	if err != nil {
		return env, payload, fmt.Errorf("payloadBase64 解码失败: %w", err)
	}
	sigBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(env.SignatureBase64))
	if err != nil {
		return env, payload, fmt.Errorf("signatureBase64 解码失败: %w", err)
	}

	pub, ok := pubKeys[env.KeyID]
	if !ok {
		return env, payload, fmt.Errorf("未知签名公钥 keyId=%q", env.KeyID)
	}
	if len(pub) != ed25519.PublicKeySize || len(sigBytes) != ed25519.SignatureSize || !ed25519.Verify(pub, payloadBytes, sigBytes) {
		return env, payload, fmt.Errorf("清单 Ed25519 签名验证失败 (keyId=%q)", env.KeyID)
	}

	if err := decodeSingleJSON(payloadBytes, &payload); err != nil {
		return env, payload, fmt.Errorf("解析 payload JSON 失败: %w", err)
	}
	targetAppID := DefaultAppID
	if len(expectedAppID) > 0 && strings.TrimSpace(expectedAppID[0]) != "" {
		targetAppID = strings.TrimSpace(expectedAppID[0])
	}
	if err := payload.ValidateForApp(targetAppID); err != nil {
		return env, payload, err
	}
	return env, payload, nil
}

func decodeSingleJSON(raw []byte, dst any) error {
	clean := bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	dec := json.NewDecoder(bytes.NewReader(clean))
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return fmt.Errorf("JSON 内容包含多余数据")
		}
		return err
	}
	return nil
}

// ValidateSafeFilename 校验文件名是否为单层安全 ASCII 文件名。
func ValidateSafeFilename(name string) error {
	if name == "" || name == "." || name == ".." {
		return fmt.Errorf("文件名不能为空或相对路径")
	}
	if strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("文件名 %q 不允许包含路径分隔符", name)
	}
	if !filenamePattern.MatchString(name) {
		return fmt.Errorf("文件名 %q 必须仅包含 ASCII 字母、数字、点、下划线或连字符", name)
	}
	return nil
}

func validateAssetMeta(assetID, filename string, size int64, sha string, fallbacks []string) error {
	if strings.TrimSpace(assetID) == "" {
		return fmt.Errorf("assetId 不能为空")
	}
	if err := ValidateSafeFilename(filename); err != nil {
		return err
	}
	if size <= 0 {
		return fmt.Errorf("资产 %s 的 size 必须大于 0", assetID)
	}
	if !sha256Pattern.MatchString(sha) {
		return fmt.Errorf("资产 %s 的 sha256 格式无效（需 64 位小写十六进制）", assetID)
	}
	for _, rawURL := range fallbacks {
		u, err := url.Parse(strings.TrimSpace(rawURL))
		if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Host == "" {
			return fmt.Errorf("资产 %s 的 fallbackUrl %q 必须为合法 https:// 地址", assetID, rawURL)
		}
	}
	return nil
}

// Validate 校验 ManifestPayload 完整性与安全约束（默认校验 DefaultAppID）。
func (p *ManifestPayload) Validate() error {
	return p.ValidateForApp(DefaultAppID)
}

// ValidateForApp 按指定的 expectedAppID 校验 ManifestPayload 完整性与安全约束。
func (p *ManifestPayload) ValidateForApp(expectedAppID string) error {
	if strings.TrimSpace(expectedAppID) == "" {
		expectedAppID = DefaultAppID
	}
	if p.SchemaVersion != CurrentSchemaVersion {
		return fmt.Errorf("不支持的 schemaVersion=%d", p.SchemaVersion)
	}
	if !appIDPattern.MatchString(p.AppID) || p.AppID != expectedAppID {
		return fmt.Errorf("appId %q 与预期 %q 不一致", p.AppID, expectedAppID)
	}
	if strings.TrimSpace(p.DisplayName) == "" {
		return fmt.Errorf("displayName 不能为空")
	}
	if p.AppType != AppTypeDesktopModular {
		return fmt.Errorf("appType %q 不受支持，预期为 %q", p.AppType, AppTypeDesktopModular)
	}
	if p.Channel == "" {
		p.Channel = DefaultChannel
	}
	if !channelPattern.MatchString(p.Channel) {
		return fmt.Errorf("channel %q 格式无效", p.Channel)
	}
	if _, err := time.Parse(time.RFC3339, strings.TrimSpace(p.GeneratedAt)); err != nil {
		return fmt.Errorf("generatedAt %q 必须为合法 RFC3339 时间: %w", p.GeneratedAt, err)
	}
	if p.Base == nil && len(p.Plugins) == 0 {
		return fmt.Errorf("desktop-modular 清单至少需包含 base 或 plugins")
	}
	if p.Base != nil {
		if _, err := ParseSemVer(p.Base.Version, false); err != nil {
			return fmt.Errorf("base.version 无效: %w", err)
		}
		if err := validateStability("base.stability", p.Base.Stability); err != nil {
			return err
		}
		if p.Channel == ChannelStable && strings.TrimSpace(p.Base.Stability) == StabilityBeta {
			return fmt.Errorf("stable 频道清单禁止包含 beta 底座版本 %s", p.Base.Version)
		}
		if err := validateYankedVersions("base.yankedVersions", p.Base.YankedVersions); err != nil {
			return err
		}
		if p.Base.PluginAPIVersion <= 0 {
			return fmt.Errorf("base.pluginApiVersion 必须大于 0")
		}
		if p.Base.EventSchemaVersion <= 0 {
			return fmt.Errorf("base.eventSchemaVersion 必须大于 0")
		}
		if err := validateAssetMeta(p.Base.AssetID, p.Base.Filename, p.Base.Size, p.Base.SHA256, p.Base.FallbackURLs); err != nil {
			return fmt.Errorf("base 资产校验失败: %w", err)
		}
		if p.Base.Installer != nil {
			inst := p.Base.Installer
			if err := validateAssetMeta(inst.AssetID, inst.Filename, inst.Size, inst.SHA256, inst.FallbackURLs); err != nil {
				return fmt.Errorf("base.installer 资产校验失败: %w", err)
			}
		}
	}
	for name, pl := range p.Plugins {
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("存在空的插件名称")
		}
		if _, err := ParseSemVer(pl.Version, false); err != nil {
			return fmt.Errorf("插件 %s 版本无效: %w", name, err)
		}
		if err := validateStability(fmt.Sprintf("插件 %s stability", name), pl.Stability); err != nil {
			return err
		}
		if p.Channel == ChannelStable && strings.TrimSpace(pl.Stability) == StabilityBeta {
			return fmt.Errorf("stable 频道清单禁止包含 beta 插件 %s v%s", name, pl.Version)
		}
		if err := validateYankedVersions(fmt.Sprintf("插件 %s yankedVersions", name), pl.YankedVersions); err != nil {
			return err
		}
		if pl.PluginAPIVersion <= 0 {
			return fmt.Errorf("插件 %s pluginApiVersion 必须大于 0", name)
		}
		if pl.EventSchemaVersion <= 0 {
			return fmt.Errorf("插件 %s eventSchemaVersion 必须大于 0", name)
		}
		if strings.TrimSpace(pl.MinBaseVersion) != "" {
			if _, err := ParseSemVer(pl.MinBaseVersion, true); err != nil {
				return fmt.Errorf("插件 %s minBaseVersion 无效: %w", name, err)
			}
		}
		if err := validateAssetMeta(pl.AssetID, pl.Filename, pl.Size, pl.SHA256, pl.FallbackURLs); err != nil {
			return fmt.Errorf("插件 %s 资产校验失败: %w", name, err)
		}
		if err := validateOptionalHTTPURL(fmt.Sprintf("插件 %s purchaseUrl", name), pl.PurchaseURL); err != nil {
			return err
		}
		if err := validateOptionalHTTPURL(fmt.Sprintf("插件 %s consoleUrl", name), pl.ConsoleURL); err != nil {
			return err
		}
	}
	return nil
}

func validateOptionalHTTPURL(fieldName, raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	if strings.ContainsAny(trimmed, " \t\r\n") {
		return fmt.Errorf("%s 不能包含空白字符", fieldName)
	}
	u, err := url.Parse(trimmed)
	if err != nil || !(strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "https")) || strings.TrimSpace(u.Host) == "" {
		return fmt.Errorf("%s %q 必须为合法 http:// 或 https:// 地址", fieldName, raw)
	}
	return nil
}

// minTrustedManifestTime 是签名清单允许的最低历史时间戳基线，
// 防止全新安装首次拉取时遭受极早期历史清单重放冻结攻击。
const minTrustedManifestTime = "2026-01-01T00:00:00Z"

// CheckAntiRollback 校验新清单的 generatedAt 不早于本地已信任的最近清单时间及最低基线时间，防止旧签名清单重放降级。
func CheckAntiRollback(generatedAt, lastGeneratedAt string) error {
	nextTime, err := time.Parse(time.RFC3339, strings.TrimSpace(generatedAt))
	if err != nil {
		return fmt.Errorf("新清单 generatedAt 无效: %w", err)
	}
	if baseline, bErr := time.Parse(time.RFC3339, minTrustedManifestTime); bErr == nil && nextTime.Before(baseline) {
		return fmt.Errorf("检测到清单时间戳过旧（新清单 %s 早于可信基线 %s），已拒绝", generatedAt, minTrustedManifestTime)
	}
	lastTrim := strings.TrimSpace(lastGeneratedAt)
	if lastTrim == "" {
		return nil
	}
	prevTime, err := time.Parse(time.RFC3339, lastTrim)
	if err != nil {
		return fmt.Errorf("本地已信任清单时间戳损坏 (%q)，已拒绝回退校验放行: %w", lastGeneratedAt, err)
	}
	if nextTime.Before(prevTime) {
		return fmt.Errorf("检测到清单时间戳回退（新清单 %s 早于本地已信任清单 %s），已拒绝", generatedAt, lastGeneratedAt)
	}
	return nil
}
