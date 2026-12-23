// internal/service/screenshot/files.go
//
// 截图文件相关：根目录、作品文件夹映射、Windows 文件名清洗、路径越界校验。
//
// 目录口径（用户拍板）：
//   - 根目录固定 工作目录\screenshots（与 SilverRoomDB.db、covers/、cache/ 同级；
//     单测通过 ScreenshotService.Root 注入临时目录）；旧版在 %USERPROFILE%\Pictures\SilverRoom，
//     启动时由 migrateLegacyScreenshots 自动搬到新目录；
//   - 根目录下按游戏标题建作品子文件夹；
//   - 文件名 <标题>_YYYYMMDD_HHmmss.png，重名追加 _2、_3 ...；
//   - 标题被编辑后旧截图不能丢：首次建文件夹时把文件夹名写进 app_settings
//     （key = screenshots.dir.<source>|<workID>），之后 List / 保存优先用已存的文件夹名。
package screenshot

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"SilverRoom/internal/database"
)

const (
	// screenshotRootDirName 是应用工作目录下的截图根目录名（与 covers / cache 同级）。
	screenshotRootDirName = "screenshots"
	// legacyScreenshotRootDirName 是旧版放在 %USERPROFILE%\Pictures 下的目录名（只用于迁移）。
	legacyScreenshotRootDirName = "SilverRoom"
	// folderSettingPrefix 是 app_settings 里「作品 → 截图文件夹名」映射的键前缀。
	folderSettingPrefix = "screenshots.dir."
	// maxFolderNameRunes 是清洗后文件夹名 / 文件名标题部分的最大字符数。
	// Windows 单个路径组件上限 255，但完整路径还有 260（MAX_PATH）限制；
	// 60 个 rune 给时间戳后缀和根目录留足余量。
	maxFolderNameRunes = 60
)

// workKey 是作品在截图服务内部的归一化键（setting key / 运行跟踪共用）：<source>|<workID>。
func workKey(source, workID string) string {
	return source + "|" + workID
}

// folderSettingKey 是「这个作品的截图文件夹叫什么」在 app_settings 里的键。
func folderSettingKey(source, workID string) string {
	return folderSettingPrefix + workKey(source, workID)
}

// normalizeSource 来源标识：空值一律当 dlsite（与 game / library 服务的口径一致）。
func normalizeSource(source string) string {
	source = strings.ToLower(strings.TrimSpace(source))
	if source == "" {
		return database.SourceDLsite
	}
	return source
}

// normalizeWorkID 作品编号统一大写去空白。
func normalizeWorkID(workID string) string {
	return strings.ToUpper(strings.TrimSpace(workID))
}

// isReservedWindowsName 判断是否是 Windows 保留设备名（CON / PRN / AUX / NUL / COM1-9 / LPT1-9）。
// 这些名字即使带扩展名也不能用作文件名/文件夹名。
func isReservedWindowsName(name string) bool {
	base := name
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	base = strings.ToUpper(strings.TrimSpace(base))
	switch base {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	if len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) {
		return base[3] >= '1' && base[3] <= '9'
	}
	return false
}

// cleanWindowsNameComponent 把一段文本清洗成合法的 Windows 路径组件：
//   - Windows 非法字符 <>:"/\|?* 与控制字符（<0x20、0x7f）替换为单个下划线；
//   - 去掉首尾空白与尾部点/空格（Windows 不允许以点或空格结尾）；
//   - 超过 maxFolderNameRunes 个字符时按 rune 安全截断；
//   - 保留设备名前面加下划线；
//   - 清洗后没有有效字符（空、只剩空白/点/下划线）返回空串。
func cleanWindowsNameComponent(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var b strings.Builder
	lastUnderscore := false
	for _, r := range raw {
		illegal := r < 0x20 || r == 0x7f || strings.ContainsRune(`<>:"/\|?*`, r)
		if illegal {
			if !lastUnderscore {
				b.WriteByte('_')
				lastUnderscore = true
			}
			continue
		}
		b.WriteRune(r)
		lastUnderscore = r == '_'
	}
	s := strings.TrimRight(strings.TrimSpace(b.String()), ". ")
	if strings.Trim(s, "_") == "" {
		return ""
	}
	if runes := []rune(s); len(runes) > maxFolderNameRunes {
		s = string(runes[:maxFolderNameRunes])
	}
	s = strings.TrimRight(strings.TrimSpace(s), ". ")
	if strings.Trim(s, "_") == "" {
		return ""
	}
	if isReservedWindowsName(s) {
		runes := []rune(s)
		if len(runes) >= maxFolderNameRunes {
			runes = runes[:maxFolderNameRunes-1]
		}
		s = "_" + string(runes)
	}
	return s
}

