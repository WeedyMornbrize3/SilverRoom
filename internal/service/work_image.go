// internal/service/work_image.go
//
// 「自己换封面 / 换 hero 大图」的服务端实现。
//
// 背景（2026-12-13 用户需求①）：
//
//	「本地缓存指针 work界面 编辑tab界面添加 可编辑接口(hero图像 cover图像可以自定义
//	  使用naive ui的文件选择或者直接使用绝对路径获得图像 选择完成后询问使用者是否将
//	  选中图片保存在当前目录covers文件夹中)」
//
// 两位一体的两种用法（用户拍板）：
//
//	① copyInto=false —— **只记路径，不复制**。库里 cover_abs_path / hero_abs_path 直接
//	   指向用户自己那张图。好处是不占双份磁盘、用户改图等于改显示；代价是**指针语义**：
//	   那张图被移走 / 改名 / 删掉，库里的指针就指向空气，页面回到"没有图"的状态，
//	   需要用户重新选一次。这里刻意不做"自动去别处找"的兜底 —— 悄悄换一张图比显示
//	   空白更让人困惑。
//	② copyInto=true —— **复制进 covers/**，用规范文件名（<编号>_cover<ext> /
//	   hero_<来源>_<编号><ext>），并把同一作品的旧图删掉。这是"存档"语义：原图之后
//	   怎么挪都不影响显示，代价是 covers/ 里多一份。
//
// 为什么两个都在这个文件里、而不是塞进 library_service.go：换图是一条完整的
// 「校验 → 落盘/记账 → 清旧 → 回图」流程，和游戏库的增删查是两件事；放在一个文件里
// 读起来才像一件事。命名规则与写库全部复用既有函数（writeHeroImage / pruneHeroImageFiles /
// database.RecordCoverFile / database.SetWorkHeroImage），不另造一套。
package service

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"SilverRoom/internal/model"
	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	// imageKindCover / imageKindHero 是 WorkImageRequest.Kind 的两个合法取值。
	imageKindCover = "cover"
	imageKindHero  = "hero"

	// maxWorkImageBytes 用户自选图片的体积上限，与 getMeta 抓远程图的上限同一个口径
	// （16MB：最大的 _smp1 预览图约 808KB，留足余量）。超了直接报错而不是静默截断 ——
	// 用户能看见是哪一张太大。
	//
	// 为什么不直接引用 getmeta.maxCoverBytes：那个常量在别的包且未导出，这里写同一个
	// 数值并在注释里标明口径来源，比为了一个数去改别的包的可见性更省事。
	maxWorkImageBytes = 16 << 20
)

// WorkImageRequest 是「换一张图」的入参。
//
// 用结构体而不是一长串参数：Wails 绑定里可选参数不好表达（与 FetchWorkRequest /
// StoreRequest 同一个理由）。
type WorkImageRequest struct {
	WorkID string `json:"workId"`
	Source string `json:"source"` // 空 = dlsite
	// Kind 决定换的是哪一张：cover = 游戏库卡片封面（详情页 hero 右侧那张小图也用它），
	// hero = 详情页整幅背景大图。
	Kind    string `json:"kind"`
	AbsPath string `json:"absPath"` // 用户选的图片路径（相对路径会按工作目录补全成绝对路径）
	// CopyInto = true：复制进 covers/ 并删掉同作品的旧图；
	// false：不复制，只把这个绝对路径写进库当指针（见文件头注释的取舍）。
	CopyInto bool `json:"copyInto"`
}

// WorkImageDataRequest 是「裁剪结果由前端 canvas 导出后保存」的入参（2026-12-19 裁剪功能）。
//
// 为什么不把裁剪矩形传给后端：WebP 编码只在浏览器 canvas 里现成可用，Go 标准库/现有依赖
// 只能解码 webp 不能编码；前端裁完直接给 data URL，后端只负责校验、备份原图与落盘记账。
type WorkImageDataRequest struct {
	WorkID  string `json:"workId"`
	Source  string `json:"source"`
	Kind    string `json:"kind"`    // cover / hero
	DataURL string `json:"dataUrl"` // data:image/webp;base64,...
}

