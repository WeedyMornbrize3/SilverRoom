// internal/service/getMeta/hikarinagi_test.go
//
// Hikarinagi 源离线单测：令牌换取/缓存/过期重取、401 重试、统一信封错误、搜索与详情映射。

package getmeta

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"SilverRoom/internal/database"
)

const hikarinagiDetailFixture = `{
  "id": 42,
  "origin_title": "オリジナルタイトル",
  "trans_title": "中文标题",
  "en_title": "English Title",
  "aliases": ["别名"],
  "origin_intro": "日文简介。\r\n\r\n\r\n\r\n第二段。",
  "trans_intro": "",
  "en_intro": "English intro",
  "covers": [
    {"url": "//imagesp.yurari.moe/cover.jpg", "width": 600, "height": 900, "votes": 10},
    {"url": "https://imagesp.yurari.moe/cover2.jpg", "width": 600, "height": 900, "votes": 2}
  ],
  "images": [
    {"url": "//imagesp.yurari.moe/shot1.jpg", "width": 1920, "height": 1080},
    {"url": "https://imagesp.yurari.moe/shot2.jpg", "width": 1920, "height": 1080}
  ],
  "tags": [
    {"name": "悬疑", "likes": 10},
    {"name": "恋爱", "likes": 30},
    {"name": "悬疑", "likes": 5}
  ],
  "developer": "开发社",
  "release_date": "2020-01-01",
  "release_date_precision": "YEAR",
  "rating": {"score": 9.0, "total": 88, "count": {"1": 0}},
  "nsfw": true,
  "release_status": "RELEASED",
  "dev_status": "RELEASED",
  "platforms": ["PC", "PC"],
  "adv_type": "ADV",
  "prices": [{"amount": 8800, "currency": "JPY", "tax_included": true, "version": "通常版"}]
}`

type hikarinagiTestServer struct {
	server      *httptest.Server
	mu          sync.Mutex
	tokenCalls  int
	searchCalls int
	validToken  string
	tokenReply  string
	searchReply func(w http.ResponseWriter, r *http.Request)
}

