// internal/service/screenshot/service.go
//
// 截图服务（暴露给前端的 Wails 服务 ScreenshotService）。
//
// 用户拍板的口径：
//  1. 全局热键 F11 只在「本应用通过 GameService.Launch 启动的游戏正在运行」时注册，
//     游戏退出 / 会话结算 / 应用关闭后立刻注销；
//  2. 只截当前游戏窗口的客户区内容（PrintWindow 优先，失败/全黑回退屏幕 BitBlt），
//     不截整屏；
//  3. 保存到 工作目录\screenshots\<游戏标题>\<标题>_YYYYMMDD_HHmmss.png
//     （重名加 _2、_3；标题清洗与文件夹映射见 files.go）；
//  4. 作品页「截图」tab 通过 List / Read / Delete / OpenFolder 访问；
//     CaptureNow 给调试 / MCP 测试用；
//  5. 热键截图成功 / 失败向前端发 Wails 事件 screenshot-saved / screenshot-error；
//  6. 多个游戏同时运行时优先前台窗口 PID 命中的那个，否则取最近启动的（见 tracking.go）。
//
// GameService 通过 game.GameTracker 接口上报运行中的游戏（不 import 本包，避免包循环）。
package screenshot

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"SilverRoom/internal/database"
	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	// EventScreenshotSaved 是热键截图成功的事件名。
	EventScreenshotSaved = "screenshot-saved"
	// EventScreenshotError 是热键截图失败的事件名。
	EventScreenshotError = "screenshot-error"
)

// SavedEvent 是 screenshot-saved 事件的数据（字段名与前端约定一致）。
type SavedEvent struct {
	Path   string `json:"path"`
	Title  string `json:"title"`
	Source string `json:"source"`
	WorkID string `json:"workId"`
	Name   string `json:"name"`
}

// ErrorEvent 是 screenshot-error 事件的数据。
type ErrorEvent struct {
	Message string `json:"message"`
}

