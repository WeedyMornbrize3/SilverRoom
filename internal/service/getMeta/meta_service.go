// 本文件把 package getmeta 的抓取能力包装成一个 Wails 服务，
// 供前端「测试」页的接口测试卡片调用。
//
// 它是**薄包装**：解析逻辑全在 getFromDlsite.go，这里只做
// 「搜索 / 抓取 → 落盘图片 → 原样交给前端」这三件事。
//
// 数据刻意**不做二次加工**：FetchWork 返回的就是 DLsiteWork 的 json 编码，
// 前端直接展示原始字段，方便对着页面核对解析结果。
package getmeta

import (
	"SilverRoom/internal/database"
	"SilverRoom/internal/model"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// cacheDir 是「搜索结果缩略图」的本地缓存目录（相对工作目录，不存在就建）。
// 刻意与 coversDir 分开：coversDir 是**入库后的正式封面**（要记账、不能丢），
// cache 只是搜索列表里瞄一眼用的临时图，随时可以整目录删掉重下。
const cacheDir = "cache"

// MetaApiService 是暴露给前端的服务。
type MetaApiService struct {
	meta *MetaService
	// DB 用来把「封面落到哪个目录/文件」记进游戏库（dlsite_cover_files）。
	// 允许为 nil：调试页/单元测试直接 &MetaApiService{} 也能下载，只是不记录。
	DB *database.SQLiteService
}

// NewMetaApiService 创建服务。
// 注意：不用 Wails 的默认构造逻辑，因为在 main.go 里直接 &MetaApiService{} 会漏掉
// meta 字段（Go 不会调用 NewMetaApiService），所以额外用 ensure() 兜底。
func NewMetaApiService() *MetaApiService {
	return &MetaApiService{meta: NewMetaService()}
}

func (s *MetaApiService) ensure() *MetaService {
	if s.meta == nil {
		s.meta = NewMetaService()
	}
	return s.meta
}

// ===== 返回给前端的结构（unexported：只用于生成 JSON，不需要生成 TS 类型）=====

type searchResponse struct {
	Query   string             `json:"query"`
	Kind    string             `json:"kind"` // "id"（按编号精确）或 "keyword"（按名字模糊）
	Matched bool               `json:"matched"`
	Message string             `json:"message,omitempty"`
	Work    any                `json:"work,omitempty"`
	Results []DLsiteSearchItem `json:"results,omitempty"`
	// 分页信息：DLsite 每页固定 30 条，前端按需翻页（见 SearchWorks 的 page 参数）。
	Page      int `json:"page"`
	PageCount int `json:"pageCount"`
	PerPage   int `json:"perPage"`
	// Total 是搜索结果总数（页面 data-search-result-count），前端据此算总页数
	Total int `json:"total"`
}

// WorkRequest 是前端的入参。测试页同时支持「按编号」和「按名字模糊」，
// 但 Wails 绑定不擅长可选参数，所以两个字段都给，服务端自己决定用哪个。
type WorkRequest struct {
	Keyword string `json:"keyword"`
	WorkID  string `json:"workId"`
}

// ===== 对外方法 =====

// FetchWork 抓取一个作品：给 workId 就按编号精确抓，否则拿 keyword 模糊搜索后取最匹配的一个。
// 返回值是 `any`，实际是 map[string]any —— 即 DLsiteWork 的原样 json 编码。
func (s *MetaApiService) FetchWork(ctx context.Context, req WorkRequest) (any, error) {
	svc := s.ensure()
	keyword := strings.TrimSpace(req.Keyword)
	if workID := strings.TrimSpace(req.WorkID); workID != "" {
		keyword = workID
	}
	if keyword == "" {
		return nil, errors.New("请输入作品名或 RJ 编号")
	}

	// 关键词里带编号（"RJ01721474" 或 "RJ01721474 作品名"）就按编号精确抓，否则模糊搜索。
	if id, ok := NormalizeDLsiteID(keyword); ok {
		work, err := svc.GetWorkByID(ctx, id)
		if err != nil {
			return nil, err
		}
		return toRawMap(work)
	}

	items, err := svc.SearchWorkByName(ctx, keyword)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("没有搜到与 %q 匹配的作品", keyword)
	}
	work, err := svc.GetWorkByID(ctx, items[0].ID)
	if err != nil {
		return nil, err
	}
	return toRawMap(work)
}

