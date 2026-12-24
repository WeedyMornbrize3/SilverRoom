// internal/service/screenshot/osd_logic_test.go
//
// 截图提醒 OSD 纯逻辑测试：窗口内定位、显示时长、圆角底色/对勾/文字像素合成。

package screenshot

import (
	"testing"
	"time"
)

func TestComputeOSDPosition(t *testing.T) {
	cases := []struct {
		name         string
		l, top, r, b int32
		w, h, margin int
		wantX, wantY int32
	}{
		{name: "常规窗口贴右上角内缩", l: 100, top: 100, r: 2020, b: 1180, w: osdWidth, h: osdHeight, margin: osdMargin, wantX: 2020 - 132 - 24, wantY: 124},
		{name: "刚好放下的最小窗口", l: 0, top: 0, r: 180, b: 68, w: osdWidth, h: osdHeight, margin: osdMargin, wantX: 24, wantY: 24},
		{name: "窗口比 OSD 还窄小贴左上角", l: 10, top: 20, r: 110, b: 50, w: osdWidth, h: osdHeight, margin: osdMargin, wantX: 10, wantY: 20},
		{name: "负坐标多显示器", l: -1920, top: -200, r: 0, b: 880, w: osdWidth, h: osdHeight, margin: osdMargin, wantX: -156, wantY: -176},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			x, y := computeOSDPosition(c.l, c.top, c.r, c.b, c.w, c.h, c.margin)
			if x != c.wantX || y != c.wantY {
				t.Fatalf("位置应为 (%d,%d)，实际 (%d,%d)", c.wantX, c.wantY, x, y)
			}
		})
	}
}

func TestOSDDurationAndDeadline(t *testing.T) {
	if osdDuration != 2500*time.Millisecond {
		t.Fatalf("显示时长应为 2500ms，实际 %v", osdDuration)
	}
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.Local)
	first := osdDeadline(now)
	if got := first.Sub(now); got != osdDuration {
		t.Fatalf("截止时刻应比请求晚 %v，实际 %v", osdDuration, got)
	}
	later := now.Add(1500 * time.Millisecond)
	second := osdDeadline(later)
	if !second.After(first) {
		t.Fatalf("连续请求应以最新一次重新计时：first=%v second=%v", first, second)
	}
	if got := second.Sub(later); got != osdDuration {
		t.Fatalf("重置后截止时刻应再晚 %v，实际 %v", osdDuration, got)
	}
}

func TestRenderOSDBackground(t *testing.T) {
	buf := make([]byte, osdWidth*osdHeight*4)
	renderOSDBackground(buf, osdWidth, osdHeight)

	pixel := func(x, y int) (b, g, r, a byte) {
		i := (y*osdWidth + x) * 4
		return buf[i], buf[i+1], buf[i+2], buf[i+3]
	}

	t.Run("圆角外透明", func(t *testing.T) {
		_, _, _, a := pixel(0, 0)
		if a != 0 {
			t.Fatalf("左上角圆角外应完全透明，实际 alpha=%d", a)
		}
	})

	t.Run("底色深色半透明", func(t *testing.T) {
		b, g, r, a := pixel(100, 22)
		if a != osdBgAlpha {
			t.Fatalf("底色 alpha 应为 %d，实际 %d", osdBgAlpha, a)
		}
		if r > 40 || g > 40 || b > 40 {
			t.Fatalf("底色应接近深色，实际 B=%d G=%d R=%d", b, g, r)
		}
		if r < 10 || g < 10 || b < 10 {
			t.Fatalf("底色预乘后不应接近纯黑，实际 B=%d G=%d R=%d", b, g, r)
		}
	})

	t.Run("绿色对勾叠在底色上", func(t *testing.T) {
		b, g, r, a := pixel(20, 26)
		if a < 240 {
			t.Fatalf("对勾中心应接近不透明，实际 alpha=%d", a)
		}
		if g <= r || g <= b {
			t.Fatalf("对勾中心应绿色分量最高，实际 B=%d G=%d R=%d", b, g, r)
		}
	})

	t.Run("尺寸非法不写入不崩溃", func(t *testing.T) {
		renderOSDBackground(make([]byte, 3), osdWidth, osdHeight)
		renderOSDBackground(nil, 0, 0)
	})
}

func TestCompositeOSDText(t *testing.T) {
	w, h := 4, 2
	buf := make([]byte, w*h*4)
	renderOSDBackground(buf, w, h)
	mask := make([]byte, w*h)
	mask[0] = 255
	mask[1] = 128

	i0 := 0
	before := append([]byte(nil), buf...)
	compositeOSDText(buf, mask, w, h)

	if buf[i0] != 255 || buf[i0+1] != 255 || buf[i0+2] != 255 || buf[i0+3] != 255 {
		t.Fatalf("全覆盖文字应为不透明白色，实际 BGRA=%v", buf[i0:i0+4])
	}
	if string(buf[i0+4:i0+8]) == string(before[i0+4:i0+8]) {
		t.Fatalf("半覆盖文字应与底色混合，实际 BGRA=%v 原=%v", buf[i0+4:i0+8], before[i0+4:i0+8])
	}
	if string(buf[i0+8:i0+12]) != string(before[i0+8:i0+12]) {
		t.Fatalf("遮罩为 0 的像素不应被修改，实际 BGRA=%v 原=%v", buf[i0+8:i0+12], before[i0+8:i0+12])
	}
	// 遮罩长度不足或尺寸非法时不写入。
	snapshot := append([]byte(nil), buf...)
	compositeOSDText(buf, make([]byte, 1), w, h)
	if string(buf) != string(snapshot) {
		t.Fatal("遮罩长度不足时不应修改像素")
	}
}
