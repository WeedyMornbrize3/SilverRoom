// internal/service/getMeta/bangumi.go
//
// Bangumi 数据源（api.bgm.tv v0，文档 https://bangumi.github.io/api/）。
//
//   - 搜索：POST /v0/search/subjects（type=4 游戏，limit=20，offset 分页）；
//   - 详情：GET /v0/subjects/{id}，登录后带 Authorization: Bearer <token>（NSFW 需要登录）；
//     未登录时仍可匿名读取公开条目；
//   - 归一化成作品 map（与 VNDB / Steam 同一套键）；
//   - 原始 JSON 保留在 work["bangumi"]。
//
// 字段口径（用户 2026-12-22 确认）：
//   - name = name_cn（空则 name）；原名与中文名不同时放 outline 的「原名」行；
//   - webRating = rating.score / 2（0–10 → 0–5 与 VNDB 同口径），webRatingCount = rating.total；
//   - tags 按 count 降序、最多 30 个；
//   - maker / publisher 从 infobox 的「开发/开发商/制作公司/Developer」「发行/发行商」取值，
//     infobox 的 value 可能是字符串，也可能是 []{v} 对象数组；
//   - nsfw=true 时 ageRating = "R18"。
package getmeta

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	bangumiSearchPageSize   = 20
	bangumiTagLimit         = 30
	bangumiMaxResponseBytes = 8 << 20
	bangumiUserAgent        = "WeedyMornbrize3/SilverRoom/1.0 (Windows) (https://github.com/WeedyMornbrize3/WeedyBox)"
	bangumiSubjectTypeGame  = 4
)

// ===== API 数据结构 =====

type bangumiImages struct {
	Large  string `json:"large"`
	Common string `json:"common"`
	Medium string `json:"medium"`
	Small  string `json:"small"`
	Grid   string `json:"grid"`
}

type bangumiTag struct {
	Name       string `json:"name"`
	Count      int    `json:"count"`
	TotalCount int    `json:"total_count"`
}

type bangumiInfoboxItem struct {
	Key   string `json:"key"`
	Value any    `json:"value"`
}

type bangumiRating struct {
	Rank  int            `json:"rank"`
	Total int            `json:"total"`
	Count map[string]int `json:"count"`
	Score float64        `json:"score"`
}

type bangumiSlimSubject struct {
	ID           int           `json:"id"`
	Type         int           `json:"type"`
	Name         string        `json:"name"`
	NameCN       string        `json:"name_cn"`
	ShortSummary string        `json:"short_summary"`
	Date         string        `json:"date"`
	Images       bangumiImages `json:"images"`
	Score        float64       `json:"score"`
	Rank         int           `json:"rank"`
	Tags         []bangumiTag  `json:"tags"`
}

type bangumiSubject struct {
	ID         int                  `json:"id"`
	Type       int                  `json:"type"`
	Name       string               `json:"name"`
	NameCN     string               `json:"name_cn"`
	Summary    string               `json:"summary"`
	Date       string               `json:"date"`
	Nsfw       bool                 `json:"nsfw"`
	Platform   string               `json:"platform"`
	Images     bangumiImages        `json:"images"`
	Infobox    []bangumiInfoboxItem `json:"infobox"`
	Rating     bangumiRating        `json:"rating"`
	Tags       []bangumiTag         `json:"tags"`
	Collection map[string]any       `json:"collection"`
}

type bangumiSearchResponse struct {
	Data   []bangumiSlimSubject `json:"data"`
	Total  int                  `json:"total"`
	Limit  int                  `json:"limit"`
	Offset int                  `json:"offset"`
}

// ===== 编号归一化 =====

