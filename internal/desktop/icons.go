package desktop

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"one2drive/internal/engine"
)

type iconKind int

const (
	icoNone iconKind = iota
	icoDashboard
	icoTransfer
	icoCloud
	icoHistory
	icoSettings
	icoPlay
	icoPause
	icoStop
	icoSearch
	icoFolder
	icoPlus
	icoRefresh
	icoTrash
	icoExternal
	icoClose
	icoArrowRight
	icoSun
	icoMoon
	icoCheck
	icoShield
	icoDatabase
	icoFiles
	icoZap
	icoKey
	icoDownload
)

func scalePt(x, y, s float32) f32.Point {
	return f32.Pt(x*s, y*s)
}

func addCirclePath(p *clip.Path, cx, cy, r, s float32) {
	const kappa = 0.55228475
	k := r * kappa
	p.MoveTo(scalePt(cx+r, cy, s))
	p.CubeTo(scalePt(cx+r, cy+k, s), scalePt(cx+k, cy+r, s), scalePt(cx, cy+r, s))
	p.CubeTo(scalePt(cx-k, cy+r, s), scalePt(cx-r, cy+k, s), scalePt(cx-r, cy, s))
	p.CubeTo(scalePt(cx-r, cy-k, s), scalePt(cx-k, cy-r, s), scalePt(cx, cy-r, s))
	p.CubeTo(scalePt(cx+k, cy-r, s), scalePt(cx+r, cy-k, s), scalePt(cx+r, cy, s))
	p.Close()
}

func addRoundRectPath(p *clip.Path, x1, y1, x2, y2, r, s float32) {
	const kappa = 0.55228475
	k := r * kappa
	p.MoveTo(scalePt(x1+r, y1, s))
	p.LineTo(scalePt(x2-r, y1, s))
	p.CubeTo(scalePt(x2-r+k, y1, s), scalePt(x2, y1+r-k, s), scalePt(x2, y1+r, s))
	p.LineTo(scalePt(x2, y2-r, s))
	p.CubeTo(scalePt(x2, y2-r+k, s), scalePt(x2-r+k, y2, s), scalePt(x2-r, y2, s))
	p.LineTo(scalePt(x1+r, y2, s))
	p.CubeTo(scalePt(x1+r-k, y2, s), scalePt(x1, y2-r+k, s), scalePt(x1, y2-r, s))
	p.LineTo(scalePt(x1, y1+r, s))
	p.CubeTo(scalePt(x1, y1+r-k, s), scalePt(x1+r-k, y1, s), scalePt(x1+r, y1, s))
	p.Close()
}

func addPolyPath(p *clip.Path, s float32, pts ...float32) {
	if len(pts) < 4 {
		return
	}
	p.MoveTo(scalePt(pts[0], pts[1], s))
	for i := 2; i+1 < len(pts); i += 2 {
		p.LineTo(scalePt(pts[i], pts[i+1], s))
	}
	p.Close()
}

func fillPath(gtx layout.Context, col color.NRGBA, p *clip.Path) {
	paint.FillShape(gtx.Ops, col, clip.Outline{Path: p.End()}.Op())
}

func strokePath(gtx layout.Context, col color.NRGBA, width float32, p *clip.Path) {
	paint.FillShape(gtx.Ops, col, clip.Stroke{Path: p.End(), Width: width}.Op())
}

