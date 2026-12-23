// internal/service/stats/stats_service.go
//
// 数据分析服务：把游玩记录聚合成总览、单日时长、名次、时段与标签分布。
// 区间归一、按小时切分、补零日历等纯计算也在本文件；读库在 internal/database。

package stats

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"SilverRoom/internal/database"
	"SilverRoom/internal/model"
)

// StatsService 是暴露给前端的分析服务。
type StatsService struct {
	DB *database.SQLiteService
}

// ===== 入参 =====

// RangeRequest 是分析页的时间区间（页顶日期范围选择器）。
//
// 两个字段都是本地日期文本 YYYY-MM-DD，闭区间；空串表示不限那一侧。
// WorkID / Source 用于只看单个作品；两者都留空时统计全部作品与来源。
type RangeRequest struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Source string `json:"source"` // 空 = 所有来源（dlsite + steam 一起看）
	WorkID string `json:"workId"` // 空 = 所有作品；非空 = 只看这一个
}

// RankRequest 是名次统计的入参：区间 + 要几个名次。
// Limit <= 0 时取 defaultRankLimit。
type RankRequest struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Source string `json:"source"`
	WorkID string `json:"workId"`
	Limit  int    `json:"limit"`
}

// 名次榜的默认与上限条数。
const (
	defaultRankLimit = 10
	maxRankLimit     = 100
)

// TagRequest 是标签分布的入参：区间 + 要几个标签。
// 没有 WorkID 维度：标签分布统计一组作品的标签集合，不针对单个作品。
type TagRequest struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Source string `json:"source"`
	Limit  int    `json:"limit"`
}

// 标签分布的默认与上限条数（前端按图表容量再合并成「其他」）。
const (
	defaultTagLimit = 24
	maxTagLimit     = 60
)

// ===== 对外方法（每块数据一个，前端按区块各取所需）=====

// Overview 返回总览数字（总时长 / 次数 / 活跃天数 / 作品数 / 最长一次）。
// 区间为空时统计全量；没有记录时各项为 0，不报错。
func (s *StatsService) Overview(ctx context.Context, req RangeRequest) (model.PlayOverview, error) {
	if s == nil || s.DB == nil {
		return model.PlayOverview{}, nil
	}
	return s.DB.GetPlayOverview(ctx, toRange(req))
}

// DayTotals 返回区间内每天的游玩时长（日期升序）。
//
// 区间两头都给了时补成连续日历（没玩的那天也有一项、时长为 0），供折线图与日历热力图直接使用；
// 只给一头（或都不给）时返回稀疏数据。
func (s *StatsService) DayTotals(ctx context.Context, req RangeRequest) ([]model.PlayDayTotal, error) {
	if s == nil || s.DB == nil {
		return []model.PlayDayTotal{}, nil
	}
	days, err := s.DB.ListPlayDayTotals(ctx, toRange(req))
	if err != nil {
		return nil, err
	}
	return fillDayRange(days, req.From, req.To), nil
}

// WorkRanks 返回区间内的作品名次（按时长降序，最多 Limit 条）。
func (s *StatsService) WorkRanks(ctx context.Context, req RankRequest) ([]model.PlayWorkRank, error) {
	if s == nil || s.DB == nil {
		return []model.PlayWorkRank{}, nil
	}
	limit := req.Limit
	if limit <= 0 {
		limit = defaultRankLimit
	}
	if limit > maxRankLimit {
		limit = maxRankLimit
	}
	return s.DB.ListPlayWorkRanks(ctx, toRange(RangeRequest{
		From:   req.From,
		To:     req.To,
		Source: req.Source,
		WorkID: req.WorkID,
	}), limit)
}

// HourBuckets 返回 0-23 点每个小时的累计游玩时长与起始会话数。
//
// 固定返回 24 项（没玩过的小时给 0）。数据只来自会话表，只有日桶的老数据不参与；
// 前端在 SessionsTotal == 0 时显示无时段数据。
func (s *StatsService) HourBuckets(ctx context.Context, req RangeRequest) ([]model.PlayHourBucket, error) {
	buckets := makeEmptyHourBuckets()
	if s == nil || s.DB == nil {
		return buckets, nil
	}
	spans, err := s.DB.ListPlaySessionSpans(ctx, toRange(req))
	if err != nil {
		return nil, err
	}
	return accumulatePlayHours(buckets, spans), nil
}

// TagBuckets 返回区间内每个标签被多少部有游玩时长的作品带着。
//
// 口径见 internal/database/stats_repo.go 的 ListPlayTagCounts：入选作品 = 区间内有游玩时长；
// 标签优先 work_tags，否则取抓取来的 tags；计数单位是作品数。
// 本方法只夹 limit、归一化区间、兜空结果；无标签时返回空切片而非 nil。
func (s *StatsService) TagBuckets(ctx context.Context, req TagRequest) ([]model.PlayTagCount, error) {
	if s == nil || s.DB == nil {
		return []model.PlayTagCount{}, nil
	}
	limit := req.Limit
	if limit <= 0 {
		limit = defaultTagLimit
	}
	if limit > maxTagLimit {
		limit = maxTagLimit
	}
	// 注意：TagRequest 没有 WorkID 字段，标签分布不按单个作品过滤。
	return s.DB.ListPlayTagCounts(ctx, toRange(RangeRequest{
		From:   req.From,
		To:     req.To,
		Source: req.Source,
	}), limit)
}