// PickImageFile 打开系统「选择文件」对话框，供用户挑一张封面 / hero 图。
//
// 写法与 DialogService.PickExecutable 完全一致（Wails v3 beta：PromptForSingleSelection
// 内部走 InvokeSync 切主线程，从服务 goroutine 里调用是安全的）：取消 → 空串 + nil
// （取消不是错误），只有应用实例没起来或对话框创建失败才报错。
//
// 为什么挂在 LibraryService 而不是 DialogService：这个框的语义是「为某个作品选一张图」，
// 前端拿到的路径紧接着就是 SetWorkImage 的入参；放在同一个服务里调用链读起来是一件事。
// 过滤器只给图片后缀，且 AllowsOtherFileTypes(false)：选个 txt 进来没有任何意义
// （SetWorkImage 也会按文件头再校验一次）。
func (s *LibraryService) PickImageFile(title string) (string, error) {
	app := application.Get()
	if app == nil {
		return "", errors.New("应用实例未就绪，无法打开图片选择框")
	}

	dialog := app.Dialog.OpenFile().
		CanChooseFiles(true).
		CanChooseDirectories(false).
		AllowsOtherFileTypes(false).
		AddFilter("图片", "*.png;*.jpg;*.jpeg;*.webp;*.bmp;*.gif")
	if trimmed := strings.TrimSpace(title); trimmed != "" {
		dialog.SetTitle(trimmed)
	}
	// 挂在当前窗口上：对话框居中于主窗口，而不是飘到桌面左上角
	if window := app.Window.Current(); window != nil {
		dialog.AttachToWindow(window)
	}

	path, err := dialog.PromptForSingleSelection()
	if err != nil {
		return "", fmt.Errorf("打开图片选择框失败: %w", err)
	}
	return strings.TrimSpace(path), nil
}

// SetWorkImage 把用户选中的一张图设成某个作品的封面或 hero 大图。
//
// 流程（两条分支的最后一步都是"把指针写进库"）：
//
//  1. 校验：作品必须已入库（与 UpdateMeta / SetGamePath 同一条原则：不为了换图凭空造
//     一条空壳记录）、文件存在且是文件、文件头认得出是图片、体积不超上限；
//  2. copyInto=false → 绝对路径直接当指针写库；copyInto=true → 复制进 covers/ 用规范
//     文件名，然后删掉同作品的旧图（外部指针指向的原图**永远不删**，见 removeStaleWorkImages）；
//  3. 返回新的指针字段 + 一张可直接给 <img> 的 data URL —— 前端要立刻把新图显示出来，
//     不能等重新拉整页（封面是几百 KB 的图，再走一次 IPC 会有肉眼可见的空窗）。
func (s *LibraryService) SetWorkImage(ctx context.Context, req WorkImageRequest) (map[string]any, error) {
	// 复制/读取都在本地磁盘上，15 秒足够（网络型的操作用的是别的超时口径）
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	if s.DB == nil {
		return nil, errors.New("数据库未就绪")
	}
	workID := strings.ToUpper(strings.TrimSpace(req.WorkID))
	if workID == "" {
		return nil, errors.New("作品编号为空，无法更换图片")
	}
	source := normalizeWorkSource(req.Source)

	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	if kind != imageKindCover && kind != imageKindHero {
		return nil, fmt.Errorf("未知的图片位置 %q（只支持 cover / hero）", req.Kind)
	}

	// 只给已入库的作品换图：cover_* / hero_* 都是 library_works 上的列，未入库时
	// UPDATE 影响 0 行，封面还会白白多插一条 library_cover_files 记录。
	row, err := s.DB.FindLibraryWork(ctx, source, workID)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, fmt.Errorf("作品 %s 不在游戏库中，请先入库再更换图片", workID)
	}

	data, absPath, suffix, err := readUserImage(req.AbsPath)
	if err != nil {
		return nil, err
	}

	var result map[string]any
	if kind == imageKindCover {
		result, err = s.applyCoverImage(ctx, source, workID, absPath, data, suffix, req.CopyInto)
	} else {
		result, err = s.applyHeroImage(ctx, source, workID, absPath, data, suffix, req.CopyInto)
	}
	if err != nil {
		return nil, err
	}
	// 用户在「更换图片」里主动换了一张新原图：之前裁剪留下的 .orig 备份已经对不上新图，
	// 删掉它，下次裁剪时再按当前原图重新备份（裁剪接口自己不走这里，备份会保留）。
	removeWorkImageBackups(s.ensureMeta().CoversDir(), kind, source, workID)
	return result, nil
}