func newHikarinagiTestServer(t *testing.T) *hikarinagiTestServer {
	t.Helper()
	clearBuiltinHikarinagiClientID(t)
	ts := &hikarinagiTestServer{validToken: "token-1", tokenReply: "token-1"}
	ts.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/oidc/token":
			ts.mu.Lock()
			ts.tokenCalls++
			valid := ts.validToken
			reply := ts.tokenReply
			ts.mu.Unlock()
			_ = r.ParseForm()
			// 用户级令牌：公共客户端走 PKCE，刷新时只传 client_id + refresh_token。
			if r.Form.Get("grant_type") != "refresh_token" ||
				r.Form.Get("client_id") != HikarinagiPublicClientID ||
				r.Form.Get("refresh_token") == "" {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"invalid_client","error_description":"客户端凭据不正确"}`))
				return
			}
			_ = valid
			_, _ = w.Write([]byte(`{"access_token":"` + reply + `","token_type":"Bearer","expires_in":3600,"refresh_token":"rotated-refresh"}`))
		case strings.HasPrefix(r.URL.Path, "/v3/"):
			ts.mu.Lock()
			ts.searchCalls++
			ts.mu.Unlock()
			if r.Header.Get("Authorization") != "Bearer "+ts.validToken {
				w.WriteHeader(http.StatusUnauthorized)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"success": false,
					"error":   map[string]any{"code": "AUTH_TOKEN_INVALID", "message": "令牌无效或已过期"},
				})
				return
			}
			ts.mu.Lock()
			handler := ts.searchReply
			ts.mu.Unlock()
			if handler != nil {
				handler(w, r)
				return
			}
			switch {
			case r.URL.Path == "/v3/search":
				_, _ = w.Write([]byte(`{
					"success": true,
					"data": {
						"items": [
							{"id": 42, "title": "中文标题", "subtitle": "副标题", "developer": "开发社", "cover": {"url": "//imagesp.yurari.moe/cover.jpg"}, "type": "galgame"},
							{"id": 43, "title": "", "subtitle": "只有副标题", "cover": {"url": "https://imagesp.yurari.moe/c43.jpg"}, "type": "galgame"}
						],
						"meta": {"page": 2, "page_size": 20, "item_count": 2, "total_items": 41, "total_pages": 3}
					}
				}`))
			case r.URL.Path == "/v3/galgames/42":
				_, _ = w.Write([]byte(`{"success": true, "data": ` + hikarinagiDetailFixture + `}`))
			case r.URL.Path == "/v3/galgames/42/characters":
				_, _ = w.Write([]byte(`{"success":true,"data":[{"role":"MAIN","character":{"id":101,"name":"Heroine","trans_name":"女主角","image":{"url":"//imagesp.yurari.moe/ch.jpg"}},"actors":[{"id":201,"name":"Voice","trans_name":"声优名","image":{"url":"//imagesp.yurari.moe/cv.jpg"}}]}]}`))
			case r.URL.Path == "/v3/galgames/42/staff":
				_, _ = w.Write([]byte(`{"success":true,"data":[{"code":"SC","role":"SCENARIO","person":{"id":301,"name":"Writer","trans_name":"剧本家","image":{"url":"//imagesp.yurari.moe/st.jpg"}}}]}`))
			case r.URL.Path == "/v3/galgames/42/relations":
				_, _ = w.Write([]byte(`{"success":true,"data":[{"relation":"SEQUEL","galgame":{"id":43,"origin_title":"続編","trans_title":"续作","nsfw":false,"release_date":"2021-01-01","covers":[{"url":"//imagesp.yurari.moe/rel.jpg"}]}}]}`))
			case r.URL.Path == "/v3/galgames/42/developers":
				_, _ = w.Write([]byte(`{"success":true,"data":[{"id":501,"name":"开发社","country":"JP","website":"https://example.com","type":"COMPANY","logo":{"url":"//imagesp.yurari.moe/logo.jpg"}}]}`))
			case r.URL.Path == "/v3/galgames/42/producers":
				_, _ = w.Write([]byte(`{"success":true,"data":[{"role":"PUBLISHER","note":"发行","producer":{"id":601,"name":"Publisher","trans_name":"发行商","image":{"url":"//imagesp.yurari.moe/pub.jpg"}}}]}`))
			default:
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"success": false, "error": {"code": "COMMON_NOT_FOUND", "message": "资源不存在"}}`))
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	oldToken, oldAPI := HikarinagiTokenURL, HikarinagiAPIBase
	HikarinagiTokenURL = ts.server.URL + "/oidc/token"
	HikarinagiAPIBase = ts.server.URL + "/v3"
	t.Cleanup(func() {
		HikarinagiTokenURL = oldToken
		HikarinagiAPIBase = oldAPI
		ts.server.Close()
	})
	return ts
}

func seedHikarinagiAuth(t *testing.T, db *database.SQLiteService, cfg SourceAuthConfig) {
	t.Helper()
	if err := SaveSourceAuthConfig(context.Background(), db, database.SourceHikarinagi, cfg); err != nil {
		t.Fatalf("写入 Hikarinagi 授权配置失败: %v", err)
	}
}

