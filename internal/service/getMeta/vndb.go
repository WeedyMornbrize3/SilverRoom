// internal/service/getMeta/vndb.go
//
// VNDB 数据源（Kana API v2，https://api.vndb.org/kana）。
//
// 与其他来源一样，这一层只负责「联网抓取 → 归一化成作品 map」，不写库：
//   - SearchVndbByKeyword：标题/别名模糊搜索（每页 10 条，带分页信息）；
//   - FetchVndbWork：按 vndbid（v17，或纯数字 17）取详情，并顺手抓
//     releases / characters（staff 已包含在 /vn 返回的 staff 字段里）。
//
// 字段口径（用户确认）：
//   - name = title（罗马字/英文），alttitle 放到 outline 的「原题」；
//   - webRating = rating / 20（0–5 星），webRatingCount = votecount；
//   - tags 只取 spoiler=0 且 rating>=1.5 的标签，按权重降序最多 30 个；
//   - summary = description 去掉 VNDB 格式标记后的纯文本；
//   - hero 大图优先 screenshots 第一张，没有则用封面 image.url（在 hero_image.go 里消费）。
//
// 原始数据完整保留在 work["vndb"] / work["vndbReleases"] / work["vndbCharacters"]。
package getmeta

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	vndbAPIBase          = "https://api.vndb.org/kana"
	vndbMaxResponseBytes = 16 << 20
	vndbSearchPageSize   = 10
	vndbTagMinRating     = 1.5
	vndbTagLimit         = 30
)

// ===== API 数据结构（只声明用得到的字段，其余留 raw） =====

type vndbImage struct {
	ID            string  `json:"id,omitempty"`
	URL           string  `json:"url"`
	Thumbnail     string  `json:"thumbnail,omitempty"`
	Dims          []int   `json:"dims,omitempty"`
	Sexual        float64 `json:"sexual,omitempty"`
	Violence      float64 `json:"violence,omitempty"`
	Votecount     int     `json:"votecount,omitempty"`
	ThumbnailDims []int   `json:"thumbnail_dims,omitempty"`
}

type vndbTitle struct {
	Lang     string `json:"lang"`
	Title    string `json:"title"`
	Latin    string `json:"latin"`
	Official bool   `json:"official"`
	Main     bool   `json:"main"`
}

type vndbTag struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Rating   float64 `json:"rating"`
	Spoiler  int     `json:"spoiler"`
	Category string  `json:"category"`
}

type vndbProducer struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Original  string   `json:"original"`
	Aliases   []string `json:"aliases"`
	Lang      string   `json:"lang"`
	Type      string   `json:"type"`
	Developer bool     `json:"developer"`
	Publisher bool     `json:"publisher"`
}

type vndbRelation struct {
	ID               string `json:"id"`
	Title            string `json:"title"`
	Alttitle         string `json:"alttitle"`
	Relation         string `json:"relation"`
	RelationOfficial bool   `json:"relation_official"`
}

type vndbExtlink struct {
	URL   string `json:"url"`
	Label string `json:"label"`
	Name  string `json:"name"`
	ID    any    `json:"id"`
}

type vndbStaff struct {
	ID       string `json:"id"`
	Aid      int    `json:"aid"`
	Name     string `json:"name"`
	Original string `json:"original"`
	Role     string `json:"role"`
	Note     string `json:"note"`
	Eid      *int   `json:"eid"`
	Lang     string `json:"lang"`
	Gender   string `json:"gender"`
	Ismain   bool   `json:"ismain"`
}

