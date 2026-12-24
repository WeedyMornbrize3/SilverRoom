// internal/service/game/game_service.go
//
// 游戏启动服务：把游戏库里的作品和本机游戏程序接起来——记录/校验位置、按 steam/exe 方式启动、
// 查询运行状态、打开游戏文件夹。位置存在 library_works.monitor_path；计时见 play_time.go，
// 进程检测见 process_windows.go，启动进程见 launch_windows.go。

package game

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"SilverRoom/internal/applog"
	"SilverRoom/internal/database"
	"SilverRoom/internal/service/scan"
)

// SteamEnglishNameFetcher 用于「打开游戏文件夹」的兜底：
// manifest 找不到时，用 Steam 商店英文名去匹配 common 下的文件夹。
type SteamEnglishNameFetcher interface {
	FetchSteamEnglishName(ctx context.Context, appID string) (string, error)
}

// GameTracker 由截图服务（internal/service/screenshot.ScreenshotService）实现：
// GameService 在会话观测到游戏进程运行时上报正在运行的游戏，会话结束/丢弃/关闭时清除。
// 用接口回调避免 game 包 import screenshot；未注入（nil）时所有上报都是空操作。
// 约束：所有回调都在释放 GameService.mu 之后调用，避免回调实现间接调回本服务造成死锁。
type GameTracker interface {
	TrackRunningGame(source, workID, title string, pid uint32, exePath string)
	UntrackRunningGame(source, workID string)
	ClearTrackedGames()
}

// GameService 是暴露给前端的游戏启动服务。
type GameService struct {
	DB *database.SQLiteService
	// SteamNames 可选（main.go 注入 MetaApiService）；为 nil 时跳过按英文名匹配的兜底。
	SteamNames SteamEnglishNameFetcher
	// Tracker 可选（main.go 注入截图服务）；为 nil 时不上报运行中的游戏。
	Tracker GameTracker

	// running 是「正在运行的游戏」缓存：key = 归一化后的 exe 绝对路径，value = 进程号。
	//
	// 缓存只是加速与状态来源；每次查询仍会复核进程是否真的还在（PID 可能被系统复用，进程也可能自己退出）。
	mu      sync.Mutex
	running map[string]uint32

	// playSessions 是「正在计时」的游戏会话：key = 来源|编号（见 play_time.go）。
	// 与 running 共用一把锁；running 表示进程在不在，playSessions 表示这段时长记给谁、从何时起算。
	playSessions map[string]*playSession
}

// GameFolderResult 是「打开游戏文件夹」的结果。
// Missing=true 表示没有可用的位置信息（前端据此提示并引导用户选一次 exe）。
type GameFolderResult struct {
	WorkID  string `json:"workId"`
	Folder  string `json:"folder"`
	ExePath string `json:"exePath"`
	Opened  bool   `json:"opened"`
	Missing bool   `json:"missing"`
	Message string `json:"message"`
}

// MonitorPathState 是「设置监视程序」成功后返回的状态。
// Path 是归一化后的绝对路径；Exists 是写入前校验时文件确实存在（SetMonitorPath 只存能打开的程序）。
type MonitorPathState struct {
	WorkID string `json:"workId"`
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
}

// SetMonitorPathRequest 是「设置监视程序」的入参；可选参数统一用结构体承载。
type SetMonitorPathRequest struct {
	WorkID string `json:"workId"`
	Path   string `json:"path"`
	Source string `json:"source"` // 元数据来源，空 = dlsite
}

// UpdateLaunchConfigRequest 是「启动设置」整份保存的入参。
type UpdateLaunchConfigRequest struct {
	WorkID          string `json:"workId"`
	Source          string `json:"source"` // 元数据来源，空 = dlsite
	Mode            string `json:"mode"`   // 空 = 按来源默认；steam / exe
	LaunchPath      string `json:"launchPath"`
	LaunchArgs      string `json:"launchArgs"`
	MonitorPath     string `json:"monitorPath"`
	RunAsAdmin      bool   `json:"runAsAdmin"`
	PreLaunchScript string `json:"preLaunchScript"`
	PostExitScript  string `json:"postExitScript"`
}

// GameLaunchConfigState 是保存启动配置后的结果；Mode 为生效值，路径均已归一化为绝对路径。
type GameLaunchConfigState struct {
	WorkID          string `json:"workId"`
	Mode            string `json:"mode"`
	LaunchPath      string `json:"launchPath"`
	LaunchArgs      string `json:"launchArgs"`
	MonitorPath     string `json:"monitorPath"`
	RunAsAdmin      bool   `json:"runAsAdmin"`
	PreLaunchScript string `json:"preLaunchScript"`
	PostExitScript  string `json:"postExitScript"`
}

