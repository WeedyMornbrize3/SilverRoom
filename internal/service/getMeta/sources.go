// internal/service/getMeta/sources.go
//
// 元数据来源注册表：每个来源实现 SourceAdapter 并在 init() 里 registerSource(...)；
// LibraryService 的缓存、入库与扫描流程只认 adapter，不认具体来源。前端元数据见 frontend/src/services/sources.ts。

package getmeta

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"SilverRoom/internal/applog"

	"SilverRoom/internal/database"
)

// SourceInfo 是一个数据源的标识信息（后端视角；前端另有带图标的元数据表）。
type SourceInfo struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// SourceSearchItem 是统一后的搜索候选（各来源的搜索结果都归一成这个形状）。
type SourceSearchItem struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Cover string `json:"cover,omitempty"`
}

// SourceSearchResult 是统一后的搜索结果（多源扫描 / 未来通用搜索都用它）。
type SourceSearchResult struct {
	Source    string             `json:"source"`
	Query     string             `json:"query"`
	Page      int                `json:"page"`
	PageCount int                `json:"pageCount"`
	PerPage   int                `json:"perPage"`
	Total     int                `json:"total"`
	Results   []SourceSearchItem `json:"results"`
}

// SourceAdapter 描述一个元数据来源的通用能力。
// 添加数据源时只需要实现这个结构并 registerSource()，LibraryService 与扫描流程自动支持。
type SourceAdapter struct {
	// ID 是库内来源标识（与 database.Source* 一致）
	ID string
	// Label 是界面显示名（日志/报错用；前端另有自己的显示名）
	Label string
	// NormalizeID 把用户输入/扫描结果归一成库内规范编号（dlsite: RJ… / steam: 纯数字 / vndb: V17）
	NormalizeID func(raw string) string
	// LooksLikeID 判断用户输入是不是该来源的编号（手动搜索据此走「按编号精确抓取」）
	LooksLikeID func(raw string) bool
	// Fetch 按规范编号联网抓取完整元数据（返回 raw_json 同结构的 map）
	Fetch func(ctx context.Context, api *MetaApiService, workID string) (map[string]any, error)
	// Search 按关键词搜索候选（page 从 1 开始）；返回统一结构
	Search func(ctx context.Context, api *MetaApiService, keyword string, page int) (*SourceSearchResult, error)
	// Match 按关键词/文件夹名匹配「最像的那一个」（扫描添加用）；为空时退回 Search 的第一个候选。
	Match func(ctx context.Context, api *MetaApiService, keyword string) (*SourceSearchItem, error)
}

// MatchByName 返回按名字匹配到的单个候选（没有就是 nil, nil）。
func (a *SourceAdapter) MatchByName(ctx context.Context, api *MetaApiService, keyword string) (*SourceSearchItem, error) {
	if a.Match != nil {
		return a.Match(ctx, api, keyword)
	}
	res, err := a.Search(ctx, api, keyword, 1)
	if err != nil || res == nil || len(res.Results) == 0 {
		return nil, err
	}
	item := res.Results[0]
	return &item, nil
}

// 注意：来源专属的入库小动作（Steam 好评率补抓、本机封面导入）留在 LibraryService 里按来源名走 hooks，不放进 adapter。
var sourceRegistry = map[string]*SourceAdapter{}
var sourceOrder []string

func registerSource(adapter *SourceAdapter) {
	if adapter == nil || adapter.ID == "" {
		return
	}
	if _, exists := sourceRegistry[adapter.ID]; !exists {
		sourceOrder = append(sourceOrder, adapter.ID)
	}
	sourceRegistry[adapter.ID] = adapter
}

