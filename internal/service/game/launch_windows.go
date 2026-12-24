// internal/service/game/launch_windows.go
//
// Windows 下的启动实现：按启动程序扩展名分流（exe / bat / cmd / lnk / ps1），
// 支持启动参数、管理员身份与隐藏控制台；steam:// 协议地址交给 ShellExecuteW。

package game

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// preLaunchScriptTimeout 是启动前脚本的最长等待时间。
const preLaunchScriptTimeout = 60 * time.Second

// startDetachedExe 直接启动一个 exe（带可选参数），返回进程号。
//
// 工作目录设为 exe 所在目录：很多游戏按相对路径找 pak/存档/配置。
// CreationFlags 用 DETACHED_PROCESS：不继承控制台、不随父进程退出结束、不闪黑框。
func startDetachedExe(path, args string) (uint32, error) {
	cmd := exec.Command(path)
	cmd.Dir = filepath.Dir(path)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.DETACHED_PROCESS,
		CmdLine:       quotedCommandLine(path, args),
	}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := uint32(cmd.Process.Pid)
	// Release 的错误不影响"已经启动"这个事实；句柄释放失败也只影响资源回收
	_ = cmd.Process.Release()
	return pid, nil
}

// startHidden 用隐藏控制台启动一个命令（cmd.exe / powershell.exe），返回其进程号。
// 返回的 PID 只用于报告启动结果，监视对象始终是配置里的监视程序。
func startHidden(programPath, cmdLine, workDir string) (uint32, error) {
	cmd := exec.Command(programPath)
	cmd.Dir = workDir
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW,
		CmdLine:       cmdLine,
	}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := uint32(cmd.Process.Pid)
	_ = cmd.Process.Release()
	return pid, nil
}

// launchProgram 按启动程序扩展名与管理员开关启动本地程序；返回已知 PID（未知为 0）。
func launchProgram(target, args string, runAsAdmin bool) (uint32, error) {
	ext := strings.ToLower(filepath.Ext(target))
	if runAsAdmin {
		return 0, shellLaunchAsAdmin(target, args, ext)
	}
	switch ext {
	case ".exe":
		pid, err := startDetachedExe(target, args)
		if err != nil {
			return 0, fmt.Errorf("启动程序失败: %w", err)
		}
		return pid, nil
	case ".bat", ".cmd":
		return startHidden("cmd.exe", batCmdLine(target, args), filepath.Dir(target))
	case ".ps1":
		return startHidden("powershell.exe", powershellCmdLine(target, args), filepath.Dir(target))
	default:
		if err := shellExecute(target, args, "open"); err != nil {
			return 0, fmt.Errorf("通过系统打开 %s 失败: %w", filepath.Base(target), err)
		}
		return 0, nil
	}
}

// shellLaunchAsAdmin 以管理员身份启动（触发 UAC）；不返回 PID。
func shellLaunchAsAdmin(target, args, ext string) error {
	switch ext {
	case ".bat", ".cmd":
		if err := shellExecute("cmd.exe", batCmdLine(target, args), "runas"); err != nil {
			return fmt.Errorf("以管理员身份启动失败: %w", err)
		}
	case ".ps1":
		if err := shellExecute("powershell.exe", powershellCmdLine(target, args), "runas"); err != nil {
			return fmt.Errorf("以管理员身份启动失败: %w", err)
		}
	default:
		if err := shellExecute(target, args, "runas"); err != nil {
			return fmt.Errorf("以管理员身份启动失败: %w", err)
		}
	}
	return nil
}

// batCmdLine 拼 cmd.exe 执行 bat/cmd 的命令行（/s /c 的外层引号是标准写法）。
func batCmdLine(target, args string) string {
	inner := `"` + target + `"`
	if strings.TrimSpace(args) != "" {
		inner += " " + strings.TrimSpace(args)
	}
	return `cmd.exe /d /s /c "` + inner + `"`
}

// powershellCmdLine 拼 PowerShell 执行 .ps1 的命令行。
func powershellCmdLine(target, args string) string {
	line := `powershell.exe -NoProfile -ExecutionPolicy Bypass -File "` + target + `"`
	if strings.TrimSpace(args) != "" {
		line += " " + strings.TrimSpace(args)
	}
	return line
}

// quotedCommandLine 拼「带引号的程序路径 + 原始参数」。
func quotedCommandLine(path, args string) string {
	line := `"` + path + `"`
	if strings.TrimSpace(args) != "" {
		line += " " + strings.TrimSpace(args)
	}
	return line
}

// scriptCommand 返回执行脚本所需的程序与命令行（仅支持 bat / cmd / ps1）。
func scriptCommand(script string) (string, string, error) {
	switch strings.ToLower(filepath.Ext(script)) {
	case ".bat", ".cmd":
		return "cmd.exe", batCmdLine(script, ""), nil
	case ".ps1":
		return "powershell.exe", powershellCmdLine(script, ""), nil
	default:
		return "", "", fmt.Errorf("脚本只支持 .bat / .cmd / .ps1: %s", script)
	}
}

// runPreLaunchScript 同步执行启动前脚本，最多等 preLaunchScriptTimeout；失败返回带输出的错误。
func runPreLaunchScript(script string) error {
	program, cmdLine, err := scriptCommand(script)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), preLaunchScriptTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, program)
	cmd.Dir = filepath.Dir(script)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW,
		CmdLine:       cmdLine,
	}
	out, err := cmd.CombinedOutput()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("启动前脚本执行超时（%s）", preLaunchScriptTimeout)
	}
	if err != nil {
		detail := strings.TrimSpace(string(out))
		if len(detail) > 200 {
			detail = detail[:200] + "…"
		}
		if detail != "" {
			return fmt.Errorf("启动前脚本执行失败: %v: %s", err, detail)
		}
		return fmt.Errorf("启动前脚本执行失败: %w", err)
	}
	return nil
}

// startPostExitScript 异步执行退出后脚本（不等待、不阻塞结算）。
func startPostExitScript(script string) {
	go func() {
		program, cmdLine, err := scriptCommand(script)
		if err != nil {
			return
		}
		cmd := exec.Command(program)
		cmd.Dir = filepath.Dir(script)
		cmd.SysProcAttr = &syscall.SysProcAttr{
			HideWindow:    true,
			CreationFlags: windows.CREATE_NO_WINDOW,
			CmdLine:       cmdLine,
		}
		if err := cmd.Start(); err != nil {
			return
		}
		_ = cmd.Process.Release()
	}()
}

// shellExecute 用 ShellExecuteW 打开目标（协议地址 / lnk / 管理员启动）。
func shellExecute(target, params, verb string) error {
	verbPtr, err := windows.UTF16PtrFromString(verb)
	if err != nil {
		return err
	}
	targetPtr, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	var paramsPtr *uint16
	if strings.TrimSpace(params) != "" {
		if paramsPtr, err = windows.UTF16PtrFromString(params); err != nil {
			return err
		}
	}
	var dirPtr *uint16
	if dir := filepath.Dir(target); dir != "" && dir != "." {
		if dirPtr, err = windows.UTF16PtrFromString(dir); err != nil {
			return err
		}
	}
	return windows.ShellExecute(0, verbPtr, targetPtr, paramsPtr, dirPtr, windows.SW_SHOWNORMAL)
}

// startURL 用系统默认的协议处理器打开一个 URL（这里只有 steam://rungameid/<appid>）。
func startURL(url string) error {
	return shellExecute(url, "", "open")
}
