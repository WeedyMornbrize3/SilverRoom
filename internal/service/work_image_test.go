// internal/service/work_image_test.go
//
// 「用户自己换封面 / hero 大图」的两条路径（2026-12-13 用户需求①）。
//
// 为什么必须测：这两条路径的差别全在**文件系统副作用**上，而且都会静默写对库、
// 静默删错文件：
//   - 指针模式（copyInto=false）**绝不能**复制、更不能删用户的原图 —— 删错了是数据损坏，
//     界面上看不出来（图还在、只是下次打不开）；
//   - 复制模式必须把同一作品在 covers/ 里的旧图删掉，但**只能删 covers/ 里的**，
//     外部指针指向的原图必须留着。
//
// 用真实临时目录 + 真实临时库（与 library_remove_test.go / hero_image_test.go 同一套），
// 不 mock 文件系统 —— 要验证的正是"文件到底还在不在"。
package service

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"SilverRoom/internal/database"
	"SilverRoom/internal/model"
)

// seedImageWork 造一条已入库的作品（换图只对已入库的作品生效）。
func seedImageWork(t *testing.T, db *database.SQLiteService, workID string) {
	t.Helper()
	if err := db.UpsertLibraryWork(context.Background(), &model.LibraryWork{
		Source:  database.SourceDLsite,
		WorkID:  workID,
		Name:    "测试作品",
		RawJSON: `{"id":"` + workID + `","name":"测试作品"}`,
	}); err != nil {
		t.Fatalf("准备作品失败: %v", err)
	}
}

// writeSampleImage 在 dir 下写一张真实的 JPEG（校验走文件头，不能用假字节），返回绝对路径。
func writeSampleImage(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, tinyJPEG(t), 0o644); err != nil {
		t.Fatalf("写测试图片失败: %v", err)
	}
	return path
}

