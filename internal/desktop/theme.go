package desktop

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"one2drive/internal/engine"
)

type palette struct {
	dark          bool
	sidebarBG     color.NRGBA
	sidebarBorder color.NRGBA
	canvasBG      color.NRGBA
	surface       color.NRGBA
	surfaceAlt    color.NRGBA
	border        color.NRGBA
	borderStrong  color.NRGBA
	primary       color.NRGBA
	primarySoft   color.NRGBA
	accent        color.NRGBA
	oneDrive      color.NRGBA
	oneDriveSoft  color.NRGBA
	google        color.NRGBA
	googleSoft    color.NRGBA
	local         color.NRGBA
	localSoft     color.NRGBA
	success       color.NRGBA
	successSoft   color.NRGBA
	warn          color.NRGBA
	warnSoft      color.NRGBA
	danger        color.NRGBA
	dangerSoft    color.NRGBA
	text          color.NRGBA
	textSec       color.NRGBA
	textMuted     color.NRGBA
	onPrimary     color.NRGBA
	track         color.NRGBA
	disabledBG    color.NRGBA
	disabledFG    color.NRGBA
}

func darkPalette() palette {
	return palette{
		dark:          true,
		sidebarBG:     hex(0x0B1120),
		sidebarBorder: hex(0x1E293B),
		canvasBG:      hex(0x0F172A),
		surface:       hex(0x151F32),
		surfaceAlt:    hex(0x1B273D),
		border:        hex(0x26344D),
		borderStrong:  hex(0x334155),
		primary:       hex(0x3B82F6),
		primarySoft:   color.NRGBA{R: 0x3B, G: 0x82, B: 0xF6, A: 0x2E},
		accent:        hex(0x06B6D4),
		oneDrive:      hex(0x38BDF8),
		oneDriveSoft:  color.NRGBA{R: 0x0E, G: 0xA5, B: 0xE9, A: 0x28},
		google:        hex(0x60A5FA),
		googleSoft:    color.NRGBA{R: 0x3B, G: 0x82, B: 0xF6, A: 0x28},
		local:         hex(0x34D399),
		localSoft:     color.NRGBA{R: 0x10, G: 0xB9, B: 0x81, A: 0x28},
		success:       hex(0x34D399),
		successSoft:   color.NRGBA{R: 0x10, G: 0xB9, B: 0x81, A: 0x26},
		warn:          hex(0xFBBF24),
		warnSoft:      color.NRGBA{R: 0xF5, G: 0x9E, B: 0x0B, A: 0x26},
		danger:        hex(0xF87171),
		dangerSoft:    color.NRGBA{R: 0xEF, G: 0x44, B: 0x44, A: 0x26},
		text:          hex(0xF1F5F9),
		textSec:       hex(0xCBD5E1),
		textMuted:     hex(0x8899B0),
		onPrimary:     hex(0xFFFFFF),
		track:         hex(0x233046),
		disabledBG:    hex(0x1E293B),
		disabledFG:    hex(0x52657D),
	}
}

func lightPalette() palette {
	return palette{
		dark:          false,
		sidebarBG:     hex(0xFFFFFF),
		sidebarBorder: hex(0xE2E8F0),
		canvasBG:      hex(0xF1F5F9),
		surface:       hex(0xFFFFFF),
		surfaceAlt:    hex(0xF8FAFC),
		border:        hex(0xE2E8F0),
		borderStrong:  hex(0xCBD5E1),
		primary:       hex(0x2563EB),
		primarySoft:   hex(0xEFF6FF),
		accent:        hex(0x0891B2),
		oneDrive:      hex(0x0284C7),
		oneDriveSoft:  hex(0xE0F2FE),
		google:        hex(0x2563EB),
		googleSoft:    hex(0xDBEAFE),
		local:         hex(0x059669),
		localSoft:     hex(0xD1FAE5),
		success:       hex(0x059669),
		successSoft:   hex(0xECFDF5),
		warn:          hex(0xB45309),
		warnSoft:      hex(0xFFFBEB),
		danger:        hex(0xDC2626),
		dangerSoft:    hex(0xFEF2F2),
		text:          hex(0x0F172A),
		textSec:       hex(0x334155),
		textMuted:     hex(0x64748B),
		onPrimary:     hex(0xFFFFFF),
		track:         hex(0xE2E8F0),
		disabledBG:    hex(0xE2E8F0),
		disabledFG:    hex(0x94A3B8),
	}
}

