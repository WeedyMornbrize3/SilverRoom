// internal/service/getMeta/source_auth.go
//
// 两个数据源（Bangumi / Hikarinagi）的授权凭据与令牌存取。
//
// 设计口径（用户 2026-12-22 拍板）：
//   - 凭据与令牌存 app_settings：sources.auth.bangumi / sources.auth.hikarinagi，
//     整份 JSON 写入，不新增数据库表；
//   - clientSecret / accessToken / refreshToken / idToken 落库前用 Windows DPAPI（当前用户）
//     加密，值为 "dpapi:<base64>"；没有该前缀的旧明文数据仍可读取；
//   - 两个来源都走 OAuth 2.0 授权码（用户级令牌）：Bangumi 用本机回环 http://127.0.0.1:47820/callback，
//     Hikarinagi 用自定义协议 silverroom://callback（代码两种回调形态都支持）；
//   - Hikarinagi：OIDC 授权码 + PKCE（S256 必填），公共客户端（无 client_secret），
//     默认 scope = openid profile offline_access catalog:full（带 offline_access 时必须 prompt=consent）；
//     access_token 1 小时，refresh_token 每次刷新轮换；
//   - Bangumi：OAuth 2.0 授权码 + refresh_token；未登录时公开接口仍可匿名读取（NSFW 受限）；
//   - 本文件导出给 SettingsService（授权状态 / 保存 / 登出 / 换令牌）与适配器共用。
//
// 【更换 Hikarinagi 应用时改这里】
//   - HikarinagiPublicClientID：公共客户端 client_id（当前是测试应用 hkn_GgvUt6hQBr82ubbi）
//   - HikarinagiRedirectURI / BangumiRedirectURI：各自控制台登记的回调地址（必须逐字符一致）
//   - HikarinagiDefaultScope：申请的权限范围（控制台必须先勾选同样的 scope）
//
// 详见 PROJECT_CONTEXT.md「OAuth 与数据源授权」。
package getmeta

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"SilverRoom/internal/database"
)

const (
	// HikarinagiRedirectURI 是 Hikarinagi 控制台登记的回调地址（Windows 自定义协议）。
	HikarinagiRedirectURI = "silverroom://callback"
	// BangumiRedirectURI 是 bgm.tv 应用设置里登记的回调地址（本机回环 HTTP）。
	// 两个来源各自控制台登记的地址不同，所以分开两个常量；代码同时支持两种回调形态。
	BangumiRedirectURI = "http://127.0.0.1:47820/callback"
	// OAuthRedirectURI 仅作兼容别名（旧代码/测试引用）；实际按来源用 RedirectURIForSource。
	OAuthRedirectURI = HikarinagiRedirectURI
	// HikarinagiPublicClientID 是 Hikarinagi 公共客户端 client_id。
	// client_id 是公开标识、不是密钥；当前为测试应用 hkn_GgvUt6hQBr82ubbi，
	// 将来在控制台更换应用时只改这里（并同步检查 HikarinagiRedirectURI / HikarinagiDefaultScope）。
	HikarinagiPublicClientID = "hkn_GgvUt6hQBr82ubbi"
	// HikarinagiDefaultScope 是用户 2026-12-22 选定的用户级权限范围。
	// openid + profile：签发 ID token 并带昵称/头像；offline_access：签发 refresh_token（必须配 prompt=consent）；
	// catalog:full：读取目录（含 NSFW / 乙女向，受用户账号内容偏好上限）。
	HikarinagiDefaultScope = "openid profile offline_access catalog:full"
	// sourceAuthResponseLimit 是令牌端点响应体上限（令牌响应很小，给 8MB 足够）。
	sourceAuthResponseLimit = 8 << 20
	// sourceAuthExpiryMargin 是令牌过期提前量：快过期就当作已过期，提前换取/刷新。
	sourceAuthExpiryMargin = 60 * time.Second
	// sourceAuthUserAgent 是 Bangumi 要求的 User-Agent（官方要求带开发者 ID、应用名与项目主页）。
	sourceAuthUserAgent = "WeedyMornbrize3/SilverRoom/1.0 (Windows) (https://github.com/WeedyMornbrize3/WeedyBox)"
	// sourceAuthTimeout 是换取/刷新令牌的 HTTP 超时。
	sourceAuthTimeout = 20 * time.Second
	// secretDPAPIPrefix 标记 DPAPI 加密存储的字段值。
	secretDPAPIPrefix = "dpapi:"
)

// 授权 / 接口地址（包级变量：单测用 httptest 覆盖，生产用官方地址）。
var (
	BangumiAPIBase           = "https://api.bgm.tv/v0"
	BangumiOAuthAuthorizeURL = "https://bgm.tv/oauth/authorize"
	BangumiOAuthTokenURL     = "https://bgm.tv/oauth/access_token"
	HikarinagiAPIBase        = "https://api.hikarinagi.org/v3"
	HikarinagiAuthorizeURL   = "https://id.hikarinagi.org/oidc/auth"
	HikarinagiTokenURL       = "https://id.hikarinagi.org/oidc/token"
	HikarinagiRevokeURL      = "https://id.hikarinagi.org/oidc/token/revocation"
)

