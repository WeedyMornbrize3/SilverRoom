// internal/service/save/detect.go
//
// 存档位置自动探测（2026-12-21 用户 TODO #79 #80 #81 #83 #84 #85 #86 #87 #89 #90）。
//
// 规则来自用户逐条写的 TODO，按「越确定越靠前」排出优先级：
//
//	#80 本地优先：游戏目录下 `<游戏名>_Data` 内找 .sav / saveData 文件或 save 文件夹；
//	#81 找到名为 save/saves/savedata 的文件夹（或明确的存档文件）就直接用它；
//	#79 Unity：游戏文件夹有 unity 特征 / *_Data\app.info（第一行公司、第二行游戏名）
//	        → 去 AppData\LocalLow\<公司>\<游戏名> 找；
//	#84 Godot：AppData\Roaming\Godot\app_userdata\<游戏名>\saves（及其上级）；
//	#90/#89/#85 通用候选：Documents\<游戏名>、Documents\My Games\<游戏名>、
//	        Documents\公司名\游戏名、AppData 三个根下的 <游戏名> / <公司名>\<游戏名>、
//	        以及 save/saves 子目录；
//	#83 AppData 目录名搜索：先按开发商名匹配目录，再按游戏名（英文/别名）匹配；
//	#86 少数游戏把 .db / .sqlite 当存档：在候选目录里发现这类文件也算命中；
//	#87 自研引擎找不到 → 返回空，由前端提醒用户手动选择（不硬猜）。
//
// 这里只做纯探测（可单测：路径全部由 DetectEnv 注入）；落库/默认项在 save_service.go。
package save

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"SilverRoom/internal/service/scan"
)

// 候选类型（存进 work_save_paths.kind）。
const (
	KindLocal     = "local"     // 游戏安装目录内（_Data / save 子目录）
	KindUnity     = "unity"     // Unity LocalLow（app.info 解析出的公司/产品名）
	KindGodot     = "godot"     // Godot app_userdata
	KindDocuments = "documents" // Documents\<游戏名> 或 Documents\<公司名>\<游戏名>
	KindMyGames   = "mygames"   // Documents\My Games\<游戏名>
	KindAppData   = "appdata"   // AppData 各根目录（含目录名搜索结果）
	KindManual    = "manual"    // 用户手动添加
)

// 单个作品最多保留的候选数（防止匹配到一堆近似目录时列表失控）。
const maxSaveCandidates = 24

// DetectInput 是一次存档探测需要的作品信息。
type DetectInput struct {
	Source     string // 来源（steam 时用 appid 找安装目录）
	WorkID     string
	Name       string // 元数据里的作品名
	Maker      string // 元数据里的开发商/社团（可能是 "A / B"）
	RawJSON    string // library_works.raw_json（提取原名/英文名/开发商）
	GamePath   string // 游戏 exe 路径（用所在目录当游戏安装目录）
	GameFolder string // 已知的游戏安装目录（可选，优先于 GamePath）
}

// DetectEnv 是探测用到的本机目录（测试里注入临时目录；生产用 DefaultDetectEnv）。
type DetectEnv struct {
	AppData      string   // %APPDATA% = AppData\Roaming
	LocalAppData string   // %LOCALAPPDATA% = AppData\Local
	LocalLow     string   // AppData\LocalLow
	Documents    []string // Documents 候选（本地 Documents / OneDrive\Documents 等）
}

// DefaultDetectEnv 从当前系统环境推导各根目录。
func DefaultDetectEnv() DetectEnv {
	home, _ := os.UserHomeDir()
	home = strings.TrimSpace(home)
	env := DetectEnv{}
	if home != "" {
		env.AppData = filepath.Join(home, "AppData", "Roaming")
		env.LocalAppData = filepath.Join(home, "AppData", "Local")
		env.LocalLow = filepath.Join(home, "AppData", "LocalLow")
		docs := []string{filepath.Join(home, "Documents")}
		if od := strings.TrimSpace(os.Getenv("OneDrive")); od != "" {
			docs = append(docs, filepath.Join(od, "Documents"))
		} else {
			docs = append(docs, filepath.Join(home, "OneDrive", "Documents"))
		}
		env.Documents = docs
	}
	if v := strings.TrimSpace(os.Getenv("APPDATA")); v != "" {
		env.AppData = v
	}
	if v := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); v != "" {
		env.LocalAppData = v
	}
	if home != "" && env.LocalLow == "" {
		env.LocalLow = filepath.Join(home, "AppData", "LocalLow")
	}
	return env
}

