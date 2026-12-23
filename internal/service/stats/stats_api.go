// internal/service/stats/stats_api.go
//
// StatsService 的对外接口声明（Wails 绑定与前端调用的契约）；实现在同包其他文件。

package stats

import (
	"context"

	"SilverRoom/internal/model"
)

// StatsApi 是 StatsService 对外暴露的方法集合。
type StatsApi interface {
	DayTotals(ctx context.Context, req RangeRequest) ([]model.PlayDayTotal, error)
	HourBuckets(ctx context.Context, req RangeRequest) ([]model.PlayHourBucket, error)
	Overview(ctx context.Context, req RangeRequest) (model.PlayOverview, error)
	TagBuckets(ctx context.Context, req TagRequest) ([]model.PlayTagCount, error)
	WorkRanks(ctx context.Context, req RankRequest) ([]model.PlayWorkRank, error)
}

var _ StatsApi = (*StatsService)(nil)
