// internal/service/save/save_service.go
//
// 存档路径服务（暴露给前端的 Wails 服务 SaveService）：
//   - ListSavePaths     列出某作品的候选存档路径（带 Exists 实时判断）
//   - RescanSavePaths   重新跑探测链并落库（入库自动探测与「重新搜索」共用）
//   - RescanSavePathsFromFolder 用户指定游戏安装文件夹后重新搜索（会记住该目录）
//   - AddSavePath       手动添加一个存档文件夹
//   - RemoveSavePath    删除一条候选（默认项被删时自动补位）
//   - SetDefaultSavePath 设置默认项
//   - OpenSaveFolder    打开默认存档文件夹；没有可用存档时返回 Missing=true
//                       由前端弹「存档管理」让用户重新搜索或手动选择
//
// 探测规则在 detect.go；表结构/增删改在 internal/database/save_repo.go。
package save

import (
	"SilverRoom/internal/database"
	"SilverRoom/internal/model"
	"SilverRoom/internal/service/scan"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// SaveService 是暴露给前端的存档路径服务。
type SaveService struct {
	DB *database.SQLiteService
	// Env 可选：单元测试注入临时根目录；为 nil 时使用 DefaultDetectEnv()。
	Env *DetectEnv
}

// SaveScanResult 是「重新搜索」的结果。
type SaveScanResult struct {
	WorkID         string           `json:"workId"`
	Paths          []model.SavePath `json:"paths"`
	Found          bool             `json:"found"`
	NeedGameFolder bool             `json:"needGameFolder"`
	Message        string           `json:"message"`
}

// SaveOpenResult 是「打开存档」的结果。
//
// Missing=true 表示当前没有任何可用的存档路径（前端据此弹出存档管理）。
type SaveOpenResult struct {
	WorkID  string `json:"workId"`
	Path    string `json:"path"`
	Opened  bool   `json:"opened"`
	Missing bool   `json:"missing"`
	Message string `json:"message"`
}

func (s *SaveService) env() DetectEnv {
	if s != nil && s.Env != nil {
		return *s.Env
	}
	return DefaultDetectEnv()
}

// ListSavePaths 列出某个作品的全部候选存档路径（默认项在前，Exists 现场判断）。
func (s *SaveService) ListSavePaths(ctx context.Context, workID, source string) ([]model.SavePath, error) {
	if s == nil || s.DB == nil {
		return []model.SavePath{}, nil
	}
	rows, err := s.DB.ListSavePaths(ctx, source, workID)
	if err != nil {
		return nil, err
	}
	return withExists(rows), nil
}

// RescanSavePaths 重新跑一遍探测链并更新库里的候选：
//   - 保留用户手动添加的路径（KindManual）；
//   - 其余自动探测项整批替换为这次的结果；
//   - 原默认项如果还在新列表里就继续保持默认，否则取优先级最高的第一条；
//   - 一条都没找到时返回 Found=false（前端负责提醒用户手动选择）。
func (s *SaveService) RescanSavePaths(ctx context.Context, workID, source string) (SaveScanResult, error) {
	result := SaveScanResult{WorkID: workID}
	if s == nil || s.DB == nil {
		return result, fmt.Errorf("数据库未就绪")
	}

	source = strings.ToLower(strings.TrimSpace(source))
	if source == "" {
		source = database.SourceDLsite
	}
	workID = strings.ToUpper(strings.TrimSpace(workID))
	if workID == "" {
		return result, fmt.Errorf("作品编号为空")
	}

	row, err := s.DB.FindLibraryWork(ctx, source, workID)
	if err != nil {
		return result, err
	}
	if row == nil {
		return result, fmt.Errorf("作品不在游戏库中，无法探测存档")
	}

	detectCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	candidates := Detect(detectCtx, DetectInput{
		Source:     source,
		WorkID:     workID,
		Name:       row.Name,
		Maker:      row.Maker,
		RawJSON:    row.RawJSON,
		GamePath:   row.GamePath,
		GameFolder: row.GameFolder,
	}, s.env())

	existing, err := s.DB.ListSavePaths(ctx, source, workID)
	if err != nil {
		return result, err
	}
	manualPaths := make(map[string]struct{}, len(existing))
	defaultPath := ""
	for _, item := range existing {
		key := strings.ToLower(filepath.Clean(item.Path))
		if item.Kind == KindManual {
			manualPaths[key] = struct{}{}
		}
		if item.IsDefault {
			defaultPath = item.Path
		}
		// 自动探测项整批替换，避免游戏改名/卸载后残留一堆失效路径。
		if item.Kind != KindManual {
			if derr := s.DB.DeleteSavePathByID(ctx, item.ID); derr != nil {
				return result, derr
			}
		}
	}

	detectedPaths := make([]string, 0, len(candidates))
	for _, cand := range candidates {
		key := strings.ToLower(filepath.Clean(cand.Path))
		if _, isManual := manualPaths[key]; isManual {
			// 手动项同名同路径：保留用户的 manual 标记与标签，不重复插入。
			detectedPaths = append(detectedPaths, cand.Path)
			continue
		}
		if uerr := s.DB.UpsertSavePath(ctx, source, workID, cand.Path, cand.Kind, cand.Label); uerr != nil {
			return result, uerr
		}
		detectedPaths = append(detectedPaths, cand.Path)
	}

	rows, err := s.DB.ListSavePaths(ctx, source, workID)
	if err != nil {
		return result, err
	}

	// 默认项：原默认路径还在就保留；否则优先选探测到的第一条，再退到手动的第一条。
	newDefault := ""
	if defaultPath != "" && containsPath(rows, defaultPath) {
		newDefault = defaultPath
	} else if len(detectedPaths) > 0 {
		newDefault = detectedPaths[0]
	} else if len(rows) > 0 {
		newDefault = rows[0].Path
	}
	if newDefault != "" {
		if derr := s.DB.SetDefaultSavePath(ctx, source, workID, newDefault); derr != nil {
			return result, derr
		}
		if refreshed, lerr := s.DB.ListSavePaths(ctx, source, workID); lerr == nil {
			rows = refreshed
		}
	}

	result.Paths = withExists(rows)
	result.Found = len(result.Paths) > 0
	if !result.Found {
		if !hasKnownGameFolder(row, source, workID) {
			// 库里既没有 game_path 也没有 game_folder：探测链根本没法去游戏目录里找 SaveData，
			// 让前端引导用户选一次游戏安装文件夹（2026-12-21 修复 Tsuki ni Yorisou 搜索不到存档）。
			result.NeedGameFolder = true
			result.Message = "还没有记录游戏安装目录，无法检查游戏目录内的 SaveData 等本地存档；请选择游戏安装文件夹"
		} else {
			result.Message = "没有自动找到存档位置，请手动选择存档文件夹或稍后重新搜索"
		}
	}
	return result, nil
}

// RescanSavePathsFromFolder 用户指定/确认游戏安装文件夹后重新搜索（2026-12-21）：
//  1. 把文件夹写入 library_works.game_folder，之后再点「重新搜索」也能直接定位游戏目录；
//  2. game_path 为空或已失效时，顺手用递归找主程序规则挑一个 exe 写进 game_path；
//  3. 用这个游戏目录重新跑完整探测链（本地 SaveData + AppData/Documents 等）。
//
// 前端在 RescanSavePaths 返回 needGameFolder=true 时弹「选择游戏安装文件夹」，或用户主动点
// 「选择游戏文件夹」时调用。
func (s *SaveService) RescanSavePathsFromFolder(ctx context.Context, workID, source, rawFolder string) (SaveScanResult, error) {
	result := SaveScanResult{WorkID: workID}
	if s == nil || s.DB == nil {
		return result, fmt.Errorf("数据库未就绪")
	}
	source = strings.ToLower(strings.TrimSpace(source))
	if source == "" {
		source = database.SourceDLsite
	}
	workID = strings.ToUpper(strings.TrimSpace(workID))
	if workID == "" {
		return result, fmt.Errorf("作品编号为空")
	}
	folder := strings.TrimSpace(rawFolder)
	if folder == "" {
		return result, fmt.Errorf("游戏安装文件夹为空")
	}
	abs, err := filepath.Abs(folder)
	if err != nil {
		return result, fmt.Errorf("解析游戏安装目录失败: %w", err)
	}
	folder = filepath.Clean(abs)
	if info, err := os.Stat(folder); err != nil || !info.IsDir() {
		return result, fmt.Errorf("游戏安装目录不存在: %s", folder)
	}
	row, err := s.DB.FindLibraryWork(ctx, source, workID)
	if err != nil {
		return result, err
	}
	if row == nil {
		return result, fmt.Errorf("作品不在游戏库中，无法探测存档")
	}
	if err := s.DB.SetGameFolder(ctx, source, workID, folder); err != nil {
		return result, err
	}

	// 没有可用游戏程序时顺手挑一个主程序（不阻断搜索：挑不到也能只记录 game_folder）。
	needPickExe := strings.TrimSpace(row.GamePath) == ""
	if !needPickExe {
		if info, serr := os.Stat(row.GamePath); serr != nil || info.IsDir() {
			needPickExe = true
		}
	}
	if needPickExe {
		if picked, perr := scan.PickGameExecutable(ctx, folder, filepath.Base(folder)); perr == nil && picked != "" {
			_ = s.DB.SetGamePath(ctx, source, workID, picked)
		}
	}
	return s.RescanSavePaths(ctx, workID, source)
}

// hasKnownGameFolder 判断库里是否已经有可用于本地存档扫描的游戏目录信息：
// game_folder 存在，或 game_path 所在目录存在，或 Steam 源能从 appmanifest 找到安装目录。
func hasKnownGameFolder(row *model.LibraryWork, source, workID string) bool {
	if row == nil {
		return false
	}
	if folder := strings.TrimSpace(row.GameFolder); folder != "" {
		if info, err := os.Stat(folder); err == nil && info.IsDir() {
			return true
		}
	}
	if path := strings.TrimSpace(row.GamePath); path != "" {
		if info, err := os.Stat(filepath.Dir(path)); err == nil && info.IsDir() {
			return true
		}
	}
	if source == database.SourceSteam {
		if _, ok := scan.ResolveSteamAppFolder(workID); ok {
			return true
		}
	}
	return false
}

// AddSavePath 手动添加一个存档文件夹（校验目录存在），返回最新列表。
func (s *SaveService) AddSavePath(ctx context.Context, workID, source, rawPath string) ([]model.SavePath, error) {
	if s == nil || s.DB == nil {
		return []model.SavePath{}, fmt.Errorf("数据库未就绪")
	}
	path := strings.TrimSpace(rawPath)
	if path == "" {
		return nil, fmt.Errorf("存档文件夹为空")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("解析存档文件夹失败: %w", err)
	}
	path = filepath.Clean(abs)
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("存档文件夹不存在: %s", path)
	}
	if err := s.DB.UpsertSavePath(ctx, source, workID, path, KindManual, "手动选择的存档文件夹"); err != nil {
		return nil, err
	}
	rows, err := s.DB.ListSavePaths(ctx, source, workID)
	if err != nil {
		return nil, err
	}
	if len(rows) == 1 || !hasDefaultPath(rows) {
		if err := s.DB.SetDefaultSavePath(ctx, source, workID, path); err != nil {
			return nil, err
		}
		if rows, err = s.DB.ListSavePaths(ctx, source, workID); err != nil {
			return nil, err
		}
	}
	return withExists(rows), nil
}