// SetWorkImageData 保存前端裁剪导出的图片（2026-12-19 hero/cover 裁剪功能）。
//
// 流程（与 SetWorkImage 的区别只有「新图字节从 data URL 来」和「先备份原图」）：
//  1. 校验作品已入库、data URL 合法且是图片、不超过上限；
//  2. 把**当前** cover / hero 文件复制一份到 covers/ 下 `<规范名>.orig<ext>` 当备份
//     （已有备份就不覆盖 —— 保留最初的未裁剪原图；外部指针的图也备份进 covers/，
//     原外部文件本身永远不动）；
//  3. 复用 applyCoverImage / applyHeroImage 的 copyInto=true 分支：写规范文件名、
//     替换指针、清理同作品旧的裁剪产物（清理会跳过 .orig 备份）。
func (s *LibraryService) SetWorkImageData(ctx context.Context, req WorkImageDataRequest) (map[string]any, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	if s.DB == nil {
		return nil, errors.New("数据库未就绪")
	}
	workID := strings.ToUpper(strings.TrimSpace(req.WorkID))
	if workID == "" {
		return nil, errors.New("作品编号为空，无法保存裁剪图片")
	}
	source := normalizeWorkSource(req.Source)

	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	if kind != imageKindCover && kind != imageKindHero {
		return nil, fmt.Errorf("未知的图片位置 %q（只支持 cover / hero）", req.Kind)
	}

	row, err := s.DB.FindLibraryWork(ctx, source, workID)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, fmt.Errorf("作品 %s 不在游戏库中，请先入库再裁剪图片", workID)
	}

	data, suffix, err := decodeWorkImageDataURL(req.DataURL)
	if err != nil {
		return nil, err
	}

	coversDir := s.ensureMeta().CoversDir()
	if err := os.MkdirAll(coversDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建封面目录失败: %w", err)
	}

	backupPath, err := backupWorkImageOriginal(kind, source, workID, coversDir, row)
	if err != nil {
		return nil, err
	}

	// 来源标记（cover_url / hero_url）沿用当前指针；没有就写个可读的 crop: 标记。
	srcPath := backupPath
	if srcPath == "" {
		if kind == imageKindCover {
			srcPath = strings.TrimSpace(row.CoverAbsPath)
		} else {
			srcPath = strings.TrimSpace(row.HeroAbsPath)
		}
	}
	if srcPath == "" {
		srcPath = "crop:" + workID
	}

	if kind == imageKindCover {
		return s.applyCoverImage(ctx, source, workID, srcPath, data, suffix, true)
	}
	return s.applyHeroImage(ctx, source, workID, srcPath, data, suffix, true)
}