// Candidate 是探测到的一个存档位置候选。
type Candidate struct {
	Path     string // 绝对路径
	Kind     string // 见 Kind* 常量
	Label    string // 中文说明（界面显示）
	Priority int    // 越小越优先
}

// Detect 执行完整的存档位置探测，返回去重并按优先级排序的候选列表。
func Detect(ctx context.Context, input DetectInput, env DetectEnv) []Candidate {
	names, companies := collectNamesAndCompanies(input)

	gameFolder, _ := resolveInstallFolder(input, names)
	if gameFolder != "" {
		if base := filepath.Base(gameFolder); base != "" && !looksLikeGenericFolder(base) {
			names = appendUnique(names, base)
		}
	}

	var candidates []Candidate
	add := func(c Candidate) {
		if strings.TrimSpace(c.Path) != "" {
			candidates = append(candidates, c)
		}
	}

	// ===== 1. 游戏安装目录内 =====
	appCompany, appProduct, isUnity := inspectGameFolder(ctx, gameFolder, add)
	if appCompany != "" {
		companies = appendUnique(companies, appCompany)
	}
	if appProduct != "" {
		names = appendUnique(names, appProduct)
	}

	// ===== 2. Unity：LocalLow\<公司>\<产品> =====
	if isUnity || appCompany != "" || appProduct != "" {
		localLow := env.LocalLow
		if localLow != "" {
			combo := func(company, product *string) {
				c, p := strings.TrimSpace(*company), strings.TrimSpace(*product)
				if c == "" || p == "" {
					return
				}
				dir := filepath.Join(localLow, sanitizeSegment(c), sanitizeSegment(p))
				if cand, ok := candidateForDir(dir, KindUnity, "Unity 用户数据（LocalLow）", 8); ok {
					add(cand)
				}
			}
			if appCompany != "" && appProduct != "" {
				company, product := appCompany, appProduct
				combo(&company, &product)
			}
			for _, company := range companies {
				for _, name := range names {
					c, n := company, name
					combo(&c, &n)
				}
			}
		}
	}

	// ===== 3. Godot app_userdata =====
	if env.AppData != "" {
		for _, name := range names {
			dir := filepath.Join(env.AppData, "Godot", "app_userdata", sanitizeSegment(name))
			if cand, ok := candidateForDir(dir, KindGodot, "Godot 用户数据（app_userdata）", 14); ok {
				add(cand)
			}
		}
	}

	// ===== 4. 通用候选路径（#90 #89 #85）=====
	for _, docRoot := range env.Documents {
		docRoot = strings.TrimSpace(docRoot)
		if docRoot == "" {
			continue
		}
		for _, name := range names {
			// Documents\<游戏名>
			addIfDir(add, filepath.Join(docRoot, sanitizeSegment(name)), KindDocuments, "文档（Documents）", 20)
			// Documents\My Games\<游戏名>
			addIfDir(add, filepath.Join(docRoot, "My Games", sanitizeSegment(name)), KindMyGames, "文档（My Games）", 18)
			// Documents\公司名\游戏名
			for _, company := range companies {
				addIfDir(add,
					filepath.Join(docRoot, sanitizeSegment(company), sanitizeSegment(name)),
					KindDocuments, "文档（公司名 / 游戏名）", 24)
			}
		}
	}

	appDataRoots := []struct {
		dir   string
		label string
	}{
		{env.AppData, "Roaming"},
		{env.LocalAppData, "Local"},
		{env.LocalLow, "LocalLow"},
	}
	for _, root := range appDataRoots {
		if strings.TrimSpace(root.dir) == "" {
			continue
		}
		for _, name := range names {
			addIfDir(add, filepath.Join(root.dir, sanitizeSegment(name)),
				KindAppData, fmt.Sprintf("AppData\\%s", root.label), 21)
			for _, company := range companies {
				addIfDir(add,
					filepath.Join(root.dir, sanitizeSegment(company), sanitizeSegment(name)),
					KindAppData, fmt.Sprintf("AppData\\%s（公司名 / 游戏名）", root.label), 25)
			}
		}
	}

	// ===== 5. AppData 目录名搜索（#83：先开发商名，再游戏名）=====
	for _, root := range appDataRoots {
		if strings.TrimSpace(root.dir) == "" {
			continue
		}
		children := childDirNames(root.dir)
		if len(children) == 0 {
			continue
		}
		// 先开发商名：<AppData>\<公司名>\<游戏名>
		for _, company := range companies {
			for _, companyDir := range children {
				if !namesMatch(companyDir, company) {
					continue
				}
				fullCompany := filepath.Join(root.dir, companyDir)
				for _, name := range names {
					for _, gameDir := range childDirNames(fullCompany) {
						if !namesMatch(gameDir, name) {
							continue
						}
						if cand, ok := candidateForDir(filepath.Join(fullCompany, gameDir),
							KindAppData, fmt.Sprintf("AppData\\%s（开发商匹配）", root.label), 30); ok {
							add(cand)
						}
					}
				}
			}
		}
		// 再按游戏名直接匹配一级目录：<AppData>\<游戏名>
		for _, name := range names {
			for _, entry := range children {
				if !namesMatch(entry, name) {
					continue
				}
				if cand, ok := candidateForDir(filepath.Join(root.dir, entry),
					KindAppData, fmt.Sprintf("AppData\\%s（游戏名匹配）", root.label), 32); ok {
					add(cand)
				}
			}
		}
	}

	return dedupeAndSort(candidates)
}