// SearchWorks 搜索作品：
//   - 关键词里含 RJ/RE/VJ 编号 → 按编号精确抓详情（kind = "id"），并附带该关键词的搜索结果列表
//   - 否则 → 模糊搜索，返回**第 page 页**候选（kind = "keyword"），不自动抓详情
//
// 分页：DLsite 每页固定 30 条（per_page 改大无效，实测 60/120 也只回 30），
// 所以这里显式收 page 参数并回 PageCount —— 前端翻到哪页才取哪页，结果总数因此不受 30 限制。
//
// 这样测试页能一次看到「搜索返回了什么」和「详情解析出了什么」。
func (s *MetaApiService) SearchWorks(ctx context.Context, keyword string, page int) (*searchResponse, error) {
	svc := s.ensure()
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, errors.New("请输入作品名或 RJ 编号")
	}
	if page < 1 {
		page = 1
	}

	resp := &searchResponse{Query: keyword, Page: page, PerPage: searchPerPage}

	// 列表页：失败不算致命（例如按编号搜列表页可能直接没有结果），只记录原因。
	items, pageCount, total, searchErr := svc.SearchResultPage(ctx, keyword, page)
	resp.Results = items
	if pageCount > 0 {
		resp.PageCount = pageCount
	} else {
		resp.PageCount = 1
	}
	resp.Total = total

	if id, ok := NormalizeDLsiteID(keyword); ok {
		resp.Kind = "id"
		work, err := svc.GetWorkByID(ctx, id)
		if err != nil {
			if searchErr != nil {
				return nil, fmt.Errorf("抓取 %s 失败: %w", id, err)
			}
			return nil, err
		}
		raw, err := toRawMap(work)
		if err != nil {
			return nil, err
		}
		resp.Matched = true
		resp.Work = raw
		resp.Message = fmt.Sprintf("按编号 %s 精确抓取成功", id)
		return resp, nil
	}

	resp.Kind = "keyword"
	if searchErr != nil {
		return nil, searchErr
	}
	if len(items) == 0 {
		if page == 1 {
			resp.Message = fmt.Sprintf("没有搜到与 %q 匹配的作品", keyword)
		} else {
			resp.Message = fmt.Sprintf("第 %d 页没有更多结果", page)
		}
		return resp, nil
	}
	// 名称搜索不自动抓详情：候选可能有多个，由用户决定看哪个。
	resp.Message = fmt.Sprintf(
		"第 %d / %d 页（每页 %d 个，共 %d 个结果）",
		page, resp.PageCount, searchPerPage, resp.Total,
	)
	return resp, nil
}

// DownloadCover 下载封面并保存到工作目录的相对路径 covers/ 下，返回落盘信息。
//
// 格式策略（2026-11-16 用户要求）：**不引入图像编码库**，下载时优先探测同名 .webp
// 档位（DLsite 通常有，体积更小）；服务器没有就回落到原图，原样保存。
func (s *MetaApiService) DownloadCover(ctx context.Context, workID, coverURL string) (map[string]any, error) {
	return s.DownloadCoverForSource(ctx, database.SourceDLsite, workID, coverURL)
}

