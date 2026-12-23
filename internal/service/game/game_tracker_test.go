// internal/service/game/game_tracker_test.go
//
// GameService 向截图服务上报运行中游戏的回调测试：上报时机、标题来源、结束/关闭时清除。

package game

import (
	"context"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"testing"
	"time"

	"SilverRoom/internal/database"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// fakeGameTracker 记录 GameService 上报给截图服务的调用（用于验证回调时机与参数）。
type fakeGameTracker struct {
	mu        sync.Mutex
	tracked   []trackedCall
	untracked []string
	cleared   int
}

type trackedCall struct {
	source  string
	workID  string
	title   string
	pid     uint32
	exePath string
}

func (f *fakeGameTracker) TrackRunningGame(source, workID, title string, pid uint32, exePath string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tracked = append(f.tracked, trackedCall{source: source, workID: workID, title: title, pid: pid, exePath: exePath})
}

func (f *fakeGameTracker) UntrackRunningGame(source, workID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.untracked = append(f.untracked, source+"|"+workID)
}

func (f *fakeGameTracker) ClearTrackedGames() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cleared++
}

func (f *fakeGameTracker) trackedCalls() []trackedCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]trackedCall(nil), f.tracked...)
}

func (f *fakeGameTracker) untrackedCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.untracked...)
}

func (f *fakeGameTracker) clearCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cleared
}

// exe 方式（PID 已知）：beginPlaySession 立即上报；标题取 library_works.name；丢弃会话时清除。
func TestGameTracker_BeginSessionReportsAndDropUntracks(t *testing.T) {
	s := newTestGameService(t)
	seedLibraryWork(t, s, "RJ01234567") // Name = "测试作品"
	tracker := &fakeGameTracker{}
	s.Tracker = tracker

	s.beginPlaySession(database.SourceDLsite, "rj01234567", time.Now(), "", 4321)

	calls := tracker.trackedCalls()
	if len(calls) != 1 {
		t.Fatalf("exe 方式启动应立刻上报 1 次，实际 %d", len(calls))
	}
	got := calls[0]
	if got.source != database.SourceDLsite || got.workID != "RJ01234567" || got.title != "测试作品" || got.pid != 4321 || got.exePath != "" {
		t.Fatalf("上报内容不对: %+v", got)
	}

	s.dropPlaySession(playSessionKey(database.SourceDLsite, "RJ01234567"))
	untracked := tracker.untrackedCalls()
	if len(untracked) != 1 || untracked[0] != "dlsite|RJ01234567" {
		t.Fatalf("丢弃会话应清除跟踪，实际 %+v", untracked)
	}
}

// 作品不在库里 / DB 未就绪：标题回退 workID。
func TestGameTracker_TitleFallbackWorkID(t *testing.T) {
	s := newTestGameService(t)
	tracker := &fakeGameTracker{}
	s.Tracker = tracker

	s.beginPlaySession(database.SourceDLsite, "RJ09999999", time.Now(), "", 777)
	calls := tracker.trackedCalls()
	if len(calls) != 1 || calls[0].title != "RJ09999999" {
		t.Fatalf("查不到作品标题时应回退 workID，实际 %+v", calls)
	}
}

// ServiceShutdown：结算/丢弃所有会话，并通知截图服务清空跟踪（注销 F11）。
func TestGameTracker_ServiceShutdownClears(t *testing.T) {
	s := newTestGameService(t)
	seedLibraryWork(t, s, "RJ01234567")
	tracker := &fakeGameTracker{}
	s.Tracker = tracker

	s.beginPlaySession(database.SourceDLsite, "RJ01234567", time.Now(), "", 1001)
	if err := s.ServiceShutdown(context.Background(), application.ServiceOptions{}); err != nil {
		t.Fatalf("ServiceShutdown 失败: %v", err)
	}
	if tracker.clearCount() != 1 {
		t.Fatalf("ServiceShutdown 应调用 ClearTrackedGames 1 次，实际 %d", tracker.clearCount())
	}
	if len(tracker.untrackedCalls()) != 1 {
		t.Fatalf("ServiceShutdown 结算会话时也应清除对应跟踪: %+v", tracker.untrackedCalls())
	}
}