// SetLaunchModeRequest 是「切换启动方式」的入参（Steam 源才有得选）。
//
// Mode："steam" = 跑 steam://rungameid/<appid> 交给 Steam 客户端；
// "exe" = 直接跑库里记录的 monitor_path；空串 = 恢复默认（Steam 源走 steam，其它走 exe）。
type SetLaunchModeRequest struct {
	WorkID string `json:"workId"`
	Source string `json:"source"`
	Mode   string `json:"mode"`
}

// GameLaunchModeState 是切换启动方式后的结果。Mode 是**生效值**（空串已按来源解析）。
type GameLaunchModeState struct {
	WorkID string `json:"workId"`
	Mode   string `json:"mode"`
}

// GameLaunchResult 是「启动游戏」的结果。
//
// Missing 单独给一个布尔字段（而不是只靠错误字符串）：前端靠它判断是「位置没设置/文件不在了，
// 需要让用户选一次 exe」还是「启动真的失败了」，不解析中文错误文案来分支。
// Mode 是这次实际用的启动方式（steam / exe），前端据此显示回执。
type GameLaunchResult struct {
	WorkID      string `json:"workId"`
	LaunchPath  string `json:"launchPath"`  // 实际启动的程序 / 协议地址
	MonitorPath string `json:"monitorPath"` // 实际监视的 exe（空 = 未设置，不计时）
	Started     bool   `json:"started"`
	Running     bool   `json:"running"`
	Missing     bool   `json:"missing"`
	Message     string `json:"message"`
	Mode        string `json:"mode"`
}

// GameStatus 是「这个作品的游戏状态」：位置、文件是否还在、是否正在运行。
//
// 前端进入作品详情 / 定时轮询时调用：
//   - Path 为空      → 还没设置位置（第一次点启动去选程序）；
//   - Exists = false → 位置记了但 exe 已不在（提示已删除或变更位置，启动按钮禁用）；
//   - Running = true → 游戏正在运行（按钮显示「运行中」并禁用，防止重复启动）。
//
// LaunchMode 是生效的启动方式（steam / exe）：Steam 源默认 steam，其余默认 exe。
//
// LastLaunchAt 是上次启动时间；PlayTimeTotalSeconds 是累计运行总时长（含当前正在跑的这一段）；
// QuitGameTimeStamp 是上次退出时间（入库时等于添加时间，还没退出过）。
type GameStatus struct {
	WorkID          string `json:"workId"`
	MonitorPath     string `json:"monitorPath"` // 生效的监视程序（monitor_path，空时回落启动 exe）
	LaunchPath      string `json:"launchPath"`  // 生效的启动程序（launch_path 空时 = monitorPath）
	LaunchArgs      string `json:"launchArgs"`
	RunAsAdmin      bool   `json:"runAsAdmin"`
	PreLaunchScript string `json:"preLaunchScript"`
	PostExitScript  string `json:"postExitScript"`
	MonitorExists   bool   `json:"monitorExists"`
	LaunchExists    bool   `json:"launchExists"`
	Running         bool   `json:"running"`
	PID             uint32 `json:"pid"`
	LaunchMode      string `json:"launchMode"`

	QuitGameTimeStamp    string `json:"quitGameTimeStamp,omitempty"`
	LastLaunchAt         string `json:"lastLaunchAt,omitempty"`
	PlayTimeTotalSeconds int64  `json:"playTimeTotalSeconds"`
}

// ===== 对外方法 =====

// SetMonitorPath 记录/更新一个作品的监视程序（用户点「游戏启动」但没有位置、或主动「更换位置」时调用）。
//
// 写入前必须校验：路径非空、解析成绝对路径后文件真的存在、且不是文件夹。
// 这样库里不会存进一条「误选文件夹」或「已经不存在的程序」，启动时就不会莫名失败。
func (s *GameService) SetMonitorPath(ctx context.Context, req SetMonitorPathRequest) (MonitorPathState, error) {
	state := MonitorPathState{WorkID: strings.ToUpper(strings.TrimSpace(req.WorkID))}
	if state.WorkID == "" {
		return state, errors.New("作品编号为空")
	}
	if s.DB == nil {
		return state, errors.New("数据库未就绪")
	}

	path, err := normalizeMonitorPath(req.Path)
	if err != nil {
		return state, err
	}
	if path == "" {
		return state, errors.New("监视程序为空")
	}

	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	if err := s.DB.SetMonitorPath(ctx, sourceOrDefault(req.Source), state.WorkID, path); err != nil {
		return state, err
	}
	state.Path = path
	state.Exists = true
	return state, nil
}