// SourceAuthConfig 是 sources.auth.<source> 存的 JSON 形状。
// 敏感字段（ClientSecret / AccessToken / RefreshToken / IDToken）在落库前由 DPAPI 加密。
type SourceAuthConfig struct {
	ClientID      string `json:"clientId,omitempty"`
	ClientSecret  string `json:"clientSecret,omitempty"`
	Scope         string `json:"scope,omitempty"`
	AccessToken   string `json:"accessToken,omitempty"`
	RefreshToken  string `json:"refreshToken,omitempty"`
	IDToken       string `json:"idToken,omitempty"`
	ExpiresAt     string `json:"expiresAt,omitempty"` // RFC3339
	UserID        string `json:"userId,omitempty"`
	AccountName   string `json:"accountName,omitempty"`
	AccountAvatar string `json:"accountAvatar,omitempty"`
	RedirectURI   string `json:"redirectUri,omitempty"`
}

// SourceAuthSettingKey 返回来源对应的 app_settings 键：
//
//	"sources.auth." + 小写来源名
func SourceAuthSettingKey(source string) string {
	return "sources.auth." + strings.ToLower(strings.TrimSpace(source))
}

// NormalizeAuthSource 归一化来源名（去空白 + 小写）。
func NormalizeAuthSource(source string) string {
	return strings.ToLower(strings.TrimSpace(source))
}

// RedirectURIForSource 返回某个来源在控制台登记的回调地址：
//   - Bangumi：http://127.0.0.1:47820/callback（本机回环）
//   - Hikarinagi：silverroom://callback（自定义协议）
func RedirectURIForSource(source string) string {
	switch NormalizeAuthSource(source) {
	case database.SourceBangumi:
		return BangumiRedirectURI
	case database.SourceHikarinagi:
		return HikarinagiRedirectURI
	default:
		return ""
	}
}

// protectAuthConfig 返回敏感字段已加密的配置副本（不修改入参）。
func protectAuthConfig(cfg SourceAuthConfig) (SourceAuthConfig, error) {
	var err error
	if cfg.ClientSecret, err = protectSecret(cfg.ClientSecret); err != nil {
		return cfg, fmt.Errorf("加密 clientSecret 失败: %w", err)
	}
	if cfg.AccessToken, err = protectSecret(cfg.AccessToken); err != nil {
		return cfg, fmt.Errorf("加密 accessToken 失败: %w", err)
	}
	if cfg.RefreshToken, err = protectSecret(cfg.RefreshToken); err != nil {
		return cfg, fmt.Errorf("加密 refreshToken 失败: %w", err)
	}
	if cfg.IDToken, err = protectSecret(cfg.IDToken); err != nil {
		return cfg, fmt.Errorf("加密 idToken 失败: %w", err)
	}
	return cfg, nil
}

// unprotectAuthConfig 把敏感字段解密回明文（旧明文值没有 dpapi: 前缀，原样返回）。
func unprotectAuthConfig(cfg SourceAuthConfig) (SourceAuthConfig, error) {
	var err error
	if cfg.ClientSecret, err = unprotectSecret(cfg.ClientSecret); err != nil {
		return cfg, fmt.Errorf("解密 clientSecret 失败: %w", err)
	}
	if cfg.AccessToken, err = unprotectSecret(cfg.AccessToken); err != nil {
		return cfg, fmt.Errorf("解密 accessToken 失败: %w", err)
	}
	if cfg.RefreshToken, err = unprotectSecret(cfg.RefreshToken); err != nil {
		return cfg, fmt.Errorf("解密 refreshToken 失败: %w", err)
	}
	if cfg.IDToken, err = unprotectSecret(cfg.IDToken); err != nil {
		return cfg, fmt.Errorf("解密 idToken 失败: %w", err)
	}
	return cfg, nil
}

// protectSecret 加密单个敏感字段；空串原样返回，已加密（带 dpapi: 前缀）不重复加密。
func protectSecret(plain string) (string, error) {
	if plain == "" || strings.HasPrefix(plain, secretDPAPIPrefix) {
		return plain, nil
	}
	enc, err := dpapiProtectBytes([]byte(plain))
	if err != nil {
		return "", err
	}
	return secretDPAPIPrefix + base64.StdEncoding.EncodeToString(enc), nil
}

// unprotectSecret 解密单个敏感字段；没有 dpapi: 前缀的旧明文原样返回。
func unprotectSecret(stored string) (string, error) {
	if stored == "" || !strings.HasPrefix(stored, secretDPAPIPrefix) {
		return stored, nil
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, secretDPAPIPrefix))
	if err != nil {
		return "", fmt.Errorf("密文格式损坏: %w", err)
	}
	plain, err := dpapiUnprotectBytes(raw)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// LoadSourceAuthConfig 读取一个来源的授权配置；不存在返回零值配置（不报错）。
