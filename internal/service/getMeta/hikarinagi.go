// internal/service/getMeta/hikarinagi.go
//
// Hikarinagi 数据源（api.hikarinagi.org v3，文档 https://www.hikarinagi.org/developers/）。
//
// 授权口径（用户 2026-12-22 拍板）：
//   - 用户级 OAuth 授权码 + PKCE（公共客户端，scope=openid profile offline_access catalog:full）；
//   - 所有目录端点都要 Authorization: Bearer <access_token>；
//   - 令牌 1 小时有效，过期用 refresh_token 自动刷新（Hikarinagi 每次刷新轮换 refresh_token，见 source_auth.go）；
//   - 401 时使缓存令牌失效、刷新一次再重试。
//
// 响应统一信封：{success, data, error:{code,message}, ...}；失败时 success=false。
//
// 字段映射（用户 2026-12-22 确认）：
//   - name = trans_title（空则 origin_title，再空 en_title）；origin_title 与 name 不同时放 outline 的「原名」行；
//   - summary = trans_intro（空则 origin_intro，再空 en_intro）；
//   - tags 按 likes 降序、最多 30 个；maker = developer；
//   - webRating = rating.score / 2，webRatingCount = rating.total；
//   - coverUrl = covers[0].url（按投票降序，第一张即封面）；previewImages = images[].url；
//   - nsfw=true 时 ageRating = "R18"；原始 data 保留在 work["hikarinagi"]。
//
// 附加端点（2026-12-22 扩展，与 VNDB 附加区块对齐，失败不影响详情）：
//   - /galgames/{id}/characters   → work["hikarinagiCharacters"]（角色 + 声优）
//   - /galgames/{id}/staff        → work["hikarinagiStaff"]（制作人员）
//   - /galgames/{id}/relations    → work["hikarinagiRelations"]（关联作品）
//   - /galgames/{id}/developers   → work["hikarinagiDevelopers"]（开发商，用于 maker / makerId）
//   - /galgames/{id}/producers    → work["hikarinagiProducers"]（开发 / 发行 / 本地化）
package getmeta

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"SilverRoom/internal/database"
)

const (
	hikarinagiSearchPageSize = 20
	hikarinagiTagLimit       = 30
	hikarinagiMaxBodyBytes   = 8 << 20
	hikarinagiUserAgent      = "WeedyMornbrize3/SilverRoom/beta (Windows) (https://github.com/WeedyMornbrize3/SilverRoom)"
)

// ===== API 数据结构 =====

