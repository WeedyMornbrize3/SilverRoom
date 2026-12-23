// internal/service/settings_source_auth.go
//
// 数据源授权：Bangumi（OAuth 2.0 授权码）与 Hikarinagi（OIDC 授权码 + PKCE，公共客户端）。
//
// 共同约束：
//   - 都是用户级令牌：打开系统浏览器 → 在官方页面登录授权 → 浏览器跳回
//     自定义协议 silverroom://callback?code=...&state=... → 后端校验 state 后换令牌落库；
//   - 应用已在运行时，浏览器会另起一个 SilverRoom 进程并把回调 URL 作为参数传入；
//     该进程通过本机转发端口把 URL 交给正在等待授权的实例后立即退出（不启用全局单实例，
//     以免影响同时开多个窗口 / MCP 双实例测试）；
//   - 凭据与令牌存 app_settings 的 sources.auth.bangumi / sources.auth.hikarinagi
//     （敏感字段由 getMeta 层用 DPAPI 加密）；
//   - GetSourceAuth 只回状态，绝不返回 clientSecret / access_token / refresh_token；
//   - SaveSourceAuth 只保存不联网；AuthorizeSource 才真正走授权流程；
//   - LogoutSource 清令牌与账号信息、保留 Bangumi 的 clientId / clientSecret。

package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"SilverRoom/internal/applog"
	"SilverRoom/internal/database"
	getmeta "SilverRoom/internal/service/getMeta"
)

// SourceAuthState 是返回给前端的授权状态（不含任何密钥/令牌）。
type SourceAuthState struct {
	Source             string `json:"source"`
	Kind               string `json:"kind"` // none | oauth
	Authorized         bool   `json:"authorized"`
	Account            string `json:"account,omitempty"` // Bangumi/ Hikarinagi 的用户编号
	AccountName        string `json:"accountName,omitempty"`
	AccountAvatar      string `json:"accountAvatar,omitempty"`
	ExpiresAt          string `json:"expiresAt,omitempty"` // RFC3339
	ClientId           string `json:"clientId,omitempty"`
	HasClientSecret    bool   `json:"hasClientSecret"`
	CredentialsBuiltin bool   `json:"credentialsBuiltin"`
	Scope              string `json:"scope,omitempty"`
	RedirectUri        string `json:"redirectUri,omitempty"`
	DocsUrl            string `json:"docsUrl,omitempty"`
	Note               string `json:"note,omitempty"`
	Message            string `json:"message,omitempty"`
}