// WorkImageCropSource 给裁剪弹窗同时取「原图」与「当前图」两份裁剪源，供前端显式选择
// （2026-12-19 用户「裁剪添加使用原图裁剪」+「没有在前端看到接口」→ 弹窗里加原图/当前图选择）：
//   - originalUrl：covers/ 下 .orig 备份（裁剪前的原图；没有备份时为空串）；
//   - currentUrl ：当前指针指向的图（可能是裁剪结果，也可能是首次裁剪前的原图；
//     读不到时为空串，前端用页面正在显示的图兜底）。
//
// 两份都按文件头判定后缀并包成 data URL，直接给前端 <Cropper> 用。
func (s *LibraryService) WorkImageCropSource(ctx context.Context, workID, source, kind string) (map[string]any, error) {
	workID = strings.ToUpper(strings.TrimSpace(workID))
	if workID == "" {
		return nil, errors.New("作品编号为空，无法读取裁剪原图")
	}
	src := normalizeWorkSource(source)
	k := strings.ToLower(strings.TrimSpace(kind))
	if k != imageKindCover && k != imageKindHero {
		return nil, fmt.Errorf("未知的图片位置 %q（只支持 cover / hero）", kind)
	}

	coversDir := s.ensureMeta().CoversDir()
	originalURL := ""
	currentURL := ""

	// ① 原图备份（第一次裁剪前的版本，多次裁剪也不会被覆盖）
	if backups := workImageBackupPaths(coversDir, k, src, workID); len(backups) > 0 {
		if data, err := os.ReadFile(backups[0]); err == nil && len(data) > 0 {
			originalURL = imageDataURL(data, suffixOrSniff(filepath.Ext(backups[0]), data))
		}
	}

	// ② 当前图：读库里的指针指向的本地文件
	if s.DB != nil {
		row, err := s.DB.FindLibraryWork(ctx, src, workID)
		if err != nil {
			return nil, err
		}
		if row != nil {
			var path string
			if k == imageKindCover {
				path = strings.TrimSpace(row.CoverAbsPath)
			} else {
				path = strings.TrimSpace(row.HeroAbsPath)
				if path == "" {
					if found, ok := findHeroImageFile(coversDir, src, workID); ok {
						path = found
					}
				}
			}
			if path != "" {
				if data, rerr := os.ReadFile(path); rerr == nil && len(data) > 0 {
					currentURL = imageDataURL(data, suffixOrSniff(filepath.Ext(path), data))
				}
			}
		}
	}

	return map[string]any{
		"originalUrl": originalURL,
		"currentUrl":  currentURL,
	}, nil
}

// decodeWorkImageDataURL 解析前端 canvas.toDataURL 传来的 data URL 并校验体积与图片头。
//
// 后缀按真实内容判定（与 readUserImage 同一口径）：前端可能以 WebP 为主、失败回落 PNG，
// 不信 data URL 前缀里声明的 mime。
func decodeWorkImageDataURL(raw string) ([]byte, string, error) {
	text := strings.TrimSpace(raw)
	if !strings.HasPrefix(text, "data:") {
		return nil, "", errors.New("裁剪结果不是 data URL")
	}
	comma := strings.Index(text, ",")
	if comma < 0 || comma == len(text)-1 {
		return nil, "", errors.New("裁剪结果的 data URL 格式不正确")
	}
	header := text[:comma]
	if !strings.Contains(header, ";base64") {
		return nil, "", errors.New("裁剪结果的 data URL 不是 base64 编码")
	}
	data, err := base64.StdEncoding.DecodeString(text[comma+1:])
	if err != nil {
		return nil, "", fmt.Errorf("裁剪结果解码失败: %w", err)
	}
	if len(data) == 0 {
		return nil, "", errors.New("裁剪结果为空")
	}
	if len(data) > maxWorkImageBytes {
		return nil, "", fmt.Errorf("裁剪结果超过 %d MB 上限", maxWorkImageBytes>>20)
	}
	suffix := imageSuffixByContent(data)
	if suffix == "" {
		return nil, "", errors.New("裁剪结果不是可识别的图片（支持 png / jpg / webp / bmp / gif）")
	}
	return data, suffix, nil
}

// backupWorkImageOriginal 把作品当前 cover / hero 文件复制进 covers/ 作为 .orig 备份。
//
//   - 已有备份（任意扩展名）就不覆盖：保留第一次裁剪前的原图；
//   - 当前指针为空或文件不在磁盘上 → 没有可备份的原图，返回空串；
//   - 外部指针的图也会复制进 covers/（外部原文件本身不动）。
//
// 备份文件名用 `<规范名>.orig<ext>`（如 hero_steam_736260.orig.webp / 736260_cover.orig.png），
// findHeroImageFile / pruneHeroImageFiles 都会跳过带 .orig 的文件，不会被当成当前 hero 删掉或读出来。
func backupWorkImageOriginal(
	kind, source, workID, coversDir string,
	row *model.LibraryWork,
) (string, error) {
	if existing := workImageBackupPaths(coversDir, kind, source, workID); len(existing) > 0 {
		return existing[0], nil
	}

	var srcPath string
	if kind == imageKindHero {
		srcPath = strings.TrimSpace(row.HeroAbsPath)
		if srcPath == "" {
			if path, ok := findHeroImageFile(coversDir, source, workID); ok {
				srcPath = path
			}
		}
	} else {
		srcPath = strings.TrimSpace(row.CoverAbsPath)
	}
	if srcPath == "" {
		return "", nil
	}

	data, err := os.ReadFile(srcPath)
	if err != nil || len(data) == 0 {
		// 指针指向的文件被手动删了：没有原图可备份，不阻止裁剪（新图仍会落盘）
		return "", nil
	}
	ext := suffixOrSniff(filepath.Ext(srcPath), data)

	var name string
	if kind == imageKindHero {
		name = fmt.Sprintf("hero_%s_%s.orig%s", normalizeBlurSource(source), safeFileToken(workID), ext)
	} else {
		name = fmt.Sprintf("%s_cover.orig%s", safeFileToken(workID), ext)
	}
	target := filepath.Join(coversDir, name)
	if err := writeImageAtomic(target, data); err != nil {
		return "", fmt.Errorf("备份原图失败: %w", err)
	}
	return target, nil
}

