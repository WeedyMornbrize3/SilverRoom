// internal/service/scan/steam.go
//
// Steam 游戏目录扫描：找出 Steam 安装目录（Windows 走注册表，见 steam_windows.go），
// 顺着 libraryfolders.vdf 找回所有附加库，再复用 ScanSubfolders 读各库 common 下的游戏文件夹并跨库去重。

package scan

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// ErrSteamNotFound 本机没有可用的 Steam 安装目录（没装 Steam，或注册表项被清掉）。
// 单独给哨兵错误，便于区分「没装 Steam」与「装了但库里没有游戏」（后者返回空名单 + nil）。
var ErrSteamNotFound = errors.New("未找到 Steam 安装目录")

// ScanSteamGameFolders 返回本机所有 Steam 库 steamapps\\common 下的一级子文件夹（名字 + 绝对路径）。
//
// 流程：找 Steam 安装目录 → 读 libraryfolders.vdf 拿到全部库根 → 对每个 common 复用 ScanSubfolders。
// 结果按名称排序、跨库去重（Windows 路径大小写不敏感，同一游戏只留第一个）；
// 某个库不在线/不存在/读不动只跳过它；找不到 Steam 才报 ErrSteamNotFound。
func (s *ScanService) ScanSteamGameFolders(ctx context.Context) ([]Subfolder, error) {
	roots := steamInstallRoots()
	if len(roots) == 0 {
		return nil, ErrSteamNotFound
	}
	return s.scanSteamRoots(ctx, roots)
}

// scanSteamRoots 从若干 Steam 安装目录出发，汇总各库 common 的一级子文件夹。
// 单独抽出便于测试直接喂临时目录当 Steam 根（注册表在单元测试里没法伪造）。
func (s *ScanService) scanSteamRoots(ctx context.Context, steamRoots []string) ([]Subfolder, error) {
	folders := make([]Subfolder, 0, 64)
	seen := make(map[string]struct{}, 64) // key = ToLower(名称)，Windows 下同名不同大小写算重复

	for _, steamRoot := range steamRoots {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("扫描被取消: %w", err)
		}

		for _, commonDir := range steamCommonDirs(steamRoot) {
			if err := ctx.Err(); err != nil {
				return nil, fmt.Errorf("扫描被取消: %w", err)
			}

			// 先判存在：库盘没插时常见，ScanSubfolders 对不存在的目录会报错，
			// 但这里"库不在"是正常状态，不是扫描失败。
			info, statErr := os.Stat(commonDir)
			if statErr != nil || !info.IsDir() {
				continue
			}

			level, err := s.ScanSubfolders(ctx, commonDir)
			if err != nil {
				// 取消要中止整次扫描；其余（权限/坏盘）跳过这个库。
				if ctxErr := ctx.Err(); ctxErr != nil {
					return nil, fmt.Errorf("扫描被取消: %w", ctxErr)
				}
				continue
			}

			for _, folder := range level {
				key := strings.ToLower(folder.Name)
				if _, ok := seen[key]; ok {
					continue
				}
				seen[key] = struct{}{}
				folders = append(folders, folder)
			}
		}
	}

	// 按名称排序，大小写不敏感（跟资源管理器一致：nmrih 落在 N 段，
	// 而不是被字节序甩到 Z 后面）；完全同名时才比原始大小写，保证顺序确定。
	sort.Slice(folders, func(i, j int) bool {
		left, right := strings.ToLower(folders[i].Name), strings.ToLower(folders[j].Name)
		if left != right {
			return left < right
		}
		return folders[i].Name < folders[j].Name
	})
	return folders, nil
}

// steamLibraryRoots 返回一个 Steam 安装目录下的所有库根（主库自己 + vdf 里登记的附加库）。
//
// 库根 = 盘上的 `<库>\steamapps` 的上一级；appmanifest 与 common 都在它下面。
// 同一个目录只返回一次（大小写不敏感）：vdf 里也会列出主库自己。
func steamLibraryRoots(steamRoot string) []string {
	steamRoot = filepath.Clean(steamRoot)

	roots := make([]string, 0, 4)
	seen := make(map[string]struct{}, 4)
	add := func(root string) {
		if strings.TrimSpace(root) == "" {
			return
		}
		root = filepath.Clean(root)
		key := strings.ToLower(root)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		roots = append(roots, root)
	}

	// 主库
	add(steamRoot)

	// 附加库：现役位置在 steamapps\\，老客户端放在 config\\，两处都看（缺一个很正常）。
	vdfPaths := []string{
		filepath.Join(steamRoot, "steamapps", "libraryfolders.vdf"),
		filepath.Join(steamRoot, "config", "libraryfolders.vdf"),
	}
	for _, vdfPath := range vdfPaths {
		for _, libraryRoot := range parseSteamLibraryFolders(vdfPath) {
			add(libraryRoot)
		}
	}

	return roots
}

// steamCommonDirs 返回一个 Steam 安装目录下所有「库的 common 目录」。
//
// 主库固定是 <Steam>\steamapps\common；附加库来自 libraryfolders.vdf 里每条 "path"
// （每条 path 是**库根**，common 仍在它自己的 steamapps 下）。
// 同一个目录只返回一次：vdf 里也会列出主库自己。
func steamCommonDirs(steamRoot string) []string {
	roots := steamLibraryRoots(steamRoot)
	dirs := make([]string, 0, len(roots))
	for _, root := range roots {
		dirs = append(dirs, filepath.Join(root, "steamapps", "common"))
	}
	return dirs
}

// parseSteamLibraryFolders 读一个 libraryfolders.vdf，返回其中的库根路径。
// 文件不存在 / 读不动都返回 nil：只有主库的机器本来就没有这个文件。
func parseSteamLibraryFolders(vdfPath string) []string {
	data, err := os.ReadFile(vdfPath)
	if err != nil {
		return nil
	}
	return parseSteamLibraryFoldersText(string(data))
}

var (
	// 现役格式：块内一行 "path"		"D:\\SteamLibrary"
	steamLibraryPathPattern = regexp.MustCompile(`(?m)^\s*"path"\s+"((?:[^"\\]|\\.)*)"`)
	// 老格式：直接是 "1"		"D:\\\\SteamLibrary"（键是数字）。
	// 只在一条 "path" 都没找到时启用，避免误吃现役文件里 apps 段的 "228980" "123456"。
	steamLibraryLegacyPattern = regexp.MustCompile(`(?m)^\s*"\d+"\s+"((?:[^"\\]|\\.)*)"`)
)

// parseSteamLibraryFoldersText 解析 .vdf 文本（纯函数，方便用真实样本做测试）。
//
// VDF 是 Valve 的 KeyValues 格式，没必要为它引第三方依赖：库路径只可能出现在
// "path" 行（或老格式数字键行），用两条行级正则就够，比写完整解析器可靠。
func parseSteamLibraryFoldersText(text string) []string {
	matches := steamLibraryPathPattern.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		matches = steamLibraryLegacyPattern.FindAllStringSubmatch(text, -1)
	}

	// VDF 里反斜杠转义成 \\、引号转义成 \"，反过来还原一次。
	unescape := strings.NewReplacer(`\\`, `\`, `\"`, `"`).Replace

	roots := make([]string, 0, len(matches))
	for _, match := range matches {
		root := strings.TrimSpace(unescape(match[1]))
		if root == "" {
			continue
		}
		roots = append(roots, root)
	}
	return roots
}
