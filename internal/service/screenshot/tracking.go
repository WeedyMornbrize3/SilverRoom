// internal/service/screenshot/tracking.go
//
// 「当前有哪些本应用启动且正在运行的游戏」的跟踪表与截图目标选择逻辑。
//
// 数据由 GameService 通过 GameTracker 接口上报（见 internal/service/game）：
//   - 会话开始 / 进程首次被观测到运行时 TrackRunningGame；
//   - 每次观测到仍在运行会重复上报（幂等，只刷新 PID 与最近观测时间）；
//   - 进程退出（结算）/ 丢弃会话 / 关闭游戏 / 应用退出时 UntrackRunningGame / ClearTrackedGames。
package screenshot

import "time"

// trackedGame 是一条正在运行的游戏会话（只存在内存里）。
type trackedGame struct {
	key        string // <source>|<workID>
	source     string
	workID     string
	title      string
	pid        uint32
	exePath    string
	startedAt  time.Time // 本次会话开始时间（同一会话重复上报保持不变）
	observedAt time.Time // 最近一次被观测到仍在运行的时间
	seq        uint64    // 单调递增，用于时间相同时的确定性排序
}

// pickCaptureTarget 从跟踪表里选这次要截的游戏：
//  1. 前台窗口所属进程 PID 命中的那个跟踪中游戏（用户正在看哪个就截哪个）；
//  2. 否则取最近启动的那个（启动时间新→旧）；启动时间相同再看最近观测时间与上报序号；
//  3. 只要跟踪表里有已知 PID 的条目，就不让 PID 未知的条目抢占（PID 未知无法定位窗口）。
func pickCaptureTarget(entries []trackedGame, foregroundPID uint32) (trackedGame, bool) {
	if len(entries) == 0 {
		return trackedGame{}, false
	}
	if foregroundPID != 0 {
		for _, e := range entries {
			if e.pid == foregroundPID {
				return e, true
			}
		}
	}
	hasKnownPID := false
	for _, e := range entries {
		if e.pid != 0 {
			hasKnownPID = true
			break
		}
	}
	var best trackedGame
	found := false
	for _, e := range entries {
		if hasKnownPID && e.pid == 0 {
			continue
		}
		if !found || newerTrackedGame(e, best) {
			best = e
			found = true
		}
	}
	return best, found
}

// newerTrackedGame 判断 a 是否比 b 更「新」：最近启动优先，其次最近观测，最后序号。
func newerTrackedGame(a, b trackedGame) bool {
	if !a.startedAt.Equal(b.startedAt) {
		return a.startedAt.After(b.startedAt)
	}
	if !a.observedAt.Equal(b.observedAt) {
		return a.observedAt.After(b.observedAt)
	}
	return a.seq > b.seq
}
