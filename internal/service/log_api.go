// internal/service/log_api.go
//
// LogService 的对外接口声明（Wails 绑定与前端调用的契约）；实现在同包其他文件。

package service

import "context"

// LogConfig 是日志设置（前端与服务层共用的形状）。
type LogConfig struct {
	Enabled   bool   `json:"enabled"`
	Level     string `json:"level"`
	Retention string `json:"retention"`
}

// LogApi 是 LogService 对外暴露的方法集合。
type LogApi interface {
	Clear(ctx context.Context) (int, error)
	Dir(ctx context.Context) (string, error)
	GetConfig(ctx context.Context) (LogConfig, error)
	OpenDir(ctx context.Context) error
	SetConfig(ctx context.Context, cfg LogConfig) error
	Write(ctx context.Context, level, message string) error
}

var _ LogApi = (*LogService)(nil)
