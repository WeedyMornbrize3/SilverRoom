// internal/service/screenshot/osd_logic.go
//
// 截图提醒 OSD 的纯逻辑（与平台无关）：游戏窗口内定位、显示时长、圆角底色/对勾/文字的像素合成。
// Windows 窗口与 GDI 文字遮罩见 osd_windows.go，保存成功后的调用点见 service.go。

package screenshot

import (
	"math"
	"time"
)

const (
	osdWidth  = 132 // OSD 宽（像素）
	osdHeight = 44  // OSD 高（像素）
	osdRadius = 10  // 圆角半径（像素）
	osdMargin = 24  // 距游戏窗口上边与右边的内缩（像素）
	// osdDuration 是 OSD 自动隐藏前的显示时长；连续截图时从最新一次重新计时。
	osdDuration = 2500 * time.Millisecond

	osdText       = "截图已保存"
	osdFontFace   = "Microsoft YaHei UI"
	osdFontHeight = 15  // 文字像素高度
	osdTextLeft   = 37  // 文字区域左边界（像素）
	osdTextRight  = 120 // 文字区域右边界（像素）
	osdTextR      = 255
	osdTextG      = 255
	osdTextB      = 255
	osdBgR        = 24
	osdBgG        = 24
	osdBgB        = 27
	osdBgAlpha    = 210 // 底色不透明度（0-255）
	osdCheckR     = 74
	osdCheckG     = 222
	osdCheckB     = 128
	osdCheckHalfW = 1.4 // 对勾描边半宽（像素）
)

// osdCheckPoints 是绿色对勾折线的顶点坐标（像素，OSD 左上为原点）。
var osdCheckPoints = [3][2]float64{
	{16.5, 22.5},
	{20.5, 26.5},
	{27.5, 18.0},
}

// computeOSDPosition 返回 OSD 左上角的屏幕坐标：位于游戏窗口右上角内缩 margin 处；
// 窗口比 OSD 还小时贴窗口左上角，不越出窗口。
func computeOSDPosition(windowLeft, windowTop, windowRight, windowBottom int32, osdW, osdH, margin int) (x, y int32) {
	x = windowRight - int32(osdW) - int32(margin)
	if minX := windowLeft + int32(margin); x < minX {
		x = minX
	}
	if maxX := windowRight - int32(osdW); x > maxX {
		x = maxX
	}
	if x < windowLeft {
		x = windowLeft
	}
	y = windowTop + int32(margin)
	if maxY := windowBottom - int32(osdH); y > maxY {
		y = maxY
	}
	if y < windowTop {
		y = windowTop
	}
	return x, y
}

// osdDeadline 返回一次显示请求的隐藏时刻；连续显示以最新请求重新计时。
func osdDeadline(now time.Time) time.Time {
	return now.Add(osdDuration)
}

// renderOSDBackground 在 buf（OSD 宽高、BGRA 预乘 alpha，每像素 4 字节）上画圆角半透明底与对勾。
// 边界：buf 长度不足或尺寸非法时直接返回，不写入。
func renderOSDBackground(buf []byte, w, h int) {
	if w <= 0 || h <= 0 || len(buf) < w*h*4 {
		return
	}
	for py := 0; py < h; py++ {
		for px := 0; px < w; px++ {
			base := roundedRectCoverage(float64(px)+0.5, float64(py)+0.5, float64(w), float64(h), osdRadius)
			if base <= 0 {
				continue
			}
			alpha := float64(osdBgAlpha) / 255 * base
			r := float64(osdBgR) * alpha
			g := float64(osdBgG) * alpha
			b := float64(osdBgB) * alpha
			if cc := osdCheckCoverage(float64(px)+0.5, float64(py)+0.5); cc > 0 {
				r = float64(osdCheckR)*cc + r*(1-cc)
				g = float64(osdCheckG)*cc + g*(1-cc)
				b = float64(osdCheckB)*cc + b*(1-cc)
				alpha = cc + alpha*(1-cc)
			}
			i := (py*w + px) * 4
			buf[i] = clampByte(b)
			buf[i+1] = clampByte(g)
			buf[i+2] = clampByte(r)
			buf[i+3] = clampByte(alpha * 255)
		}
	}
}

// compositeOSDText 把 GDI 生成的文字覆盖率遮罩（每像素 1 字节，0-255）按白色叠加到 buf 上。
func compositeOSDText(buf, mask []byte, w, h int) {
	if w <= 0 || h <= 0 || len(buf) < w*h*4 || len(mask) < w*h {
		return
	}
	for i := 0; i < w*h; i++ {
		m := float64(mask[i]) / 255
		if m <= 0 {
			continue
		}
		p := i * 4
		buf[p] = clampByte(float64(osdTextB)*m + float64(buf[p])*(1-m))
		buf[p+1] = clampByte(float64(osdTextG)*m + float64(buf[p+1])*(1-m))
		buf[p+2] = clampByte(float64(osdTextR)*m + float64(buf[p+2])*(1-m))
		buf[p+3] = clampByte(255*m + float64(buf[p+3])*(1-m))
	}
}

// roundedRectCoverage 返回像素中心 (px,py) 落在圆角矩形内的覆盖率（0-1，边界抗锯齿）。
func roundedRectCoverage(px, py, w, h, radius float64) float64 {
	if radius > w/2 {
		radius = w / 2
	}
	if radius > h/2 {
		radius = h / 2
	}
	halfW, halfH := w/2, h/2
	dx := math.Abs(px-halfW) - (halfW - radius)
	dy := math.Abs(py-halfH) - (halfH - radius)
	if dx < 0 {
		dx = 0
	}
	if dy < 0 {
		dy = 0
	}
	dist := math.Hypot(dx, dy) - radius
	return clamp01(0.5 - dist)
}

// osdCheckCoverage 返回像素中心 (px,py) 落在对勾描边内的覆盖率（0-1，端点圆头）。
func osdCheckCoverage(px, py float64) float64 {
	best := math.Inf(1)
	for i := 1; i < len(osdCheckPoints); i++ {
		a, b := osdCheckPoints[i-1], osdCheckPoints[i]
		if d := segmentDistance(px, py, a[0], a[1], b[0], b[1]); d < best {
			best = d
		}
	}
	return clamp01(osdCheckHalfW + 0.5 - best)
}

// segmentDistance 返回点 (px,py) 到线段 (ax,ay)-(bx,by) 的最短距离。
func segmentDistance(px, py, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	if dx == 0 && dy == 0 {
		return math.Hypot(px-ax, py-ay)
	}
	t := ((px-ax)*dx + (py-ay)*dy) / (dx*dx + dy*dy)
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return math.Hypot(px-(ax+t*dx), py-(ay+t*dy))
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func clampByte(v float64) byte {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return byte(v + 0.5)
}
