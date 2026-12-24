// internal/database/sqlite_api.go
//
// SQLiteService 的对外接口声明（Wails 绑定与前端调用的契约）；实现在同包其他文件。

package database

import (
	"context"
	"time"

	"SilverRoom/internal/model"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// SQLiteApi 是 SQLiteService 对外暴露的方法集合。
type SQLiteApi interface {
	ChangeLibraryWorkIdentity(ctx context.Context, oldSource, oldWorkID, newSource, newWorkID string, w *model.LibraryWork) error
	ClearWorkHeroImage(ctx context.Context, source, workID string) error
	CloseStaleAppRuntimeSessions(ctx context.Context) error
	DeleteLibraryWork(ctx context.Context, source, workID string) error
	DeleteSavePathByID(ctx context.Context, id int64) error
	EndAppRuntimeSession(ctx context.Context, id int64, at time.Time) error
	Execute(ctx context.Context, query string, args ...interface{}) error
	FindLibraryWork(ctx context.Context, source, workID string) (*model.LibraryWork, error)
	GetAllSettings(ctx context.Context) (map[string]string, error)
	GetGameFolder(ctx context.Context, source, workID string) (string, error)
	GetGamePlayStats(ctx context.Context, source, workID string) (GamePlayStats, error)
	GetLastInsertID(ctx context.Context) (int64, error)
	GetLaunchConfig(ctx context.Context, source, workID string) (LaunchConfig, error)
	GetLaunchMode(ctx context.Context, source, workID string) (string, error)
	GetMonitorPath(ctx context.Context, source, workID string) (string, error)
	GetPlayOverview(ctx context.Context, r StatsRange) (model.PlayOverview, error)
	GetPlayStatus(ctx context.Context, source, workID string) (string, error)
	GetSetting(ctx context.Context, key string) (string, error)
	GetWebRatingCheckedDay(ctx context.Context, source, workID string) (string, error)
	GetWebRatingState(ctx context.Context, source, workID string) (rating float64, count int64, day string, err error)
	ListAppRuntimeDays(ctx context.Context, from, to string) ([]AppRuntimeDay, error)
	ListCoverFiles(ctx context.Context, source, workID string) ([]model.CoverFile, error)
	ListLibraryWorks(ctx context.Context, source string) ([]model.LibraryWork, error)
	ListPlayDayTotals(ctx context.Context, r StatsRange) ([]model.PlayDayTotal, error)
	ListPlaySessionSpans(ctx context.Context, r StatsRange) ([]PlaySessionSpan, error)
	ListPlayTagCounts(ctx context.Context, r StatsRange, limit int) ([]model.PlayTagCount, error)
	ListPlayTimeDays(ctx context.Context, source, workID string) ([]model.PlayTimeDay, error)
	ListPlayWorkRanks(ctx context.Context, r StatsRange, limit int) ([]model.PlayWorkRank, error)
	ListSavePaths(ctx context.Context, source, workID string) ([]model.SavePath, error)
	ListWorkTags(ctx context.Context, source, workID string) ([]string, error)
	MarkGameLaunched(ctx context.Context, source, workID string, at time.Time) error
	Query(ctx context.Context, query string, args ...interface{}) ([]map[string]interface{}, error)
	QueryRow(ctx context.Context, query string, args ...interface{}) (map[string]interface{}, error)
	RecordCoverFile(ctx context.Context, f *model.CoverFile) error
	RecordGameSession(ctx context.Context, source, workID string, quitAt time.Time, seconds int64, days []model.PlayTimeDay) error
	RecordGameSessionSpan(ctx context.Context, source, workID string, startedAt, quitAt time.Time, seconds int64, days []model.PlayTimeDay) error
	SaveWebRating(ctx context.Context, source, workID string, rating float64, count int64, day string) error
	SaveWorkTags(ctx context.Context, source, workID string, tags []string) error
	ServiceShutdown(ctx context.Context, options application.ServiceOptions) error
	ServiceStartup(ctx context.Context, options application.ServiceOptions) error
	SetDefaultSavePath(ctx context.Context, source, workID, path string) error
	SetGameFolder(ctx context.Context, source, workID, folder string) error
	SetLaunchConfig(ctx context.Context, source, workID string, cfg LaunchConfig) error
	SetLaunchMode(ctx context.Context, source, workID, mode string) error
	SetMonitorPath(ctx context.Context, source, workID, path string) error
	SetPlayStatus(ctx context.Context, source, workID, status string) (string, error)
	SetSetting(ctx context.Context, key, value string) error
	SetUserRating(ctx context.Context, source, workID string, rating float64) (float64, error)
	SetWebRating(ctx context.Context, source, workID string, rating float64, count int64) error
	SetWebRatingCheckedDay(ctx context.Context, source, workID, day string) error
	SetWorkHeroImage(ctx context.Context, source, workID string, rec *model.HeroImageFile) error
	StartAppRuntimeSession(ctx context.Context, startedAt time.Time) (int64, error)
	TouchAppRuntimeSession(ctx context.Context, id int64, at time.Time) error
	Transaction(ctx context.Context, fn func(ctx context.Context) error) error
	UpsertLibraryWork(ctx context.Context, w *model.LibraryWork) error
	UpsertSavePath(ctx context.Context, source, workID, path, kind, label string) error
	WorkTagsEdited(ctx context.Context, source, workID string) (bool, error)
}

var _ SQLiteApi = (*SQLiteService)(nil)