func LoadSourceAuthConfig(ctx context.Context, db *database.SQLiteService, source string) (SourceAuthConfig, error) {
	var cfg SourceAuthConfig
	source = NormalizeAuthSource(source)
	if source == "" {
		return cfg, errors.New("数据源名称为空")
	}
	if db == nil {
		return cfg, nil
	}
	raw, err := db.GetSetting(ctx, SourceAuthSettingKey(source))
	if err != nil {
		return cfg, fmt.Errorf("读取 %s 授权配置失败: %w", source, err)
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return cfg, nil
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return SourceAuthConfig{}, fmt.Errorf("%s 已保存的授权配置损坏: %w", source, err)
	}
	plain, err := unprotectAuthConfig(cfg)
	if err != nil {
		return SourceAuthConfig{}, fmt.Errorf("%s 已保存的授权凭据无法解密（可能更换了 Windows 用户或电脑），请重新配置授权: %w", source, err)
	}
	return plain, nil
}

// SaveSourceAuthConfig 把敏感字段加密后整份写入 app_settings。
func SaveSourceAuthConfig(ctx context.Context, db *database.SQLiteService, source string, cfg SourceAuthConfig) error {
	source = NormalizeAuthSource(source)
	if source == "" {
		return errors.New("数据源名称为空")
	}
	if db == nil {
		return errors.New("数据库未就绪")
	}
	wire, err := protectAuthConfig(cfg)
	if err != nil {
		return fmt.Errorf("加密 %s 授权配置失败: %w", source, err)
	}
	blob, err := json.Marshal(wire)
	if err != nil {
		return fmt.Errorf("序列化 %s 授权配置失败: %w", source, err)
	}
	if err := db.SetSetting(ctx, SourceAuthSettingKey(source), string(blob)); err != nil {
		return fmt.Errorf("保存 %s 授权配置失败: %w", source, err)
	}
	return nil
}

// ParseAuthExpiry 解析 RFC3339 的过期时间；空串或格式错误返回零值。
func ParseAuthExpiry(value string) time.Time {
	text := strings.TrimSpace(value)
	if text == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return time.Time{}
	}
	return t
}

// authTokenValid 判断 access_token 是否还在有效期内（带提前量）。
func authTokenValid(accessToken, expiresAt string) bool {
	if strings.TrimSpace(accessToken) == "" {
		return false
	}
	expiry := ParseAuthExpiry(expiresAt)
	if expiry.IsZero() {
		return false
	}
	return time.Now().Add(sourceAuthExpiryMargin).Before(expiry)
}

// AuthTokenExpired 返回 access_token 是否已过期（给 SettingsService 展示用）：
// 没有令牌也算过期（即未授权）。
func AuthTokenExpired(cfg SourceAuthConfig) bool {
	return !authTokenValid(cfg.AccessToken, cfg.ExpiresAt)
}

// authHTTPClient 兜底：传 nil 就用 20s 超时的默认客户端。
func authHTTPClient(client *http.Client) *http.Client {
	if client != nil {
		return client
	}
	return newMetaHTTPClient(sourceAuthTimeout)
}

// readAuthBody 读取响应体并限制大小。
func readAuthBody(resp *http.Response) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(resp.Body, sourceAuthResponseLimit+1))
	if err != nil {
		return nil, fmt.Errorf("读取响应失败: %w", err)
	}
	if len(body) > sourceAuthResponseLimit {
		return nil, fmt.Errorf("响应数据超过 %d 字节上限", sourceAuthResponseLimit)
	}
	return body, nil
}

// bodyExcerpt 截取响应体片段用于错误信息（最多 240 字符，去掉首尾空白）。
func bodyExcerpt(body []byte, max int) string {
	if max <= 0 {
		max = 240
	}
	text := strings.TrimSpace(string(body))
	runes := []rune(text)
	if len(runes) > max {
		return string(runes[:max]) + "…"
	}
	return text
}

// ===== 通用：令牌端点错误 =====

// sourceTokenHTTPError 保留令牌端点的 HTTP 状态与 OAuth 错误码，
// 方便区分「令牌被撤销/失效（该清登录态）」与「网络/服务暂时不可用（保留令牌稍后重试）」。
type sourceTokenHTTPError struct {
	status  int
	code    string
	detail  string
	message string
}

func (e *sourceTokenHTTPError) Error() string { return e.message }

// tokenErrorIsInvalid 判断是否为授权已失效类错误（需要重新登录）。
func tokenErrorIsInvalid(err error) bool {
	var te *sourceTokenHTTPError
	if !errors.As(err, &te) {
		return false
	}
	if te.status != http.StatusBadRequest && te.status != http.StatusUnauthorized && te.status != http.StatusForbidden {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(te.code)) {
	case "invalid_grant", "invalid_token", "unauthorized_client", "invalid_client", "access_denied":
		return true
	}
	return te.status == http.StatusUnauthorized
}

// ===== Hikarinagi：用户级 OAuth（OIDC 授权码 + PKCE，公共客户端） =====

// hikarinagiTokenResponse 兼容 OIDC 令牌响应与错误响应。
type hikarinagiTokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
	Scope        string `json:"scope"`
	Error        string `json:"error"`
	ErrorDesc    string `json:"error_description"`
}

// GeneratePKCE 生成 Hikarinagi 要求的 PKCE 参数：
//
//	code_verifier  = 32 字节随机数的 base64url（无填充）
//	code_challenge = base64url(SHA256(code_verifier))（S256）
func GeneratePKCE() (verifier, challenge string, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("生成 PKCE 随机串失败: %w", err)
	}
	verifier = base64.RawURLEncoding.EncodeToString(buf)
	sum := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(sum[:])
	return verifier, challenge, nil
}