// workImageBackupPaths 列出某作品某类图的 .orig 备份文件。
func workImageBackupPaths(dir, kind, source, workID string) []string {
	var pattern string
	if kind == imageKindHero {
		pattern = filepath.Join(dir, fmt.Sprintf("hero_%s_%s.orig.*", normalizeBlurSource(source), safeFileToken(workID)))
	} else {
		pattern = filepath.Join(dir, fmt.Sprintf("%s_cover.orig.*", safeFileToken(workID)))
	}
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return nil
	}
	return matches
}

// removeWorkImageBackups 删掉某作品某类图的 .orig 备份（主动换图 / 删除作品时调用）。
func removeWorkImageBackups(dir, kind, source, workID string) {
	for _, path := range workImageBackupPaths(dir, kind, source, workID) {
		_ = os.Remove(path)
	}
}

// isWorkImageBackupName 判断文件名是不是 .orig 备份（findHeroImageFile / pruneHeroImageFiles 跳过它们）。
func isWorkImageBackupName(path string) bool {
	return strings.Contains(strings.ToLower(filepath.Base(path)), ".orig.")
}

// applyCoverImage 落一张封面：复制进 covers/ 或只写外部指针，然后返回新指针 + data URL。
func (s *LibraryService) applyCoverImage(
	ctx context.Context,
	source, workID, srcPath string,
	data []byte,
	suffix string,
	copyInto bool,
) (map[string]any, error) {
	coversDir := s.ensureMeta().CoversDir()

	// 换图前先记下这件作品原来有哪些封面文件：复制模式成功之后要把它们删掉，
	// 否则 covers/ 里会越积越多张同一作品的封面（用户要求「替换旧图」「旧文件删掉」）。
	// 指针模式**不删**：那些旧文件可能正是上一张外部指针，或者用户还想留着。
	oldPaths, err := s.coverFilePaths(ctx, source, workID)
	if err != nil {
		return nil, err
	}

	record := &model.CoverFile{
		Source:   source,
		WorkID:   workID,
		Bytes:    int64(len(data)),
		Suffix:   suffix,
		CoverURL: filepath.ToSlash(srcPath), // 记下"从哪来的"（与 getMeta.ImportCoverFile 一致）
	}

	if copyInto {
		if err := os.MkdirAll(coversDir, 0o755); err != nil {
			return nil, fmt.Errorf("创建封面目录失败: %w", err)
		}
		// 命名规则与 getMeta.ImportCoverFile 一致：<编号>_cover<真实后缀>。
		// 但这里**不加 -2/-3**（那是下载去重用的）：换图就是替换，固定文件名才不会
		// 让"哪一张才是当前封面"变得含糊。
		// safeCoverBase 在 getMeta 包里且未导出，本包的 safeFileToken 是同一套做法
		// （把路径分隔符之类的字符换成下划线），用它即可。
		name := safeFileToken(workID) + "_cover" + suffix
		record.Dir = "covers"
		record.Path = filepath.ToSlash(filepath.Join("covers", name))
		record.AbsPath = filepath.Join(coversDir, name)
		if err := writeImageAtomic(record.AbsPath, data); err != nil {
			return nil, err
		}
	} else {
		// 指针模式：库里存用户那张图的绝对位置。Dir 取所在文件夹名（与 hero 的
		// recordHeroImage 同一口径），便于调试页看清"这张图从哪个目录来的"。
		folder := filepath.Base(filepath.Dir(srcPath))
		record.Dir = folder
		record.Path = filepath.ToSlash(filepath.Join(folder, filepath.Base(srcPath)))
		record.AbsPath = srcPath
	}

	// 记账：插一条 library_cover_files（记录"这个作品落地过哪张图"）并把这个作品的
	// cover_* 指针更新到最新 —— 读封面（CoverDataURL）只认作品表上的指针。
	if err := s.DB.RecordCoverFile(ctx, record); err != nil {
		return nil, fmt.Errorf("记录封面位置失败: %w", err)
	}

	if copyInto {
		// 复制成功、指针已写库之后才删旧图：中途失败时旧图还在，页面不会变成空白。
		removeStaleWorkImages(oldPaths, record.AbsPath, coversDir)
	}

	return map[string]any{
		"workId":       workID,
		"source":       source,
		"kind":         imageKindCover,
		"copied":       copyInto,
		"coverDir":     record.Dir,
		"coverPath":    record.Path,
		"coverAbsPath": record.AbsPath,
		"coverBytes":   record.Bytes,
		"coverSuffix":  record.Suffix,
		"coverDataUrl": imageDataURL(data, suffix),
	}, nil
}

