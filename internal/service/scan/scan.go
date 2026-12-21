// internal/service/scan/scan.go
//
// 本地磁盘扫描：把「一个装着游戏文件夹的根目录」读成游戏列表的两种粒度。
//
// 两个方法的分工（对应两种用途，**别混用**）：
//   - ScanExecutablesInSubfolders：通用。往一级子文件夹里看一眼 .exe，
//     用 exe 文件名当游戏名候选 —— 文件夹怎么命名都行，靠 exe 认游戏。
//   - ScanSubfolderNames：特定。**只读根目录本身**，把一级子文件夹名当游戏名 ——
//     给「已经按规则命名好」的库用，不打开任何子文件夹，省掉 N 次 I/O。用户原话：
//     「第二个服务函数是用来已经规范命名文件夹内的游戏(节约资源 特定)」。
//
// 共同约束（用户明确要求）：
//   - 只扫一层：根目录下的 .exe 不算（那是散装文件，不构成「一个游戏文件夹」）；
//   - 不递归：游戏目录里常有几十层资源/存档，递归会把盘读穿。
//
// 暂未在 main.go 注册为 Wails 服务（用户要求「暂时不为前端提供 api 调用」），
// 但方法一律按可绑定的形状写（导出方法 + ctx 首参 + json tag 的返回结构体）：
// 将来要暴露给前端时，只要在 main.go 里加一行
// application.NewService(&scan.ScanService{}) 并重新生成绑定即可。
package scan

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ScanService 本地目录扫描服务。
//
// 无状态：根目录由每次调用的参数传入（游戏库可能挂多个根），所以结构体里
// 刻意不放 Root 字段 —— 有字段就会有人改它，然后并发调用互相踩。
type ScanService struct{}

// GameExecutable 是一级子文件夹里的一个 .exe。
type GameExecutable struct {
	FileName string `json:"fileName"` // 含扩展名，原样大小写，如 game.EXE
	Name     string `json:"name"`     // 去掉扩展名后的文件名 —— 游戏名候选
	Path     string `json:"path"`     // 绝对路径（将来要拿它启动游戏，不能依赖进程工作目录）
	Size     int64  `json:"size"`     // 字节；取不到信息时为 0（不影响「这是个 exe」的判定）
}

// GameFolder 是一个一级子文件夹及其内部的 .exe。
type GameFolder struct {
	FolderName  string           `json:"folderName"`
	FolderPath  string           `json:"folderPath"`  // 绝对路径
	Executables []GameExecutable `json:"executables"` // 按文件名排序（os.ReadDir 的既定顺序），不按大小
}

// Subfolder 是一级子文件夹的轻量引用（名字 + 绝对路径）。
//
// 用途：游戏库「按文件夹名」添加时，名字喂给搜索、路径留着**入库时到里面挑 exe**
// （用户要求：通过文件夹名匹配到的作品，入库时读取该文件夹内的 exe 记录启动位置）。
type Subfolder struct {
	Name string `json:"name"`
	Path string `json:"path"` // 绝对路径
}

// SkippedFolder 记录被跳过的子文件夹：读不动（权限/坏盘/被占用），不是扫描失败。
type SkippedFolder struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// GameScanResult 是 ScanExecutablesInSubfolders 的结果。
type GameScanResult struct {
	Root    string          `json:"root"`    // 规范化后的绝对根目录
	Folders []GameFolder    `json:"folders"` // 每个都至少有一个 .exe
	Skipped []SkippedFolder `json:"skipped"` // 读不动的子文件夹（可能为空）
}

// ===== 对外方法 =====

