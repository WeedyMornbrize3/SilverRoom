// internal/service/screenshot/capture_logic.go
//
// 游戏窗口候选的筛选规则（与平台无关，单测直接覆盖）：
// Windows 进程常常不止一个顶层窗口（启动器、输入法、辅助工具窗、splash），
// 截主窗口的规则：优先非工具窗口、非最小化、有标题、客户区面积最大。

package screenshot

// windowCandidate 是一个候选顶层窗口的摘要（由 Windows 枚举代码填充）。
type windowCandidate struct {
	hwnd    uintptr
	pid     uint32
	title   string
	clientW int
	clientH int
	area    int64
	tool    bool // WS_EX_TOOLWINDOW：工具窗一般不是游戏主窗口
	iconic  bool // 最小化（客户区画面不可用）
	titled  bool // 有非空窗口标题
}

// pickCaptureWindow 从候选窗口里挑出游戏主窗口。
func pickCaptureWindow(cands []windowCandidate) (windowCandidate, bool) {
	best := windowCandidate{}
	found := false
	for _, c := range cands {
		if c.clientW <= 0 || c.clientH <= 0 {
			continue
		}
		if !found || betterCaptureWindow(c, best) {
			best = c
			found = true
		}
	}
	return best, found
}

func betterCaptureWindow(a, b windowCandidate) bool {
	if a.tool != b.tool {
		return !a.tool
	}
	if a.iconic != b.iconic {
		return !a.iconic
	}
	if a.titled != b.titled {
		return a.titled
	}
	if a.area != b.area {
		return a.area > b.area
	}
	return a.hwnd < b.hwnd
}