// BuildHikarinagiAuthorizeURL 拼出 Hikarinagi ID 授权页地址。
// 申请 offline_access 时必须带 prompt=consent（否则不会签发 refresh_token）。
func BuildHikarinagiAuthorizeURL(clientID, redirectURI, scope, state, nonce, codeChallenge string) string {
	q := url.Values{}
	q.Set("response_type", "code")
	q.Set("client_id", strings.TrimSpace(clientID))
	q.Set("redirect_uri", redirectURI)
	q.Set("scope", scope)
	if strings.Contains(scope, "offline_access") {
		q.Set("prompt", "consent")
	}
	q.Set("state", state)
	if strings.TrimSpace(nonce) != "" {
		q.Set("nonce", nonce)
	}
	q.Set("code_challenge", codeChallenge)
	q.Set("code_challenge_method", "S256")
	return HikarinagiAuthorizeURL + "?" + q.Encode()
}

// HikarinagiIDTokenClaims 是 ID token 载荷里我们关心的字段（标准 OIDC 声明）。
type HikarinagiIDTokenClaims struct {
	Sub               string `json:"sub"`
	Name              string `json:"name"`
	Nickname          string `json:"nickname"`
	PreferredUsername string `json:"preferred_username"`
	Picture           string `json:"picture"`
	Nonce             string `json:"nonce"`
}

// ParseHikarinagiIDToken 解析 ID token 载荷（仅用于展示账号信息与校验 nonce；
// 令牌是经 TLS 从令牌端点直接拿到的，这里不额外做 JWKS 验签）。
func ParseHikarinagiIDToken(idToken string) (HikarinagiIDTokenClaims, error) {
	var claims HikarinagiIDTokenClaims
	idToken = strings.TrimSpace(idToken)
	if idToken == "" {
		return claims, errors.New("Hikarinagi ID token 为空")
	}
	parts := strings.Split(idToken, ".")
	if len(parts) < 2 {
		return claims, errors.New("Hikarinagi ID token 格式不正确")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return claims, fmt.Errorf("解析 Hikarinagi ID token 失败: %w", err)
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return claims, fmt.Errorf("解析 Hikarinagi ID token 声明失败: %w", err)
	}
	return claims, nil
}

// hikarinagiAccountFromClaims 取展示用昵称（nickname → name → preferred_username → sub）与头像 URL。
func hikarinagiAccountFromClaims(claims HikarinagiIDTokenClaims) (name, avatar string) {
	for _, candidate := range []string{claims.Nickname, claims.Name, claims.PreferredUsername, claims.Sub} {
		if text := strings.TrimSpace(candidate); text != "" {
			name = text
			break
		}
	}
	return name, strings.TrimSpace(claims.Picture)
}

func hikarinagiExpiresAt(expiresIn int) string {
	if expiresIn <= 0 {
		expiresIn = 3600
	}
	return time.Now().Add(time.Duration(expiresIn) * time.Second).Format(time.RFC3339)
}

// hikarinagiTokenRequest 调 Hikarinagi ID 令牌端点（授权码换取 / 刷新共用）。
func hikarinagiTokenRequest(ctx context.Context, client *http.Client, form url.Values, action string) (hikarinagiTokenResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, HikarinagiTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return hikarinagiTokenResponse{}, fmt.Errorf("构造 Hikarinagi %s请求失败: %w", action, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", sourceAuthUserAgent)

	resp, err := authHTTPClient(client).Do(req)
	if err != nil {
		return hikarinagiTokenResponse{}, fmt.Errorf("请求 Hikarinagi 令牌接口失败: %w", err)
	}
	defer resp.Body.Close()
	body, err := readAuthBody(resp)
	if err != nil {
		return hikarinagiTokenResponse{}, fmt.Errorf("读取 Hikarinagi 令牌响应失败: %w", err)
	}
	var parsed hikarinagiTokenResponse
	_ = json.Unmarshal(body, &parsed)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		detail := strings.TrimSpace(parsed.ErrorDesc)
		if detail == "" {
			detail = strings.TrimSpace(parsed.Error)
		}
		if detail == "" {
			detail = bodyExcerpt(body, 240)
		}
		msg := fmt.Sprintf("Hikarinagi %s失败（HTTP %d）：%s", action, resp.StatusCode, detail)
		switch resp.StatusCode {
		case http.StatusUnauthorized:
			msg = fmt.Sprintf("Hikarinagi 令牌换取失败（HTTP 401）：客户端身份不正确，或应用没有该权限。%s", detail)
		case http.StatusForbidden:
			msg = fmt.Sprintf("Hikarinagi 令牌换取失败（HTTP 403）：应用未勾选所需权限，或该操作需要用户授权。%s", detail)
		case http.StatusTooManyRequests:
			msg = fmt.Sprintf("Hikarinagi 令牌接口请求过于频繁（HTTP 429），请稍后再试。%s", detail)
		}
		return parsed, &sourceTokenHTTPError{
			status:  resp.StatusCode,
			code:    strings.TrimSpace(parsed.Error),
			detail:  detail,
			message: msg,
		}
	}
	if strings.TrimSpace(parsed.AccessToken) == "" {
		return parsed, fmt.Errorf("Hikarinagi %s响应缺少 access_token: %s", action, bodyExcerpt(body, 240))
	}
	return parsed, nil
}