func hex(v uint32) color.NRGBA {
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xFF}
}

func (u *windowUI) syncMaterialTheme(themeName string) {
	if themeName == "light" {
		u.pal = lightPalette()
	} else {
		u.pal = darkPalette()
	}
	u.theme.Palette.Bg = u.pal.surface
	u.theme.Palette.Fg = u.pal.text
	u.theme.Palette.ContrastBg = u.pal.primary
	u.theme.Palette.ContrastFg = u.pal.onPrimary
}

func loadBrandImageOp() (paint.ImageOp, bool) {
	data, err := RenderBrandPNG(96)
	if err != nil {
		return paint.ImageOp{}, false
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return paint.ImageOp{}, false
	}
	return paint.NewImageOp(img), true
}

func (u *windowUI) brandMarkWidget(sizeDp unit.Dp) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		px := gtx.Dp(sizeDp)
		if !u.hasBrandImg {
			rr := clip.RRect{Rect: image.Rect(0, 0, px, px), SE: px / 4, SW: px / 4, NW: px / 4, NE: px / 4}
			paint.FillShape(gtx.Ops, u.pal.primary, rr.Op(gtx.Ops))
			return layout.Dimensions{Size: image.Pt(px, px)}
		}
		imgWidget := widget.Image{Src: u.brandImg, Fit: widget.Contain}
		gtxCopy := gtx
		gtxCopy.Constraints = layout.Exact(image.Pt(px, px))
		return imgWidget.Layout(gtxCopy)
	}
}

func (u *windowUI) providerBadgeColors(provider string) (bg, fg color.NRGBA, label string) {
	switch provider {
	case engine.ProviderMicrosoft:
		return u.pal.oneDriveSoft, u.pal.oneDrive, "OneDrive"
	case engine.ProviderGoogle:
		return u.pal.googleSoft, u.pal.google, "Google Drive"
	case engine.ProviderLocal:
		return u.pal.localSoft, u.pal.local, "Drive Virtual / PC"
	default:
		return u.pal.primarySoft, u.pal.primary, provider
	}
}

// --- Layout primitives ---

func fillRect(gtx layout.Context, size image.Point, col color.NRGBA) {
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	paint.ColorOp{Color: col}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

func roundedPanel(gtx layout.Context, bg, border color.NRGBA, radiusDp unit.Dp, strokeWidthDp float32, w layout.Widget) layout.Dimensions {
	macro := op.Record(gtx.Ops)
	dims := w(gtx)
	call := macro.Stop()

	r := gtx.Dp(radiusDp)
	rr := clip.RRect{Rect: image.Rectangle{Max: dims.Size}, SE: r, SW: r, NW: r, NE: r}
	paint.FillShape(gtx.Ops, bg, rr.Op(gtx.Ops))
	if strokeWidthDp > 0 && border.A > 0 {
		paint.FillShape(gtx.Ops, border, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(unit.Dp(strokeWidthDp)))}.Op())
	}
	call.Add(gtx.Ops)
	return dims
}

func (u *windowUI) card(gtx layout.Context, w layout.Widget) layout.Dimensions {
	return roundedPanel(gtx, u.pal.surface, u.pal.border, unit.Dp(12), 1, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(unit.Dp(20)).Layout(gtx, w)
	})
}