// mustDataURL 断言返回的一定是能直接喂给 <img> 的 data URL。
func mustDataURL(t *testing.T, value any, wantMime string) string {
	t.Helper()
	text, ok := value.(string)
	if !ok || text == "" {
		t.Fatalf("应返回 data URL，实际 %#v", value)
	}
	prefix := "data:" + wantMime + ";base64,"
	if !strings.HasPrefix(text, prefix) {
		t.Fatalf("data URL 前缀应为 %q，实际 %q", prefix, text[:minInt(len(text), 40)])
	}
	return text
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// 指针模式：不复制、不动用户原图，库里三个路径列都指向那张外部图。
func TestSetWorkImage_CoverPointerOnly(t *testing.T) {
	t.Chdir(t.TempDir()) // covers/ 落在临时目录，不污染仓库

	db := newTestDB(t)
	svc := &LibraryService{DB: db}
	ctx := context.Background()
	const workID = "RJ01234567"
	seedImageWork(t, db, workID)

	// 用户自己的图片放在一个"外面"的目录里
	externalDir := t.TempDir()
	source := writeSampleImage(t, externalDir, "my-cover.jpg")

	result, err := svc.SetWorkImage(ctx, WorkImageRequest{
		WorkID:   workID,
		Source:   database.SourceDLsite,
		Kind:     imageKindCover,
		AbsPath:  source,
		CopyInto: false,
	})
	if err != nil {
		t.Fatalf("设封面（只记路径）失败: %v", err)
	}

	// ① 没有往 covers/ 里复制任何东西
	coversDir := svc.ensureMeta().CoversDir()
	if entries, err := os.ReadDir(coversDir); err == nil && len(entries) != 0 {
		t.Fatalf("指针模式不该往 covers/ 写文件，实际 %d 个", len(entries))
	}

	// ② 库里的指针就是这张外部图（绝对路径），大小/后缀按真实内容算
	row, err := db.FindLibraryWork(ctx, database.SourceDLsite, workID)
	if err != nil || row == nil {
		t.Fatalf("读作品失败: %v", err)
	}
	if row.CoverAbsPath != source {
		t.Fatalf("cover_abs_path 应等于用户选的文件 %q，实际 %q", source, row.CoverAbsPath)
	}
	if row.CoverSuffix != ".jpg" || row.CoverBytes != int64(len(tinyJPEG(t))) {
		t.Fatalf("cover 后缀/大小不对: suffix=%q bytes=%d", row.CoverSuffix, row.CoverBytes)
	}
	if !strings.HasPrefix(row.CoverPath, filepath.Base(externalDir)+"/") {
		t.Fatalf("cover_path 应以所在文件夹名开头，实际 %q", row.CoverPath)
	}

	// ③ 用户原图必须原地未动
	if _, err := os.Stat(source); err != nil {
		t.Fatalf("用户原图不该被移动/删除: %v", err)
	}

	// ④ 返回值里有新指针 + 立即能显示的 data URL
	mustDataURL(t, result["coverDataUrl"], "image/jpeg")
	if result["copied"] != false || result["coverAbsPath"] != source {
		t.Fatalf("返回的指针字段不对: %+v", result)
	}

	// ⑤ CoverDataURL（页面读封面的唯一入口）现在读的就是这张外部图
	url, err := svc.CoverDataURL(ctx, workID, database.SourceDLsite)
	if err != nil || url == "" {
		t.Fatalf("换图后应能读到封面: url=%q err=%v", url, err)
	}
}

// 复制模式：复制进 covers/ 用规范文件名，并把同一作品的旧封面删掉 ——
// 但**上一张是外部指针时，那张外部原图必须留着**。
func TestSetWorkImage_CoverCopyIntoReplacesOldFiles(t *testing.T) {
	t.Chdir(t.TempDir())

	db := newTestDB(t)
	svc := &LibraryService{DB: db}
	ctx := context.Background()
	const workID = "RJ01234567"
	seedImageWork(t, db, workID)

	// 先设一张外部指针封面（模拟"上一张是用户自己那张图"）
	externalDir := t.TempDir()
	externalImage := writeSampleImage(t, externalDir, "old-external.jpg")
	if _, err := svc.SetWorkImage(ctx, WorkImageRequest{
		WorkID: workID, Source: database.SourceDLsite, Kind: imageKindCover,
		AbsPath: externalImage, CopyInto: false,
	}); err != nil {
		t.Fatalf("先设外部指针封面失败: %v", err)
	}

	// 再在 covers/ 里放一张"下载来的旧封面"（有下载记录的），确认复制模式会把它删掉
	coversDir := svc.ensureMeta().CoversDir()
	if err := os.MkdirAll(coversDir, 0o755); err != nil {
		t.Fatalf("建 covers 目录失败: %v", err)
	}
	staleCover := filepath.Join(coversDir, workID+"_cover-2.webp")
	if err := os.WriteFile(staleCover, []byte("stale"), 0o644); err != nil {
		t.Fatalf("写旧封面失败: %v", err)
	}
	if err := db.RecordCoverFile(ctx, &model.CoverFile{
		Source: database.SourceDLsite, WorkID: workID,
		Dir: "covers", Path: "covers/" + filepath.Base(staleCover),
		AbsPath: staleCover, Bytes: 5, Suffix: ".webp",
	}); err != nil {
		t.Fatalf("记录旧封面失败: %v", err)
	}

	// 现在复制一张新图进 covers/
	pickedDir := t.TempDir()
	picked := writeSampleImage(t, pickedDir, "new-cover.jpg")
	result, err := svc.SetWorkImage(ctx, WorkImageRequest{
		WorkID: workID, Source: database.SourceDLsite, Kind: imageKindCover,
		AbsPath: picked, CopyInto: true,
	})
	if err != nil {
		t.Fatalf("设封面（复制进 covers）失败: %v", err)
	}

	// ① 新文件按规范命名落在 covers/ 里，内容就是那张图
	want, _ := filepath.Abs(filepath.Join(coversDir, workID+"_cover.jpg"))
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("新封面应落在 %s: %v", want, err)
	}
	if result["coverAbsPath"] != want || result["copied"] != true {
		t.Fatalf("返回的指针字段不对: %+v", result)
	}
	data, err := os.ReadFile(want)
	if err != nil || len(data) != len(tinyJPEG(t)) {
		t.Fatalf("新封面内容不对: len=%d err=%v", len(data), err)
	}

	// ② covers/ 里的旧封面被删掉
	if _, err := os.Stat(staleCover); !os.IsNotExist(err) {
		t.Fatalf("covers/ 里的旧封面应被删除: %v", err)
	}
	// ③ 用户的外部原图**不能**被删（这是最容易写错的一条）
	if _, err := os.Stat(externalImage); err != nil {
		t.Fatalf("外部原图不该被删除: %v", err)
	}

	// ④ 库指针指向新文件
	row, err := db.FindLibraryWork(ctx, database.SourceDLsite, workID)
	if err != nil || row == nil {
		t.Fatalf("读作品失败: %v", err)
	}
	if row.CoverAbsPath != want || row.CoverDir != "covers" || row.CoverSuffix != ".jpg" {
		t.Fatalf("库里的封面指针不对: %+v", row)
	}
}