// ===== 后端通用函数（纯计算，不碰数据库）=====

// toRange 把入参收敛成内部查询条件：去空白、日期只取前 10 个字符。
//
// 注意：前端可能传 ISO 时间串，统一截前 10 位再与库里的 YYYY-MM-DD 比较，避免字典序比较落空。
func toRange(req RangeRequest) database.StatsRange {
	return database.StatsRange{
		From:   normalizeDay(req.From),
		To:     normalizeDay(req.To),
		Source: strings.ToLower(strings.TrimSpace(req.Source)),
		WorkID: strings.ToUpper(strings.TrimSpace(req.WorkID)),
	}
}

// normalizeDay 只保留 YYYY-MM-DD；认不出来的直接当空串（= 不限）。
func normalizeDay(raw string) string {
	day := strings.TrimSpace(raw)
	if len(day) < 10 {
		return ""
	}
	day = day[:10]
	if _, err := time.Parse("2006-01-02", day); err != nil {
		return ""
	}
	return day
}

// makeEmptyHourBuckets 生成 24 个空桶（0-23 点）。
func makeEmptyHourBuckets() []model.PlayHourBucket {
	buckets := make([]model.PlayHourBucket, 24)
	for hour := range buckets {
		buckets[hour].Hour = hour
	}
	return buckets
}

// accumulatePlayHours 把会话区间按真实重叠时长切进 24 个小时桶。
//
// 注意：跨小时的会话按实际重叠时长分摊到各小时，不整段算给开始小时；
// Sessions 只记在会话开始的那个小时；24 个桶的秒数之和等于这些会话的总时长。
func accumulatePlayHours(buckets []model.PlayHourBucket, spans []database.PlaySessionSpan) []model.PlayHourBucket {
	if len(buckets) != 24 {
		return buckets
	}
	for _, span := range spans {
		if span.StartedAt.IsZero() || !span.EndedAt.After(span.StartedAt) {
			continue
		}
		buckets[span.StartedAt.Hour()].Sessions++

		// 逐小时推进游标：每轮算到"本小时结束"与"会话结束"里更早的那个
		cursor := span.StartedAt
		for cursor.Before(span.EndedAt) {
			hourEnd := cursor.Truncate(time.Hour).Add(time.Hour)
			segmentEnd := span.EndedAt
			if hourEnd.Before(span.EndedAt) {
				segmentEnd = hourEnd
			}
			if seconds := int64(segmentEnd.Sub(cursor).Seconds()); seconds > 0 {
				buckets[cursor.Hour()].Seconds += seconds
			}
			cursor = segmentEnd
		}
	}
	return buckets
}

// fillDayRange 把只有有数据的那些天铺成连续日历（[from, to] 每天都有一项，缺的补 0）。
// from/to 必须是 YYYY-MM-DD 且两边都给；跨度超过 maxFillDays 天或解析失败时原样返回稀疏数据。
// maxFillDays 是补零日历允许的最大跨度（天），防止误传极端日期生成几十万行。
const maxFillDays = 366 * 3

// 返回的每一项都带 Day，可直接作为横轴标签。
func fillDayRange(days []model.PlayDayTotal, from, to string) []model.PlayDayTotal {
	start, err := time.ParseInLocation("2006-01-02", normalizeDay(from), time.Local)
	if err != nil {
		return days
	}
	end, err := time.ParseInLocation("2006-01-02", normalizeDay(to), time.Local)
	if err != nil || end.Before(start) {
		return days
	}
	total := int(end.Sub(start).Hours()/24) + 1
	if total > maxFillDays {
		return days
	}

	byDay := make(map[string]model.PlayDayTotal, len(days))
	for _, item := range days {
		byDay[item.Day] = item
	}

	out := make([]model.PlayDayTotal, 0, total)
	for cursor := start; !cursor.After(end); cursor = cursor.AddDate(0, 0, 1) {
		day := cursor.Format("2006-01-02")
		item, ok := byDay[day]
		if !ok {
			item = model.PlayDayTotal{Day: day}
		}
		out = append(out, item)
	}
	return out
}

// DescribeRange 把区间格式化为中文标题（起止日期或「全部时间」）。
// 前端直接使用该标题，不重复维护同一句文案。
func DescribeRange(req RangeRequest) string {
	from := normalizeDay(req.From)
	to := normalizeDay(req.To)
	switch {
	case from == "" && to == "":
		return "全部时间"
	case from == "":
		return "截至 " + to
	case to == "":
		return from + " 起"
	case from == to:
		return from
	default:
		return from + " 至 " + to
	}
}

// errNoDB 是数据库未就绪的统一错误（各方法目前返回空结果，预留用于区分无数据与无库）。
var errNoDB = errors.New("数据库未就绪")

// ensure 是内部自检：main.go 以字面量构造服务时 DB 可能为空。
func (s *StatsService) ensure() error {
	if s == nil || s.DB == nil {
		return fmt.Errorf("%w", errNoDB)
	}
	return nil
}
