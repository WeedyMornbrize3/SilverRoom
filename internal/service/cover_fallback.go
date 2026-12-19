// internal/service/cover_fallback.go
//
// 封面显示层的双向兜底（2026-12-18 用户要求）：
//   - hero 缺 → 用 cover 顶（原有逻辑在前端库页轮播 / 详情页背景）；
//   - cover 缺 → 用本地 hero（数据源截图）居中裁成 2:3 顶上。
//
// 为什么放后端而不让前端直接拿 hero 图：卡片是 2:3，hero 是 16:9，前端 <img
// object-fit:cover 也能裁，但要把几百 KB 的 hero 按卡片数量传进 WebView；这里一次裁好
// 300×450 的 JPEG（约 10~20KB），对所有读封面的入口（库页卡片、/works 竖版小图）自动生效。
//
// 这是**显示兜底，不写库**：真封面补下来之后 CoverDataURL 会优先读真封面，
// 所以不需要清理任何缓存文件。
package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/gif"
	_ "image/png"
	"os"
	"strings"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// heroCoverDataURL 把本地 hero 居中裁成 2:3 封面 data URL；没有可用 hero 返回空串。
func (s *LibraryService) heroCoverDataURL(source, workID string) string {
	path := ""
	if row := s.findWorkRow(context.Background(), source, workID); row != nil {
		path = strings.TrimSpace(row.HeroAbsPath)
	}
	if path == "" {
		if found, ok := findHeroImageFile(s.ensureMeta().CoversDir(), source, workID); ok {
			path = found
		}
	}
	if path == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return ""
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return ""
	}
	cropped := centerCrop23(img)
	if cropped == nil {
		return ""
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, cropped, &jpeg.Options{Quality: 82}); err != nil {
		return ""
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

// centerCrop23 居中裁成 2:3 并缩到 300×450。
func centerCrop23(src image.Image) image.Image {
	bounds := src.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	cropW, cropH := w, h
	if w*3 > h*2 {
		cropW = h * 2 / 3
	} else {
		cropH = w * 3 / 2
	}
	left := bounds.Min.X + (w-cropW)/2
	top := bounds.Min.Y + (h-cropH)/2
	rect := image.Rect(left, top, left+cropW, top+cropH)

	out := image.NewRGBA(image.Rect(0, 0, 300, 450))
	// 先用底色填充，避免某些边缘采样留下透明像素（JPEG 不支持 alpha）
	for y := 0; y < 450; y++ {
		for x := 0; x < 300; x++ {
			out.SetRGBA(x, y, color.RGBA{R: 20, G: 22, B: 28, A: 255})
		}
	}
	draw.ApproxBiLinear.Scale(out, out.Bounds(), src, rect, draw.Over, nil)
	return out
}