// collectNamesAndCompanies 从公共字段 + raw_json（Steam/VNDB 原始数据）里收集游戏名/别名/开发商。
func collectNamesAndCompanies(input DetectInput) (names, companies []string) {
	addName := func(value string) {
		if v := strings.TrimSpace(value); v != "" {
			names = appendUnique(names, v)
		}
	}
	addCompany := func(value string) {
		value = strings.TrimSpace(value)
		if value == "" || looksLikeGenericCompany(value) {
			return
		}
		companies = appendUnique(companies, value)
	}

	addName(input.Name)
	for _, part := range splitMakerList(input.Maker) {
		addCompany(part)
	}

	var raw map[string]any
	if strings.TrimSpace(input.RawJSON) == "" || json.Unmarshal([]byte(input.RawJSON), &raw) != nil {
		return names, companies
	}

	if steam, ok := raw["steam"].(map[string]any); ok {
		addName(asString(steam["name"]))
		for _, dev := range asStringSlice(steam["developers"]) {
			addCompany(dev)
		}
		for _, pub := range asStringSlice(steam["publishers"]) {
			addCompany(pub)
		}
	}
	if vn, ok := raw["vndb"].(map[string]any); ok {
		addName(asString(vn["title"]))
		addName(asString(vn["alttitle"]))
		if titles, ok := vn["titles"].([]any); ok {
			for _, item := range titles {
				m, ok := item.(map[string]any)
				if !ok {
					continue
				}
				addName(asString(m["title"]))
				addName(asString(m["latin"]))
			}
		}
		if devs, ok := vn["developers"].([]any); ok {
			for _, item := range devs {
				m, ok := item.(map[string]any)
				if !ok {
					continue
				}
				addCompany(asString(m["name"]))
				addCompany(asString(m["original"]))
			}
		}
	}
	return names, companies
}

