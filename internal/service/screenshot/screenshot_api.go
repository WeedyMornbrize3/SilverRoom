// internal/service/screenshot/screenshot_api.go
//
// ScreenshotService 的对外接口声明（Wails 绑定与前端调用的契约）；实现在同包其他文件。

package screenshot

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// ScreenshotApi 是 ScreenshotService 对外暴露的方法集合。
type ScreenshotApi interface {
	CaptureNow(ctx context.Context) (ScreenshotResult, error)
	ClearTrackedGames()
	Delete(ctx context.Context, path string) error
	List(ctx context.Context, workID, source string) (ScreenshotList, error)
	OpenFolder(ctx context.Context, workID, source string) error
	Read(ctx context.Context, path string) (string, error)
	ServiceShutdown() error
	ServiceStartup(ctx context.Context, _ application.ServiceOptions) error
	TrackRunningGame(source, workID, title string, pid uint32, exePath string)
	UntrackRunningGame(source, workID string)
}

var _ ScreenshotApi = (*ScreenshotService)(nil)
