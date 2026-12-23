// internal/service/screenshot/tracking_test.go
//
// 截图目标选择测试：前台 PID 优先、最近启动排序、空标题回退 workID、重复操作幂等。

package screenshot

import (
	"context"
	"testing"
	"time"
)

func TestPickCaptureTarget(t *testing.T) {
	base := time.Date(2026, 12, 22, 13, 0, 0, 0, time.Local)
	a := trackedGame{workID: "A", pid: 100, startedAt: base, observedAt: base.Add(5 * time.Second), seq: 1}
	b := trackedGame{workID: "B", pid: 200, startedAt: base.Add(time.Minute), observedAt: base.Add(time.Minute), seq: 2}
	c := trackedGame{workID: "C", pid: 300, startedAt: base.Add(2 * time.Minute), observedAt: base.Add(2 * time.Minute), seq: 3}

	t.Run("空表", func(t *testing.T) {
		if _, ok := pickCaptureTarget(nil, 100); ok {
			t.Fatal("空跟踪表不应选出目标")
		}
	})

	t.Run("前台窗口 PID 优先", func(t *testing.T) {
		got, ok := pickCaptureTarget([]trackedGame{a, b, c}, 100)
		if !ok || got.workID != "A" {
			t.Fatalf("前台 PID 命中 A 时应选 A，实际 %+v ok=%v", got, ok)
		}
	})

	t.Run("前台 PID 不命中取最近启动", func(t *testing.T) {
		got, ok := pickCaptureTarget([]trackedGame{a, b, c}, 999)
		if !ok || got.workID != "C" {
			t.Fatalf("应选最近启动的 C，实际 %+v ok=%v", got, ok)
		}
	})

	t.Run("启动时间相同看最近观测", func(t *testing.T) {
		x := trackedGame{workID: "X", pid: 1, startedAt: base, observedAt: base.Add(time.Second), seq: 1}
		y := trackedGame{workID: "Y", pid: 2, startedAt: base, observedAt: base.Add(2 * time.Second), seq: 2}
		got, ok := pickCaptureTarget([]trackedGame{x, y}, 0)
		if !ok || got.workID != "Y" {
			t.Fatalf("应选最近观测的 Y，实际 %+v", got)
		}
	})

	t.Run("启动与观测都相同看序号", func(t *testing.T) {
		x := trackedGame{workID: "X", pid: 1, startedAt: base, observedAt: base, seq: 1}
		y := trackedGame{workID: "Y", pid: 2, startedAt: base, observedAt: base, seq: 2}
		got, ok := pickCaptureTarget([]trackedGame{x, y}, 0)
		if !ok || got.workID != "Y" {
			t.Fatalf("应选序号更大的 Y，实际 %+v", got)
		}
	})

	t.Run("优先有 PID 的条目", func(t *testing.T) {
		noPID := trackedGame{workID: "N", pid: 0, startedAt: base.Add(time.Hour), observedAt: base.Add(time.Hour), seq: 9}
		got, ok := pickCaptureTarget([]trackedGame{a, noPID}, 0)
		if !ok || got.workID != "A" {
			t.Fatalf("有已知 PID 的条目存在时不应选 PID 未知的条目，实际 %+v", got)
		}
	})
}

func TestTrackRunningGame_Idempotent(t *testing.T) {
	s := &ScreenshotService{Root: t.TempDir(), DisableHotkey: true}
	s.TrackRunningGame("", "rj1", "  游戏 A  ", 100, `C:\game\a.exe`)
	s.TrackRunningGame("dlsite", "RJ1", "游戏 A 改名", 101, `C:\game\a.exe`)

	entries := s.snapshotTracked()
	if len(entries) != 1 {
		t.Fatalf("同一作品重复上报应只有 1 条，实际 %d", len(entries))
	}
	e := entries[0]
	if e.source != "dlsite" || e.workID != "RJ1" || e.title != "游戏 A 改名" || e.pid != 101 {
		t.Fatalf("重复上报未正确刷新: %+v", e)
	}
	if e.seq != 1 {
		t.Fatalf("重复上报不应增加序号，实际 %d", e.seq)
	}

	// 空标题回退 workID
	s.TrackRunningGame("dlsite", "RJ2", "  ", 200, "")
	entries = s.snapshotTracked()
	if len(entries) != 2 {
		t.Fatalf("应有 2 条跟踪，实际 %d", len(entries))
	}
	for _, it := range entries {
		if it.workID == "RJ2" && it.title != "RJ2" {
			t.Fatalf("空标题应回退 workID，实际 %q", it.title)
		}
	}

	s.UntrackRunningGame("dlsite", "rj1")
	entries = s.snapshotTracked()
	if len(entries) != 1 || entries[0].workID != "RJ2" {
		t.Fatalf("Untrack 后应只剩 RJ2: %+v", entries)
	}
	s.ClearTrackedGames()
	if got := len(s.snapshotTracked()); got != 0 {
		t.Fatalf("Clear 后跟踪表应为空，实际 %d", got)
	}
	// 重复 Untrack / Clear 幂等不 panic
	s.UntrackRunningGame("dlsite", "rj1")
	s.ClearTrackedGames()
}

func TestCaptureNow_NoRunningGame(t *testing.T) {
	s := &ScreenshotService{Root: t.TempDir(), DisableHotkey: true}
	result, err := s.CaptureNow(context.Background())
	if err != nil {
		t.Fatalf("没有运行中游戏不应报错: %v", err)
	}
	if result.Saved {
		t.Fatalf("没有运行中游戏时 Saved 应为 false: %+v", result)
	}
	if result.Message == "" {
		t.Fatal("没有运行中游戏时应给出 Message 说明")
	}
}

func TestPickCaptureWindow(t *testing.T) {
	tool := windowCandidate{hwnd: 1, pid: 1, clientW: 2000, clientH: 2000, area: 4000000, tool: true, titled: true}
	iconic := windowCandidate{hwnd: 2, pid: 1, clientW: 1920, clientH: 1080, area: 2073600, iconic: true, titled: true}
	splash := windowCandidate{hwnd: 3, pid: 1, clientW: 800, clientH: 600, area: 480000, titled: true}
	mainWin := windowCandidate{hwnd: 4, pid: 1, clientW: 1280, clientH: 720, area: 921600, titled: true}
	untitled := windowCandidate{hwnd: 5, pid: 1, clientW: 1600, clientH: 900, area: 1440000}
	empty := windowCandidate{hwnd: 6, pid: 1, clientW: 0, clientH: 0}

	got, ok := pickCaptureWindow([]windowCandidate{tool, iconic, splash, mainWin, untitled, empty})
	if !ok || got.hwnd != mainWin.hwnd {
		t.Fatalf("应选非工具、非最小、有标题、面积最大的主窗口，实际 %+v", got)
	}
	if _, ok := pickCaptureWindow([]windowCandidate{empty}); ok {
		t.Fatal("没有有效候选时应返回 false")
	}
	if got, ok := pickCaptureWindow([]windowCandidate{iconic, splash}); !ok || got.hwnd != splash.hwnd {
		t.Fatalf("非最小化窗口应优先于最小化窗口: %+v", got)
	}
}