func (u *windowUI) insetPanel(gtx layout.Context, w layout.Widget) layout.Dimensions {
	return roundedPanel(gtx, u.pal.surfaceAlt, u.pal.border, unit.Dp(8), 1, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(unit.Dp(12)).Layout(gtx, w)
	})
}

func (u *windowUI) hDivider(gtx layout.Context) layout.Dimensions {
	sz := image.Pt(gtx.Constraints.Max.X, gtx.Dp(1))
	fillRect(gtx, sz, u.pal.border)
	return layout.Dimensions{Size: sz}
}

func (u *windowUI) vDivider(gtx layout.Context, col color.NRGBA) layout.Dimensions {
	sz := image.Pt(gtx.Dp(1), gtx.Constraints.Max.Y)
	fillRect(gtx, sz, col)
	return layout.Dimensions{Size: sz}
}

func (u *windowUI) pill(gtx layout.Context, bg, fg color.NRGBA, label string) layout.Dimensions {
	return u.pillWithIcon(gtx, bg, fg, icoNone, label)
}

func (u *windowUI) pillWithIcon(gtx layout.Context, bg, fg color.NRGBA, icon iconKind, label string) layout.Dimensions {
	return roundedPanel(gtx, bg, color.NRGBA{}, unit.Dp(12), 0, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(4), Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			lbl := material.Caption(u.theme, label)
			lbl.Font.Weight = font.SemiBold
			lbl.Color = fg
			lbl.TextSize = unit.Sp(11.5)
			if icon == icoNone {
				return lbl.Layout(gtx)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return drawIcon(gtx, icon, unit.Dp(12), fg)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(5)}.Layout),
				layout.Rigid(lbl.Layout),
			)
		})
	})
}

func (u *windowUI) sectionHeaderWithIcon(kind iconKind, bg, fg color.NRGBA, title, subtitle string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return iconTile(gtx, kind, unit.Dp(34), unit.Dp(17), bg, fg)
			}),
			layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if subtitle == "" {
					return u.sectionHeading(title)(gtx)
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(u.sectionHeading(title)),
					layout.Rigid(u.captionText(subtitle, u.pal.textMuted)),
				)
			}),
		)
	}
}

func (u *windowUI) trustStrip(gtx layout.Context) layout.Dimensions {
	return roundedPanel(gtx, u.pal.surfaceAlt, u.pal.border, unit.Dp(10), 1, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: unit.Dp(14), Right: unit.Dp(14), Top: unit.Dp(10), Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return drawIcon(gtx, icoShield, unit.Dp(16), u.pal.success)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
				layout.Flexed(1, u.captionText("Originais intactos · Streaming puro em RAM · Pausa instantânea · API local isolada", u.pal.textSec)),
			)
		})
	})
}

func (u *windowUI) banner(gtx layout.Context, bg, fg color.NRGBA, msg string, closeClk *widget.Clickable, onClose func()) layout.Dimensions {
	return roundedPanel(gtx, bg, fgWithAlpha(fg, 0x45), unit.Dp(10), 1, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: unit.Dp(14), Right: unit.Dp(10), Top: unit.Dp(10), Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					lbl := material.Body2(u.theme, msg)
					lbl.Color = fg
					return lbl.Layout(gtx)
				}),
			}
			if closeClk != nil && onClose != nil {
				children = append(children,
					layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.textLink(gtx, closeClk, "Fechar", fg, onClose)
					}),
				)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		})
	})
}

func fgWithAlpha(c color.NRGBA, a uint8) color.NRGBA {
	c.A = a
	return c
}

// --- Typography helpers ---

func (u *windowUI) pageTitle(title, subtitle string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lbl := material.H5(u.theme, title)
				lbl.Font.Weight = font.Bold
				lbl.Color = u.pal.text
				lbl.TextSize = unit.Sp(24)
				return lbl.Layout(gtx)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(3)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lbl := material.Body2(u.theme, subtitle)
				lbl.Color = u.pal.textMuted
				return lbl.Layout(gtx)
			}),
		)
	}
}