// ExchangeHikarinagiCode 用授权码 + PKCE code_verifier 换用户级令牌并落库。
// nonce 是发起授权时生成的随机串，用来校验 ID token 确实属于本次授权。
func ExchangeHikarinagiCode(ctx context.Context, db *database.SQLiteService, client *http.Client, cfg SourceAuthConfig, code, codeVerifier, nonce string) (SourceAuthConfig, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return cfg, errors.New("Hikarinagi 授权码为空")
	}
	if strings.TrimSpace(codeVerifier) == "" {
		return cfg, errors.New("Hikarinagi PKCE code_verifier 为空")
	}
	clientID := HikarinagiEffectiveClientID(HikarinagiPublicClientID)
	// 公共客户端：不带 client_secret，只传 client_id + code_verifier（PKCE）。
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("client_id", clientID)
	form.Set("code", code)
	form.Set("redirect_uri", HikarinagiRedirectURI)
	form.Set("code_verifier", codeVerifier)
	tok, err := hikarinagiTokenRequest(ctx, client, form, "授权码换取令牌")
	if err != nil {
		return cfg, err
	}

	updated := cfg
	updated.ClientID = clientID
	updated.ClientSecret = ""
	updated.RedirectURI = HikarinagiRedirectURI
	updated.Scope = strings.TrimSpace(tok.Scope)
	if updated.Scope == "" {
		updated.Scope = HikarinagiDefaultScope
	}
	updated.AccessToken = strings.TrimSpace(tok.AccessToken)
	updated.ExpiresAt = hikarinagiExpiresAt(tok.ExpiresIn)
	updated.RefreshToken = strings.TrimSpace(tok.RefreshToken)
	updated.IDToken = strings.TrimSpace(tok.IDToken)
	updated.UserID = ""
	updated.AccountName = ""
	updated.AccountAvatar = ""
	if updated.IDToken != "" {
		claims, perr := ParseHikarinagiIDToken(updated.IDToken)
		if perr != nil {
			return cfg, perr
		}
		if strings.TrimSpace(nonce) != "" && claims.Nonce != nonce {
			return cfg, errors.New("Hikarinagi ID token 的 nonce 校验失败，请重试授权")
		}
		updated.UserID = strings.TrimSpace(claims.Sub)
		updated.AccountName, updated.AccountAvatar = hikarinagiAccountFromClaims(claims)
	}
	if db != nil {
		if err := SaveSourceAuthConfig(ctx, db, database.SourceHikarinagi, updated); err != nil {
			return cfg, err
		}
	}
	return updated, nil
}

// RefreshHikarinagiToken 用 refresh_token 刷新访问令牌并落库。
// Hikarinagi 每次刷新都会轮换 refresh_token，必须用响应里的新值覆盖旧值。
func RefreshHikarinagiToken(ctx context.Context, db *database.SQLiteService, client *http.Client, cfg SourceAuthConfig) (SourceAuthConfig, error) {
	refresh := strings.TrimSpace(cfg.RefreshToken)
	if refresh == "" {
		return cfg, errors.New("Hikarinagi 没有可用的刷新令牌，请重新授权登录")
	}
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	clientID := HikarinagiEffectiveClientID(HikarinagiPublicClientID)
	form.Set("client_id", clientID)
	form.Set("refresh_token", refresh)
	tok, err := hikarinagiTokenRequest(ctx, client, form, "刷新令牌")
	if err != nil {
		return cfg, err
	}

	updated := cfg
	updated.ClientID = clientID
	updated.ClientSecret = ""
	updated.RedirectURI = HikarinagiRedirectURI
	updated.AccessToken = strings.TrimSpace(tok.AccessToken)
	updated.ExpiresAt = hikarinagiExpiresAt(tok.ExpiresIn)
	if rotated := strings.TrimSpace(tok.RefreshToken); rotated != "" {
		updated.RefreshToken = rotated
	}
	if scope := strings.TrimSpace(tok.Scope); scope != "" {
		updated.Scope = scope
	}
	if strings.TrimSpace(updated.Scope) == "" {
		updated.Scope = HikarinagiDefaultScope
	}
	if idToken := strings.TrimSpace(tok.IDToken); idToken != "" {
		updated.IDToken = idToken
		if claims, perr := ParseHikarinagiIDToken(idToken); perr == nil {
			if updated.UserID == "" {
				updated.UserID = strings.TrimSpace(claims.Sub)
			}
			if name, avatar := hikarinagiAccountFromClaims(claims); name != "" || avatar != "" {
				updated.AccountName, updated.AccountAvatar = name, avatar
			}
		}
	}
	if db != nil {
		if err := SaveSourceAuthConfig(ctx, db, database.SourceHikarinagi, updated); err != nil {
			return cfg, err
		}
	}
	return updated, nil
}

