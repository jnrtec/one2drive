package desktop

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

// RenderBrandPNG renders the One2Drive vector brand mark (rounded gradient badge with
// bidirectional transfer arrows) as a transparent PNG of size x size pixels.
func RenderBrandPNG(size int) ([]byte, error) {
	if size < 16 {
		size = 16
	}
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	s := float64(size)
	margin := s * 0.04
	radius := s * 0.22
	half := (s - 2*margin) / 2.0
	cx, cy := s/2.0, s/2.0

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			px := float64(x) + 0.5
			py := float64(y) + 0.5

			// Signed distance to rounded square.
			dx := math.Abs(px-cx) - (half - radius)
			dy := math.Abs(py-cy) - (half - radius)
			ox := math.Max(dx, 0)
			oy := math.Max(dy, 0)
			dist := math.Hypot(ox, oy) + math.Min(math.Max(dx, dy), 0) - radius
			if dist > 0.75 {
				continue
			}
			alpha := clamp01(0.75 - dist)

			// Diagonal brand gradient: royal blue (#2563EB) -> cyan (#06B6D4).
			t := clamp01((px + py) / (2.0 * s))
			r := lerp(37, 6, t)
			g := lerp(99, 182, t)
			b := lerp(235, 212, t)

			// Soft top specular highlight for depth.
			highlight := clamp01(1.0-py/(s*0.58)) * 0.14
			r = lerp(r, 255, highlight)
			g = lerp(g, 255, highlight)
			b = lerp(b, 255, highlight)

			// Subtle white bidirectional arrows (normalized coordinates 0..1).
			nx, ny := px/s, py/s
			arrowDist := bidirectionalArrowsSDF(nx, ny)
			if arrowDist < 0.015 {
				fgAlpha := clamp01((0.015 - arrowDist) / 0.022)
				r = lerp(r, 255, fgAlpha)
				g = lerp(g, 255, fgAlpha)
				b = lerp(b, 255, fgAlpha)
			}

			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(r)),
				G: uint8(math.Round(g)),
				B: uint8(math.Round(b)),
				A: uint8(math.Round(alpha * 255)),
			})
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// bidirectionalArrowsSDF returns signed distance (negative inside) for two opposing arrows.
func bidirectionalArrowsSDF(x, y float64) float64 {
	// Top arrow pointing right: shaft + chevron head.
	dTopShaft := sdSegment(x, y, 0.25, 0.39, 0.72, 0.39) - 0.044
	dTopHead1 := sdSegment(x, y, 0.59, 0.27, 0.74, 0.39) - 0.044
	dTopHead2 := sdSegment(x, y, 0.59, 0.51, 0.74, 0.39) - 0.044
	dTop := math.Min(dTopShaft, math.Min(dTopHead1, dTopHead2))

	// Bottom arrow pointing left: shaft + chevron head.
	dBotShaft := sdSegment(x, y, 0.28, 0.62, 0.75, 0.62) - 0.044
	dBotHead1 := sdSegment(x, y, 0.41, 0.50, 0.26, 0.62) - 0.044
	dBotHead2 := sdSegment(x, y, 0.41, 0.74, 0.26, 0.62) - 0.044
	dBot := math.Min(dBotShaft, math.Min(dBotHead1, dBotHead2))

	return math.Min(dTop, dBot)
}

func sdSegment(px, py, ax, ay, bx, by float64) float64 {
	pax, pay := px-ax, py-ay
	bax, bay := bx-ax, by-ay
	denom := bax*bax + bay*bay
	if denom == 0 {
		return math.Hypot(pax, pay)
	}
	h := clamp01((pax*bax + pay*bay) / denom)
	return math.Hypot(pax-bax*h, pay-bay*h)
}

func lerp(a, b, t float64) float64 { return a + (b-a)*t }

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// BuildICO creates a multi-resolution Windows .ico (32x32 and 256x256 PNG frames).
func BuildICO() ([]byte, error) {
	sizes := []int{32, 256}
	frames := make([][]byte, len(sizes))
	for i, sz := range sizes {
		data, err := RenderBrandPNG(sz)
		if err != nil {
			return nil, err
		}
		frames[i] = data
	}

	var buf bytes.Buffer
	// ICONDIR header (6 bytes)
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0)) // reserved
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1)) // type: icon
	_ = binary.Write(&buf, binary.LittleEndian, uint16(len(sizes)))

	offset := uint32(6 + 16*len(sizes))
	for i, sz := range sizes {
		dim := uint8(sz)
		if sz >= 256 {
			dim = 0 // 0 means 256 in ICO format
		}
		buf.WriteByte(dim)
		buf.WriteByte(dim)
		buf.WriteByte(0) // color count
		buf.WriteByte(0) // reserved
		_ = binary.Write(&buf, binary.LittleEndian, uint16(1))  // color planes
		_ = binary.Write(&buf, binary.LittleEndian, uint16(32)) // bits per pixel
		_ = binary.Write(&buf, binary.LittleEndian, uint32(len(frames[i])))
		_ = binary.Write(&buf, binary.LittleEndian, offset)
		offset += uint32(len(frames[i]))
	}
	for _, f := range frames {
		buf.Write(f)
	}
	return buf.Bytes(), nil
}

// WriteICOFile writes the generated multi-resolution .ico icon to destPath.
func WriteICOFile(destPath string) error {
	data, err := BuildICO()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(destPath, data, 0o644)
}
