// internal/service/scan/scan_depth.go
//
// 子文件夹级数可控的扫描：depth >= 1 严格取第 depth 层（中间层有 exe 也不算）；depth <= 0 无限递归，
// 任意一层直接含 .exe 即记为一个游戏文件夹；请求层数超过目录实际最大深度时直接报错。
// 安全：用真实路径集合防符号链接/junction 成环，递归硬上限 maxScanDepthLimit(64)。

package scan

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"SilverRoom/internal/applog"
)

// maxScanDepthLimit 是递归扫描的硬深度上限，避免异常目录把盘读穿。
const maxScanDepthLimit = 64

// ScanExecutablesAtDepth 按指定层数扫描 .exe。
// depth=1 与 ScanExecutablesInSubfolders 完全等价；depth<=0 = 无限递归。
func (s *ScanService) ScanExecutablesAtDepth(ctx context.Context, root string, depth int) (GameScanResult, error) {
	root, _, err := readChildDirectories(ctx, root)
	if err != nil {
		return GameScanResult{}, err
	}
	result := GameScanResult{
		Root:    root,
		Folders: make([]GameFolder, 0, 32),
		Skipped: make([]SkippedFolder, 0),
	}

	if depth > 1 {
		maxDepth, err := directoryMaxDepth(ctx, root)
		if err != nil {
			return GameScanResult{}, err
		}
		if maxDepth < depth {
			return GameScanResult{}, fmt.Errorf(
				"扫描层级 %d 超过目录最大深度 %d（碰底）：请把级数调小或改用无限递归", depth, maxDepth,
			)
		}
	}

	if depth <= 0 {
		err = walkForExecutables(ctx, root, root, 1, make(map[string]struct{}), &result)
	} else {
		err = scanExactLevelExecutables(ctx, root, depth, &result)
	}
	if err != nil {
		return GameScanResult{}, err
	}
	sort.Slice(result.Folders, func(i, j int) bool {
		return result.Folders[i].FolderPath < result.Folders[j].FolderPath
	})
	applog.Info("scan", "按层扫描 exe 完成: root=%s depth=%d folders=%d skipped=%d", root, depth, len(result.Folders), len(result.Skipped))
	return result, nil
}

// ScanSubfoldersAtDepth 按指定层数取文件夹（名字 + 绝对路径）。
// depth=1 与 ScanSubfolders 等价；depth<=0 = 递归列出所有层级的文件夹。
func (s *ScanService) ScanSubfoldersAtDepth(ctx context.Context, root string, depth int) ([]Subfolder, error) {
	root, _, err := readChildDirectories(ctx, root)
	if err != nil {
		return nil, err
	}
	if depth > 1 {
		maxDepth, err := directoryMaxDepth(ctx, root)
		if err != nil {
			return nil, err
		}
		if maxDepth < depth {
			return nil, fmt.Errorf(
				"扫描层级 %d 超过目录最大深度 %d（碰底）：请把级数调小或改用无限递归", depth, maxDepth,
			)
		}
	}

	out := make([]Subfolder, 0, 32)
	if depth <= 0 {
		err = walkAllFolders(ctx, root, 1, make(map[string]struct{}), &out)
	} else {
		_, err = collectFoldersAtLevel(ctx, root, depth, make(map[string]struct{}), &out)
	}
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool {
		left, right := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if left != right {
			return left < right
		}
		return out[i].Path < out[j].Path
	})
	return out, nil
}

// scanExactLevelExecutables 只取第 depth 层里直接含 .exe 的文件夹；中间层有 exe 也不收。
func scanExactLevelExecutables(ctx context.Context, root string, depth int, result *GameScanResult) error {
	groups, err := collectFoldersAtLevel(ctx, root, depth, make(map[string]struct{}), nil)
	if err != nil {
		return err
	}
	for _, folder := range groups {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("扫描被取消: %w", err)
		}
		executables, err := executablesIn(ctx, folder.Path)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return fmt.Errorf("扫描被取消: %w", ctxErr)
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
	return nil
}

