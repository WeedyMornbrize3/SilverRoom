// internal/service/save/detect_test.go
//
// 存档探测规则测试：Unity/Godot/Documents/AppData 候选、本地存档递归扫描与名称匹配。

package save

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func mkTestDir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
}

func testEnv(t *testing.T) DetectEnv {
	t.Helper()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	return DetectEnv{
		AppData:      filepath.Join(home, "AppData", "Roaming"),
		LocalAppData: filepath.Join(home, "AppData", "Local"),
		LocalLow:     filepath.Join(home, "AppData", "LocalLow"),
		Documents:    []string{filepath.Join(home, "Documents")},
	}
}

func hasCandidate(cands []Candidate, path, kind string) bool {
	want := strings.ToLower(filepath.Clean(path))
	for _, c := range cands {
		if strings.ToLower(filepath.Clean(c.Path)) == want && (kind == "" || c.Kind == kind) {
			return true
		}
	}
	return false
}

// Unity：_Data\\app.info 解析公司/产品名 → LocalLow\\<公司>\\<产品>；
// _Data 里的 save 文件夹优先作为本地候选。
func TestDetect_UnityAppInfoAndLocalSave(t *testing.T) {
	env := testEnv(t)
	gameDir := filepath.Join(t.TempDir(), "SomeGame")
	dataDir := filepath.Join(gameDir, "SomeGame_Data")
	saveDir := filepath.Join(dataDir, "save")
	mkTestDir(t, saveDir)
	writeTestFile(t, filepath.Join(dataDir, "app.info"), "CompanyX\nGame Product\n")
	localLowSave := filepath.Join(env.LocalLow, "CompanyX", "Game Product", "savefile.sav")
	writeTestFile(t, localLowSave, "x")

	cands := Detect(context.Background(), DetectInput{
		Source:   "dlsite",
		Name:     "游戏中文名",
		MonitorPath: filepath.Join(gameDir, "Game.exe"),
	}, env)

	if !hasCandidate(cands, saveDir, KindLocal) {
		t.Fatalf("应识别 _Data 内的 save 文件夹，实际 %+v", cands)
	}
	if !hasCandidate(cands, filepath.Join(env.LocalLow, "CompanyX", "Game Product"), KindUnity) {
		t.Fatalf("应按 app.info 找到 LocalLow 目录，实际 %+v", cands)
	}
	// 本地 _Data 的 save 文件夹优先级应高于 LocalLow。
	var localPri, unityPri int
	for _, c := range cands {
		if strings.EqualFold(c.Path, saveDir) {
			localPri = c.Priority
		}
		if strings.EqualFold(c.Path, filepath.Join(env.LocalLow, "CompanyX", "Game Product")) {
			unityPri = c.Priority
		}
	}
	if localPri >= unityPri {
		t.Fatalf("本地 _Data save 应比 LocalLow 优先: local=%d unity=%d", localPri, unityPri)
	}
}

// _Data 内只有 .sav 文件（没有 save 文件夹）时，指向 _Data 目录本身。
func TestDetect_LocalDataSavFile(t *testing.T) {
	env := testEnv(t)
	gameDir := filepath.Join(t.TempDir(), "RpgGame")
	dataDir := filepath.Join(gameDir, "RpgGame_Data")
	writeTestFile(t, filepath.Join(dataDir, "saveData.sav"), "x")

	cands := Detect(context.Background(), DetectInput{
		Name:     "RpgGame",
		MonitorPath: filepath.Join(gameDir, "RpgGame.exe"),
	}, env)
	if !hasCandidate(cands, dataDir, KindLocal) {
		t.Fatalf("应把含 .sav 文件的 _Data 目录当本地存档，实际 %+v", cands)
	}
}

// Godot：AppData\\Roaming\\Godot\\app_userdata\\<游戏名>\\saves。
func TestDetect_GodotAppUserData(t *testing.T) {
	env := testEnv(t)
	savesDir := filepath.Join(env.AppData, "Godot", "app_userdata", "MyGodotGame", "saves")
	writeTestFile(t, filepath.Join(savesDir, "slot1.sav"), "x")

	cands := Detect(context.Background(), DetectInput{Name: "MyGodotGame"}, env)
	if !hasCandidate(cands, savesDir, KindGodot) {
		t.Fatalf("应找到 Godot saves 子目录，实际 %+v", cands)
	}
}

// Documents / My Games / 公司名目录 / AppData 直接目录。
func TestDetect_DocumentsAndAppDataCandidates(t *testing.T) {
	env := testEnv(t)
	docs := env.Documents[0]
	myGames := filepath.Join(docs, "My Games", "MyGame")
	writeTestFile(t, filepath.Join(myGames, "save", "a.sav"), "x")
	companyGame := filepath.Join(docs, "MakerA", "MyGame")
	writeTestFile(t, filepath.Join(companyGame, "data.sav"), "x")
	appDataGame := filepath.Join(env.AppData, "MyGame")
	writeTestFile(t, filepath.Join(appDataGame, "game.db"), "x")

	cands := Detect(context.Background(), DetectInput{
		Name:  "MyGame",
		Maker: "MakerA / MakerB",
	}, env)

	if !hasCandidate(cands, filepath.Join(myGames, "save"), KindMyGames) {
		t.Fatalf("应识别 Documents\\My Games\\<游戏名>\\save，实际 %+v", cands)
	}
	if !hasCandidate(cands, companyGame, KindDocuments) {
		t.Fatalf("应识别 Documents\\<公司名>\\<游戏名>，实际 %+v", cands)
	}
	if !hasCandidate(cands, appDataGame, KindAppData) {
		t.Fatalf("应识别 AppData\\Roaming\\<游戏名>（含 .db），实际 %+v", cands)
	}
}