// hero 两条路径：指针模式写 external: 标记、复制模式用 hero_<来源>_<编号> 命名并留库指针。
func TestSetWorkImage_HeroPointerAndCopy(t *testing.T) {
	t.Chdir(t.TempDir())

	db := newTestDB(t)
	svc := &LibraryService{DB: db}
	ctx := context.Background()
	const workID = "RJ07654321"
	seedImageWork(t, db, workID)

	// ① 指针模式
	externalDir := t.TempDir()
	externalImage := writeSampleImage(t, externalDir, "my-hero.jpg")
	result, err := svc.SetWorkImage(ctx, WorkImageRequest{
		WorkID: workID, Source: database.SourceDLsite, Kind: imageKindHero,
		AbsPath: externalImage, CopyInto: false,
	})
	if err != nil {
		t.Fatalf("设 hero（只记路径）失败: %v", err)
	}
	mustDataURL(t, result["heroDataUrl"], "image/jpeg")
	row, err := db.FindLibraryWork(ctx, database.SourceDLsite, workID)
	if err != nil || row == nil {
		t.Fatalf("读作品失败: %v", err)
	}
	if row.HeroAbsPath != externalImage {
		t.Fatalf("hero_abs_path 应等于用户选的文件，实际 %q", row.HeroAbsPath)
	}
	if !strings.HasPrefix(row.HeroURL, "external:") {
		t.Fatalf("指针模式的 hero_url 应带 external: 标记，实际 %q", row.HeroURL)
	}
	coversDir := svc.ensureMeta().CoversDir()
	if entries, err := os.ReadDir(coversDir); err == nil && len(entries) != 0 {
		t.Fatalf("指针模式不该往 covers/ 写文件，实际 %d 个", len(entries))
	}

	// ② 换作品、走复制模式
	const copyWorkID = "RJ07654322"
	seedImageWork(t, db, copyWorkID)
	pickedDir := t.TempDir()
	picked := writeSampleImage(t, pickedDir, "new-hero.png")
	result, err = svc.SetWorkImage(ctx, WorkImageRequest{
		WorkID: copyWorkID, Source: database.SourceDLsite, Kind: imageKindHero,
		AbsPath: picked, CopyInto: true,
	})
	if err != nil {
		t.Fatalf("设 hero（复制进 covers）失败: %v", err)
	}
	copiedRow, err := db.FindLibraryWork(ctx, database.SourceDLsite, copyWorkID)
	if err != nil || copiedRow == nil {
		t.Fatalf("读作品失败: %v", err)
	}
	// 后缀按真实内容判定：这张文件名叫 .png，内容其实是 JPEG（用户改扩展名的常见情况）
	wantPath := filepath.Join(coversDir, "hero_dlsite_"+copyWorkID+".jpg")
	if copiedRow.HeroAbsPath != wantPath {
		t.Fatalf("hero 应复制成 %q，实际 %q", wantPath, copiedRow.HeroAbsPath)
	}
	if copiedRow.HeroPath != "covers/hero_dlsite_"+copyWorkID+".jpg" || copiedRow.HeroDir != "covers" {
		t.Fatalf("hero 的相对路径/目录不对: %+v", copiedRow)
	}
	if _, err := os.Stat(wantPath); err != nil {
		t.Fatalf("hero 文件应已落盘: %v", err)
	}
	// 复制模式仍然不改动用户选的原图
	if _, err := os.Stat(picked); err != nil {
		t.Fatalf("用户选的 hero 原图不该被删除: %v", err)
	}

	// ③ 上一件作品的指针模式 hero 也不该被这次复制影响到
	if _, err := os.Stat(externalImage); err != nil {
		t.Fatalf("另一个作品的外部 hero 原图不该被删除: %v", err)
	}
}