func (u *windowUI) sectionHeading(textVal string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		lbl := material.Subtitle1(u.theme, textVal)
		lbl.Font.Weight = font.SemiBold
		lbl.Color = u.pal.text
		lbl.TextSize = unit.Sp(15.5)
		return lbl.Layout(gtx)
	}
}

func (u *windowUI) labelText(textVal string, col color.NRGBA, size unit.Sp, weight font.Weight) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		lbl := material.Body2(u.theme, textVal)
		lbl.Color = col
		lbl.TextSize = size
		lbl.Font.Weight = weight
		return lbl.Layout(gtx)
	}
}

func (u *windowUI) mutedText(textVal string) layout.Widget {
	return u.labelText(textVal, u.pal.textMuted, unit.Sp(13), font.Normal)
}

func (u *windowUI) captionText(textVal string, col color.NRGBA) layout.Widget {
	return u.labelText(textVal, col, unit.Sp(12), font.Normal)
}

// --- Buttons (intrinsic width, crisp borders, never stretched full-row) ---

func (u *windowUI) btn(gtx layout.Context, clk *widget.Clickable, label string, bg, fg, border color.NRGBA, enabled bool, action func()) layout.Dimensions {
	return u.btnIcon(gtx, clk, icoNone, label, bg, fg, border, enabled, action)
}

func (u *windowUI) btnIcon(gtx layout.Context, clk *widget.Clickable, icon iconKind, label string, bg, fg, border color.NRGBA, enabled bool, action func()) layout.Dimensions {
	clicked := enabled && clk.Clicked(gtx)
	if !enabled {
		bg = u.pal.disabledBG
		fg = u.pal.disabledFG
		border = color.NRGBA{}
	}
	renderContent := func(gtx layout.Context) layout.Dimensions {
		padLeft := unit.Dp(16)
		if icon != icoNone {
			padLeft = unit.Dp(13)
		}
		return layout.Inset{Top: unit.Dp(9), Bottom: unit.Dp(9), Left: padLeft, Right: unit.Dp(16)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			lbl := material.Body2(u.theme, label)
			lbl.Font.Weight = font.SemiBold
			lbl.TextSize = unit.Sp(13)
			lbl.Color = fg
			lbl.Alignment = text.Middle
			lbl.MaxLines = 1
			if icon == icoNone {
				return lbl.Layout(gtx)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return drawIcon(gtx, icon, unit.Dp(15), fg)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(7)}.Layout),
				layout.Rigid(lbl.Layout),
			)
		})
	}
	dims := roundedPanel(gtx, bg, border, unit.Dp(8), 1, func(gtx layout.Context) layout.Dimensions {
		if !enabled {
			return renderContent(gtx)
		}
		return material.Clickable(gtx, clk, renderContent)
	})
	if clicked && action != nil {
		action()
	}
	return dims
}

func (u *windowUI) primaryBtn(gtx layout.Context, clk *widget.Clickable, label string, enabled bool, action func()) layout.Dimensions {
	return u.btnIcon(gtx, clk, icoNone, label, u.pal.primary, u.pal.onPrimary, color.NRGBA{}, enabled, action)
}

func (u *windowUI) primaryBtnIcon(gtx layout.Context, clk *widget.Clickable, icon iconKind, label string, enabled bool, action func()) layout.Dimensions {
	return u.btnIcon(gtx, clk, icon, label, u.pal.primary, u.pal.onPrimary, color.NRGBA{}, enabled, action)
}

func (u *windowUI) softBtn(gtx layout.Context, clk *widget.Clickable, label string, enabled bool, action func()) layout.Dimensions {
	return u.btnIcon(gtx, clk, icoNone, label, u.pal.primarySoft, u.pal.primary, fgWithAlpha(u.pal.primary, 0x40), enabled, action)
}

