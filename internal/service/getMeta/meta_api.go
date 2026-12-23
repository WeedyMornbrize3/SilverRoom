// internal/service/getMeta/meta_api.go
//
// MetaApiService 的对外接口声明（Wails 绑定与前端调用的契约）；实现在同包其他文件。

package getmeta

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// MetaApi 是 MetaApiService 对外暴露的方法集合。
type MetaApi interface {
	CacheCover(ctx context.Context, workID, coverURL string) (string, error)
	CacheCoverForSource(ctx context.Context, source, workID, coverURL string) (string, error)
	CacheDir() string
	CacheInfo() (map[string]any, error)
	ClearCache() (map[string]any, error)
	CoversDir() string
	DownloadCover(ctx context.Context, workID, coverURL string) (map[string]any, error)
	DownloadCoverForSource(ctx context.Context, source, workID, coverURL string) (map[string]any, error)
	FetchBangumiWork(ctx context.Context, workID string) (map[string]any, error)
	FetchHikarinagiWork(ctx context.Context, workID string) (map[string]any, error)
	FetchImageBytes(ctx context.Context, rawURL string) ([]byte, error)
	FetchImagePreferringWebP(ctx context.Context, rawURL string) ([]byte, string, error)
	FetchSource(ctx context.Context, source, workID string) (map[string]any, error)
	FetchSteamEnglishName(ctx context.Context, appID string) (string, error)
	FetchSteamReviewSummary(ctx context.Context, appID string) (percent int, count int64, ok bool)
	FetchSteamStats(ctx context.Context, appID string) (map[string]any, error)
	FetchSteamWork(ctx context.Context, appID string) (map[string]any, error)
	FetchVndbWork(ctx context.Context, workID string) (map[string]any, error)
	FetchWork(ctx context.Context, req WorkRequest) (any, error)
	ImportCoverFile(ctx context.Context, source, workID, srcPath string) (map[string]any, error)
	MatchSource(ctx context.Context, source, keyword string) (*SourceSearchItem, error)
	MatchSteamAppByFolder(ctx context.Context, folderName string) (map[string]any, error)
	ResolveSourceInput(ctx context.Context, source, input string) (*SourceInputInfo, error)
	SearchBangumi(ctx context.Context, keyword string, page int) (*SourceSearchResult, error)
	SearchHikarinagi(ctx context.Context, keyword string, page int) (*SourceSearchResult, error)
	SearchSource(ctx context.Context, source, keyword string, page int) (*SourceSearchResult, error)
	SearchSteamWorks(ctx context.Context, term string) (map[string]any, error)
	SearchVndb(ctx context.Context, keyword string, page int) (map[string]any, error)
	SearchWorks(ctx context.Context, keyword string, page int) (*searchResponse, error)
	ServiceStartup(ctx context.Context, options application.ServiceOptions) error
}

var _ MetaApi = (*MetaApiService)(nil)
