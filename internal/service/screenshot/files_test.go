// internal/service/screenshot/files_test.go
//
// 截图文件测试：列表/保存/读取/删除、路径越界与映射校验、旧目录迁移。

package screenshot

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"SilverRoom/internal/database"
	"SilverRoom/internal/model"
	"github.com/wailsapp/wails/v3/pkg/services/sqlite"
)

func writeFileForTest(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// newTestScreenshotService 起一个真实临时库 + 临时截图根目录。
func newTestScreenshotService(t *testing.T) (*ScreenshotService, *database.SQLiteService, string) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	raw := sqlite.NewWithConfig(&sqlite.Config{DBSource: dbPath})
	if err := raw.Open(); err != nil {
		t.Fatalf("打开测试数据库失败: %v", err)
	}
	t.Cleanup(func() {
		_ = raw.Close()
		_ = os.Remove(dbPath)
	})
	db := &database.SQLiteService{DB: raw}
	root := filepath.Join(t.TempDir(), "Pictures", "SilverRoom")
	return &ScreenshotService{DB: db, Root: root, DisableHotkey: true}, db, root
}

func seedScreenshotWork(t *testing.T, db *database.SQLiteService, workID, name string) {
	t.Helper()
	work := &model.LibraryWork{
		Source:  database.SourceDLsite,
		WorkID:  workID,
		Name:    name,
		RawJSON: `{"id":"` + workID + `"}`,
	}
	if err := db.UpsertLibraryWork(context.Background(), work); err != nil {
		t.Fatalf("准备作品失败: %v", err)
	}
}

func TestListAndSave_FolderMapping(t *testing.T) {
	s, db, root := newTestScreenshotService(t)
	ctx := context.Background()
	seedScreenshotWork(t, db, "RJ01234567", "测试:游戏")

	// 1) 列表：还没有目录也应返回稳定的 Folder/Root 与空列表，且 List 不落映射
	list, err := s.List(ctx, "rj01234567", "")
	if err != nil {
		t.Fatalf("List 失败: %v", err)
	}
	if list.Source != database.SourceDLsite || list.WorkID != "RJ01234567" {
		t.Fatalf("Source/WorkID 归一化不对: %+v", list)
	}
	wantFolder := filepath.Join(root, "测试_游戏")
	if list.Folder != wantFolder {
		t.Fatalf("Folder = %q, want %q", list.Folder, wantFolder)
	}
	if list.Root != root {
		t.Fatalf("Root = %q, want %q", list.Root, root)
	}
	if list.Items == nil || len(list.Items) != 0 {
		t.Fatalf("没有截图时应返回非 nil 空列表: %+v", list.Items)
	}
	settingKey := "screenshots.dir.dlsite|RJ01234567"
	if v, err := db.GetSetting(ctx, settingKey); err != nil || v != "" {
		t.Fatalf("List 不应写文件夹映射: v=%q err=%v", v, err)
	}

	// 2) 保存：文件名 <标题>_YYYYMMDD_HHmmss.png，首次建文件夹写映射
	img := makeTestImage(720, 480)
	fixed := time.Date(2026, 12, 22, 13, 42, 0, 0, time.Local)
	p1, err := s.saveScreenshotAt(ctx, "dlsite", "RJ01234567", img, fixed)
	if err != nil {
		t.Fatalf("保存截图失败: %v", err)
	}
	wantP1 := filepath.Join(wantFolder, "测试_游戏_20261222_134200.png")
	if p1 != wantP1 {
		t.Fatalf("第一个文件名 = %q, want %q", p1, wantP1)
	}
	if v, err := db.GetSetting(ctx, settingKey); err != nil || v != "测试_游戏" {
		t.Fatalf("首次建文件夹应写映射 测试_游戏: v=%q err=%v", v, err)
	}

	// 3) 同一秒重名 → _2
	p2, err := s.saveScreenshotAt(ctx, "dlsite", "RJ01234567", img, fixed)
	if err != nil {
		t.Fatalf("保存第二张失败: %v", err)
	}
	wantP2 := filepath.Join(wantFolder, "测试_游戏_20261222_134200_2.png")
	if p2 != wantP2 {
		t.Fatalf("重名文件 = %q, want %q", p2, wantP2)
	}

	// 4) 标题被编辑后：List 与保存都继续用已存文件夹名（旧截图不丢）
	seedScreenshotWork(t, db, "RJ01234567", "改过的标题")
	p3, err := s.saveScreenshotAt(ctx, "dlsite", "RJ01234567", img, fixed.Add(time.Second))
	if err != nil {
		t.Fatalf("保存第三张失败: %v", err)
	}
	wantP3 := filepath.Join(wantFolder, "测试_游戏_20261222_134201.png")
	if p3 != wantP3 {
		t.Fatalf("标题编辑后保存应仍用旧文件夹名: got %q want %q", p3, wantP3)
	}

	// 5) 列表按修改时间新→旧排序，字段完整
	baseTime := time.Date(2026, 12, 22, 10, 0, 0, 0, time.Local)
	_ = os.Chtimes(p1, baseTime, baseTime)
	_ = os.Chtimes(p2, baseTime.Add(time.Minute), baseTime.Add(time.Minute))
	_ = os.Chtimes(p3, baseTime.Add(2*time.Minute), baseTime.Add(2*time.Minute))

	list, err = s.List(ctx, "RJ01234567", "dlsite")
	if err != nil {
		t.Fatalf("List 失败: %v", err)
	}
	if list.Folder != wantFolder {
		t.Fatalf("标题编辑后 Folder 仍应是 %q，实际 %q", wantFolder, list.Folder)
	}
	if len(list.Items) != 3 {
		t.Fatalf("应有 3 张截图，实际 %d", len(list.Items))
	}
	wantOrder := []string{filepath.Base(p3), filepath.Base(p2), filepath.Base(p1)}
	for i, item := range list.Items {
		if item.Name != wantOrder[i] {
			t.Fatalf("第 %d 项应为 %q（新→旧），实际 %q", i, wantOrder[i], item.Name)
		}
		if item.Size <= 0 {
			t.Fatalf("Size 应为正数: %+v", item)
		}
		if _, err := time.Parse(time.RFC3339, item.ModTime); err != nil {
			t.Fatalf("ModTime 应为 RFC3339: %q (%v)", item.ModTime, err)
		}
		if !strings.HasPrefix(item.Thumb, "data:image/jpeg;base64,") {
			t.Fatalf("Thumb 应为 JPEG data URL: %.40q", item.Thumb)
		}
		if item.Width != 720 || item.Height != 480 {
			t.Fatalf("Width/Height 应为 720x480，实际 %dx%d", item.Width, item.Height)
		}
	}

	// 6) Read 返回整张 PNG 的 data URL
	dataURL, err := s.Read(ctx, p1)
	if err != nil {
		t.Fatalf("Read 失败: %v", err)
	}
	const pngPrefix = "data:image/png;base64,"
	if !strings.HasPrefix(dataURL, pngPrefix) {
		t.Fatalf("Read 应返回 PNG data URL，实际前缀 %.40q", dataURL)
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(dataURL, pngPrefix))
	if err != nil {
		t.Fatalf("base64 解码失败: %v", err)
	}
	onDisk, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("读原文件失败: %v", err)
	}
	if !bytes.Equal(decoded, onDisk) {
		t.Fatal("Read 返回的数据应与磁盘原图一致")
	}

	if runtime.GOOS == "windows" {
		// Windows 路径大小写不敏感：大写路径同样应能读取
		if _, err := s.Read(ctx, strings.ToUpper(p1)); err != nil {
			t.Fatalf("Windows 下大写路径应可读取: %v", err)
		}
	}
}

