// internal/service/screenshot/thumb.go
//
// 截图缩略图与尺寸读取：
//   - 列表缩略图固定宽约 360px 的 JPEG data URL；
//   - 按「路径 + 修改时间纳秒 + 文件大小」做内存缓存，文件被替换/覆盖会自动失效；
//   - 同时读出原图像素宽高（只读图片头 DecodeConfig，不解码整张图），给前端灯箱占位。
package screenshot

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"strings"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	// thumbMaxWidth 是列表缩略图的目标宽度（「宽约 360px」）：原图更窄时不放大。
	thumbMaxWidth = 360
	// thumbJPEGQuality 缩略图 JPEG 质量：列表小图不需要高保真。
	thumbJPEGQuality = 80
	// thumbCacheLimit 是缩略图内存缓存的最大条数，超过时随机淘汰一条，避免长期运行无限增长。
	thumbCacheLimit = 500
)

// thumbEntry 是缓存里的一条缩略图（data URL）。
type thumbEntry struct {
	dataURL string
}

// thumbCacheKey 生成缓存键：路径 + 修改时间纳秒 + 文件大小。
// 文件被覆盖（mtime/size 变化）会得到新键，旧缩略图自然不再命中。
func thumbCacheKey(path string, size int64, modTimeUnixNano int64) string {
	return fmt.Sprintf("%s|%d|%d", path, modTimeUnixNano, size)
}

// thumbnailForPath 取（或生成并缓存）某张截图的缩略图 data URL。
func (s *ScreenshotService) thumbnailForPath(path string, size int64, modTimeUnixNano int64) (string, error) {
	clean := path
	key := thumbCacheKey(clean, size, modTimeUnixNano)

	s.thumbMu.Lock()
	if s.thumbCache != nil {
		if entry, ok := s.thumbCache[key]; ok {
			s.thumbMu.Unlock()
			return entry.dataURL, nil
		}
	}
	s.thumbMu.Unlock()

	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("读取截图失败: %w", err)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("解码截图失败: %w", err)
	}
	dataURL, err := encodeThumbDataURL(img)
	if err != nil {
		return "", err
	}

	s.thumbMu.Lock()
	if s.thumbCache == nil {
		s.thumbCache = make(map[string]thumbEntry)
	}
	if len(s.thumbCache) >= thumbCacheLimit {
		// 简单淘汰：随机删一条（map 遍历顺序随机），代价可控且实现简单。
		for k := range s.thumbCache {
			delete(s.thumbCache, k)
			break
		}
	}
	s.thumbCache[key] = thumbEntry{dataURL: dataURL}
	s.thumbMu.Unlock()
	return dataURL, nil
}

// evictThumbCache 删除某个路径对应的所有缩略图缓存（删除文件后调用）。
func (s *ScreenshotService) evictThumbCache(path string) {
	prefix := path + "|"
	s.thumbMu.Lock()
	defer s.thumbMu.Unlock()
	for k := range s.thumbCache {
		if strings.HasPrefix(k, prefix) {
			delete(s.thumbCache, k)
		}
	}
}

// encodeThumbDataURL 把任意图片缩到宽 ≤ thumbMaxWidth，编码为 JPEG data URL。
// 纯函数（不依赖 Windows / 服务状态），单测直接覆盖。
func encodeThumbDataURL(img image.Image) (string, error) {
	if img == nil {
		return "", fmt.Errorf("图片为空")
	}
	thumb := resizeToWidth(img, thumbMaxWidth)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, thumb, &jpeg.Options{Quality: thumbJPEGQuality}); err != nil {
		return "", fmt.Errorf("编码缩略图失败: %w", err)
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

// resizeToWidth 按比例缩到宽 ≤ maxWidth（原图更窄保持原尺寸，不放大）。
// 使用 x/image/draw 的 CatmullRom（已在 go.mod，不新增依赖）。
func resizeToWidth(img image.Image, maxWidth int) image.Image {
	bounds := img.Bounds()
	srcW, srcH := bounds.Dx(), bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	if maxWidth <= 0 || srcW <= maxWidth {
		dst := image.NewRGBA(image.Rect(0, 0, srcW, srcH))
		xdraw.Draw(dst, dst.Bounds(), img, bounds.Min, xdraw.Src)
		return dst
	}
	dstW := maxWidth
	dstH := srcH * dstW / srcW
	if dstH < 1 {
		dstH = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, bounds, xdraw.Src, nil)
	return dst
}

// imageDimensions 只读图片头拿像素宽高（用于前端灯箱按真实宽高比占位）。
// 读不到（文件损坏/格式不支持）返回 0, 0，不当作列表失败。
func imageDimensions(path string) (int, int) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}

// thumbCacheStats 仅单测使用：返回当前缓存条数。
func (s *ScreenshotService) thumbCacheStats() int {
	s.thumbMu.Lock()
	defer s.thumbMu.Unlock()
	return len(s.thumbCache)
}