func (u *windowUI) softBtnIcon(gtx layout.Context, clk *widget.Clickable, icon iconKind, label string, enabled bool, action func()) layout.Dimensions {
	return u.btnIcon(gtx, clk, icon, label, u.pal.primarySoft, u.pal.primary, fgWithAlpha(u.pal.primary, 0x40), enabled, action)
}

func (u *windowUI) secondaryBtn(gtx layout.Context, clk *widget.Clickable, label string, enabled bool, action func()) layout.Dimensions {
	return u.btnIcon(gtx, clk, icoNone, label, u.pal.surfaceAlt, u.pal.textSec, u.pal.borderStrong, enabled, action)
}

func (u *windowUI) secondaryBtnIcon(gtx layout.Context, clk *widget.Clickable, icon iconKind, label string, enabled bool, action func()) layout.Dimensions {
	return u.btnIcon(gtx, clk, icon, label, u.pal.surfaceAlt, u.pal.textSec, u.pal.borderStrong, enabled, action)
}

func (u *windowUI) successBtn(gtx layout.Context, clk *widget.Clickable, label string, enabled bool, action func()) layout.Dimensions {
	return u.btnIcon(gtx, clk, icoNone, label, u.pal.success, hex(0xFFFFFF), color.NRGBA{}, enabled, action)
}

func (u *windowUI) successBtnIcon(gtx layout.Context, clk *widget.Clickable, icon iconKind, label string, enabled bool, action func()) layout.Dimensions {
	return u.btnIcon(gtx, clk, icon, label, u.pal.success, hex(0xFFFFFF), color.NRGBA{}, enabled, action)
}

func (u *windowUI) warnBtn(gtx layout.Context, clk *widget.Clickable, label string, enabled bool, action func()) layout.Dimensions {
	return u.btnIcon(gtx, clk, icoNone, label, u.pal.warnSoft, u.pal.warn, fgWithAlpha(u.pal.warn, 0x55), enabled, action)
}

func (u *windowUI) warnBtnIcon(gtx layout.Context, clk *widget.Clickable, icon iconKind, label string, enabled bool, action func()) layout.Dimensions {
	return u.btnIcon(gtx, clk, icon, label, u.pal.warnSoft, u.pal.warn, fgWithAlpha(u.pal.warn, 0x55), enabled, action)
}

func (u *windowUI) dangerBtn(gtx layout.Context, clk *widget.Clickable, label string, enabled bool, action func()) layout.Dimensions {
	return u.btnIcon(gtx, clk, icoNone, label, u.pal.dangerSoft, u.pal.danger, fgWithAlpha(u.pal.danger, 0x45), enabled, action)
}

func (u *windowUI) dangerBtnIcon(gtx layout.Context, clk *widget.Clickable, icon iconKind, label string, enabled bool, action func()) layout.Dimensions {
	return u.btnIcon(gtx, clk, icon, label, u.pal.dangerSoft, u.pal.danger, fgWithAlpha(u.pal.danger, 0x45), enabled, action)
}

func (u *windowUI) textLink(gtx layout.Context, clk *widget.Clickable, label string, fg color.NRGBA, action func()) layout.Dimensions {
	clicked := clk.Clicked(gtx)
	dims := material.Clickable(gtx, clk, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: unit.Dp(4), Bottom: unit.Dp(4), Left: unit.Dp(4), Right: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			lbl := material.Body2(u.theme, label)
			lbl.Color = fg
			lbl.TextSize = unit.Sp(12.5)
			lbl.Font.Weight = font.Medium
			return lbl.Layout(gtx)
		})
	})
	if clicked && action != nil {
		action()
	}
	return dims
}