// RemoveSavePath 删除一条候选；删掉默认项时自动把第一条剩余候选取为默认。
func (s *SaveService) RemoveSavePath(ctx context.Context, workID, source string, id int64) ([]model.SavePath, error) {
	if s == nil || s.DB == nil {
		return []model.SavePath{}, fmt.Errorf("数据库未就绪")
	}
	before, err := s.DB.ListSavePaths(ctx, source, workID)
	if err != nil {
		return nil, err
	}
	var removedDefault bool
	found := false
	for _, item := range before {
		if item.ID == id {
			found = true
			removedDefault = item.IsDefault
			break
		}
	}
	if !found {
		return withExists(before), nil
	}
	if err := s.DB.DeleteSavePathByID(ctx, id); err != nil {
		return nil, err
	}
	rows, err := s.DB.ListSavePaths(ctx, source, workID)
	if err != nil {
		return nil, err
	}
	if removedDefault && len(rows) > 0 {
		if err := s.DB.SetDefaultSavePath(ctx, source, workID, rows[0].Path); err != nil {
			return nil, err
		}
		if rows, err = s.DB.ListSavePaths(ctx, source, workID); err != nil {
			return nil, err
		}
	}
	return withExists(rows), nil
}

// SetDefaultSavePath 设置默认存档路径，返回最新列表。
func (s *SaveService) SetDefaultSavePath(ctx context.Context, workID, source, path string) ([]model.SavePath, error) {
	if s == nil || s.DB == nil {
		return []model.SavePath{}, fmt.Errorf("数据库未就绪")
	}
	if err := s.DB.SetDefaultSavePath(ctx, source, workID, path); err != nil {
		return nil, err
	}
	rows, err := s.DB.ListSavePaths(ctx, source, workID)
	if err != nil {
		return nil, err
	}
	return withExists(rows), nil
}