// DownloadCoverForSource 与 DownloadCover 相同，但明确记录元数据来源（dlsite / steam / vndb），
// 给非 DLsite 来源的远程封面用（VNDB 的封面同样是网络直链，但记录不能写成 dlsite）。
func (s *MetaApiService) DownloadCoverForSource(ctx context.Context, source, workID, coverURL string) (map[string]any, error) {
	coverURL = strings.TrimSpace(coverURL)
	if coverURL == "" {
		return nil, errors.New("coverUrl 为空：该作品没有解析到封面，或详情还没抓取")
	}
	normalizedSource := normalizeCoverSource(source)
	id := strings.TrimSpace(workID)
	if normalizedSource == database.SourceDLsite {
		if dlsiteID, ok := NormalizeDLsiteID(workID); ok {
			id = dlsiteID
		}
	}
	if id == "" {
		id = "unknown"
	}

	data, ext, err := s.fetchImagePreferringWebP(ctx, coverURL)
	if err != nil {
		return nil, err
	}

	if err := os.MkdirAll(coversDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建目录 %s 失败: %w", coversDir, err)
	}

	name := fmt.Sprintf("%s_cover%s", safeCoverBase(id), ext)
	relPath := filepath.Join(coversDir, name)

	savedPath, err := writeFileUnique(relPath, data)
	if err != nil {
		return nil, err
	}

	absPath, _ := filepath.Abs(savedPath)

	// 把这次落地位置写进游戏库：以后要显示本地封面/找文件，直接查库，
	// 不必再猜文件名（重名会加 -2 / -3，猜不出来）。
	// 记录失败只打日志：图已经存好了，不该因为记账失败让用户重下一遍。
	if s.DB != nil {
		record := &model.CoverFile{
			Source:   normalizedSource,
			WorkID:   id,
			Dir:      coversDir,
			Path:     filepath.ToSlash(savedPath),
			AbsPath:  absPath,
			Bytes:    int64(len(data)),
			Suffix:   ext,
			CoverURL: coverURL,
		}
		if rerr := s.DB.RecordCoverFile(ctx, record); rerr != nil {
			fmt.Printf("记录封面落地位置失败（文件已保存，本次仍算成功）: %v\n", rerr)
		}
	}

	return map[string]any{
		"id":       id,
		"dir":      coversDir,                   // 相对工作目录
		"path":     filepath.ToSlash(savedPath), // 相对路径，落在哪个盘都稳定
		"absPath":  absPath,                     // 实际绝对位置，方便对照
		"bytes":    len(data),
		"suffix":   ext,
		"coverUrl": coverURL,
	}, nil
}

// CoversDir 返回封面落地目录的绝对路径，前端可以显示"存到哪了"。
func (s *MetaApiService) CoversDir() string {
	abs, err := filepath.Abs(coversDir)
	if err != nil {
		return coversDir
	}
	return abs
}

// CacheCover 把**搜索结果缩略图**缓存到 cache/ 并返回 data URL（给 <img> 直接用）。
//
// 为什么要缓存：DLsite 的封面直链在 webview 里不一定加载得出来（Referer/成人确认），
// 而搜索候选只是一排小图，落一份到本地最稳；目录不存在就建。
// 已缓存过的作品**不再联网**：文件名固定 <来源>_<编号>_cover.<ext>（缓存语义，允许覆盖，
// 不像 covers 那样加 -2 后缀 —— 那是"存档"，一份都不能丢）。
// 下载同样优先探测 .webp 版本（用户要求本机图片尽量用 webp），拿不到就回落到原图。
//
// 2026-12-23：此前只认 DLsite 编号（NormalizeDLsiteID），其他来源的候选缩略图根本不会
// 被缓存，只能在前端直连远端图；而入库前的 /works 详情页也没有本地封面可读。
// 现在带来源参数，所有来源统一走后端缓存这一条链路。
func (s *MetaApiService) CacheCover(ctx context.Context, workID, coverURL string) (string, error) {
	return s.cacheCover(ctx, database.SourceDLsite, workID, coverURL)
}

// CacheCoverForSource 与 CacheCover 相同，但按来源区分缓存文件名（dlsite / steam /
// vndb / bangumi / hikarinagi）。所有来源共用 cache/ 目录，文件名带来源前缀，
// 避免「Steam appid 17」和「VNDB v17」或「Hikarinagi 54」互相串图。
func (s *MetaApiService) CacheCoverForSource(ctx context.Context, source, workID, coverURL string) (string, error) {
	return s.cacheCover(ctx, source, workID, coverURL)
}

