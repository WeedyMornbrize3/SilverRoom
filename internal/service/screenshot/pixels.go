// internal/service/screenshot/pixels.go
//
// 截图像素处理纯函数（与平台无关，单测直接覆盖）：
//   - GDI 32 位 BGRA（top-down）→ image.RGBA（强制不透明）；
//   - 裁剪到客户区矩形；
//   - 空画面（全黑）判定：PrintWindow 失败时经常返回一张全黑位图，要能识别并回退。
package screenshot

import "image"

// bgraToRGBA 把 GDI GetDIBits 读回的 32 位 BGRA（top-down，每像素 4 字节）转成 *image.RGBA。
// 位图的 alpha 通道在 PrintWindow / BitBlt 下不可靠（常见为 0），统一强制写成 255。
func bgraToRGBA(pixels []byte, width, height int) *image.RGBA {
	if width <= 0 || height <= 0 {
		return image.NewRGBA(image.Rect(0, 0, 0, 0))
	}
	if len(pixels) < width*height*4 {
		// 防御：调用方应保证长度足够；不足时按可用数据尽量构造，不 panic。
		height = len(pixels) / (width * 4)
		if height <= 0 {
			return image.NewRGBA(image.Rect(0, 0, 0, 0))
		}
	}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		srcRow := pixels[y*width*4 : (y+1)*width*4]
		dstRow := img.Pix[y*img.Stride : y*img.Stride+width*4]
		for x := 0; x < width; x++ {
			s := x * 4
			d := x * 4
			dstRow[d] = srcRow[s+2]   // R
			dstRow[d+1] = srcRow[s+1] // G
			dstRow[d+2] = srcRow[s]   // B
			dstRow[d+3] = 255         // A
		}
	}
	return img
}

// cropRGBA 裁剪出 rect 区域的 RGBA（返回独立拷贝，不引用原图大数组，便于原图尽快释放）。
func cropRGBA(img *image.RGBA, rect image.Rectangle) *image.RGBA {
	if img == nil {
		return image.NewRGBA(image.Rect(0, 0, 0, 0))
	}
	rect = rect.Intersect(img.Bounds())
	w, h := rect.Dx(), rect.Dy()
	if w <= 0 || h <= 0 {
		return image.NewRGBA(image.Rect(0, 0, 0, 0))
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		srcStart := img.PixOffset(rect.Min.X, rect.Min.Y+y)
		dstStart := y * out.Stride
		copy(out.Pix[dstStart:dstStart+w*4], img.Pix[srcStart:srcStart+w*4])
	}
	return out
}

// blankPixelThreshold 是「算作非空画面」的单通道阈值：RGB 都 ≤ 该值视为黑色像素。
// 留一点余量（GDI 抓黑屏时个别像素可能有 1~3 的噪声）。
const blankPixelThreshold = 6

// isLikelyBlank 判断画面是否近似全黑（采样最多约 4096 个点，避免大图全量扫描）。
func isLikelyBlank(img *image.RGBA) bool {
	if img == nil {
		return true
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return true
	}
	const maxSamples = 4096
	step := 1
	for (w/step)*(h/step) > maxSamples {
		step++
	}
	for y := 0; y < h; y += step {
		rowStart := img.PixOffset(bounds.Min.X, bounds.Min.Y+y)
		for x := 0; x < w; x += step {
			off := rowStart + x*4
			if img.Pix[off] > blankPixelThreshold || img.Pix[off+1] > blankPixelThreshold || img.Pix[off+2] > blankPixelThreshold {
				return false
			}
		}
	}
	return true
}