// ScanExecutablesInSubfolders 扫描根目录的**一级子文件夹**，返回每个文件夹里的 .exe。
//
// 语义边界（都是用户明确要求的）：
//   - 不含根目录本身的 .exe；
//   - 不递归进子文件夹的下一层；
//   - 没有 .exe 的子文件夹不进结果（工具/资料/存档目录不是游戏），
//     但它们在 ScanSubfolderNames 里会出现 —— 那个方法是纯名单，不做判断。
//
// 容错：某个子文件夹读不动（无权限、坏盘、被独占）只记进 Skipped 并继续，
// 不让一个坏文件夹毁掉整次扫描。
func (s *ScanService) ScanExecutablesInSubfolders(ctx context.Context, root string) (GameScanResult, error) {
	root, folders, err := readChildDirectories(ctx, root)
	if err != nil {
		return GameScanResult{}, err
	}

	result := GameScanResult{
		Root:    root,
		Folders: make([]GameFolder, 0, len(folders)),
		Skipped: make([]SkippedFolder, 0),
	}

	for _, folder := range folders {
		if err := ctx.Err(); err != nil {
			return result, fmt.Errorf("扫描被取消: %w", err)
		}

		executables, err := executablesIn(ctx, folder.Path)
		if err != nil {
			// 取消要中止整次扫描；其余（权限/IO）只跳过这一个文件夹。
			if ctxErr := ctx.Err(); ctxErr != nil {
				return result, fmt.Errorf("扫描被取消: %w", ctxErr)
			}
			result.Skipped = append(result.Skipped, SkippedFolder{Path: folder.Path, Reason: err.Error()})
			continue
		}
		if len(executables) == 0 {
			continue
		}

		result.Folders = append(result.Folders, GameFolder{
			FolderName:  folder.Name,
			FolderPath:  folder.Path,
			Executables: executables,
		})
	}

	return result, nil
}

// ScanSubfolders 只读根目录一层，返回一级子文件夹的「名字 + 绝对路径」。
//
// 与 ScanSubfolderNames 的区别只是多带路径：游戏库「按文件夹名」添加时，
// 入库要拿这个路径到文件夹里挑 exe（见 PickGameExecutable）。
func (s *ScanService) ScanSubfolders(ctx context.Context, root string) ([]Subfolder, error) {
	_, folders, err := readChildDirectories(ctx, root)
	if err != nil {
		return nil, err
	}
	return folders, nil
}

// ScanSubfolderNames 只读根目录一层，返回一级子文件夹名（按名称排序）。
//
// 给「文件夹已经规范命名」的游戏库用：**不打开任何子文件夹**，一次 ReadDir 结束，
// 名称本身就是游戏名。比 ScanExecutablesInSubfolders 省掉 N 次目录读取，
// 代价是对命名没有兜底 —— 名字不规范就直接是脏数据。
//
// 与上一个方法的另一个差别：没有 .exe 的文件夹这里也照样返回（纯名单不做判断），
// 要不要过滤交给调用方。
func (s *ScanService) ScanSubfolderNames(ctx context.Context, root string) ([]string, error) {
	folders, err := s.ScanSubfolders(ctx, root)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(folders))
	for _, folder := range folders {
		names = append(names, folder.Name)
	}
	return names, nil
}

// 挑主程序时的规则常量（用户 2026-11-16 定的初版 + 2026-12-21 #88 的递归补充）。
const (
	unityCrashHandler64 = "UnityCrashHandler64.exe"
	preferredGameExe    = "Game.exe"
	// maxExecutableSearchDepth 递归找主程序的最大深度（游戏根目录 = 0）。
	// 用户 2026-12-21 选了「最多 4 层」：Steam 游戏的 exe 常在
	// <游戏目录>\Binaries\Win64\xxx-Win64-Shipping.exe（深度 2~4），
	// 更深的基本是资源/日志，再往下读只是白扫盘。
	maxExecutableSearchDepth = 4
)

// excludedExeDirNames 递归找主程序时整棵跳过的目录（小写，大小写不敏感）。
//
// 这些目录里全是安装器/运行库/反作弊/卸载工具，绝不会有游戏主程序；
// 跳过它们既避免误选，也避免把大游戏里的运行库扫一遍。
var excludedExeDirNames = map[string]struct{}{
	"_commonredist":        {},
	"commonredist":         {},
	"redist":               {},
	"redistributable":      {},
	"redistributables":     {},
	"support":              {},
	"_support":             {},
	"installers":           {},
	"installer":            {},
	"__installer":          {},
	"easyanticheat":        {},
	"easyanticheat_eossdk": {},
	"battleye":             {},
	"directx":              {},
	"vcredist":             {},
	"dotnet":               {},
	"jre":                  {},
}