// cacheCover 是 CacheCover / CacheCoverForSource 共用的实现。
func (s *MetaApiService) cacheCover(ctx context.Context, source, workID, coverURL string) (string, error) {
	src := normalizeCoverSource(source)
	id := strings.TrimSpace(workID)
	if src == database.SourceDLsite {
		if dlsiteID, ok := NormalizeDLsiteID(workID); ok {
			id = dlsiteID
		}
	}
	if id == "" {
		return "", nil
	}
	base := safeCoverBase(src + "_" + id)

	// ① 已缓存：直接读回（后缀可能是 jpg/webp/png，不能假定）
	if path, ext := findCachedCover(base); path != "" {
		if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
			return dataURL(data, ext), nil
		}
	}

	coverURL = strings.TrimSpace(coverURL)
	if coverURL == "" || strings.HasPrefix(coverURL, "data:") {
		// 空 / 内联占位图（搜索页的懒加载 gif）没有下载价值，直接当作"没有封面"
		return "", nil
	}

	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return "", fmt.Errorf("创建目录 %s 失败: %w", cacheDir, err)
	}

	// ② 下载后落到 cache/，再转成 data URL 返回
	data, ext, err := s.fetchImagePreferringWebP(ctx, coverURL)
	if err != nil {
		return "", err
	}
	path := filepath.Join(cacheDir, base+"_cover"+ext)
	if werr := os.WriteFile(path, data, 0o644); werr != nil {
		return "", fmt.Errorf("写入缓存 %s 失败: %w", path, werr)
	}
	return dataURL(data, ext), nil
}

// CacheDir 返回缩略图缓存目录的绝对路径（目录不存在时会先创建，失败也只返回相对路径）。
func (s *MetaApiService) CacheDir() string {
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		fmt.Printf("创建缓存目录 %s 失败: %v\n", cacheDir, err)
		return cacheDir
	}
	abs, err := filepath.Abs(cacheDir)
	if err != nil {
		return cacheDir
	}
	return abs
}

// ClearCacheDir 清空 cache/ 下的所有文件（目录本身保留）。
//
// 搜索缩略图只是"省一次网络请求"的临时图：退出应用时删掉，既不让它长期占盘，
// 也避免下次启动看到过期封面。目录不存在算成功（本来就没缓存）。
func ClearCacheDir() error {
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("读取缓存目录失败: %w", err)
	}
	var failed []string
	for _, entry := range entries {
		path := filepath.Join(cacheDir, entry.Name())
		if err := os.RemoveAll(path); err != nil {
			failed = append(failed, entry.Name())
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("有 %d 个缓存文件删不掉: %v", len(failed), failed)
	}
	return nil
}

// ===== 缓存目录统计 / 手动清理（设置页用）=====

// CacheInfo 扫描 cache/，返回文件数、总占用字节与目录绝对路径。
//
// 设置页进入时调一次，把占用显示在「清理缓存」旁边（用户要求）。
// 只做一次目录遍历，不联网、不建目录：cache/ 不存在就是 0（缓存还没产生过）。
func (s *MetaApiService) CacheInfo() (map[string]any, error) {
	stat, err := scanCacheDir()
	if err != nil {
		return nil, err
	}
	abs, aerr := filepath.Abs(cacheDir)
	if aerr != nil {
		abs = cacheDir
	}
	return map[string]any{
		"dir":   filepath.ToSlash(abs),
		"files": stat.Files,
		"bytes": stat.Bytes,
	}, nil
}

// ClearCache 手动清空 cache/（目录保留），返回这次删掉的文件数与字节数。
//
// 与退出时的自动清理（ClearCacheDir）共用同一份删除逻辑；区别只是这里要把
// "删了多少"报给前端，好让设置页立刻显示新的占用。删完再扫一次，
// 用差值作准（有文件删不掉时前端能看到剩余量）。
func (s *MetaApiService) ClearCache() (map[string]any, error) {
	before, err := scanCacheDir()
	if err != nil {
		return nil, err
	}
	if err := ClearCacheDir(); err != nil {
		return nil, err
	}
	after, err := scanCacheDir()
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"files": before.Files - after.Files,
		"bytes": before.Bytes - after.Bytes,
		"rest":  after.Files,
	}, nil
}