func (u *windowUI) navItem(gtx layout.Context, clk *widget.Clickable, icon iconKind, label, badge string, badgeColor color.NRGBA, active bool, action func()) layout.Dimensions {
	clicked := clk.Clicked(gtx)
	bg := color.NRGBA{}
	fg := u.pal.textSec
	if active {
		bg = u.pal.primarySoft
		fg = u.pal.primary
	}
	dims := roundedPanel(gtx, bg, color.NRGBA{}, unit.Dp(8), 0, func(gtx layout.Context) layout.Dimensions {
		return material.Clickable(gtx, clk, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: unit.Dp(10), Bottom: unit.Dp(10), Left: unit.Dp(10), Right: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						w, h := gtx.Dp(3), gtx.Dp(18)
						if active {
							rr := clip.RRect{Rect: image.Rect(0, 0, w, h), SE: w / 2, SW: w / 2, NW: w / 2, NE: w / 2}
							paint.FillShape(gtx.Ops, u.pal.primary, rr.Op(gtx.Ops))
						}
						return layout.Dimensions{Size: image.Pt(w, h)}
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if icon == icoNone {
							return layout.Dimensions{}
						}
						return drawIcon(gtx, icon, unit.Dp(17), fg)
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						lbl := material.Body2(u.theme, label)
						lbl.Color = fg
						lbl.TextSize = unit.Sp(13.5)
						if active {
							lbl.Font.Weight = font.SemiBold
						} else {
							lbl.Font.Weight = font.Medium
						}
						return lbl.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if badge == "" {
							return layout.Dimensions{}
						}
						return u.pill(gtx, fgWithAlpha(badgeColor, 0x26), badgeColor, badge)
					}),
				)
			})
		})
	})
	if clicked && action != nil {
		action()
	}
	return dims
}

func (u *windowUI) editorBox(ed *widget.Editor, hint string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return roundedPanel(gtx, u.pal.surfaceAlt, u.pal.borderStrong, unit.Dp(8), 1, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(9), Bottom: unit.Dp(9)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				style := material.Editor(u.theme, ed, hint)
				style.Color = u.pal.text
				style.HintColor = u.pal.textMuted
				style.TextSize = unit.Sp(13)
				return style.Layout(gtx)
			})
		})
	}
}

type segOption struct {
	label  string
	active bool
	click  *widget.Clickable
	action func()
}

func (u *windowUI) segmentedControl(gtx layout.Context, opts []segOption) layout.Dimensions {
	return roundedPanel(gtx, u.pal.surfaceAlt, u.pal.border, unit.Dp(8), 1, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(unit.Dp(3)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			children := make([]layout.FlexChild, 0, len(opts)*2)
			for i, opt := range opts {
				o := opt
				if i > 0 {
					children = append(children, layout.Rigid(layout.Spacer{Width: unit.Dp(2)}.Layout))
				}
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					clicked := o.click.Clicked(gtx)
					bg := color.NRGBA{}
					fg := u.pal.textMuted
					if o.active {
						bg = u.pal.surface
						fg = u.pal.text
					}
					border := color.NRGBA{}
					if o.active {
						border = u.pal.borderStrong
					}
					d := roundedPanel(gtx, bg, border, unit.Dp(6), 1, func(gtx layout.Context) layout.Dimensions {
						return material.Clickable(gtx, o.click, func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: unit.Dp(6), Bottom: unit.Dp(6), Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								lbl := material.Body2(u.theme, o.label)
								lbl.TextSize = unit.Sp(12.5)
								lbl.Color = fg
								if o.active {
									lbl.Font.Weight = font.SemiBold
								}
								lbl.MaxLines = 1
								return lbl.Layout(gtx)
							})
						})
					})
					if clicked && o.action != nil {
						o.action()
					}
					return d
				}))
			}
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, children...)
		})
	})
}

func scheduleAnimation(gtx layout.Context) {
	if gtx.Source.Enabled() {
		now := gtx.Now
		if now.IsZero() {
			now = time.Now()
		}
		gtx.Execute(op.InvalidateCmd{At: now.Add(33 * time.Millisecond)})
	}
}

