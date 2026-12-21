// internal/service/game/play_session_observe_test.go
//
// 2026-12-21 用户确认的计时口径：
//   - 外部启动完全不接管：不属于本应用会话的进程，Status 不显示运行中也不计时；
//   - 本应用会话按进程创建时间校准起点、退出按最后一次观测时间结算；
//   - 启动宽限期内一直没看到进程（Steam 启动失败）→ 丢弃会话，不写游玩时长；
//   - 没有会话时不做任何进程扫描（#75）。
package game

import (
	"context"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"

	"SilverRoom/internal/database"
)

func spawnPingCmd(t *testing.T) (string, uint32) {
	t.Helper()
	if runtime.GOOS != "windows" {
		t.Skip("进程测试只在 Windows 下跑")
	}
	executable, err := exec.LookPath("cmd.exe")
	if err != nil {
		t.Skipf("找不到 cmd.exe: %v", err)
	}
	cmd := exec.Command(executable, "/c", "ping", "-n", "8", "127.0.0.1")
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

// 外部启动的进程：Status 不显示运行中，也不创建计时会话。
func TestStatus_ExternalProcessNotTakenOver(t *testing.T) {
	exe, _ := spawnPingCmd(t)
	s := newTestGameService(t)
	ctx := context.Background()
	seedLibraryWork(t, s, "RJ01234567")
	if err := s.DB.SetGamePath(ctx, database.SourceDLsite, "RJ01234567", exe); err != nil {
		t.Fatalf("写位置失败: %v", err)
	}

	status, err := s.Status(ctx, "RJ01234567", "")
	if err != nil {
		t.Fatalf("Status 失败: %v", err)
	}
	if !status.Exists {
		t.Fatalf("exe 存在，Exists 应为 true: %+v", status)
	}
	if status.Running {
		t.Fatalf("外部启动的进程不应显示运行中: %+v", status)
	}
	if _, ok := s.peekPlaySession(playSessionKey(database.SourceDLsite, "RJ01234567")); ok {
		t.Fatal("Status 不应为外部进程创建计时会话")
	}
}

// 本应用会话（有活动会话 + 进程在跑）：Status 显示运行中，并实时累计时长。
func TestStatus_AppSessionRunning(t *testing.T) {
	exe, pid := spawnPingCmd(t)
	s := newTestGameService(t)
	ctx := context.Background()
	seedLibraryWork(t, s, "RJ01234567")
	if err := s.DB.SetGamePath(ctx, database.SourceDLsite, "RJ01234567", exe); err != nil {
		t.Fatalf("写位置失败: %v", err)
	}

	src := database.SourceDLsite
	key := playSessionKey(src, "RJ01234567")
	start := time.Now().Add(-2 * time.Minute)
	s.mu.Lock()
	s.playSessions = map[string]*playSession{
		key: {
			key:      key,
			source:   src,
			workID:   "RJ01234567",
			started:  start,
			lastSeen: time.Now(),
			path:     exe,
			pid:      pid,
			seen:     true,
		},
	}
	s.mu.Unlock()

	status, err := s.Status(ctx, "RJ01234567", "")
	if err != nil {
		t.Fatalf("Status 失败: %v", err)
	}
	if !status.Running {
		t.Fatalf("本应用启动的会话应显示运行中: %+v", status)
	}
	if status.PlayTimeTotalSeconds < 100 {
		t.Fatalf("总时长应包含当前会话的实时进度（≥100s），实际 %d", status.PlayTimeTotalSeconds)
	}
}

// 宽限期内一直没看到进程：丢弃会话，不写任何游玩记录。
func TestObservePlaySession_UnseenGraceDropsWithoutRecord(t *testing.T) {
	s := newTestGameService(t)
	seedLibraryWork(t, s, "RJ01234567")
	src := database.SourceDLsite
	key := playSessionKey(src, "RJ01234567")
	start := time.Now().Add(-20 * time.Minute)
	s.mu.Lock()
	s.playSessions = map[string]*playSession{
		key: {
			key:      key,
			source:   src,
			workID:   "RJ01234567",
			started:  start,
			lastSeen: start,
			path:     filepath.Join(t.TempDir(), "not-running.exe"),
			seen:     false,
		},
	}
	s.mu.Unlock()

	obs := s.observePlaySession(key, time.Now())
	if obs.active || obs.running {
		t.Fatalf("超过宽限且未见进程应丢弃会话，实际 %+v", obs)
	}
	if _, ok := s.peekPlaySession(key); ok {
		t.Fatal("会话应被移除")
	}
	stats, err := s.DB.GetGamePlayStats(context.Background(), src, "RJ01234567")
	if err != nil {
		t.Fatalf("读统计失败: %v", err)
	}
	if stats.PlayTimeTotalSeconds != 0 {
		t.Fatalf("启动失败的会话不该记录时长，实际 %d", stats.PlayTimeTotalSeconds)
	}
}

// 首次观察到进程时，如果进程创建时间早于本次启动请求：说明是外部已有实例，丢弃会话。
func TestObservePlaySession_ExistingProcessIsDropped(t *testing.T) {
	exe, pid := spawnPingCmd(t)
	s := newTestGameService(t)
	seedLibraryWork(t, s, "RJ01234567")
	src := database.SourceDLsite
	key := playSessionKey(src, "RJ01234567")
	// 启动请求时间故意晚于进程创建时间（+1 分钟），模拟"外部已打开、本应用只是请求启动"。
	start := time.Now().Add(time.Minute)
	s.mu.Lock()
	s.playSessions = map[string]*playSession{
		key: {
			key:      key,
			source:   src,
			workID:   "RJ01234567",
			started:  start,
			lastSeen: start,
			path:     exe,
			pid:      pid,
			seen:     false,
		},
	}
	s.mu.Unlock()

	obs := s.observePlaySession(key, time.Now())
	if obs.active || obs.running {
		t.Fatalf("已存在的进程不应被接管，实际 %+v", obs)
	}
	if _, ok := s.peekPlaySession(key); ok {
		t.Fatal("外部已有进程时，会话应被丢弃")
	}
}

// 进程退出：按最后一次观测到运行的时间结算（不是 now，也不是宽限期）。
func TestObservePlaySession_SettlesAtLastSeen(t *testing.T) {
	s := newTestGameService(t)
	seedLibraryWork(t, s, "RJ01234567")
	src := database.SourceDLsite
	key := playSessionKey(src, "RJ01234567")
	start := time.Date(2026, 12, 21, 10, 0, 0, 0, time.Local)
	lastSeen := start.Add(10 * time.Minute)
	now := lastSeen.Add(30 * time.Second)

	s.mu.Lock()
	s.playSessions = map[string]*playSession{
		key: {
			key:      key,
			source:   src,
			workID:   "RJ01234567",
			started:  start,
			lastSeen: lastSeen,
			path:     filepath.Join(t.TempDir(), "exited.exe"),
			seen:     true,
		},
	}
	s.mu.Unlock()

	obs := s.observePlaySession(key, now)
	if obs.active || obs.running {
		t.Fatalf("进程不存在应结算并移除会话，实际 %+v", obs)
	}
	stats, err := s.DB.GetGamePlayStats(context.Background(), src, "RJ01234567")
	if err != nil {
		t.Fatalf("读统计失败: %v", err)
	}
	if stats.PlayTimeTotalSeconds != int64(10*time.Minute/time.Second) {
		t.Fatalf("应按 lastSeen 结算 600 秒，实际 %d", stats.PlayTimeTotalSeconds)
	}
}
