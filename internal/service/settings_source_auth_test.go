// internal/service/settings_source_auth_test.go
//
// 数据源授权设置单测：保存/读取/登出状态、authorized 判断、
// Hikarinagi（用户级 OIDC + PKCE，公共客户端）与 Bangumi（授权码）自定义协议回调流程
// （假浏览器 + httptest 令牌端点，不依赖真实网络/真实浏览器/真实注册表）。

package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"SilverRoom/internal/database"
	getmeta "SilverRoom/internal/service/getMeta"
)

func serviceTestIDToken(t *testing.T, claims map[string]any) string {
	t.Helper()
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("序列化测试 ID token 失败: %v", err)
	}
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`))
	return header + "." + base64.RawURLEncoding.EncodeToString(payload) + ".sig"
}

// installOAuthTestHooks 覆盖授权流程全局变量（不写真实注册表、不打开真实浏览器）。
func installOAuthTestHooks(t *testing.T) {
	t.Helper()
	oldOpen, oldAddr, oldForward, oldTimeout, oldClient, oldRegister := oauthOpenBrowser, oauthRelayListenAddr, oauthRelayForwardURL, oauthFlowTimeout, oauthHTTPClient, oauthRegisterProtocol
	oldBgmToken, oldBgmAuth, oldBgmAPI := getmeta.BangumiOAuthTokenURL, getmeta.BangumiOAuthAuthorizeURL, getmeta.BangumiAPIBase
	oldHkToken, oldHkAuth, oldHkAPI, oldHkRevoke := getmeta.HikarinagiTokenURL, getmeta.HikarinagiAuthorizeURL, getmeta.HikarinagiAPIBase, getmeta.HikarinagiRevokeURL
	oldBgmBuiltinID, oldBgmBuiltinSecret := getmeta.BangumiBuiltinAppID, getmeta.BangumiBuiltinAppSecret
	oldHkBuiltinID := getmeta.HikarinagiBuiltinClientID
	oauthRelayListenAddr = "127.0.0.1:0"
	oauthFlowTimeout = 5 * time.Second
	oauthHTTPClient = nil
	oauthRegisterProtocol = func(string) error { return nil }
	getmeta.BangumiBuiltinAppID, getmeta.BangumiBuiltinAppSecret = "", ""
	getmeta.HikarinagiBuiltinClientID = ""
	t.Cleanup(func() {
		oauthOpenBrowser = oldOpen
		oauthRelayListenAddr = oldAddr
		oauthRelayForwardURL = oldForward
		oauthFlowTimeout = oldTimeout
		oauthHTTPClient = oldClient
		oauthRegisterProtocol = oldRegister
		getmeta.BangumiOAuthTokenURL = oldBgmToken
		getmeta.BangumiOAuthAuthorizeURL = oldBgmAuth
		getmeta.BangumiAPIBase = oldBgmAPI
		getmeta.HikarinagiTokenURL = oldHkToken
		getmeta.HikarinagiAuthorizeURL = oldHkAuth
		getmeta.HikarinagiAPIBase = oldHkAPI
		getmeta.HikarinagiRevokeURL = oldHkRevoke
		getmeta.BangumiBuiltinAppID, getmeta.BangumiBuiltinAppSecret = oldBgmBuiltinID, oldBgmBuiltinSecret
		getmeta.HikarinagiBuiltinClientID = oldHkBuiltinID
	})
}

func TestSourceAuthSaveGetLogout(t *testing.T) {
	installOAuthTestHooks(t)
	ctx := context.Background()
	db := newTestDB(t)
	svc := &SettingsService{DB: db}

	bangumi, err := svc.GetSourceAuth(ctx, "bangumi")
	if err != nil {
		t.Fatalf("读取 Bangumi 默认授权状态失败: %v", err)
	}
	if bangumi.Kind != "oauth" || bangumi.Authorized || bangumi.RedirectUri != getmeta.BangumiRedirectURI ||
		bangumi.DocsUrl == "" || bangumi.Note == "" || bangumi.HasClientSecret {
		t.Errorf("Bangumi 默认状态不对: %+v", bangumi)
	}
	hk, err := svc.GetSourceAuth(ctx, "hikarinagi")
	if err != nil {
		t.Fatalf("读取 Hikarinagi 默认授权状态失败: %v", err)
	}
	if hk.Kind != "oauth" || hk.Authorized || hk.Scope != getmeta.HikarinagiDefaultScope ||
		hk.ClientId != getmeta.HikarinagiPublicClientID || hk.HasClientSecret ||
		hk.RedirectUri != getmeta.OAuthRedirectURI || hk.DocsUrl == "" || hk.Note == "" {
		t.Errorf("Hikarinagi 默认状态不对: %+v", hk)
	}
	// 无需登录的来源也能读取状态（kind=none）。
	if none, err := svc.GetSourceAuth(ctx, "vndb"); err != nil || none.Kind != "none" {
		t.Errorf("VNDB 授权状态应为 none: %+v, %v", none, err)
	}
	if _, err := svc.GetSourceAuth(ctx, "no-such"); err == nil {
		t.Error("未知来源应报错")
	}

	// 保存 Bangumi 凭据（不联网验证）。
	saved, err := svc.SaveSourceAuth(ctx, SourceAuthRequest{Source: "bangumi", ClientId: "bgm-cid", ClientSecret: "bgm-secret"})
	if err != nil {
		t.Fatalf("保存 Bangumi 授权失败: %v", err)
	}
	if saved.ClientId != "bgm-cid" || !saved.HasClientSecret || saved.Authorized {
		t.Errorf("保存后状态不对: %+v", saved)
	}
	// secret 为空串沿用旧值。
	if _, err := svc.SaveSourceAuth(ctx, SourceAuthRequest{Source: "bangumi", ClientId: "bgm-cid2", ClientSecret: ""}); err != nil {
		t.Fatalf("保存 Bangumi 授权（空 secret）失败: %v", err)
	}
	cfg, _ := getmeta.LoadSourceAuthConfig(ctx, db, database.SourceBangumi)
	if cfg.ClientID != "bgm-cid2" || cfg.ClientSecret != "bgm-secret" {
		t.Errorf("空 secret 应沿用旧值: %+v", cfg)
	}

	// Hikarinagi：公共客户端，入参里的 clientId / clientSecret 被忽略，固定内置 ID 与默认 scope。
	hkState, err := svc.SaveSourceAuth(ctx, SourceAuthRequest{Source: "hikarinagi", ClientId: "ignored", ClientSecret: "ignored-secret", Scope: "catalog:read"})
	if err != nil {
		t.Fatalf("保存 Hikarinagi 授权失败: %v", err)
	}
	if hkState.Scope != getmeta.HikarinagiDefaultScope || hkState.ClientId != getmeta.HikarinagiPublicClientID ||
		hkState.HasClientSecret || hkState.Authorized {
		t.Errorf("Hikarinagi 保存后状态不对: %+v", hkState)
	}
	hkCfg, _ := getmeta.LoadSourceAuthConfig(ctx, db, database.SourceHikarinagi)
	if hkCfg.ClientID != getmeta.HikarinagiPublicClientID || hkCfg.ClientSecret != "" || hkCfg.Scope != getmeta.HikarinagiDefaultScope {
		t.Errorf("Hikarinagi 落库配置不对: %+v", hkCfg)
	}
	if _, err := svc.SaveSourceAuth(ctx, SourceAuthRequest{Source: "dlsite", ClientId: "x"}); err == nil {
		t.Error("不支持的来源应拒绝保存")
	}

	// 状态绝不泄露 secret / token。
	_ = getmeta.SaveSourceAuthConfig(ctx, db, database.SourceHikarinagi, getmeta.SourceAuthConfig{
		ClientID:      getmeta.HikarinagiPublicClientID,
		Scope:         getmeta.HikarinagiDefaultScope,
		AccessToken:   "hk-access-token",
		RefreshToken:  "hk-refresh-token",
		IDToken:       "hk-id-token",
		ExpiresAt:     time.Now().Add(time.Hour).Format(time.RFC3339),
		UserID:        "u-1",
		AccountName:   "hikari",
		AccountAvatar: "https://img/avatar.png",
	})
	hk, _ = svc.GetSourceAuth(ctx, "hikarinagi")
	if !hk.Authorized || hk.Account != "u-1" || hk.AccountName != "hikari" || hk.AccountAvatar != "https://img/avatar.png" || hk.ExpiresAt == "" {
		t.Errorf("Hikarinagi 有用户级令牌时应为已授权: %+v", hk)
	}
	blob, _ := json.Marshal(hk)
	for _, secret := range []string{"hk-access-token", "hk-refresh-token", "hk-id-token"} {
		if strings.Contains(string(blob), secret) {
			t.Errorf("状态泄露了令牌 %q: %s", secret, blob)
		}
	}

	// 过期但有 refresh_token：仍视为已授权（调用时自动刷新）。
	_ = getmeta.SaveSourceAuthConfig(ctx, db, database.SourceHikarinagi, getmeta.SourceAuthConfig{
		Scope:        getmeta.HikarinagiDefaultScope,
		AccessToken:  "hk-access-token",
		RefreshToken: "hk-refresh-token",
		ExpiresAt:    time.Now().Add(-time.Hour).Format(time.RFC3339),
	})
	if hk, _ = svc.GetSourceAuth(ctx, "hikarinagi"); !hk.Authorized {
		t.Errorf("Hikarinagi 过期但有 refresh_token 应仍视为已授权: %+v", hk)
	}
	// 旧的应用级令牌（无 refresh / id token）不算用户级已登录。
	_ = getmeta.SaveSourceAuthConfig(ctx, db, database.SourceHikarinagi, getmeta.SourceAuthConfig{
		AccessToken: "old-app-token",
		ExpiresAt:   time.Now().Add(time.Hour).Format(time.RFC3339),
		Scope:       "catalog:full",
	})
	if hk, _ = svc.GetSourceAuth(ctx, "hikarinagi"); hk.Authorized {
		t.Errorf("旧应用级令牌不应视为已授权: %+v", hk)
	}

	// Bangumi：有效令牌 → 已授权，Account=user_id。
	_ = getmeta.SaveSourceAuthConfig(ctx, db, database.SourceBangumi, getmeta.SourceAuthConfig{
		ClientID:      "bgm-cid2",
		ClientSecret:  "bgm-secret",
		AccessToken:   "bgm-access",
		RefreshToken:  "bgm-refresh",
		ExpiresAt:     time.Now().Add(time.Hour).Format(time.RFC3339),
		UserID:        "10001",
		AccountName:   "bgm昵称",
		AccountAvatar: "https://lain.bgm.tv/a.jpg",
	})
	bangumi, _ = svc.GetSourceAuth(ctx, "bangumi")
	if !bangumi.Authorized || bangumi.Account != "10001" || bangumi.AccountName != "bgm昵称" ||
		bangumi.AccountAvatar != "https://lain.bgm.tv/a.jpg" || bangumi.ExpiresAt == "" {
		t.Errorf("Bangumi 有效令牌应为已授权: %+v", bangumi)
	}
	blob, _ = json.Marshal(bangumi)
	for _, secret := range []string{"bgm-secret", "bgm-access", "bgm-refresh"} {
		if strings.Contains(string(blob), secret) {
			t.Errorf("状态泄露了密钥/令牌 %q: %s", secret, blob)
		}
	}
	// Bangumi：过期 + refresh_token → 仍已授权（自动刷新）。
	_ = getmeta.SaveSourceAuthConfig(ctx, db, database.SourceBangumi, getmeta.SourceAuthConfig{
		ClientID:     "bgm-cid2",
		ClientSecret: "bgm-secret",
		AccessToken:  "bgm-access",
		RefreshToken: "bgm-refresh",
		ExpiresAt:    time.Now().Add(-time.Hour).Format(time.RFC3339),
		UserID:       "10001",
	})
	if bangumi, _ = svc.GetSourceAuth(ctx, "bangumi"); !bangumi.Authorized {
		t.Errorf("Bangumi 过期但有 refresh_token 应仍视为已授权: %+v", bangumi)
	}
	// Bangumi：过期且无 refresh_token → 未授权。
	_ = getmeta.SaveSourceAuthConfig(ctx, db, database.SourceBangumi, getmeta.SourceAuthConfig{
		ClientID:     "bgm-cid2",
		ClientSecret: "bgm-secret",
		AccessToken:  "bgm-access",
		ExpiresAt:    time.Now().Add(-time.Hour).Format(time.RFC3339),
		UserID:       "10001",
	})
	if bangumi, _ = svc.GetSourceAuth(ctx, "bangumi"); bangumi.Authorized {
		t.Errorf("Bangumi 过期且无 refresh_token 不应视为已授权: %+v", bangumi)
	}

	// Hikarinagi 退出登录会尽力调用撤销端点（这里指向本地测试服务器）。
	var revokeCalls int
	var revokeMu sync.Mutex
	revokeServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		revokeMu.Lock()
		revokeCalls++
		revokeMu.Unlock()
		_ = r.ParseForm()
		if r.Form.Get("client_id") != getmeta.HikarinagiPublicClientID || r.Form.Get("token") == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer revokeServer.Close()
	oldRevoke := getmeta.HikarinagiRevokeURL
	getmeta.HikarinagiRevokeURL = revokeServer.URL
	t.Cleanup(func() { getmeta.HikarinagiRevokeURL = oldRevoke })
	_ = getmeta.SaveSourceAuthConfig(ctx, db, database.SourceHikarinagi, getmeta.SourceAuthConfig{
		AccessToken:  "hk-access",
		RefreshToken: "hk-refresh",
		ExpiresAt:    time.Now().Add(time.Hour).Format(time.RFC3339),
		UserID:       "u1",
		AccountName:  "昵称",
	})
	if err := svc.LogoutSource(ctx, "hikarinagi"); err != nil {
		t.Fatalf("登出 Hikarinagi 失败: %v", err)
	}
	revokeMu.Lock()
	if revokeCalls != 1 {
		t.Errorf("Hikarinagi 退出登录应调用撤销端点 1 次，实际 %d 次", revokeCalls)
	}
	revokeMu.Unlock()
	hk, _ = svc.GetSourceAuth(ctx, "hikarinagi")
	if hk.Authorized || hk.Account != "" || hk.AccountName != "" || hk.ExpiresAt != "" {
		t.Errorf("Hikarinagi 登出后状态不对: %+v", hk)
	}

	// Bangumi 登出：清令牌、保留凭据、authorized=false。
	_ = getmeta.SaveSourceAuthConfig(ctx, db, database.SourceBangumi, getmeta.SourceAuthConfig{
		ClientID:     "bgm-cid2",
		ClientSecret: "bgm-secret",
		AccessToken:  "bgm-access",
		RefreshToken: "bgm-refresh",
		ExpiresAt:    time.Now().Add(time.Hour).Format(time.RFC3339),
		UserID:       "10001",
		AccountName:  "bgm昵称",
	})
	if err := svc.LogoutSource(ctx, "bangumi"); err != nil {
		t.Fatalf("登出 Bangumi 失败: %v", err)
	}
	bangumi, _ = svc.GetSourceAuth(ctx, "bangumi")
	if bangumi.Authorized || bangumi.Account != "" || bangumi.AccountName != "" || bangumi.ExpiresAt != "" ||
		bangumi.ClientId != "bgm-cid2" || !bangumi.HasClientSecret {
		t.Errorf("Bangumi 登出后状态不对: %+v", bangumi)
	}
	cfg, _ = getmeta.LoadSourceAuthConfig(ctx, db, database.SourceBangumi)
	if cfg.AccessToken != "" || cfg.RefreshToken != "" || cfg.ExpiresAt != "" || cfg.UserID != "" ||
		cfg.ClientID != "bgm-cid2" || cfg.ClientSecret != "bgm-secret" {
		t.Errorf("Bangumi 登出后应只清令牌保留凭据: %+v", cfg)
	}
	if err := svc.LogoutSource(ctx, "dlsite"); err != nil {
		t.Errorf("无需登录的来源登出应返回 nil: %v", err)
	}
	if err := svc.LogoutSource(ctx, "no-such"); err == nil {
		t.Error("未知来源登出应报错")
	}
	if _, err := (&SettingsService{}).GetSourceAuth(ctx, "bangumi"); err != nil {
		// 无数据库时返回纯元数据状态即可，不应报错。
		t.Errorf("无数据库读取状态不应报错: %v", err)
	}
}

func TestAuthorizeSourceHikarinagiOAuthFlow(t *testing.T) {
	installOAuthTestHooks(t)
	ctx := context.Background()
	db := newTestDB(t)
	svc := &SettingsService{DB: db}

	var mu sync.Mutex
	var gotForm map[string]string
	var gotBasicUser, gotBasicPass string
	tokenCalls := 0
	var capturedNonce string
	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		mu.Lock()
		tokenCalls++
		gotBasicUser, gotBasicPass, _ = r.BasicAuth()
		gotForm = map[string]string{}
		for k := range r.Form {
			gotForm[k] = r.Form.Get(k)
		}
		nonce := capturedNonce
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if r.Form.Get("grant_type") != "authorization_code" ||
			r.Form.Get("client_id") != getmeta.HikarinagiPublicClientID ||
			r.Form.Get("code") != "good-code" ||
			r.Form.Get("redirect_uri") != getmeta.OAuthRedirectURI ||
			r.Form.Get("code_verifier") == "" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"授权码不正确"}`))
			return
		}
		idToken := serviceTestIDToken(t, map[string]any{
			"sub":      "u-2002",
			"nickname": "光凪",
			"picture":  "https://img.example/hk.png",
			"nonce":    nonce,
		})
		_, _ = w.Write([]byte(`{"access_token":"hk-at","expires_in":3600,"token_type":"Bearer","refresh_token":"hk-rt","id_token":"` + idToken + `","scope":"` + getmeta.HikarinagiDefaultScope + `"}`))
	}))
	defer tokenServer.Close()
	getmeta.HikarinagiTokenURL = tokenServer.URL

	oauthOpenBrowser = func(authURL string) error {
		u, err := url.Parse(authURL)
		if err != nil {
			t.Errorf("授权 URL 解析失败: %v", err)
			return err
		}
		q := u.Query()
		if u.Scheme != "https" && q.Get("client_id") != getmeta.HikarinagiPublicClientID {
			t.Errorf("授权 URL 参数不对: %s", authURL)
		}
		if q.Get("client_id") != getmeta.HikarinagiPublicClientID ||
			q.Get("response_type") != "code" ||
			q.Get("redirect_uri") != getmeta.OAuthRedirectURI ||
			q.Get("scope") != getmeta.HikarinagiDefaultScope ||
			q.Get("prompt") != "consent" ||
			q.Get("state") == "" || q.Get("nonce") == "" ||
			q.Get("code_challenge") == "" || q.Get("code_challenge_method") != "S256" {
			t.Errorf("授权 URL 参数不对: %s", authURL)
		}
		mu.Lock()
		capturedNonce = q.Get("nonce")
		mu.Unlock()
		// 模拟浏览器跳回 silverroom://callback（通过本机转发服务投递）。
		callback := getmeta.OAuthRedirectURI + "?code=good-code&state=" + url.QueryEscape(q.Get("state"))
		if err := DeliverOAuthCallback(callback); err != nil {
			t.Errorf("模拟回调投递失败: %v", err)
		}
		return nil
	}

	state, err := svc.AuthorizeSource(ctx, "hikarinagi")
	if err != nil {
		t.Fatalf("Hikarinagi 授权流程失败: %v", err)
	}
	if !state.Authorized || state.Account != "u-2002" || state.AccountName != "光凪" ||
		state.AccountAvatar != "https://img.example/hk.png" || state.ExpiresAt == "" || state.Message == "" {
		t.Errorf("授权成功状态不对: %+v", state)
	}
	mu.Lock()
	if tokenCalls != 1 || gotBasicUser != "" || gotBasicPass != "" {
		t.Errorf("换令牌请求不对: calls=%d basic=%q/%q form=%v", tokenCalls, gotBasicUser, gotBasicPass, gotForm)
	}
	if gotForm["redirect_uri"] != getmeta.OAuthRedirectURI || gotForm["code_verifier"] == "" {
		t.Errorf("换令牌表单不对: %v", gotForm)
	}
	mu.Unlock()
	cfg, _ := getmeta.LoadSourceAuthConfig(ctx, db, database.SourceHikarinagi)
	if cfg.AccessToken != "hk-at" || cfg.RefreshToken != "hk-rt" || cfg.IDToken == "" || cfg.UserID != "u-2002" ||
		cfg.AccountName != "光凪" {
		t.Errorf("Hikarinagi 令牌/账号信息未正确落库: %+v", cfg)
	}
}