// cacheScan 是一目录遍历的统计结果。
type cacheScan struct {
	Files int
	Bytes int64
}

// scanCacheDir 遍历 cache/ 统计文件数与总字节；目录不存在算 0（不是错误）。
// 单个文件 stat 失败只跳过该文件，不让整次统计报错 —— 设置页显示一个近似值
// 比弹一句"扫描失败"有用得多。
func scanCacheDir() (cacheScan, error) {
	var out cacheScan
	walkErr := filepath.WalkDir(cacheDir, func(_ string, d os.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil {
			return nil
		}
		out.Files++
		out.Bytes += info.Size()
		return nil
	})
	if walkErr != nil {
		if os.IsNotExist(walkErr) {
			return out, nil
		}
		return out, fmt.Errorf("扫描缓存目录失败: %w", walkErr)
	}
	return out, nil
}

// findCachedCover 在 cache/ 下找该作品的缩略图（base 已含来源前缀），返回路径与真实后缀。
func findCachedCover(base string) (string, string) {
	matches, err := filepath.Glob(filepath.Join(cacheDir, base+"_cover.*"))
	if err != nil || len(matches) == 0 {
		return "", ""
	}
	return matches[0], strings.ToLower(filepath.Ext(matches[0]))
}

// dataURL 把图片字节拼成 data:<mime>;base64,…（webview 里一定显示得出来）。
func dataURL(data []byte, ext string) string {
	return "data:" + mimeByExt(ext) + ";base64," + base64.StdEncoding.EncodeToString(data)
}

// mimeByExt 按文件后缀给 MIME；认不出的一律 image/jpeg（与落盘时的兜底一致）。
func mimeByExt(ext string) string {
	switch strings.ToLower(ext) {
	case ".webp":
		return "image/webp"
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".avif":
		return "image/avif"
	case ".bmp":
		return "image/bmp"
	default:
		return "image/jpeg"
	}
}

// ===== 内部实现 =====

// toRawMap 把作品结构体转成 map —— 走 json 标签往返一次，
// 这样前端看到的字段名与 json tag 完全一致（而不是 Go 的导出字段名）。
func toRawMap(v any) (map[string]any, error) {
	blob, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("序列化作品数据失败: %w", err)
	}
	out := map[string]any{}
	if err := json.Unmarshal(blob, &out); err != nil {
		return nil, fmt.Errorf("反序列化作品数据失败: %w", err)
	}
	return out, nil
}

// FetchImagePreferringWebP 下载图片字节，**优先同名 .webp 档位**（2026-11-27 用户要求
// 「所有图片尽量改为 webp」），拿不到再回落原图。
//
// 给 hero 图缓存用（封面下载内部用的是同一个 fetchImagePreferringWebP）：
// 探测只发一次请求、失败静默回落，不会因为多探一次让整张图失败。
// 返回的 ext 是图片真实内容的类型（.webp / .jpg / .png ...）。
//
//wails:ignore
func (s *MetaApiService) FetchImagePreferringWebP(ctx context.Context, rawURL string) ([]byte, string, error) {
	return s.fetchImagePreferringWebP(ctx, rawURL)
}

// FetchImageBytes 下载图片原始字节（带 UA / Referer 与一次重试）。
//
// 给 LibraryService 缓存 hero 图用：hero 图既可能来自本机 Steam 缓存（data URL），
// 也可能是 DLsite 的预览图直链，后者需要和封面下载同一套请求头，否则会被拦。
func (s *MetaApiService) FetchImageBytes(ctx context.Context, rawURL string) ([]byte, error) {
	data, _, err := s.fetchImage(ctx, rawURL)
	return data, err
}

// fetchImage 下载图片字节并给出安全的文件后缀，带一次重试。
func (s *MetaApiService) fetchImage(ctx context.Context, rawURL string) ([]byte, string, error) {
	client := s.ensure().client
	var lastErr error

	for attempt := 0; attempt < 2; attempt++ {
		if ctx.Err() != nil {
			return nil, "", ctx.Err()
		}
		data, ext, err := s.tryFetchImage(ctx, client, rawURL)
		if err == nil {
			return data, ext, nil
		}
		lastErr = err
	}

	return nil, "", fmt.Errorf("下载封面失败: %w", lastErr)
}