// drawProviderLogo renders crisp GPU vector logos for Google Drive, OneDrive, and local/virtual drives.
func drawProviderLogo(gtx layout.Context, provider string, sizeDp unit.Dp) layout.Dimensions {
	px := gtx.Dp(sizeDp)
	if px < 8 {
		px = 8
	}
	s := float32(px) / 24.0

	switch provider {
	case engine.ProviderGoogle:
		// Classic flat Google Drive 3-ribbon triangle.
		// Yellow (top-right)
		var yellow clip.Path
		yellow.Begin(gtx.Ops)
		addPolyPath(&yellow, s, 8.5, 3.0, 15.5, 3.0, 22.0, 14.2, 15.0, 14.2)
		fillPath(gtx, hex(0xF4B400), &yellow)

		// Blue (bottom)
		var blue clip.Path
		blue.Begin(gtx.Ops)
		addPolyPath(&blue, s, 9.0, 14.2, 22.0, 14.2, 18.5, 20.2, 5.5, 20.2)
		fillPath(gtx, hex(0x4285F4), &blue)

		// Green (left, overlapping cleanly on exact seam)
		var green clip.Path
		green.Begin(gtx.Ops)
		addPolyPath(&green, s, 2.0, 14.2, 8.5, 3.0, 12.0, 9.0, 5.5, 20.2)
		fillPath(gtx, hex(0x0F9D58), &green)

	case engine.ProviderMicrosoft:
		// Official 3-layer Microsoft OneDrive blue cloud.
		// Layer 1: deep blue left/top dome
		var deep clip.Path
		deep.Begin(gtx.Ops)
		addCirclePath(&deep, 11.4, 10.6, 5.4, s)
		addCirclePath(&deep, 6.9, 13.7, 4.9, s)
		fillPath(gtx, hex(0x0364B8), &deep)

		// Layer 2: medium blue right lobe
		var mid clip.Path
		mid.Begin(gtx.Ops)
		addCirclePath(&mid, 16.5, 13.2, 4.6, s)
		addRoundRectPath(&mid, 7.0, 10.8, 17.2, 18.3, 3.5, s)
		fillPath(gtx, hex(0x0078D4), &mid)

		// Layer 3: bright sky-blue front base wave
		var bright clip.Path
		bright.Begin(gtx.Ops)
		addRoundRectPath(&bright, 2.0, 12.6, 22.0, 18.8, 3.1, s)
		fillPath(gtx, hex(0x28A8EA), &bright)

		// Soft left-side highlight curve matching OneDrive's diagonal sweep
		var sweep clip.Path
		sweep.Begin(gtx.Ops)
		addCirclePath(&sweep, 16.8, 14.5, 4.2, s)
		fillPath(gtx, hex(0x28A8EA), &sweep)

	default:
		// Drive Virtual / PC: 2-tone emerald folder with drive bar accent.
		var back clip.Path
		back.Begin(gtx.Ops)
		addRoundRectPath(&back, 2.0, 5.0, 11.0, 11.0, 1.8, s)
		addRoundRectPath(&back, 2.0, 7.0, 22.0, 19.5, 2.2, s)
		fillPath(gtx, hex(0x059669), &back)

		var front clip.Path
		front.Begin(gtx.Ops)
		addRoundRectPath(&front, 2.0, 9.2, 22.0, 19.5, 2.2, s)
		fillPath(gtx, hex(0x10B981), &front)

		var bar clip.Path
		bar.Begin(gtx.Ops)
		addRoundRectPath(&bar, 6.0, 13.8, 14.0, 15.6, 0.9, s)
		addCirclePath(&bar, 17.2, 14.7, 1.0, s)
		fillPath(gtx, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xD8}, &bar)
	}

	return layout.Dimensions{Size: image.Pt(px, px)}
}

