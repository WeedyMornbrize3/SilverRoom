// internal/service/getMeta/bangumi_test.go
//
// Bangumi 源离线单测：编号归一化、搜索、详情字段映射、令牌透传与错误处理。

package getmeta

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"SilverRoom/internal/database"
)

const bangumiSubjectFixture = `{
  "id": 123456,
  "type": 4,
  "name": "君と彼女と彼女の恋。",
  "name_cn": "你和她和她的恋爱。",
  "summary": "一段简介。\r\n\r\n\r\n\r\n第二段。",
  "date": "2013-06-28",
  "nsfw": true,
  "platform": "PC",
  "images": {
    "large": "https://lain.bgm.tv/pic/cover/l/xx.jpg",
    "common": "https://lain.bgm.tv/pic/cover/c/xx.jpg",
    "medium": "https://lain.bgm.tv/pic/cover/m/xx.jpg",
    "small": "https://lain.bgm.tv/pic/cover/s/xx.jpg",
    "grid": "https://lain.bgm.tv/pic/cover/g/xx.jpg"
  },
  "infobox": [
    {"key": "开发", "value": [{"v": "Nitro+"}, {"v": "Nitro+CHiRAL"}]},
    {"key": "发行", "value": "5pb."},
    {"key": "别名", "value": [{"v": "君彼"}]}
  ],
  "rating": {"rank": 100, "total": 1000, "count": {"1": 1}, "score": 8.4},
  "tags": [
    {"name": "悬疑", "count": 100, "total_count": 120},
    {"name": "恋爱", "count": 50, "total_count": 60},
    {"name": "悬疑", "count": 20, "total_count": 20}
  ],
  "collection": {"wish": 10}
}`

func TestNormalizeBangumiID(t *testing.T) {
	cases := map[string]string{
		"12345":   "12345",
		" 12345 ": "12345",
		"":        "",
		"abc":     "",
		"12a34":   "",
		"v17":     "",
		"RJ1234":  "",
	}
	for input, want := range cases {
		if got := NormalizeBangumiID(input); got != want {
			t.Errorf("NormalizeBangumiID(%q) = %q，期望 %q", input, got, want)
		}
	}
	if !LooksLikeBangumiID("12") || LooksLikeBangumiID("12x") || LooksLikeBangumiID("") {
		t.Error("LooksLikeBangumiID 判定不符合预期")
	}
}