// applyHeroImage 落一张 hero 大图：复制进 covers/ 或只写外部指针，然后返回新指针 + data URL。
func (s *LibraryService) applyHeroImage(
	ctx context.Context,
	source, workID, srcPath string,
	data []byte,
	suffix string,
	copyInto bool,
) (map[string]any, error) {
	coversDir := s.ensureMeta().CoversDir()
	if err := os.MkdirAll(coversDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建 hero 图目录失败: %w", err)
	}

	record := &model.HeroImageFile{Bytes: int64(len(data)), Suffix: suffix}
	if copyInto {
		// writeHeroImage 负责规范文件名 hero_<来源>_<编号><ext>、先写 .tmp 再改名、
		// 并把同作品其它 hero 文件清掉 —— 与联网缓存走同一套规则，不另写一份。
		path := s.writeHeroImage(coversDir, source, workID, data, suffix)
		if strings.TrimSpace(path) == "" {
			return nil, errors.New("写入 hero 图失败（磁盘不可写或权限不足）")
		}
		record.Dir = filepath.Base(filepath.Dir(path))
		record.Path = filepath.ToSlash(filepath.Join(record.Dir, filepath.Base(path)))
		record.AbsPath = path
		// 来源标记沿用 recordHeroImage 的写法：本地文件用 local: 前缀（steam-local: 同理），
		// 这样调试页一眼能看出"这张不是网上下来的"。
		record.URL = "local:" + filepath.ToSlash(srcPath)
	} else {
		// 指针模式：hero_url 写 external:<path>，标明"这张图不在 covers/ 里，
		// 是用户指定的外部文件"。后端读图只认 hero_abs_path，这个标记是给人看的。
		record.Dir = filepath.Base(filepath.Dir(srcPath))
		record.Path = filepath.ToSlash(filepath.Join(record.Dir, filepath.Base(srcPath)))
		record.AbsPath = srcPath
		record.URL = "external:" + filepath.ToSlash(srcPath)
	}

	// 写库失败必须报出来：换图是用户显式操作，"看起来换了其实没写进去"最难排查。
	// （联网缓存那条路走的是 recordHeroImage，它吞错误是因为缓存失败不该毁掉页面。）
	if err := s.DB.SetWorkHeroImage(ctx, source, workID, record); err != nil {
		return nil, fmt.Errorf("记录 hero 图位置失败: %w", err)
	}

	// 指针模式下，covers/ 里那些按命名规则缓存的老 hero 已经没人引用了（指针改指外部
	// 文件），顺手清掉省空间。**复制模式不用清**：writeHeroImage 内部已经做过
	// 「写新的 + 删同作品旧的」，这里再来一次会把刚写好的那张也删掉（踩过这个坑）。
	//
	// 用户选的图本身就在 covers/ 里时（例如直接挑了上一张 hero），必须把它排除在外；
	// 这种情况下它的文件名不一定符合 hero_<来源>_<编号> 的规则，所以按绝对路径 keep。
	if !copyInto {
		keep := ""
		if pathInsideDir(srcPath, coversDir) {
			keep = srcPath
		}
		pruneHeroImageFiles(coversDir, source, workID, keep)
	}

	// 旧模糊遮罩一并作废：模糊图按**原图内容哈希**命名，换了图必然生成新文件（这点
	// 本来就是对的），但旧文件会一直躺在 covers/ 里直到下次 HeroBlur；趁换图时清掉
	// 既省空间也不会在调试时让人误以为"换了图但遮罩没变"。真正的重算仍留在 HeroBlur
	// 里按需做，这里不烧 CPU。
	s.pruneHeroBlurCache(workID, source, "")

	return map[string]any{
		"workId":      workID,
		"source":      source,
		"kind":        imageKindHero,
		"copied":      copyInto,
		"heroDir":     record.Dir,
		"heroPath":    record.Path,
		"heroAbsPath": record.AbsPath,
		"heroBytes":   record.Bytes,
		"heroSuffix":  record.Suffix,
		"heroUrl":     record.URL,
		"heroDataUrl": imageDataURL(data, suffix),
	}, nil
}