// 换 hero 之后旧的模糊遮罩要清掉（否则页面遮罩还是旧图）。
func TestSetWorkImage_HeroClearsStaleBlurCache(t *testing.T) {
	t.Chdir(t.TempDir())

	db := newTestDB(t)
	svc := &LibraryService{DB: db}
	ctx := context.Background()
	const workID = "RJ01112222"
	seedImageWork(t, db, workID)

	coversDir := svc.ensureMeta().CoversDir()
	if err := os.MkdirAll(coversDir, 0o755); err != nil {
		t.Fatalf("建 covers 目录失败: %v", err)
	}
	blur := filepath.Join(coversDir, "hero_blur_v4_dlsite_"+workID+"_deadbeef.jpg")
	if err := os.WriteFile(blur, []byte("old-blur"), 0o644); err != nil {
		t.Fatalf("写旧模糊图失败: %v", err)
	}

	picked := writeSampleImage(t, t.TempDir(), "hero.jpg")
	if _, err := svc.SetWorkImage(ctx, WorkImageRequest{
		WorkID: workID, Source: database.SourceDLsite, Kind: imageKindHero,
		AbsPath: picked, CopyInto: false,
	}); err != nil {
		t.Fatalf("设 hero 失败: %v", err)
	}

	if _, err := os.Stat(blur); !os.IsNotExist(err) {
		t.Fatalf("换 hero 后旧模糊图应被清掉: %v", err)
	}
}

// 校验口径：未入库 / 文件不存在 / 不是图片 / 位置写错，都必须报错且**不碰库**。
func TestSetWorkImage_Validation(t *testing.T) {
	t.Chdir(t.TempDir())

	db := newTestDB(t)
	svc := &LibraryService{DB: db}
	ctx := context.Background()

	notAnImage := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(notAnImage, []byte("hello, not an image"), 0o644); err != nil {
		t.Fatalf("写测试文件失败: %v", err)
	}

	cases := []struct {
		name string
		req  WorkImageRequest
	}{
		{"没入库的作品", WorkImageRequest{WorkID: "RJ00000000", Kind: imageKindCover, AbsPath: notAnImage}},
		{"未知的图片位置", WorkImageRequest{WorkID: "RJ00000001", Kind: "avatar", AbsPath: notAnImage}},
		{"文件不存在", WorkImageRequest{WorkID: "RJ00000001", Kind: imageKindCover, AbsPath: filepath.Join(t.TempDir(), "nope.jpg")}},
		{"不是图片", WorkImageRequest{WorkID: "RJ00000001", Kind: imageKindCover, AbsPath: notAnImage}},
		{"空路径", WorkImageRequest{WorkID: "RJ00000001", Kind: imageKindCover, AbsPath: "  "}},
	}
	// 前两条之外的作品先入库，确保报错原因确实是"文件/类型"而不是"没入库"
	seedImageWork(t, db, "RJ00000001")

	for _, tc := range cases {
		if _, err := svc.SetWorkImage(ctx, tc.req); err == nil {
			t.Errorf("%s: 应该报错", tc.name)
		}
	}

	// 报错之后库里不该留下任何指针
	row, err := db.FindLibraryWork(ctx, database.SourceDLsite, "RJ00000001")
	if err != nil || row == nil {
		t.Fatalf("读作品失败: %v", err)
	}
	if row.CoverAbsPath != "" || row.HeroAbsPath != "" {
		t.Fatalf("校验失败不该写指针: %+v", row)
	}
}

