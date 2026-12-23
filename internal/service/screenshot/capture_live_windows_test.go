//go:build windows

// internal/service/screenshot/capture_live_windows_test.go
//
// 可选的真实窗口捕获验证（默认跳过）：临时起一个 PowerShell WinForms 窗口，
// 验证按 PID 找窗口、PrintWindow 抓图并裁到客户区、像素颜色正确。

package screenshot

import (
	"os"
	"os/exec"
	"testing"
	"time"
)

// TestLiveWindowCapture 是可选的真实窗口捕获验证（默认跳过，不干扰日常单测）。
// 设置环境变量 SILVERROOM_LIVE_CAPTURE=1 后运行：
//
//	SILVERROOM_LIVE_CAPTURE=1 go test ./internal/service/screenshot/ -run TestLiveWindowCapture -v
//
// 会临时起一个 PowerShell WinForms 窗口（背景色 RGB(10,120,200)、客户区 320x200），
// 验证「按 PID 找主窗口 → PrintWindow 抓图并裁到客户区 → 像素颜色正确」整条链路。
func TestLiveWindowCapture(t *testing.T) {
	if os.Getenv("SILVERROOM_LIVE_CAPTURE") != "1" {
		t.Skip("设置 SILVERROOM_LIVE_CAPTURE=1 才运行真实窗口捕获验证")
	}
	script := `Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
$f = New-Object System.Windows.Forms.Form
$f.Text = 'ShotTestWindow'
$f.ClientSize = New-Object System.Drawing.Size(320, 200)
$f.BackColor = [System.Drawing.Color]::FromArgb(10, 120, 200)
$f.StartPosition = 'Manual'
$f.Location = New-Object System.Drawing.Point(80, 80)
$f.TopMost = $true
[System.Windows.Forms.Application]::Run($f)`
	cmd := exec.Command("powershell.exe", "-NoProfile", "-WindowStyle", "Hidden", "-Command", script)
	if err := cmd.Start(); err != nil {
		t.Fatalf("启动 PowerShell 测试窗口失败: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	pid := uint32(cmd.Process.Pid)

	var hwnd uintptr
	deadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(deadline) {
		if best, ok := pickCaptureWindow(enumerateGameWindows(pid, "")); ok && !best.iconic {
			hwnd = best.hwnd
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if hwnd == 0 {
		t.Skip("当前环境没有可见桌面窗口（可能是无头会话），跳过真实捕获验证")
	}
	time.Sleep(600 * time.Millisecond) // 等窗体完成首帧绘制

	img, err := captureWindowClient(hwnd)
	if err != nil {
		t.Fatalf("captureWindowClient 失败: %v", err)
	}
	b := img.Bounds()
	if b.Dx() != 320 || b.Dy() != 200 {
		t.Fatalf("捕获尺寸应为客户区 320x200，实际 %dx%d", b.Dx(), b.Dy())
	}
	c := img.RGBAAt(160, 100)
	if absInt(int(c.R)-10) > 12 || absInt(int(c.G)-120) > 12 || absInt(int(c.B)-200) > 12 {
		t.Fatalf("中心像素颜色不对（应接近 10,120,200），实际 %+v", c)
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