// excludedExeNamePrefixes 按文件名前缀排除的非游戏程序（小写）。
var excludedExeNamePrefixes = []string{
	"unitycrashhandler",
	"unins",
	"uninstall",
	"vcredist",
	"ue4prereqsetup",
	"ueprereqsetup",
	"crashreportclient",
	"crashpad_handler",
	"crashhandler",
	"steamerrorreporter",
	"easyanticheat",
	"eac_",
	"7z",
	"sfx",
}

// excludedExeNameExact 按完整文件名排除的非游戏程序（小写）。
var excludedExeNameExact = map[string]struct{}{
	"setup.exe":         {},
	"dxsetup.exe":       {},
	"dxwebsetup.exe":    {},
	"installscript.exe": {},
	"dotnetfx.exe":      {},
}

// exeCandidate 是递归找主程序时的内部候选（带深度与所在目录名）。
type exeCandidate struct {
	GameExecutable
	Depth      int    // 0 = 游戏根目录，每下一层 +1
	ParentName string // 所在目录名（Game.exe 有多个时用来打分）
}

// PickGameExecutable 从一个游戏文件夹里挑出最可能是「游戏主程序」的 .exe。
//
// 规则（2026-11-16 初版 + 2026-12-21 用户 #88 追加的递归口径）：
//  1. **默认递归**：游戏目录（Steam common 文件夹常只有子目录、根层没有 exe）
//     往下找最多 maxExecutableSearchDepth(4) 层；
//  2. 跳过运行库/安装器/反作弊目录和崩溃处理器、卸载器、安装器等非游戏 exe；
//  3. 有 Game.exe 就优先选它（最常见的主程序命名；多个时按下方匹配规则挑）；
//  4. 否则在剩下的 exe 里，选「文件名与文件夹名匹配字符最多」的那个
//     （按去掉扩展名后的名字算最长公共子序列，大小写不敏感）；
//     并列时：层级浅优先 → 文件大的优先（更像主程序）→ 路径字典序保证确定性；
//  5. 找不到任何可用 exe 时返回空串 + nil：这不是错误 —— 入库照常进行，
//     位置留空，由调用方提醒用户手动选择（用户 2026-12-21 确认）。
func PickGameExecutable(ctx context.Context, folderPath, folderName string) (string, error) {
	folderPath = strings.TrimSpace(folderPath)
	if folderPath == "" {
		return "", errors.New("游戏文件夹为空")
	}
	abs, err := filepath.Abs(folderPath)
	if err != nil {
		return "", fmt.Errorf("解析游戏文件夹 %q 失败: %w", folderPath, err)
	}
	folderPath = filepath.Clean(abs)
	if strings.TrimSpace(folderName) == "" {
		folderName = filepath.Base(folderPath)
	}

	candidates, err := collectExeCandidates(ctx, folderPath)
	if err != nil {
		return "", fmt.Errorf("读取游戏文件夹 %s 失败: %w", folderPath, err)
	}
	if len(candidates) == 0 {
		return "", nil
	}

	// Game.exe 优先（可能出现在多个子目录里，此时仍按匹配规则/深度挑）。
	gameExes := make([]exeCandidate, 0, 1)
	for _, exe := range candidates {
		if strings.EqualFold(exe.FileName, preferredGameExe) {
			gameExes = append(gameExes, exe)
		}
	}
	if len(gameExes) > 0 {
		return pickBestExeCandidate(gameExes, folderName).Path, nil
	}
	return pickBestExeCandidate(candidates, folderName).Path, nil
}