// SanitizeFolderName 把游戏标题清洗成作品截图文件夹名；标题清洗后为空时用 workID 兜底。
func SanitizeFolderName(title, fallback string) string {
	if cleaned := cleanWindowsNameComponent(title); cleaned != "" {
		return cleaned
	}
	if cleaned := cleanWindowsNameComponent(fallback); cleaned != "" {
		return cleaned
	}
	return "screenshot"
}

// isValidStoredFolderName 校验 app_settings 里读出来的已存文件夹名是否还能直接用：
// 不能为空 / . / ..，不能含路径分隔符或 Windows 非法字符，不能以点或空格结尾。
// 不满足时按当前标题重新生成并覆盖映射，避免把坏值拼进路径。
func isValidStoredFolderName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.TrimSpace(name) == "" {
		return false
	}
	if len([]rune(name)) > 120 {
		return false
	}
	if strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
		return false
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`<>:"/\|?*`, r) {
			return false
		}
	}
	return true
}

// isScreenshotExt 判断文件名是否是截图文件（列表只展示这些）。
func isScreenshotExt(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".webp":
		return true
	default:
		return false
	}
}

// isPathWithin 判断 target 是否位于 root 目录之内（不含 root 本身）。
// Windows 下由 filepath.Rel 做大小写不敏感比较；跨盘符时 Rel 返回错误 → false。
func isPathWithin(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	if rel == "." || rel == ".." || filepath.IsAbs(rel) {
		return false
	}
	if strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return true
}

// screenshotRoot 返回截图根目录（绝对路径）：工作目录下的 screenshots/（与 db / covers / cache 同级）。
// ScreenshotService.Root 非空时用注入值（单测）。
func (s *ScreenshotService) screenshotRoot() (string, error) {
	if s != nil && strings.TrimSpace(s.Root) != "" {
		abs, err := filepath.Abs(strings.TrimSpace(s.Root))
		if err != nil {
			return "", fmt.Errorf("解析截图根目录失败: %w", err)
		}
		return filepath.Clean(abs), nil
	}
	wd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("无法确定应用工作目录: %w", err)
	}
	wd = strings.TrimSpace(wd)
	if wd == "" {
		return "", errors.New("无法确定应用工作目录")
	}
	return filepath.Join(wd, screenshotRootDirName), nil
}

// legacyScreenshotRoot 返回旧版截图根目录（%USERPROFILE%\Pictures\SilverRoom）。
func legacyScreenshotRoot() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	home = strings.TrimSpace(home)
	if home == "" {
		return ""
	}
	return filepath.Join(home, "Pictures", legacyScreenshotRootDirName)
}