// HikarinagiHasUserAuth 判断配置里是否已有用户级登录态：
// 必须有 refresh_token，或同时有 access_token + id_token（旧的应用级令牌两者都没有，不算已登录）。
func HikarinagiHasUserAuth(cfg SourceAuthConfig) bool {
	hasAccess := strings.TrimSpace(cfg.AccessToken) != ""
	hasRefresh := strings.TrimSpace(cfg.RefreshToken) != ""
	hasID := strings.TrimSpace(cfg.IDToken) != ""
	return hasRefresh || (hasAccess && hasID)
}

// clearHikarinagiTokens 清掉 Hikarinagi 的令牌与账号信息（保留客户端常量配置）。
func clearHikarinagiTokens(ctx context.Context, db *database.SQLiteService, cfg SourceAuthConfig) error {
	cfg.AccessToken = ""
	cfg.RefreshToken = ""
	cfg.ExpiresAt = ""
	cfg.IDToken = ""
	cfg.UserID = ""
	cfg.AccountName = ""
	cfg.AccountAvatar = ""
	if db == nil {
		return nil
	}
	return SaveSourceAuthConfig(ctx, db, database.SourceHikarinagi, cfg)
}

// EnsureHikarinagiAccessToken 取可用的 Hikarinagi 用户级访问令牌：
//   - 未登录 → 中文错误（提示去设置页点击「授权登录」）；
//   - 令牌未过期 → 直接返回；
//   - 已过期 + 有 refresh_token → 自动刷新并落库（轮换 refresh_token）；
//   - 刷新返回 invalid_grant 等失效错误 → 清掉令牌并提示重新授权；网络错误则保留令牌，下次可重试。
func EnsureHikarinagiAccessToken(ctx context.Context, db *database.SQLiteService, client *http.Client) (string, error) {
	cfg, err := LoadSourceAuthConfig(ctx, db, database.SourceHikarinagi)
	if err != nil {
		return "", err
	}
	if !HikarinagiHasUserAuth(cfg) {
		return "", errors.New("尚未授权 Hikarinagi：请到设置页点击「授权登录」")
	}
	if authTokenValid(cfg.AccessToken, cfg.ExpiresAt) {
		return cfg.AccessToken, nil
	}
	if strings.TrimSpace(cfg.RefreshToken) == "" {
		return "", errors.New("Hikarinagi 登录已过期，请到设置页重新授权")
	}
	refreshed, rerr := RefreshHikarinagiToken(ctx, db, client, cfg)
	if rerr != nil {
		if tokenErrorIsInvalid(rerr) {
			_ = clearHikarinagiTokens(ctx, db, cfg)
			return "", fmt.Errorf("Hikarinagi 登录已失效，请到设置页重新授权：%w", rerr)
		}
		return "", fmt.Errorf("刷新 Hikarinagi 令牌失败: %w", rerr)
	}
	if !authTokenValid(refreshed.AccessToken, refreshed.ExpiresAt) {
		return "", errors.New("Hikarinagi 刷新后仍未获得有效令牌，请到设置页重新授权")
	}
	return refreshed.AccessToken, nil
}

// InvalidateHikarinagiToken 让缓存的 access_token 失效（接口 401 时调用）：
// 只清 accessToken / expiresAt，保留 refresh_token 与账号信息，下次调用会自动刷新。
func InvalidateHikarinagiToken(ctx context.Context, db *database.SQLiteService) error {
	if db == nil {
		return nil
	}
	cfg, err := LoadSourceAuthConfig(ctx, db, database.SourceHikarinagi)
	if err != nil {
		return err
	}
	if cfg.AccessToken == "" && cfg.ExpiresAt == "" {
		return nil
	}
	cfg.AccessToken = ""
	cfg.ExpiresAt = ""
	return SaveSourceAuthConfig(ctx, db, database.SourceHikarinagi, cfg)
}

// RevokeHikarinagiToken 尽力撤销 Hikarinagi 的 refresh/access token（用户主动退出登录时调用）。
func RevokeHikarinagiToken(ctx context.Context, client *http.Client, cfg SourceAuthConfig) error {
	token := strings.TrimSpace(cfg.RefreshToken)
	hint := "refresh_token"
	if token == "" {
		token = strings.TrimSpace(cfg.AccessToken)
		hint = "access_token"
	}
	if token == "" {
		return nil
	}
	form := url.Values{}
	form.Set("token", token)
	form.Set("token_type_hint", hint)
	form.Set("client_id", HikarinagiEffectiveClientID(HikarinagiPublicClientID))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, HikarinagiRevokeURL, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("构造 Hikarinagi 撤销令牌请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", sourceAuthUserAgent)
	resp, err := authHTTPClient(client).Do(req)
	if err != nil {
		return fmt.Errorf("请求 Hikarinagi 撤销令牌接口失败: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Hikarinagi 撤销令牌失败（HTTP %d）", resp.StatusCode)
	}
	return nil
}

// ===== Bangumi：OAuth 2.0 授权码 + refresh_token =====

type bangumiTokenResponse struct {
	AccessToken  string     `json:"access_token"`
	ExpiresIn    int        `json:"expires_in"`
	TokenType    string     `json:"token_type"`
	RefreshToken string     `json:"refresh_token"`
	UserID       flexString `json:"user_id"`
	Error        string     `json:"error"`
	ErrorDesc    string     `json:"error_description"`
}