func TestHikarinagiSearchDetailAndTokenCache(t *testing.T) {
	ctx := context.Background()
	ts := newHikarinagiTestServer(t)
	db := newTestDB(t)
	seedHikarinagiAuth(t, db, SourceAuthConfig{
		AccessToken:  "expired-token",
		RefreshToken: "refresh-1",
		IDToken:      "id-token-1",
		ExpiresAt:    time.Now().Add(-time.Hour).Format(time.RFC3339),
		Scope:        HikarinagiDefaultScope,
	})
	api := &MetaApiService{DB: db}

	res, err := api.SearchHikarinagi(ctx, "测试", 2)
	if err != nil {
		t.Fatalf("Hikarinagi 搜索失败: %v", err)
	}
	if ts.tokenCalls != 1 {
		t.Fatalf("首次调用应刷新一次令牌，实际 %d 次", ts.tokenCalls)
	}
	saved, err := LoadSourceAuthConfig(ctx, db, database.SourceHikarinagi)
	if err != nil {
		t.Fatalf("读取授权配置失败: %v", err)
	}
	if saved.AccessToken != "token-1" || saved.RefreshToken != "rotated-refresh" || saved.ExpiresAt == "" {
		t.Errorf("令牌未正确落库（refresh_token 应轮换）: %+v", saved)
	}
	if res.Source != "hikarinagi" || res.Page != 2 || res.PageCount != 3 || res.PerPage != 20 || res.Total != 41 {
		t.Errorf("分页结果不对: %+v", res)
	}
	if len(res.Results) != 2 {
		t.Fatalf("候选数量 = %d: %+v", len(res.Results), res.Results)
	}
	if res.Results[0].ID != "42" || res.Results[0].Name != "中文标题" || res.Results[0].Cover != "https://imagesp.yurari.moe/cover.jpg" {
		t.Errorf("第一条候选不对: %+v", res.Results[0])
	}
	if res.Results[1].Name != "只有副标题" {
		t.Errorf("title 为空时应退回 subtitle: %+v", res.Results[1])
	}

	work, err := api.FetchHikarinagiWork(ctx, "42")
	if err != nil {
		t.Fatalf("Hikarinagi 详情抓取失败: %v", err)
	}
	if ts.tokenCalls != 1 {
		t.Errorf("缓存令牌未过期时不应重复换取，token 调用 %d 次", ts.tokenCalls)
	}
	if work["id"] != "42" || work["name"] != "中文标题" {
		t.Errorf("编号/名称不对: %v / %v", work["id"], work["name"])
	}
	outline, ok := work["outline"].([]map[string]string)
	if !ok || len(outline) == 0 {
		t.Fatalf("outline 不对: %#v", work["outline"])
	}
	outlineMap := map[string]string{}
	for _, row := range outline {
		outlineMap[row["label"]] = row["value"]
	}
	wantOutline := map[string]string{
		"原名":   "オリジナルタイトル",
		"别名":   "别名",
		"平台":   "PC",
		"游戏类型": "ADV",
		"发售状态": "已发售",
		"开发状态": "已发售",
	}
	for label, want := range wantOutline {
		if got := outlineMap[label]; got != want {
			t.Errorf("outline[%s] = %q，期望 %q", label, got, want)
		}
	}
	if len(outlineMap) != len(wantOutline) {
		t.Errorf("outline 行数不对: %#v", outlineMap)
	}
	if work["summary"] != "日文简介。\n\n第二段。" {
		t.Errorf("summary 应退回 origin_intro 并清理空行: %q", work["summary"])
	}
	if work["maker"] != "开发社" || work["makerId"] != "501" || work["releaseDate"] != "2020-01-01" {
		t.Errorf("maker/makerId/releaseDate 不对: %v / %v / %v", work["maker"], work["makerId"], work["releaseDate"])
	}
	if work["price"] != "8800" || work["currency"] != "JPY" {
		t.Errorf("price/currency 不对: %v / %v", work["price"], work["currency"])
	}
	if chars, ok := work["hikarinagiCharacters"].([]hikarinagiCharacterEntry); !ok || len(chars) != 1 ||
		chars[0].Character.TransName != "女主角" || chars[0].Character.Image == nil ||
		chars[0].Character.Image.URL != "https://imagesp.yurari.moe/ch.jpg" ||
		len(chars[0].Actors) != 1 || chars[0].Actors[0].Image == nil ||
		chars[0].Actors[0].Image.URL != "https://imagesp.yurari.moe/cv.jpg" {
		t.Errorf("角色附加区块不对: %#v", work["hikarinagiCharacters"])
	}
	if staff, ok := work["hikarinagiStaff"].([]hikarinagiStaffEntry); !ok || len(staff) != 1 ||
		staff[0].Role != "SCENARIO" || staff[0].Person.TransName != "剧本家" ||
		staff[0].Person.Image == nil || staff[0].Person.Image.URL != "https://imagesp.yurari.moe/st.jpg" {
		t.Errorf("制作人员附加区块不对: %#v", work["hikarinagiStaff"])
	}
	if rels, ok := work["hikarinagiRelations"].([]hikarinagiRelationEntry); !ok || len(rels) != 1 ||
		rels[0].Relation != "SEQUEL" || rels[0].Galgame.ID != 43 || len(rels[0].Galgame.Covers) != 1 ||
		rels[0].Galgame.Covers[0].URL != "https://imagesp.yurari.moe/rel.jpg" {
		t.Errorf("关联作品附加区块不对: %#v", work["hikarinagiRelations"])
	}
	if devs, ok := work["hikarinagiDevelopers"].([]hikarinagiDeveloper); !ok || len(devs) != 1 ||
		devs[0].Name != "开发社" || devs[0].Logo == nil || devs[0].Logo.URL != "https://imagesp.yurari.moe/logo.jpg" {
		t.Errorf("开发商附加区块不对: %#v", work["hikarinagiDevelopers"])
	}
	if producers, ok := work["hikarinagiProducers"].([]hikarinagiProducerEntry); !ok || len(producers) != 1 ||
		producers[0].Role != "PUBLISHER" || producers[0].Producer.TransName != "发行商" ||
		producers[0].Producer.Image == nil || producers[0].Producer.Image.URL != "https://imagesp.yurari.moe/pub.jpg" {
		t.Errorf("发行商附加区块不对: %#v", work["hikarinagiProducers"])
	}
	if work["workType"] != "游戏" {
		t.Errorf("workType 不对: %v", work["workType"])
	}
	if work["webRating"] != 4.5 || work["webRatingCount"] != 88 {
		t.Errorf("评分换算不对（9.0/2=4.5）: %v / %v", work["webRating"], work["webRatingCount"])
	}
	if work["coverUrl"] != "https://imagesp.yurari.moe/cover.jpg" {
		t.Errorf("封面应取 covers[0] 且补全协议: %v", work["coverUrl"])
	}
	previews, ok := work["previewImages"].([]string)
	if !ok || len(previews) != 2 || previews[0] != "https://imagesp.yurari.moe/shot1.jpg" || previews[1] != "https://imagesp.yurari.moe/shot2.jpg" {
		t.Errorf("previewImages 不对: %#v", work["previewImages"])
	}
	if work["sourceUrl"] != "https://www.hikarinagi.org/galgames/42" {
		t.Errorf("sourceUrl 不对: %v", work["sourceUrl"])
	}
	if work["ageRating"] != "R18" {
		t.Errorf("nsfw=true 应给 R18: %v", work["ageRating"])
	}
	if work["fetchedAt"] == "" {
		t.Error("fetchedAt 为空")
	}
	tags, ok := work["tags"].([]string)
	if !ok || len(tags) != 2 || tags[0] != "恋爱" || tags[1] != "悬疑" {
		t.Errorf("tags 应按 likes 降序去重: %#v", work["tags"])
	}
	raw, ok := work["hikarinagi"].(map[string]any)
	if !ok || raw["origin_title"] != "オリジナルタイトル" {
		t.Errorf("hikarinagi 原始 JSON 未保留: %#v", work["hikarinagi"])
	}
}

