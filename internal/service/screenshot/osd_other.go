//go:build !windows

// internal/service/screenshot/osd_other.go
//
// 非 Windows 平台的截图提醒 OSD 占位：没有桌面分层窗口，不显示任何游戏内提示。

package screenshot

// showSavedOSD 在非 Windows 平台是空操作。
func (s *ScreenshotService) showSavedOSD(source, workID string) {}