// 相对路径要按工作目录补全成绝对路径再落库（库里存相对路径换个工作目录就失效）。
func TestSetWorkImage_RelativePathBecomesAbsolute(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	db := newTestDB(t)
	svc := &LibraryService{DB: db}
	ctx := context.Background()
	const workID = "RJ03334444"
	seedImageWork(t, db, workID)

	// 在工作目录里放一张相对路径能命中的图
	if err := os.WriteFile("local.webp", tinyWebP(t), 0o644); err != nil {
		t.Fatalf("写测试图片失败: %v", err)
	}
	if _, err := svc.SetWorkImage(ctx, WorkImageRequest{
		WorkID: workID, Source: database.SourceDLsite, Kind: imageKindCover,
		AbsPath: "local.webp", CopyInto: false,
	}); err != nil {
		t.Fatalf("设封面失败: %v", err)
	}

	row, err := db.FindLibraryWork(ctx, database.SourceDLsite, workID)
	if err != nil || row == nil {
		t.Fatalf("读作品失败: %v", err)
	}
	if !filepath.IsAbs(row.CoverAbsPath) {
		t.Fatalf("库里应存绝对路径，实际 %q", row.CoverAbsPath)
	}
	if filepath.Base(row.CoverAbsPath) != "local.webp" {
		t.Fatalf("存下来的路径指错了文件: %q", row.CoverAbsPath)
	}
	if row.CoverSuffix != ".webp" {
		t.Fatalf("webp 的后缀应识别成 .webp，实际 %q", row.CoverSuffix)
	}
}

// dataURLOf 把图片字节包成前端 canvas.toDataURL 的形状。
func dataURLOf(mime string, data []byte) string {
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
}

// 裁剪保存（2026-12-19 需求③）：
//   - 当前 hero 先备份成 covers/ 下的 .orig（内容必须是裁剪前的原图）；
//   - 裁剪结果按规范名写盘并替换指针，旧的裁剪产物被清掉、.orig 备份不被清；
//   - 再裁一次不覆盖最初的 .orig 备份；
//   - 之后用户主动「更换图片」，旧备份作废被删（下次裁剪再按新原图备份）。
func TestSetWorkImageData_HeroCropKeepsOriginalBackup(t *testing.T) {
	t.Chdir(t.TempDir())

	db := newTestDB(t)
	svc := &LibraryService{DB: db}
	ctx := context.Background()
	const workID = "RJ05550001"
	seedImageWork(t, db, workID)
	coversDir := svc.ensureMeta().CoversDir()

	// ① 先设一张原图 hero（JPEG，复制进 covers/）
	original := tinyJPEG(t)
	originalPath := writeSampleImage(t, t.TempDir(), "original.jpg")
	if _, err := svc.SetWorkImage(ctx, WorkImageRequest{
		WorkID: workID, Source: database.SourceDLsite, Kind: imageKindHero,
		AbsPath: originalPath, CopyInto: true,
	}); err != nil {
		t.Fatalf("设原始 hero 失败: %v", err)
	}

	// ② 裁剪结果（WebP data URL）保存
	cropped := tinyWebP(t)
	result, err := svc.SetWorkImageData(ctx, WorkImageDataRequest{
		WorkID: workID, Source: database.SourceDLsite, Kind: imageKindHero,
		DataURL: dataURLOf("image/webp", cropped),
	})
	if err != nil {
		t.Fatalf("保存裁剪 hero 失败: %v", err)
	}
	mustDataURL(t, result["heroDataUrl"], "image/webp")

	// 原图备份：hero_dlsite_<id>.orig.jpg，内容 = 原 JPEG
	backup := filepath.Join(coversDir, "hero_dlsite_"+workID+".orig.jpg")
	gotBackup, err := os.ReadFile(backup)
	if err != nil || string(gotBackup) != string(original) {
		t.Fatalf("裁剪前原图应备份到 %s 且内容不变: err=%v", backup, err)
	}
	// 新裁剪图：hero_dlsite_<id>.webp，旧 jpg 被删
	newPath := filepath.Join(coversDir, "hero_dlsite_"+workID+".webp")
	gotNew, err := os.ReadFile(newPath)
	if err != nil || string(gotNew) != string(cropped) {
		t.Fatalf("裁剪结果应写到 %s: err=%v", newPath, err)
	}
	if _, err := os.Stat(filepath.Join(coversDir, "hero_dlsite_"+workID+".jpg")); !os.IsNotExist(err) {
		t.Fatalf("旧 hero 文件应被替换删除: %v", err)
	}
	row, _ := db.FindLibraryWork(ctx, database.SourceDLsite, workID)
	if row.HeroAbsPath != newPath {
		t.Fatalf("hero_abs_path 应指向裁剪结果 %q，实际 %q", newPath, row.HeroAbsPath)
	}

	// ③ 再裁一次（JPEG）：最初的 .orig 备份必须保留原样，不被上一张裁剪图覆盖
	cropped2 := tinyJPEG(t)
	if _, err := svc.SetWorkImageData(ctx, WorkImageDataRequest{
		WorkID: workID, Source: database.SourceDLsite, Kind: imageKindHero,
		DataURL: dataURLOf("image/jpeg", cropped2),
	}); err != nil {
		t.Fatalf("第二次裁剪失败: %v", err)
	}
	gotBackup, err = os.ReadFile(backup)
	if err != nil || string(gotBackup) != string(original) {
		t.Fatalf("第二次裁剪不应覆盖最初的 .orig 备份: err=%v", err)
	}
	if _, err := os.Stat(newPath); !os.IsNotExist(err) {
		t.Fatalf("上一张裁剪产物应被清理: %v", err)
	}

	// ④ 主动换图之后，旧 .orig 备份作废被删
	if _, err := svc.SetWorkImage(ctx, WorkImageRequest{
		WorkID: workID, Source: database.SourceDLsite, Kind: imageKindHero,
		AbsPath: writeSampleImage(t, t.TempDir(), "new.jpg"), CopyInto: true,
	}); err != nil {
		t.Fatalf("更换 hero 失败: %v", err)
	}
	if _, err := os.Stat(backup); !os.IsNotExist(err) {
		t.Fatalf("主动换图后旧 .orig 备份应被删除: %v", err)
	}
}

