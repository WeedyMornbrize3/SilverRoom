// internal/service/game/game_api.go
//
// GameService 的对外接口声明（Wails 绑定与前端调用的契约）；实现在同包其他文件。

package game

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// GameApi 是 GameService 对外暴露的方法集合。
type GameApi interface {
	Launch(ctx context.Context, workID, source string) (GameLaunchResult, error)
	OpenExternalURL(rawURL string) error
	OpenGameFolder(ctx context.Context, workID, source string) (GameFolderResult, error)
	ServiceShutdown(ctx context.Context, options application.ServiceOptions) error
	SetLaunchMode(ctx context.Context, req SetLaunchModeRequest) (GameLaunchModeState, error)
	SetMonitorPath(ctx context.Context, req SetMonitorPathRequest) (MonitorPathState, error)
	Status(ctx context.Context, workID, source string) (GameStatus, error)
	UpdateLaunchConfig(ctx context.Context, req UpdateLaunchConfigRequest) (GameLaunchConfigState, error)
}

var _ GameApi = (*GameService)(nil)
