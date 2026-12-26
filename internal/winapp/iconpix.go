package winapp

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

var boldFont *opentype.Font

// Hand-drawn 5x8 glyphs for the 16 px icon (100% scaling), where a scaled
// font looks muddy: whole-pixel strokes stay sharp.
var pixelGlyphs = map[rune][8]uint8{
	'E': {0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x10, 0x1F},
	'N': {0x11, 0x19, 0x19, 0x15, 0x15, 0x13, 0x13, 0x11},
	'R': {0x1E, 0x11, 0x11, 0x1E, 0x14, 0x12, 0x11, 0x11},
	'U': {0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E},
	'A': {0x0E, 0x11, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11},
}

func init() {
	f, err := opentype.Parse(gobold.TTF)
	if err != nil {
		panic(err)
	}
	boldFont = f
}

// sdfRoundRect is the signed distance from (px,py) to a rounded rectangle of
// half-size (hw,hh) centred at (cx,cy); <= 0 means inside.
func sdfRoundRect(px, py, cx, cy, hw, hh, r float64) float64 {
	qx := math.Abs(px-cx) - (hw - r)
	qy := math.Abs(py-cy) - (hh - r)
	ox, oy := math.Max(qx, 0), math.Max(qy, 0)
	return math.Hypot(ox, oy) + math.Min(math.Max(qx, qy), 0) - r
}

// renderIconPixels draws the tray badge at size x size: a dark rounded square
// with a light outline and a white two-letter code. Shapes are supersampled
// and the text is rasterised from a real font, so edges are smooth. The result
// is premultiplied BGRA, ready for CreateIconIndirect.
func renderIconPixels(code string, on bool, size int) []byte {
	S := float64(size)
	bg := [3]float64{30, 30, 36}
	edge := [3]float64{214, 214, 224}
	txt := color.RGBA{255, 255, 255, 255}
	if !on {
		edge = [3]float64{105, 105, 115}
		txt = color.RGBA{150, 150, 160, 255}
	}

	img := image.NewRGBA(image.Rect(0, 0, size, size))
	rad := 0.22 * S
	t := math.Max(1.0, S*0.06) // outline thickness
	const ss = 4
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var outer, inner int
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					px := float64(x) + (float64(sx)+0.5)/ss
					py := float64(y) + (float64(sy)+0.5)/ss
					if sdfRoundRect(px, py, S/2, S/2, S/2, S/2, rad) <= 0 {
						outer++
						if sdfRoundRect(px, py, S/2, S/2, S/2-t, S/2-t, math.Max(rad-t, 0)) <= 0 {
							inner++
						}
					}
				}
			}
			co := float64(outer) / (ss * ss)
			ci := float64(inner) / (ss * ss)
			ring := co - ci
			r := edge[0]*ring + bg[0]*ci
			g := edge[1]*ring + bg[1]*ci
			b := edge[2]*ring + bg[2]*ci
			i := img.PixOffset(x, y)
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = uint8(r+0.5), uint8(g+0.5), uint8(b+0.5), uint8(co*255+0.5)
		}
	}

	if size <= 18 {
		// crisp pixel text, centred
		w := len([]rune(code))*6 - 1
		x0 := (size - w) / 2
		y0 := (size - 8) / 2
		for gi, ch := range []rune(code) {
			gl, ok := pixelGlyphs[ch]
			if !ok {
				continue
			}
			for row := 0; row < 8; row++ {
				for col := 0; col < 5; col++ {
					if gl[row]&(1<<(4-col)) == 0 {
						continue
					}
					i := img.PixOffset(x0+gi*6+col, y0+row)
					img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = txt.R, txt.G, txt.B, 255
				}
			}
		}
		return toBGRA(img)
	}

	// Text: the largest size whose width stays within 72% of the icon, so the
	// letters keep clear of the outline.
	maxW := 0.72 * S
	px := 0.64 * S
	var face font.Face
	var width fixed.Int26_6
	for i := 0; i < 8; i++ {
		f, err := opentype.NewFace(boldFont, &opentype.FaceOptions{Size: px, DPI: 72, Hinting: font.HintingFull})
		if err != nil {
			break
		}
		if face != nil {
			face.Close()
		}
		face = f
		d := &font.Drawer{Face: face}
		width = d.MeasureString(code)
		w := float64(width) / 64
		if w <= maxW {
			break
		}
		px *= maxW / w * 0.99
	}
	if face != nil {
		defer face.Close()
		capH := face.Metrics().CapHeight
		if capH == 0 {
			capH = face.Metrics().Ascent * 7 / 10
		}
		layer := image.NewRGBA(img.Bounds())
		d := &font.Drawer{
			Dst:  layer,
			Src:  image.NewUniform(txt),
			Face: face,
			Dot:  fixed.Point26_6{X: (fixed.I(size) - width) / 2, Y: fixed.I(size)/2 + capH/2},
		}
		d.DrawString(code)
		draw.Draw(img, img.Bounds(), layer, image.Point{}, draw.Over)
	}

	return toBGRA(img)
}

// toBGRA converts RGBA to BGRA (still premultiplied).
func toBGRA(img *image.RGBA) []byte {
	out := make([]byte, len(img.Pix))
	for i := 0; i < len(img.Pix); i += 4 {
		out[i], out[i+1], out[i+2], out[i+3] = img.Pix[i+2], img.Pix[i+1], img.Pix[i], img.Pix[i+3]
	}
	return out
}