// Status 读一个作品的游戏状态：位置、exe 是否还存在、是否正在运行。
//
// 前端进入作品详情时调一次，之后定时轮询（运行中 ↔ 已退出 要能实时反映）。
// 运行状态的判定顺序：
//  1. 路径为空 → 一切都是 false；
//  2. exe 不在 → 丢掉缓存里的路径，返回 Exists=false；
//  3. 先查缓存：缓存里有 PID 且该 PID 的映像仍是这个 exe → 运行中；
//     缓存里的 PID 已失效（进程退出 / PID 被复用）→ 从缓存移除；
//  4. 缓存没有命中 → 扫一遍系统进程找这个 exe，找到就把路径+PID 载入缓存。
//
// 进程查询本身很便宜（Toolhelp 快照），每次进入页面/轮询调一次足够实时。
func (s *GameService) Status(ctx context.Context, workID, source string) (GameStatus, error) {
	status := GameStatus{WorkID: strings.ToUpper(strings.TrimSpace(workID))}
	if status.WorkID == "" {
		return status, nil
	}
	if s.DB == nil {
		return status, errors.New("数据库未就绪")
	}

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	src := sourceOrDefault(source)
	cfg, err := s.DB.GetLaunchConfig(ctx, src, status.WorkID)
	if err != nil {
		return status, err
	}
	monitorPath := effectiveMonitorPath(cfg)
	launchTarget := effectiveLaunchTarget(cfg, monitorPath)
	// 返回库里存的原始值（空 = 跟随另一项），前端表单编辑用；生效值由前端按同一规则补全。
	status.MonitorPath = cfg.MonitorPath
	status.LaunchPath = cfg.LaunchPath
	status.LaunchArgs = cfg.LaunchArgs
	status.RunAsAdmin = cfg.RunAsAdmin
	status.PreLaunchScript = cfg.PreLaunchScript
	status.PostExitScript = cfg.PostExitScript
	status.MonitorExists = monitorPath != "" && gameFileExists(monitorPath)
	status.LaunchExists = launchTarget != "" && gameFileExists(launchTarget)
	status.LaunchMode = resolveLaunchMode(cfg.Mode, src)

	// 游玩统计先读出来：就算没有位置 / 没在运行，动作栏也要能显示上次启动时间与运行总时长。
	stats, statsErr := s.DB.GetGamePlayStats(ctx, src, status.WorkID)
	if statsErr == nil {
		status.QuitGameTimeStamp = formatStatusTime(stats.QuitGameTimeStamp)
		status.LastLaunchAt = formatStatusTime(stats.LastLaunchAt)
		status.PlayTimeTotalSeconds = stats.PlayTimeTotalSeconds
	}

	if !status.MonitorExists {
		if monitorPath != "" {
			// 监视程序已被删除：缓存里若还留着它，一并移除。
			s.forgetRunning(monitorPath)
		}
		return status, nil
	}
	path := monitorPath
	// 运行状态只认「本应用通过 Launch 启动的会话」：外部启动不接管，不显示运行中、也不计时。
	// 没有活动会话时这里不扫描任何进程；只有库里留下「未结算会话」特征时才做一次恢复检查。
	key := playSessionKey(src, status.WorkID)
	if _, ok := s.peekPlaySession(key); !ok && statsErr == nil {
		// 应用被杀/崩溃留下的未结算会话：quit == lastLaunchAt 是唯一特征。
		// 只有进程确实还在跑、且创建时间与那次启动对得上，才恢复计时
		// （创建时间早于启动请求说明是外部已有进程，不接管）。
		if !stats.LastLaunchAt.IsZero() && stats.QuitGameTimeStamp.Equal(stats.LastLaunchAt) {
			if pid, ok := findRunningProcess(path); ok {
				recoverable := true
				if created, ok := processStartTime(pid); ok && created.Before(stats.LastLaunchAt.Add(-processCreationTolerance)) {
					recoverable = false
				}
				if recoverable {
					s.recoverPlaySession(src, status.WorkID, stats, path, pid)
				}
			}
		}
	}
	_, hadSession := s.peekPlaySession(key)
	obs := s.observePlaySession(key, time.Now())
	if obs.running {
		status.Running = true
		status.PID = obs.pid
		// 总时长带上当前会话的实时进度（前端每 5 秒轮询一次能看到它在涨）
		status.PlayTimeTotalSeconds += s.activePlaySeconds(src, status.WorkID)
	} else if hadSession {
		// 这次观测刚好结算/丢弃了会话：重读一次库，别让前端多等一轮才看到最新总时长。
		if fresh, err := s.DB.GetGamePlayStats(ctx, src, status.WorkID); err == nil {
			status.QuitGameTimeStamp = formatStatusTime(fresh.QuitGameTimeStamp)
			status.LastLaunchAt = formatStatusTime(fresh.LastLaunchAt)
			status.PlayTimeTotalSeconds = fresh.PlayTimeTotalSeconds
		}
	}
	return status, nil
}