func indeterminateProgressBar(gtx layout.Context, heightDp unit.Dp, trackColor, fillColor color.NRGBA) layout.Dimensions {
	h := gtx.Dp(heightDp)
	if h < 2 {
		h = 2
	}
	w := gtx.Constraints.Max.X
	if w < 1 {
		w = gtx.Dp(160)
	}
	r := h / 2
	track := clip.RRect{Rect: image.Rect(0, 0, w, h), SE: r, SW: r, NW: r, NE: r}
	paint.FillShape(gtx.Ops, trackColor, track.Op(gtx.Ops))

	t := 0.25
	if !gtx.Now.IsZero() {
		t = float64(gtx.Now.UnixMilli()%1600) / 1600.0
	}
	// Smooth ease-in-out cubic sweep across the track.
	eased := t * t * (3.0 - 2.0*t)
	pillW := int(0.34 * float32(w))
	if pillW < h*2 {
		pillW = h * 2
	}
	if pillW > w {
		pillW = w
	}
	startX := -pillW + int(eased*float64(w+pillW))
	endX := startX + pillW

	stack := track.Push(gtx.Ops)
	pill := clip.RRect{Rect: image.Rect(startX, 0, endX, h), SE: r, SW: r, NW: r, NE: r}
	paint.FillShape(gtx.Ops, fillColor, pill.Op(gtx.Ops))
	stack.Pop()

	scheduleAnimation(gtx)
	return layout.Dimensions{Size: image.Pt(w, h)}
}

func animatedProgressBar(gtx layout.Context, frac float32, heightDp unit.Dp, trackColor, fillColor color.NRGBA, active bool) layout.Dimensions {
	if active && frac <= 0.001 {
		return indeterminateProgressBar(gtx, heightDp, trackColor, fillColor)
	}
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	h := gtx.Dp(heightDp)
	if h < 2 {
		h = 2
	}
	w := gtx.Constraints.Max.X
	if w < 1 {
		w = gtx.Dp(160)
	}
	r := h / 2
	track := clip.RRect{Rect: image.Rect(0, 0, w, h), SE: r, SW: r, NW: r, NE: r}
	paint.FillShape(gtx.Ops, trackColor, track.Op(gtx.Ops))

	fillW := int(float32(w) * frac)
	if fillW > 0 {
		if fillW < h {
			fillW = h
		}
		if fillW > w {
			fillW = w
		}
		fill := clip.RRect{Rect: image.Rect(0, 0, fillW, h), SE: r, SW: r, NW: r, NE: r}
		paint.FillShape(gtx.Ops, fillColor, fill.Op(gtx.Ops))
		if active {
			t := 0.3
			if !gtx.Now.IsZero() {
				t = float64(gtx.Now.UnixMilli()%1400) / 1400.0
			}
			shimmerW := w / 5
			if shimmerW < h*2 {
				shimmerW = h * 2
			}
			sx := -shimmerW + int(t*float64(fillW+shimmerW))
			stack := fill.Push(gtx.Ops)
			shimmer := clip.RRect{Rect: image.Rect(sx, 0, sx+shimmerW, h), SE: r, SW: r, NW: r, NE: r}
			paint.FillShape(gtx.Ops, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x55}, shimmer.Op(gtx.Ops))
			stack.Pop()
			scheduleAnimation(gtx)
		}
	}
	return layout.Dimensions{Size: image.Pt(w, h)}
}

func pulsingDot(gtx layout.Context, sizeDp unit.Dp, col color.NRGBA) layout.Dimensions {
	d := gtx.Dp(sizeDp)
	if d < 4 {
		d = 4
	}
	phase := 0.5
	if !gtx.Now.IsZero() {
		phase = 0.5 + 0.5*math.Sin(2.0*math.Pi*float64(gtx.Now.UnixMilli()%1200)/1200.0)
	}
	haloAlpha := uint8(0x22 + phase*float64(0x68-0x22))
	halo := clip.RRect{Rect: image.Rect(0, 0, d, d), SE: d / 2, SW: d / 2, NW: d / 2, NE: d / 2}
	paint.FillShape(gtx.Ops, fgWithAlpha(col, haloAlpha), halo.Op(gtx.Ops))

	innerD := int(float32(d) * 0.52)
	if innerD < 2 {
		innerD = 2
	}
	off := (d - innerD) / 2
	inner := clip.RRect{Rect: image.Rect(off, off, off+innerD, off+innerD), SE: innerD / 2, SW: innerD / 2, NW: innerD / 2, NE: innerD / 2}
	paint.FillShape(gtx.Ops, col, inner.Op(gtx.Ops))

	scheduleAnimation(gtx)
	return layout.Dimensions{Size: image.Pt(d, d)}
}