// resolveInstallFolder 找出游戏安装目录：优先显式 GameFolder/GamePath；Steam 源再按
// appid 的 appmanifest 找，最后用游戏名匹配 Steam common 目录。
func resolveInstallFolder(input DetectInput, names []string) (string, bool) {
	// Steam 源：appmanifest 给的 installdir 才是游戏根目录（game_path 可能是
	// 递归找到的 Binaries\Win64\xxx.exe，直接用它的目录会错过根目录的 *_Data 等线索）。
	if strings.EqualFold(strings.TrimSpace(input.Source), "steam") {
		if folder, ok := scan.ResolveSteamAppFolder(input.WorkID); ok {
			return filepath.Clean(folder), true
		}
	}
	if folder := strings.TrimSpace(input.GameFolder); folder != "" {
		if info, err := os.Stat(folder); err == nil && info.IsDir() {
			return filepath.Clean(folder), false
		}
	}
	if path := strings.TrimSpace(input.GamePath); path != "" {
		folder := climbToGameRoot(filepath.Dir(filepath.Clean(path)))
		if info, err := os.Stat(folder); err == nil && info.IsDir() {
			return folder, false
		}
		return filepath.Dir(filepath.Clean(path)), false
	}
	if strings.EqualFold(strings.TrimSpace(input.Source), "steam") {
		for _, name := range names {
			if folder, ok := scan.FindSteamCommonFolderByName(name); ok {
				return filepath.Clean(folder), true
			}
		}
	}
	return "", false
}

// nestedExeDirNames 是常见「主程序放在下一级」的目录名（Steam 递归找 exe 后，
// game_path 的所在目录往往不是游戏根目录，需要往上退几层找本地存档线索）。
var nestedExeDirNames = map[string]struct{}{
	"win64":    {},
	"win32":    {},
	"x64":      {},
	"x86":      {},
	"binaries": {},
	"binary":   {},
	"bin":      {},
	"build":    {},
	"release":  {},
	"game":     {},
}

