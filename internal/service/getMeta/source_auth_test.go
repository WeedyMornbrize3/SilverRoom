// internal/service/getMeta/source_auth_test.go
//
// 授权令牌存取/换取/缓存/过期刷新单测：
//   - Hikarinagi：用户级 OIDC 授权码 + PKCE（公共客户端）、ID token 声明解析、refresh 轮换；
//   - Bangumi：授权码 + refresh（带 redirect_uri）、GET /v0/me 资料；
//   - DPAPI 加密落库（密文不含明文、旧明文兼容读取）。
package getmeta

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"SilverRoom/internal/database"
)

func testIDToken(t *testing.T, claims map[string]any) string {
	t.Helper()
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("序列化测试 ID token 失败: %v", err)
	}
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`))
	return header + "." + base64.RawURLEncoding.EncodeToString(payload) + ".test-signature"
}

// clearBangumiBuiltinCredentials 在单测里忽略本机隐藏文件内置的 Bangumi 凭据，统一走配置里的测试凭据。
func clearBangumiBuiltinCredentials(t *testing.T) {
	t.Helper()
	oldID, oldSecret := BangumiBuiltinAppID, BangumiBuiltinAppSecret
	BangumiBuiltinAppID, BangumiBuiltinAppSecret = "", ""
	t.Cleanup(func() {
		BangumiBuiltinAppID, BangumiBuiltinAppSecret = oldID, oldSecret
	})
}

// clearBuiltinHikarinagiClientID 在单测里忽略本机隐藏文件内置的 Hikarinagi client_id。
func clearBuiltinHikarinagiClientID(t *testing.T) {
	t.Helper()
	old := HikarinagiBuiltinClientID
	HikarinagiBuiltinClientID = ""
	t.Cleanup(func() { HikarinagiBuiltinClientID = old })
}

func TestBangumiEffectiveCredentials(t *testing.T) {
	oldID, oldSecret := BangumiBuiltinAppID, BangumiBuiltinAppSecret
	t.Cleanup(func() {
		BangumiBuiltinAppID, BangumiBuiltinAppSecret = oldID, oldSecret
	})
	BangumiBuiltinAppID, BangumiBuiltinAppSecret = "", ""
	if BangumiHasBuiltinCredentials() {
		t.Error("空变量不应视为已内置凭据")
	}
	if id, secret := BangumiEffectiveCredentials("cfg-id", "cfg-secret"); id != "cfg-id" || secret != "cfg-secret" {
		t.Errorf("未内置凭据应回退配置值: %q / %q", id, secret)
	}
	BangumiBuiltinAppID, BangumiBuiltinAppSecret = "builtin-id", "builtin-secret"
	if !BangumiHasBuiltinCredentials() {
		t.Error("填了 App ID / Secret 应视为已内置凭据")
	}
	if id, secret := BangumiEffectiveCredentials("cfg-id", "cfg-secret"); id != "builtin-id" || secret != "builtin-secret" {
		t.Errorf("内置凭据应优先于配置值: %q / %q", id, secret)
	}
}

func TestHikarinagiPKCEAndAuthorizeURL(t *testing.T) {
	verifier, challenge, err := GeneratePKCE()
	if err != nil {
		t.Fatalf("生成 PKCE 失败: %v", err)
	}
	if len(verifier) != 43 {
		t.Errorf("code_verifier 长度应为 43（32 字节 base64url 无填充），实际 %d", len(verifier))
	}
	sum := sha256.Sum256([]byte(verifier))
	if want := base64.RawURLEncoding.EncodeToString(sum[:]); challenge != want {
		t.Errorf("code_challenge 不是 verifier 的 S256: got=%s want=%s", challenge, want)
	}
	verifier2, _, err := GeneratePKCE()
	if err != nil {
		t.Fatalf("第二次生成 PKCE 失败: %v", err)
	}
	if verifier2 == verifier {
		t.Error("两次生成的 code_verifier 不应相同")
	}

	authURL := BuildHikarinagiAuthorizeURL(HikarinagiPublicClientID, OAuthRedirectURI, HikarinagiDefaultScope, "state-1", "nonce-1", challenge)
	u, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("授权 URL 解析失败: %v", err)
	}
	q := u.Query()
	checks := map[string]string{
		"response_type":         "code",
		"client_id":             HikarinagiPublicClientID,
		"redirect_uri":          OAuthRedirectURI,
		"scope":                 HikarinagiDefaultScope,
		"prompt":                "consent",
		"state":                 "state-1",
		"nonce":                 "nonce-1",
		"code_challenge":        challenge,
		"code_challenge_method": "S256",
	}
	for key, want := range checks {
		if got := q.Get(key); got != want {
			t.Errorf("授权 URL 参数 %s = %q，期望 %q", key, got, want)
		}
	}
	if u.Scheme != "https" || u.Host != "id.hikarinagi.org" || u.Path != "/oidc/auth" {
		t.Errorf("授权端点不对: %s", authURL)
	}
	if !strings.Contains(HikarinagiDefaultScope, "offline_access") {
		t.Error("默认 scope 应包含 offline_access（才能拿到 refresh_token）")
	}
}

func TestHikarinagiExchangeRefreshAndEnsure(t *testing.T) {
	clearBuiltinHikarinagiClientID(t)
	ctx := context.Background()
	db := newTestDB(t)
	verifier, _, err := GeneratePKCE()
	if err != nil {
		t.Fatalf("生成 PKCE 失败: %v", err)
	}
	nonce := "nonce-123"
	var mu sync.Mutex
	exchangeCalls, refreshCalls := 0, 0
	var lastForm map[string]string
	var gotBasicUser, gotBasicPass string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gotBasicUser, gotBasicPass, _ = r.BasicAuth()
		mu.Lock()
		lastForm = map[string]string{}
		for k := range r.Form {
			lastForm[k] = r.Form.Get(k)
		}
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.Form.Get("grant_type") {
		case "authorization_code":
			mu.Lock()
			exchangeCalls++
			mu.Unlock()
			if r.Form.Get("client_id") != HikarinagiPublicClientID ||
				r.Form.Get("code") != "code-123" ||
				r.Form.Get("redirect_uri") != OAuthRedirectURI ||
				r.Form.Get("code_verifier") != verifier {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"code_verifier 或 redirect_uri 不正确"}`))
				return
			}
			idToken := testIDToken(t, map[string]any{
				"sub":      "u-1001",
				"nickname": "测试昵称",
				"name":     "Test User",
				"picture":  "https://img.example/avatar.png",
				"nonce":    nonce,
			})
			_, _ = w.Write([]byte(`{"access_token":"at1","token_type":"Bearer","expires_in":3600,"refresh_token":"rt1","id_token":"` + idToken + `","scope":"` + HikarinagiDefaultScope + `"}`))
		case "refresh_token":
			mu.Lock()
			refreshCalls++
			mu.Unlock()
			if r.Form.Get("client_id") != HikarinagiPublicClientID || r.Form.Get("refresh_token") != "rt1" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"refresh_token 已失效"}`))
				return
			}
			_, _ = w.Write([]byte(`{"access_token":"at2","token_type":"Bearer","expires_in":3600,"refresh_token":"rt2","scope":"` + HikarinagiDefaultScope + `"}`))
		default:
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"unsupported_grant_type","error_description":"grant_type 不正确"}`))
		}
	}))
	defer server.Close()
	old := HikarinagiTokenURL
	HikarinagiTokenURL = server.URL
	t.Cleanup(func() { HikarinagiTokenURL = old })

	// 1) 授权码 + PKCE 换用户级令牌并落库（公共客户端：不发送 client_secret / Basic 认证）。
	cfg := SourceAuthConfig{}
	updated, err := ExchangeHikarinagiCode(ctx, db, nil, cfg, "code-123", verifier, nonce)
	if err != nil {
		t.Fatalf("授权码换令牌失败: %v", err)
	}
	if updated.AccessToken != "at1" || updated.RefreshToken != "rt1" || updated.UserID != "u-1001" ||
		updated.AccountName != "测试昵称" || updated.AccountAvatar != "https://img.example/avatar.png" {
		t.Errorf("换令牌结果不对: %+v", updated)
	}
	if updated.ClientID != HikarinagiPublicClientID || updated.ClientSecret != "" || updated.RedirectURI != OAuthRedirectURI {
		t.Errorf("公共客户端配置不对: %+v", updated)
	}
	if gotBasicUser != "" || gotBasicPass != "" {
		t.Errorf("公共客户端不应发送 Basic 认证: user=%q pass=%q", gotBasicUser, gotBasicPass)
	}
	mu.Lock()
	if exchangeCalls != 1 || lastForm["redirect_uri"] != OAuthRedirectURI {
		t.Errorf("换令牌请求不对: calls=%d form=%v", exchangeCalls, lastForm)
	}
	mu.Unlock()
	saved, err := LoadSourceAuthConfig(ctx, db, database.SourceHikarinagi)
	if err != nil || saved.AccessToken != "at1" || saved.RefreshToken != "rt1" || saved.IDToken == "" || saved.AccountName != "测试昵称" {
		t.Fatalf("令牌/账号信息未正确落库: %+v, %v", saved, err)
	}

	// 2) 令牌未过期：直接返回，不刷新。
	token, err := EnsureHikarinagiAccessToken(ctx, db, nil)
	if err != nil || token != "at1" {
		t.Fatalf("有效令牌应直接返回: %q, %v", token, err)
	}
	mu.Lock()
	if refreshCalls != 0 {
		t.Errorf("有效令牌不应刷新，实际 %d 次", refreshCalls)
	}
	mu.Unlock()

	// 3) 令牌过期 + 有 refresh_token：自动刷新，refresh_token 必须轮换覆盖。
	saved.ExpiresAt = time.Now().Add(-time.Minute).Format(time.RFC3339)
	if err := SaveSourceAuthConfig(ctx, db, database.SourceHikarinagi, saved); err != nil {
		t.Fatalf("写入过期配置失败: %v", err)
	}
	token, err = EnsureHikarinagiAccessToken(ctx, db, nil)
	if err != nil || token != "at2" {
		t.Fatalf("过期后应自动刷新: %q, %v", token, err)
	}
	mu.Lock()
	if refreshCalls != 1 || lastForm["client_id"] != HikarinagiPublicClientID || lastForm["refresh_token"] != "rt1" {
		t.Errorf("刷新请求不对: calls=%d form=%v", refreshCalls, lastForm)
	}
	mu.Unlock()
	refreshed, _ := LoadSourceAuthConfig(ctx, db, database.SourceHikarinagi)
	if refreshed.AccessToken != "at2" || refreshed.RefreshToken != "rt2" {
		t.Errorf("刷新后令牌未落库（refresh_token 应轮换）: %+v", refreshed)
	}

	// 4) 401 使 access_token 失效：只清 accessToken/expiresAt，保留 refresh_token；下次 Ensure 自动刷新。
	if err := InvalidateHikarinagiToken(ctx, db); err != nil {
		t.Fatalf("使令牌失效失败: %v", err)
	}
	invalidated, _ := LoadSourceAuthConfig(ctx, db, database.SourceHikarinagi)
	if invalidated.AccessToken != "" || invalidated.ExpiresAt != "" || invalidated.RefreshToken != "rt2" {
		t.Errorf("失效应只清 accessToken/expiresAt 并保留 refreshToken: %+v", invalidated)
	}
	if !HikarinagiHasUserAuth(invalidated) {
		t.Error("保留 refreshToken 时应仍视为用户级登录态")
	}

	// 5) 旧的应用级令牌配置（无 refreshToken / idToken）不算用户级登录态。
	if HikarinagiHasUserAuth(SourceAuthConfig{AccessToken: "app-token", ExpiresAt: time.Now().Add(time.Hour).Format(time.RFC3339), Scope: "catalog:full"}) {
		t.Error("旧应用级令牌不应被视为用户级登录态")
	}
}

