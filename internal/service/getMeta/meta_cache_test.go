// internal/service/getMeta/meta_cache_test.go
//
// 缩略图缓存命名测试：缓存文件名带来源前缀（<来源>_<编号>_cover.<ext>），不同来源同号不串图；
// DLsite 入口仍按 DLsite 编号归一化处理。

package getmeta

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 搜索缩略图缓存按来源区分文件名：<来源>_<编号>_cover.<ext>，
// 不同来源同一个编号不会互相串图；DLsite 仍走编号归一化（RJ… 小写也能命中）。
func TestCacheCoverSourceScopedNames(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatalf("建缓存目录失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cacheDir, "hikarinagi_54_cover.png"), []byte("hika"), 0o644); err != nil {
		t.Fatalf("写缓存失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cacheDir, "dlsite_RJ01234567_cover.jpg"), []byte("dlsite"), 0o644); err != nil {
		t.Fatalf("写缓存失败: %v", err)
	}

	s := &MetaApiService{}
	ctx := context.Background()

	got, err := s.CacheCoverForSource(ctx, "hikarinagi", "54", "https://unused.example/cover.jpg")
	if err != nil {
		t.Fatalf("读 Hikarinagi 缓存失败: %v", err)
	}
	if !strings.Contains(got, "data:image/png;base64,") {
		t.Fatalf("应命中 hikarinagi_54 的缓存并返回 data URL，got=%q", got)
	}

	// 同一个编号换个来源：不能串到 Hikarinagi 的缓存上
	same, err := s.CacheCoverForSource(ctx, "steam", "54", "")
	if err != nil {
		t.Fatalf("Steam 无缓存时读取失败: %v", err)
	}
	if same != "" {
		t.Fatalf("Steam 54 不应命中 Hikarinagi 54 的缓存，got=%q", same)
	}

	// 兼容入口 CacheCover 仍按 DLsite 处理，且编号大小写归一化
	legacy, err := s.CacheCover(ctx, "rj01234567", "")
	if err != nil {
		t.Fatalf("读 DLsite 缓存失败: %v", err)
	}
	if !strings.Contains(legacy, "data:image/jpeg;base64,") {
		t.Fatalf("旧 CacheCover 应命中 dlsite_RJ01234567 缓存，got=%q", legacy)
	}
}
