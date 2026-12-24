// internal/service/dialog_api.go
//
// DialogService 的对外接口声明（Wails 绑定与前端调用的契约）；实现在同包其他文件。

package service

// DialogApi 是 DialogService 对外暴露的方法集合。
type DialogApi interface {
	PickDirectory(title string) (string, error)
	PickExecutable(title string) (string, error)
	PickAnyFile(title, filterName, pattern string) (string, error)
}

var _ DialogApi = (*DialogService)(nil)