func init() {
	// ===== DLsite =====
	registerSource(&SourceAdapter{
		ID:    database.SourceDLsite,
		Label: "DLsite",
		NormalizeID: func(raw string) string {
			if id, ok := NormalizeDLsiteID(raw); ok {
				return id
			}
			return strings.ToUpper(strings.TrimSpace(raw))
		},
		LooksLikeID: func(raw string) bool {
			_, ok := NormalizeDLsiteID(raw)
			return ok
		},
		Fetch: func(ctx context.Context, api *MetaApiService, workID string) (map[string]any, error) {
			data, err := api.FetchWork(ctx, WorkRequest{WorkID: workID})
			if err != nil {
				return nil, err
			}
			work, ok := data.(map[string]any)
			if !ok {
				return nil, errors.New("后端返回了无法识别的作品数据")
			}
			return work, nil
		},
		Search: func(ctx context.Context, api *MetaApiService, keyword string, page int) (*SourceSearchResult, error) {
			resp, err := api.SearchWorks(ctx, keyword, page)
			if err != nil {
				return nil, err
			}
			out := &SourceSearchResult{
				Source:    database.SourceDLsite,
				Query:     resp.Query,
				Page:      resp.Page,
				PageCount: resp.PageCount,
				PerPage:   resp.PerPage,
				Total:     resp.Total,
				Results:   make([]SourceSearchItem, 0, len(resp.Results)),
			}
			for _, item := range resp.Results {
				out.Results = append(out.Results, SourceSearchItem{ID: item.ID, Name: item.Name, Cover: item.Cover})
			}
			// 按编号精确抓取时 SearchWorks 会把详情放在 Work 里：也当成一条候选返回
			if resp.Work != nil {
				if work, ok := resp.Work.(map[string]any); ok {
					item := SourceSearchItem{
						ID:    strings.ToUpper(sourceTextOf(work["id"])),
						Name:  sourceTextOf(work["name"]),
						Cover: sourceTextOf(work["coverUrl"]),
					}
					if item.ID != "" && item.Name != "" {
						out.Results = append([]SourceSearchItem{item}, out.Results...)
						if out.Total == 0 {
							out.Total = 1
						}
					}
				}
			}
			return out, nil
		},
	})

	// ===== Steam =====
	registerSource(&SourceAdapter{
		ID:    database.SourceSteam,
		Label: "Steam",
		NormalizeID: func(raw string) string {
			return NormalizeSteamAppID(raw)
		},
		LooksLikeID: func(raw string) bool {
			return NormalizeSteamAppID(raw) != ""
		},
		Fetch: func(ctx context.Context, api *MetaApiService, workID string) (map[string]any, error) {
			return api.FetchSteamWork(ctx, workID)
		},
		Search: func(ctx context.Context, api *MetaApiService, keyword string, page int) (*SourceSearchResult, error) {
			// Steam storesearch 最多返回 10 条、没有分页；page 参数只为接口一致
			_ = page
			items, err := api.ensure().steamSearch(ctx, keyword)
			if err != nil {
				return nil, err
			}
			out := &SourceSearchResult{
				Source:    database.SourceSteam,
				Query:     keyword,
				Page:      1,
				PageCount: 1,
				PerPage:   len(items),
				Total:     len(items),
				Results:   make([]SourceSearchItem, 0, len(items)),
			}
			for _, item := range items {
				out.Results = append(out.Results, SourceSearchItem{ID: item.ID, Name: item.Name, Cover: item.Cover})
			}
			return out, nil
		},
		Match: func(ctx context.Context, api *MetaApiService, keyword string) (*SourceSearchItem, error) {
			// 扫描匹配用 MatchSteamApp 的评分算法（阈值 + 最长公共子序列），不是简单取第一条
			item, err := api.ensure().MatchSteamApp(ctx, keyword)
			if err != nil || item == nil {
				return nil, err
			}
			return &SourceSearchItem{ID: item.ID, Name: item.Name, Cover: item.Cover}, nil
		},
	})

	// ===== VNDB =====
	registerSource(&SourceAdapter{
		ID:    database.SourceVNDB,
		Label: "VNDB",
		NormalizeID: func(raw string) string {
			id := NormalizeVndbID(raw)
			if id == "" {
				return ""
			}
			return strings.ToUpper(id)
		},
		LooksLikeID: func(raw string) bool {
			return LooksLikeVndbID(raw)
		},
		Fetch: func(ctx context.Context, api *MetaApiService, workID string) (map[string]any, error) {
			return api.FetchVndbWork(ctx, workID)
		},
		Search: func(ctx context.Context, api *MetaApiService, keyword string, page int) (*SourceSearchResult, error) {
			resp, err := api.ensure().searchVndb(ctx, keyword, page)
			if err != nil {
				return nil, err
			}
			out := &SourceSearchResult{
				Source:    database.SourceVNDB,
				Query:     sourceTextOf(resp["query"]),
				Page:      intOf(resp["page"]),
				PageCount: intOf(resp["pageCount"]),
				PerPage:   intOf(resp["perPage"]),
				Total:     intOf(resp["total"]),
			}
			if items, ok := resp["results"].([]vndbSearchItem); ok {
				out.Results = make([]SourceSearchItem, 0, len(items))
				for _, item := range items {
					out.Results = append(out.Results, SourceSearchItem{
						ID:    strings.ToUpper(item.ID),
						Name:  item.Name,
						Cover: item.Cover,
					})
				}
			}
			return out, nil
		},
	})

	// ===== Bangumi =====
	registerSource(&SourceAdapter{
		ID:    database.SourceBangumi,
		Label: "Bangumi",
		NormalizeID: func(raw string) string {
			return NormalizeBangumiID(raw)
		},
		LooksLikeID: func(raw string) bool {
			return LooksLikeBangumiID(raw)
		},
		Fetch: func(ctx context.Context, api *MetaApiService, workID string) (map[string]any, error) {
			return api.FetchBangumiWork(ctx, workID)
		},
		Search: func(ctx context.Context, api *MetaApiService, keyword string, page int) (*SourceSearchResult, error) {
			return api.ensure().searchBangumi(ctx, keyword, page)
		},
		Match: func(ctx context.Context, api *MetaApiService, keyword string) (*SourceSearchItem, error) {
			res, err := api.ensure().searchBangumi(ctx, keyword, 1)
			if err != nil || res == nil || len(res.Results) == 0 {
				return nil, err
			}
			item := res.Results[0]
			return &item, nil
		},
	})

	// ===== Hikarinagi =====
	registerSource(&SourceAdapter{
		ID:    database.SourceHikarinagi,
		Label: "Hikarinagi",
		NormalizeID: func(raw string) string {
			return NormalizeHikarinagiID(raw)
		},
		LooksLikeID: func(raw string) bool {
			return LooksLikeHikarinagiID(raw)
		},
		Fetch: func(ctx context.Context, api *MetaApiService, workID string) (map[string]any, error) {
			return api.FetchHikarinagiWork(ctx, workID)
		},
		Search: func(ctx context.Context, api *MetaApiService, keyword string, page int) (*SourceSearchResult, error) {
			return api.searchHikarinagi(ctx, keyword, page)
		},
		Match: func(ctx context.Context, api *MetaApiService, keyword string) (*SourceSearchItem, error) {
			res, err := api.searchHikarinagi(ctx, keyword, 1)
			if err != nil || res == nil || len(res.Results) == 0 {
				return nil, err
			}
			item := res.Results[0]
			return &item, nil
		},
	})
}