func TestList_NoDB_FallsBackToWorkID(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Pictures", "SilverRoom")
	s := &ScreenshotService{Root: root, DisableHotkey: true}
	ctx := context.Background()
	list, err := s.List(ctx, "rj09999999", "")
	if err != nil {
		t.Fatalf("List 失败: %v", err)
	}
	if list.Source != "dlsite" || list.WorkID != "RJ09999999" {
		t.Fatalf("Source/WorkID 不对: %+v", list)
	}
	if list.Folder != filepath.Join(root, "RJ09999999") {
		t.Fatalf("无标题时应回退 workID 作文件夹名，实际 %q", list.Folder)
	}
	if len(list.Items) != 0 {
		t.Fatalf("应为空列表: %+v", list.Items)
	}
}

func TestResolveWorkFolder_InvalidStoredMappingIsRejected(t *testing.T) {
	s, db, root := newTestScreenshotService(t)
	ctx := context.Background()
	seedScreenshotWork(t, db, "RJ01234567", "正常标题")
	// 被篡改 / 损坏的映射值不能拼进路径逃出根目录
	for _, bad := range []string{"../evil", `sub\dir`, "..", "a:b", "ends."} {
		if err := db.SetSetting(ctx, folderSettingKey("dlsite", "RJ01234567"), bad); err != nil {
			t.Fatalf("写坏映射失败: %v", err)
		}
		info, err := s.resolveWorkFolder(ctx, "dlsite", "RJ01234567", true)
		if err != nil {
			t.Fatalf("resolveWorkFolder 失败: %v", err)
		}
		if info.folderName != "正常标题" {
			t.Fatalf("坏映射 %q 应被忽略并用标题重建，实际 folderName=%q", bad, info.folderName)
		}
		if info.folderPath != filepath.Join(root, "正常标题") {
			t.Fatalf("folderPath 越界: %q", info.folderPath)
		}
		if v, _ := db.GetSetting(ctx, folderSettingKey("dlsite", "RJ01234567")); v != "正常标题" {
			t.Fatalf("坏映射应被覆盖为 正常标题，实际 %q", v)
		}
	}
}