// 进程退出（未在运行且之前见过）：结算前清除跟踪。
func TestGameTracker_SettleUntracks(t *testing.T) {
	s := newTestGameService(t)
	seedLibraryWork(t, s, "RJ01234567")
	tracker := &fakeGameTracker{}
	s.Tracker = tracker

	src := database.SourceDLsite
	key := playSessionKey(src, "RJ01234567")
	now := time.Now()
	s.mu.Lock()
	s.playSessions = map[string]*playSession{
		key: {
			key:      key,
			source:   src,
			workID:   "RJ01234567",
			title:    "测试作品",
			started:  now.Add(-time.Minute),
			lastSeen: now.Add(-10 * time.Second),
			path:     filepath.Join(t.TempDir(), "gone.exe"),
			pid:      999999,
			seen:     true,
		},
	}
	s.mu.Unlock()

	obs := s.observePlaySession(key, now)
	if obs.active || obs.running {
		t.Fatalf("进程已不在应结算会话，实际 %+v", obs)
	}
	untracked := tracker.untrackedCalls()
	if len(untracked) != 1 || untracked[0] != "dlsite|RJ01234567" {
		t.Fatalf("结算会话应清除跟踪，实际 %+v", untracked)
	}
	if _, ok := s.peekPlaySession(key); ok {
		t.Fatal("会话应已被移除")
	}
}

// Steam 方式（pid == 0）：begin 不上报；watcher / Status 首次观测到进程运行时上报 PID 与标题。
func TestGameTracker_ObserveRunningReports(t *testing.T) {
	exe, pid := spawnPingExe(t)
	s := newTestGameService(t)
	seedLibraryWork(t, s, "RJ01234567")
	tracker := &fakeGameTracker{}
	s.Tracker = tracker

	src := database.SourceDLsite
	key := playSessionKey(src, "RJ01234567")
	s.beginPlaySession(src, "RJ01234567", time.Now(), exe, 0)
	if len(tracker.trackedCalls()) != 0 {
		t.Fatalf("pid 未知（Steam 方式）时 begin 不应上报: %+v", tracker.trackedCalls())
	}

	obs := s.observePlaySession(key, time.Now())
	if !obs.running || obs.pid != pid {
		t.Fatalf("应观测到进程在运行 pid=%d，实际 %+v", pid, obs)
	}
	calls := tracker.trackedCalls()
	if len(calls) == 0 {
		t.Fatal("观测到运行时必须上报给截图服务")
	}
	last := calls[len(calls)-1]
	if last.source != src || last.workID != "RJ01234567" || last.title != "测试作品" || last.pid != pid || last.exePath != exe {
		t.Fatalf("上报内容不对: %+v", last)
	}

	// 再次观测（幂等）：仍可重复上报刷新最近观测时间，不产生重复跟踪条目（由截图服务保证）
	_ = s.observePlaySession(key, time.Now())
	if len(tracker.trackedCalls()) < 2 {
		t.Fatal("重复观测 running 应再次上报（幂等刷新）")
	}
	s.dropPlaySession(key)
}

// spawnPingExe 起一个独占的 ping.exe 进程（映像路径唯一，不会被本机其它 cmd.exe 干扰），
// 用来模拟 Steam 方式下「会话开始后进程才被 watcher 扫描到」的路径。
func spawnPingExe(t *testing.T) (string, uint32) {
	t.Helper()
	if runtime.GOOS != "windows" {
		t.Skip("进程测试只在 Windows 下跑")
	}
	executable, err := exec.LookPath("ping.exe")
	if err != nil {
		t.Skipf("找不到 ping.exe: %v", err)
	}
	cmd := exec.Command(executable, "-n", "8", "127.0.0.1")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := cmd.Start(); err != nil {
		t.Fatalf("启动测试进程失败: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	pid := uint32(cmd.Process.Pid)
	deadline := time.Now().Add(2 * time.Second)
	for !processAlive(pid, filepath.Clean(executable)) {
		if time.Now().After(deadline) {
			t.Fatalf("测试进程未按路径识别: pid=%d", pid)
		}
		time.Sleep(30 * time.Millisecond)
	}
	return filepath.Clean(executable), pid
}