// OpenSaveFolder 打开默认（或第一条存在）的存档文件夹。
// 没有任何候选 / 候选目录都已不存在时返回 Missing=true（不当作错误），
// 前端据此弹出「存档管理」让用户重新搜索或手动选择。
func (s *SaveService) OpenSaveFolder(ctx context.Context, workID, source string) (SaveOpenResult, error) {
	result := SaveOpenResult{WorkID: workID}
	if s == nil || s.DB == nil {
		return result, fmt.Errorf("数据库未就绪")
	}
	rows, err := s.ListSavePaths(ctx, workID, source)
	if err != nil {
		return result, err
	}
	chosen := ""
	for _, item := range rows {
		if item.Exists {
			chosen = item.Path
			if item.IsDefault {
				break
			}
		}
	}
	if chosen == "" {
		result.Missing = true
		if len(rows) == 0 {
			result.Message = "还没有找到存档位置，请重新搜索或手动选择存档文件夹"
		} else {
			result.Message = "记录的存档文件夹已不存在，请重新搜索或手动选择"
		}
		return result, nil
	}
	if err := openFolderInExplorer(chosen); err != nil {
		return result, fmt.Errorf("打开存档文件夹失败: %w", err)
	}
	result.Path = chosen
	result.Opened = true
	return result, nil
}