type vndbVn struct {
	ID          string         `json:"id"`
	Title       string         `json:"title"`
	Alttitle    string         `json:"alttitle"`
	Titles      []vndbTitle    `json:"titles"`
	Aliases     []string       `json:"aliases"`
	Olang       string         `json:"olang"`
	Devstatus   int            `json:"devstatus"`
	Released    *string        `json:"released"`
	Languages   []string       `json:"languages"`
	Platforms   []string       `json:"platforms"`
	Image       *vndbImage     `json:"image"`
	Length      *int           `json:"length"`
	LengthMin   *int           `json:"length_minutes"`
	LengthVotes int            `json:"length_votes"`
	Description *string        `json:"description"`
	Average     *float64       `json:"average"`
	Rating      *float64       `json:"rating"`
	Votecount   int            `json:"votecount"`
	Screenshots []vndbImage    `json:"screenshots"`
	Tags        []vndbTag      `json:"tags"`
	Developers  []vndbProducer `json:"developers"`
	Relations   []vndbRelation `json:"relations"`
	Staff       []vndbStaff    `json:"staff"`
	Extlinks    []vndbExtlink  `json:"extlinks"`
}

type vndbReleaseLanguage struct {
	Lang  string `json:"lang"`
	Title string `json:"title"`
	Latin string `json:"latin"`
	Mtl   bool   `json:"mtl"`
	Main  bool   `json:"main"`
}

type vndbReleaseMedia struct {
	Medium string `json:"medium"`
	Qty    int    `json:"qty"`
}

type vndbReleaseVn struct {
	ID    string `json:"id"`
	Rtype string `json:"rtype"`
}

type vndbRelease struct {
	ID         string                `json:"id"`
	Title      string                `json:"title"`
	Alttitle   string                `json:"alttitle"`
	Released   *string               `json:"released"`
	Languages  []vndbReleaseLanguage `json:"languages"`
	Platforms  []string              `json:"platforms"`
	Media      []vndbReleaseMedia    `json:"media"`
	Vns        []vndbReleaseVn       `json:"vns"`
	Producers  []vndbProducer        `json:"producers"`
	Minage     *int                  `json:"minage"`
	Voiced     *int                  `json:"voiced"`
	Engine     *string               `json:"engine"`
	Resolution any                   `json:"resolution"`
	Notes      *string               `json:"notes"`
	GTIN       *string               `json:"gtin"`
	Catalog    *string               `json:"catalog"`
	Official   *bool                 `json:"official"`
	HasEro     *bool                 `json:"has_ero"`
	Extlinks   []vndbExtlink         `json:"extlinks"`
}

type vndbCharacterTrait struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Spoiler int    `json:"spoiler"`
	Lie     bool   `json:"lie"`
}

type vndbCharacterVn struct {
	ID      string `json:"id"`
	Role    string `json:"role"`
	Spoiler int    `json:"spoiler"`
}

type vndbCharacter struct {
	ID          string               `json:"id"`
	Name        string               `json:"name"`
	Original    string               `json:"original"`
	Aliases     []string             `json:"aliases"`
	Description *string              `json:"description"`
	Image       *vndbImage           `json:"image"`
	BloodType   *string              `json:"blood_type"`
	Height      *int                 `json:"height"`
	Weight      *int                 `json:"weight"`
	Bust        *int                 `json:"bust"`
	Waist       *int                 `json:"waist"`
	Hips        *int                 `json:"hips"`
	Cup         *string              `json:"cup"`
	Age         *int                 `json:"age"`
	Birthday    []int                `json:"birthday"`
	Sex         []string             `json:"sex"`
	Gender      []string             `json:"gender"`
	Vns         []vndbCharacterVn    `json:"vns"`
	Traits      []vndbCharacterTrait `json:"traits"`
}

type vndbQueryResponse[T any] struct {
	Results []T  `json:"results"`
	More    bool `json:"more"`
	Count   int  `json:"count"`
}

// ===== HTTP =====

