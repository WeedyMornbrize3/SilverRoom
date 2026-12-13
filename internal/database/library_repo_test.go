// internal/database/library_repo_test.go
//
// 游戏库仓储层的测试。为什么这些用例不可省：表是**惰性创建**的（启动时不建，
// 第一次读写才建），意味着「表还不存在」是一个经常出现的正常状态。用户明确提醒过
// 「使用表时可能会导致数据库异常」，所以这里重点覆盖：
//
//  1. 全新库里先**读**、先**删**（表尚不存在）不能报错；
//  2. 多个 goroutine 同时首次使用（并发 CREATE TABLE IF NOT EXISTS）不能炸；
//  3. 重复入库不会产生重复行，且不会把已下载的封面指针覆盖掉；
//  4. 来源（source）隔离：同一个编号在不同来源下是两条独立记录。
package database

import (
	"SilverRoom/internal/model"
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/services/sqlite"
)

// newTestService 起一个真实的临时库（不用 :memory:，因为要覆盖"文件里还没有表"的情形）。
func newTestService(t *testing.T) *SQLiteService {
	t.Helper()

	path := filepath.Join(t.TempDir(), "test.db")
	raw := sqlite.NewWithConfig(&sqlite.Config{DBSource: path})
	if err := raw.Open(); err != nil {
		t.Fatalf("打开测试数据库失败: %v", err)
	}
	t.Cleanup(func() {
		_ = raw.Close()
		// t.TempDir 会自动清理，这里只是显式忽略 close 错误
		_ = os.Remove(path)
	})

	return &SQLiteService{DB: raw}
}

// tableExists 直接查 sqlite_master，用来断言"表到底建没建"。
func tableExists(t *testing.T, s *SQLiteService, name string) bool {
	t.Helper()
	rows, err := s.Query(context.Background(),
		`SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?`, name)
	if err != nil {
		t.Fatalf("查询 sqlite_master 失败: %v", err)
	}
	return len(rows) > 0
}

func sampleWork() model.LibraryWork {
	return model.LibraryWork{
		Source:      SourceDLsite,
		WorkID:      "rj01721474", // 故意小写，验证入库前会归一化成大写
		Name:        "【简体中文版】エルフのパラダイス",
		Maker:       "青春×フェティシズム",
		MakerID:     "RG51931",
		Series:      "エルフシリーズ",
		SeriesID:    "SRI0001",
		WorkType:    "アドベンチャー",
		AgeRating:   "成人向け",
		ReleaseDate: "2025-10-31",
		CoverURL:    "https://img.dlsite.jp/main.jpg",
		SourceURL:   "https://www.dlsite.com/maniax/work/=/product_id/RJ01721474.html",
		RawJSON:     `{"id":"RJ01721474","name":"【简体中文版】エルフのパラダイス"}`,
		FetchedAt:   "2026-10-18T11:49:37+08:00",
	}
}

// 全新库第一次就「读」：表还不存在，必须平平静静返回"没有缓存"。
func TestFindLibraryWork_FirstReadCreatesTables(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	if tableExists(t, s, "library_works") {
		t.Fatal("前置条件失败：全新库里不该已经有 library_works")
	}

	work, err := s.FindLibraryWork(ctx, SourceDLsite, "RJ01721474")
	if err != nil {
		t.Fatalf("首次读取不该报错，实际: %v", err)
	}
	if work != nil {
		t.Fatalf("空库里不该查到记录，实际: %+v", work)
	}
	if !tableExists(t, s, "library_works") {
		t.Fatal("读一次之后应该已经把表建好")
	}
	if !tableExists(t, s, "library_cover_files") {
		t.Fatal("读一次之后封面记录表也该建好")
	}
}

// 全新库第一次就「列」：同样不能报错，返回空切片而不是 nil。
func TestListLibraryWorks_FirstList(t *testing.T) {
	s := newTestService(t)

	works, err := s.ListLibraryWorks(context.Background(), "")
	if err != nil {
		t.Fatalf("首次列表不该报错，实际: %v", err)
	}
	if works == nil {
		t.Fatal("应该返回空切片而不是 nil（前端会直接 .length）")
	}
	if len(works) != 0 {
		t.Fatalf("空库里不该有记录，实际 %d 条", len(works))
	}
}

// 全新库第一次就「删」：最容易被忽略的分支（DELETE 打在不存在的表上）。
func TestDeleteLibraryWork_FirstDelete(t *testing.T) {
	s := newTestService(t)

	if err := s.DeleteLibraryWork(context.Background(), SourceDLsite, "RJ01721474"); err != nil {
		t.Fatalf("首次删除不该报错，实际: %v", err)
	}
}