// flexString 兼容 JSON 里既可能是字符串也可能是数字的字段（例如 Bangumi user_id）。
type flexString string

func (f *flexString) UnmarshalJSON(data []byte) error {
	text := strings.TrimSpace(string(data))
	if text == "" || text == "null" {
		*f = ""
		return nil
	}
	if strings.HasPrefix(text, `"`) {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		*f = flexString(s)
		return nil
	}
	*f = flexString(text)
	return nil
}

// BuildBangumiAuthorizeURL 拼出 bgm.tv 授权页地址（state 防 CSRF）。
func BuildBangumiAuthorizeURL(clientID, redirectURI, state string) string {
	q := url.Values{}
	q.Set("client_id", strings.TrimSpace(clientID))
	q.Set("response_type", "code")
	q.Set("redirect_uri", redirectURI)
	q.Set("state", state)
	return BangumiOAuthAuthorizeURL + "?" + q.Encode()
}

// bangumiTokenRequest 调 Bangumi 的 /oauth/access_token（授权码换取 / 刷新共用）。
func bangumiTokenRequest(ctx context.Context, client *http.Client, form url.Values, action string) (SourceAuthConfig, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, BangumiOAuthTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return SourceAuthConfig{}, fmt.Errorf("构造 Bangumi 令牌请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", sourceAuthUserAgent)
	resp, err := authHTTPClient(client).Do(req)
	if err != nil {
		return SourceAuthConfig{}, fmt.Errorf("请求 Bangumi 令牌接口失败: %w", err)
	}
	defer resp.Body.Close()
	body, err := readAuthBody(resp)
	if err != nil {
		return SourceAuthConfig{}, fmt.Errorf("读取 Bangumi 令牌响应失败: %w", err)
	}
	var parsed bangumiTokenResponse
	_ = json.Unmarshal(body, &parsed)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		detail := strings.TrimSpace(parsed.ErrorDesc)
		if detail == "" {
			detail = strings.TrimSpace(parsed.Error)
		}
		if detail == "" {
			detail = bodyExcerpt(body, 240)
		}
		msg := fmt.Sprintf("Bangumi %s失败（HTTP %d）：%s", action, resp.StatusCode, detail)
		switch resp.StatusCode {
		case http.StatusTooManyRequests:
			msg = fmt.Sprintf("Bangumi 令牌接口请求过于频繁（HTTP 429），请稍后再试。%s", detail)
		}
		return SourceAuthConfig{}, &sourceTokenHTTPError{
			status:  resp.StatusCode,
			code:    strings.TrimSpace(parsed.Error),
			detail:  detail,
			message: msg,
		}
	}
	accessToken := strings.TrimSpace(parsed.AccessToken)
	if accessToken == "" {
		return SourceAuthConfig{}, fmt.Errorf("Bangumi %s响应缺少 access_token: %s", action, bodyExcerpt(body, 240))
	}
	expiresIn := parsed.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 3600 * 24 * 7 // 官方默认约 7 天；响应没给时兜底
	}
	return SourceAuthConfig{
		AccessToken:  accessToken,
		RefreshToken: strings.TrimSpace(parsed.RefreshToken),
		ExpiresAt:    time.Now().Add(time.Duration(expiresIn) * time.Second).Format(time.RFC3339),
		UserID:       strings.TrimSpace(string(parsed.UserID)),
	}, nil
}

// ExchangeBangumiCode 用授权码换令牌，并落库（保留 clientId / clientSecret）。
// 回调地址固定为 BangumiRedirectURI（bgm.tv 应用设置里必须登记同一个）。
func ExchangeBangumiCode(ctx context.Context, db *database.SQLiteService, client *http.Client, cfg SourceAuthConfig, code string) (SourceAuthConfig, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return cfg, errors.New("Bangumi 授权码为空")
	}
	clientID, clientSecret := BangumiEffectiveCredentials(cfg.ClientID, cfg.ClientSecret)
	if clientID == "" || clientSecret == "" {
		return cfg, errors.New("未配置 Bangumi 应用凭据：请在设置页填写 App ID / App Secret，或在本地隐藏文件登记")
	}
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("client_id", clientID)
	form.Set("client_secret", clientSecret)
	form.Set("code", code)
	form.Set("redirect_uri", BangumiRedirectURI)
	token, err := bangumiTokenRequest(ctx, client, form, "授权码换取令牌")
	if err != nil {
		return cfg, err
	}
	cfg.AccessToken = token.AccessToken
	cfg.ExpiresAt = token.ExpiresAt
	if token.RefreshToken != "" {
		cfg.RefreshToken = token.RefreshToken
	}
	if token.UserID != "" {
		cfg.UserID = token.UserID
	}
	cfg.RedirectURI = BangumiRedirectURI
	if db != nil {
		if err := SaveSourceAuthConfig(ctx, db, database.SourceBangumi, cfg); err != nil {
			return cfg, err
		}
	}
	return cfg, nil
}