func (s *MetaService) vndbPost(ctx context.Context, endpoint string, payload any, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("拼装 VNDB 请求失败: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, vndbAPIBase+"/"+endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("构造 VNDB 请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", defaultUserAgent)

	resp, err := s.ensureClient().Do(req)
	if err != nil {
		return fmt.Errorf("请求 VNDB 接口失败: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, vndbMaxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("读取 VNDB 返回失败: %w", err)
	}
	if len(respBody) > vndbMaxResponseBytes {
		return fmt.Errorf("VNDB 返回的数据超过 %d 字节上限，已放弃", vndbMaxResponseBytes)
	}
	if resp.StatusCode != http.StatusOK {
		msg := strings.TrimSpace(string(respBody))
		if len(msg) > 240 {
			msg = msg[:240]
		}
		return fmt.Errorf("VNDB 接口返回 HTTP %d: %s", resp.StatusCode, msg)
	}
	if err := json.Unmarshal(respBody, out); err != nil {
		return fmt.Errorf("解析 VNDB 返回失败: %w", err)
	}
	return nil
}

// NormalizeVndbID 把 v17 / V17 / 17 统一成小写的 vndbid（v17）。
// 非法输入返回空串（不是错误）。
func NormalizeVndbID(raw string) string {
	text := strings.TrimSpace(strings.ToLower(raw))
	if text == "" {
		return ""
	}
	if strings.HasPrefix(text, "v") {
		text = text[1:]
	}
	if text == "" {
		return ""
	}
	for i := 0; i < len(text); i++ {
		if text[i] < '0' || text[i] > '9' {
			return ""
		}
	}
	return "v" + text
}

// LooksLikeVndbID 判断输入是否明确是一个 vndbid（v17 或纯数字 17）。
func LooksLikeVndbID(raw string) bool {
	return NormalizeVndbID(raw) != ""
}

// ===== 搜索 =====

type vndbSearchItem struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Alttitle  string  `json:"alttitle,omitempty"`
	Cover     string  `json:"cover,omitempty"`
	Released  string  `json:"released,omitempty"`
	Rating    float64 `json:"rating,omitempty"`
	Votecount int     `json:"votecount,omitempty"`
	Developer string  `json:"developer,omitempty"`
}

func (s *MetaService) searchVndb(ctx context.Context, keyword string, page int) (map[string]any, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, errors.New("请输入要搜索的游戏名或 VNDB 编号")
	}
	if page < 1 {
		page = 1
	}
	payload := map[string]any{
		"filters": []any{"search", "=", keyword},
		"fields":  "id,title,alttitle,image{url,thumbnail},released,rating,votecount,developers{id,name}",
		"sort":    "searchrank",
		"results": vndbSearchPageSize,
		"page":    page,
		"count":   true,
	}
	var resp vndbQueryResponse[vndbVn]
	if err := s.vndbPost(ctx, "vn", payload, &resp); err != nil {
		return nil, err
	}
	items := make([]vndbSearchItem, 0, len(resp.Results))
	for _, vn := range resp.Results {
		cover := ""
		if vn.Image != nil {
			cover = strings.TrimSpace(vn.Image.Thumbnail)
			if cover == "" {
				cover = strings.TrimSpace(vn.Image.URL)
			}
		}
		developer := ""
		if len(vn.Developers) > 0 {
			developer = vn.Developers[0].Name
		}
		released := ""
		if vn.Released != nil {
			released = *vn.Released
		}
		rating := 0.0
		if vn.Rating != nil {
			rating = *vn.Rating
		}
		items = append(items, vndbSearchItem{
			ID:        vn.ID,
			Name:      vn.Title,
			Alttitle:  vn.Alttitle,
			Cover:     cover,
			Released:  released,
			Rating:    rating,
			Votecount: vn.Votecount,
			Developer: developer,
		})
	}
	pageCount := 1
	if resp.Count > 0 {
		pageCount = (resp.Count + vndbSearchPageSize - 1) / vndbSearchPageSize
	} else if resp.More {
		pageCount = page + 1
	}
	return map[string]any{
		"query":     keyword,
		"page":      page,
		"pageCount": pageCount,
		"perPage":   vndbSearchPageSize,
		"total":     resp.Count,
		"results":   items,
	}, nil
}

// ===== 详情 =====

const vndbVnFields = "id,title,alttitle,titles{lang,title,latin,official,main},aliases,olang,devstatus,released,languages,platforms," +
	"image{id,url,dims,sexual,violence,votecount,thumbnail,thumbnail_dims}," +
	"length,length_minutes,length_votes,description,average,rating,votecount," +
	"screenshots{id,url,dims,sexual,violence,thumbnail,thumbnail_dims}," +
	"tags{id,name,rating,spoiler,category}," +
	"developers{id,name,original,aliases,lang,type}," +
	"relations{id,title,alttitle,relation,relation_official}," +
	"staff{id,aid,name,original,role,note,eid,lang,gender,ismain}," +
	"extlinks{url,label,name,id}"