// Launch 启动游戏：按库里记录的启动方式分流。
//
//   - steam 方式（Steam 源默认）：跑 steam://rungameid/<appid>，由 Steam 客户端拉起，不需要 monitor_path；
//   - exe 方式（其它来源默认，或手动切回）：用 monitor_path 起独立进程。
//
// 分支：
//   - exe 方式下没有记录 / 记录的文件已不存在 → 返回 Started=false、Missing=true、
//     Message 说明原因（不报 error，由前端弹选择框）；
//   - 有文件但进程起不来（权限/损坏/被拦截）→ 返回 error；
//   - 成功 → Started=true，exe 方式还会把 PID 载入运行缓存。
//
// 启动实现见 launch_windows.go：exe 用独立进程且工作目录设为 exe 所在目录；Steam URL 交给系统协议处理器。
func (s *GameService) Launch(ctx context.Context, workID, source string) (GameLaunchResult, error) {
	result := GameLaunchResult{WorkID: strings.ToUpper(strings.TrimSpace(workID))}
	if result.WorkID == "" {
		return result, errors.New("作品编号为空")
	}
	if s.DB == nil {
		return result, errors.New("数据库未就绪")
	}

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	src := sourceOrDefault(source)

	cfg, err := s.DB.GetLaunchConfig(ctx, src, result.WorkID)
	if err != nil {
		return result, err
	}
	mode := resolveLaunchMode(cfg.Mode, src)
	result.Mode = mode

	// Steam 方式：不需要本地 exe（没装在本地 / 用户就是要让 Steam 客户端处理都成立）
	if mode == database.LaunchModeSteam {
		appID := steamAppID(result.WorkID)
		if appID == "" {
			return result, fmt.Errorf("作品编号 %q 不是有效的 Steam appid", result.WorkID)
		}
		// Steam 方式没有 PID，需要本机 exe 当监控对象才能判断游戏何时启动/退出并计时。
		// 库里没记（或记的 exe 已不存在）就现场按 appid 找安装目录并递归挑最匹配的主程序。
		monitorPath := effectiveMonitorPath(cfg)
		if monitorPath == "" || !gameFileExists(monitorPath) {
			if folder := s.resolveSteamGameFolder(ctx, result.WorkID, ""); folder != "" {
				if picked, perr := scan.PickGameExecutable(ctx, folder, filepath.Base(folder)); perr == nil && picked != "" {
					monitorPath = picked
					_ = s.DB.SetMonitorPath(ctx, src, result.WorkID, monitorPath)
				}
			}
		}
		if strings.TrimSpace(cfg.PreLaunchScript) != "" {
			if err := runPreLaunchScript(cfg.PreLaunchScript); err != nil {
				return result, err
			}
		}
		url := steamRunGameURL(appID)
		if err := startURL(url); err != nil {
			return result, fmt.Errorf("通过 Steam 启动失败: %w", err)
		}
		result.Started = true
		result.LaunchPath = url
		result.MonitorPath = monitorPath
		s.emitGameLaunched(src, result.WorkID)
		if monitorPath == "" || !gameFileExists(monitorPath) {
			// 没有监控对象就无法判断游戏何时启动/退出：照常交给 Steam 启动，但不建计时会话，
			// 并明确提醒用户手动选择 exe（前端作品页也有「选择游戏程序」入口）。
			result.Message = fmt.Sprintf("已请求 Steam 启动游戏（%s）；未找到用于计时的监视程序，请到「启动设置」选择监视 exe", url)
			return result, nil
		}
		result.Message = fmt.Sprintf("已请求 Steam 启动游戏（%s）", url)
		// 开始计时：Steam 方式没有 PID；watcher 扫描这个监控 exe，
		// 看到进程后按进程创建时间校准起点，进程消失时结算。
		s.beginPlaySession(src, result.WorkID, time.Now(), monitorPath, 0)
		return result, nil
	}

	// 本地程序：启动程序优先 launch_path，空则回落到监视程序。
	monitorPath := effectiveMonitorPath(cfg)
	launchTarget := effectiveLaunchTarget(cfg, monitorPath)
	result.MonitorPath = monitorPath
	result.LaunchPath = launchTarget
	if launchTarget == "" {
		result.Missing = true
		result.Message = "还没有记录这个游戏的启动程序"
		return result, nil
	}
	if !gameFileExists(launchTarget) {
		s.forgetRunning(monitorPath)
		result.Missing = true
		result.Message = fmt.Sprintf("启动程序不存在（可能被移动或卸载）：%s", launchTarget)
		return result, nil
	}

	if strings.TrimSpace(cfg.PreLaunchScript) != "" {
		if err := runPreLaunchScript(cfg.PreLaunchScript); err != nil {
			return result, err
		}
	}

	pid, err := launchProgram(launchTarget, cfg.LaunchArgs, cfg.RunAsAdmin)
	if err != nil {
		applog.Error("game", "启动游戏失败: %s/%s target=%s err=%v", src, result.WorkID, launchTarget, err)
		return result, fmt.Errorf("启动游戏失败: %w", err)
	}
	result.Started = true
	result.Message = fmt.Sprintf("已启动游戏：%s", launchTarget)
	applog.Info("game", "启动程序: %s/%s target=%s pid=%d", src, result.WorkID, launchTarget, pid)
	s.emitGameLaunched(src, result.WorkID)

	if monitorPath == "" {
		result.Message = fmt.Sprintf("已启动：%s；未设置监视程序，无法统计游玩时长与截图提醒，请到「启动设置」选择监视 exe", launchTarget)
		return result, nil
	}
	if !gameFileExists(monitorPath) {
		result.Message = fmt.Sprintf("已启动：%s；监视程序不存在（%s），无法统计游玩时长与截图提醒，请到「启动设置」重新选择", launchTarget, monitorPath)
		return result, nil
	}

	// 只有启动程序本身就是监视 exe 且拿到了 PID 时，才能直接用 PID 判断运行；
	// bat / lnk / 管理员启动都没有对应监视进程的 PID，交给 watcher 扫描监视 exe。
	sessionPid := uint32(0)
	if pid != 0 && !cfg.RunAsAdmin && normalizePathKey(launchTarget) == normalizePathKey(monitorPath) {
		s.rememberRunning(monitorPath, pid)
		result.Running = true
		sessionPid = pid
	}
	s.beginPlaySession(src, result.WorkID, time.Now(), monitorPath, sessionPid)
	return result, nil
}