// GetSource 按来源标识取 adapter（未知来源返回 false）。
func GetSource(source string) (*SourceAdapter, bool) {
	key := strings.ToLower(strings.TrimSpace(source))
	if key == "" {
		key = database.SourceDLsite
	}
	adapter, ok := sourceRegistry[key]
	return adapter, ok
}

// MustSource 与 GetSource 相同，但未知来源回退到 DLsite。
func MustSource(source string) *SourceAdapter {
	if adapter, ok := GetSource(source); ok {
		return adapter
	}
	return sourceRegistry[database.SourceDLsite]
}

// ListSources 按注册顺序返回全部来源。
func ListSources() []SourceInfo {
	out := make([]SourceInfo, 0, len(sourceOrder))
	for _, id := range sourceOrder {
		if adapter := sourceRegistry[id]; adapter != nil {
			out = append(out, SourceInfo{ID: adapter.ID, Label: adapter.Label})
		}
	}
	return out
}

// SourceIDs 返回全部已注册来源的标识（按注册顺序）。
func SourceIDs() []string {
	out := make([]string, len(sourceOrder))
	copy(out, sourceOrder)
	return out
}

// SourceInputInfo 是手动搜索输入的解析结果：是不是该来源的编号、归一化后的编号。
type SourceInputInfo struct {
	Source string `json:"source"`
	Input  string `json:"input"`
	IsID   bool   `json:"isId"`
	ID     string `json:"id,omitempty"`
}