func TestAuthorizeSourceBangumiOAuthFlow(t *testing.T) {
	installOAuthTestHooks(t)
	ctx := context.Background()
	db := newTestDB(t)
	svc := &SettingsService{DB: db}
	if _, err := svc.SaveSourceAuth(ctx, SourceAuthRequest{Source: "bangumi", ClientId: "bgm-cid", ClientSecret: "bgm-secret"}); err != nil {
		t.Fatalf("保存 Bangumi 凭据失败: %v", err)
	}

	var mu sync.Mutex
	var gotForm map[string]string
	tokenCalls, profileCalls := 0, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/oauth/access_token":
			_ = r.ParseForm()
			mu.Lock()
			tokenCalls++
			gotForm = map[string]string{}
			for k := range r.Form {
				gotForm[k] = r.Form.Get(k)
			}
			mu.Unlock()
			if r.Form.Get("grant_type") != "authorization_code" || r.Form.Get("code") != "good-code" ||
				r.Form.Get("client_id") != "bgm-cid" || r.Form.Get("client_secret") != "bgm-secret" ||
				r.Form.Get("redirect_uri") != getmeta.BangumiRedirectURI {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"授权码不正确"}`))
				return
			}
			_, _ = w.Write([]byte(`{"access_token":"bgm-at","expires_in":3600,"token_type":"Bearer","refresh_token":"bgm-rt","user_id":777}`))
		case "/me":
			mu.Lock()
			profileCalls++
			mu.Unlock()
			if r.Header.Get("Authorization") != "Bearer bgm-at" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"id":777,"username":"bgm_user","nickname":"番组昵称","avatar":{"medium":"https://lain.bgm.tv/avatar.jpg"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	getmeta.BangumiOAuthTokenURL = server.URL + "/oauth/access_token"
	getmeta.BangumiAPIBase = server.URL

	oauthOpenBrowser = func(authURL string) error {
		u, err := url.Parse(authURL)
		if err != nil {
			t.Errorf("授权 URL 解析失败: %v", err)
			return err
		}
		q := u.Query()
		if q.Get("client_id") != "bgm-cid" || q.Get("response_type") != "code" || q.Get("state") == "" ||
			q.Get("redirect_uri") != getmeta.BangumiRedirectURI {
			t.Errorf("授权 URL 参数不对: %s", authURL)
		}
		callback := getmeta.BangumiRedirectURI + "?code=good-code&state=" + url.QueryEscape(q.Get("state"))
		if err := DeliverOAuthCallback(callback); err != nil {
			t.Errorf("模拟回调投递失败: %v", err)
		}
		return nil
	}

	state, err := svc.AuthorizeSource(ctx, "bangumi")
	if err != nil {
		t.Fatalf("Bangumi 授权流程失败: %v", err)
	}
	if !state.Authorized || state.Account != "777" || state.AccountName != "番组昵称" ||
		state.AccountAvatar != "https://lain.bgm.tv/avatar.jpg" || state.ExpiresAt == "" || state.Message == "" {
		t.Errorf("授权成功状态不对: %+v", state)
	}
	mu.Lock()
	if tokenCalls != 1 || profileCalls != 1 || gotForm["redirect_uri"] != getmeta.BangumiRedirectURI {
		t.Errorf("换令牌请求不对: tokenCalls=%d profileCalls=%d form=%v", tokenCalls, profileCalls, gotForm)
	}
	mu.Unlock()
	cfg, _ := getmeta.LoadSourceAuthConfig(ctx, db, database.SourceBangumi)
	if cfg.AccessToken != "bgm-at" || cfg.RefreshToken != "bgm-rt" || cfg.UserID != "777" ||
		cfg.AccountName != "番组昵称" || cfg.AccountAvatar != "https://lain.bgm.tv/avatar.jpg" ||
		cfg.ClientID != "bgm-cid" || cfg.ClientSecret != "bgm-secret" {
		t.Errorf("Bangumi 令牌/资料未正确落库: %+v", cfg)
	}
}

func TestAuthorizeSourceBangumiBuiltinCredentials(t *testing.T) {
	installOAuthTestHooks(t)
	getmeta.BangumiBuiltinAppID = "builtin-bgm-id"
	getmeta.BangumiBuiltinAppSecret = "builtin-bgm-secret"
	ctx := context.Background()
	db := newTestDB(t)
	svc := &SettingsService{DB: db}

	var mu sync.Mutex
	var gotForm map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/oauth/access_token":
			_ = r.ParseForm()
			mu.Lock()
			gotForm = map[string]string{}
			for k := range r.Form {
				gotForm[k] = r.Form.Get(k)
			}
			mu.Unlock()
			if r.Form.Get("client_id") != "builtin-bgm-id" || r.Form.Get("client_secret") != "builtin-bgm-secret" ||
				r.Form.Get("redirect_uri") != getmeta.BangumiRedirectURI {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"凭据不对"}`))
				return
			}
			_, _ = w.Write([]byte(`{"access_token":"bgm-at","expires_in":3600,"refresh_token":"bgm-rt","user_id":888}`))
		case "/me":
			_, _ = w.Write([]byte(`{"id":888,"username":"builtin","nickname":"内置凭据用户","avatar":{"medium":"https://lain.bgm.tv/b.jpg"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	getmeta.BangumiOAuthTokenURL = server.URL + "/oauth/access_token"
	getmeta.BangumiAPIBase = server.URL

	// 没有保存任何 App ID / App Secret，直接用内置凭据走授权。
	stateBefore, err := svc.GetSourceAuth(ctx, "bangumi")
	if err != nil {
		t.Fatalf("读取 Bangumi 状态失败: %v", err)
	}
	if !stateBefore.CredentialsBuiltin || !stateBefore.HasClientSecret || stateBefore.ClientId != "builtin-bgm-id" {
		t.Errorf("应显示内置凭据状态: %+v", stateBefore)
	}
	oauthOpenBrowser = func(authURL string) error {
		u, err := url.Parse(authURL)
		if err != nil {
			return err
		}
		q := u.Query()
		if q.Get("client_id") != "builtin-bgm-id" || q.Get("redirect_uri") != getmeta.BangumiRedirectURI || q.Get("state") == "" {
			t.Errorf("授权 URL 未使用内置 client_id: %s", authURL)
		}
		callback := getmeta.BangumiRedirectURI + "?code=good-code&state=" + url.QueryEscape(q.Get("state"))
		if err := DeliverOAuthCallback(callback); err != nil {
			t.Errorf("模拟回调投递失败: %v", err)
		}
		return nil
	}
	state, err := svc.AuthorizeSource(ctx, "bangumi")
	if err != nil {
		t.Fatalf("使用内置凭据授权失败: %v", err)
	}
	if !state.Authorized || !state.CredentialsBuiltin || state.AccountName != "内置凭据用户" {
		t.Errorf("授权成功状态不对: %+v", state)
	}
	mu.Lock()
	if gotForm["client_id"] != "builtin-bgm-id" || gotForm["client_secret"] != "builtin-bgm-secret" {
		t.Errorf("换令牌应用内置凭据: %v", gotForm)
	}
	mu.Unlock()
	cfg, _ := getmeta.LoadSourceAuthConfig(ctx, db, database.SourceBangumi)
	if cfg.AccessToken != "bgm-at" || cfg.ClientID != "" || cfg.ClientSecret != "" {
		t.Errorf("内置 Secret 不应被写回数据库配置，且令牌应落库: %+v", cfg)
	}
}

func TestAuthorizeSourceStateMismatchAndPortBusy(t *testing.T) {
	installOAuthTestHooks(t)
	ctx := context.Background()
	db := newTestDB(t)
	svc := &SettingsService{DB: db}
	if _, err := svc.SaveSourceAuth(ctx, SourceAuthRequest{Source: "bangumi", ClientId: "bgm-cid", ClientSecret: "bgm-secret"}); err != nil {
		t.Fatalf("保存 Bangumi 凭据失败: %v", err)
	}
	oauthOpenBrowser = func(authURL string) error {
		// state 不匹配：应被拒绝，且不投递授权码。
		if err := DeliverOAuthCallback(getmeta.BangumiRedirectURI + "?code=good-code&state=wrong-state"); err == nil || !strings.Contains(err.Error(), "state") {
			t.Errorf("state 不匹配应返回 state 校验错误: %v", err)
		}
		return nil
	}
	// 让等待尽快超时（不依赖错误 state 提前结束流程）。
	oauthFlowTimeout = 200 * time.Millisecond
	if _, err := svc.AuthorizeSource(ctx, "bangumi"); err == nil || !strings.Contains(err.Error(), "超时") {
		t.Errorf("state 不匹配后流程应超时结束: %v", err)
	}
	cfg, _ := getmeta.LoadSourceAuthConfig(ctx, db, database.SourceBangumi)
	if cfg.AccessToken != "" {
		t.Errorf("state 不匹配时不应落库令牌: %+v", cfg)
	}

	// 端口被占用：明确中文错误。
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("占用端口失败: %v", err)
	}
	defer listener.Close()
	oauthRelayListenAddr = listener.Addr().String()
	oauthOpenBrowser = func(string) error {
		t.Error("端口被占用时不应尝试打开浏览器")
		return nil
	}
	if _, err := svc.AuthorizeSource(ctx, "bangumi"); err == nil || !strings.Contains(err.Error(), "端口被占用") {
		t.Errorf("端口被占用应返回明确中文错误: %v", err)
	}
}

func TestOAuthRelayForwardAndCallbackArg(t *testing.T) {
	installOAuthTestHooks(t)
	ctx := context.Background()
	db := newTestDB(t)
	svc := &SettingsService{DB: db}
	if _, err := svc.SaveSourceAuth(ctx, SourceAuthRequest{Source: "bangumi", ClientId: "bgm-cid", ClientSecret: "bgm-secret"}); err != nil {
		t.Fatalf("保存 Bangumi 凭据失败: %v", err)
	}
	// 找空闲端口，让转发地址与监听地址一致，走完整 HTTP 转发链路。
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("探测端口失败: %v", err)
	}
	addr := probe.Addr().String()
	_ = probe.Close()
	oauthRelayListenAddr = addr
	oauthRelayForwardURL = "http://" + addr + "/oauth/relay"

	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/oauth/access_token" {
			_, _ = w.Write([]byte(`{"access_token":"at","expires_in":3600,"refresh_token":"rt","user_id":9}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":9,"nickname":"n","avatar":{"medium":"a"}}`))
	}))
	defer tokenServer.Close()
	getmeta.BangumiOAuthTokenURL = tokenServer.URL + "/oauth/access_token"
	getmeta.BangumiAPIBase = tokenServer.URL

	oauthOpenBrowser = func(authURL string) error {
		u, _ := url.Parse(authURL)
		callback := "silverroom://callback?code=good-code&state=" + url.QueryEscape(u.Query().Get("state"))
		if !IsOAuthCallbackArg(callback) {
			t.Errorf("IsOAuthCallbackArg 应识别 silverroom:// 回调: %s", callback)
		}
		if IsOAuthCallbackArg("--some-flag") || IsOAuthCallbackArg("https://example.com/?code=1") {
			t.Error("普通参数不应被识别为 OAuth 回调")
		}
		if !ForwardOAuthCallback(callback) {
			t.Errorf("回调转发到本机服务应成功")
		}
		return nil
	}
	state, err := svc.AuthorizeSource(ctx, "bangumi")
	if err != nil {
		t.Fatalf("经本机转发服务的授权流程失败: %v", err)
	}
	if !state.Authorized || state.AccountName != "n" {
		t.Errorf("授权成功状态不对: %+v", state)
	}
}