// climbToGameRoot 从 exe 所在目录往上退：只要当前目录名属于常见程序子目录
// （Win64 / Binaries / bin 等），就向上一级，最多 4 层。
func climbToGameRoot(dir string) string {
	dir = filepath.Clean(dir)
	for i := 0; i < 4; i++ {
		base := strings.ToLower(filepath.Base(dir))
		if _, ok := nestedExeDirNames[base]; !ok {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return dir
}

// inspectGameFolder 检查游戏安装目录里的本地存档线索，并识别 Unity 的 app.info：
// 返回 app.info 里的公司名、产品名，以及是否检测到 Unity 引擎特征。
func inspectGameFolder(ctx context.Context, gameFolder string, add func(Candidate)) (company, product string, isUnity bool) {
	gameFolder = strings.TrimSpace(gameFolder)
	if gameFolder == "" {
		return "", "", false
	}
	if info, err := os.Stat(gameFolder); err != nil || !info.IsDir() {
		return "", "", false
	}

	// UnityPlayer.dll 在游戏根目录是 Unity 引擎的直接特征。
	if fileExists(filepath.Join(gameFolder, "UnityPlayer.dll")) {
		isUnity = true
	}

	entries, err := os.ReadDir(gameFolder)
	if err != nil {
		return "", "", isUnity
	}

	// *_Data 目录（rpgmaker / unity / 常见日系游戏）：本地 .sav / saveData / save 文件夹 + app.info。
	for _, entry := range entries {
		if !isEntryDir(gameFolder, entry) {
			continue
		}
		name := entry.Name()
		dataDir := filepath.Join(gameFolder, name)
		if !strings.HasSuffix(strings.ToLower(name), "_data") {
			continue
		}
		if fileExists(filepath.Join(dataDir, "app.info")) || fileExists(filepath.Join(dataDir, "globalgamemanagers")) {
			isUnity = true
		}
		if info := readUnityAppInfo(filepath.Join(dataDir, "app.info")); info != nil {
			isUnity = true
			if info.company != "" {
				company = info.company
			}
			if info.product != "" {
				product = info.product
			}
		}
		// #80 / #81：_Data 内有没有 .sav 文件 / saveData 文件 / save 文件夹
		if sub, ok := saveSubdirIn(dataDir); ok {
			add(Candidate{
				Path:     sub,
				Kind:     KindLocal,
				Label:    "游戏目录 _Data 内 save 文件夹",
				Priority: 3,
			})
		} else if containsSaveLikeFile(dataDir) {
			add(Candidate{
				Path:     dataDir,
				Kind:     KindLocal,
				Label:    "游戏目录 _Data 内存档文件",
				Priority: 5,
			})
		}
	}

	// 2026-12-21 追加：优先在游戏本地文件夹内**递归**找 save/saves/savedata/存档
	// 相关字样的文件夹与 .sav 文件所在目录（例如 Tsukiniyorisou 根目录的 SaveData
	// 与 官方中文版适配全CG存档\SaveData 都要列出来，让用户自己选）。
	scanLocalSaveLocations(ctx, gameFolder, add)

	// 根目录直接有存档文件（.sav/.save/saveData）时，游戏根目录就是存档所在目录。
	if containsSaveLikeFile(gameFolder) {
		add(Candidate{
			Path:     gameFolder,
			Kind:     KindLocal,
			Label:    "游戏目录内存档文件",
			Priority: 12,
		})
	}
	return company, product, isUnity
}

// 本地存档递归扫描的上限（防止在几十万文件的 3A 游戏目录里把磁盘读穿）。
const (
	maxLocalSaveSearchDepth = 5
	maxLocalSaveVisitedDirs = 2500
)

// excludedLocalSaveDirs 递归找本地存档时整棵跳过的目录（小写）：
// 引擎数据/运行库/资源/日志这类目录既不会有存档，又大得离谱。
var excludedLocalSaveDirs = map[string]struct{}{
	"monobleedingedge":     {},
	"managed":              {},
	"il2cpp_data":          {},
	"streamingassets":      {},
	"resources":            {},
	"plugins":              {},
	"easyanticheat":        {},
	"easyanticheat_eossdk": {},
	"battleye":             {},
	"_commonredist":        {},
	"commonredist":         {},
	"redist":               {},
	"redistributables":     {},
	"directx":              {},
	"vcredist":             {},
	"dotnet":               {},
	"jre":                  {},
	"binaries":             {},
	"win64":                {},
	"win32":                {},
	"x64":                  {},
	"x86":                  {},
	"engine":               {},
	"unity":                {},
	"temp":                 {},
	"tmp":                  {},
	"logs":                 {},
	"log":                  {},
	"cache":                {},
	"crash":                {},
	"crashes":              {},
	"shaders":              {},
	"shader":               {},
	"assets":               {},
	"assetbundles":         {},
	"bundles":              {},
	"audio":                {},
	"sound":                {},
	"music":                {},
	"voice":                {},
	"movie":                {},
	"movies":               {},
	"video":                {},
	"localization":         {},
	"locale":               {},
	"languages":            {},
	"node_modules":         {},
	"library":              {},
	"obj":                  {},
	"pdb":                  {},
}

// scanLocalSaveLocations 在游戏安装目录内递归找两类别存档候选：
//  1. 名字含 save / saves / savedata / saved / 存档 等字样的文件夹（不区分大小写）；
//     如果这个文件夹里面还有一层同类文件夹（例如 `官方中文版适配全CG存档\SaveData`），
//     直接指向里面那层真正的 SaveData（#81「找到 save 文件夹就直接用」）；
//  2. 任意位置出现 .sav 文件时，它所在的文件夹本身也是一个候选。
//
// 本地候选优先级统一高于 LocalLow / AppData / Documents（优先级 2~6），
// 同一目录只加一次；多个候选全部返回给前端列表让用户自己选。
func scanLocalSaveLocations(ctx context.Context, gameFolder string, add func(Candidate)) {
	type dirTask struct {
		dir   string
		depth int // gameFolder = 0，一级子目录 = 1
	}

	visited := 0
	stack := []dirTask{{dir: gameFolder, depth: 0}}
	for len(stack) > 0 {
		if ctx.Err() != nil {
			return
		}
		task := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if visited >= maxLocalSaveVisitedDirs {
			return
		}
		entries, err := os.ReadDir(task.dir)
		if err != nil {
			continue
		}
		visited++

		savFound := false
		for _, entry := range entries {
			if ctx.Err() != nil {
				return
			}
			name := entry.Name()
			full := filepath.Join(task.dir, name)
			if isEntryDir(task.dir, entry) {
				lower := strings.ToLower(strings.TrimSpace(name))
				childDepth := task.depth + 1
				if isSaveKeywordDirName(name) {
					resolved := resolveLocalSaveDir(full)
					priorityDepth := childDepth
					if resolved != full {
						// 指向里层 SaveData 时优先级降一档（外层说明目录的层级不算数）
						priorityDepth++
					}
					add(Candidate{
						Path:     resolved,
						Kind:     KindLocal,
						Label:    "游戏本地存档文件夹",
						Priority: localSaveDirPriority(priorityDepth),
					})
					// 命中的存档文件夹内部不再往下钻：它自己（或里面那层 SaveData）就是落点。
					continue
				}
				if childDepth >= maxLocalSaveSearchDepth || shouldSkipLocalSaveDir(lower) {
					continue
				}
				stack = append(stack, dirTask{dir: full, depth: childDepth})
				continue
			}
			if strings.EqualFold(filepath.Ext(name), ".sav") {
				savFound = true
			}
		}
		if savFound {
			add(Candidate{
				Path:     task.dir,
				Kind:     KindLocal,
				Label:    "游戏本地 .sav 存档文件所在文件夹",
				Priority: localSaveSavPriority(task.depth),
			})
		}
	}
}

// localSaveDirPriority 本地「save 相关字样文件夹」的优先级：越靠近游戏根目录越优先。
func localSaveDirPriority(depth int) int {
	if depth < 1 {
		depth = 1
	}
	if depth > 4 {
		depth = 4
	}
	return 1 + depth
}

// localSaveSavPriority 本地 .sav 文件所在目录的优先级（根目录 .sav 文件给 2）。
func localSaveSavPriority(depth int) int {
	if depth < 0 {
		depth = 0
	}
	if depth > 4 {
		depth = 4
	}
	return 2 + depth
}

// isSaveKeywordDirName 判断文件夹名是否含存档字样（save/saves/savedata/saved/存档/存檔）。
func isSaveKeywordDirName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return false
	}
	if _, ok := saveLikeDirNames[lower]; ok {
		return true
	}
	if strings.Contains(lower, "save") {
		return true
	}
	return strings.Contains(lower, "存档") || strings.Contains(lower, "存檔")
}