func TestReadDelete_PathContainment(t *testing.T) {
	s, _, root := newTestScreenshotService(t)
	ctx := context.Background()
	img := makeTestImage(64, 32)
	fixed := time.Date(2026, 12, 22, 13, 42, 0, 0, time.Local)
	p1, err := s.saveScreenshotAt(ctx, "dlsite", "RJ1", img, fixed)
	if err != nil {
		t.Fatalf("准备截图失败: %v", err)
	}

	// 根目录外的文件：允许创建但拒绝读取/删除
	outsideDir := filepath.Join(t.TempDir(), "outside")
	outsideFile := filepath.Join(outsideDir, "secret.png")
	if err := writeFileForTest(outsideFile, []byte("not-in-root")); err != nil {
		t.Fatalf("写根目录外文件失败: %v", err)
	}
	if _, err := s.Read(ctx, outsideFile); err == nil {
		t.Fatal("根目录外的文件必须拒绝读取")
	}
	if err := s.Delete(ctx, outsideFile); err == nil {
		t.Fatal("根目录外的文件必须拒绝删除")
	}
	if _, err := os.Stat(outsideFile); err != nil {
		t.Fatalf("被拒绝删除的根目录外文件不应消失: %v", err)
	}

	// 同前缀兄弟目录（SilverRoom2）不能被当成根目录内
	siblingRoot := root + "2"
	siblingFile := filepath.Join(siblingRoot, "shot.png")
	if err := writeFileForTest(siblingFile, []byte("sibling")); err != nil {
		t.Fatalf("写兄弟目录文件失败: %v", err)
	}
	if _, err := s.Read(ctx, siblingFile); err == nil {
		t.Fatal("同前缀兄弟目录的文件必须拒绝读取")
	}

	// .. 穿越
	traversal := filepath.Join(root, "..", "escape.png")
	if err := writeFileForTest(traversal, []byte("escape")); err != nil {
		t.Fatalf("写穿越文件失败: %v", err)
	}
	if _, err := s.Read(ctx, traversal); err == nil {
		t.Fatal("../ 穿越路径必须拒绝读取")
	}

	// 根目录本身 / 目录 / 不存在文件
	if _, err := s.Read(ctx, root); err == nil {
		t.Fatal("根目录本身不是截图文件，应拒绝")
	}
	if _, err := s.Read(ctx, filepath.Dir(p1)); err == nil {
		t.Fatal("目录不是截图文件，应拒绝")
	}
	missing := filepath.Join(root, "RJ1", "missing.png")
	if _, err := s.Read(ctx, missing); err == nil || !strings.Contains(err.Error(), "不存在") {
		t.Fatalf("不存在的截图应提示不存在: %v", err)
	}

	// 根目录内的文件：可读可删；删完空文件夹被清理
	if _, err := s.Read(ctx, p1); err != nil {
		t.Fatalf("根目录内文件应可读取: %v", err)
	}
	if err := s.Delete(ctx, p1); err != nil {
		t.Fatalf("根目录内文件应可删除: %v", err)
	}
	if _, err := os.Stat(p1); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("删除后文件不应存在: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(p1)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("删除最后一张后空的作品文件夹应被清理: %v", err)
	}
	// 文件夹没了但映射保留：List 仍用旧文件夹名且返回空列表
	list, err := s.List(ctx, "RJ1", "")
	if err != nil {
		t.Fatalf("List 失败: %v", err)
	}
	if list.Folder != filepath.Dir(p1) || len(list.Items) != 0 {
		t.Fatalf("删除后 List 应返回旧文件夹路径与空列表: %+v", list)
	}
}