const vndbReleaseFields = "id,title,alttitle,released,languages{lang,title,latin,mtl,main},platforms,media{medium,qty}," +
	"vns{id,rtype},producers{id,name,original,type,developer,publisher},minage,voiced,engine,resolution,notes," +
	"gtin,catalog,official,has_ero,extlinks{url,label,name,id}"

const vndbCharacterFields = "id,name,original,aliases,description,image{url,dims,sexual,violence}," +
	"blood_type,height,weight,bust,waist,hips,cup,age,birthday,sex,gender,vns{id,role,spoiler}," +
	"traits{id,name,spoiler,lie}"

func (s *MetaService) fetchVndbWork(ctx context.Context, rawID string) (map[string]any, error) {
	id := NormalizeVndbID(rawID)
	if id == "" {
		return nil, errors.New("VNDB 编号无效（应为 v17 这类 vndbid，或纯数字）")
	}

	var vnResp vndbQueryResponse[vndbVn]
	if err := s.vndbPost(ctx, "vn", map[string]any{
		"filters": []any{"id", "=", id},
		"fields":  vndbVnFields,
		"results": 1,
	}, &vnResp); err != nil {
		return nil, err
	}
	if len(vnResp.Results) == 0 {
		return nil, fmt.Errorf("VNDB 上找不到编号 %s 的作品", id)
	}
	vn := vnResp.Results[0]
	// 2026-12-19 用户「work界面hero不抓取多余轮播图 取第一张 去除轮播」：
	// hero 只用第一张截图；多余的截图不再保留到下游（previewImages / raw_json 都只留这一张）。
	if len(vn.Screenshots) > 1 {
		vn.Screenshots = vn.Screenshots[:1]
	}

	// releases / characters 各自独立容错：核心 VN 已经拿到了，附加数据失败不该让整条详情失败。
	releases := make([]vndbRelease, 0)
	var relResp vndbQueryResponse[vndbRelease]
	if err := s.vndbPost(ctx, "release", map[string]any{
		"filters": []any{"vn", "=", []any{"id", "=", id}},
		"fields":  vndbReleaseFields,
		"sort":    "released",
		"results": 50,
	}, &relResp); err == nil {
		releases = relResp.Results
	}

	characters := make([]vndbCharacter, 0)
	var charResp vndbQueryResponse[vndbCharacter]
	if err := s.vndbPost(ctx, "character", map[string]any{
		"filters": []any{"vn", "=", []any{"id", "=", id}},
		"fields":  vndbCharacterFields,
		"results": 50,
	}, &charResp); err == nil {
		characters = charResp.Results
	}

	return buildVndbWork(vn, releases, characters), nil
}