// NormalizeBangumiID 归一化 Bangumi 编号：去空白后只接受纯数字（subject id）。
// 非法输入返回空串（不是错误）。
func NormalizeBangumiID(raw string) string {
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

// LooksLikeBangumiID 判断输入是否像 Bangumi 编号（纯数字）。
func LooksLikeBangumiID(raw string) bool {
	return NormalizeBangumiID(raw) != ""
}

// ===== HTTP =====

// bangumiRequest 发一次 Bangumi v0 请求并返回响应体（限制 8MB）。
func (s *MetaService) bangumiRequest(ctx context.Context, method, path string, payload []byte, token string) ([]byte, error) {
	var reader io.Reader
	if payload != nil {
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, BangumiAPIBase+path, reader)
	if err != nil {
		return nil, fmt.Errorf("构造 Bangumi 请求失败: %w", err)
	}
	req.Header.Set("User-Agent", bangumiUserAgent)
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token = strings.TrimSpace(token); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := s.ensureClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 Bangumi 接口失败: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, bangumiMaxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("读取 Bangumi 返回失败: %w", err)
	}
	if len(body) > bangumiMaxResponseBytes {
		return nil, fmt.Errorf("Bangumi 返回的数据超过 %d 字节上限，已放弃", bangumiMaxResponseBytes)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		detail := bangumiErrorDetail(body)
		switch resp.StatusCode {
		case http.StatusTooManyRequests:
			return nil, fmt.Errorf("Bangumi 接口请求过于频繁（HTTP 429），请稍后再试。%s", detail)
		case http.StatusUnauthorized, http.StatusForbidden:
			return nil, fmt.Errorf("Bangumi 接口拒绝访问（HTTP %d）：可能需要登录授权或没有权限查看该条目（NSFW 条目需登录）。%s", resp.StatusCode, detail)
		case http.StatusNotFound:
			return nil, fmt.Errorf("Bangumi 上找不到该条目（HTTP 404）：%s", detail)
		default:
			return nil, fmt.Errorf("Bangumi 接口返回 HTTP %d: %s", resp.StatusCode, detail)
		}
	}
	return body, nil
}

// bangumiErrorDetail 从错误响应里提取可读信息（优先 title / description）。
func bangumiErrorDetail(body []byte) string {
	var parsed struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Message     string `json:"message"`
	}
	if err := json.Unmarshal(body, &parsed); err == nil {
		for _, part := range []string{parsed.Title, parsed.Description, parsed.Message} {
			if text := strings.TrimSpace(part); text != "" {
				return text
			}
		}
	}
	return bodyExcerpt(body, 240)
}

// ===== 图片 / 文本辅助 =====

// normalizeBangumiImageURL 补全协议相对地址（//lain.bgm.tv/... → https://...）。
func normalizeBangumiImageURL(raw string) string {
	text := strings.TrimSpace(raw)
	if text == "" {
		return ""
	}
	if strings.HasPrefix(text, "//") {
		return "https:" + text
	}
	return text
}

// bangumiCoverURL 按 large > common > medium > small 取封面。
func bangumiCoverURL(images bangumiImages) string {
	for _, candidate := range []string{images.Large, images.Common, images.Medium, images.Small} {
		if url := normalizeBangumiImageURL(candidate); url != "" {
			return url
		}
	}
	return ""
}

// bangumiDisplayName 取展示名：name_cn 优先，空则 name。
func bangumiDisplayName(nameCN, name string) string {
	if text := strings.TrimSpace(nameCN); text != "" {
		return text
	}
	return strings.TrimSpace(name)
}

// bangumiInfoboxValues 把 infobox 的 value（string 或 []{v}）统一成字符串列表。
func bangumiInfoboxValues(value any) []string {
	switch typed := value.(type) {
	case string:
		if text := strings.TrimSpace(typed); text != "" {
			return []string{text}
		}
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			switch elem := item.(type) {
			case string:
				if text := strings.TrimSpace(elem); text != "" {
					out = append(out, text)
				}
			case map[string]any:
				if text, ok := elem["v"].(string); ok && strings.TrimSpace(text) != "" {
					out = append(out, strings.TrimSpace(text))
				}
			}
		}
		return out
	case []string:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			if text := strings.TrimSpace(item); text != "" {
				out = append(out, text)
			}
		}
		return out
	}
	return nil
}