// 入库 → 读取：编号被归一化成大写，列值回来要对得上。
func TestUpsertAndFindLibraryWork(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	work := sampleWork()
	if err := s.UpsertLibraryWork(ctx, &work); err != nil {
		t.Fatalf("入库失败: %v", err)
	}

	got, err := s.FindLibraryWork(ctx, SourceDLsite, "RJ01721474")
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if got == nil {
		t.Fatal("入库后应该能查到")
	}
	if got.WorkID != "RJ01721474" {
		t.Errorf("work_id 应为大写，实际 %q", got.WorkID)
	}
	if got.Source != SourceDLsite {
		t.Errorf("source 应为 %q，实际 %q", SourceDLsite, got.Source)
	}
	if got.Name != work.Name || got.MakerID != work.MakerID {
		t.Errorf("字段没存对: %+v", got)
	}
	if got.RawJSON != work.RawJSON {
		t.Errorf("raw_json 应原样保留，实际 %q", got.RawJSON)
	}
	if got.CreatedAt.IsZero() {
		t.Error("created_at 应由数据库填上")
	}
}

// 重复入库：只更新不新增，且**不清掉**已下载的封面指针。
func TestUpsertLibraryWork_NoDuplicateAndKeepsCover(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	work := sampleWork()
	if err := s.UpsertLibraryWork(ctx, &work); err != nil {
		t.Fatalf("首次入库失败: %v", err)
	}

	cover := &model.CoverFile{
		Source:   SourceDLsite,
		WorkID:   "RJ01721474",
		Dir:      "covers",
		Path:     "covers/RJ01721474_cover.jpg",
		AbsPath:  `F:\Code\SilverRoom\covers\RJ01721474_cover.jpg`,
		Bytes:    12345,
		Suffix:   ".jpg",
		CoverURL: "https://img.dlsite.jp/main.jpg",
	}
	if err := s.RecordCoverFile(ctx, cover); err != nil {
		t.Fatalf("记录封面失败: %v", err)
	}

	// 再抓一次（模拟刷新缓存），名称变了
	work.Name = "改名了"
	if err := s.UpsertLibraryWork(ctx, &work); err != nil {
		t.Fatalf("二次入库失败: %v", err)
	}

	all, err := s.ListLibraryWorks(ctx, SourceDLsite)
	if err != nil {
		t.Fatalf("列表失败: %v", err)
	}
	if len(all) != 1 {
		t.Fatalf("同一作品重复入库应只有 1 行，实际 %d 行", len(all))
	}
	if all[0].Name != "改名了" {
		t.Errorf("名称应被更新，实际 %q", all[0].Name)
	}
	if all[0].CoverAbsPath != cover.AbsPath {
		t.Errorf("刷新元数据不该清掉封面指针，实际 %q", all[0].CoverAbsPath)
	}
}