// OpenGameFolder 在资源管理器里打开这个作品的游戏文件夹（有 exe 时选中 exe）。
//
// 位置来源：
//   - Steam 源：先用 appid 读本机 appmanifest 得到 <库>\\steamapps\\common\\<installdir>；
//     manifest 找不到时用 Steam 商店接口的英文名去匹配 common 下的文件夹名；
//   - 其它源：用监视程序（monitor_path，空则启动程序 launch_path）的所在目录。
//
// 找不到时返回 Missing=true + 说明（不报 error），前端据此提示并引导用户选一次 exe。
func (s *GameService) OpenGameFolder(ctx context.Context, workID, source string) (GameFolderResult, error) {
	result := GameFolderResult{WorkID: strings.ToUpper(strings.TrimSpace(workID))}
	if result.WorkID == "" {
		return result, errors.New("作品编号为空")
	}
	if s.DB == nil {
		return result, errors.New("数据库未就绪")
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()

	src := sourceOrDefault(source)
	cfg, err := s.DB.GetLaunchConfig(ctx, src, result.WorkID)
	if err != nil {
		return result, err
	}
	monitorPath := effectiveMonitorPath(cfg)
	launchTarget := effectiveLaunchTarget(cfg, monitorPath)

	var folder, exe string
	if src == database.SourceSteam {
		exe = monitorPath
		folder = s.resolveSteamGameFolder(ctx, result.WorkID, monitorPath)
		if folder == "" && monitorPath != "" {
			if info, serr := os.Stat(filepath.Dir(monitorPath)); serr == nil && info.IsDir() {
				folder = filepath.Dir(monitorPath)
			}
		}
		if folder == "" && launchTarget != "" {
			if info, serr := os.Stat(filepath.Dir(launchTarget)); serr == nil && info.IsDir() {
				folder = filepath.Dir(launchTarget)
			}
		}
	} else {
		base := monitorPath
		if base == "" {
			base = launchTarget
		}
		if strings.TrimSpace(base) == "" {
			result.Missing = true
			result.Message = "还没有记录这个游戏的启动位置"
			return result, nil
		}
		folder = filepath.Dir(base)
		if monitorPath != "" && gameFileExists(monitorPath) {
			exe = monitorPath
		} else if launchTarget != "" && gameFileExists(launchTarget) {
			exe = launchTarget
		}
	}

	if folder == "" {
		result.Missing = true
		result.Message = "没有找到游戏安装文件夹（可能未安装或已移动）"
		return result, nil
	}
	if info, serr := os.Stat(folder); serr != nil || !info.IsDir() {
		result.Missing = true
		result.Message = fmt.Sprintf("游戏文件夹不存在：%s", folder)
		return result, nil
	}
	if exe != "" && !gameFileExists(exe) {
		// exe 被移走/删除时仍然打开目录，只是不选中任何文件
		exe = ""
	}
	if exe == "" && src == database.SourceSteam {
		// 没记录 exe 的 Steam 游戏：在安装目录里挑一个主程序，让资源管理器能选中它
		if picked, perr := scan.PickGameExecutable(ctx, folder, ""); perr == nil && picked != "" {
			exe = picked
		}
	}

	result.Folder = folder
	result.ExePath = exe
	if err := openGameFolderInExplorer(folder, exe); err != nil {
		return result, fmt.Errorf("打开文件夹失败: %w", err)
	}
	result.Opened = true
	return result, nil
}

// resolveSteamGameFolder 按 appid 找 Steam 安装目录；manifest 不可用时用英文名匹配 common。
func (s *GameService) resolveSteamGameFolder(ctx context.Context, workID, monitorPath string) string {
	if monitorPath != "" && gameFileExists(monitorPath) {
		return filepath.Dir(monitorPath)
	}
	appID := steamAppID(workID)
	if appID == "" {
		return ""
	}
	if folder, ok := scan.ResolveSteamAppFolder(appID); ok {
		return folder
	}
	if s.SteamNames != nil {
		if englishName, err := s.SteamNames.FetchSteamEnglishName(ctx, appID); err == nil {
			if folder, ok := scan.FindSteamCommonFolderByName(englishName); ok {
				return folder
			}
		}
	}
	return ""
}

// SetLaunchMode 切换一个作品的启动方式（Steam 源的作品才有"通过 Steam / 本地程序"两种）。
//
// 只改「下次怎么启动」，不顺手启动游戏。mode 的取值与校验见 database.SetLaunchMode；
// 额外一条：steam 方式只对 steam 来源开放 —— dlsite 作品没有 appid，拼不出 Steam URL。
func (s *GameService) SetLaunchMode(ctx context.Context, req SetLaunchModeRequest) (GameLaunchModeState, error) {
	state := GameLaunchModeState{WorkID: strings.ToUpper(strings.TrimSpace(req.WorkID))}
	if state.WorkID == "" {
		return state, errors.New("作品编号为空")
	}
	if s.DB == nil {
		return state, errors.New("数据库未就绪")
	}

	src := sourceOrDefault(req.Source)
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	switch mode {
	case "", database.LaunchModeSteam, database.LaunchModeExe:
	default:
		return state, fmt.Errorf("不支持的启动方式: %q", req.Mode)
	}
	if mode == database.LaunchModeSteam && src != database.SourceSteam {
		return state, errors.New("只有 Steam 来源的作品才能通过 Steam 启动")
	}

	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	if err := s.DB.SetLaunchMode(ctx, src, state.WorkID, mode); err != nil {
		return state, err
	}
	state.Mode = resolveLaunchMode(mode, src)
	return state, nil
}

// UpdateLaunchConfig 整份保存一个作品的启动设置（启动方式 / 启动程序 / 参数 / 监视程序 /
// 管理员运行 / 启动前与退出后脚本）。只写库，不顺手启动游戏。
//
// 校验：mode 只能是空 / steam / exe，steam 仅对 Steam 来源开放；非空路径必须存在；
// 监视程序必须是 .exe；脚本只接受 .bat / .cmd / .ps1；空路径表示清空该项。
func (s *GameService) UpdateLaunchConfig(ctx context.Context, req UpdateLaunchConfigRequest) (GameLaunchConfigState, error) {
	state := GameLaunchConfigState{WorkID: strings.ToUpper(strings.TrimSpace(req.WorkID))}
	if state.WorkID == "" {
		return state, errors.New("作品编号为空")
	}
	if s.DB == nil {
		return state, errors.New("数据库未就绪")
	}

	src := sourceOrDefault(req.Source)
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	switch mode {
	case "", database.LaunchModeSteam, database.LaunchModeExe:
	default:
		return state, fmt.Errorf("不支持的启动方式: %q", req.Mode)
	}
	if mode == database.LaunchModeSteam && src != database.SourceSteam {
		return state, errors.New("只有 Steam 来源的作品才能通过 Steam 启动")
	}

	monitorPath := ""
	if strings.TrimSpace(req.MonitorPath) != "" {
		var err error
		monitorPath, err = normalizeMonitorPath(req.MonitorPath)
		if err != nil {
			return state, err
		}
	}
	launchPath, err := normalizeLaunchPath(req.LaunchPath)
	if err != nil {
		return state, err
	}
	preScript, err := normalizeScriptPath(req.PreLaunchScript, "启动前脚本")
	if err != nil {
		return state, err
	}
	postScript, err := normalizeScriptPath(req.PostExitScript, "退出后脚本")
	if err != nil {
		return state, err
	}

	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	cfg := database.LaunchConfig{
		Mode:            mode,
		LaunchPath:      launchPath,
		LaunchArgs:      strings.TrimSpace(req.LaunchArgs),
		MonitorPath:     monitorPath,
		RunAsAdmin:      req.RunAsAdmin,
		PreLaunchScript: preScript,
		PostExitScript:  postScript,
	}
	if err := s.DB.SetLaunchConfig(ctx, src, state.WorkID, cfg); err != nil {
		return state, err
	}
	state.Mode = resolveLaunchMode(mode, src)
	state.LaunchPath = launchPath
	state.LaunchArgs = cfg.LaunchArgs
	state.MonitorPath = monitorPath
	state.RunAsAdmin = cfg.RunAsAdmin
	state.PreLaunchScript = preScript
	state.PostExitScript = postScript
	return state, nil
}

// ===== 内部实现 =====

// sourceOrDefault 来源标识：空值一律当 dlsite（当前唯一来源）。
func sourceOrDefault(source string) string {
	source = strings.ToLower(strings.TrimSpace(source))
	if source == "" {
		return database.SourceDLsite
	}
	return source
}

// defaultLaunchMode 按来源取默认启动方式：Steam 来源默认跑 steam://rungameid/<appid>（不依赖本地 exe），其它来源跑本地程序。
func defaultLaunchMode(source string) string {
	if source == database.SourceSteam {
		return database.LaunchModeSteam
	}
	return database.LaunchModeExe
}

// resolveLaunchMode 把库里存的值解析成生效值：空串/非法值一律退回来源默认，
// 这样「从没选过」和「显式选了默认」对启动行为是一致的。
func resolveLaunchMode(stored, source string) string {
	switch strings.ToLower(strings.TrimSpace(stored)) {
	case database.LaunchModeSteam:
		return database.LaunchModeSteam
	case database.LaunchModeExe:
		return database.LaunchModeExe
	default:
		return defaultLaunchMode(source)
	}
}

// steamAppID 校验并返回 Steam appid（纯数字）；不是数字就返回空串。
// 不引 getMeta 包：这里只需要"是不是一串数字"，不需要商店接口那一套。
func steamAppID(workID string) string {
	id := strings.TrimSpace(workID)
	if id == "" {
		return ""
	}
	for _, r := range id {
		if r < '0' || r > '9' {
			return ""
		}
	}
	return id
}

// steamRunGameURL 是 Steam 官方的「启动指定游戏」协议地址（Steam 客户端已安装时由系统转交）。
func steamRunGameURL(appID string) string {
	return "steam://rungameid/" + appID
}

// effectiveMonitorPath 返回生效的监视程序：优先 monitor_path；为空且启动程序是 exe 时回落启动程序。
func effectiveMonitorPath(cfg database.LaunchConfig) string {
	if path := strings.TrimSpace(cfg.MonitorPath); path != "" {
		return path
	}
	if strings.EqualFold(filepath.Ext(cfg.LaunchPath), ".exe") {
		return strings.TrimSpace(cfg.LaunchPath)
	}
	return ""
}

// effectiveLaunchTarget 返回生效的启动程序：优先 launch_path；为空时回落监视程序。
func effectiveLaunchTarget(cfg database.LaunchConfig, monitorPath string) string {
	if path := strings.TrimSpace(cfg.LaunchPath); path != "" {
		return path
	}
	return strings.TrimSpace(monitorPath)
}

// normalizeExistingFile 把入参路径转成绝对路径，并校验它确实是一个存在的文件。
// 注意：必须存绝对路径；启动进程时工作目录是程序所在目录，相对路径换上下文就失效。
func normalizeExistingFile(raw, label string) (string, error) {
	path := strings.TrimSpace(raw)
	if path == "" {
		return "", nil
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("解析%s路径 %q 失败: %w", label, path, err)
	}
	abs = filepath.Clean(abs)
	info, err := os.Stat(abs)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("%s不存在: %s", label, abs)
		}
		return "", fmt.Errorf("无法访问%s %s: %w", label, abs, err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("选中的是文件夹，请选择%s文件本身: %s", label, abs)
	}
	return abs, nil
}