func TestHikarinagiNonceMismatchRejected(t *testing.T) {
	clearBuiltinHikarinagiClientID(t)
	ctx := context.Background()
	db := newTestDB(t)
	verifier, _, _ := GeneratePKCE()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		idToken := testIDToken(t, map[string]any{"sub": "u1", "nickname": "x", "nonce": "other-nonce"})
		_, _ = w.Write([]byte(`{"access_token":"at","expires_in":3600,"refresh_token":"rt","id_token":"` + idToken + `"}`))
	}))
	defer server.Close()
	old := HikarinagiTokenURL
	HikarinagiTokenURL = server.URL
	t.Cleanup(func() { HikarinagiTokenURL = old })

	if _, err := ExchangeHikarinagiCode(ctx, db, nil, SourceAuthConfig{}, "code", verifier, "expected-nonce"); err == nil || !strings.Contains(err.Error(), "nonce") {
		t.Errorf("nonce 不匹配应报错: %v", err)
	}
	saved, _ := LoadSourceAuthConfig(ctx, db, database.SourceHikarinagi)
	if saved.AccessToken != "" || saved.RefreshToken != "" {
		t.Errorf("nonce 不匹配时不应落库令牌: %+v", saved)
	}
}

func TestHikarinagiRefreshInvalidGrantClearsTokens(t *testing.T) {
	clearBuiltinHikarinagiClientID(t)
	ctx := context.Background()
	db := newTestDB(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"refresh_token 已失效"}`))
	}))
	defer server.Close()
	old := HikarinagiTokenURL
	HikarinagiTokenURL = server.URL
	t.Cleanup(func() { HikarinagiTokenURL = old })

	if err := SaveSourceAuthConfig(ctx, db, database.SourceHikarinagi, SourceAuthConfig{
		AccessToken:  "old",
		RefreshToken: "bad-refresh",
		ExpiresAt:    time.Now().Add(-time.Minute).Format(time.RFC3339),
		Scope:        HikarinagiDefaultScope,
	}); err != nil {
		t.Fatalf("写入配置失败: %v", err)
	}
	_, err := EnsureHikarinagiAccessToken(ctx, db, nil)
	if err == nil || !strings.Contains(err.Error(), "重新授权") {
		t.Errorf("刷新失效应提示重新授权: %v", err)
	}
	saved, _ := LoadSourceAuthConfig(ctx, db, database.SourceHikarinagi)
	if saved.AccessToken != "" || saved.RefreshToken != "" {
		t.Errorf("invalid_grant 后应清掉令牌: %+v", saved)
	}
}

func TestDPAPIStorageEncryptsSensitiveFields(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	cfg := SourceAuthConfig{
		ClientID:      "cid",
		ClientSecret:  "plain-client-secret",
		AccessToken:   "plain-access-token",
		RefreshToken:  "plain-refresh-token",
		IDToken:       "plain-id-token",
		ExpiresAt:     time.Now().Add(time.Hour).Format(time.RFC3339),
		Scope:         "openid profile offline_access catalog:full",
		UserID:        "42",
		AccountName:   "昵称",
		AccountAvatar: "https://img/avatar.png",
	}
	if err := SaveSourceAuthConfig(ctx, db, database.SourceBangumi, cfg); err != nil {
		t.Fatalf("保存配置失败: %v", err)
	}
	raw, err := db.GetSetting(ctx, SourceAuthSettingKey(database.SourceBangumi))
	if err != nil {
		t.Fatalf("读取原始设置失败: %v", err)
	}
	for _, plain := range []string{"plain-client-secret", "plain-access-token", "plain-refresh-token", "plain-id-token"} {
		if strings.Contains(raw, plain) {
			t.Errorf("落库 JSON 不应包含明文 %q: %s", plain, raw)
		}
	}
	if !strings.Contains(raw, "dpapi:") {
		t.Errorf("敏感字段应以 dpapi: 密文保存: %s", raw)
	}
	loaded, err := LoadSourceAuthConfig(ctx, db, database.SourceBangumi)
	if err != nil {
		t.Fatalf("读取配置失败: %v", err)
	}
	if loaded.ClientSecret != cfg.ClientSecret || loaded.AccessToken != cfg.AccessToken ||
		loaded.RefreshToken != cfg.RefreshToken || loaded.IDToken != cfg.IDToken ||
		loaded.AccountName != "昵称" || loaded.AccountAvatar != "https://img/avatar.png" {
		t.Errorf("解密后配置与原文不一致: %+v", loaded)
	}

	// 兼容旧版明文 JSON：没有 dpapi: 前缀时原样读取。
	legacy := `{"clientId":"old","clientSecret":"legacy-secret","accessToken":"legacy-token"}`
	if err := db.SetSetting(ctx, SourceAuthSettingKey(database.SourceBangumi), legacy); err != nil {
		t.Fatalf("写入旧明文配置失败: %v", err)
	}
	oldCfg, err := LoadSourceAuthConfig(ctx, db, database.SourceBangumi)
	if err != nil || oldCfg.ClientSecret != "legacy-secret" || oldCfg.AccessToken != "legacy-token" {
		t.Errorf("旧明文配置应可读取: %+v, %v", oldCfg, err)
	}
}

func TestBangumiExchangeRefreshAndEnsure(t *testing.T) {
	clearBangumiBuiltinCredentials(t)
	ctx := context.Background()
	db := newTestDB(t)
	var mu sync.Mutex
	exchangeCalls, refreshCalls := 0, 0
	var lastForm map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		mu.Lock()
		lastForm = map[string]string{}
		for k := range r.Form {
			lastForm[k] = r.Form.Get(k)
		}
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.Form.Get("grant_type") {
		case "authorization_code":
			mu.Lock()
			exchangeCalls++
			mu.Unlock()
			_, _ = w.Write([]byte(`{"access_token":"at1","expires_in":3600,"token_type":"Bearer","refresh_token":"rt1","user_id":12345}`))
		case "refresh_token":
			mu.Lock()
			refreshCalls++
			mu.Unlock()
			_, _ = w.Write([]byte(`{"access_token":"at2","expires_in":3600,"token_type":"Bearer","refresh_token":"rt2","user_id":"12345"}`))
		default:
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"grant_type 不正确"}`))
		}
	}))
	defer server.Close()
	old := BangumiOAuthTokenURL
	BangumiOAuthTokenURL = server.URL
	t.Cleanup(func() { BangumiOAuthTokenURL = old })

	// 1) 授权码换取令牌并落库；redirect_uri 固定 silverroom://callback。
	cfg := SourceAuthConfig{ClientID: "cid", ClientSecret: "csecret"}
	updated, err := ExchangeBangumiCode(ctx, db, nil, cfg, "code-123")
	if err != nil {
		t.Fatalf("授权码换令牌失败: %v", err)
	}
	if updated.AccessToken != "at1" || updated.RefreshToken != "rt1" || updated.UserID != "12345" {
		t.Errorf("换令牌结果不对: %+v", updated)
	}
	if updated.RedirectURI != BangumiRedirectURI {
		t.Errorf("redirect_uri 应为固定回调地址: %q", updated.RedirectURI)
	}
	mu.Lock()
	if exchangeCalls != 1 || lastForm["code"] != "code-123" || lastForm["client_id"] != "cid" ||
		lastForm["client_secret"] != "csecret" || lastForm["redirect_uri"] != BangumiRedirectURI {
		t.Errorf("授权码请求表单不对: %v", lastForm)
	}
	mu.Unlock()
	saved, err := LoadSourceAuthConfig(ctx, db, database.SourceBangumi)
	if err != nil || saved.AccessToken != "at1" || saved.RefreshToken != "rt1" || saved.UserID != "12345" {
		t.Fatalf("tokens 未落库: %+v, %v", saved, err)
	}

	// 2) 令牌未过期：直接返回，不刷新。
	token, err := EnsureBangumiAccessToken(ctx, db, nil)
	if err != nil || token != "at1" {
		t.Fatalf("有效令牌应直接返回: %q, %v", token, err)
	}
	mu.Lock()
	if refreshCalls != 0 {
		t.Errorf("有效令牌不应刷新，实际 %d 次", refreshCalls)
	}
	mu.Unlock()

	// 3) 令牌过期 + 有 refresh_token：自动刷新并落库（官方要求刷新也带 redirect_uri）。
	saved.ExpiresAt = time.Now().Add(-time.Minute).Format(time.RFC3339)
	if err := SaveSourceAuthConfig(ctx, db, database.SourceBangumi, saved); err != nil {
		t.Fatalf("写入过期配置失败: %v", err)
	}
	token, err = EnsureBangumiAccessToken(ctx, db, nil)
	if err != nil || token != "at2" {
		t.Fatalf("过期后应自动刷新: %q, %v", token, err)
	}
	mu.Lock()
	if refreshCalls != 1 || lastForm["refresh_token"] != "rt1" || lastForm["redirect_uri"] != BangumiRedirectURI {
		t.Errorf("刷新请求不对: calls=%d form=%v", refreshCalls, lastForm)
	}
	mu.Unlock()
	refreshed, _ := LoadSourceAuthConfig(ctx, db, database.SourceBangumi)
	if refreshed.AccessToken != "at2" || refreshed.RefreshToken != "rt2" || refreshed.UserID != "12345" {
		t.Errorf("刷新后令牌未落库: %+v", refreshed)
	}

	// 4) 过期但没有 refresh_token：按匿名处理（空串 + nil），不报错。
	refreshed.ExpiresAt = time.Now().Add(-time.Minute).Format(time.RFC3339)
	refreshed.RefreshToken = ""
	if err := SaveSourceAuthConfig(ctx, db, database.SourceBangumi, refreshed); err != nil {
		t.Fatalf("写入配置失败: %v", err)
	}
	token, err = EnsureBangumiAccessToken(ctx, db, nil)
	if err != nil || token != "" {
		t.Errorf("过期且无 refresh_token 应返回空串走匿名: %q, %v", token, err)
	}

	// 5) 没有任何配置：匿名（空串 + nil）。
	emptyDB := newTestDB(t)
	token, err = EnsureBangumiAccessToken(ctx, emptyDB, nil)
	if err != nil || token != "" {
		t.Errorf("未登录应返回空串走匿名: %q, %v", token, err)
	}
}