// 来源隔离：同一编号在两个来源下是两条记录。
func TestLibraryWorks_SourceIsolation(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	dlsite := sampleWork()
	if err := s.UpsertLibraryWork(ctx, &dlsite); err != nil {
		t.Fatalf("dlsite 入库失败: %v", err)
	}

	other := sampleWork()
	other.Source = "steam" // 假装以后接了别的来源
	other.Name = "同一个编号，不同来源"
	if err := s.UpsertLibraryWork(ctx, &other); err != nil {
		t.Fatalf("steam 入库失败: %v", err)
	}

	all, err := s.ListLibraryWorks(ctx, "")
	if err != nil {
		t.Fatalf("列全部失败: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("两个来源应各留一行，实际 %d 行", len(all))
	}

	onlyDlsite, err := s.ListLibraryWorks(ctx, SourceDLsite)
	if err != nil {
		t.Fatalf("按来源列表失败: %v", err)
	}
	if len(onlyDlsite) != 1 || onlyDlsite[0].Name != dlsite.Name {
		t.Fatalf("按来源过滤结果不对: %+v", onlyDlsite)
	}

	if got, err := s.FindLibraryWork(ctx, "steam", "RJ01721474"); err != nil || got == nil {
		t.Fatalf("应能按来源查到 steam 那条，err=%v got=%+v", err, got)
	}
}

// 同一作品下载两次封面：下载记录两行，作品表的指针跟着最新那次走。
func TestRecordCoverFile_KeepsHistoryPointsToLatest(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	work := sampleWork()
	if err := s.UpsertLibraryWork(ctx, &work); err != nil {
		t.Fatalf("入库失败: %v", err)
	}

	first := &model.CoverFile{Source: SourceDLsite, WorkID: "RJ01721474", Dir: "covers",
		Path: "covers/RJ01721474_cover.jpg", AbsPath: `F:\a\RJ01721474_cover.jpg`, Bytes: 100, Suffix: ".jpg"}
	second := &model.CoverFile{Source: SourceDLsite, WorkID: "RJ01721474", Dir: "covers",
		Path: "covers/RJ01721474_cover-2.jpg", AbsPath: `F:\a\RJ01721474_cover-2.jpg`, Bytes: 200, Suffix: ".webp"}

	for _, cover := range []*model.CoverFile{first, second} {
		if err := s.RecordCoverFile(ctx, cover); err != nil {
			t.Fatalf("记录封面失败: %v", err)
		}
	}

	rows, err := s.Query(ctx, `SELECT COUNT(*) AS n FROM library_cover_files WHERE work_id = ?`, "RJ01721474")
	if err != nil {
		t.Fatalf("统计封面记录失败: %v", err)
	}
	if n := intOf(rows[0]["n"]); n != 2 {
		t.Fatalf("应留下 2 条下载记录，实际 %d", n)
	}

	got, err := s.FindLibraryWork(ctx, SourceDLsite, "RJ01721474")
	if err != nil || got == nil {
		t.Fatalf("查询作品失败: err=%v", err)
	}
	if got.CoverAbsPath != second.AbsPath {
		t.Errorf("指针应指向最新一次下载，实际 %q", got.CoverAbsPath)
	}
	if got.CoverBytes != 200 || got.CoverSuffix != ".webp" {
		t.Errorf("封面元信息应是最后一次的，实际 bytes=%d suffix=%q", got.CoverBytes, got.CoverSuffix)
	}
}

// 作品不在库里时下封面：只记下载记录，不该凭空造一条作品。
func TestRecordCoverFile_NoWorkRow(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	cover := &model.CoverFile{Source: SourceDLsite, WorkID: "RJ99999999", Dir: "covers",
		Path: "covers/RJ99999999_cover.jpg", AbsPath: `F:\a\RJ99999999_cover.jpg`, Bytes: 1, Suffix: ".jpg"}
	if err := s.RecordCoverFile(ctx, cover); err != nil {
		t.Fatalf("记录封面失败: %v", err)
	}

	if got, _ := s.FindLibraryWork(ctx, SourceDLsite, "RJ99999999"); got != nil {
		t.Fatalf("不该凭空造作品行，实际 %+v", got)
	}
}

// 空编号/空服务：一律当无操作，不能 panic。
func TestLibraryRepo_EmptyInputs(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	if got, err := s.FindLibraryWork(ctx, "", ""); err != nil || got != nil {
		t.Fatalf("空编号应返回 nil,nil，实际 got=%+v err=%v", got, err)
	}
	if err := s.UpsertLibraryWork(ctx, &model.LibraryWork{WorkID: "  "}); err == nil {
		t.Fatal("空 work_id 入库应报错（否则会写一行无用数据）")
	}
	if err := s.DeleteLibraryWork(ctx, SourceDLsite, ""); err == nil {
		t.Fatal("空 work_id 删除应报错")
	}

	var nilService *SQLiteService
	if got, err := nilService.FindLibraryWork(ctx, SourceDLsite, "RJ1"); err != nil || got != nil {
		t.Fatalf("nil 服务应安全返回，实际 got=%+v err=%v", got, err)
	}
	if works, err := nilService.ListLibraryWorks(ctx, ""); err != nil || works == nil {
		t.Fatalf("nil 服务列表应返回空切片，实际 err=%v", err)
	}
}

// 并发首次使用：多个 goroutine 同时撞上"表还没建"，CREATE TABLE IF NOT EXISTS
// 必须幂等且不互相报错（这是惰性建表最大的风险点）。
func TestLibraryRepo_ConcurrentFirstUse(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	const workers = 8
	var wg sync.WaitGroup
	errs := make(chan error, workers*2)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			// 故意先读（会触发建表），再写
			if _, err := s.FindLibraryWork(ctx, SourceDLsite, "RJ0000000"+string(rune('0'+idx))); err != nil {
				errs <- err
				return
			}
			work := sampleWork()
			work.WorkID = "RJ0000000" + string(rune('0'+idx))
			work.Name = "并发写入"
			if err := s.UpsertLibraryWork(ctx, &work); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		t.Fatalf("并发首用报错: %v", err)
	}

	all, err := s.ListLibraryWorks(ctx, SourceDLsite)
	if err != nil {
		t.Fatalf("列表失败: %v", err)
	}
	if len(all) != workers {
		t.Fatalf("应有 %d 条记录，实际 %d 条", workers, len(all))
	}
}

// ===== 游戏启动位置（library_works.game_path，与元数据同表） =====

// 全新库第一次就「读位置」：表还不存在，返回空串而不是报错。
func TestGetGamePath_FirstReadCreatesTables(t *testing.T) {
	s := newTestService(t)

	path, err := s.GetGamePath(context.Background(), SourceDLsite, "RJ01721474")
	if err != nil {
		t.Fatalf("首次读取不该报错，实际: %v", err)
	}
	if path != "" {
		t.Fatalf("空库里不该有位置记录，实际 %q", path)
	}
	if !tableExists(t, s, "library_works") {
		t.Fatal("读一次之后应该已经把游戏库表建好")
	}
}