// migrateLegacyScreenshots 把旧版截图从 %USERPROFILE%\Pictures\SilverRoom 搬进新根目录：
//   - 保留 <游戏名>/<文件> 的目录结构；
//   - 新目录已有同名文件就跳过（旧文件留在原地，不覆盖新的）；
//   - 搬完把旧目录下变空的子文件夹删掉，但保留 %USERPROFILE%\Pictures\SilverRoom 本身；
//   - 跨盘时 os.Rename 会失败，退回复制 + 删除，保证迁移不依赖新旧目录在同一分区。
//
// 返回实际搬动的文件数。旧目录不存在时直接算 0。
func migrateLegacyScreenshots(oldRoot, newRoot string) (int, error) {
	oldRoot = strings.TrimSpace(oldRoot)
	newRoot = strings.TrimSpace(newRoot)
	if oldRoot == "" || newRoot == "" {
		return 0, nil
	}
	oldRoot, err := filepath.Abs(oldRoot)
	if err != nil {
		return 0, err
	}
	newRoot, err = filepath.Abs(newRoot)
	if err != nil {
		return 0, err
	}
	oldRoot = filepath.Clean(oldRoot)
	newRoot = filepath.Clean(newRoot)
	if strings.EqualFold(oldRoot, newRoot) {
		return 0, nil
	}
	info, err := os.Stat(oldRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	if !info.IsDir() {
		return 0, nil
	}

	moved := 0
	var firstErr error
	var dirs []string
	walkErr := filepath.WalkDir(oldRoot, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			if firstErr == nil {
				firstErr = walkErr
			}
			return nil
		}
		if d.IsDir() {
			if path != oldRoot {
				dirs = append(dirs, path)
			}
			return nil
		}
		rel, rerr := filepath.Rel(oldRoot, path)
		if rerr != nil {
			return nil
		}
		target := filepath.Join(newRoot, rel)
		if _, serr := os.Stat(target); serr == nil {
			return nil // 目标已有同名文件：跳过，不覆盖
		}
		if merr := os.MkdirAll(filepath.Dir(target), 0o755); merr != nil {
			if firstErr == nil {
				firstErr = merr
			}
			return nil
		}
		if rerr := os.Rename(path, target); rerr != nil {
			if cerr := copyFileThenRemove(path, target); cerr != nil {
				if firstErr == nil {
					firstErr = cerr
				}
				return nil
			}
		}
		moved++
		return nil
	})
	if walkErr != nil && firstErr == nil {
		firstErr = walkErr
	}
	// 由深到浅删掉旧目录里变空的子目录（os.Remove 只在目录为空时成功）。
	sort.Slice(dirs, func(i, j int) bool {
		return len(dirs[i]) > len(dirs[j])
	})
	for _, dir := range dirs {
		_ = os.Remove(dir)
	}
	return moved, firstErr
}

// copyFileThenRemove 是跨盘迁移的兜底：复制内容到目标（保留权限位）后删掉源文件。
func copyFileThenRemove(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	_ = os.Chtimes(dst, info.ModTime(), info.ModTime())
	return os.Remove(src)
}

