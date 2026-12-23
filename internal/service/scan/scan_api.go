// internal/service/scan/scan_api.go
//
// ScanService 的对外接口声明（Wails 绑定与前端调用的契约）；实现在同包其他文件。

package scan

import (
	"context"
)

// ScanApi 是 ScanService 对外暴露的方法集合。
type ScanApi interface {
	ScanExecutablesAtDepth(ctx context.Context, root string, depth int) (GameScanResult, error)
	ScanExecutablesInSubfolders(ctx context.Context, root string) (GameScanResult, error)
	ScanSteamApps(ctx context.Context) ([]SteamApp, error)
	ScanSteamGameFolders(ctx context.Context) ([]Subfolder, error)
	ScanSubfolderNames(ctx context.Context, root string) ([]string, error)
	ScanSubfolders(ctx context.Context, root string) ([]Subfolder, error)
	ScanSubfoldersAtDepth(ctx context.Context, root string, depth int) ([]Subfolder, error)
}

var _ ScanApi = (*ScanService)(nil)