// 封面裁剪：外部指针的图也会备份进 covers/（原外部文件不动），新封面替换指针；
// 删除作品时 .orig 备份一并清掉。
func TestSetWorkImageData_CoverCropBacksUpExternalOriginal(t *testing.T) {
	t.Chdir(t.TempDir())

	db := newTestDB(t)
	svc := &LibraryService{DB: db}
	ctx := context.Background()
	const workID = "RJ05550002"
	seedImageWork(t, db, workID)
	coversDir := svc.ensureMeta().CoversDir()

	external := writeSampleImage(t, t.TempDir(), "external-cover.jpg")
	if _, err := svc.SetWorkImage(ctx, WorkImageRequest{
		WorkID: workID, Source: database.SourceDLsite, Kind: imageKindCover,
		AbsPath: external, CopyInto: false,
	}); err != nil {
		t.Fatalf("先设外部封面失败: %v", err)
	}

	cropped := tinyWebP(t)
	if _, err := svc.SetWorkImageData(ctx, WorkImageDataRequest{
		WorkID: workID, Source: database.SourceDLsite, Kind: imageKindCover,
		DataURL: dataURLOf("image/webp", cropped),
	}); err != nil {
		t.Fatalf("保存裁剪封面失败: %v", err)
	}

	// 原外部文件仍然在原处
	if _, err := os.Stat(external); err != nil {
		t.Fatalf("外部原图不该被删除: %v", err)
	}
	// covers/ 里有 .orig 备份和新的规范封面
	backup := filepath.Join(coversDir, workID+"_cover.orig.jpg")
	if _, err := os.Stat(backup); err != nil {
		t.Fatalf("外部封面也应备份到 %s: %v", backup, err)
	}
	newPath := filepath.Join(coversDir, workID+"_cover.webp")
	if got, err := os.ReadFile(newPath); err != nil || string(got) != string(cropped) {
		t.Fatalf("裁剪封面应写到 %s: err=%v", newPath, err)
	}
	row, _ := db.FindLibraryWork(ctx, database.SourceDLsite, workID)
	if row.CoverAbsPath != newPath {
		t.Fatalf("cover_abs_path 应指向裁剪结果 %q，实际 %q", newPath, row.CoverAbsPath)
	}

	// 删除作品：封面与 .orig 备份一起清掉
	if err := svc.Remove(ctx, workID, database.SourceDLsite); err != nil {
		t.Fatalf("删除作品失败: %v", err)
	}
	if _, err := os.Stat(backup); !os.IsNotExist(err) {
		t.Fatalf("删除作品应清掉 .orig 备份: %v", err)
	}
}