// resolveLocalSaveDir 命中存档字样文件夹时，如果它直接一层里还有同类的 SaveData 子文件夹
// （典型：`官方中文版适配全CG存档\SaveData` 这种外层是说明/分类目录），指向里面那层。
func resolveLocalSaveDir(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return dir
	}
	for _, entry := range entries {
		if !isEntryDir(dir, entry) {
			continue
		}
		if isSaveKeywordDirName(entry.Name()) {
			return filepath.Join(dir, entry.Name())
		}
	}
	return dir
}

// shouldSkipLocalSaveDir 递归找本地存档时是否整棵跳过这个目录。
func shouldSkipLocalSaveDir(lower string) bool {
	if lower == "" || strings.HasPrefix(lower, ".") {
		return true
	}
	// Unity 的 <游戏名>_Data 已由 inspectGameFolder 专门检查（里面几万文件，不重复扫）。
	if strings.HasSuffix(lower, "_data") {
		return true
	}
	_, skip := excludedLocalSaveDirs[lower]
	return skip
}

type unityAppInfo struct {
	company string
	product string
}

// readUnityAppInfo 解析 Unity 的 *_Data\app.info：第一行公司名，第二行游戏名（用户口径）。
func readUnityAppInfo(path string) *unityAppInfo {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return nil
	}
	lines := make([]string, 0, 2)
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if line == "" {
			continue
		}
		lines = append(lines, line)
		if len(lines) == 2 {
			break
		}
	}
	if len(lines) == 0 {
		return nil
	}
	info := &unityAppInfo{}
	if len(lines) >= 1 {
		info.company = lines[0]
	}
	if len(lines) >= 2 {
		info.product = lines[1]
	}
	return info
}