func TestBangumiRefreshError(t *testing.T) {
	clearBangumiBuiltinCredentials(t)
	ctx := context.Background()
	db := newTestDB(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"refresh_token 已失效"}`))
	}))
	defer server.Close()
	old := BangumiOAuthTokenURL
	BangumiOAuthTokenURL = server.URL
	t.Cleanup(func() { BangumiOAuthTokenURL = old })

	if err := SaveSourceAuthConfig(ctx, db, database.SourceBangumi, SourceAuthConfig{
		ClientID:     "cid",
		ClientSecret: "csecret",
		AccessToken:  "old",
		RefreshToken: "bad-refresh",
		ExpiresAt:    time.Now().Add(-time.Minute).Format(time.RFC3339),
	}); err != nil {
		t.Fatalf("写入配置失败: %v", err)
	}
	_, err := EnsureBangumiAccessToken(ctx, db, nil)
	if err == nil || !strings.Contains(err.Error(), "refresh_token 已失效") {
		t.Errorf("刷新失败应返回含详情的错误: %v", err)
	}
}

func TestFetchBangumiProfile(t *testing.T) {
	var gotAuth, gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":10086,"username":"u_name","nickname":"昵称君","avatar":{"large":"https://lain.bgm.tv/large.jpg","medium":"https://lain.bgm.tv/medium.jpg","small":"https://lain.bgm.tv/small.jpg"}}`))
	}))
	defer server.Close()
	oldBase := BangumiAPIBase
	BangumiAPIBase = server.URL
	t.Cleanup(func() { BangumiAPIBase = oldBase })

	profile, err := FetchBangumiProfile(context.Background(), nil, "token-abc")
	if err != nil {
		t.Fatalf("获取 Bangumi 用户资料失败: %v", err)
	}
	if gotPath != "/me" || gotAuth != "Bearer token-abc" {
		t.Errorf("请求不对: path=%q auth=%q", gotPath, gotAuth)
	}
	if profile.UserID != "10086" || profile.Nickname != "昵称君" || profile.Avatar != "https://lain.bgm.tv/medium.jpg" {
		t.Errorf("资料解析不对: %+v", profile)
	}
}