func buildVndbWork(vn vndbVn, releases []vndbRelease, characters []vndbCharacter) map[string]any {
	// #60：VNDB 标签在写库前统一翻成中文（raw 区块与 work["tags"] 都只存中文）
	if len(vn.Tags) > 0 {
		translated := make([]vndbTag, len(vn.Tags))
		copy(translated, vn.Tags)
		for i := range translated {
			translated[i].Name = translateVndbTagName(translated[i].Name)
		}
		vn.Tags = translated
	}
	work := map[string]any{
		// 库内编号统一大写（与 DLsite 的 RJ… 口径一致；调用 VNDB API 时再归一化成小写 vndbid）
		"id":             strings.ToUpper(vn.ID),
		"name":           strings.TrimSpace(vn.Title),
		"workType":       "视觉小说",
		"summary":        cleanVndbText(strPtr(vn.Description)),
		"outline":        vndbOutline(vn),
		"tags":           vndbTagNames(vn.Tags),
		"sourceUrl":      "https://vndb.org/" + strings.ToLower(vn.ID),
		"fetchedAt":      time.Now().Format(time.RFC3339),
		"vndb":           vn,
		"vndbReleases":   releases,
		"vndbCharacters": characters,
	}
	if vn.Released != nil {
		work["releaseDate"] = *vn.Released
	}
	if vn.Image != nil {
		work["coverUrl"] = vn.Image.URL
	}
	if vn.Rating != nil {
		work["webRating"] = *vn.Rating / 20.0
		work["webRatingCount"] = vn.Votecount
	}
	if vn.Average != nil {
		work["averageRating"] = *vn.Average
	}
	if len(vn.Developers) > 0 {
		names := make([]string, 0, len(vn.Developers))
		for _, dev := range vn.Developers {
			if name := strings.TrimSpace(dev.Name); name != "" {
				names = append(names, name)
			}
		}
		if len(names) > 0 {
			work["maker"] = strings.Join(names, " / ")
			work["makerId"] = vn.Developers[0].ID
		}
	}
	previews := make([]string, 0, len(vn.Screenshots))
	for _, shot := range vn.Screenshots {
		if url := strings.TrimSpace(shot.URL); url != "" {
			previews = append(previews, url)
		}
	}
	if len(previews) > 0 {
		work["previewImages"] = previews
	}
	return work
}

func strPtr(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// vndbTagNames 过滤标签：只保留非剧透且权重 >=1.5 的，按权重降序最多 30 个。
func vndbTagNames(tags []vndbTag) []string {
	filtered := make([]vndbTag, 0, len(tags))
	for _, tag := range tags {
		if tag.Spoiler != 0 || tag.Rating < vndbTagMinRating {
			continue
		}
		if strings.TrimSpace(tag.Name) == "" {
			continue
		}
		filtered = append(filtered, tag)
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		if filtered[i].Rating != filtered[j].Rating {
			return filtered[i].Rating > filtered[j].Rating
		}
		return filtered[i].Name < filtered[j].Name
	})
	seen := make(map[string]struct{}, len(filtered))
	names := make([]string, 0, vndbTagLimit)
	for _, tag := range filtered {
		// #60：标签只存中文（没有译名保留英文原名）
		name := translateVndbTagName(tag.Name)
		key := strings.ToLower(name)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		names = append(names, name)
		if len(names) >= vndbTagLimit {
			break
		}
	}
	return names
}

// vndbOutline 生成作品信息表左侧的 outline 行。
func vndbOutline(vn vndbVn) []map[string]string {
	rows := make([]map[string]string, 0, 10)
	add := func(label, value string) {
		value = strings.TrimSpace(value)
		if value == "" {
			return
		}
		rows = append(rows, map[string]string{"label": label, "value": value})
	}
	if vn.Alttitle != "" && vn.Alttitle != vn.Title {
		add("原题", vn.Alttitle)
	}
	if len(vn.Aliases) > 0 {
		add("别名", strings.Join(vn.Aliases, " / "))
	}
	devNames := make([]string, 0, len(vn.Developers))
	for _, dev := range vn.Developers {
		if strings.TrimSpace(dev.Name) != "" {
			devNames = append(devNames, dev.Name)
		}
	}
	add("开发商", strings.Join(devNames, " / "))
	add("平台", joinMapped(vn.Platforms, vndbPlatformLabel))
	add("语言", joinMapped(vn.Languages, vndbLanguageLabel))
	add("游玩时长", vndbLengthText(vn))
	add("开发状态", vndbDevStatusLabel(vn.Devstatus))
	if vn.Rating != nil {
		text := fmt.Sprintf("%.1f / 100", *vn.Rating)
		if vn.Votecount > 0 {
			text += fmt.Sprintf("（%d 人评价）", vn.Votecount)
		}
		add("VNDB 评分", text)
	}
	return rows
}

func joinMapped(values []string, mapFn func(string) string) string {
	if len(values) == 0 {
		return ""
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		label := mapFn(value)
		if label != "" {
			out = append(out, label)
		}
	}
	return strings.Join(out, " / ")
}