// collectExeCandidates 递归收集 root 下（深度 ≤ maxExecutableSearchDepth）的可用 exe。
//
// root 读不动返回错误（调用方的文件夹本身不可用）；子目录读不动只跳过，
// 不让一个受保护的子目录毁掉整次挑选。
func collectExeCandidates(ctx context.Context, root string) ([]exeCandidate, error) {
	candidates := make([]exeCandidate, 0, 8)
	var walk func(dir string, depth int) error
	walk = func(dir string, depth int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			if depth == 0 {
				return err
			}
			return nil
		}
		parentName := filepath.Base(dir)
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			name := entry.Name()
			if isDirectory(dir, entry) {
				if depth >= maxExecutableSearchDepth {
					continue
				}
				if shouldSkipExeSearchDir(name) {
					continue
				}
				if err := walk(filepath.Join(dir, name), depth+1); err != nil {
					return err
				}
				continue
			}
			if !hasExeSuffix(name) || isExcludedExeName(name) {
				continue
			}
			size := int64(0)
			if info, infoErr := entry.Info(); infoErr == nil {
				size = info.Size()
			}
			candidates = append(candidates, exeCandidate{
				GameExecutable: GameExecutable{
					FileName: name,
					Name:     strings.TrimSuffix(name, filepath.Ext(name)),
					Path:     filepath.Join(dir, name),
					Size:     size,
				},
				Depth:      depth,
				ParentName: parentName,
			})
		}
		return nil
	}
	if err := walk(root, 0); err != nil {
		return nil, err
	}
	return candidates, nil
}

// shouldSkipExeSearchDir 判断递归时是否整棵跳过这个子目录。
func shouldSkipExeSearchDir(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" || strings.HasPrefix(lower, ".") {
		return true
	}
	_, skip := excludedExeDirNames[lower]
	return skip
}

// isExcludedExeName 判断一个 exe 是不是明显的非游戏程序（安装器/卸载器/崩溃处理器等）。
func isExcludedExeName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if _, exact := excludedExeNameExact[lower]; exact {
		return true
	}
	for _, prefix := range excludedExeNamePrefixes {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

// pickBestExeCandidate 按「与游戏名匹配字符最多 → 层级浅 → 文件大 → 路径字典序」挑一个。
func pickBestExeCandidate(candidates []exeCandidate, folderName string) exeCandidate {
	target := strings.ToLower(strings.TrimSpace(folderName))
	best := candidates[0]
	bestScore := -1
	for index, exe := range candidates {
		score := longestCommonSubsequence(strings.ToLower(exe.Name), target)
		if index == 0 {
			bestScore = score
			continue
		}
		if score > bestScore {
			best, bestScore = exe, score
			continue
		}
		if score < bestScore {
			continue
		}
		if exe.Depth != best.Depth {
			if exe.Depth < best.Depth {
				best = exe
			}
			continue
		}
		if exe.Size != best.Size {
			if exe.Size > best.Size {
				best = exe
			}
			continue
		}
		if exe.Path < best.Path {
			best = exe
		}
	}
	return best
}

// longestCommonSubsequence 是两个字符串的最长公共子序列长度（按 rune 算，
// 文件夹名里常有中文/空格，按字节比会切坏字符）。
// 只用于挑主程序，字符串都很短，O(n*m) 的 DP 足够。
func longestCommonSubsequence(a, b string) int {
	left, right := []rune(a), []rune(b)
	if len(left) == 0 || len(right) == 0 {
		return 0
	}
	dp := make([][]int, len(left)+1)
	for i := range dp {
		dp[i] = make([]int, len(right)+1)
	}
	for i := 1; i <= len(left); i++ {
		for j := 1; j <= len(right); j++ {
			if left[i-1] == right[j-1] {
				dp[i][j] = dp[i-1][j-1] + 1
				continue
			}
			if dp[i-1][j] > dp[i][j-1] {
				dp[i][j] = dp[i-1][j]
			} else {
				dp[i][j] = dp[i][j-1]
			}
		}
	}
	return dp[len(left)][len(right)]
}

// ===== 内部实现 =====

// readChildDirectories 校验根目录并列出它的一级子文件夹（绝对路径 + 名称）。
//
// 两个对外方法共用这一份校验，保证「什么算合法根目录」只有一处定义。
func readChildDirectories(ctx context.Context, root string) (string, []Subfolder, error) {
	root, err := normalizeScanRoot(root)
	if err != nil {
		return "", nil, err
	}

	entries, err := os.ReadDir(root)
	if err != nil {
		return root, nil, fmt.Errorf("读取目录 %s 失败: %w", root, err)
	}

	folders := make([]Subfolder, 0, len(entries))
	for _, entry := range entries {
		// 目录很大时别让人等一个已经撤销的操作：每个条目查一次取消。
		if ctxErr := ctx.Err(); ctxErr != nil {
			return root, nil, fmt.Errorf("扫描被取消: %w", ctxErr)
		}
		if isDirectory(root, entry) {
			folders = append(folders, Subfolder{
				Name: entry.Name(),
				Path: filepath.Join(root, entry.Name()),
			})
		}
	}
	return root, folders, nil
}

// normalizeScanRoot 把用户给的目录变成可靠的绝对路径，并在解析前就拒掉坏输入。
//
// 为什么要 Abs：扫描结果里的 Path 将来要用来启动游戏，而应用的工作目录是
// 可执行文件所在目录（开发态是仓库根），相对路径换一个上下文就失效。
func normalizeScanRoot(root string) (string, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return "", errors.New("扫描目录为空")
	}

	abs, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("解析扫描目录 %q 失败: %w", root, err)
	}
	abs = filepath.Clean(abs)

	info, err := os.Stat(abs)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("扫描目录不存在: %s", abs)
		}
		return "", fmt.Errorf("无法访问扫描目录 %s: %w", abs, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("扫描目标不是文件夹: %s", abs)
	}
	return abs, nil
}