// walkForExecutables 无限递归：任何一层直接含 .exe 的文件夹都算一个游戏。
// 找到 exe 后不再往它的子目录找（子目录通常是资源/存档，不是另一款游戏）。
func walkForExecutables(ctx context.Context, root, dir string, level int, visited map[string]struct{}, result *GameScanResult) error {
	if level > maxScanDepthLimit {
		return nil
	}
	if err := enterDirectory(ctx, dir, visited); err != nil {
		if errors.Is(err, errVisited) {
			return nil
		}
		result.Skipped = append(result.Skipped, SkippedFolder{Path: dir, Reason: err.Error()})
		return nil
	}
	executables, err := executablesIn(ctx, dir)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return fmt.Errorf("扫描被取消: %w", ctxErr)
		}
		result.Skipped = append(result.Skipped, SkippedFolder{Path: dir, Reason: err.Error()})
		return nil
	}
	if len(executables) > 0 {
		result.Folders = append(result.Folders, GameFolder{
			FolderName:  filepath.Base(dir),
			FolderPath:  dir,
			Executables: executables,
		})
		return nil
	}
	return walkChildFolders(ctx, dir, level+1, visited, func(child string) error {
		return walkForExecutables(ctx, root, child, level+1, visited, result)
	})
}

// walkAllFolders 无限递归列出所有层级的文件夹（给「按文件夹名」识别用）。
func walkAllFolders(ctx context.Context, dir string, level int, visited map[string]struct{}, out *[]Subfolder) error {
	if level > maxScanDepthLimit {
		return nil
	}
	if err := enterDirectory(ctx, dir, visited); err != nil {
		if errors.Is(err, errVisited) {
			return nil
		}
		return nil // 读不动的目录跳过，不让一个坏目录毁掉整次扫描
	}
	return walkChildFolders(ctx, dir, level+1, visited, func(child string) error {
		*out = append(*out, Subfolder{Name: filepath.Base(child), Path: child})
		return walkAllFolders(ctx, child, level+1, visited, out)
	})
}

// collectFoldersAtLevel 走到第 depth 层并把那一层的文件夹收集起来。
// out 为 nil 时只用来「走到那一层」（例如按层扫描 exe 时先拿文件夹清单）。
func collectFoldersAtLevel(ctx context.Context, dir string, depth int, visited map[string]struct{}, out *[]Subfolder) ([]Subfolder, error) {
	folders := make([]Subfolder, 0, 32)
	var walk func(string, int) error
	walk = func(current string, level int) error {
		if level > maxScanDepthLimit {
			return nil
		}
		if err := enterDirectory(ctx, current, visited); err != nil {
			if errors.Is(err, errVisited) {
				return nil
			}
			return nil
		}
		children, err := childFolders(ctx, current)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return fmt.Errorf("扫描被取消: %w", ctxErr)
			}
			return nil
		}
		if level+1 == depth {
			folders = append(folders, children...)
			return nil
		}
		for _, child := range children {
			if err := walk(child.Path, level+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(dir, 0); err != nil {
		return nil, err
	}
	if out != nil {
		*out = append(*out, folders...)
	}
	return folders, nil
}

// directoryMaxDepth 算目录树最大深度（根下面一层 = 1）。遇读不动的目录跳过。
func directoryMaxDepth(ctx context.Context, root string) (int, error) {
	best := 0
	var walk func(string, int, map[string]struct{}) error
	walk = func(dir string, level int, visited map[string]struct{}) error {
		if level > maxScanDepthLimit {
			return nil
		}
		if err := enterDirectory(ctx, dir, visited); err != nil {
			return nil
		}
		children, err := childFolders(ctx, dir)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return fmt.Errorf("扫描被取消: %w", ctxErr)
			}
			return nil
		}
		if len(children) == 0 {
			if level > best {
				best = level
			}
			return nil
		}
		for _, child := range children {
			if err := walk(child.Path, level+1, visited); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(root, 0, make(map[string]struct{})); err != nil {
		return 0, err
	}
	return best, nil
}

var errVisited = errors.New("已访问过的目录（符号链接成环）")

// enterDirectory 检查上下文取消并把真实路径记进 visited（防 junction 成环）。
func enterDirectory(ctx context.Context, dir string, visited map[string]struct{}) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("扫描被取消: %w", err)
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		real = filepath.Clean(dir)
	}
	key := strings.ToLower(real)
	if _, ok := visited[key]; ok {
		return errVisited
	}
	visited[key] = struct{}{}
	return nil
}

func childFolders(ctx context.Context, dir string) ([]Subfolder, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]Subfolder, 0, len(entries))
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("扫描被取消: %w", err)
		}
		if isDirectory(dir, entry) {
			out = append(out, Subfolder{Name: entry.Name(), Path: filepath.Join(dir, entry.Name())})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func walkChildFolders(ctx context.Context, dir string, _ int, visited map[string]struct{}, fn func(string) error) error {
	children, err := childFolders(ctx, dir)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return fmt.Errorf("扫描被取消: %w", ctxErr)
		}
		return nil
	}
	for _, child := range children {
		if err := fn(child.Path); err != nil {
			return err
		}
	}
	return nil
}