func TestIsPathWithin(t *testing.T) {
	root := filepath.Join(t.TempDir(), "SilverRoom")
	cases := []struct {
		name   string
		root   string
		target string
		want   bool
	}{
		{"直接子文件", root, filepath.Join(root, "a.png"), true},
		{"嵌套子目录", root, filepath.Join(root, "sub", "a.png"), true},
		{"根目录本身", root, root, false},
		{"父目录", root, filepath.Dir(root), false},
		{"兄弟同前缀目录", root, root + "2", false},
		{"兄弟同前缀子文件", root, filepath.Join(root+"2", "a.png"), false},
		{"穿越", root, filepath.Join(root, "..", "a.png"), false},
		{"系统目录", root, filepath.Join(string(filepath.Separator), "Windows", "win.ini"), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isPathWithin(tc.root, tc.target); got != tc.want {
				t.Fatalf("isPathWithin(%q, %q) = %v, want %v", tc.root, tc.target, got, tc.want)
			}
		})
	}
	if runtime.GOOS == "windows" {
		if !isPathWithin(root, strings.ToUpper(filepath.Join(root, "a.png"))) {
			t.Fatal("Windows 下路径比较应大小写不敏感")
		}
	}
}

func TestListEmptyWorkIDError(t *testing.T) {
	s, _, _ := newTestScreenshotService(t)
	if _, err := s.List(context.Background(), "  ", ""); err == nil {
		t.Fatal("空 workID 应报错")
	}
	if err := s.OpenFolder(context.Background(), "", ""); err == nil {
		t.Fatal("OpenFolder 空 workID 应报错")
	}
	if _, err := s.Read(context.Background(), "  "); err == nil {
		t.Fatal("空路径应报错")
	}
	if err := s.Delete(context.Background(), "  "); err == nil {
		t.Fatal("空路径应报错")
	}
}

// 保证测试里创建的图片确实能被 png 解码（避免 makeTestImage 无意变化）。
func TestMakeTestImageEncodable(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, makeTestImage(10, 10)); err != nil {
		t.Fatalf("测试图片应可编码: %v", err)
	}
	if _, _, err := image.DecodeConfig(bytes.NewReader(buf.Bytes())); err != nil {
		t.Fatalf("测试图片应可解码: %v", err)
	}
}

// 早期版本放在 Pictures\\SilverRoom 的截图要自动搬到新的 screenshots 根目录：
// 保留 <游戏名>/文件 结构；目标已有同名文件则跳过（不覆盖）；旧目录里变空的子目录删掉，
// 但旧根目录本身保留。
func TestMigrateLegacyScreenshots(t *testing.T) {
	base := t.TempDir()
	oldRoot := filepath.Join(base, "Pictures", "SilverRoom")
	newRoot := filepath.Join(base, "screenshots")
	write := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("建目录失败: %v", err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("写文件失败: %v", err)
		}
	}
	// 要搬的：GameB/b.png；会冲突的：GameA/a.png（新目录已有一份，应跳过并保留旧文件）
	write(filepath.Join(oldRoot, "GameA", "a.png"), "old-a")
	write(filepath.Join(oldRoot, "GameB", "b.png"), "old-b")
	write(filepath.Join(newRoot, "GameA", "a.png"), "new-a")

	moved, err := migrateLegacyScreenshots(oldRoot, newRoot)
	if err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	if moved != 1 {
		t.Fatalf("应搬动 1 个文件，实际 %d", moved)
	}
	if data, err := os.ReadFile(filepath.Join(newRoot, "GameB", "b.png")); err != nil || string(data) != "old-b" {
		t.Fatalf("GameB/b.png 应已搬到新目录: data=%q err=%v", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(newRoot, "GameA", "a.png")); err != nil || string(data) != "new-a" {
		t.Fatalf("已存在的目标文件不应被覆盖: data=%q err=%v", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(oldRoot, "GameA", "a.png")); err != nil || string(data) != "old-a" {
		t.Fatalf("冲突的旧文件应保留在旧目录: data=%q err=%v", data, err)
	}
	if _, err := os.Stat(filepath.Join(oldRoot, "GameB")); !os.IsNotExist(err) {
		t.Fatalf("搬空后的旧子目录应被删除, err=%v", err)
	}
	if _, err := os.Stat(oldRoot); err != nil {
		t.Fatalf("旧根目录本身应保留: %v", err)
	}

	// 幂等：再跑一次不应再搬动任何文件、也不报错
	again, err := migrateLegacyScreenshots(oldRoot, newRoot)
	if err != nil || again != 0 {
		t.Fatalf("重复迁移应无操作: moved=%d err=%v", again, err)
	}
}

// 默认截图根目录：应用工作目录下的 screenshots/。
func TestDefaultScreenshotRootInWorkingDir(t *testing.T) {
	wd := t.TempDir()
	t.Chdir(wd)
	s := &ScreenshotService{DisableHotkey: true}
	root, err := s.screenshotRoot()
	if err != nil {
		t.Fatalf("取截图根目录失败: %v", err)
	}
	want, _ := filepath.Abs(filepath.Join(wd, "screenshots"))
	if !strings.EqualFold(root, filepath.Clean(want)) {
		t.Fatalf("截图根目录 = %q，期望 %q", root, want)
	}
}