// AppData 目录名匹配：先开发商名再游戏名；宽松匹配去符号/大小写。
func TestDetect_AppDataNameSearch(t *testing.T) {
	env := testEnv(t)
	devGame := filepath.Join(env.AppData, "Dev One", "My Game")
	writeTestFile(t, filepath.Join(devGame, "save.sav"), "x")
	// 仅按游戏名匹配（带下划线的目录名）
	nameOnly := filepath.Join(env.LocalAppData, "my_game")
	writeTestFile(t, filepath.Join(nameOnly, "file.db"), "x")

	rawJSON := `{"steam":{"name":"My Game","developers":["Dev One"],"publishers":["Pub B"]}}`
	cands := Detect(context.Background(), DetectInput{
		Source:  "dlsite", // 避免走真实 Steam 注册表
		Name:    "中文标题",
		RawJSON: rawJSON,
	}, env)

	if !hasCandidate(cands, devGame, KindAppData) {
		t.Fatalf("应按开发商名找到 AppData\\Dev One\\My Game，实际 %+v", cands)
	}
	if !hasCandidate(cands, nameOnly, KindAppData) {
		t.Fatalf("应按游戏名找到 AppData\\Local\\my_game，实际 %+v", cands)
	}
}

// 没有任何线索时返回空列表（自研引擎等 → 前端提醒手动选择）。
func TestDetect_NothingFound(t *testing.T) {
	env := testEnv(t)
	cands := Detect(context.Background(), DetectInput{Name: "UnfindableGame123"}, env)
	if len(cands) != 0 {
		t.Fatalf("不该凭空找到候选，实际 %+v", cands)
	}
}

// 游戏本地文件夹内 saves/savedata/存档 字样文件夹与 .sav 文件所在目录递归扫描；
// 找到多个全部列出。
func TestDetect_LocalRecursiveSaveFoldersAndSavFiles(t *testing.T) {
	env := testEnv(t)
	gameDir := filepath.Join(t.TempDir(), "Tsukiniyorisou")
	rootSave := filepath.Join(gameDir, "SaveData")
	writeTestFile(t, filepath.Join(rootSave, "Save.dat"), "x")
	writeTestFile(t, filepath.Join(rootSave, "Save000.dat"), "x")
	archiveSave := filepath.Join(gameDir, "官方中文版适配全CG存档", "SaveData")
	writeTestFile(t, filepath.Join(archiveSave, "Save.dat"), "x")
	savDir := filepath.Join(gameDir, "data", "chapters", "slot")
	writeTestFile(t, filepath.Join(savDir, "save01.sav"), "x")

	cands := Detect(context.Background(), DetectInput{
		Name:     "Tsuki ni Yorisou Otome no Sahou",
		MonitorPath: filepath.Join(gameDir, "Tsukiniyorisou.exe"),
	}, env)

	if !hasCandidate(cands, rootSave, KindLocal) {
		t.Fatalf("应找到游戏根目录 SaveData，实际 %+v", cands)
	}
	if !hasCandidate(cands, archiveSave, KindLocal) {
		t.Fatalf("应找到嵌套的 官方中文版适配全CG存档\\SaveData（指向里层 SaveData），实际 %+v", cands)
	}
	if hasCandidate(cands, filepath.Join(gameDir, "官方中文版适配全CG存档"), "") {
		t.Fatalf("外层说明目录不应代替里面的 SaveData，实际 %+v", cands)
	}
	if !hasCandidate(cands, savDir, KindLocal) {
		t.Fatalf("应找到 .sav 文件所在文件夹，实际 %+v", cands)
	}

	// 本地候选应排在 Unity/Documents 等其它候选之前；根目录 SaveData 最优先。
	var rootPri, archivePri, savPri int
	for _, c := range cands {
		switch strings.ToLower(filepath.Clean(c.Path)) {
		case strings.ToLower(rootSave):
			rootPri = c.Priority
		case strings.ToLower(archiveSave):
			archivePri = c.Priority
		case strings.ToLower(savDir):
			savPri = c.Priority
		}
	}
	if !(rootPri < archivePri && archivePri < savPri) {
		t.Fatalf("本地候选优先级应为 根 SaveData(%d) < 嵌套 SaveData(%d) < .sav 目录(%d)", rootPri, archivePri, savPri)
	}
	if cands[0].Path != rootSave {
		t.Fatalf("根 SaveData 应排第一位，实际 %+v", cands[0])
	}
}

func TestIsSaveKeywordDirName(t *testing.T) {
	for _, name := range []string{"Save", "saves", "SaveData", "SaveGames", "AutoSave", "官方中文版适配全CG存档", "存檔"} {
		if !isSaveKeywordDirName(name) {
			t.Errorf("%q 应识别为存档字样文件夹", name)
		}
	}
	for _, name := range []string{"", "Assets", "Music", "Resources", "Screenshot"} {
		if isSaveKeywordDirName(name) {
			t.Errorf("%q 不应识别为存档字样文件夹", name)
		}
	}
}