func vndbPlatformLabel(code string) string {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "win":
		return "Windows"
	case "lin":
		return "Linux"
	case "mac":
		return "macOS"
	case "ios":
		return "iOS"
	case "and":
		return "Android"
	case "psp":
		return "PSP"
	case "ps2":
		return "PS2"
	case "ps3":
		return "PS3"
	case "ps4":
		return "PS4"
	case "ps5":
		return "PS5"
	case "psv":
		return "PS Vita"
	case "swi":
		return "Switch"
	case "drc":
		return "Dreamcast"
	case "vnd":
		return "DVD"
	case "web":
		return "网页"
	case "mob":
		return "手机"
	default:
		return code
	}
}

func vndbLanguageLabel(code string) string {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "ja":
		return "日本語"
	case "en":
		return "English"
	case "zh-hans":
		return "简体中文"
	case "zh-hant":
		return "繁體中文"
	case "ko":
		return "한국어"
	case "ru":
		return "Русский"
	case "es":
		return "Español"
	case "fr":
		return "Français"
	case "de":
		return "Deutsch"
	case "it":
		return "Italiano"
	case "pt-br":
		return "Português (Brasil)"
	case "uk":
		return "Українська"
	default:
		return code
	}
}

func vndbDevStatusLabel(status int) string {
	switch status {
	case 0:
		return "已完成"
	case 1:
		return "制作中"
	case 2:
		return "已取消"
	default:
		return ""
	}
}

func vndbLengthText(vn vndbVn) string {
	if vn.LengthMin != nil && *vn.LengthMin > 0 {
		minutes := *vn.LengthMin
		var text string
		if minutes >= 60 {
			text = fmt.Sprintf("约 %d 小时 %d 分钟", minutes/60, minutes%60)
		} else {
			text = fmt.Sprintf("约 %d 分钟", minutes)
		}
		if vn.LengthVotes > 0 {
			text += fmt.Sprintf("（%d 人投票）", vn.LengthVotes)
		}
		return text
	}
	if vn.Length == nil {
		return ""
	}
	labels := map[int]string{1: "很短", 2: "较短", 3: "中等", 4: "较长", 5: "很长"}
	if label, ok := labels[*vn.Length]; ok {
		return label
	}
	return strconv.Itoa(*vn.Length)
}

var (
	vndbSpoilerRe = regexp.MustCompile(`(?s)\[spoiler\].*?\[/spoiler\]`)
	vndbUrlRe     = regexp.MustCompile(`\[url(?:=[^\]]*)?\](.*?)\[/url\]`)
	vndbTagRe     = regexp.MustCompile(`\[/?(?:b|i|u|s|quote|code|raw|img|center|url)\b[^\]]*\]`)
	vndbBlankRe   = regexp.MustCompile(`\n{3,}`)
)

// cleanVndbText 把 VNDB 的格式化标记转成纯文本：
//   - 剧透块 [spoiler]...[/spoiler] 整段去掉（简介里不该直接剧透）；
//   - [url=...]文字[/url] 只留文字；
//   - 其余 [b] [i] [quote] 等标记删掉，保留换行。
func cleanVndbText(raw string) string {
	text := strings.TrimSpace(raw)
	if text == "" {
		return ""
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = vndbSpoilerRe.ReplaceAllString(text, "")
	text = vndbUrlRe.ReplaceAllString(text, "$1")
	text = vndbTagRe.ReplaceAllString(text, "")
	text = vndbBlankRe.ReplaceAllString(text, "\n\n")
	return strings.TrimSpace(text)
}

// ===== Wails 服务包装 =====

// SearchVndb 按关键词搜索 VNDB（每页 10 条，带分页信息）。
func (s *MetaApiService) SearchVndb(ctx context.Context, keyword string, page int) (map[string]any, error) {
	return s.ensure().searchVndb(ctx, keyword, page)
}

// FetchVndbWork 按 vndbid 抓取一个 VNDB 条目及其发行/角色信息。
func (s *MetaApiService) FetchVndbWork(ctx context.Context, workID string) (map[string]any, error) {
	return s.ensure().fetchVndbWork(ctx, workID)
}