func TestHikarinagiExpiredTokenRefetches(t *testing.T) {
	ctx := context.Background()
	ts := newHikarinagiTestServer(t)
	ts.tokenReply = "new-token"
	ts.validToken = "new-token"
	db := newTestDB(t)
	seedHikarinagiAuth(t, db, SourceAuthConfig{
		AccessToken:  "expired-token",
		RefreshToken: "refresh-1",
		IDToken:      "id-token-1",
		ExpiresAt:    time.Now().Add(-time.Hour).Format(time.RFC3339),
		Scope:        HikarinagiDefaultScope,
	})
	api := &MetaApiService{DB: db}
	if _, err := api.SearchHikarinagi(ctx, "测试", 1); err != nil {
		t.Fatalf("过期令牌应自动换取后成功: %v", err)
	}
	if ts.tokenCalls != 1 {
		t.Errorf("过期令牌应重新换取一次，实际 %d 次", ts.tokenCalls)
	}
	saved, _ := LoadSourceAuthConfig(ctx, db, database.SourceHikarinagi)
	if saved.AccessToken != "new-token" {
		t.Errorf("新令牌未落库: %+v", saved)
	}
}

func TestHikarinagi401RetryAfterInvalidate(t *testing.T) {
	ctx := context.Background()
	ts := newHikarinagiTestServer(t)
	ts.validToken = "fresh-token"
	ts.tokenReply = "fresh-token"
	db := newTestDB(t)
	// 本地缓存的令牌看起来没过期，但服务端已判定无效（被撤销 / 提前失效）。
	seedHikarinagiAuth(t, db, SourceAuthConfig{
		AccessToken:  "stale-token",
		RefreshToken: "refresh-1",
		IDToken:      "id-token-1",
		ExpiresAt:    time.Now().Add(time.Hour).Format(time.RFC3339),
		Scope:        HikarinagiDefaultScope,
	})
	api := &MetaApiService{DB: db}
	if _, err := api.SearchHikarinagi(ctx, "测试", 1); err != nil {
		t.Fatalf("401 后应清缓存令牌、重换并重试一次: %v", err)
	}
	if ts.tokenCalls != 1 {
		t.Errorf("重试前应重新换取一次令牌，实际 %d 次", ts.tokenCalls)
	}
	if ts.searchCalls != 2 {
		t.Errorf("应请求两次（首次 401 + 重试成功），实际 %d 次", ts.searchCalls)
	}
	saved, _ := LoadSourceAuthConfig(ctx, db, database.SourceHikarinagi)
	if saved.AccessToken != "fresh-token" {
		t.Errorf("重换后的令牌未落库: %+v", saved)
	}
}