// 位置写在同一行上：作品入库后设置 → 读得回来；重新刷新元数据不丢。
func TestSetGamePath_SameRowAsLibraryWork(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	work := sampleWork()
	if err := s.UpsertLibraryWork(ctx, &work); err != nil {
		t.Fatalf("准备作品失败: %v", err)
	}
	if err := s.SetGamePath(ctx, SourceDLsite, "rj01721474", `D:\Games\RJ01721474\game.exe`); err != nil {
		t.Fatalf("写入位置失败: %v", err)
	}

	got, err := s.FindLibraryWork(ctx, SourceDLsite, "RJ01721474")
	if err != nil || got == nil {
		t.Fatalf("读取作品失败: work=%+v err=%v", got, err)
	}
	if got.GamePath != `D:\Games\RJ01721474\game.exe` {
		t.Fatalf("位置应挂在作品行上，实际 %q", got.GamePath)
	}

	// 刷新元数据（名称变了）：位置不能被 Upsert 冲掉
	work.Name = "改名了"
	if err := s.UpsertLibraryWork(ctx, &work); err != nil {
		t.Fatalf("刷新元数据失败: %v", err)
	}
	got, err = s.FindLibraryWork(ctx, SourceDLsite, "RJ01721474")
	if err != nil || got == nil {
		t.Fatalf("刷新后读取失败: work=%+v err=%v", got, err)
	}
	if got.Name != "改名了" || got.GamePath != `D:\Games\RJ01721474\game.exe` {
		t.Fatalf("刷新后应为「新名字 + 原位置」，实际 name=%q gamePath=%q", got.Name, got.GamePath)
	}
}

// 作品不在库里时不许写位置（避免凭空造一条只有路径的空壳记录）。
func TestSetGamePath_RequiresLibraryWork(t *testing.T) {
	s := newTestService(t)

	if err := s.SetGamePath(context.Background(), SourceDLsite, "RJ01721474", `D:\game.exe`); err == nil {
		t.Fatal("没入库的作品不该能写位置")
	}
	if got, _ := s.FindLibraryWork(context.Background(), SourceDLsite, "RJ01721474"); got != nil {
		t.Fatalf("不该凭空造作品行，实际 %+v", got)
	}
}

// 老库文件（library_works 还没有 game_path / launch_mode 列）：读写前要自动补列。
func TestEnsureLibraryColumns_MigratesOldTable(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	// 手工建一张旧版结构的表（除 game_path 外的列都在，模拟 2026-11 之前的库文件）
	oldSchema := `CREATE TABLE library_works (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		source TEXT NOT NULL DEFAULT 'dlsite',
		work_id TEXT NOT NULL,
		name TEXT NOT NULL DEFAULT '',
		maker TEXT DEFAULT '',
		maker_id TEXT DEFAULT '',
		series TEXT DEFAULT '',
		series_id TEXT DEFAULT '',
		work_type TEXT DEFAULT '',
		age_rating TEXT DEFAULT '',
		release_date TEXT DEFAULT '',
		cover_url TEXT DEFAULT '',
		source_url TEXT DEFAULT '',
		raw_json TEXT NOT NULL DEFAULT '{}',
		fetched_at TEXT DEFAULT '',
		cover_dir TEXT DEFAULT '',
		cover_path TEXT DEFAULT '',
		cover_abs_path TEXT DEFAULT '',
		cover_bytes INTEGER DEFAULT 0,
		cover_suffix TEXT DEFAULT '',
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(source, work_id)
	)`
	if err := s.Execute(ctx, oldSchema); err != nil {
		t.Fatalf("建旧版表失败: %v", err)
	}

	// 触发迁移后写入一条作品，再读写位置
	work := sampleWork()
	if err := s.UpsertLibraryWork(ctx, &work); err != nil {
		t.Fatalf("旧库入库失败: %v", err)
	}
	if err := s.SetGamePath(ctx, SourceDLsite, work.WorkID, `D:\old\game.exe`); err != nil {
		t.Fatalf("旧库写位置失败（迁移没生效？）: %v", err)
	}
	got, err := s.GetGamePath(ctx, SourceDLsite, work.WorkID)
	if err != nil {
		t.Fatalf("旧库读位置失败: %v", err)
	}
	if got != `D:\old\game.exe` {
		t.Fatalf("旧库迁移后位置不对，实际 %q", got)
	}

	// 启动方式是 2026-11-23 新增的列：旧库同样要在读写前补上
	if err := s.SetLaunchMode(ctx, SourceDLsite, work.WorkID, LaunchModeSteam); err != nil {
		t.Fatalf("旧库写启动方式失败（迁移没生效？）: %v", err)
	}
	mode, err := s.GetLaunchMode(ctx, SourceDLsite, work.WorkID)
	if err != nil {
		t.Fatalf("旧库读启动方式失败: %v", err)
	}
	if mode != LaunchModeSteam {
		t.Fatalf("旧库迁移后启动方式不对，实际 %q", mode)
	}
}