func (u *windowUI) busyBanner(gtx layout.Context, msg string, elapsed time.Duration, cancelClk *widget.Clickable, cancelLabel string, onCancel func()) layout.Dimensions {
	return roundedPanel(gtx, u.pal.primarySoft, fgWithAlpha(u.pal.primary, 0x55), unit.Dp(10), 1, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: unit.Dp(14), Right: unit.Dp(14), Top: unit.Dp(10), Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			topRow := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return pulsingDot(gtx, unit.Dp(10), u.pal.primary)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					lbl := material.Body2(u.theme, msg)
					lbl.Color = u.pal.primary
					lbl.Font.Weight = font.Medium
					return lbl.Layout(gtx)
				}),
			}
			if elapsed >= time.Second {
				topRow = append(topRow,
					layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.pill(gtx, fgWithAlpha(u.pal.primary, 0x26), u.pal.primary, formatDuration(int64(elapsed.Seconds())))
					}),
				)
			}
			if cancelClk != nil && onCancel != nil && cancelLabel != "" {
				topRow = append(topRow,
					layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.textLink(gtx, cancelClk, cancelLabel, u.pal.danger, onCancel)
					}),
				)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, topRow...)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return indeterminateProgressBar(gtx, unit.Dp(4), fgWithAlpha(u.pal.primary, 0x24), u.pal.primary)
				}),
			)
		})
	})
}

func progressBar(gtx layout.Context, frac float32, heightDp unit.Dp, trackColor, fillColor color.NRGBA) layout.Dimensions {
	return animatedProgressBar(gtx, frac, heightDp, trackColor, fillColor, false)
}

func (u *windowUI) kpiCard(gtx layout.Context, icon iconKind, title, value, sub string, accent, softBG color.NRGBA) layout.Dimensions {
	return u.card(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return iconTile(gtx, icon, unit.Dp(36), unit.Dp(18), softBG, accent)
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
					layout.Flexed(1, u.labelText(title, u.pal.textMuted, unit.Sp(11.5), font.SemiBold)),
				)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lbl := material.H5(u.theme, value)
				lbl.Color = u.pal.text
				lbl.TextSize = unit.Sp(22)
				lbl.Font.Weight = font.Bold
				lbl.MaxLines = 1
				return lbl.Layout(gtx)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
			layout.Rigid(u.captionText(sub, u.pal.textMuted)),
		)
	})
}

func (u *windowUI) metricTile(gtx layout.Context, label, value string) layout.Dimensions {
	return u.insetPanel(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.captionText(label, u.pal.textMuted)),
			layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
			layout.Rigid(u.labelText(value, u.pal.text, unit.Sp(14.5), font.SemiBold)),
		)
	})
}

func centeredMaxWidth(gtx layout.Context, maxDp unit.Dp, w layout.Widget) layout.Dimensions {
	maxPx := gtx.Dp(maxDp)
	if gtx.Constraints.Max.X <= maxPx {
		return w(gtx)
	}
	pad := (gtx.Constraints.Max.X - maxPx) / 2
	return layout.Inset{Left: unit.Dp(float32(pad) / gtx.Metric.PxPerDp), Right: unit.Dp(float32(pad) / gtx.Metric.PxPerDp)}.Layout(gtx, w)
}