func TestHikarinagiEnvelopeAndRateLimitErrors(t *testing.T) {
	ctx := context.Background()
	ts := newHikarinagiTestServer(t)
	db := newTestDB(t)
	seedHikarinagiAuth(t, db, SourceAuthConfig{
		AccessToken:  "token-1",
		RefreshToken: "refresh-1",
		IDToken:      "id-token-1",
		ExpiresAt:    time.Now().Add(time.Hour).Format(time.RFC3339),
		Scope:        HikarinagiDefaultScope,
	})
	api := &MetaApiService{DB: db}

	// 200 但信封 success=false：应返回带错误码与 message 的中文错误。
	ts.searchReply = func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"success":false,"error":{"code":"AUTH_FORBIDDEN","message":"访问令牌缺少此端点所需的 scope：catalog:full"}}`))
	}
	_, err := api.SearchHikarinagi(ctx, "测试", 1)
	if err == nil || !strings.Contains(err.Error(), "AUTH_FORBIDDEN") || !strings.Contains(err.Error(), "catalog:full") {
		t.Errorf("信封错误未正确转为中文错误: %v", err)
	}

	// 429 限流：带上 Retry-After。
	ts.searchReply = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"success":false,"error":{"code":"COMMON_RATE_LIMITED","message":"请求过于频繁"}}`))
	}
	_, err = api.SearchHikarinagi(ctx, "测试", 1)
	if err == nil || !strings.Contains(err.Error(), "429") || !strings.Contains(err.Error(), "30") || !strings.Contains(err.Error(), "频繁") {
		t.Errorf("429 应返回带等待秒数的中文错误: %v", err)
	}
}

func TestHikarinagiRequiresAuth(t *testing.T) {
	db := newTestDB(t)
	api := &MetaApiService{DB: db}
	_, err := api.SearchHikarinagi(context.Background(), "测试", 1)
	if err == nil || !strings.Contains(err.Error(), "尚未授权 Hikarinagi") {
		t.Errorf("未配置授权应返回中文提示，实际: %v", err)
	}
}

func TestHikarinagiTokenExchangeErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid_client","error_description":"Client authentication failed"}`))
	}))
	defer server.Close()
	old := HikarinagiTokenURL
	HikarinagiTokenURL = server.URL
	t.Cleanup(func() { HikarinagiTokenURL = old })

	_, err := ExchangeHikarinagiCode(context.Background(), nil, nil, SourceAuthConfig{}, "bad-code", "bad-verifier", "nonce")
	if err == nil || !strings.Contains(err.Error(), "401") || !strings.Contains(err.Error(), "Client authentication failed") {
		t.Errorf("令牌换取 401 应返回含错误详情的中文错误: %v", err)
	}
}