// ===== 启动方式（library_works.launch_mode，与元数据 / 位置同表） =====

// 启动方式写在同一行上：重新抓取元数据不能把它冲掉；非法值直接报错。
func TestLaunchMode_SameRowAsLibraryWork(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	work := sampleWork()
	if err := s.UpsertLibraryWork(ctx, &work); err != nil {
		t.Fatalf("准备作品失败: %v", err)
	}

	// 没选过时读出来是空串（不是错误），由调用方按来源取默认值
	if mode, err := s.GetLaunchMode(ctx, SourceDLsite, work.WorkID); err != nil || mode != "" {
		t.Fatalf("没选过时应是空串 + nil，实际 mode=%q err=%v", mode, err)
	}

	if err := s.SetLaunchMode(ctx, SourceDLsite, work.WorkID, LaunchModeSteam); err != nil {
		t.Fatalf("写入启动方式失败: %v", err)
	}
	got, err := s.FindLibraryWork(ctx, SourceDLsite, work.WorkID)
	if err != nil || got == nil {
		t.Fatalf("读取作品失败: work=%+v err=%v", got, err)
	}
	if got.LaunchMode != LaunchModeSteam {
		t.Fatalf("启动方式应挂在作品行上，实际 %q", got.LaunchMode)
	}

	// 刷新元数据（名称变了）：启动方式不能被 Upsert 冲掉
	work.Name = "改名了"
	if err := s.UpsertLibraryWork(ctx, &work); err != nil {
		t.Fatalf("刷新元数据失败: %v", err)
	}
	got, err = s.FindLibraryWork(ctx, SourceDLsite, work.WorkID)
	if err != nil || got == nil {
		t.Fatalf("刷新后读取失败: work=%+v err=%v", got, err)
	}
	if got.Name != "改名了" || got.LaunchMode != LaunchModeSteam {
		t.Fatalf("刷新后应为「新名字 + 原启动方式」，实际 name=%q launchMode=%q", got.Name, got.LaunchMode)
	}

	// 非法启动方式直接报错，不静默写成别的值
	if err := s.SetLaunchMode(ctx, SourceDLsite, work.WorkID, "bogus"); err == nil {
		t.Fatal("非法启动方式应该报错")
	}
}

// 作品不在库里时不许写启动方式（与 SetGamePath 同一条约束）。
func TestSetLaunchMode_RequiresLibraryWork(t *testing.T) {
	s := newTestService(t)
	if err := s.SetLaunchMode(context.Background(), SourceDLsite, "RJ01721474", LaunchModeExe); err == nil {
		t.Fatal("没入库的作品不该能写启动方式")
	}
	if got, _ := s.FindLibraryWork(context.Background(), SourceDLsite, "RJ01721474"); got != nil {
		t.Fatalf("不该凭空造作品行，实际 %+v", got)
	}
}

// ===== 游玩状态（library_works.play_status，2026-12-03） =====

// 默认值：入库时不指定状态就是「想玩」（用户要求「必须选一个」）。
func TestPlayStatus_DefaultsToWishlist(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	work := sampleWork()
	if err := s.UpsertLibraryWork(ctx, &work); err != nil {
		t.Fatalf("准备作品失败: %v", err)
	}

	got, err := s.GetPlayStatus(ctx, SourceDLsite, work.WorkID)
	if err != nil {
		t.Fatalf("读取游玩状态失败: %v", err)
	}
	if got != PlayStatusWishlist {
		t.Fatalf("入库默认状态应是 %q，实际 %q", PlayStatusWishlist, got)
	}

	// 不在库里的作品读出来也是默认值，不报错（前端按"未入库不显示胶囊"自己挡）
	if got, err := s.GetPlayStatus(ctx, SourceDLsite, "RJ99999999"); err != nil || got != PlayStatusWishlist {
		t.Fatalf("未入库作品应返回默认值 + nil，实际 %q / %v", got, err)
	}
}