func TestAuthorizeSourceLoopbackCallback(t *testing.T) {
	installOAuthTestHooks(t)
	ctx := context.Background()
	db := newTestDB(t)
	svc := &SettingsService{DB: db}
	if _, err := svc.SaveSourceAuth(ctx, SourceAuthRequest{Source: "bangumi", ClientId: "bgm-cid", ClientSecret: "bgm-secret"}); err != nil {
		t.Fatalf("保存 Bangumi 凭据失败: %v", err)
	}
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("探测端口失败: %v", err)
	}
	addr := probe.Addr().String()
	_ = probe.Close()
	oauthRelayListenAddr = addr

	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/oauth/access_token" {
			_, _ = w.Write([]byte(`{"access_token":"at","expires_in":3600,"refresh_token":"rt","user_id":10}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":10,"nickname":"回环用户","avatar":{"medium":"a"}}`))
	}))
	defer tokenServer.Close()
	getmeta.BangumiOAuthTokenURL = tokenServer.URL + "/oauth/access_token"
	getmeta.BangumiAPIBase = tokenServer.URL

	var callbackResp string
	oauthOpenBrowser = func(authURL string) error {
		u, _ := url.Parse(authURL)
		redirectURI := u.Query().Get("redirect_uri")
		if redirectURI != getmeta.BangumiRedirectURI {
			t.Errorf("授权 URL 的 redirect_uri 不对: %q", redirectURI)
		}
		// 模拟浏览器直接跳回本机回环 HTTP 回调（实际端口用测试监听的随机端口）。
		callback := "http://" + addr + "/callback?code=good-code&state=" + url.QueryEscape(u.Query().Get("state"))
		resp, err := http.Get(callback)
		if err != nil {
			t.Errorf("回环回调请求失败: %v", err)
			return err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		callbackResp = string(body)
		if resp.StatusCode != http.StatusOK {
			t.Errorf("回调页状态码 = %d", resp.StatusCode)
		}
		return nil
	}
	state, err := svc.AuthorizeSource(ctx, "bangumi")
	if err != nil {
		t.Fatalf("回环回环授权流程失败: %v", err)
	}
	if !state.Authorized || state.AccountName != "回环用户" {
		t.Errorf("授权成功状态不对: %+v", state)
	}
	if !strings.Contains(callbackResp, "授权成功") {
		t.Errorf("回调页应显示授权成功: %s", callbackResp)
	}
}

