// internal/service/save/save_api.go
//
// SaveService 的对外接口声明（Wails 绑定与前端调用的契约）；实现在同包其他文件。

package save

import (
	"context"

	"SilverRoom/internal/model"
)

// SaveApi 是 SaveService 对外暴露的方法集合。
type SaveApi interface {
	AddSavePath(ctx context.Context, workID, source, rawPath string) ([]model.SavePath, error)
	ListSavePaths(ctx context.Context, workID, source string) ([]model.SavePath, error)
	OpenSaveFolder(ctx context.Context, workID, source string) (SaveOpenResult, error)
	OpenSavePath(rawPath string) (SaveOpenResult, error)
	RemoveSavePath(ctx context.Context, workID, source string, id int64) ([]model.SavePath, error)
	RescanSavePaths(ctx context.Context, workID, source string) (SaveScanResult, error)
	RescanSavePathsFromFolder(ctx context.Context, workID, source, rawFolder string) (SaveScanResult, error)
	SetDefaultSavePath(ctx context.Context, workID, source, path string) ([]model.SavePath, error)
}

var _ SaveApi = (*SaveService)(nil)