// 裁剪保存的校验：不是 data URL / 不是图片 / 未入库作品都必须报错。
func TestSetWorkImageData_Validation(t *testing.T) {
	t.Chdir(t.TempDir())

	db := newTestDB(t)
	svc := &LibraryService{DB: db}
	ctx := context.Background()
	const workID = "RJ05550003"
	seedImageWork(t, db, workID)

	cases := []struct {
		name string
		req  WorkImageDataRequest
	}{
		{"不是 data URL", WorkImageDataRequest{WorkID: workID, Kind: imageKindCover, DataURL: "hello"}},
		{"不是图片", WorkImageDataRequest{WorkID: workID, Kind: imageKindCover, DataURL: dataURLOf("text/plain", []byte("not an image"))}},
		{"未入库作品", WorkImageDataRequest{WorkID: "RJ00009999", Kind: imageKindCover, DataURL: dataURLOf("image/jpeg", tinyJPEG(t))}},
		{"未知位置", WorkImageDataRequest{WorkID: workID, Kind: "avatar", DataURL: dataURLOf("image/jpeg", tinyJPEG(t))}},
	}
	for _, tc := range cases {
		if _, err := svc.SetWorkImageData(ctx, tc.req); err == nil {
			t.Errorf("%s: 应该报错", tc.name)
		}
	}
}

// 「裁剪添加使用原图裁剪」：同时返回原图（originalUrl，只有 .orig 备份存在时才有）与
// 当前图（currentUrl，裁剪后是裁剪结果）；前端弹窗里显式选择用哪一份。
func TestWorkImageCropSource_UsesOriginalBackupAfterCrop(t *testing.T) {
	t.Chdir(t.TempDir())

	db := newTestDB(t)
	svc := &LibraryService{DB: db}
	ctx := context.Background()
	const workID = "RJ05550004"
	seedImageWork(t, db, workID)

	original := tinyJPEG(t)
	if _, err := svc.SetWorkImage(ctx, WorkImageRequest{
		WorkID: workID, Source: database.SourceDLsite, Kind: imageKindHero,
		AbsPath: writeSampleImage(t, t.TempDir(), "original.jpg"), CopyInto: true,
	}); err != nil {
		t.Fatalf("设原始 hero 失败: %v", err)
	}

	// ① 还没裁剪过：只有当前图，没有原图备份
	res, err := svc.WorkImageCropSource(ctx, workID, database.SourceDLsite, imageKindHero)
	if err != nil {
		t.Fatalf("取裁剪源失败: %v", err)
	}
	if res["originalUrl"] != "" {
		t.Fatalf("首次裁剪前不该有原图备份，实际 %#v", res["originalUrl"])
	}
	mustDataURL(t, res["currentUrl"], "image/jpeg")

	// ② 裁剪一次（换成 webp 结果）
	cropped := tinyWebP(t)
	if _, err := svc.SetWorkImageData(ctx, WorkImageDataRequest{
		WorkID: workID, Source: database.SourceDLsite, Kind: imageKindHero,
		DataURL: dataURLOf("image/webp", cropped),
	}); err != nil {
		t.Fatalf("裁剪失败: %v", err)
	}

	// ③ 再取裁剪源：originalUrl 是最初的原图（JPEG 备份），currentUrl 是裁剪后的 webp
	res, err = svc.WorkImageCropSource(ctx, workID, database.SourceDLsite, imageKindHero)
	if err != nil {
		t.Fatalf("裁剪后取裁剪源失败: %v", err)
	}
	originalURL := mustDataURL(t, res["originalUrl"], "image/jpeg")
	wantPayload := base64.StdEncoding.EncodeToString(original)
	if !strings.HasSuffix(originalURL, wantPayload) {
		t.Fatalf("originalUrl 应是裁剪前的原图字节（JPEG），而不是裁剪结果")
	}
	currentURL := mustDataURL(t, res["currentUrl"], "image/webp")
	if !strings.HasSuffix(currentURL, base64.StdEncoding.EncodeToString(cropped)) {
		t.Fatalf("currentUrl 应是裁剪结果（webp）")
	}
}