// bangumiInfoboxField 找 infobox 里 key 命中 labels（忽略大小写）的所有值，去重后用 / 连接。
func bangumiInfoboxField(items []bangumiInfoboxItem, labels ...string) string {
	normalized := make(map[string]struct{}, len(labels))
	for _, label := range labels {
		normalized[strings.ToLower(strings.TrimSpace(label))] = struct{}{}
	}
	seen := map[string]struct{}{}
	values := make([]string, 0, 4)
	for _, item := range items {
		key := strings.ToLower(strings.TrimSpace(item.Key))
		if _, ok := normalized[key]; !ok {
			continue
		}
		for _, value := range bangumiInfoboxValues(item.Value) {
			key := strings.ToLower(strings.TrimSpace(value))
			if key == "" {
				continue
			}
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			values = append(values, strings.TrimSpace(value))
		}
	}
	return strings.Join(values, " / ")
}

// bangumiTagNames 把标签按 count 降序排好、去重后取前 30 个。
func bangumiTagNames(tags []bangumiTag) []string {
	filtered := make([]bangumiTag, 0, len(tags))
	for _, tag := range tags {
		if strings.TrimSpace(tag.Name) == "" {
			continue
		}
		filtered = append(filtered, tag)
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		if filtered[i].Count != filtered[j].Count {
			return filtered[i].Count > filtered[j].Count
		}
		return filtered[i].Name < filtered[j].Name
	})
	seen := make(map[string]struct{}, len(filtered))
	names := make([]string, 0, bangumiTagLimit)
	for _, tag := range filtered {
		name := strings.TrimSpace(tag.Name)
		key := strings.ToLower(name)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		names = append(names, name)
		if len(names) >= bangumiTagLimit {
			break
		}
	}
	return names
}

// cleanBangumiText 轻量清理简介：统一换行、去首尾空白、合并多余空行。
func cleanBangumiText(raw string) string {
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

// ===== 搜索 =====

// searchBangumi 搜索 Bangumi 游戏条目（type=4）。
func (s *MetaService) searchBangumi(ctx context.Context, keyword string, page int) (*SourceSearchResult, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, errors.New("请输入要搜索的游戏名或 Bangumi 编号")
	}
	if page < 1 {
		page = 1
	}
	payload, err := json.Marshal(map[string]any{
		"keyword": keyword,
		"sort":    "match",
		"filter":  map[string]any{"type": []int{bangumiSubjectTypeGame}},
	})
	if err != nil {
		return nil, fmt.Errorf("拼装 Bangumi 搜索请求失败: %w", err)
	}
	offset := (page - 1) * bangumiSearchPageSize
	path := fmt.Sprintf("/search/subjects?limit=%d&offset=%d", bangumiSearchPageSize, offset)
	body, err := s.bangumiRequest(ctx, http.MethodPost, path, payload, "")
	if err != nil {
		return nil, err
	}
	var resp bangumiSearchResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("解析 Bangumi 搜索结果失败: %w", err)
	}
	limit := resp.Limit
	if limit <= 0 {
		limit = bangumiSearchPageSize
	}
	out := &SourceSearchResult{
		Source:  "bangumi",
		Query:   keyword,
		Page:    page,
		PerPage: limit,
		Total:   resp.Total,
		Results: make([]SourceSearchItem, 0, len(resp.Data)),
	}
	if resp.Total > 0 {
		out.PageCount = (resp.Total + limit - 1) / limit
	}
	if out.PageCount < 1 {
		out.PageCount = 1
	}
	for _, item := range resp.Data {
		if item.ID <= 0 {
			continue
		}
		name := bangumiDisplayName(item.NameCN, item.Name)
		if name == "" {
			continue
		}
		out.Results = append(out.Results, SourceSearchItem{
			ID:    strconv.Itoa(item.ID),
			Name:  name,
			Cover: bangumiCoverURL(item.Images),
		})
	}
	return out, nil
}

// SearchBangumi 是 searchBangumi 的 Wails 包装（方便调试/单测）。
func (s *MetaApiService) SearchBangumi(ctx context.Context, keyword string, page int) (*SourceSearchResult, error) {
	return s.ensure().searchBangumi(ctx, keyword, page)
}

// ===== 详情 =====