type hikarinagiMedia struct {
	URL       string `json:"url"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	ThumbHash string `json:"thumb_hash"`
	Kind      string `json:"kind"`
	Language  string `json:"language"`
	Sexual    int    `json:"sexual"`
	Violence  int    `json:"violence"`
	Votes     int    `json:"votes"`
}

type hikarinagiTag struct {
	Name  string `json:"name"`
	Likes int    `json:"likes"`
}

type hikarinagiRating struct {
	Score float64        `json:"score"`
	Total int            `json:"total"`
	Count map[string]int `json:"count"`
}

type hikarinagiSearchHit struct {
	ID        int              `json:"id"`
	Title     string           `json:"title"`
	Subtitle  string           `json:"subtitle"`
	Developer string           `json:"developer"`
	Cover     *hikarinagiMedia `json:"cover"`
	Type      string           `json:"type"`
}

type hikarinagiPageMeta struct {
	Page       int `json:"page"`
	PageSize   int `json:"page_size"`
	ItemCount  int `json:"item_count"`
	TotalItems int `json:"total_items"`
	TotalPages int `json:"total_pages"`
}

type hikarinagiSearchData struct {
	Items []hikarinagiSearchHit `json:"items"`
	Meta  hikarinagiPageMeta    `json:"meta"`
}

type hikarinagiGalgame struct {
	ID                   int               `json:"id"`
	OriginTitle          string            `json:"origin_title"`
	TransTitle           string            `json:"trans_title"`
	EnTitle              string            `json:"en_title"`
	Aliases              []string          `json:"aliases"`
	OriginIntro          string            `json:"origin_intro"`
	TransIntro           string            `json:"trans_intro"`
	EnIntro              string            `json:"en_intro"`
	Covers               []hikarinagiMedia `json:"covers"`
	Images               []hikarinagiMedia `json:"images"`
	Tags                 []hikarinagiTag   `json:"tags"`
	Developer            string            `json:"developer"`
	ReleaseDate          *string           `json:"release_date"`
	ReleaseDatePrecision *string           `json:"release_date_precision"`
	Rating               *hikarinagiRating `json:"rating"`
	Nsfw                 bool              `json:"nsfw"`
	ReleaseStatus        *string           `json:"release_status"`
	DevStatus            *string           `json:"dev_status"`
	Platforms            []string          `json:"platforms"`
	Homepage             *string           `json:"homepage"`
	ExternalLinks        []map[string]any  `json:"external_links"`
	SteamApps            []map[string]any  `json:"steam_apps"`
	AdvType              string            `json:"adv_type"`
	Engine               *string           `json:"engine"`
	OriginLang           *string           `json:"origin_lang"`
	Prices               []hikarinagiPrice `json:"prices"`
	ReleaseDateTBD       bool              `json:"release_date_tbd"`
	ReleaseDateTBDNote   string            `json:"release_date_tbd_note"`
}

type hikarinagiPrice struct {
	Amount      float64 `json:"amount"`
	Currency    string  `json:"currency"`
	TaxIncluded bool    `json:"tax_included"`
	Version     string  `json:"version"`
}

// hikarinagiEntityRef 是角色 / 声优 / 制作人员 / 厂商的通用引用形状。
type hikarinagiEntityRef struct {
	ID        int              `json:"id"`
	Image     *hikarinagiMedia `json:"image"`
	Name      string           `json:"name"`
	TransName string           `json:"trans_name"`
}

// hikarinagiCharacterEntry 是 /galgames/{id}/characters 的一项。
type hikarinagiCharacterEntry struct {
	Actors    []hikarinagiEntityRef `json:"actors"`
	Character hikarinagiEntityRef   `json:"character"`
	Role      string                `json:"role"`
}

// hikarinagiStaffEntry 是 /galgames/{id}/staff 的一项。
type hikarinagiStaffEntry struct {
	Code   string              `json:"code"`
	Person hikarinagiEntityRef `json:"person"`
	Role   string              `json:"role"`
}

// hikarinagiRelationTarget 是关联作品目标（/galgames/{id}/relations 的 galgame 字段）。
type hikarinagiRelationTarget struct {
	Covers               []hikarinagiMedia `json:"covers"`
	ID                   int               `json:"id"`
	Nsfw                 bool              `json:"nsfw"`
	OriginTitle          string            `json:"origin_title"`
	ReleaseDate          *string           `json:"release_date"`
	ReleaseDatePrecision *string           `json:"release_date_precision"`
	TransTitle           string            `json:"trans_title"`
}

// hikarinagiRelationEntry 是 /galgames/{id}/relations 的一项。
type hikarinagiRelationEntry struct {
	Galgame  hikarinagiRelationTarget `json:"galgame"`
	Relation string                   `json:"relation"`
}

// hikarinagiProducerEntry 是 /galgames/{id}/producers 的一项。
type hikarinagiProducerEntry struct {
	Code     string              `json:"code"`
	Note     string              `json:"note"`
	Producer hikarinagiEntityRef `json:"producer"`
	Role     string              `json:"role"`
}

// hikarinagiDeveloper 是 /galgames/{id}/developers 的一项（字段比 EntityRef 更全）。
type hikarinagiDeveloper struct {
	ID                   int              `json:"id"`
	Name                 string           `json:"name"`
	Aliases              []string         `json:"aliases"`
	Country              string           `json:"country"`
	Established          *string          `json:"established"`
	EstablishedPrecision *string          `json:"established_precision"`
	Intro                *string          `json:"intro"`
	TransIntro           *string          `json:"trans_intro"`
	EnIntro              *string          `json:"en_intro"`
	Logo                 *hikarinagiMedia `json:"logo"`
	Note                 string           `json:"note"`
	OrganizationType     *string          `json:"organization_type"`
	Type                 *string          `json:"type"`
	Website              *string          `json:"website"`
}

// hikarinagiExtras 是详情页附带抓取的全部附加区块。
type hikarinagiExtras struct {
	Characters []hikarinagiCharacterEntry
	Staff      []hikarinagiStaffEntry
	Relations  []hikarinagiRelationEntry
	Developers []hikarinagiDeveloper
	Producers  []hikarinagiProducerEntry
}

type hikarinagiEnvelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// hikarinagiAPIError 是接口统一信封里的业务错误。
type hikarinagiAPIError struct {
	Code    string
	Message string
}

// ===== 编号归一化 =====

// NormalizeHikarinagiID 归一化 Hikarinagi 编号：去空白后只接受纯数字（galgame id）。
// 非法输入返回空串（不是错误）。
func NormalizeHikarinagiID(raw string) string {
	text := strings.TrimSpace(raw)
	if text == "" {
		return ""
	}
	for i := 0; i < len(text); i++ {
		if text[i] < '0' || text[i] > '9' {
			return ""
		}
	}
	return text
}

// LooksLikeHikarinagiID 判断输入是否像 Hikarinagi 编号（纯数字）。
func LooksLikeHikarinagiID(raw string) bool {
	return NormalizeHikarinagiID(raw) != ""
}

// ===== 图片 / 文本辅助 =====

// normalizeHikarinagiURL 补全协议相对地址（//imagesp.yurari.moe/... → https://...）。
//
// 说明：API 文档里的示例是 "path/to/asset.jpg"（占位符），公开文档没有写明资源域名；
// 实测页面图片走 //imagesp.yurari.moe/...。如果 API 真返回不带协议/不带域名的相对路径，
// 这里先保留原值（不瞎拼域名），等用户提供凭据实测后再按真实格式修正。
func normalizeHikarinagiURL(raw string) string {
	text := strings.TrimSpace(raw)
	if text == "" {
		return ""
	}
	if strings.HasPrefix(text, "//") {
		return "https:" + text
	}
	return text
}

// hikarinagiTagNames 标签按 likes 降序、去重后取前 30 个。
func hikarinagiTagNames(tags []hikarinagiTag) []string {
	filtered := make([]hikarinagiTag, 0, len(tags))
	for _, tag := range tags {
		if strings.TrimSpace(tag.Name) == "" {
			continue
		}
		filtered = append(filtered, tag)
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		if filtered[i].Likes != filtered[j].Likes {
			return filtered[i].Likes > filtered[j].Likes
		}
		return filtered[i].Name < filtered[j].Name
	})
	seen := make(map[string]struct{}, len(filtered))
	names := make([]string, 0, hikarinagiTagLimit)
	for _, tag := range filtered {
		name := strings.TrimSpace(tag.Name)
		key := strings.ToLower(name)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		names = append(names, name)
		if len(names) >= hikarinagiTagLimit {
			break
		}
	}
	return names
}

// cleanHikarinagiText 轻量清理简介：统一换行、去首尾空白、合并多余空行。
func cleanHikarinagiText(raw string) string {
	text := strings.ReplaceAll(raw, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	blankRun := 0
	for _, line := range lines {
		line = strings.TrimRight(line, " \t")
		if strings.TrimSpace(line) == "" {
			blankRun++
			if blankRun > 1 {
				continue
			}
			out = append(out, "")
			continue
		}
		blankRun = 0
		out = append(out, line)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

func hikarinagiFirstText(values ...string) string {
	for _, value := range values {
		if text := strings.TrimSpace(value); text != "" {
			return text
		}
	}
	return ""
}

func hikarinagiDeref(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

// ===== HTTP + 令牌管理 =====

// hikarinagiRequestOnce 带指定令牌请求一次。
func (s *MetaService) hikarinagiRequestOnce(ctx context.Context, token, path string) (status int, retryAfter string, body []byte, err error) {
	target := strings.TrimRight(HikarinagiAPIBase, "/") + path
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return 0, "", nil, fmt.Errorf("构造 Hikarinagi 请求失败: %w", err)
	}
	req.Header.Set("User-Agent", hikarinagiUserAgent)
	req.Header.Set("Accept", "application/json")
	if token = strings.TrimSpace(token); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := s.ensureClient().Do(req)
	if err != nil {
		return 0, "", nil, fmt.Errorf("请求 Hikarinagi 接口失败: %w", err)
	}
	defer resp.Body.Close()
	body, err = io.ReadAll(io.LimitReader(resp.Body, hikarinagiMaxBodyBytes+1))
	if err != nil {
		return 0, "", nil, fmt.Errorf("读取 Hikarinagi 返回失败: %w", err)
	}
	if len(body) > hikarinagiMaxBodyBytes {
		return 0, "", nil, fmt.Errorf("Hikarinagi 返回的数据超过 %d 字节上限，已放弃", hikarinagiMaxBodyBytes)
	}
	return resp.StatusCode, strings.TrimSpace(resp.Header.Get("Retry-After")), body, nil
}

// parseHikarinagiError 从响应体里解析统一信封的 error（没有就退回文本片段）。
func parseHikarinagiError(body []byte) hikarinagiAPIError {
	var env hikarinagiEnvelope
	if err := json.Unmarshal(body, &env); err == nil && env.Error != nil {
		code := strings.TrimSpace(env.Error.Code)
		message := strings.TrimSpace(env.Error.Message)
		if code != "" || message != "" {
			return hikarinagiAPIError{Code: code, Message: message}
		}
	}
	// 令牌端点 / 非信封错误：常见 {error, error_description}
	var oauth struct {
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	if err := json.Unmarshal(body, &oauth); err == nil {
		if strings.TrimSpace(oauth.Error) != "" || strings.TrimSpace(oauth.Description) != "" {
			return hikarinagiAPIError{Code: strings.TrimSpace(oauth.Error), Message: strings.TrimSpace(oauth.Description)}
		}
	}
	return hikarinagiAPIError{Message: bodyExcerpt(body, 240)}
}

func (e hikarinagiAPIError) String() string {
	switch {
	case e.Code != "" && e.Message != "":
		return e.Code + "：" + e.Message
	case e.Code != "":
		return e.Code
	default:
		return e.Message
	}
}

// hikarinagiStatusError 把 HTTP 状态码 + 信封错误转成中文错误。
func hikarinagiStatusError(status int, retryAfter string, body []byte) error {
	apiErr := parseHikarinagiError(body)
	detail := strings.TrimSpace(apiErr.String())
	switch status {
	case http.StatusUnauthorized:
		return fmt.Errorf("Hikarinagi 访问令牌无效或已过期（HTTP 401）：%s；请到设置页重新授权", detail)
	case http.StatusForbidden:
		return fmt.Errorf("Hikarinagi 接口拒绝访问（HTTP 403）：%s；请确认应用已勾选 catalog:full 权限", detail)
	case http.StatusNotFound:
		return fmt.Errorf("Hikarinagi 上找不到该条目（HTTP 404）：%s", detail)
	case http.StatusTooManyRequests:
		if retryAfter != "" {
			return fmt.Errorf("Hikarinagi 接口请求过于频繁（HTTP 429），请等待 %s 秒后重试。%s", retryAfter, detail)
		}
		return fmt.Errorf("Hikarinagi 接口请求过于频繁（HTTP 429），请稍后再试。%s", detail)
	case http.StatusUnprocessableEntity:
		return fmt.Errorf("Hikarinagi 接口参数校验失败（HTTP 422）：%s", detail)
	default:
		return fmt.Errorf("Hikarinagi 接口返回 HTTP %d: %s", status, detail)
	}
}

// hikarinagiGetData 请求一个 Hikarinagi 目录端点并校验统一信封，返回 data 原始 JSON。
// 需要用户级令牌（OAuth 授权码）；401 时使缓存 access_token 失效、用 refresh_token 刷新后重试一次。
func (s *MetaApiService) hikarinagiGetData(ctx context.Context, path string) (json.RawMessage, error) {
	httpClient := s.ensure().ensureClient()
	token, err := EnsureHikarinagiAccessToken(ctx, s.DB, httpClient)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(token) == "" {
		return nil, errors.New("尚未授权 Hikarinagi：请到设置页点击「授权登录」")
	}

	status, retryAfter, body, err := s.ensure().hikarinagiRequestOnce(ctx, token, path)
	if err != nil {
		return nil, err
	}
	if status == http.StatusUnauthorized {
		// 401 不总是因为过期（也可能是令牌被撤销）：清缓存令牌后重换一次再试。
		_ = InvalidateHikarinagiToken(ctx, s.DB)
		newToken, terr := EnsureHikarinagiAccessToken(ctx, s.DB, httpClient)
		if terr != nil {
			return nil, terr
		}
		if strings.TrimSpace(newToken) == "" {
			return nil, hikarinagiStatusError(status, retryAfter, body)
		}
		status, retryAfter, body, err = s.ensure().hikarinagiRequestOnce(ctx, newToken, path)
		if err != nil {
			return nil, err
		}
	}
	if status < 200 || status >= 300 {
		return nil, hikarinagiStatusError(status, retryAfter, body)
	}

	var env hikarinagiEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, fmt.Errorf("解析 Hikarinagi 返回失败: %w", err)
	}
	if !env.Success {
		apiErr := parseHikarinagiError(body)
		if strings.TrimSpace(apiErr.String()) == "" {
			apiErr.Message = "未知错误"
		}
		code := apiErr.Code
		if strings.EqualFold(code, "AUTH_TOKEN_INVALID") || strings.EqualFold(code, "AUTH_UNAUTHENTICATED") {
			return nil, fmt.Errorf("Hikarinagi 访问令牌无效或已过期：%s；请到设置页重新授权", apiErr.String())
		}
		if strings.EqualFold(code, "AUTH_FORBIDDEN") {
			return nil, fmt.Errorf("Hikarinagi 接口拒绝访问：%s；请确认应用已勾选 catalog:full 权限", apiErr.String())
		}
		return nil, fmt.Errorf("Hikarinagi 接口错误：%s", apiErr.String())
	}
	if len(env.Data) == 0 || string(env.Data) == "null" {
		return nil, errors.New("Hikarinagi 返回数据为空")
	}
	return env.Data, nil
}

// ===== 搜索 =====

func (s *MetaApiService) searchHikarinagi(ctx context.Context, keyword string, page int) (*SourceSearchResult, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, errors.New("请输入要搜索的游戏名或 Hikarinagi 编号")
	}
	if page < 1 {
		page = 1
	}
	q := url.Values{}
	q.Set("q", keyword)
	q.Set("types", "galgame")
	q.Set("page", strconv.Itoa(page))
	q.Set("page_size", strconv.Itoa(hikarinagiSearchPageSize))
	data, err := s.hikarinagiGetData(ctx, "/search?"+q.Encode())
	if err != nil {
		return nil, err
	}
	var parsed hikarinagiSearchData
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, fmt.Errorf("解析 Hikarinagi 搜索结果失败: %w", err)
	}
	meta := parsed.Meta
	resultPage := meta.Page
	if resultPage < 1 {
		resultPage = page
	}
	perPage := meta.PageSize
	if perPage <= 0 {
		perPage = hikarinagiSearchPageSize
	}
	pageCount := meta.TotalPages
	if pageCount < 1 {
		if meta.TotalItems > 0 {
			pageCount = (meta.TotalItems + perPage - 1) / perPage
		}
	}
	if pageCount < 1 {
		pageCount = 1
	}
	out := &SourceSearchResult{
		Source:    database.SourceHikarinagi,
		Query:     keyword,
		Page:      resultPage,
		PageCount: pageCount,
		PerPage:   perPage,
		Total:     meta.TotalItems,
		Results:   make([]SourceSearchItem, 0, len(parsed.Items)),
	}
	for _, item := range parsed.Items {
		if item.ID <= 0 {
			continue
		}
		name := strings.TrimSpace(item.Title)
		if name == "" {
			name = strings.TrimSpace(item.Subtitle)
		}
		if name == "" {
			continue
		}
		cover := ""
		if item.Cover != nil {
			cover = normalizeHikarinagiURL(item.Cover.URL)
		}
		out.Results = append(out.Results, SourceSearchItem{
			ID:    strconv.Itoa(item.ID),
			Name:  name,
			Cover: cover,
		})
	}
	return out, nil
}

// SearchHikarinagi 是 searchHikarinagi 的 Wails 包装。
func (s *MetaApiService) SearchHikarinagi(ctx context.Context, keyword string, page int) (*SourceSearchResult, error) {
	return s.searchHikarinagi(ctx, keyword, page)
}

// ===== 详情 =====

func hikarinagiReleaseStatusText(status string) string {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "PLANNED":
		return "企划中"
	case "RELEASED":
		return "已发售"
	case "CANCELLED":
		return "已取消"
	default:
		return strings.TrimSpace(status)
	}
}

func hikarinagiDevStatusText(status string) string {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "CANCELLED":
		return "开发终止"
	case "IN_DEVELOPMENT":
		return "开发中"
	case "RELEASED":
		return "已发售"
	default:
		return strings.TrimSpace(status)
	}
}

func normalizeHikarinagiMedia(media *hikarinagiMedia) {
	if media != nil {
		media.URL = normalizeHikarinagiURL(media.URL)
	}
}

func normalizeHikarinagiEntityRef(ref *hikarinagiEntityRef) {
	if ref == nil {
		return
	}
	normalizeHikarinagiMedia(ref.Image)
}

// normalizeHikarinagiExtras 把附加区块里的图片地址统一补成 https（协议相对 → https）。
func normalizeHikarinagiExtras(extras hikarinagiExtras) hikarinagiExtras {
	for i := range extras.Characters {
		normalizeHikarinagiEntityRef(&extras.Characters[i].Character)
		for j := range extras.Characters[i].Actors {
			normalizeHikarinagiEntityRef(&extras.Characters[i].Actors[j])
		}
	}
	for i := range extras.Staff {
		normalizeHikarinagiEntityRef(&extras.Staff[i].Person)
	}
	for i := range extras.Relations {
		for j := range extras.Relations[i].Galgame.Covers {
			normalizeHikarinagiMedia(&extras.Relations[i].Galgame.Covers[j])
		}
	}
	for i := range extras.Developers {
		normalizeHikarinagiMedia(extras.Developers[i].Logo)
	}
	for i := range extras.Producers {
		normalizeHikarinagiEntityRef(&extras.Producers[i].Producer)
	}
	return extras
}

// buildHikarinagiWork 把 Hikarinagi Galgame 详情归一化成作品 map（raw 是原始 data JSON）。
func buildHikarinagiWork(game hikarinagiGalgame, raw map[string]any, extras hikarinagiExtras) map[string]any {
	id := strconv.Itoa(game.ID)
	name := hikarinagiFirstText(game.TransTitle, game.OriginTitle, game.EnTitle)
	work := map[string]any{
		"id":         id,
		"name":       name,
		"workType":   "游戏",
		"summary":    cleanHikarinagiText(hikarinagiFirstText(game.TransIntro, game.OriginIntro, game.EnIntro)),
		"sourceUrl":  "https://www.hikarinagi.org/galgames/" + id,
		"fetchedAt":  time.Now().Format(time.RFC3339),
		"hikarinagi": raw,
	}
	// outline：各来源统一的扩展信息行（原名 / 别名 / 平台 / 类型 / 状态等），
	// 前端作品信息统一表会把它们并入同一张信息表。
	outline := make([]map[string]string, 0, 8)
	addOutline := func(label, value string) {
		label = strings.TrimSpace(label)
		value = strings.TrimSpace(value)
		if label == "" || value == "" {
			return
		}
		for _, row := range outline {
			if row["label"] == label {
				return
			}
		}
		outline = append(outline, map[string]string{"label": label, "value": value})
	}
	// 原名与展示名不同时，在 outline 里记一行「原名」（与 VNDB/Steam 的 outline 行数组口径一致）。
	originalTitle := strings.TrimSpace(game.OriginTitle)
	if originalTitle != "" && originalTitle != name {
		addOutline("原名", originalTitle)
	}
	if aliases := cleanHikarinagiStringList(game.Aliases); len(aliases) > 0 {
		addOutline("别名", strings.Join(aliases, " / "))
	}
	if platforms := cleanHikarinagiStringList(game.Platforms); len(platforms) > 0 {
		addOutline("平台", strings.Join(platforms, " / "))
	}
	if advType := strings.TrimSpace(game.AdvType); advType != "" {
		addOutline("游戏类型", advType)
	}
	if engine := hikarinagiDeref(game.Engine); engine != "" {
		addOutline("引擎", engine)
	}
	if releaseStatus := hikarinagiDeref(game.ReleaseStatus); releaseStatus != "" {
		addOutline("发售状态", hikarinagiReleaseStatusText(releaseStatus))
	}
	if devStatus := hikarinagiDeref(game.DevStatus); devStatus != "" {
		addOutline("开发状态", hikarinagiDevStatusText(devStatus))
	}
	if len(outline) > 0 {
		work["outline"] = outline
	}
	if tags := hikarinagiTagNames(game.Tags); len(tags) > 0 {
		work["tags"] = tags
	}

	// maker / makerId：优先用 developers 端点（多开发商）；没有则退回 producers 里的
	// DEVELOPER 条目，再退回详情自带的 developer 字符串。
	makerNames := make([]string, 0, 4)
	appendMaker := func(value string) {
		value = strings.TrimSpace(value)
		if value == "" {
			return
		}
		for _, existing := range makerNames {
			if existing == value {
				return
			}
		}
		makerNames = append(makerNames, value)
	}
	makerID := ""
	for _, developer := range extras.Developers {
		appendMaker(developer.Name)
		if makerID == "" && developer.ID > 0 {
			makerID = strconv.Itoa(developer.ID)
		}
	}
	if len(makerNames) == 0 {
		for _, producer := range extras.Producers {
			if !strings.EqualFold(strings.TrimSpace(producer.Role), "DEVELOPER") {
				continue
			}
			appendMaker(hikarinagiFirstText(producer.Producer.TransName, producer.Producer.Name))
			if makerID == "" && producer.Producer.ID > 0 {
				makerID = strconv.Itoa(producer.Producer.ID)
			}
		}
	}
	if len(makerNames) == 0 {
		appendMaker(game.Developer)
	}
	if len(makerNames) > 0 {
		work["maker"] = strings.Join(makerNames, " / ")
	}
	if makerID != "" {
		work["makerId"] = makerID
	}
	// 发布日期保留 API 原值（precision 为 YEAR / MONTH 时官方也是返回当年 1 月 1 日 / 当月 1 日）。
	if releaseDate := hikarinagiDeref(game.ReleaseDate); releaseDate != "" {
		work["releaseDate"] = releaseDate
	}
	// 价格：取第一个有金额的版本（统一表「价格」+「货币」列）。
	for _, price := range game.Prices {
		if price.Amount <= 0 {
			continue
		}
		work["price"] = strconv.FormatFloat(price.Amount, 'f', -1, 64)
		if currency := strings.TrimSpace(price.Currency); currency != "" {
			work["currency"] = currency
		}
		break
	}
	if len(game.Covers) > 0 {
		if cover := normalizeHikarinagiURL(game.Covers[0].URL); cover != "" {
			work["coverUrl"] = cover
		}
	}
	previews := make([]string, 0, len(game.Images))
	for _, image := range game.Images {
		if url := normalizeHikarinagiURL(image.URL); url != "" {
			previews = append(previews, url)
		}
	}
	if len(previews) > 0 {
		work["previewImages"] = previews
	}
	if game.Rating != nil && game.Rating.Score > 0 {
		// Hikarinagi 评分是 0–10，换算成 0–5（与 VNDB 的 0–100→/20 同口径）。
		work["webRating"] = game.Rating.Score / 2
		work["webRatingCount"] = game.Rating.Total
	}
	if game.Nsfw {
		work["ageRating"] = "R18"
	}
	// 附加区块（与 VNDB 的 vndbReleases / vndbCharacters 口径一致，前端按同样的区块渲染）。
	if len(extras.Characters) > 0 {
		work["hikarinagiCharacters"] = extras.Characters
	}
	if len(extras.Staff) > 0 {
		work["hikarinagiStaff"] = extras.Staff
	}
	if len(extras.Relations) > 0 {
		work["hikarinagiRelations"] = extras.Relations
	}
	if len(extras.Developers) > 0 {
		work["hikarinagiDevelopers"] = extras.Developers
	}
	if len(extras.Producers) > 0 {
		work["hikarinagiProducers"] = extras.Producers
	}
	return work
}

// cleanHikarinagiStringList 去空白、去重、保持原顺序。
func cleanHikarinagiStringList(values []string) []string {
	out := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		text := strings.TrimSpace(value)
		if text == "" {
			continue
		}
		if _, ok := seen[text]; ok {
			continue
		}
		seen[text] = struct{}{}
		out = append(out, text)
	}
	return out
}

// fetchHikarinagiExtras 抓取角色 / 制作人员 / 关联作品 / 开发商 / 发行商附加区块。
// 每个端点独立容错：核心详情已经拿到了，某个附加端点失败就留空，不影响整条详情。
func (s *MetaApiService) fetchHikarinagiExtras(ctx context.Context, id string) hikarinagiExtras {
	var extras hikarinagiExtras
	fetch := func(path string, out any) {
		data, err := s.hikarinagiGetData(ctx, path)
		if err != nil {
			return
		}
		_ = json.Unmarshal(data, out)
	}
	fetch("/galgames/"+id+"/characters", &extras.Characters)
	fetch("/galgames/"+id+"/staff", &extras.Staff)
	fetch("/galgames/"+id+"/relations", &extras.Relations)
	fetch("/galgames/"+id+"/developers", &extras.Developers)
	fetch("/galgames/"+id+"/producers", &extras.Producers)
	return normalizeHikarinagiExtras(extras)
}

// fetchHikarinagiWork 按编号抓取 Hikarinagi Galgame 详情。
func (s *MetaApiService) fetchHikarinagiWork(ctx context.Context, rawID string) (map[string]any, error) {
	id := NormalizeHikarinagiID(rawID)
	if id == "" {
		return nil, errors.New("Hikarinagi 编号无效（应为纯数字 galgame id）")
	}
	data, err := s.hikarinagiGetData(ctx, "/galgames/"+id)
	if err != nil {
		return nil, err
	}
	var game hikarinagiGalgame
	if err := json.Unmarshal(data, &game); err != nil {
		return nil, fmt.Errorf("解析 Hikarinagi 详情失败: %w", err)
	}
	raw := map[string]any{}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("解析 Hikarinagi 原始详情失败: %w", err)
	}
	if game.ID <= 0 {
		game.ID, _ = strconv.Atoi(id)
	}
	extras := s.fetchHikarinagiExtras(ctx, id)
	return buildHikarinagiWork(game, raw, extras), nil
}

// FetchHikarinagiWork 按编号抓取 Hikarinagi 详情（Wails 包装 / adapter 使用）。
func (s *MetaApiService) FetchHikarinagiWork(ctx context.Context, workID string) (map[string]any, error) {
	return s.fetchHikarinagiWork(ctx, workID)
}