func (s *MetaApiService) tryFetchImage(ctx context.Context, client *http.Client, rawURL string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", fmt.Errorf("构造图片请求失败: %w", err)
	}
	req.Header.Set("User-Agent", defaultUserAgent)
	req.Header.Set("Referer", dlsiteBaseURL+"/")

	resp, err := client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("请求图片失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("图片返回 HTTP %d", resp.StatusCode)
	}

	// 超限直接报错，不静默截断成坏图
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxCoverBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("读取图片失败: %w", err)
	}
	if len(data) > maxCoverBytes {
		return nil, "", fmt.Errorf("图片超过 %d 字节上限，已放弃", maxCoverBytes)
	}
	if len(data) == 0 {
		return nil, "", errors.New("图片内容为空")
	}

	return data, imageExt(rawURL, resp.Header.Get("Content-Type"), data), nil
}

// maxCoverBytes 封面体积上限。最大的 _smp1 预览图约 808KB，留 16MB 余量。
const maxCoverBytes = 16 << 20

// ImageExt 只按图片真实内容判断后缀。
// 给「手里只有字节」的调用方用（hero 图缓存 / 封面缓存），口径与 DownloadCover 一致。
func ImageExt(data []byte) string {
	return imageExt("", "", data)
}

// imageExt 决定文件后缀：真实内容 > Content-Type > URL 后缀 > 默认 .jpg。
// 硬编码 jpg 是错的（存在 webp 封面，实测 RJ01721474 就有 webp 档位）。
func imageExt(rawURL, contentType string, data []byte) string {
	switch {
	case len(data) >= 12 && bytes.Equal(data[0:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		return ".webp"
	case len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF:
		return ".jpg"
	case len(data) >= 8 && bytes.Equal(data[0:8], []byte("\x89PNG\r\n\x1a\n")):
		return ".png"
	case len(data) >= 6 && bytes.Equal(data[0:6], []byte("GIF89a")):
		return ".gif"
	case len(data) >= 6 && bytes.Equal(data[0:6], []byte("GIF87a")):
		return ".gif"
	}

	ct := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	switch ct {
	case "image/webp":
		return ".webp"
	case "image/png":
		return ".png"
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/gif":
		return ".gif"
	}

	if ext := imageExtFromURL(rawURL); ext != "" {
		return ext
	}
	return ".jpg"
}

func imageExtFromURL(rawURL string) string {
	base := rawURL
	if i := strings.IndexAny(base, "?#"); i >= 0 {
		base = base[:i]
	}
	switch ext := strings.ToLower(filepath.Ext(base)); ext {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".avif", ".bmp":
		return ext
	}
	return ""
}

// writeFileUnique 写文件；重名时加 -2 / -3 后缀，**不覆盖已有文件**
// （测试页反复点「下载」不该把之前下过的图冲掉）。
func writeFileUnique(path string, data []byte) (string, error) {
	for i := 1; i <= 999; i++ {
		candidate := path
		if i > 1 {
			candidate = fmt.Sprintf("%s-%d%s", strings.TrimSuffix(path, filepath.Ext(path)), i, filepath.Ext(path))
		}
		f, err := os.OpenFile(candidate, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err == nil {
			if _, werr := f.Write(data); werr != nil {
				f.Close()
				return "", fmt.Errorf("写入 %s 失败: %w", candidate, werr)
			}
			if cerr := f.Close(); cerr != nil {
				return "", fmt.Errorf("关闭 %s 失败: %w", candidate, cerr)
			}
			return candidate, nil
		}
		if !os.IsExist(err) {
			return "", fmt.Errorf("写入 %s 失败: %w", candidate, err)
		}
	}
	return "", fmt.Errorf("同名文件太多，放弃写入 %s", path)
}
