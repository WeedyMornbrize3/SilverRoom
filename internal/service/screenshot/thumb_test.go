// internal/service/screenshot/thumb_test.go
//
// 缩略图测试：等比缩放、JPEG data URL 输出、按 mtime/size 变化的缓存失效。

package screenshot

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"path/filepath"
	"strings"
	"testing"
)

func makeTestImage(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8((x * 255) / w),
				G: uint8((y * 255) / h),
				B: uint8((x + y) % 256),
				A: 255,
			})
		}
	}
	return img
}

func TestEncodeThumbDataURL(t *testing.T) {
	t.Run("大图缩到 360 宽", func(t *testing.T) {
		src := makeTestImage(720, 480)
		dataURL, err := encodeThumbDataURL(src)
		if err != nil {
			t.Fatalf("生成缩略图失败: %v", err)
		}
		const prefix = "data:image/jpeg;base64,"
		if !strings.HasPrefix(dataURL, prefix) {
			t.Fatalf("缩略图应为 JPEG data URL，实际前缀 %q", dataURL[:min(40, len(dataURL))])
		}
		raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(dataURL, prefix))
		if err != nil {
			t.Fatalf("base64 解码失败: %v", err)
		}
		img, err := jpeg.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("JPEG 解码失败: %v", err)
		}
		if img.Bounds().Dx() != 360 || img.Bounds().Dy() != 240 {
			t.Fatalf("缩略图尺寸应为 360x240，实际 %v", img.Bounds())
		}
	})

	t.Run("小图不放大", func(t *testing.T) {
		src := makeTestImage(100, 50)
		dataURL, err := encodeThumbDataURL(src)
		if err != nil {
			t.Fatalf("生成缩略图失败: %v", err)
		}
		raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(dataURL, "data:image/jpeg;base64,"))
		img, err := jpeg.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("JPEG 解码失败: %v", err)
		}
		if img.Bounds().Dx() != 100 || img.Bounds().Dy() != 50 {
			t.Fatalf("小图不应放大，实际 %v", img.Bounds())
		}
	})

	t.Run("nil 图报错", func(t *testing.T) {
		if _, err := encodeThumbDataURL(nil); err == nil {
			t.Fatal("nil 图应报错")
		}
	})
}

func TestThumbCacheKey(t *testing.T) {
	k1 := thumbCacheKey(`C:\a\b.png`, 100, 111)
	k2 := thumbCacheKey(`C:\a\b.png`, 100, 222)
	k3 := thumbCacheKey(`C:\a\b.png`, 101, 111)
	if k1 == k2 || k1 == k3 || k2 == k3 {
		t.Fatalf("mtime/size 变化时缓存键必须不同: %q %q %q", k1, k2, k3)
	}
}

func TestThumbnailCache(t *testing.T) {
	s := &ScreenshotService{Root: t.TempDir(), DisableHotkey: true}
	path := filepath.Join(t.TempDir(), "shot.png")
	// 直接写入 PNG 文件，避免依赖根目录结构
	var buf bytes.Buffer
	if err := png.Encode(&buf, makeTestImage(720, 480)); err != nil {
		t.Fatalf("编码测试 PNG 失败: %v", err)
	}
	if err := writeFileForTest(path, buf.Bytes()); err != nil {
		t.Fatalf("写测试 PNG 失败: %v", err)
	}

	first, err := s.thumbnailForPath(path, int64(buf.Len()), 1000)
	if err != nil {
		t.Fatalf("首次生成缩略图失败: %v", err)
	}
	if !strings.HasPrefix(first, "data:image/jpeg;base64,") {
		t.Fatal("缩略图应为 JPEG data URL")
	}
	if got := s.thumbCacheStats(); got != 1 {
		t.Fatalf("首次生成后缓存应为 1 条，实际 %d", got)
	}
	second, err := s.thumbnailForPath(path, int64(buf.Len()), 1000)
	if err != nil || second != first {
		t.Fatalf("缓存命中应返回同一 data URL: err=%v", err)
	}
	if got := s.thumbCacheStats(); got != 1 {
		t.Fatalf("缓存命中不应增加条目，实际 %d", got)
	}
	// mtime 变化 → 新键
	third, err := s.thumbnailForPath(path, int64(buf.Len()), 2000)
	if err != nil || third == "" {
		t.Fatalf("mtime 变化后应重新生成: err=%v", err)
	}
	if got := s.thumbCacheStats(); got != 2 {
		t.Fatalf("mtime 变化应新增缓存条目，实际 %d", got)
	}
	s.evictThumbCache(path)
	if got := s.thumbCacheStats(); got != 0 {
		t.Fatalf("evict 后对应路径缓存应清空，实际 %d", got)
	}
}

func TestImageDimensions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dim.png")
	var buf bytes.Buffer
	if err := png.Encode(&buf, makeTestImage(640, 360)); err != nil {
		t.Fatalf("编码 PNG 失败: %v", err)
	}
	if err := writeFileForTest(path, buf.Bytes()); err != nil {
		t.Fatalf("写文件失败: %v", err)
	}
	w, h := imageDimensions(path)
	if w != 640 || h != 360 {
		t.Fatalf("应读出 640x360，实际 %dx%d", w, h)
	}
	if w, h := imageDimensions(filepath.Join(dir, "missing.png")); w != 0 || h != 0 {
		t.Fatalf("不存在的文件应返回 0,0，实际 %d,%d", w, h)
	}
}