// normalizeMonitorPath 校验监视程序：空串表示清空；非空必须是存在的 .exe 文件。
func normalizeMonitorPath(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", errors.New("监视程序为空")
	}
	abs, err := normalizeExistingFile(raw, "监视程序")
	if err != nil || abs == "" {
		return abs, err
	}
	if !strings.EqualFold(filepath.Ext(abs), ".exe") {
		return "", fmt.Errorf("监视程序必须是 .exe 文件: %s", abs)
	}
	return abs, nil
}

// normalizeLaunchPath 校验启动程序：空串表示清空；非空必须是存在的文件（exe / bat / cmd / lnk / ps1 等）。
func normalizeLaunchPath(raw string) (string, error) {
	return normalizeExistingFile(raw, "启动程序")
}

// normalizeScriptPath 校验启动前 / 退出后脚本：空串表示清空；非空必须是存在的 .bat / .cmd / .ps1 文件。
func normalizeScriptPath(raw, label string) (string, error) {
	abs, err := normalizeExistingFile(raw, label)
	if err != nil || abs == "" {
		return abs, err
	}
	switch strings.ToLower(filepath.Ext(abs)) {
	case ".bat", ".cmd", ".ps1":
		return abs, nil
	default:
		return "", fmt.Errorf("%s只支持 .bat / .cmd / .ps1 文件: %s", label, abs)
	}
}