// 写状态挂在作品行上：重新抓取元数据不能冲掉它；非法值归一化成「想玩」。
func TestPlayStatus_SameRowAsLibraryWork(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	work := sampleWork()
	if err := s.UpsertLibraryWork(ctx, &work); err != nil {
		t.Fatalf("准备作品失败: %v", err)
	}

	saved, err := s.SetPlayStatus(ctx, SourceDLsite, work.WorkID, PlayStatusPlaying)
	if err != nil {
		t.Fatalf("写入游玩状态失败: %v", err)
	}
	if saved != PlayStatusPlaying {
		t.Fatalf("写入后应回 %q，实际 %q", PlayStatusPlaying, saved)
	}
	row, err := s.FindLibraryWork(ctx, SourceDLsite, work.WorkID)
	if err != nil || row == nil {
		t.Fatalf("读取作品失败: row=%+v err=%v", row, err)
	}
	if row.PlayStatus != PlayStatusPlaying {
		t.Fatalf("游玩状态应挂在作品行上，实际 %q", row.PlayStatus)
	}

	// 刷新元数据（名称变了）：状态不能被 Upsert 冲回默认值
	work.Name = "改名了"
	if err := s.UpsertLibraryWork(ctx, &work); err != nil {
		t.Fatalf("刷新元数据失败: %v", err)
	}
	row, _ = s.FindLibraryWork(ctx, SourceDLsite, work.WorkID)
	if row.Name != "改名了" || row.PlayStatus != PlayStatusPlaying {
		t.Fatalf("刷新后应为「新名字 + 原状态」，实际 name=%q playStatus=%q", row.Name, row.PlayStatus)
	}

	// 非法取值不报错，落到默认值（"必须选一个"的语义）
	saved, err = s.SetPlayStatus(ctx, SourceDLsite, work.WorkID, "bogus")
	if err != nil {
		t.Fatalf("非法状态不该报错: %v", err)
	}
	if saved != PlayStatusWishlist {
		t.Fatalf("非法状态应归一化成 %q，实际 %q", PlayStatusWishlist, saved)
	}
}

// 作品不在库里时不许写状态（与 SetGamePath / SetLaunchMode 同一条约束）。
func TestSetPlayStatus_RequiresLibraryWork(t *testing.T) {
	s := newTestService(t)
	if _, err := s.SetPlayStatus(context.Background(), SourceDLsite, "RJ01721474", PlayStatusFinished); err == nil {
		t.Fatal("没入库的作品不该能写游玩状态")
	}
	if got, _ := s.FindLibraryWork(context.Background(), SourceDLsite, "RJ01721474"); got != nil {
		t.Fatalf("不该凭空造作品行，实际 %+v", got)
	}
}

// 别名与大小写：前端/旧数据可能写 "Playing" / "done" / "want" 这类值。
func TestNormalizePlayStatus(t *testing.T) {
	cases := map[string]string{
		"":           PlayStatusWishlist,
		"  ":         PlayStatusWishlist,
		"wishlist":   PlayStatusWishlist,
		"WANT":       PlayStatusWishlist,
		"Playing":    PlayStatusPlaying,
		"inprogress": PlayStatusPlaying,
		"done":       PlayStatusFinished,
		"played":     PlayStatusFinished,
		"hold":       PlayStatusOnHold,
		"paused":     PlayStatusOnHold,
		"drop":       PlayStatusDropped,
		"abandoned":  PlayStatusDropped,
		"不认识的":       PlayStatusWishlist,
	}
	for input, want := range cases {
		if got := NormalizePlayStatus(input); got != want {
			t.Errorf("NormalizePlayStatus(%q) = %q，期望 %q", input, got, want)
		}
	}
}

// 旧库文件（还没有 play_status 列）要能补列，且老记录读出来是「想玩」。
func TestEnsureLibraryColumns_MigratesPlayStatus(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	// 旧版结构：除 play_status 外的列都在（模拟 2026-12-03 之前的库文件）
	oldSchema := `CREATE TABLE library_works (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		source TEXT NOT NULL DEFAULT 'dlsite',
		work_id TEXT NOT NULL,
		name TEXT NOT NULL DEFAULT '',
		maker TEXT DEFAULT '',
		maker_id TEXT DEFAULT '',
		series TEXT DEFAULT '',
		series_id TEXT DEFAULT '',
		work_type TEXT DEFAULT '',
		age_rating TEXT DEFAULT '',
		release_date TEXT DEFAULT '',
		cover_url TEXT DEFAULT '',
		source_url TEXT DEFAULT '',
		raw_json TEXT NOT NULL DEFAULT '{}',
		fetched_at TEXT DEFAULT '',
		cover_dir TEXT DEFAULT '',
		cover_path TEXT DEFAULT '',
		cover_abs_path TEXT DEFAULT '',
		cover_bytes INTEGER DEFAULT 0,
		cover_suffix TEXT DEFAULT '',
		game_path TEXT DEFAULT '',
		launch_mode TEXT DEFAULT '',
		hero_dir TEXT DEFAULT '',
		hero_path TEXT DEFAULT '',
		hero_abs_path TEXT DEFAULT '',
		hero_bytes INTEGER DEFAULT 0,
		hero_suffix TEXT DEFAULT '',
		hero_url TEXT DEFAULT '',
		quit_game_time_stamp DATETIME DEFAULT '',
		last_launch_at DATETIME DEFAULT '',
		play_time_total_seconds INTEGER DEFAULT 0,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(source, work_id)
	)`
	if err := s.Execute(ctx, oldSchema); err != nil {
		t.Fatalf("建旧版表失败: %v", err)
	}
	if err := s.Execute(ctx,
		`INSERT INTO library_works (source, work_id, name, raw_json) VALUES (?, ?, ?, ?)`,
		SourceDLsite, "RJ01721474", "老作品", `{"id":"RJ01721474","name":"老作品"}`); err != nil {
		t.Fatalf("插入老记录失败: %v", err)
	}

	got, err := s.GetPlayStatus(ctx, SourceDLsite, "RJ01721474")
	if err != nil {
		t.Fatalf("旧库读状态失败（迁移没生效？）: %v", err)
	}
	if got != PlayStatusWishlist {
		t.Fatalf("旧库老记录应读成 %q，实际 %q", PlayStatusWishlist, got)
	}
	if _, err := s.SetPlayStatus(ctx, SourceDLsite, "RJ01721474", PlayStatusFinished); err != nil {
		t.Fatalf("旧库写状态失败: %v", err)
	}
}