func TestAuthorizeSourceBangumiRequiresCreds(t *testing.T) {
	installOAuthTestHooks(t)
	ctx := context.Background()
	db := newTestDB(t)
	svc := &SettingsService{DB: db}
	if _, err := svc.AuthorizeSource(ctx, "bangumi"); err == nil || !strings.Contains(err.Error(), "请先填写 Bangumi") {
		t.Errorf("缺少凭据应返回中文提示: %v", err)
	}
	if _, err := svc.AuthorizeSource(ctx, "vndb"); err == nil {
		t.Error("无需授权的来源不应进入授权流程")
	}
}

func TestCancelAuthorizeSourceReleasesPendingFlow(t *testing.T) {
	installOAuthTestHooks(t)
	ctx := context.Background()
	db := newTestDB(t)
	svc := &SettingsService{DB: db}
	if _, err := svc.SaveSourceAuth(ctx, SourceAuthRequest{Source: "bangumi", ClientId: "bgm-cid", ClientSecret: "bgm-secret"}); err != nil {
		t.Fatalf("保存 Bangumi 凭据失败: %v", err)
	}
	started := make(chan struct{})
	oauthOpenBrowser = func(string) error {
		close(started)
		return nil
	}
	errCh := make(chan error, 1)
	go func() {
		_, err := svc.AuthorizeSource(ctx, "bangumi")
		errCh <- err
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("授权流程未启动")
	}
	if err := svc.CancelAuthorizeSource("bangumi"); err != nil {
		t.Fatalf("取消授权失败: %v", err)
	}
	select {
	case err := <-errCh:
		if err == nil || !strings.Contains(err.Error(), "取消") {
			t.Fatalf("取消后应返回取消错误: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("取消后 AuthorizeSource 未及时返回")
	}

	// 取消后应能立即再次发起授权（端口与 pending 已释放）。
	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/oauth/access_token" {
			_, _ = w.Write([]byte(`{"access_token":"at","expires_in":3600,"refresh_token":"rt","user_id":11}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":11,"nickname":"重试用户","avatar":{"medium":"a"}}`))
	}))
	defer tokenServer.Close()
	getmeta.BangumiOAuthTokenURL = tokenServer.URL + "/oauth/access_token"
	getmeta.BangumiAPIBase = tokenServer.URL
	oauthOpenBrowser = func(authURL string) error {
		u, _ := url.Parse(authURL)
		callback := getmeta.BangumiRedirectURI + "?code=good-code&state=" + url.QueryEscape(u.Query().Get("state"))
		return DeliverOAuthCallback(callback)
	}
	state, err := svc.AuthorizeSource(ctx, "bangumi")
	if err != nil || !state.Authorized || state.AccountName != "重试用户" {
		t.Fatalf("取消后重试授权应成功: state=%+v err=%v", state, err)
	}
}