// ScreenshotItem 是截图列表里的一张图。
// Thumb 是宽约 360px 的 JPEG data URL；Width/Height 是原图像素尺寸（供前端灯箱按真实宽高比占位）。
type ScreenshotItem struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	ModTime string `json:"modTime"` // RFC3339
	Thumb   string `json:"thumb"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
}

// ScreenshotList 是 List 的返回：Source/WorkID 归一化后的作品标识，Folder 是作品截图文件夹
// 绝对路径，Root 是截图根目录绝对路径，Items 按修改时间新→旧。
type ScreenshotList struct {
	Source string           `json:"source"`
	WorkID string           `json:"workId"`
	Folder string           `json:"folder"`
	Root   string           `json:"root"`
	Items  []ScreenshotItem `json:"items"`
}

// ScreenshotResult 是 CaptureNow 的返回。
// 没有运行中的游戏时 Saved=false + Message 说明（不报 error）。
type ScreenshotResult struct {
	Saved   bool   `json:"saved"`
	Path    string `json:"path"`
	Title   string `json:"title"`
	Source  string `json:"source"`
	WorkID  string `json:"workId"`
	Message string `json:"message"`
}

// ScreenshotService 是暴露给前端的截图服务。
type ScreenshotService struct {
	DB *database.SQLiteService
	// Root 可选：截图根目录覆盖（单测注入临时目录）；为空时使用 工作目录\screenshots。
	Root string
	// DisableHotkey 可选：单测里置 true，不注册真实 F11 全局热键（避免干扰测试机其它程序）。
	DisableHotkey bool

	// tracked 是当前正在运行的游戏（key = <source>|<workID>）。
	mu       sync.Mutex
	tracked  map[string]*trackedGame
	trackSeq uint64

	// hotkeyOpMu 串行化热键注册/注销，避免并发 track/untrack 交错导致状态错乱。
	hotkeyOpMu sync.Mutex
	hotkey     f11Hotkey

	// thumbMu / thumbCache 是缩略图内存缓存（键 = 路径 + mtime + size）。
	thumbMu    sync.Mutex
	thumbCache map[string]thumbEntry
}

// ===== 对外方法（Wails 绑定）=====

// ServiceStartup 应用启动时把旧版 Pictures\SilverRoom 的截图自动搬到新目录（工作目录\screenshots）。
// 迁移失败只记日志、不阻断启动；旧文件留在原处，下次启动会再试。
func (s *ScreenshotService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	if s == nil || strings.TrimSpace(s.Root) != "" {
		return nil
	}
	newRoot, err := s.screenshotRoot()
	if err != nil {
		log.Printf("迁移旧截图目录失败（应用继续启动）: %v", err)
		return nil
	}
	oldRoot := legacyScreenshotRoot()
	if oldRoot == "" {
		return nil
	}
	moved, err := migrateLegacyScreenshots(oldRoot, newRoot)
	if err != nil {
		log.Printf("迁移旧截图目录失败（应用继续启动）: %v", err)
		return nil
	}
	if moved > 0 {
		log.Printf("已把 %d 张旧截图从 %s 迁移到 %s", moved, oldRoot, newRoot)
	}
	return nil
}

// List 列出某个作品的截图（修改时间新→旧）。
// 参数顺序与 SaveService 一致：workID 在前、source 在后。
func (s *ScreenshotService) List(ctx context.Context, workID, source string) (ScreenshotList, error) {
	if s == nil {
		return ScreenshotList{}, errors.New("截图服务未初始化")
	}
	ctx = contextOrBackground(ctx)
	if err := ctx.Err(); err != nil {
		return ScreenshotList{}, err
	}
	id := normalizeWorkID(workID)
	if id == "" {
		return ScreenshotList{}, errors.New("作品编号为空")
	}
	info, err := s.resolveWorkFolder(ctx, source, id, false)
	result := ScreenshotList{
		Source: info.source,
		WorkID: id,
		Folder: info.folderPath,
		Root:   info.root,
		Items:  make([]ScreenshotItem, 0),
	}
	if err != nil {
		return result, err
	}
	entries, err := os.ReadDir(info.folderPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return result, nil
		}
		return result, fmt.Errorf("读取截图文件夹失败: %w", err)
	}

	type rawItem struct {
		name    string
		path    string
		size    int64
		modTime time.Time
	}
	raws := make([]rawItem, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		name := entry.Name()
		if !isScreenshotExt(name) {
			continue
		}
		full := filepath.Join(info.folderPath, name)
		st, serr := os.Stat(full)
		if serr != nil || st.IsDir() {
			continue
		}
		raws = append(raws, rawItem{name: name, path: full, size: st.Size(), modTime: st.ModTime()})
	}
	sort.Slice(raws, func(i, j int) bool {
		if !raws[i].modTime.Equal(raws[j].modTime) {
			return raws[i].modTime.After(raws[j].modTime)
		}
		return raws[i].name > raws[j].name
	})
	for _, it := range raws {
		thumb, terr := s.thumbnailForPath(it.path, it.size, it.modTime.UnixNano())
		if terr != nil {
			log.Printf("生成截图缩略图失败（%s）: %v", it.path, terr)
		}
		width, height := imageDimensions(it.path)
		result.Items = append(result.Items, ScreenshotItem{
			Name:    it.name,
			Path:    it.path,
			Size:    it.size,
			ModTime: it.modTime.Format(time.RFC3339),
			Thumb:   thumb,
			Width:   width,
			Height:  height,
		})
	}
	return result, nil
}

// Read 读取整张截图，返回原图的 data URL（PNG 原图 base64），用于灯箱预览。
// path 必须位于截图根目录之内，否则拒绝（防止任意路径读取）。
func (s *ScreenshotService) Read(ctx context.Context, path string) (string, error) {
	if s == nil {
		return "", errors.New("截图服务未初始化")
	}
	ctx = contextOrBackground(ctx)
	if err := ctx.Err(); err != nil {
		return "", err
	}
	full, err := s.resolveAllowedPath(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(full)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("截图文件不存在: %s", full)
		}
		return "", fmt.Errorf("无法访问截图文件: %w", err)
	}
	if info.IsDir() {
		return "", errors.New("目标不是截图文件")
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return "", fmt.Errorf("读取截图失败: %w", err)
	}
	if len(data) == 0 {
		return "", errors.New("截图文件为空")
	}
	return imageDataURL(full, data), nil
}

// Delete 删除一张截图（path 必须位于截图根目录之内）；删完若作品文件夹变空会顺手移除。
func (s *ScreenshotService) Delete(ctx context.Context, path string) error {
	if s == nil {
		return errors.New("截图服务未初始化")
	}
	ctx = contextOrBackground(ctx)
	if err := ctx.Err(); err != nil {
		return err
	}
	full, err := s.resolveAllowedPath(path)
	if err != nil {
		return err
	}
	info, err := os.Stat(full)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("截图文件不存在: %s", full)
		}
		return fmt.Errorf("无法访问截图文件: %w", err)
	}
	if info.IsDir() {
		return errors.New("目标不是截图文件")
	}
	if err := os.Remove(full); err != nil {
		return fmt.Errorf("删除截图失败: %w", err)
	}
	s.evictThumbCache(full)
	s.cleanupEmptyWorkFolder(full)
	return nil
}

// OpenFolder 创建作品截图文件夹（若不存在）并用资源管理器打开。
// 参数顺序与 List 一致：workID 在前、source 在后。
func (s *ScreenshotService) OpenFolder(ctx context.Context, workID, source string) error {
	if s == nil {
		return errors.New("截图服务未初始化")
	}
	ctx = contextOrBackground(ctx)
	if err := ctx.Err(); err != nil {
		return err
	}
	id := normalizeWorkID(workID)
	if id == "" {
		return errors.New("作品编号为空")
	}
	info, err := s.resolveWorkFolder(ctx, source, id, true)
	if err != nil {
		return err
	}
	if err := openFolderInExplorer(info.folderPath); err != nil {
		return fmt.Errorf("打开截图文件夹失败: %w", err)
	}
	return nil
}

// CaptureNow 立即对当前跟踪到的运行中游戏截一张（给调试 / MCP 测试用）。
// 没有运行中游戏时返回 Saved=false + Message 说明，不报错；
// 捕获/保存失败时返回 Saved=false、Message 与 error。
func (s *ScreenshotService) CaptureNow(ctx context.Context) (ScreenshotResult, error) {
	if s == nil {
		return ScreenshotResult{}, errors.New("截图服务未初始化")
	}
	return s.captureRunningGame(contextOrBackground(ctx))
}

// ServiceShutdown 实现 Wails v3 的服务关闭钩子：注销热键并清空运行跟踪。
func (s *ScreenshotService) ServiceShutdown() error {
	if s == nil {
		return nil
	}
	s.hotkeyOpMu.Lock()
	s.hotkey.unregister()
	s.hotkeyOpMu.Unlock()

	s.mu.Lock()
	s.tracked = nil
	s.mu.Unlock()
	return nil
}

// ===== GameTracker 接口实现（由 GameService 调用）=====

// TrackRunningGame 上报一个正在运行的游戏会话（幂等：同一作品重复上报只刷新 PID / 最近观测时间）。
// 第一个游戏被跟踪时注册 F11 全局热键。
func (s *ScreenshotService) TrackRunningGame(source, workID, title string, pid uint32, exePath string) {
	if s == nil {
		return
	}
	src := normalizeSource(source)
	id := normalizeWorkID(workID)
	if id == "" {
		return
	}
	key := workKey(src, id)
	title = strings.TrimSpace(title)
	if title == "" {
		title = id
	}
	now := time.Now()

	s.mu.Lock()
	wasEmpty := len(s.tracked) == 0
	if s.tracked == nil {
		s.tracked = make(map[string]*trackedGame)
	}
	if cur, ok := s.tracked[key]; ok {
		if cur.pid != pid {
			// 新进程接手（Steam 重新拉起等）：PID 变了就不沿用旧的启动时间
			cur.startedAt = now
		}
		cur.title = title
		cur.pid = pid
		cur.exePath = strings.TrimSpace(exePath)
		cur.observedAt = now
	} else {
		s.trackSeq++
		s.tracked[key] = &trackedGame{
			key:        key,
			source:     src,
			workID:     id,
			title:      title,
			pid:        pid,
			exePath:    strings.TrimSpace(exePath),
			startedAt:  now,
			observedAt: now,
			seq:        s.trackSeq,
		}
	}
	s.mu.Unlock()

	if wasEmpty {
		s.ensureHotkey()
	}
}

// UntrackRunningGame 清除一个已结束（结算 / 丢弃）的游戏会话；跟踪表清空时立刻注销 F11。
func (s *ScreenshotService) UntrackRunningGame(source, workID string) {
	if s == nil {
		return
	}
	key := workKey(normalizeSource(source), normalizeWorkID(workID))
	s.mu.Lock()
	_, existed := s.tracked[key]
	delete(s.tracked, key)
	empty := len(s.tracked) == 0
	s.mu.Unlock()
	if existed && empty {
		s.stopHotkey()
	}
}

// ClearTrackedGames 清空全部运行跟踪（应用退出 / GameService 关闭时调用），并注销热键。
func (s *ScreenshotService) ClearTrackedGames() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.tracked = nil
	s.mu.Unlock()
	s.hotkeyOpMu.Lock()
	s.hotkey.unregister()
	s.hotkeyOpMu.Unlock()
}

// ===== 内部实现：热键与跟踪 =====

// hasTrackedGames 是否还有正在跟踪的游戏。
func (s *ScreenshotService) hasTrackedGames() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.tracked) > 0
}

// ensureHotkey 在有运行中游戏时注册 F11（已注册则幂等空操作）。
// 调用前不得持有 s.mu（内部会获取 s.mu 检查跟踪表）；锁顺序固定为 hotkeyOpMu → mu。
func (s *ScreenshotService) ensureHotkey() {
	if s.DisableHotkey {
		return
	}
	s.hotkeyOpMu.Lock()
	defer s.hotkeyOpMu.Unlock()
	if !s.hasTrackedGames() {
		return
	}
	if err := s.hotkey.register(s.handleHotkey); err != nil {
		log.Printf("注册 F11 截图热键失败: %v", err)
	}
}

// stopHotkey 在跟踪表为空时注销 F11；若期间又有游戏被跟踪则不注销。
func (s *ScreenshotService) stopHotkey() {
	if s.DisableHotkey {
		return
	}
	s.hotkeyOpMu.Lock()
	defer s.hotkeyOpMu.Unlock()
	if s.hasTrackedGames() {
		return
	}
	s.hotkey.unregister()
}

// snapshotTracked 拷贝当前跟踪表（调用方在锁外使用）。
func (s *ScreenshotService) snapshotTracked() []trackedGame {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]trackedGame, 0, len(s.tracked))
	for _, e := range s.tracked {
		out = append(out, *e)
	}
	return out
}

// handleHotkey 是 F11 热键的回调：截当前游戏并向前端发成功/失败事件。
func (s *ScreenshotService) handleHotkey() {
	result, err := s.captureRunningGame(context.Background())
	if err != nil {
		emitErrorEvent(err.Error())
		return
	}
	if result.Saved {
		emitSavedEvent(SavedEvent{
			Path:   result.Path,
			Title:  result.Title,
			Source: result.Source,
			WorkID: result.WorkID,
			Name:   filepath.Base(result.Path),
		})
		return
	}
	if strings.TrimSpace(result.Message) != "" {
		emitErrorEvent(result.Message)
	}
}

// emitSavedEvent 发 screenshot-saved 事件。application.Get() 在单测环境为 nil，必须判空。
func emitSavedEvent(payload SavedEvent) {
	app := application.Get()
	if app == nil || app.Event == nil {
		return
	}
	app.Event.Emit(EventScreenshotSaved, payload)
}

// emitErrorEvent 发 screenshot-error 事件（application.Get() 判空同上）。
func emitErrorEvent(message string) {
	app := application.Get()
	if app == nil || app.Event == nil {
		return
	}
	app.Event.Emit(EventScreenshotError, ErrorEvent{Message: message})
}

// ===== 内部实现：捕获与保存 =====

// captureRunningGame 选目标游戏 → 定位窗口 → 捕获客户区 → 落盘。
// 没有运行中游戏时返回 Saved=false + Message，error 为 nil。
func (s *ScreenshotService) captureRunningGame(ctx context.Context) (ScreenshotResult, error) {
	result := ScreenshotResult{}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	entries := s.snapshotTracked()
	target, ok := pickCaptureTarget(entries, foregroundProcessID())
	if !ok {
		result.Message = "当前没有通过 SilverRoom 启动且正在运行的游戏"
		return result, nil
	}
	result.Title = target.title
	result.Source = target.source
	result.WorkID = target.workID

	hwnd, err := findGameWindow(target)
	if err != nil {
		result.Message = err.Error()
		return result, err
	}
	img, err := captureWindowClient(hwnd)
	if err != nil {
		result.Message = err.Error()
		return result, err
	}
	savedPath, err := s.saveScreenshotAt(ctx, target.source, target.workID, img, time.Now())
	if err != nil {
		result.Message = err.Error()
		return result, err
	}
	result.Saved = true
	result.Path = savedPath
	result.Message = fmt.Sprintf("截图已保存：%s", savedPath)
	return result, nil
}

// saveScreenshotAt 把图片按口径落盘：
//   - 作品文件夹优先用 app_settings 里已存的文件夹名（首次建文件夹时写入），否则用当前标题清洗；
//   - 文件名 <文件夹名>_YYYYMMDD_HHmmss.png，同一秒重名追加 _2、_3 ...；
//   - 用 O_EXCL 原子创建，避免并发截图互相覆盖。
func (s *ScreenshotService) saveScreenshotAt(ctx context.Context, source, workID string, img image.Image, now time.Time) (string, error) {
	if img == nil {
		return "", errors.New("截图内容为空")
	}
	info, err := s.resolveWorkFolder(ctx, source, workID, true)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.DefaultCompression}
	if err := encoder.Encode(&buf, img); err != nil {
		return "", fmt.Errorf("编码 PNG 失败: %w", err)
	}
	stem := fmt.Sprintf("%s_%s", info.folderName, now.Format("20060102_150405"))
	for n := 1; n <= 999; n++ {
		name := stem + ".png"
		if n > 1 {
			name = fmt.Sprintf("%s_%d.png", stem, n)
		}
		full := filepath.Join(info.folderPath, name)
		f, ferr := os.OpenFile(full, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(ferr, fs.ErrExist) {
			continue
		}
		if ferr != nil {
			return "", fmt.Errorf("创建截图文件失败: %w", ferr)
		}
		if _, werr := f.Write(buf.Bytes()); werr != nil {
			_ = f.Close()
			_ = os.Remove(full)
			return "", fmt.Errorf("写入截图失败: %w", werr)
		}
		if cerr := f.Close(); cerr != nil {
			_ = os.Remove(full)
			return "", fmt.Errorf("关闭截图文件失败: %w", cerr)
		}
		return full, nil
	}
	return "", errors.New("生成截图文件名失败：同名文件过多")
}