// ===== 网上评分的本地自然日节流列（library_works.web_rating_checked_day）=====
//
// 这一列是 2026-12-10 为保证「Steam 好评率同一自然日只成功查一次」而加的：
// 存「上次成功查到好评率的本地日期」。
//
// 为什么两件事都要测：
//  1. 旧库迁移 —— 老库文件里根本没有这一列，而 ensureLibraryTables 只在读写前
//     补列一次；补不出来就等于节流对老用户完全失效（每次刷新都打 GetItems）。
//  2. Upsert 的覆盖语义 —— web_rating 有「只有新值 > 0 才覆盖」的 CASE 保护，
//     新列必须沿用同一条思路（空日期不能把库里的日期冲掉），否则一次用旧
//     raw_json 的重新入库就把「今天已经查过」抹掉了。

// 旧库（还没有 web_rating_checked_day）要先能补列，补完能写能读。
func TestEnsureLibraryColumns_MigratesWebRatingCheckedDay(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	// 旧版结构：有评分三列、但没有 web_rating_checked_day（模拟 2026-12-10 之前的库）
	oldSchema := `CREATE TABLE library_works (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		source TEXT NOT NULL DEFAULT 'dlsite',
		work_id TEXT NOT NULL,
		name TEXT NOT NULL DEFAULT '',
		maker TEXT DEFAULT '',
		maker_id TEXT DEFAULT '',
		series TEXT DEFAULT '',
		series_id TEXT DEFAULT '',
		work_type TEXT DEFAULT '',
		age_rating TEXT DEFAULT '',
		release_date TEXT DEFAULT '',
		cover_url TEXT DEFAULT '',
		source_url TEXT DEFAULT '',
		raw_json TEXT NOT NULL DEFAULT '{}',
		fetched_at TEXT DEFAULT '',
		cover_dir TEXT DEFAULT '',
		cover_path TEXT DEFAULT '',
		cover_abs_path TEXT DEFAULT '',
		cover_bytes INTEGER DEFAULT 0,
		cover_suffix TEXT DEFAULT '',
		game_path TEXT DEFAULT '',
		launch_mode TEXT DEFAULT '',
		play_status TEXT DEFAULT 'wishlist',
		hero_dir TEXT DEFAULT '',
		hero_path TEXT DEFAULT '',
		hero_abs_path TEXT DEFAULT '',
		hero_bytes INTEGER DEFAULT 0,
		hero_suffix TEXT DEFAULT '',
		hero_url TEXT DEFAULT '',
		quit_game_time_stamp DATETIME DEFAULT '',
		last_launch_at DATETIME DEFAULT '',
		play_time_total_seconds INTEGER DEFAULT 0,
		web_rating REAL DEFAULT 0,
		web_rating_count INTEGER DEFAULT 0,
		user_rating REAL DEFAULT 0,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(source, work_id)
	)`
	if err := s.Execute(ctx, oldSchema); err != nil {
		t.Fatalf("建旧版表失败: %v", err)
	}
	if err := s.Execute(ctx,
		`INSERT INTO library_works (source, work_id, name, raw_json) VALUES (?, ?, ?, ?)`,
		SourceDLsite, "RJ01721474", "老作品", `{"id":"RJ01721474","name":"老作品"}`); err != nil {
		t.Fatalf("插入老记录失败: %v", err)
	}

	// 老记录读出来应该是空串（= 从没成功查过），不能报错
	day, err := s.GetWebRatingCheckedDay(ctx, SourceDLsite, "RJ01721474")
	if err != nil {
		t.Fatalf("旧库读查询日期失败（迁移没生效？）: %v", err)
	}
	if day != "" {
		t.Fatalf("老记录不该有查询日期，实际 %q", day)
	}

	// 写进去再读回来
	if err := s.SetWebRatingCheckedDay(ctx, SourceDLsite, "RJ01721474", "2026-12-10"); err != nil {
		t.Fatalf("旧库写查询日期失败（迁移没生效？）: %v", err)
	}
	day, err = s.GetWebRatingCheckedDay(ctx, SourceDLsite, "RJ01721474")
	if err != nil {
		t.Fatalf("旧库回读查询日期失败: %v", err)
	}
	if day != "2026-12-10" {
		t.Fatalf("查询日期应为 2026-12-10，实际 %q", day)
	}

	// 整行读出也要带上这一列（workColumns 末尾追加，读的是同一份列序）
	got, err := s.FindLibraryWork(ctx, SourceDLsite, "RJ01721474")
	if err != nil || got == nil {
		t.Fatalf("旧库整行读取失败: %v", err)
	}
	if got.WebRatingCheckedDay != "2026-12-10" {
		t.Fatalf("FindLibraryWork 应带出查询日期，实际 %q", got.WebRatingCheckedDay)
	}
	if got.Name != "老作品" {
		t.Fatalf("补列后其它字段不该串位，name 实际 %q", got.Name)
	}
}