// buildBangumiWork 把 Bangumi Subject 归一化成作品 map（raw 是原始解码 JSON）。
func buildBangumiWork(subject bangumiSubject, raw map[string]any) map[string]any {
	id := strconv.Itoa(subject.ID)
	name := bangumiDisplayName(subject.NameCN, subject.Name)
	work := map[string]any{
		"id":        id,
		"name":      name,
		"workType":  "游戏",
		"summary":   cleanBangumiText(subject.Summary),
		"sourceUrl": "https://bgm.tv/subject/" + id,
		"fetchedAt": time.Now().Format(time.RFC3339),
		"bangumi":   raw,
	}
	// 原名与中文名不同时，在 outline 里记一行「原名」（与 VNDB/Steam 的 outline 行数组口径一致）。
	originalName := strings.TrimSpace(subject.Name)
	if originalName != "" && originalName != name {
		work["outline"] = []map[string]string{{"label": "原名", "value": originalName}}
	}
	if tags := bangumiTagNames(subject.Tags); len(tags) > 0 {
		work["tags"] = tags
	}
	if date := strings.TrimSpace(subject.Date); date != "" {
		work["releaseDate"] = date
	}
	if cover := bangumiCoverURL(subject.Images); cover != "" {
		work["coverUrl"] = cover
	}
	if maker := bangumiInfoboxField(subject.Infobox, "开发", "开发商", "制作公司", "Developer", "开发公司"); maker != "" {
		work["maker"] = maker
	}
	if publisher := bangumiInfoboxField(subject.Infobox, "发行", "发行商", "Publisher"); publisher != "" {
		work["publisher"] = publisher
	}
	if subject.Rating.Score > 0 {
		// Bangumi 评分是 0–10，这里换算成 0–5（与 VNDB 的 0–100→/20 同口径）。
		work["webRating"] = subject.Rating.Score / 2
		work["webRatingCount"] = subject.Rating.Total
	}
	if subject.Nsfw {
		work["ageRating"] = "R18"
	}
	return work
}

// fetchBangumiWork 按编号抓取 Bangumi 条目详情。
// 有登录令牌就带上；令牌缺失/读取失败时退回匿名（公开条目仍可读，NSFW 条目会受限）。
func (s *MetaService) fetchBangumiWork(ctx context.Context, rawID string) (map[string]any, error) {
	id := NormalizeBangumiID(rawID)
	if id == "" {
		return nil, errors.New("Bangumi 编号无效（应为纯数字 subject id）")
	}
	return s.fetchBangumiWorkWithToken(ctx, id, "")
}

// fetchBangumiWorkWithToken 带指定令牌抓详情（空令牌 = 匿名）。
func (s *MetaService) fetchBangumiWorkWithToken(ctx context.Context, id, token string) (map[string]any, error) {
	body, err := s.bangumiRequest(ctx, http.MethodGet, "/subjects/"+id, nil, token)
	if err != nil {
		return nil, err
	}
	var subject bangumiSubject
	if err := json.Unmarshal(body, &subject); err != nil {
		return nil, fmt.Errorf("解析 Bangumi 详情失败: %w", err)
	}
	raw := map[string]any{}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("解析 Bangumi 原始详情失败: %w", err)
	}
	if subject.ID <= 0 {
		subject.ID, _ = strconv.Atoi(NormalizeBangumiID(strings.TrimSpace(sourceTextOf(raw["id"]))))
	}
	if subject.ID <= 0 {
		return nil, fmt.Errorf("Bangumi 返回的条目数据缺少编号（请求编号 %s）", id)
	}
	return buildBangumiWork(subject, raw), nil
}

// FetchBangumiWork 按编号抓取 Bangumi 条目详情（Wails 包装 / adapter 使用）。
func (s *MetaApiService) FetchBangumiWork(ctx context.Context, workID string) (map[string]any, error) {
	id := NormalizeBangumiID(workID)
	if id == "" {
		return nil, errors.New("Bangumi 编号无效（应为纯数字 subject id）")
	}
	// 读取授权令牌（不阻塞匿名读取：令牌读取/刷新失败时退回匿名）。
	token, err := EnsureBangumiAccessToken(ctx, s.DB, s.ensure().ensureClient())
	if err != nil || token == "" {
		token = ""
	}
	return s.ensure().fetchBangumiWorkWithToken(ctx, id, token)
}