func TestBangumiSearch(t *testing.T) {
	var gotMethod, gotPath, gotQuery string
	var gotBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		if r.Header.Get("User-Agent") == "" {
			t.Errorf("Bangumi 请求缺少 User-Agent")
		}
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"data": [
				{"id": 1, "type": 4, "name": "原题A", "name_cn": "中文A", "images": {"large": "https://img/a.jpg"}},
				{"id": 2, "type": 4, "name": "", "name_cn": "", "images": {"common": "//img/b.jpg"}},
				{"id": 3, "type": 4, "name": "原名C", "name_cn": "", "images": {"medium": "https://img/c.jpg"}}
			],
			"total": 45, "limit": 20, "offset": 40
		}`))
	}))
	defer server.Close()
	oldBase := BangumiAPIBase
	BangumiAPIBase = server.URL
	t.Cleanup(func() { BangumiAPIBase = oldBase })

	res, err := (&MetaApiService{}).SearchBangumi(context.Background(), "测试", 3)
	if err != nil {
		t.Fatalf("Bangumi 搜索失败: %v", err)
	}
	if gotMethod != http.MethodPost || gotPath != "/search/subjects" {
		t.Errorf("请求方法/路径不对: %s %s", gotMethod, gotPath)
	}
	if !strings.Contains(gotQuery, "limit=20") || !strings.Contains(gotQuery, "offset=40") {
		t.Errorf("分页参数不对: %s", gotQuery)
	}
	if gotBody["keyword"] != "测试" || gotBody["sort"] != "match" {
		t.Errorf("请求体不对: %v", gotBody)
	}
	filter, _ := gotBody["filter"].(map[string]any)
	types, _ := filter["type"].([]any)
	if len(types) != 1 || types[0].(float64) != 4 {
		t.Errorf("filter.type 应为 [4]: %v", filter)
	}
	if res.Source != "bangumi" || res.Page != 3 || res.PerPage != 20 || res.Total != 45 || res.PageCount != 3 {
		t.Errorf("分页结果不对: %+v", res)
	}
	if len(res.Results) != 2 {
		t.Fatalf("候选数量 = %d，期望 2（空名称应跳过）: %+v", len(res.Results), res.Results)
	}
	if res.Results[0].ID != "1" || res.Results[0].Name != "中文A" || res.Results[0].Cover != "https://img/a.jpg" {
		t.Errorf("第一条候选不对: %+v", res.Results[0])
	}
	if res.Results[1].ID != "3" || res.Results[1].Name != "原名C" || res.Results[1].Cover != "https://img/c.jpg" {
		t.Errorf("第二条候选不对（name_cn 空时应退回 name）: %+v", res.Results[1])
	}
}

func TestBangumiFetchWorkMappingAndToken(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	// 预置一个未过期的 Bangumi 令牌，验证详情请求带 Authorization: Bearer。
	if err := SaveSourceAuthConfig(ctx, db, database.SourceBangumi, SourceAuthConfig{
		ClientID:     "cid",
		ClientSecret: "csecret",
		AccessToken:  "bangumi-token",
		RefreshToken: "refresh",
		ExpiresAt:    time.Now().Add(2 * time.Hour).Format(time.RFC3339),
		UserID:       "100",
	}); err != nil {
		t.Fatalf("写入授权配置失败: %v", err)
	}

	var gotAuth, gotUA string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotUA = r.Header.Get("User-Agent")
		if r.URL.Path != "/subjects/123456" {
			t.Errorf("详情路径不对: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(bangumiSubjectFixture))
	}))
	defer server.Close()
	oldBase := BangumiAPIBase
	BangumiAPIBase = server.URL
	t.Cleanup(func() { BangumiAPIBase = oldBase })

	api := &MetaApiService{DB: db}
	work, err := api.FetchBangumiWork(ctx, "123456")
	if err != nil {
		t.Fatalf("Bangumi 详情抓取失败: %v", err)
	}
	if gotAuth != "Bearer bangumi-token" {
		t.Errorf("登录后详情请求应带 Bearer 令牌，实际 = %q", gotAuth)
	}
	if !strings.Contains(gotUA, "SilverRoom/") {
		t.Errorf("User-Agent 不符合要求: %q", gotUA)
	}
	if work["id"] != "123456" || work["name"] != "你和她和她的恋爱。" {
		t.Errorf("编号/名称不对: %v / %v", work["id"], work["name"])
	}
	outline, ok := work["outline"].([]map[string]string)
	if !ok || len(outline) != 1 || outline[0]["label"] != "原名" || outline[0]["value"] != "君と彼女と彼女の恋。" {
		t.Errorf("outline 不对: %#v", work["outline"])
	}
	if work["summary"] != "一段简介。\n\n第二段。" {
		t.Errorf("summary 清理不对: %q", work["summary"])
	}
	if work["workType"] != "游戏" || work["releaseDate"] != "2013-06-28" {
		t.Errorf("类型/发售日不对: %v / %v", work["workType"], work["releaseDate"])
	}
	if work["maker"] != "Nitro+ / Nitro+CHiRAL" {
		t.Errorf("maker 应从 infobox 的 []{v} 解析: %q", work["maker"])
	}
	if work["publisher"] != "5pb." {
		t.Errorf("publisher 应支持字符串 value: %q", work["publisher"])
	}
	if work["webRating"] != 4.2 || work["webRatingCount"] != 1000 {
		t.Errorf("评分换算不对（8.4/2=4.2）: %v / %v", work["webRating"], work["webRatingCount"])
	}
	if work["coverUrl"] != "https://lain.bgm.tv/pic/cover/l/xx.jpg" {
		t.Errorf("封面应优先 large: %v", work["coverUrl"])
	}
	if work["sourceUrl"] != "https://bgm.tv/subject/123456" {
		t.Errorf("sourceUrl 不对: %v", work["sourceUrl"])
	}
	if work["ageRating"] != "R18" {
		t.Errorf("nsfw=true 应给 R18: %v", work["ageRating"])
	}
	if work["fetchedAt"] == "" {
		t.Error("fetchedAt 为空")
	}
	tags, ok := work["tags"].([]string)
	if !ok || len(tags) != 2 || tags[0] != "悬疑" || tags[1] != "恋爱" {
		t.Errorf("tags 应按 count 降序去重: %#v", work["tags"])
	}
	raw, ok := work["bangumi"].(map[string]any)
	if !ok || raw["name_cn"] != "你和她和她的恋爱。" {
		t.Errorf("bangumi 原始 JSON 未保留: %#v", work["bangumi"])
	}

	// 无授权配置时应匿名请求（不带 Authorization）。
	gotAuth = "sentinel"
	anon := &MetaApiService{}
	if _, err := anon.FetchBangumiWork(ctx, "123456"); err != nil {
		t.Fatalf("匿名抓取失败: %v", err)
	}
	if gotAuth != "" {
		t.Errorf("匿名请求不应带 Authorization，实际 = %q", gotAuth)
	}
}

func TestBangumiFetchErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"title":"Too Many Requests","description":"rate limited"}`))
	}))
	defer server.Close()
	oldBase := BangumiAPIBase
	BangumiAPIBase = server.URL
	t.Cleanup(func() { BangumiAPIBase = oldBase })

	_, err := (&MetaApiService{}).FetchBangumiWork(context.Background(), "123456")
	if err == nil || !strings.Contains(err.Error(), "429") || !strings.Contains(err.Error(), "频繁") {
		t.Errorf("429 应返回中文错误，实际: %v", err)
	}
}

func TestBuildBangumiWorkWithoutNameCN(t *testing.T) {
	// name_cn 为空时 name 用原名，不生成 outline 行；nsfw=false 不给 ageRating。
	work := buildBangumiWork(bangumiSubject{
		ID:     7,
		Name:   "Original",
		Rating: bangumiRating{Score: 0, Total: 0},
		Tags:   nil,
	}, map[string]any{})
	if work["name"] != "Original" {
		t.Errorf("name_cn 空时应使用 name: %v", work["name"])
	}
	if _, exists := work["outline"]; exists {
		t.Errorf("name_cn 空时不应生成 outline: %#v", work["outline"])
	}
	if _, exists := work["ageRating"]; exists {
		t.Errorf("nsfw=false 不应给 ageRating: %#v", work["ageRating"])
	}
	if _, exists := work["webRating"]; exists {
		t.Errorf("评分 0 时不应写 webRating: %#v", work["webRating"])
	}
}
