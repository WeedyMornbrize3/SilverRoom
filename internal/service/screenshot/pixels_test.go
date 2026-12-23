// internal/service/screenshot/pixels_test.go
//
// 像素处理测试：BGRA 转 RGBA、越界裁剪、空画面判定。

package screenshot

import (
	"image"
	"image/color"
	"testing"
)

func TestBGRAtoRGBA(t *testing.T) {
	// 2x1：第一个像素 BGRA=(10,20,30,0) → RGBA=(30,20,10,255)
	pixels := []byte{
		10, 20, 30, 0,
		40, 50, 60, 128,
	}
	img := bgraToRGBA(pixels, 2, 1)
	if got := img.Bounds().Dx(); got != 2 {
		t.Fatalf("宽应为 2，实际 %d", got)
	}
	if got := img.RGBAAt(0, 0); got != (color.RGBA{R: 30, G: 20, B: 10, A: 255}) {
		t.Fatalf("像素 0 转换错误: %+v", got)
	}
	if got := img.RGBAAt(1, 0); got != (color.RGBA{R: 60, G: 50, B: 40, A: 255}) {
		t.Fatalf("像素 1 转换错误（alpha 应强制 255）: %+v", got)
	}

	if img := bgraToRGBA(nil, 0, 0); img.Bounds().Dx() != 0 {
		t.Fatal("无效尺寸应返回空图")
	}
}

func TestCropRGBA(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 4, 3))
	for y := 0; y < 3; y++ {
		for x := 0; x < 4; x++ {
			src.SetRGBA(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 1, A: 255})
		}
	}
	out := cropRGBA(src, image.Rect(1, 1, 3, 3))
	if out.Bounds().Dx() != 2 || out.Bounds().Dy() != 2 {
		t.Fatalf("裁剪尺寸应为 2x2，实际 %v", out.Bounds())
	}
	if got := out.RGBAAt(0, 0); got.R != 1 || got.G != 1 {
		t.Fatalf("裁剪原点像素错误: %+v", got)
	}
	if got := out.RGBAAt(1, 1); got.R != 2 || got.G != 2 {
		t.Fatalf("裁剪右下像素错误: %+v", got)
	}
	// 越界裁剪应返回空图而不是 panic
	if empty := cropRGBA(src, image.Rect(10, 10, 20, 20)); empty.Bounds().Dx() != 0 {
		t.Fatal("越界裁剪应返回空图")
	}
}

func TestIsLikelyBlank(t *testing.T) {
	black := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for i := 0; i < len(black.Pix); i += 4 {
		black.Pix[i+3] = 255
	}
	if !isLikelyBlank(black) {
		t.Fatal("全黑图应判定为空画面")
	}
	// 极暗噪声仍算空
	noisy := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for i := 0; i < len(noisy.Pix); i += 4 {
		noisy.Pix[i] = 2
		noisy.Pix[i+1] = 3
		noisy.Pix[i+2] = 1
		noisy.Pix[i+3] = 255
	}
	if !isLikelyBlank(noisy) {
		t.Fatal("接近全黑的噪声图应判定为空画面")
	}
	// 一个亮点就不算空
	noisy.SetRGBA(7, 7, color.RGBA{R: 200, G: 0, B: 0, A: 255})
	if isLikelyBlank(noisy) {
		t.Fatal("有亮像素的画面不应判定为空")
	}
	if !isLikelyBlank(nil) {
		t.Fatal("nil 图应判定为空")
	}
}