// 查询日期在 Upsert 里的覆盖语义：空日期保旧值，非空日期才覆盖；
// 同时确认新列没有破坏 web_rating 的 CASE 保护（> 0 才覆盖）。
func TestUpsertLibraryWork_WebRatingCheckedDaySemantics(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	work := sampleWork()
	work.WebRating = 4.6
	work.WebRatingCount = 320
	work.WebRatingCheckedDay = "2026-12-10"
	if err := s.UpsertLibraryWork(ctx, &work); err != nil {
		t.Fatalf("首次入库失败: %v", err)
	}
	if day, _ := s.GetWebRatingCheckedDay(ctx, SourceDLsite, work.WorkID); day != "2026-12-10" {
		t.Fatalf("入库应写入查询日期，实际 %q", day)
	}

	// 第二次入库（比如重新抓取时被闸门挡住，没带上日期、也没抓到评分）：
	// 日期与评分都应该保住旧值
	again := sampleWork()
	again.WebRating = 0
	again.WebRatingCount = 0
	again.WebRatingCheckedDay = ""
	if err := s.UpsertLibraryWork(ctx, &again); err != nil {
		t.Fatalf("重新入库失败: %v", err)
	}
	got, err := s.FindLibraryWork(ctx, SourceDLsite, work.WorkID)
	if err != nil || got == nil {
		t.Fatalf("回读失败: %v", err)
	}
	if got.WebRatingCheckedDay != "2026-12-10" {
		t.Fatalf("空日期不该冲掉库里已记的日期，实际 %q", got.WebRatingCheckedDay)
	}
	if got.WebRating != 4.6 || got.WebRatingCount != 320 {
		t.Fatalf("评分 CASE 保护被破坏: %+v", got)
	}

	// 第三天抓到新日期：覆盖
	third := sampleWork()
	third.WebRating = 4.8
	third.WebRatingCount = 400
	third.WebRatingCheckedDay = "2026-12-11"
	if err := s.UpsertLibraryWork(ctx, &third); err != nil {
		t.Fatalf("第三次入库失败: %v", err)
	}
	got, _ = s.FindLibraryWork(ctx, SourceDLsite, work.WorkID)
	if got == nil || got.WebRatingCheckedDay != "2026-12-11" {
		t.Fatalf("新日期应该覆盖旧值，实际 %+v", got)
	}
	if got.WebRating != 4.8 || got.WebRatingCount != 400 {
		t.Fatalf("新评分应覆盖旧值: %+v", got)
	}
}

// 作品不在库里时读写这一列都不该报错（Fetch 是只读路径，没入库什么都不写）。
func TestWebRatingCheckedDay_MissingWorkIsNoop(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	if err := s.SetWebRatingCheckedDay(ctx, SourceSteam, "1229490", "2026-12-10"); err != nil {
		t.Fatalf("给不在库里的作品写日期不该报错，实际: %v", err)
	}
	day, err := s.GetWebRatingCheckedDay(ctx, SourceSteam, "1229490")
	if err != nil {
		t.Fatalf("读不在库里的作品不该报错，实际: %v", err)
	}
	if day != "" {
		t.Fatalf("不该凭空造出记录，实际读到 %q", day)
	}
}
