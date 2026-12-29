package desktop

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"one2drive/internal/engine"
)

func TestRenderBrandPNGAndBuildICO(t *testing.T) {
	for _, size := range []int{32, 256} {
		data, err := RenderBrandPNG(size)
		if err != nil {
			t.Fatalf("RenderBrandPNG(%d) failed: %v", size, err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("decode PNG(%d) failed: %v", size, err)
		}
		b := img.Bounds()
		if b.Dx() != size || b.Dy() != size {
			t.Fatalf("PNG(%d) got bounds %dx%d", size, b.Dx(), b.Dy())
		}
	}

	ico, err := BuildICO()
	if err != nil {
		t.Fatalf("BuildICO failed: %v", err)
	}
	if len(ico) < 6+32 {
		t.Fatalf("ICO too short: %d", len(ico))
	}
	reserved := binary.LittleEndian.Uint16(ico[0:2])
	imgType := binary.LittleEndian.Uint16(ico[2:4])
	count := binary.LittleEndian.Uint16(ico[4:6])
	if reserved != 0 || imgType != 1 || count != 2 {
		t.Fatalf("unexpected ICO header reserved=%d type=%d count=%d", reserved, imgType, count)
	}
}

func TestDrawIconsAndProviderLogos(t *testing.T) {
	allIcons := []iconKind{
		icoNone, icoDashboard, icoTransfer, icoCloud, icoHistory, icoSettings,
		icoPlay, icoPause, icoStop, icoSearch, icoFolder, icoPlus,
		icoRefresh, icoTrash, icoExternal, icoClose, icoArrowRight,
		icoSun, icoMoon, icoCheck, icoShield, icoDatabase, icoFiles,
		icoZap, icoKey, icoDownload,
	}
	fg := color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
	bg := color.NRGBA{R: 0x1E, G: 0x29, B: 0x3B, A: 0xFF}

	var ops op.Ops
	gtx := layout.Context{
		Ops:         &ops,
		Metric:      unit.Metric{PxPerDp: 1.0, PxPerSp: 1.0},
		Constraints: layout.Constraints{Max: image.Pt(256, 256)},
	}

	for _, kind := range allIcons {
		ops.Reset()
		dims := drawIcon(gtx, kind, unit.Dp(18), fg)
		if kind != icoNone && (dims.Size.X != 18 || dims.Size.Y != 18) {
			t.Fatalf("drawIcon(%d) got size %v, want 18x18", kind, dims.Size)
		}
		if kind != icoNone {
			ops.Reset()
			tileDims := iconTile(gtx, kind, unit.Dp(36), unit.Dp(18), bg, fg)
			if tileDims.Size.X != 36 || tileDims.Size.Y != 36 {
				t.Fatalf("iconTile(%d) got size %v, want 36x36", kind, tileDims.Size)
			}
		}
	}

	for _, provider := range []string{engine.ProviderGoogle, engine.ProviderMicrosoft, engine.ProviderLocal} {
		ops.Reset()
		dims := drawProviderLogo(gtx, provider, unit.Dp(32))
		if dims.Size.X != 32 || dims.Size.Y != 32 {
			t.Fatalf("drawProviderLogo(%q) got size %v, want 32x32", provider, dims.Size)
		}
	}
}

func TestAnimatedProgressWidgets(t *testing.T) {
	track := color.NRGBA{R: 0x1E, G: 0x29, B: 0x3B, A: 0xFF}
	fill := color.NRGBA{R: 0x3B, G: 0x82, B: 0xF6, A: 0xFF}

	var ops op.Ops
	gtx := layout.Context{
		Ops:         &ops,
		Metric:      unit.Metric{PxPerDp: 1.0, PxPerSp: 1.0},
		Constraints: layout.Constraints{Max: image.Pt(240, 120)},
		Now:         time.Unix(1700000000, 400*int64(time.Millisecond)),
	}

	ops.Reset()
	if dims := indeterminateProgressBar(gtx, unit.Dp(10), track, fill); dims.Size.X != 240 || dims.Size.Y != 10 {
		t.Fatalf("indeterminateProgressBar got %v, want 240x10", dims.Size)
	}
	ops.Reset()
	if dims := animatedProgressBar(gtx, 0, unit.Dp(12), track, fill, true); dims.Size.X != 240 || dims.Size.Y != 12 {
		t.Fatalf("animatedProgressBar(0, active) got %v, want 240x12", dims.Size)
	}
	ops.Reset()
	if dims := animatedProgressBar(gtx, 0.5, unit.Dp(12), track, fill, true); dims.Size.X != 240 || dims.Size.Y != 12 {
		t.Fatalf("animatedProgressBar(0.5, active) got %v, want 240x12", dims.Size)
	}
	ops.Reset()
	if dims := animatedProgressBar(gtx, 0.5, unit.Dp(8), track, fill, false); dims.Size.X != 240 || dims.Size.Y != 8 {
		t.Fatalf("animatedProgressBar(0.5, inactive) got %v, want 240x8", dims.Size)
	}
	ops.Reset()
	if dims := pulsingDot(gtx, unit.Dp(12), fill); dims.Size.X != 12 || dims.Size.Y != 12 {
		t.Fatalf("pulsingDot got %v, want 12x12", dims.Size)
	}
}