// SourceAuthRequest 是保存授权配置的入参。
type SourceAuthRequest struct {
	Source       string `json:"source"`
	ClientId     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`    // 空串 = 保留已存的 secret
	Scope        string `json:"scope,omitempty"` // 仅 hikarinagi（固定为默认用户级 scope）
}

// 授权流程的可覆盖配置（单测注入：转发端口 / 浏览器打开 / 超时 / HTTP 客户端 / 协议注册）。
var (
	oauthOpenBrowser      = openExternalURL
	oauthRelayListenAddr  = "127.0.0.1:47820"
	oauthRelayForwardURL  = "http://127.0.0.1:47820/oauth/relay"
	oauthFlowTimeout      = 180 * time.Second
	oauthHTTPClient       *http.Client
	oauthRegisterProtocol = registerOAuthProtocol
)

const (
	oauthRelayPath      = "/oauth/relay"
	oauthCallbackScheme = "silverroom"
	oauthRelayBodyLimit = 8 << 10
)

// ===== 授权状态 / 保存 / 登出 =====

// sourceAuthSourceValid 校验来源是否受支持（仅 bangumi / hikarinagi）。
func sourceAuthSourceValid(source string) bool {
	return source == database.SourceBangumi || source == database.SourceHikarinagi
}

// requireSourceAuthDB 校验 SettingsService 的数据库已就绪。
func (s *SettingsService) requireSourceAuthDB() error {
	if s == nil || s.DB == nil {
		return errors.New("数据库未就绪")
	}
	return nil
}

// GetSourceAuth 返回一个来源的授权状态（合并展示元数据 + 已存配置/令牌，不泄露密钥）。
func (s *SettingsService) GetSourceAuth(ctx context.Context, source string) (SourceAuthState, error) {
	source = getmeta.NormalizeAuthSource(source)
	if source == "" {
		return SourceAuthState{}, errors.New("数据源名称为空")
	}
	if _, ok := getmeta.GetSource(source); !ok {
		return SourceAuthState{}, errors.New("未知的数据源: " + source)
	}
	return s.buildSourceAuthState(ctx, source)
}

// buildSourceAuthState 组装 SourceAuthState。
func (s *SettingsService) buildSourceAuthState(ctx context.Context, source string) (SourceAuthState, error) {
	kind, note, docs := sourceAuthMeta(source)
	state := SourceAuthState{
		Source:  source,
		Kind:    kind,
		DocsUrl: docs,
		Note:    note,
	}
	var cfg getmeta.SourceAuthConfig
	if s != nil && s.DB != nil {
		loaded, err := getmeta.LoadSourceAuthConfig(ctx, s.DB, source)
		if err != nil {
			return state, err
		}
		cfg = loaded
	}
	state.ExpiresAt = strings.TrimSpace(cfg.ExpiresAt)
	state.Account = strings.TrimSpace(cfg.UserID)
	state.AccountName = strings.TrimSpace(cfg.AccountName)
	state.AccountAvatar = strings.TrimSpace(cfg.AccountAvatar)

	switch source {
	case database.SourceBangumi:
		if getmeta.BangumiHasBuiltinCredentials() {
			// 构建内置的 Bangumi 应用凭据（App ID / App Secret 来自被 .gitignore 忽略的本地文件）。
			state.CredentialsBuiltin = true
			state.ClientId = strings.TrimSpace(getmeta.BangumiBuiltinAppID)
			state.HasClientSecret = true
		} else {
			state.ClientId = strings.TrimSpace(cfg.ClientID)
			state.HasClientSecret = strings.TrimSpace(cfg.ClientSecret) != ""
		}
		state.RedirectUri = getmeta.BangumiRedirectURI
		state.Scope = ""
		hasAccess := strings.TrimSpace(cfg.AccessToken) != ""
		hasRefresh := strings.TrimSpace(cfg.RefreshToken) != ""
		valid := !getmeta.AuthTokenExpired(cfg)
		// 登录态判断：有 access_token（未过期，或还有 refresh_token 可续期）即视为已登录。
		state.Authorized = hasAccess && (valid || hasRefresh)
		if state.Authorized && !valid && hasRefresh {
			state.Message = "访问令牌已过期，调用时会自动刷新"
		}
	case database.SourceHikarinagi:
		// 公共客户端：client_id 是内置常量，不是秘密；不需要用户填写 Client ID / Secret。
		state.ClientId = getmeta.HikarinagiEffectiveClientID(getmeta.HikarinagiPublicClientID)
		state.HasClientSecret = false
		state.Scope = getmeta.HikarinagiDefaultScope
		state.RedirectUri = getmeta.HikarinagiRedirectURI
		hasRefresh := strings.TrimSpace(cfg.RefreshToken) != ""
		valid := !getmeta.AuthTokenExpired(cfg)
		// 旧的应用级令牌没有 refreshToken / idToken，不算用户级登录态。
		state.Authorized = getmeta.HikarinagiHasUserAuth(cfg) && (valid || hasRefresh)
		if state.Authorized && !valid && hasRefresh {
			state.Message = "访问令牌已过期，调用时会自动刷新"
		}
	}
	return state, nil
}

// SaveSourceAuth 保存一个来源的授权配置（不联网验证）。
//   - Bangumi：保存 Client ID / Client Secret（Secret 为空串时沿用旧值）；
//   - Hikarinagi：公共客户端，固定写入内置 Client ID 与默认用户级 scope（入参里的凭据字段忽略）。
func (s *SettingsService) SaveSourceAuth(ctx context.Context, req SourceAuthRequest) (SourceAuthState, error) {
	if err := s.requireSourceAuthDB(); err != nil {
		return SourceAuthState{}, err
	}
	source := getmeta.NormalizeAuthSource(req.Source)
	if !sourceAuthSourceValid(source) {
		return SourceAuthState{}, errors.New("仅支持保存 Bangumi 与 Hikarinagi 的授权配置")
	}
	if _, ok := getmeta.GetSource(source); !ok {
		return SourceAuthState{}, errors.New("未知的数据源: " + source)
	}
	cfg, err := getmeta.LoadSourceAuthConfig(ctx, s.DB, source)
	if err != nil {
		// 旧凭据无法解密时允许重新填写保存（例如更换了 Windows 用户/电脑）。
		cfg = getmeta.SourceAuthConfig{}
	}
	switch source {
	case database.SourceHikarinagi:
		cfg.ClientID = getmeta.HikarinagiEffectiveClientID(getmeta.HikarinagiPublicClientID)
		cfg.ClientSecret = ""
		cfg.Scope = getmeta.HikarinagiDefaultScope
		cfg.RedirectURI = getmeta.HikarinagiRedirectURI
	case database.SourceBangumi:
		cfg.ClientID = strings.TrimSpace(req.ClientId)
		if secret := strings.TrimSpace(req.ClientSecret); secret != "" {
			cfg.ClientSecret = secret
		}
		cfg.Scope = ""
		cfg.RedirectURI = getmeta.BangumiRedirectURI
	}
	if err := getmeta.SaveSourceAuthConfig(ctx, s.DB, source, cfg); err != nil {
		return SourceAuthState{}, err
	}
	return s.buildSourceAuthState(ctx, source)
}

// AuthorizeSource 真正执行授权：两个来源都打开系统浏览器走 OAuth 授权码流程，
// 等浏览器通过 silverroom://callback 回到本机后换令牌并落库（超时约 180 秒）。
func (s *SettingsService) AuthorizeSource(ctx context.Context, source string) (SourceAuthState, error) {
	if err := s.requireSourceAuthDB(); err != nil {
		return SourceAuthState{}, err
	}
	source = getmeta.NormalizeAuthSource(source)
	if !sourceAuthSourceValid(source) {
		return SourceAuthState{}, errors.New("仅支持授权 Bangumi 与 Hikarinagi 数据源")
	}
	applog.Info("auth", "开始授权: source=%s", source)
	// 若上一次授权还卡在等待/换令牌，先让它结束并释放监听端口，保证可以立即重试。
	cancelPendingOAuthFlow()
	cfg, err := getmeta.LoadSourceAuthConfig(ctx, s.DB, source)
	if err != nil {
		return SourceAuthState{}, err
	}
	switch source {
	case database.SourceHikarinagi:
		cfg.ClientID = getmeta.HikarinagiEffectiveClientID(getmeta.HikarinagiPublicClientID)
		cfg.ClientSecret = ""
		cfg.Scope = getmeta.HikarinagiDefaultScope
		cfg.RedirectURI = getmeta.HikarinagiRedirectURI
	case database.SourceBangumi:
		clientID, clientSecret := getmeta.BangumiEffectiveCredentials(cfg.ClientID, cfg.ClientSecret)
		if clientID == "" || clientSecret == "" {
			return SourceAuthState{}, errors.New("请先填写 Bangumi 的 Client ID 和 Client Secret 并保存")
		}
		cfg.RedirectURI = getmeta.BangumiRedirectURI
	}
	if _, err := s.runOAuthFlow(ctx, source, cfg); err != nil {
		applog.Warn("auth", "授权失败: source=%s err=%v", source, err)
		return SourceAuthState{}, err
	}
	state, err := s.buildSourceAuthState(ctx, source)
	if err != nil {
		return SourceAuthState{}, err
	}
	state.Authorized = true
	if source == database.SourceHikarinagi {
		state.Message = "Hikarinagi 授权登录成功"
	} else {
		state.Message = "Bangumi 授权登录成功"
	}
	applog.Info("auth", "授权成功: source=%s account=%s", source, state.AccountName)
	return state, nil
}

// CancelAuthorizeSource 取消当前等待中的授权流程并释放本机回调端口，让前端可以立即重试。
func (s *SettingsService) CancelAuthorizeSource(source string) error {
	_ = source
	cancelPendingOAuthFlow()
	applog.Info("auth", "已取消授权流程: source=%s", source)
	return nil
}

// LogoutSource 清掉一个来源的令牌与账号信息：
//   - Hikarinagi：先尽力撤销 refresh/access token，再清本地令牌；
//   - Bangumi：清本地令牌，保留 clientId / clientSecret（下次可直接重新授权或自动刷新）。
func (s *SettingsService) LogoutSource(ctx context.Context, source string) error {
	if err := s.requireSourceAuthDB(); err != nil {
		return err
	}
	source = getmeta.NormalizeAuthSource(source)
	if source == "" {
		return errors.New("数据源名称为空")
	}
	if _, ok := getmeta.GetSource(source); !ok {
		return errors.New("未知的数据源: " + source)
	}
	if !sourceAuthSourceValid(source) {
		// 无需登录的来源没有可清的令牌：直接返回成功。
		return nil
	}
	cfg, err := getmeta.LoadSourceAuthConfig(ctx, s.DB, source)
	if err != nil {
		return err
	}
	if source == database.SourceHikarinagi {
		// 撤销失败（如断网）不影响本地退出登录。
		_ = getmeta.RevokeHikarinagiToken(ctx, oauthHTTPClient, cfg)
	}
	cfg.AccessToken = ""
	cfg.RefreshToken = ""
	cfg.IDToken = ""
	cfg.ExpiresAt = ""
	cfg.UserID = ""
	cfg.AccountName = ""
	cfg.AccountAvatar = ""
	if err := getmeta.SaveSourceAuthConfig(ctx, s.DB, source, cfg); err != nil {
		applog.Warn("auth", "退出登录保存失败: source=%s err=%v", source, err)
		return err
	}
	applog.Info("auth", "已退出登录: source=%s", source)
	return nil
}

// ===== OAuth 授权码流程（自定义协议 silverroom://callback） =====

type oauthCallbackResult struct {
	code    string
	errText string
}

type oauthPendingFlow struct {
	source       string
	state        string
	codeVerifier string
	nonce        string
	redirectURI  string
	resultCh     chan oauthCallbackResult
	deliverOnce  sync.Once
	done         chan struct{}
}

func (f *oauthPendingFlow) deliver(res oauthCallbackResult) {
	f.deliverOnce.Do(func() {
		select {
		case f.resultCh <- res:
		default:
		}
	})
}

var (
	oauthFlowMu  sync.Mutex
	oauthPending *oauthPendingFlow
)

// registerOAuthPending 登记当前唯一的待回调授权流程（同一时间只允许一个）。
func registerOAuthPending(flow *oauthPendingFlow) error {
	oauthFlowMu.Lock()
	defer oauthFlowMu.Unlock()
	if oauthPending != nil {
		return errors.New("已有授权流程正在进行，请先完成当前授权或等待其超时")
	}
	oauthPending = flow
	return nil
}

func clearOAuthPending(flow *oauthPendingFlow) {
	oauthFlowMu.Lock()
	defer oauthFlowMu.Unlock()
	if oauthPending == flow {
		oauthPending = nil
	}
}

// cancelPendingOAuthFlow 取消当前等待中的授权流程：投递一个「已取消」结果，
// 并等流程收尾（释放本机回调端口、清空 pending）后再返回，保证前端可立即重试。
func cancelPendingOAuthFlow() bool {
	oauthFlowMu.Lock()
	flow := oauthPending
	oauthFlowMu.Unlock()
	if flow == nil {
		return false
	}
	flow.deliver(oauthCallbackResult{errText: "授权已取消，请重新尝试授权"})
	if flow.done != nil {
		select {
		case <-flow.done:
		case <-time.After(3 * time.Second):
		}
	}
	return true
}

// randomOAuthState 生成 16 字节随机串（hex，用于 state / nonce，防 CSRF / 重放）。
func randomOAuthState() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("生成授权随机串失败: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

// DeliverOAuthCallback 解析浏览器回调 URL（silverroom://callback?code=...&state=...），
// 校验 state 后把授权码投递给正在等待的授权流程。由本机转发服务调用。
func DeliverOAuthCallback(rawURL string) error {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return errors.New("授权回调为空")
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("授权回调地址无法解析: %w", err)
	}
	if !isOAuthCallbackURL(u) {
		return fmt.Errorf("不是 SilverRoom 的授权回调: %s", rawURL)
	}
	q := u.Query()
	state := strings.TrimSpace(q.Get("state"))
	oauthFlowMu.Lock()
	flow := oauthPending
	oauthFlowMu.Unlock()
	if flow == nil {
		return errors.New("没有正在进行的授权流程（可能已超时），请回到设置页重新发起授权")
	}
	if state == "" || state != flow.state {
		return errors.New("授权回调 state 校验失败（可能是过期或伪造的回调），请重试授权")
	}
	if errText := strings.TrimSpace(q.Get("error")); errText != "" {
		desc := strings.TrimSpace(q.Get("error_description"))
		if desc == "" {
			desc = errText
		}
		flow.deliver(oauthCallbackResult{errText: fmt.Sprintf("授权未完成：%s（%s）", desc, errText)})
		return nil
	}
	code := strings.TrimSpace(q.Get("code"))
	if code == "" {
		flow.deliver(oauthCallbackResult{errText: "授权回调缺少授权码 code"})
		return nil
	}
	flow.deliver(oauthCallbackResult{code: code})
	return nil
}

// isOAuthCallbackURL 判断回调地址是否是允许的两种形式：
//   - 自定义协议 silverroom://callback?...（浏览器唤起第二个进程后转发过来）
//   - 本机回环 HTTP http://127.0.0.1:47820/callback?... / http://localhost:...（浏览器直接跳回）
func isOAuthCallbackURL(u *url.URL) bool {
	if u == nil {
		return false
	}
	if strings.EqualFold(u.Scheme, oauthCallbackScheme) {
		return true
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

// IsOAuthCallbackArg 判断命令行参数是否为 silverroom:// 授权回调（main.go 启动时用）。
func IsOAuthCallbackArg(arg string) bool {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return false
	}
	u, err := url.Parse(arg)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Scheme, oauthCallbackScheme)
}

// ForwardOAuthCallback 把回调 URL 转发给本机正在等待授权的 SilverRoom 实例。
// 返回是否成功送达；送达失败（没有实例在等待）时由调用方决定是否退出。
func ForwardOAuthCallback(rawURL string) bool {
	req, err := http.NewRequest(http.MethodPost, oauthRelayForwardURL, strings.NewReader(rawURL))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.StatusCode == http.StatusOK
}

// startOAuthRelay 在等待授权期间启动本机转发服务：新起的 SilverRoom 进程把回调 URL
// POST 到 /oauth/relay，这里校验 state 后投递给等待中的流程。
func startOAuthRelay() (net.Listener, *http.Server, error) {
	listener, err := net.Listen("tcp", oauthRelayListenAddr)
	if err != nil {
		if isAddrInUse(err) {
			return nil, nil, fmt.Errorf("授权回调转发端口被占用（%s），请关闭占用该端口的程序后重试", oauthRelayListenAddr)
		}
		return nil, nil, fmt.Errorf("启动授权回调转发服务失败（%s）: %w", oauthRelayListenAddr, err)
	}
	mux := http.NewServeMux()
	// 回环回调：浏览器授权后直接跳到 http://127.0.0.1:47820/callback?code=...&state=...
	callbackPath := callbackPathOf(getmeta.BangumiRedirectURI)
	mux.HandleFunc(callbackPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		rawURL := oauthCallbackScheme + "://callback?" + r.URL.RawQuery
		if err := DeliverOAuthCallback(rawURL); err != nil {
			writeOAuthResultPage(w, http.StatusBadRequest, "授权失败", err.Error())
			return
		}
		q := r.URL.Query()
		if errText := strings.TrimSpace(q.Get("error")); errText != "" {
			desc := strings.TrimSpace(q.Get("error_description"))
			if desc == "" {
				desc = errText
			}
			writeOAuthResultPage(w, http.StatusOK, "授权未完成", "授权未完成："+desc+"。请回到 SilverRoom 重试。")
			return
		}
		writeOAuthResultPage(w, http.StatusOK, "授权成功", "授权登录成功，可以关闭本页面并返回 SilverRoom。")
	})
	// 自定义协议转发：第二个进程把 silverroom://callback?... POST 到这里。
	mux.HandleFunc(oauthRelayPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		body, readErr := io.ReadAll(io.LimitReader(r.Body, oauthRelayBodyLimit+1))
		if readErr != nil || len(body) > oauthRelayBodyLimit {
			http.Error(w, "授权回调内容无效", http.StatusBadRequest)
			return
		}
		if err := DeliverOAuthCallback(string(body)); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	server := &http.Server{Handler: mux}
	go func() {
		_ = server.Serve(listener)
	}()
	return listener, server, nil
}

// callbackPathOf 取回调地址的路径（http://127.0.0.1:47820/callback → /callback）。
func callbackPathOf(redirectURI string) string {
	u, err := url.Parse(strings.TrimSpace(redirectURI))
	if err != nil || u.Path == "" || u.Path == "/" {
		return "/callback"
	}
	return u.Path
}

// writeOAuthResultPage 给浏览器返回一个简洁的中文结果页（回环回调时显示）。
func writeOAuthResultPage(w http.ResponseWriter, status int, title, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	safeTitle := html.EscapeString(title)
	safeMessage := html.EscapeString(message)
	page := fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<head><meta charset="utf-8"><title>SilverRoom · %s</title>
<style>
body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:#f6f7f9;color:#1f2328;font-family:system-ui,-apple-system,"Segoe UI","Microsoft YaHei",sans-serif;}
.card{max-width:460px;padding:32px 36px;border-radius:14px;background:#fff;box-shadow:0 8px 30px rgba(0,0,0,.08);text-align:center;}
h1{font-size:20px;margin:0 0 12px;font-weight:600;}
p{font-size:14px;line-height:1.7;margin:0;color:#57606a;}
</style></head>
<body><div class="card"><h1>%s</h1><p>%s</p></div></body>
</html>`, safeTitle, safeTitle, safeMessage)
	_, _ = w.Write([]byte(page))
}