// coverFilePaths 汇总"这件作品在磁盘上可能有哪几张封面"：
// library_cover_files 里的每一条记录 + 作品表上的当前指针（指针可能指向一条没有
// 下载记录的旧文件，与 Remove 的取数口径保持一致）。
func (s *LibraryService) coverFilePaths(ctx context.Context, source, workID string) ([]string, error) {
	files, err := s.DB.ListCoverFiles(ctx, source, workID)
	if err != nil {
		return nil, fmt.Errorf("读取封面记录失败: %w", err)
	}
	paths := make([]string, 0, len(files)+1)
	for _, file := range files {
		if path := strings.TrimSpace(file.AbsPath); path != "" {
			paths = append(paths, path)
		}
	}
	if row, ferr := s.DB.FindLibraryWork(ctx, source, workID); ferr == nil && row != nil {
		if path := strings.TrimSpace(row.CoverAbsPath); path != "" {
			paths = append(paths, path)
		}
	}
	return paths, nil
}

// removeStaleWorkImages 删掉 covers/ 里同一作品旧的封面（换图成功之后调用）。
//
// 两道防线，缺一不可：
//
//  1. **只删 covers/ 里的文件**。旧指针可能是「不复制、只记路径」的外部图片，
//     那是用户自己的原图 —— 删掉就是数据损坏，而且没有任何提示。
//  2. 跳过刚写好的那一张（keepPath），否则换完图立刻把自己删了（同扩展名时
//     新旧路径完全一样，这一步是必须的）。
//
// 删不掉只打日志：换图本身已经成功，不该因为一张旧图被占用就让用户看到失败。
func removeStaleWorkImages(paths []string, keepPath, coversDir string) {
	keep := filepath.Clean(keepPath)
	seen := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}
		if !pathInsideDir(path, coversDir) {
			continue // 外部原图一律不碰
		}
		cleaned := filepath.Clean(path)
		if cleaned == keep {
			continue
		}
		// Windows 大小写不敏感：同一个文件可能以两种写法各出现一次
		key := strings.ToLower(cleaned)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		if err := os.Remove(cleaned); err != nil && !os.IsNotExist(err) {
			fmt.Printf("删除旧封面失败（不影响换图结果）: %v\n", err)
		}
	}
}

