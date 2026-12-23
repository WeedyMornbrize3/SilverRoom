// internal/service/library_api.go
//
// LibraryService 的对外接口声明（Wails 绑定与前端调用的契约）；实现在同包其他文件。

package service

import (
	"context"

	"SilverRoom/internal/model"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// LibraryApi 是 LibraryService 对外暴露的方法集合。
type LibraryApi interface {
	ApplySupplement(ctx context.Context, req ApplySupplementRequest) (map[string]any, error)
	ChangeSource(ctx context.Context, req ChangeSourceRequest) (map[string]any, error)
	CoverDataURL(ctx context.Context, workID, source string) (string, error)
	EnsureWorkImages(ctx context.Context, workID, source string, force bool) (map[string]any, error)
	Fetch(ctx context.Context, req FetchWorkRequest) (map[string]any, error)
	// GetFavorite 查询作品是否已收藏。暂未实现。
	GetFavorite(ctx context.Context, source, workID string) (bool, error)
	GetTags(ctx context.Context, workID, source string) (model.TagSet, error)
	HeroImage(ctx context.Context, workID, source, fallbackURL string) (string, error)
	List(ctx context.Context, source string) ([]model.LibraryWork, error)
	MigrateLegacyTags(ctx context.Context) error
	PickImageFile(title string) (string, error)
	PreviewSupplement(ctx context.Context, req ApplySupplementRequest) (SupplementPreview, error)
	Remove(ctx context.Context, workID, source string) error
	ServiceStartup(ctx context.Context, options application.ServiceOptions) error
	// SetFavorite 设置或取消收藏。暂未实现。
	SetFavorite(ctx context.Context, source, workID string, favorite bool) error
	SetPlayStatus(ctx context.Context, workID, source, status string) (string, error)
	SetTags(ctx context.Context, workID, source string, tags []string) (model.TagSet, error)
	SetUserRating(ctx context.Context, workID, source string, rating float64) (float64, error)
	SetWorkImage(ctx context.Context, req WorkImageRequest) (map[string]any, error)
	SetWorkImageData(ctx context.Context, req WorkImageDataRequest) (map[string]any, error)
	SteamHeroImage(ctx context.Context, appID string) (string, error)
	Store(ctx context.Context, req StoreRequest) (map[string]any, error)
	UpdateMeta(ctx context.Context, req UpdateMetaRequest) (map[string]any, error)
	WorkImageCropSource(ctx context.Context, workID, source, kind string) (map[string]any, error)
}

var _ LibraryApi = (*LibraryService)(nil)