// RefreshBangumiToken 用 refresh_token 刷新访问令牌并落库。
// 官方文档要求刷新时也带 redirect_uri（与授权请求一致）。
func RefreshBangumiToken(ctx context.Context, db *database.SQLiteService, client *http.Client, cfg SourceAuthConfig) (SourceAuthConfig, error) {
	refresh := strings.TrimSpace(cfg.RefreshToken)
	if refresh == "" {
		return cfg, errors.New("Bangumi 没有可用的刷新令牌，请重新登录授权")
	}
	clientID, clientSecret := BangumiEffectiveCredentials(cfg.ClientID, cfg.ClientSecret)
	if clientID == "" || clientSecret == "" {
		return cfg, errors.New("Bangumi 应用凭据缺失，无法刷新令牌，请重新授权")
	}
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("client_id", clientID)
	form.Set("client_secret", clientSecret)
	form.Set("refresh_token", refresh)
	form.Set("redirect_uri", BangumiRedirectURI)
	token, err := bangumiTokenRequest(ctx, client, form, "刷新令牌")
	if err != nil {
		return cfg, err
	}
	cfg.AccessToken = token.AccessToken
	cfg.ExpiresAt = token.ExpiresAt
	if token.RefreshToken != "" {
		cfg.RefreshToken = token.RefreshToken
	}
	if token.UserID != "" {
		cfg.UserID = token.UserID
	}
	cfg.RedirectURI = BangumiRedirectURI
	if db != nil {
		if err := SaveSourceAuthConfig(ctx, db, database.SourceBangumi, cfg); err != nil {
			return cfg, err
		}
	}
	return cfg, nil
}

// EnsureBangumiAccessToken 取 Bangumi 访问令牌（匿名可用场景）：
//   - 没有 access_token → 返回空串 + nil（走匿名）；
//   - 令牌未过期 → 直接返回；
//   - 已过期且有 refresh_token → 自动刷新并落库，返回新令牌；
//   - 刷新失败 → 返回中文错误（调用方可退回匿名读取）。
func EnsureBangumiAccessToken(ctx context.Context, db *database.SQLiteService, client *http.Client) (string, error) {
	cfg, err := LoadSourceAuthConfig(ctx, db, database.SourceBangumi)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(cfg.AccessToken) == "" {
		return "", nil
	}
	if authTokenValid(cfg.AccessToken, cfg.ExpiresAt) {
		return cfg.AccessToken, nil
	}
	if strings.TrimSpace(cfg.RefreshToken) == "" {
		return "", nil
	}
	refreshed, err := RefreshBangumiToken(ctx, db, client, cfg)
	if err != nil {
		return "", err
	}
	if !authTokenValid(refreshed.AccessToken, refreshed.ExpiresAt) {
		return "", nil
	}
	return refreshed.AccessToken, nil
}

// ===== Bangumi：账号资料（昵称 + 头像） =====

// BangumiProfile 是 GET /v0/me 里展示账号需要的字段。
type BangumiProfile struct {
	UserID   string
	Nickname string
	Avatar   string
}

// FetchBangumiProfile 用用户级访问令牌取当前登录账号的昵称与头像。
func FetchBangumiProfile(ctx context.Context, client *http.Client, accessToken string) (BangumiProfile, error) {
	accessToken = strings.TrimSpace(accessToken)
	if accessToken == "" {
		return BangumiProfile{}, errors.New("Bangumi 访问令牌为空")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, BangumiAPIBase+"/me", nil)
	if err != nil {
		return BangumiProfile{}, fmt.Errorf("构造 Bangumi 用户资料请求失败: %w", err)
	}
	req.Header.Set("User-Agent", sourceAuthUserAgent)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := authHTTPClient(client).Do(req)
	if err != nil {
		return BangumiProfile{}, fmt.Errorf("请求 Bangumi 用户资料失败: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, bangumiMaxResponseBytes+1))
	if err != nil {
		return BangumiProfile{}, fmt.Errorf("读取 Bangumi 用户资料响应失败: %w", err)
	}
	if len(body) > bangumiMaxResponseBytes {
		return BangumiProfile{}, fmt.Errorf("Bangumi 用户资料响应超过 %d 字节上限", bangumiMaxResponseBytes)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return BangumiProfile{}, fmt.Errorf("Bangumi 用户资料接口返回 HTTP %d: %s", resp.StatusCode, bodyExcerpt(body, 240))
	}
	var me struct {
		ID       int    `json:"id"`
		Username string `json:"username"`
		Nickname string `json:"nickname"`
		Avatar   struct {
			Large  string `json:"large"`
			Common string `json:"common"`
			Medium string `json:"medium"`
			Small  string `json:"small"`
			Grid   string `json:"grid"`
		} `json:"avatar"`
	}
	if err := json.Unmarshal(body, &me); err != nil {
		return BangumiProfile{}, fmt.Errorf("解析 Bangumi 用户资料失败: %w", err)
	}
	name := strings.TrimSpace(me.Nickname)
	if name == "" {
		name = strings.TrimSpace(me.Username)
	}
	avatar := firstNonEmptyString(me.Avatar.Medium, me.Avatar.Small, me.Avatar.Large, me.Avatar.Common, me.Avatar.Grid)
	return BangumiProfile{
		UserID:   strconv.Itoa(me.ID),
		Nickname: name,
		Avatar:   avatar,
	}, nil
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if text := strings.TrimSpace(value); text != "" {
			return text
		}
	}
	return ""
}