// executablesIn **只读一层**，返回 folderPath 里所有 .exe 文件（按文件名排序）。
func executablesIn(ctx context.Context, folderPath string) ([]GameExecutable, error) {
	entries, err := os.ReadDir(folderPath)
	if err != nil {
		return nil, err
	}

	executables := make([]GameExecutable, 0, 4)
	for _, entry := range entries {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		if !hasExeSuffix(entry.Name()) {
			continue
		}
		// 名字以 .exe 结尾的目录（少见，但 Windows 上真能建）不是可执行文件。
		if isDirectory(folderPath, entry) {
			continue
		}

		fileName := entry.Name()
		size := int64(0)
		if info, infoErr := entry.Info(); infoErr == nil {
			size = info.Size()
		}
		executables = append(executables, GameExecutable{
			FileName: fileName,
			Name:     strings.TrimSuffix(fileName, filepath.Ext(fileName)),
			Path:     filepath.Join(folderPath, fileName),
			Size:     size,
		})
	}
	return executables, nil
}

// hasExeSuffix 判定 .exe 扩展名，大小写不敏感（.EXE / .Exe 都算）。
//
// 用 filepath.Ext 而不是 strings.HasSuffix：后者会把 "game.exe.txt" 判成 exe。
func hasExeSuffix(name string) bool {
	return strings.EqualFold(filepath.Ext(name), ".exe")
}

// isDirectory 判断一个目录项是不是文件夹。
//
// 不直接用 entry.IsDir()：Windows 下目录联接（junction）/符号链接的 IsDir() 是 false，
// 而游戏常被 junction 到别的盘（C:\Games\某游戏 → D:\某游戏）。这类条目再 Stat 一次
// （跟随链接）确认；扫描深度只有一层，不会顺着链接转圈。
func isDirectory(parent string, entry fs.DirEntry) bool {
	if entry.IsDir() {
		return true
	}
	if entry.Type()&fs.ModeSymlink == 0 {
		return false
	}
	info, err := os.Stat(filepath.Join(parent, entry.Name()))
	return err == nil && info.IsDir()
}