// addIfDir 如果 dir 存在，按 candidateForDir 规则加入候选列表。
func addIfDir(add func(Candidate), dir, kind, label string, priority int) {
	if cand, ok := candidateForDir(dir, kind, label, priority); ok {
		add(cand)
	}
}

// candidateForDir 把一个肯定存在的候选目录转成 Candidate：
//   - 里面有名为 save/saves/savedata 的子文件夹 → 直接指向那个子文件夹（#81，优先级更高）；
//   - 里面有存档类文件（.sav/.save/.db/.sqlite 等）→ 指向目录本身（#86）；
//   - 否则目录本身作为候选（只有目录存在这一条弱证据，优先级降一档）。
func candidateForDir(dir, kind, label string, priority int) (Candidate, bool) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return Candidate{}, false
	}
	dir = filepath.Clean(dir)
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return Candidate{}, false
	}
	if sub, ok := saveSubdirIn(dir); ok {
		return Candidate{Path: sub, Kind: kind, Label: label + " · save 文件夹", Priority: priority - 1}, true
	}
	if containsSaveLikeFile(dir) {
		return Candidate{Path: dir, Kind: kind, Label: label, Priority: priority}, true
	}
	return Candidate{Path: dir, Kind: kind, Label: label, Priority: priority + 1}, true
}

// 常见存档文件夹名（小写）。
var saveLikeDirNames = map[string]struct{}{
	"save":       {},
	"saves":      {},
	"saved":      {},
	"savedata":   {},
	"savedatas":  {},
	"save_data":  {},
	"save-data":  {},
	"save data":  {},
	"savegame":   {},
	"savegames":  {},
	"save_game":  {},
	"savefile":   {},
	"savefiles":  {},
	"save_files": {},
	"sav":        {},
	"存档":         {},
}

// 存档类文件后缀（#80 .sav / #86 .db 及相关数据库后缀）。
var saveLikeFileSuffixes = map[string]struct{}{
	".sav":     {},
	".save":    {},
	".srm":     {},
	".db":      {},
	".sqlite":  {},
	".sqlite3": {},
	".rpgsave": {},
	".rvdata":  {},
	".rvdata2": {},
}

// 存档类文件名（无扩展名/特殊名，小写）。
var saveLikeFileNames = map[string]struct{}{
	"savedata": {},
	"savefile": {},
	"save":     {},
}

func isSaveLikeDirName(name string) bool {
	_, ok := saveLikeDirNames[strings.ToLower(strings.TrimSpace(name))]
	return ok
}

// saveSubdirIn 找 dir 下直接一层里的 save 类子文件夹（名字排序后取第一个）。
func saveSubdirIn(dir string) (string, bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", false
	}
	for _, entry := range entries {
		if !isEntryDir(dir, entry) {
			continue
		}
		if isSaveLikeDirName(entry.Name()) {
			return filepath.Join(dir, entry.Name()), true
		}
	}
	return "", false
}

// containsSaveLikeFile 判断 dir 直接一层里有没有存档类文件（文件，不含子目录）。
func containsSaveLikeFile(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if isEntryDir(dir, entry) {
			continue
		}
		name := entry.Name()
		lower := strings.ToLower(name)
		if strings.HasSuffix(lower, ".exe") || strings.HasSuffix(lower, ".dll") {
			continue
		}
		if _, ok := saveLikeFileSuffixes[strings.ToLower(filepath.Ext(name))]; ok {
			return true
		}
		baseLower := strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name)))
		if _, ok := saveLikeFileNames[baseLower]; ok {
			return true
		}
	}
	return false
}

