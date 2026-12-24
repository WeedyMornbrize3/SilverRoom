// internal/service/save/save_service_test.go
//
// 存档服务测试：探测落库与默认项、手动增删、按游戏安装文件夹重新搜索。

package save

import (
	"SilverRoom/internal/database"
	"SilverRoom/internal/model"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/services/sqlite"
)

func newTestSaveService(t *testing.T) (*SaveService, DetectEnv) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	raw := sqlite.NewWithConfig(&sqlite.Config{DBSource: path})
	if err := raw.Open(); err != nil {
		t.Fatalf("打开测试数据库失败: %v", err)
	}
	t.Cleanup(func() {
		_ = raw.Close()
		_ = os.Remove(path)
	})
	env := testEnv(t)
	svc := &SaveService{DB: &database.SQLiteService{DB: raw}, Env: &env}
	return svc, env
}

func seedSaveWork(t *testing.T, svc *SaveService, monitorPath string) {
	t.Helper()
	work := &model.LibraryWork{
		Source:   database.SourceDLsite,
		WorkID:   "RJ01234567",
		Name:     "MyGame",
		Maker:    "DevOne",
		RawJSON:  `{"id":"RJ01234567","name":"MyGame"}`,
	}
	if err := svc.DB.UpsertLibraryWork(context.Background(), work); err != nil {
		t.Fatalf("准备作品失败: %v", err)
	}
	if monitorPath != "" {
		if err := svc.DB.SetMonitorPath(context.Background(), database.SourceDLsite, "RJ01234567", monitorPath); err != nil {
			t.Fatalf("设置游戏位置失败: %v", err)
		}
	}
}

func TestRescanSavePaths_PersistAndDefault(t *testing.T) {
	svc, env := newTestSaveService(t)
	gameDir := filepath.Join(t.TempDir(), "MyGame")
	dataSave := filepath.Join(gameDir, "MyGame_Data", "save")
	mkTestDir(t, dataSave)
	writeTestFile(t, filepath.Join(dataSave, "a.sav"), "x")
	docGame := filepath.Join(env.Documents[0], "MyGame")
	writeTestFile(t, filepath.Join(docGame, "b.sav"), "x")
	seedSaveWork(t, svc, filepath.Join(gameDir, "MyGame.exe"))

	result, err := svc.RescanSavePaths(context.Background(), "RJ01234567", "")
	if err != nil {
		t.Fatalf("重新搜索失败: %v", err)
	}
	if !result.Found || len(result.Paths) < 2 {
		t.Fatalf("应找到至少两条存档路径，实际 %+v", result)
	}
	if !result.Paths[0].IsDefault {
		t.Fatalf("默认项应排在第一位且为 true: %+v", result.Paths)
	}
	if result.Paths[0].Path != dataSave {
		t.Fatalf("默认项应是优先级最高的本地 save，实际 %s", result.Paths[0].Path)
	}
	for _, p := range result.Paths {
		if !p.Exists {
			t.Fatalf("候选都来自存在的目录，Exists 应为 true: %+v", p)
		}
	}
}

func TestSavePaths_ManualAddSetDefaultRemove(t *testing.T) {
	svc, env := newTestSaveService(t)
	gameDir := filepath.Join(t.TempDir(), "MyGame")
	dataSave := filepath.Join(gameDir, "MyGame_Data", "save")
	mkTestDir(t, dataSave)
	writeTestFile(t, filepath.Join(dataSave, "a.sav"), "x")
	seedSaveWork(t, svc, filepath.Join(gameDir, "MyGame.exe"))
	ctx := context.Background()

	if _, err := svc.RescanSavePaths(ctx, "RJ01234567", ""); err != nil {
		t.Fatalf("重新搜索失败: %v", err)
	}

	manualDir := filepath.Join(env.Documents[0], "ManualSave")
	mkTestDir(t, manualDir)
	paths, err := svc.AddSavePath(ctx, "RJ01234567", "", manualDir)
	if err != nil {
		t.Fatalf("手动添加失败: %v", err)
	}
	if !containsPath(paths, manualDir) {
		t.Fatalf("手动添加的路径应出现在列表: %+v", paths)
	}

	if _, err := svc.SetDefaultSavePath(ctx, "RJ01234567", "", manualDir); err != nil {
		t.Fatalf("设默认失败: %v", err)
	}
	paths, _ = svc.ListSavePaths(ctx, "RJ01234567", "")
	if paths[0].Path != manualDir || !paths[0].IsDefault {
		t.Fatalf("默认项应为手动路径且排第一: %+v", paths)
	}

	// 删除默认项：应自动把剩余第一条设为默认
	var manualID int64
	for _, p := range paths {
		if p.Path == manualDir {
			manualID = p.ID
		}
	}
	paths, err = svc.RemoveSavePath(ctx, "RJ01234567", "", manualID)
	if err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if containsPath(paths, manualDir) {
		t.Fatalf("删除后不应再出现: %+v", paths)
	}
	if len(paths) == 0 || !paths[0].IsDefault {
		t.Fatalf("删除默认项后应自动补位默认项: %+v", paths)
	}

	// 重新搜索不能把手动项删掉
	mkTestDir(t, manualDir)
	if _, err := svc.AddSavePath(ctx, "RJ01234567", "", manualDir); err != nil {
		t.Fatalf("再次添加手动项失败: %v", err)
	}
	if _, err := svc.RescanSavePaths(ctx, "RJ01234567", ""); err != nil {
		t.Fatalf("再次搜索失败: %v", err)
	}
	paths, _ = svc.ListSavePaths(ctx, "RJ01234567", "")
	if !containsPath(paths, manualDir) {
		t.Fatalf("重新搜索应保留手动添加的路径: %+v", paths)
	}
}

