// internal/service/appruntime/app_runtime_api.go
//
// AppRuntimeService 的对外接口声明（Wails 绑定与前端调用的契约）；实现在同包其他文件。

package appruntime

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// AppRuntimeApi 是 AppRuntimeService 对外暴露的方法集合。
type AppRuntimeApi interface {
	DayTotals(ctx context.Context, from, to string) ([]AppRuntimeDay, error)
	ServiceShutdown(ctx context.Context, options application.ServiceOptions) error
	ServiceStartup(ctx context.Context, options application.ServiceOptions) error
}

var _ AppRuntimeApi = (*AppRuntimeService)(nil)