// gameFileExists 判断记下的位置此刻是否仍是一个存在的文件。
// 目录也算"不合法"：启动的是进程，不是文件夹。
func gameFileExists(path string) bool {
	path = strings.TrimSpace(path)
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return !info.IsDir()
}

// normalizePathKey 是运行缓存的键：Windows 路径大小写不敏感，统一小写 + 干净化。
func normalizePathKey(path string) string {
	return strings.ToLower(filepath.Clean(strings.TrimSpace(path)))
}

// isRunning 判断这个 exe 现在是否在运行，并顺手维护运行缓存。
//
// 缓存命中也要复核（PID 可能被系统复用、游戏可能已经退出）：
// 复核失败就删缓存，再全量扫一遍系统进程。
func (s *GameService) isRunning(path string) (bool, uint32) {
	key := normalizePathKey(path)

	if pid, ok := s.cachedRunning(key); ok {
		if processAlive(pid, path) {
			return true, pid
		}
		s.forgetRunningKey(key)
	}

	pid, ok := findRunningProcess(path)
	if !ok {
		return false, 0
	}
	s.rememberRunning(path, pid)
	return true, pid
}

// rememberRunning 把「这个路径正在运行」载入缓存。
func (s *GameService) rememberRunning(path string, pid uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running == nil {
		s.running = make(map[string]uint32)
	}
	s.running[normalizePathKey(path)] = pid
}

// cachedRunning 读缓存里的 PID。
func (s *GameService) cachedRunning(key string) (uint32, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pid, ok := s.running[key]
	return pid, ok
}

// forgetRunning 按路径移除缓存（文件被删/游戏已退出时调用）。
func (s *GameService) forgetRunning(path string) {
	s.forgetRunningKey(normalizePathKey(path))
}

// forgetRunningKey 按缓存键移除（内部已经算好 key 时用，避免重复归一化）。
func (s *GameService) forgetRunningKey(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.running, key)
}
