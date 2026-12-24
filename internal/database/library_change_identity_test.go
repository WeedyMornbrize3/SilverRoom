// internal/database/library_change_identity_test.go
//
// ChangeLibraryWorkIdentity 的改键测试：元数据列换成新源结果、子表迁到新键、用户数据列保持原值、目标键冲突时拒绝。

package database

import (
	"context"
	"testing"

	"SilverRoom/internal/model"
)

// TestChangeLibraryWorkIdentity 锁住改键行为：
// 元数据列换成新源结果 + 子表一起迁到新键 + 用户数据列保持原值。
func TestChangeLibraryWorkIdentity(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	if err := s.UpsertLibraryWork(ctx, &model.LibraryWork{
		Source: SourceSteam, WorkID: "1229490", Name: "旧作品", Maker: "旧开发商",
		RawJSON: `{"id":"1229490","name":"旧作品"}`, WebRating: 4.5, WebRatingCount: 100,
	}); err != nil {
		t.Fatalf("准备旧记录失败: %v", err)
	}
	oldRow, err := s.FindLibraryWork(ctx, SourceSteam, "1229490")
	if err != nil || oldRow == nil {
		t.Fatalf("读取旧记录失败: %v", err)
	}
	// 直接写入用户数据列（模拟已有游玩记录 / 我的评分 / 封面 / 游戏位置 / 启动方式 / 状态）
	if _, err := s.SetUserRating(ctx, SourceSteam, "1229490", 4.5); err != nil {
		t.Fatalf("写用户评分失败: %v", err)
	}
	if err := s.SetMonitorPath(ctx, SourceSteam, "1229490", `D:\Games\ultrakill.exe`); err != nil {
		t.Fatalf("写游戏路径失败: %v", err)
	}
	if err := s.SetLaunchMode(ctx, SourceSteam, "1229490", LaunchModeSteam); err != nil {
		t.Fatalf("写启动方式失败: %v", err)
	}
	if _, err := s.SetPlayStatus(ctx, SourceSteam, "1229490", PlayStatusPlaying); err != nil {
		t.Fatalf("写游玩状态失败: %v", err)
	}
	if err := s.SetSetting(ctx, "ui.theme", "{}"); err != nil {
		t.Fatalf("准备设置表失败: %v", err)
	}
	// 子表数据：封面记录、游玩日桶、游玩会话、用户标签 / 标签编辑标记
	if err := s.Execute(ctx, `INSERT INTO library_cover_files (source, work_id, dir, path, abs_path, bytes, suffix)
		VALUES ('steam','1229490','covers','a.webp','D:\covers\a.webp',10,'.webp')`); err != nil {
		t.Fatalf("准备封面记录失败: %v", err)
	}
	if err := s.Execute(ctx, `UPDATE library_works SET cover_dir='covers', cover_path='a.webp',
		cover_abs_path='D:\covers\a.webp', cover_bytes=10, cover_suffix='.webp'
		WHERE source='steam' AND work_id='1229490'`); err != nil {
		t.Fatalf("准备封面指针失败: %v", err)
	}
	if err := s.Execute(ctx, `INSERT INTO work_play_time (source, work_id, day, seconds)
		VALUES ('steam','1229490','2026-12-19',3600)`); err != nil {
		t.Fatalf("准备游玩日桶失败: %v", err)
	}
	if err := s.Execute(ctx, `INSERT INTO work_play_sessions (source, work_id, started_at, ended_at, seconds)
		VALUES ('steam','1229490','2026-12-19T20:00:00+08:00','2026-12-19T21:00:00+08:00',3600)`); err != nil {
		t.Fatalf("准备游玩会话失败: %v", err)
	}
	if err := s.SaveWorkTags(ctx, SourceSteam, "1229490", []string{"我的标签"}); err != nil {
		t.Fatalf("准备用户标签失败: %v", err)
	}

	// 改键：steam/1229490 → vndb/V17，元数据列换成新值
	next := &model.LibraryWork{
		Source: SourceVNDB, WorkID: "V17", Name: "新作品", Maker: "新开发商",
		RawJSON: `{"id":"V17","name":"新作品","maker":"新开发商"}`, WebRating: 4.2, WebRatingCount: 300,
	}
	if err := s.ChangeLibraryWorkIdentity(ctx, SourceSteam, "1229490", SourceVNDB, "V17", next); err != nil {
		t.Fatalf("ChangeLibraryWorkIdentity 失败: %v", err)
	}

	// 旧键不应再有记录
	if old, _ := s.FindLibraryWork(ctx, SourceSteam, "1229490"); old != nil {
		t.Errorf("旧键记录仍存在: %+v", old)
	}
	row, err := s.FindLibraryWork(ctx, SourceVNDB, "V17")
	if err != nil || row == nil {
		t.Fatalf("新键记录不存在: %v", err)
	}
	// 元数据换成新值
	if row.Name != "新作品" || row.Maker != "新开发商" || row.RawJSON != next.RawJSON {
		t.Errorf("元数据未替换: %+v", row)
	}
	// 用户数据保留
	if row.UserRating != 4.5 {
		t.Errorf("user_rating 应保留 4.5，实际 %v", row.UserRating)
	}
	if row.MonitorPath != `D:\Games\ultrakill.exe` || row.LaunchMode != LaunchModeSteam {
		t.Errorf("游戏位置/启动方式未保留: monitorPath=%q launchMode=%q", row.MonitorPath, row.LaunchMode)
	}
	if row.PlayStatus != PlayStatusPlaying {
		t.Errorf("play_status 应保留 playing，实际 %q", row.PlayStatus)
	}
	if row.CoverAbsPath != `D:\covers\a.webp` || row.CoverPath != "a.webp" {
		t.Errorf("封面指针被冲掉: %q / %q", row.CoverAbsPath, row.CoverPath)
	}
	// 子表迁移
	for _, table := range []string{"library_cover_files", "work_play_time", "work_play_sessions", "work_tags"} {
		rows, err := s.Query(ctx, `SELECT COUNT(*) AS c FROM `+table+` WHERE source = 'vndb' AND work_id = 'V17'`)
		if err != nil || len(rows) == 0 || intOf(rows[0]["c"]) == 0 {
			t.Errorf("%s 未迁移到新键: %v %v", table, rows, err)
		}
		oldRows, _ := s.Query(ctx, `SELECT COUNT(*) AS c FROM `+table+` WHERE source = 'steam' AND work_id = '1229490'`)
		if len(oldRows) > 0 && intOf(oldRows[0]["c"]) != 0 {
			t.Errorf("%s 仍残留旧键数据", table)
		}
	}
	// 目标键冲突时拒绝
	if err := s.UpsertLibraryWork(ctx, &model.LibraryWork{Source: SourceDLsite, WorkID: "RJ00000001", Name: "目标"}); err != nil {
		t.Fatalf("准备目标记录失败: %v", err)
	}
	if err := s.ChangeLibraryWorkIdentity(ctx, SourceVNDB, "V17", SourceDLsite, "RJ00000001", next); err == nil {
		t.Error("目标键已存在时应返回错误")
	}
}