// contextOrBackground 防御 nil ctx（单测或内部调用可能不传）。
func contextOrBackground(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

// lookupWorkTitle 从 library_works.name 取作品标题；查不到 / 出错 / DB 未就绪时回退 workID。
func (s *ScreenshotService) lookupWorkTitle(ctx context.Context, source, workID string) string {
	title := ""
	if s != nil && s.DB != nil {
		cctx, cancel := context.WithTimeout(contextOrBackground(ctx), 3*time.Second)
		defer cancel()
		if row, err := s.DB.FindLibraryWork(cctx, source, workID); err == nil && row != nil {
			title = strings.TrimSpace(row.Name)
		}
	}
	if title == "" {
		title = workID
	}
	return title
}

// workFolderInfo 是解析后的作品截图目录信息。
type workFolderInfo struct {
	source     string
	workID     string
	title      string // 原始作品标题（查不到时为 workID）
	folderName string // 清洗后的文件夹名 = 文件名标题前缀
	folderPath string // 作品文件夹绝对路径
	root       string // 截图根目录绝对路径
	stored     bool   // folderName 是否来自 app_settings 已存映射
}

// resolveWorkFolder 解析作品的截图文件夹：
//   - 已存映射（app_settings）优先，标题后来被编辑也继续用旧文件夹，旧截图不丢；
//   - 没有映射时用当前标题清洗后的名字；
//   - create=true 时建目录（根目录 + 作品目录），并在首次建文件夹时把文件夹名写进 app_settings。
func (s *ScreenshotService) resolveWorkFolder(ctx context.Context, source, workID string, create bool) (workFolderInfo, error) {
	src := normalizeSource(source)
	id := normalizeWorkID(workID)
	if id == "" {
		return workFolderInfo{}, errors.New("作品编号为空")
	}
	root, err := s.screenshotRoot()
	if err != nil {
		return workFolderInfo{}, err
	}
	info := workFolderInfo{source: src, workID: id, root: root}
	info.title = s.lookupWorkTitle(ctx, src, id)

	stored := ""
	if s != nil && s.DB != nil {
		if v, err := s.DB.GetSetting(contextOrBackground(ctx), folderSettingKey(src, id)); err == nil {
			stored = strings.TrimSpace(v)
		}
	}
	if isValidStoredFolderName(stored) {
		info.folderName = stored
		info.stored = true
	} else {
		info.folderName = SanitizeFolderName(info.title, id)
	}
	info.folderPath = filepath.Join(root, info.folderName)

	if create {
		if err := os.MkdirAll(info.root, 0o755); err != nil {
			return info, fmt.Errorf("创建截图根目录失败: %w", err)
		}
		if err := os.MkdirAll(info.folderPath, 0o755); err != nil {
			return info, fmt.Errorf("创建作品截图文件夹失败: %w", err)
		}
		// 只有首次建文件夹（或旧映射损坏）才写映射；已存映射不再重复写。
		if !info.stored && s != nil && s.DB != nil {
			if err := s.DB.SetSetting(contextOrBackground(ctx), folderSettingKey(src, id), info.folderName); err != nil {
				// 映射写失败不影响这次截图落盘，只是下次标题变更后找不到旧目录。
				log.Printf("记录截图文件夹映射失败（%s/%s）: %v", src, id, err)
			} else {
				info.stored = true
			}
		}
	}
	return info, nil
}

// resolveAllowedPath 校验待访问文件在截图根目录之内，并返回清理后的绝对路径。
// 先按字面路径判一次，再用 EvalSymlinks 解析真实路径判一次，防止借符号链接/联接点逃出根目录。
func (s *ScreenshotService) resolveAllowedPath(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("文件路径为空")
	}
	root, err := s.screenshotRoot()
	if err != nil {
		return "", err
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("解析截图根目录失败: %w", err)
	}
	rootAbs = filepath.Clean(rootAbs)
	targetAbs, err := filepath.Abs(trimmed)
	if err != nil {
		return "", fmt.Errorf("解析文件路径失败: %w", err)
	}
	targetAbs = filepath.Clean(targetAbs)
	if !isPathWithin(rootAbs, targetAbs) {
		return "", errors.New("拒绝访问：文件不在截图目录内")
	}
	realRoot := rootAbs
	if resolved, rerr := filepath.EvalSymlinks(rootAbs); rerr == nil {
		realRoot = resolved
	}
	if realTarget, rerr := filepath.EvalSymlinks(targetAbs); rerr == nil {
		if !isPathWithin(realRoot, realTarget) {
			return "", errors.New("拒绝访问：文件不在截图目录内")
		}
	}
	return targetAbs, nil
}

// cleanupEmptyWorkFolder 删除后如果作品文件夹空了就顺手移除（仅限根目录的直接子文件夹；
// app_settings 里的文件夹映射保留，下次截图会在同名文件夹下重建）。
func (s *ScreenshotService) cleanupEmptyWorkFolder(filePath string) {
	root, err := s.screenshotRoot()
	if err != nil {
		return
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return
	}
	rootAbs = filepath.Clean(rootAbs)
	dir := filepath.Dir(filepath.Clean(filePath))
	rel, err := filepath.Rel(rootAbs, dir)
	if err != nil || rel == "." || rel == ".." || filepath.IsAbs(rel) || strings.ContainsRune(rel, filepath.Separator) {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) > 0 {
		return
	}
	_ = os.Remove(dir)
}

// dataURLJPEG 把 JPEG 字节包成前端可直接给 <img> 的 data URL。
func dataURLJPEG(data []byte) string {
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(data)
}

// imageDataURL 按扩展名给文件选择 MIME（默认 image/png）。
func imageDataURL(path string, data []byte) string {
	mime := "image/png"
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg":
		mime = "image/jpeg"
	case ".webp":
		mime = "image/webp"
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
}
