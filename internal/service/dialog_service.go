// internal/service/dialog_service.go
//
// 系统文件对话框服务：选文件夹与选可执行文件，与窗口控制分离。
// 注意：app.Dialog.OpenFile() 的 PromptForSingleSelection 内部走 InvokeSync 切到主线程再弹，
// 可从服务 goroutine 直接调用；用户取消时返回空串 + nil，不是错误。

package service

import (
	"errors"
	"fmt"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// DialogService 暴露系统对话框给前端。
type DialogService struct{}

// PickDirectory 打开系统「选择文件夹」对话框，返回用户选中的绝对路径。
//
// 空标题用默认文案。注意：用户取消返回空串 + nil（取消不是错误），前端据此什么都不做；
// 只有应用实例没起来、或对话框创建失败才报错。
func (s *DialogService) PickDirectory(title string) (string, error) {
	app := application.Get()
	if app == nil {
		return "", errors.New("应用实例未就绪，无法打开文件夹选择框")
	}

	dialog := app.Dialog.OpenFile().
		CanChooseFiles(false).
		CanChooseDirectories(true).
		AllowsOtherFileTypes(false)
	if trimmed := strings.TrimSpace(title); trimmed != "" {
		dialog.SetTitle(trimmed)
	}
	// 挂在当前窗口上：对话框居中于主窗口，而不是飘到桌面左上角
	if window := app.Window.Current(); window != nil {
		dialog.AttachToWindow(window)
	}

	path, err := dialog.PromptForSingleSelection()
	if err != nil {
		return "", fmt.Errorf("打开文件夹选择框失败: %w", err)
	}
	return strings.TrimSpace(path), nil
}

// PickExecutable 打开系统「选择文件」对话框，让用户挑一个监视程序（.exe）。
//
// 用途：作品还没有记录监视程序，或记录的位置已失效时，让用户指一次 exe，
// 写进 library_works 的 monitor_path 列，之后再启动直接使用。
//
// 过滤只给 .exe 且 AllowsOtherFileTypes(false)：库里存的是要直接 exec 的进程，
// 选中文件夹或 txt 没有意义（后端 SetPath 还会再校验一次）。
// 用户取消返回空串 + nil（与 PickDirectory 一致）。
func (s *DialogService) PickExecutable(title string) (string, error) {
	app := application.Get()
	if app == nil {
		return "", errors.New("应用实例未就绪，无法打开文件选择框")
	}

	dialog := app.Dialog.OpenFile().
		CanChooseFiles(true).
		CanChooseDirectories(false).
		AllowsOtherFileTypes(false).
		AddFilter("可执行程序", "*.exe")
	if trimmed := strings.TrimSpace(title); trimmed != "" {
		dialog.SetTitle(trimmed)
	}
	if window := app.Window.Current(); window != nil {
		dialog.AttachToWindow(window)
	}

	path, err := dialog.PromptForSingleSelection()
	if err != nil {
		return "", fmt.Errorf("打开游戏程序选择框失败: %w", err)
	}
	return strings.TrimSpace(path), nil
}

// PickAnyFile 打开系统「选择文件」对话框，按调用方给的显示名与通配符过滤（如启动程序 / 脚本）。
// 用户取消返回空串 + nil。
func (s *DialogService) PickAnyFile(title, filterName, pattern string) (string, error) {
	app := application.Get()
	if app == nil {
		return "", errors.New("应用实例未就绪，无法打开文件选择框")
	}

	dialog := app.Dialog.OpenFile().
		CanChooseFiles(true).
		CanChooseDirectories(false).
		AllowsOtherFileTypes(false)
	if strings.TrimSpace(filterName) != "" && strings.TrimSpace(pattern) != "" {
		dialog.AddFilter(filterName, pattern)
	}
	if trimmed := strings.TrimSpace(title); trimmed != "" {
		dialog.SetTitle(trimmed)
	}
	if window := app.Window.Current(); window != nil {
		dialog.AttachToWindow(window)
	}
	path, err := dialog.PromptForSingleSelection()
	if err != nil {
		return "", fmt.Errorf("打开文件选择框失败: %w", err)
	}
	return strings.TrimSpace(path), nil
}