// isEntryDir 判断目录项是否是目录（跟随 junction/符号链接，与 scan 包同口径）。
func isEntryDir(parent string, entry os.DirEntry) bool {
	if entry.IsDir() {
		return true
	}
	if entry.Type()&os.ModeSymlink == 0 {
		return false
	}
	info, err := os.Stat(filepath.Join(parent, entry.Name()))
	return err == nil && info.IsDir()
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// childDirNames 列出目录下的一级子目录名（不存在/读不动返回 nil）。
func childDirNames(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(entries))
	for _, entry := range entries {
		if isEntryDir(dir, entry) {
			out = append(out, entry.Name())
		}
	}
	return out
}

// namesMatch 比较文件夹名与游戏名/开发商名：去符号小写后相等，或包含（较短方 ≥ 4 字符）。
func namesMatch(folderName, target string) bool {
	left := normalizeNameToken(folderName)
	right := normalizeNameToken(target)
	if left == "" || right == "" {
		return false
	}
	if left == right {
		return true
	}
	if len([]rune(left)) >= 4 && strings.Contains(right, left) {
		return true
	}
	if len([]rune(right)) >= 4 && strings.Contains(left, right) {
		return true
	}
	return false
}

// normalizeNameToken 只保留字母/数字/汉字并转小写，用来做文件夹名与游戏名的宽松匹配。
func normalizeNameToken(value string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(value)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// sanitizeSegment 把名字变成合法的 Windows 文件夹名（去掉非法字符与结尾空格/点）。
func sanitizeSegment(value string) string {
	value = strings.TrimSpace(value)
	var b strings.Builder
	for _, r := range value {
		switch r {
		case '<', '>', ':', '"', '/', '\\', '|', '?', '*':
			continue
		}
		b.WriteRune(r)
	}
	return strings.TrimRight(strings.TrimSpace(b.String()), " .")
}

// splitMakerList 拆分 "A / B"、"A、B"、"A, B" 这类多开发商写法。
func splitMakerList(value string) []string {
	replacer := strings.NewReplacer("／", "/", "、", "/", ",", "/", "，", "/", ";", "/", "；", "/")
	value = replacer.Replace(value)
	parts := strings.Split(value, "/")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func appendUnique(items []string, value string) []string {
	value = strings.TrimSpace(value)
	if value == "" {
		return items
	}
	lower := strings.ToLower(value)
	for _, existing := range items {
		if strings.ToLower(existing) == lower {
			return items
		}
	}
	return append(items, value)
}

func looksLikeGenericFolder(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "game", "games", "steamapps", "common", "binaries", "win64", "bin", "build", "application", "data":
		return true
	}
	return false
}

func looksLikeGenericCompany(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "unknown", "none", "n/a", "-", "independent", "indie":
		return true
	}
	return false
}

func asString(v any) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

func asStringSlice(v any) []string {
	items, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if s := asString(item); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// dedupeAndSort 按规范化路径去重（保留优先级最高/标签最具体的一条）并按优先级排序。
func dedupeAndSort(items []Candidate) []Candidate {
	best := make(map[string]Candidate, len(items))
	for _, item := range items {
		item.Path = filepath.Clean(item.Path)
		key := strings.ToLower(item.Path)
		if existing, ok := best[key]; ok {
			if item.Priority < existing.Priority {
				best[key] = item
			}
			continue
		}
		best[key] = item
	}
	result := make([]Candidate, 0, len(best))
	for _, item := range best {
		result = append(result, item)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Priority != result[j].Priority {
			return result[i].Priority < result[j].Priority
		}
		return strings.ToLower(result[i].Path) < strings.ToLower(result[j].Path)
	})
	if len(result) > maxSaveCandidates {
		result = result[:maxSaveCandidates]
	}
	return result
}