// runOAuthFlow 跑完整授权码流程：本机转发服务 → 打开浏览器 → 等回调 → 校验 state → 换令牌。
func (s *SettingsService) runOAuthFlow(ctx context.Context, source string, cfg getmeta.SourceAuthConfig) (getmeta.SourceAuthConfig, error) {
	listener, server, err := startOAuthRelay()
	if err != nil {
		return cfg, err
	}
	var shutdownOnce sync.Once
	shutdownRelay := func() {
		shutdownOnce.Do(func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = server.Shutdown(shutdownCtx)
			_ = listener.Close()
		})
	}
	defer shutdownRelay()

	var flow *oauthPendingFlow
	var finishOnce sync.Once
	finishFlow := func() {
		finishOnce.Do(func() {
			if flow != nil {
				clearOAuthPending(flow)
				close(flow.done)
			}
			shutdownRelay()
		})
	}
	defer finishFlow()

	state, err := randomOAuthState()
	if err != nil {
		return cfg, err
	}
	redirectURI := getmeta.RedirectURIForSource(source)
	if redirectURI == "" {
		return cfg, errors.New("仅支持授权 Bangumi 与 Hikarinagi 数据源")
	}
	flow = &oauthPendingFlow{
		source:      source,
		state:       state,
		redirectURI: redirectURI,
		resultCh:    make(chan oauthCallbackResult, 1),
		done:        make(chan struct{}),
	}

	var authURL string
	switch source {
	case database.SourceHikarinagi:
		verifier, challenge, pkceErr := getmeta.GeneratePKCE()
		if pkceErr != nil {
			return cfg, pkceErr
		}
		nonce, nonceErr := randomOAuthState()
		if nonceErr != nil {
			return cfg, nonceErr
		}
		flow.codeVerifier = verifier
		flow.nonce = nonce
		authURL = getmeta.BuildHikarinagiAuthorizeURL(
			getmeta.HikarinagiEffectiveClientID(getmeta.HikarinagiPublicClientID),
			getmeta.HikarinagiRedirectURI,
			getmeta.HikarinagiDefaultScope,
			state,
			nonce,
			challenge,
		)
	case database.SourceBangumi:
		clientID, _ := getmeta.BangumiEffectiveCredentials(cfg.ClientID, cfg.ClientSecret)
		if clientID == "" {
			return cfg, errors.New("未配置 Bangumi 应用凭据，无法发起授权")
		}
		authURL = getmeta.BuildBangumiAuthorizeURL(clientID, getmeta.BangumiRedirectURI, state)
	default:
		return cfg, errors.New("仅支持授权 Bangumi 与 Hikarinagi 数据源")
	}

	// 自定义协议需要先在 HKCU 登记协议处理程序，浏览器才能把 silverroom:// 交回本程序。
	if scheme := redirectSchemeOf(redirectURI); scheme != "" && scheme != "http" && scheme != "https" {
		if err := oauthRegisterProtocol(scheme); err != nil {
			return cfg, err
		}
	}
	if err := registerOAuthPending(flow); err != nil {
		return cfg, err
	}

	if err := oauthOpenBrowser(authURL); err != nil {
		return cfg, fmt.Errorf("打开系统浏览器失败（%v），请手动复制授权链接到浏览器打开：%s", err, authURL)
	}

	timeout := oauthFlowTimeout
	if timeout <= 0 {
		timeout = 180 * time.Second
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	var res oauthCallbackResult
	select {
	case res = <-flow.resultCh:
	case <-timer.C:
		return cfg, fmt.Errorf("等待授权回调超时（约 %d 秒），请重试", int(timeout.Seconds()))
	case <-ctx.Done():
		return cfg, fmt.Errorf("授权已取消: %w", ctx.Err())
	}
	// 拿到回调（或取消/超时）后立刻释放本机回调和 pending，再做换令牌（避免占端口）。
	finishFlow()
	if res.errText != "" {
		return cfg, errors.New(res.errText)
	}

	switch source {
	case database.SourceHikarinagi:
		updated, exchangeErr := getmeta.ExchangeHikarinagiCode(ctx, s.DB, oauthHTTPClient, cfg, res.code, flow.codeVerifier, flow.nonce)
		if exchangeErr != nil {
			return cfg, exchangeErr
		}
		return updated, nil
	case database.SourceBangumi:
		updated, exchangeErr := getmeta.ExchangeBangumiCode(ctx, s.DB, oauthHTTPClient, cfg, res.code)
		if exchangeErr != nil {
			return cfg, exchangeErr
		}
		// 取昵称 + 头像展示用；失败不影响授权成功（仍是可用的登录态）。
		if profile, profileErr := getmeta.FetchBangumiProfile(ctx, oauthHTTPClient, updated.AccessToken); profileErr == nil {
			updated.AccountName = profile.Nickname
			updated.AccountAvatar = profile.Avatar
			if strings.TrimSpace(profile.UserID) != "" {
				updated.UserID = profile.UserID
			}
			_ = getmeta.SaveSourceAuthConfig(ctx, s.DB, database.SourceBangumi, updated)
		}
		return updated, nil
	}
	return cfg, errors.New("仅支持授权 Bangumi 与 Hikarinagi 数据源")
}

// redirectSchemeOf 取回调地址的协议名（如 silverroom://callback → silverroom）。
func redirectSchemeOf(redirectURI string) string {
	u, err := url.Parse(strings.TrimSpace(redirectURI))
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Scheme)
}

// isAddrInUse 判断监听错误是不是端口占用（Windows / Unix 文案不同）。
func isAddrInUse(err error) bool {
	if err == nil {
		return false
	}
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "address already in use") ||
		strings.Contains(text, "only one usage of each socket address") ||
		strings.Contains(text, "eaddrinuse")
}