// ResolveSourceInput 判断手动搜索输入是不是某个来源的编号（Wails 方法）。
// 前端据此决定走「按编号精确抓取」还是「按名字搜索」；添加数据源只要实现 LooksLikeID / NormalizeID，前端不用写来源分支。
func (s *MetaApiService) ResolveSourceInput(ctx context.Context, source, input string) (*SourceInputInfo, error) {
	adapter, ok := GetSource(source)
	if !ok {
		return nil, errors.New("未知的数据源: " + source)
	}
	info := &SourceInputInfo{Source: adapter.ID, Input: strings.TrimSpace(input)}
	if info.Input == "" {
		return info, nil
	}
	if adapter.LooksLikeID != nil && adapter.LooksLikeID(info.Input) {
		info.IsID = true
		info.ID = adapter.NormalizeID(info.Input)
	}
	return info, nil
}

// SearchSource 是统一的多源搜索入口（Wails 方法）：按来源 adapter 搜索候选。
func (s *MetaApiService) SearchSource(ctx context.Context, source, keyword string, page int) (*SourceSearchResult, error) {
	adapter, ok := GetSource(source)
	if !ok {
		return nil, errors.New("未知的数据源: " + source)
	}
	if page < 1 {
		page = 1
	}
	term := strings.TrimSpace(keyword)
	result, err := adapter.Search(ctx, s, term, page)
	if err != nil {
		applog.Warn("meta", "搜索失败: source=%s keyword=%q page=%d err=%v", adapter.ID, term, page, err)
		return nil, err
	}
	count := 0
	if result != nil {
		count = len(result.Results)
	}
	applog.Info("meta", "搜索完成: source=%s keyword=%q page=%d results=%d", adapter.ID, term, page, count)
	return result, nil
}

// MatchSource 是统一的按名字匹配入口（扫描添加用；Wails 方法）：
// 返回最像的一个候选，匹配不到返回 nil（不是错误）。
func (s *MetaApiService) MatchSource(ctx context.Context, source, keyword string) (*SourceSearchItem, error) {
	adapter, ok := GetSource(source)
	if !ok {
		return nil, errors.New("未知的数据源: " + source)
	}
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, nil
	}
	item, err := adapter.MatchByName(ctx, s, keyword)
	if err != nil {
		applog.Warn("meta", "按名匹配失败: source=%s keyword=%q err=%v", adapter.ID, keyword, err)
		return nil, err
	}
	if item != nil {
		applog.Info("meta", "按名匹配命中: source=%s keyword=%q id=%s", adapter.ID, keyword, item.ID)
	} else {
		applog.Info("meta", "按名匹配无结果: source=%s keyword=%q", adapter.ID, keyword)
	}
	return item, nil
}

// FetchSource 是统一的按来源抓详情入口（Wails 方法）。
func (s *MetaApiService) FetchSource(ctx context.Context, source, workID string) (map[string]any, error) {
	adapter, ok := GetSource(source)
	if !ok {
		return nil, errors.New("未知的数据源: " + source)
	}
	id := adapter.NormalizeID(workID)
	if id == "" {
		return nil, errors.New(adapter.Label + " 来源的作品编号无效: " + workID)
	}
	work, err := adapter.Fetch(ctx, s, id)
	if err != nil {
		applog.Warn("meta", "详情抓取失败: source=%s id=%s err=%v", adapter.ID, id, err)
		return nil, err
	}
	applog.Info("meta", "详情抓取完成: source=%s id=%s", adapter.ID, id)
	return work, nil
}

// sourceTextOf 把任意值转成字符串（与 service 包的 strOf 同义，这里单独放一份避免跨包依赖）。
func sourceTextOf(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

// intOf 把 map 里的整数值（int / int64 / float64 / string）转成 int。
func intOf(v any) int {
	switch value := v.(type) {
	case int:
		return value
	case int64:
		return int(value)
	case float64:
		return int(value)
	case string:
		n := 0
		for _, ch := range strings.TrimSpace(value) {
			if ch < '0' || ch > '9' {
				return n
			}
			n = n*10 + int(ch-'0')
		}
		return n
	}
	return 0
}