func TestOpenSaveFolder_Missing(t *testing.T) {
	svc, _ := newTestSaveService(t)
	gameDir := filepath.Join(t.TempDir(), "NoSaveGame")
	mkTestDir(t, gameDir)
	seedSaveWork(t, svc, filepath.Join(gameDir, "NoSaveGame.exe"))

	result, err := svc.OpenSaveFolder(context.Background(), "RJ01234567", "")
	if err != nil {
		t.Fatalf("没有存档不该报错: %v", err)
	}
	if !result.Missing || result.Opened || result.Message == "" {
		t.Fatalf("应返回 Missing=true 与说明，实际 %+v", result)
	}
}

// 库里没有 monitor_path / game_folder 时，重新搜索要提示选游戏安装目录；
// 选定后自动扫出游戏目录里的 SaveData、记住游戏目录，并顺手补上 monitor_path。
func TestRescanSavePathsFromFolder(t *testing.T) {
	svc, _ := newTestSaveService(t)
	ctx := context.Background()
	gameDir := filepath.Join(t.TempDir(), "Tsukiniyorisou")
	saveDir := filepath.Join(gameDir, "SaveData")
	mkTestDir(t, saveDir)
	writeTestFile(t, filepath.Join(saveDir, "Save.dat"), "x")
	exe := filepath.Join(gameDir, "Tsukiniyorisou.exe")
	writeTestFile(t, exe, "MZ")
	seedSaveWork(t, svc, "") // 没有 monitor_path、没有 game_folder

	first, err := svc.RescanSavePaths(ctx, "RJ01234567", "")
	if err != nil {
		t.Fatalf("首次搜索失败: %v", err)
	}
	if first.Found || !first.NeedGameFolder {
		t.Fatalf("没有游戏目录时应返回 Found=false + NeedGameFolder=true，实际 %+v", first)
	}
	if first.Message == "" {
		t.Fatal("NeedGameFolder 时应带提示文案")
	}

	second, err := svc.RescanSavePathsFromFolder(ctx, "RJ01234567", "", gameDir)
	if err != nil {
		t.Fatalf("按游戏文件夹搜索失败: %v", err)
	}
	if !second.Found || second.NeedGameFolder {
		t.Fatalf("选定游戏目录后应找到存档，实际 %+v", second)
	}
	if !containsPath(second.Paths, saveDir) {
		t.Fatalf("应找到游戏目录 SaveData，实际 %+v", second.Paths)
	}
	row, err := svc.DB.FindLibraryWork(ctx, database.SourceDLsite, "RJ01234567")
	if err != nil || row == nil {
		t.Fatalf("读取作品失败: %v", err)
	}
	if row.GameFolder != gameDir {
		t.Errorf("应记住 game_folder=%q，实际 %q", gameDir, row.GameFolder)
	}
	if row.MonitorPath != exe {
		t.Errorf("应顺手补 monitor_path=%q，实际 %q", exe, row.MonitorPath)
	}

	// 之后普通的「重新搜索」不需要再次选择游戏目录
	again, err := svc.RescanSavePaths(ctx, "RJ01234567", "")
	if err != nil {
		t.Fatalf("再次搜索失败: %v", err)
	}
	if !again.Found || again.NeedGameFolder {
		t.Fatalf("已记住游戏目录后再次搜索应直接成功，实际 %+v", again)
	}
}