// drawIcon renders a monochrome vector icon normalized to a 24x24 grid.
func drawIcon(gtx layout.Context, kind iconKind, sizeDp unit.Dp, col color.NRGBA) layout.Dimensions {
	if kind == icoNone {
		return layout.Dimensions{}
	}
	px := gtx.Dp(sizeDp)
	if px < 8 {
		px = 8
	}
	s := float32(px) / 24.0
	sw := float32(px) * (1.8 / 24.0)
	if sw < 1.2 {
		sw = 1.2
	}

	switch kind {
	case icoDashboard:
		var p clip.Path
		p.Begin(gtx.Ops)
		addRoundRectPath(&p, 3.5, 3.5, 10.5, 10.5, 1.8, s)
		addRoundRectPath(&p, 13.5, 3.5, 20.5, 10.5, 1.8, s)
		addRoundRectPath(&p, 3.5, 13.5, 10.5, 20.5, 1.8, s)
		addRoundRectPath(&p, 13.5, 13.5, 20.5, 20.5, 1.8, s)
		strokePath(gtx, col, sw, &p)

	case icoTransfer:
		var p clip.Path
		p.Begin(gtx.Ops)
		// Top arrow right
		p.MoveTo(scalePt(4, 8, s))
		p.LineTo(scalePt(19, 8, s))
		p.MoveTo(scalePt(15, 4.5, s))
		p.LineTo(scalePt(19.2, 8, s))
		p.LineTo(scalePt(15, 11.5, s))
		// Bottom arrow left
		p.MoveTo(scalePt(20, 16, s))
		p.LineTo(scalePt(5, 16, s))
		p.MoveTo(scalePt(9, 12.5, s))
		p.LineTo(scalePt(4.8, 16, s))
		p.LineTo(scalePt(9, 19.5, s))
		strokePath(gtx, col, sw, &p)

	case icoCloud:
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(scalePt(6.5, 18.5, s))
		p.LineTo(scalePt(18.0, 18.5, s))
		p.CubeTo(scalePt(20.6, 18.5, s), scalePt(22.0, 16.5, s), scalePt(21.8, 14.2, s))
		p.CubeTo(scalePt(21.6, 11.8, s), scalePt(19.6, 10.5, s), scalePt(17.6, 10.6, s))
		p.CubeTo(scalePt(17.0, 7.2, s), scalePt(14.0, 5.2, s), scalePt(10.8, 5.6, s))
		p.CubeTo(scalePt(8.0, 6.0, s), scalePt(6.2, 8.2, s), scalePt(6.0, 10.8, s))
		p.CubeTo(scalePt(3.6, 11.2, s), scalePt(2.2, 13.0, s), scalePt(2.4, 15.2, s))
		p.CubeTo(scalePt(2.6, 17.2, s), scalePt(4.3, 18.5, s), scalePt(6.5, 18.5, s))
		p.Close()
		strokePath(gtx, col, sw, &p)

	case icoHistory:
		var p clip.Path
		p.Begin(gtx.Ops)
		addCirclePath(&p, 12, 12, 8.5, s)
		p.MoveTo(scalePt(12, 7.2, s))
		p.LineTo(scalePt(12, 12.2, s))
		p.LineTo(scalePt(15.6, 14.2, s))
		strokePath(gtx, col, sw, &p)

	case icoSettings:
		var p clip.Path
		p.Begin(gtx.Ops)
		// 3 crisp equalizer/slider controls
		p.MoveTo(scalePt(4, 7, s))
		p.LineTo(scalePt(8, 7, s))
		p.MoveTo(scalePt(13, 7, s))
		p.LineTo(scalePt(20, 7, s))
		addCirclePath(&p, 10.5, 7, 2.2, s)

		p.MoveTo(scalePt(4, 12, s))
		p.LineTo(scalePt(13.5, 12, s))
		p.MoveTo(scalePt(18.5, 12, s))
		p.LineTo(scalePt(20, 12, s))
		addCirclePath(&p, 16, 12, 2.2, s)

		p.MoveTo(scalePt(4, 17, s))
		p.LineTo(scalePt(6.5, 17, s))
		p.MoveTo(scalePt(11.5, 17, s))
		p.LineTo(scalePt(20, 17, s))
		addCirclePath(&p, 9, 17, 2.2, s)
		strokePath(gtx, col, sw, &p)

	case icoPlay:
		var p clip.Path
		p.Begin(gtx.Ops)
		addPolyPath(&p, s, 6.5, 4.5, 20.0, 12.0, 6.5, 19.5)
		fillPath(gtx, col, &p)

	case icoPause:
		var p clip.Path
		p.Begin(gtx.Ops)
		addRoundRectPath(&p, 5.5, 4.5, 10.0, 19.5, 1.3, s)
		addRoundRectPath(&p, 14.0, 4.5, 18.5, 19.5, 1.3, s)
		fillPath(gtx, col, &p)

	case icoStop:
		var p clip.Path
		p.Begin(gtx.Ops)
		addRoundRectPath(&p, 5.5, 5.5, 18.5, 18.5, 2.0, s)
		fillPath(gtx, col, &p)

	case icoSearch:
		var p clip.Path
		p.Begin(gtx.Ops)
		addCirclePath(&p, 10.5, 10.5, 6.2, s)
		p.MoveTo(scalePt(15.2, 15.2, s))
		p.LineTo(scalePt(20.0, 20.0, s))
		strokePath(gtx, col, sw, &p)

	case icoFolder:
		var p clip.Path
		p.Begin(gtx.Ops)
		addPolyPath(&p, s, 3.0, 6.0, 9.2, 6.0, 11.4, 8.6, 21.0, 8.6, 21.0, 18.6, 3.0, 18.6)
		strokePath(gtx, col, sw, &p)

	case icoPlus:
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(scalePt(12, 5, s))
		p.LineTo(scalePt(12, 19, s))
		p.MoveTo(scalePt(5, 12, s))
		p.LineTo(scalePt(19, 12, s))
		strokePath(gtx, col, sw*1.15, &p)

	case icoRefresh:
		var p clip.Path
		p.Begin(gtx.Ops)
		// Upper arc (left -> top -> right)
		p.MoveTo(scalePt(4.5, 10.5, s))
		p.CubeTo(scalePt(5.2, 6.0, s), scalePt(9.0, 3.8, s), scalePt(13.2, 4.2, s))
		p.CubeTo(scalePt(16.0, 4.5, s), scalePt(18.2, 6.2, s), scalePt(19.4, 8.6, s))
		p.MoveTo(scalePt(19.6, 4.8, s))
		p.LineTo(scalePt(19.5, 9.0, s))
		p.LineTo(scalePt(15.4, 8.8, s))
		// Lower arc (right -> bottom -> left)
		p.MoveTo(scalePt(19.5, 13.5, s))
		p.CubeTo(scalePt(18.8, 18.0, s), scalePt(15.0, 20.2, s), scalePt(10.8, 19.8, s))
		p.CubeTo(scalePt(8.0, 19.5, s), scalePt(5.8, 17.8, s), scalePt(4.6, 15.4, s))
		p.MoveTo(scalePt(4.4, 19.2, s))
		p.LineTo(scalePt(4.5, 15.0, s))
		p.LineTo(scalePt(8.6, 15.2, s))
		strokePath(gtx, col, sw, &p)

	case icoTrash:
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(scalePt(4.5, 7.0, s))
		p.LineTo(scalePt(19.5, 7.0, s))
		p.MoveTo(scalePt(9.2, 7.0, s))
		p.LineTo(scalePt(9.2, 4.6, s))
		p.LineTo(scalePt(14.8, 4.6, s))
		p.LineTo(scalePt(14.8, 7.0, s))
		p.MoveTo(scalePt(6.5, 7.0, s))
		p.LineTo(scalePt(7.4, 19.6, s))
		p.LineTo(scalePt(16.6, 19.6, s))
		p.LineTo(scalePt(17.5, 7.0, s))
		p.MoveTo(scalePt(10.2, 10.6, s))
		p.LineTo(scalePt(10.2, 16.4, s))
		p.MoveTo(scalePt(13.8, 10.6, s))
		p.LineTo(scalePt(13.8, 16.4, s))
		strokePath(gtx, col, sw, &p)

	case icoExternal:
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(scalePt(11.0, 5.5, s))
		p.LineTo(scalePt(5.0, 5.5, s))
		p.LineTo(scalePt(5.0, 19.0, s))
		p.LineTo(scalePt(18.5, 19.0, s))
		p.LineTo(scalePt(18.5, 13.0, s))
		p.MoveTo(scalePt(14.0, 5.0, s))
		p.LineTo(scalePt(19.5, 5.0, s))
		p.LineTo(scalePt(19.5, 10.5, s))
		p.MoveTo(scalePt(19.3, 5.2, s))
		p.LineTo(scalePt(11.0, 13.5, s))
		strokePath(gtx, col, sw, &p)

	case icoClose:
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(scalePt(6, 6, s))
		p.LineTo(scalePt(18, 18, s))
		p.MoveTo(scalePt(18, 6, s))
		p.LineTo(scalePt(6, 18, s))
		strokePath(gtx, col, sw*1.1, &p)

	case icoArrowRight:
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(scalePt(4.5, 12, s))
		p.LineTo(scalePt(19.0, 12, s))
		p.MoveTo(scalePt(13.5, 6.5, s))
		p.LineTo(scalePt(19.2, 12, s))
		p.LineTo(scalePt(13.5, 17.5, s))
		strokePath(gtx, col, sw*1.05, &p)

	case icoSun:
		var p clip.Path
		p.Begin(gtx.Ops)
		addCirclePath(&p, 12, 12, 4.2, s)
		rays := [][4]float32{
			{12, 2.5, 12, 5.2}, {12, 18.8, 12, 21.5},
			{2.5, 12, 5.2, 12}, {18.8, 12, 21.5, 12},
			{5.3, 5.3, 7.2, 7.2}, {16.8, 16.8, 18.7, 18.7},
			{18.7, 5.3, 16.8, 7.2}, {7.2, 16.8, 5.3, 18.7},
		}
		for _, r := range rays {
			p.MoveTo(scalePt(r[0], r[1], s))
			p.LineTo(scalePt(r[2], r[3], s))
		}
		strokePath(gtx, col, sw, &p)

	case icoMoon:
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(scalePt(18.8, 14.8, s))
		p.CubeTo(scalePt(17.4, 18.4, s), scalePt(13.5, 20.5, s), scalePt(9.6, 19.8, s))
		p.CubeTo(scalePt(5.6, 19.0, s), scalePt(3.2, 15.2, s), scalePt(4.2, 11.2, s))
		p.CubeTo(scalePt(5.0, 7.6, s), scalePt(8.2, 5.2, s), scalePt(11.8, 5.2, s))
		p.CubeTo(scalePt(9.6, 7.2, s), scalePt(9.4, 11.0, s), scalePt(11.8, 13.6, s))
		p.CubeTo(scalePt(13.6, 15.5, s), scalePt(16.4, 15.8, s), scalePt(18.8, 14.8, s))
		p.Close()
		strokePath(gtx, col, sw, &p)

	case icoCheck:
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(scalePt(4.5, 12.6, s))
		p.LineTo(scalePt(9.6, 17.6, s))
		p.LineTo(scalePt(19.5, 6.8, s))
		strokePath(gtx, col, sw*1.2, &p)

	case icoShield:
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(scalePt(12, 3.0, s))
		p.LineTo(scalePt(19.2, 6.0, s))
		p.LineTo(scalePt(19.2, 12.0, s))
		p.CubeTo(scalePt(19.2, 16.4, s), scalePt(15.8, 19.5, s), scalePt(12, 21.0, s))
		p.CubeTo(scalePt(8.2, 19.5, s), scalePt(4.8, 16.4, s), scalePt(4.8, 12.0, s))
		p.LineTo(scalePt(4.8, 6.0, s))
		p.Close()
		p.MoveTo(scalePt(8.8, 12.2, s))
		p.LineTo(scalePt(11.0, 14.4, s))
		p.LineTo(scalePt(15.4, 9.8, s))
		strokePath(gtx, col, sw, &p)

	case icoDatabase:
		var p clip.Path
		p.Begin(gtx.Ops)
		// Top ellipse
		p.MoveTo(scalePt(4.5, 6.8, s))
		p.CubeTo(scalePt(4.5, 4.4, s), scalePt(19.5, 4.4, s), scalePt(19.5, 6.8, s))
		p.CubeTo(scalePt(19.5, 9.2, s), scalePt(4.5, 9.2, s), scalePt(4.5, 6.8, s))
		p.Close()
		// Sides + bottom curve
		p.MoveTo(scalePt(4.5, 6.8, s))
		p.LineTo(scalePt(4.5, 17.2, s))
		p.CubeTo(scalePt(4.5, 19.6, s), scalePt(19.5, 19.6, s), scalePt(19.5, 17.2, s))
		p.LineTo(scalePt(19.5, 6.8, s))
		// Middle band
		p.MoveTo(scalePt(4.5, 12.0, s))
		p.CubeTo(scalePt(4.5, 14.4, s), scalePt(19.5, 14.4, s), scalePt(19.5, 12.0, s))
		strokePath(gtx, col, sw, &p)

	case icoFiles:
		var p clip.Path
		p.Begin(gtx.Ops)
		addRoundRectPath(&p, 8.2, 3.6, 19.6, 17.2, 1.5, s)
		p.MoveTo(scalePt(15.8, 17.2, s))
		p.LineTo(scalePt(15.8, 20.2, s))
		p.LineTo(scalePt(4.4, 20.2, s))
		p.LineTo(scalePt(4.4, 6.8, s))
		p.LineTo(scalePt(8.2, 6.8, s))
		strokePath(gtx, col, sw, &p)

	case icoZap:
		var p clip.Path
		p.Begin(gtx.Ops)
		addPolyPath(&p, s, 13.5, 2.5, 5.0, 13.5, 11.8, 13.5, 10.5, 21.5, 19.0, 10.5, 12.2, 10.5)
		fillPath(gtx, col, &p)

	case icoKey:
		var p clip.Path
		p.Begin(gtx.Ops)
		addCirclePath(&p, 8.0, 12.0, 4.0, s)
		p.MoveTo(scalePt(12.0, 12.0, s))
		p.LineTo(scalePt(20.5, 12.0, s))
		p.MoveTo(scalePt(17.0, 12.0, s))
		p.LineTo(scalePt(17.0, 15.4, s))
		p.MoveTo(scalePt(20.0, 12.0, s))
		p.LineTo(scalePt(20.0, 14.8, s))
		strokePath(gtx, col, sw, &p)

	case icoDownload:
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(scalePt(12, 4.0, s))
		p.LineTo(scalePt(12, 15.0, s))
		p.MoveTo(scalePt(7.5, 10.8, s))
		p.LineTo(scalePt(12, 15.4, s))
		p.LineTo(scalePt(16.5, 10.8, s))
		p.MoveTo(scalePt(4.5, 16.5, s))
		p.LineTo(scalePt(4.5, 19.5, s))
		p.LineTo(scalePt(19.5, 19.5, s))
		p.LineTo(scalePt(19.5, 16.5, s))
		strokePath(gtx, col, sw, &p)
	}

	return layout.Dimensions{Size: image.Pt(px, px)}
}

// iconTile renders a square rounded badge containing a centered monochrome icon.
func iconTile(gtx layout.Context, kind iconKind, tileDp, iconDp unit.Dp, bg, fg color.NRGBA) layout.Dimensions {
	px := gtx.Dp(tileDp)
	r := px / 4
	rr := clip.RRect{Rect: image.Rect(0, 0, px, px), SE: r, SW: r, NW: r, NE: r}
	paint.FillShape(gtx.Ops, bg, rr.Op(gtx.Ops))
	gtxInner := gtx
	gtxInner.Constraints = layout.Exact(image.Pt(px, px))
	layout.Center.Layout(gtxInner, func(gtx layout.Context) layout.Dimensions {
		return drawIcon(gtx, kind, iconDp, fg)
	})
	return layout.Dimensions{Size: image.Pt(px, px)}
}