// OpenSavePath 打开一个指定的存档文件夹（存档管理弹窗里点某条候选的「打开」）。
// 文件夹不存在时返回 Missing=true（不当作错误）。
func (s *SaveService) OpenSavePath(rawPath string) (SaveOpenResult, error) {
	result := SaveOpenResult{}
	path := strings.TrimSpace(rawPath)
	if path == "" {
		result.Missing = true
		result.Message = "存档文件夹为空"
		return result, nil
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = filepath.Clean(abs)
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		result.Missing = true
		result.Path = path
		result.Message = "存档文件夹不存在: " + path
		return result, nil
	}
	if err := openFolderInExplorer(path); err != nil {
		return result, fmt.Errorf("打开存档文件夹失败: %w", err)
	}
	result.Path = path
	result.Opened = true
	return result, nil
}

// AutoDetectForWork 入库后自动探测并落库（LibraryService.Store 调用）。
// 返回是否找到至少一条可用候选；探测失败不算入库失败，由调用方决定是否提醒。
func AutoDetectForWork(ctx context.Context, db *database.SQLiteService, source, workID string) (bool, error) {
	if db == nil {
		return false, nil
	}
	svc := &SaveService{DB: db}
	result, err := svc.RescanSavePaths(ctx, workID, source)
	if err != nil {
		return false, err
	}
	return result.Found, nil
}

func withExists(rows []model.SavePath) []model.SavePath {
	out := make([]model.SavePath, 0, len(rows))
	for _, row := range rows {
		info, err := os.Stat(row.Path)
		row.Exists = err == nil && info.IsDir()
		out = append(out, row)
	}
	return out
}

func containsPath(rows []model.SavePath, path string) bool {
	target := strings.ToLower(filepath.Clean(strings.TrimSpace(path)))
	for _, row := range rows {
		if strings.ToLower(filepath.Clean(row.Path)) == target {
			return true
		}
	}
	return false
}

func hasDefaultPath(rows []model.SavePath) bool {
	for _, row := range rows {
		if row.IsDefault {
			return true
		}
	}
	return false
}