// readUserImage 读用户指定的图片并做完所有校验，返回内容、**绝对路径**、真实后缀。
//
// 绝对路径这一步不能省：用户可能在输入框里手填一个相对路径（比如 ./a.png），
// 而库里存的指针必须是绝对路径 —— 应用下次可能在别的工作目录下启动，相对路径当场失效。
func readUserImage(raw string) ([]byte, string, string, error) {
	path := strings.TrimSpace(raw)
	if path == "" {
		return nil, "", "", errors.New("图片路径为空")
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = filepath.Clean(abs)
	}

	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, "", "", fmt.Errorf("找不到图片文件：%s", path)
		}
		return nil, "", "", fmt.Errorf("读取图片信息失败: %w", err)
	}
	if info.IsDir() {
		return nil, "", "", fmt.Errorf("选中的是文件夹而不是图片：%s", path)
	}
	if info.Size() <= 0 {
		return nil, "", "", fmt.Errorf("图片是空文件：%s", path)
	}
	if info.Size() > maxWorkImageBytes {
		return nil, "", "", fmt.Errorf("图片超过 %d MB 上限，已放弃：%s", maxWorkImageBytes>>20, path)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", "", fmt.Errorf("读取图片失败: %w", err)
	}
	if len(data) == 0 {
		return nil, "", "", fmt.Errorf("图片内容为空：%s", path)
	}
	// Stat 与 ReadFile 之间文件可能被换掉，再卡一次上限
	if len(data) > maxWorkImageBytes {
		return nil, "", "", fmt.Errorf("图片超过 %d MB 上限，已放弃：%s", maxWorkImageBytes>>20, path)
	}

	suffix := imageSuffixByContent(data)
	if suffix == "" {
		return nil, "", "", fmt.Errorf("不是可识别的图片（支持 png / jpg / webp / gif / bmp）：%s", path)
	}
	return data, path, suffix, nil
}

// imageSuffixByContent 只看文件头判断"这是不是图片、是什么格式"。
//
// 为什么不复用 getmeta.ImageExt：那个函数是给"确定是图、只需要一个后缀"的场景写的，
// 认不出来时默认回落到 .jpg（下载兜底友好）；拿来做校验会把任何一坨字节都放行，
// 于是库里的指针指向一个 txt 也能"成功"，页面永远显示不出来。
//
// 后缀按真实内容判定而不是按扩展名：用户把 png 存成 .jpg 的文件很多，
// 用扩展名会让 mimeBySuffix 给出错误的 data URL 类型（浏览器按声明类型解码，可能直接不显示）。
func imageSuffixByContent(data []byte) string {
	switch {
	case len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return ".webp"
	case len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF:
		return ".jpg"
	case len(data) >= 8 && string(data[0:8]) == "\x89PNG\r\n\x1a\n":
		return ".png"
	case len(data) >= 6 && (string(data[0:6]) == "GIF87a" || string(data[0:6]) == "GIF89a"):
		return ".gif"
	case len(data) >= 2 && string(data[0:2]) == "BM":
		return ".bmp"
	}
	return ""
}

// imageDataURL 把图片内容包成 <img> 能直接用的 data URL。
// 与 CoverDataURL / HeroImage 的返回口径一致（Wails webview 对 file:// 没有实机验证过，
// base64 是确定能显示的方案）。
func imageDataURL(data []byte, suffix string) string {
	if len(data) == 0 {
		return ""
	}
	return "data:" + mimeBySuffix(suffix) + ";base64," + base64.StdEncoding.EncodeToString(data)
}

// writeImageAtomic 写图片：先写 .tmp 再改名，避免别的调用读到半张图。
//
// 先 Remove 目标再改名是 Windows 的兜底：理论上 os.Rename 会覆盖同名文件，
// 但目标被占用（杀毒软件扫到一半、另一个窗口的预览还开着）时覆盖会失败，
// 先删再改名能过掉"文件被占用"的大部分情况（与 writeHeroImage 同一套处理）。
func writeImageAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("写入图片失败: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(path)
		if err := os.Rename(tmp, path); err != nil {
			_ = os.Remove(tmp)
			return fmt.Errorf("保存图片失败: %w", err)
		}
	}
	return nil
}

// pathInsideDir 判断 path 是否落在 dir 目录里（用于"只删 covers/ 里的缓存"这道防线）。
//
// 用 filepath.Rel 而不是字符串前缀比较：前缀比较会把
// `covers_backup/x.png` 也当成在 `covers/` 里，那是删掉用户数据的隐患。
// Windows 上 Rel 的元素比较是大小写不敏感的，正好对上文件系统的实际行为。
func pathInsideDir(path, dir string) bool {
	path = strings.TrimSpace(path)
	dir = strings.TrimSpace(dir)
	if path == "" || dir == "" {
		return false
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		absPath = path
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		absDir = dir
	}
	rel, err := filepath.Rel(absDir, absPath)
	if err != nil {
		return false
	}
	if rel == "." || filepath.IsAbs(rel) {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
