package winapp

import (
	"image"
	"image/color"
	"math"
	"os"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// rgba is a colour with 0..255 channels and 0..1 alpha (straight, not
// premultiplied); the canvas is always opaque.
type rgba struct{ r, g, b, a float64 }

func c(r, g, b, a float64) rgba { return rgba{r, g, b, a} }

func (k rgba) withA(a float64) rgba { k.a = a; return k }

var (
	colFg      = c(255, 255, 255, .92)
	colFg2     = c(255, 255, 255, .64)
	colFg3     = c(255, 255, 255, .50)
	colLine    = c(255, 255, 255, .08)
	colCard    = c(255, 255, 255, .05)
	colCardLn  = c(255, 255, 255, .09)
	colHover   = c(255, 255, 255, .06)
	colV1      = c(124, 58, 237, 1)
	colV2      = c(167, 139, 250, 1)
	colV3      = c(196, 181, 253, 1)
	colBase    = c(12, 8, 20, 1)
	colInputBg = c(0, 0, 0, .28)
)

// fontSet lazily builds faces. Segoe UI is used when present (it is on every
// Windows 10/11 install); otherwise the embedded Go font.
type fontSet struct {
	reg, semi *opentype.Font
	faces     map[faceKey]font.Face
}

type faceKey struct {
	px   int
	semi bool
}

func loadFont(path string) *opentype.Font {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	f, err := opentype.Parse(b)
	if err != nil {
		return nil
	}
	return f
}

func newFontSet() *fontSet {
	fs := &fontSet{faces: map[faceKey]font.Face{}}
	dir := os.Getenv("WINDIR")
	if dir == "" {
		dir = `C:\Windows`
	}
	fs.reg = loadFont(dir + `\Fonts\segoeui.ttf`)
	fs.semi = loadFont(dir + `\Fonts\seguisb.ttf`)
	if fs.reg == nil {
		fs.reg, _ = opentype.Parse(goregular.TTF)
	}
	if fs.semi == nil {
		fs.semi = boldFont // Go Bold, parsed in iconpix.go
	}
	return fs
}

func (fs *fontSet) face(px float64, semi bool) font.Face {
	k := faceKey{int(math.Round(px * 4)), semi}
	if f, ok := fs.faces[k]; ok {
		return f
	}
	src := fs.reg
	if semi {
		src = fs.semi
	}
	f, err := opentype.NewFace(src, &opentype.FaceOptions{Size: float64(k.px) / 4, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		panic(err)
	}
	fs.faces[k] = f
	return f
}

// Renderer draws anti-aliased rounded shapes and text into an RGBA canvas.
// All coordinates are logical pixels; s scales them to device pixels.
type Renderer struct {
	img   *image.RGBA
	s     float64
	clip  image.Rectangle
	fonts *fontSet
	bg    *image.RGBA
}

func newRenderer(w, h int, scale float64) *Renderer {
	r := &Renderer{img: image.NewRGBA(image.Rect(0, 0, w, h)), s: scale, fonts: newFontSet()}
	r.clip = r.img.Bounds()
	r.bg = renderBackground(w, h)
	return r
}

// renderBackground paints the violet glow background once.
func renderBackground(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	type blob struct {
		cx, cy, rx, ry float64
		col            rgba
	}
	W, H := float64(w), float64(h)
	blobs := []blob{
		{.08 * W, .04 * H, .69 * W, .68 * H, c(139, 92, 246, .50)},
		{.96 * W, 1.0 * H, .58 * W, .71 * H, c(99, 102, 241, .38)},
		{.72 * W, 0, .47 * W, .48 * H, c(192, 132, 252, .22)},
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, b := colBase.r, colBase.g, colBase.b
			for _, bl := range blobs {
				dx, dy := (float64(x)-bl.cx)/bl.rx, (float64(y)-bl.cy)/bl.ry
				t := math.Sqrt(dx*dx+dy*dy) / 0.7
				if t >= 1 {
					continue
				}
				a := (1 - t) * bl.col.a
				r += (bl.col.r - r) * a
				g += (bl.col.g - g) * a
				b += (bl.col.b - b) * a
			}
			i := img.PixOffset(x, y)
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = uint8(r+.5), uint8(g+.5), uint8(b+.5), 255
		}
	}
	return img
}

func (r *Renderer) begin() {
	copy(r.img.Pix, r.bg.Pix)
	r.clip = r.img.Bounds()
}

// setClip limits drawing to a logical rectangle.
func (r *Renderer) setClip(x, y, w, h float64) {
	r.clip = image.Rect(int(x*r.s), int(y*r.s), int(math.Ceil((x+w)*r.s)), int(math.Ceil((y+h)*r.s))).Intersect(r.img.Bounds())
}

func clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }

func (r *Renderer) blend(x, y int, k rgba, cov float64) {
	if x < r.clip.Min.X || x >= r.clip.Max.X || y < r.clip.Min.Y || y >= r.clip.Max.Y {
		return
	}
	a := k.a * cov
	if a <= 0 {
		return
	}
	i := r.img.PixOffset(x, y)
	p := r.img.Pix[i : i+3 : i+3]
	p[0] = uint8(float64(p[0]) + (k.r-float64(p[0]))*a + .5)
	p[1] = uint8(float64(p[1]) + (k.g-float64(p[1]))*a + .5)
	p[2] = uint8(float64(p[2]) + (k.b-float64(p[2]))*a + .5)
}

// sdf of a rounded rectangle (device pixels): <0 inside.
func sdf(px, py, x, y, w, h, rad float64) float64 {
	cx, cy := x+w/2, y+h/2
	qx := math.Abs(px-cx) - (w/2 - rad)
	qy := math.Abs(py-cy) - (h/2 - rad)
	return math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - rad
}

func (r *Renderer) bounds(x, y, w, h, pad float64) (x0, y0, x1, y1 int) {
	x0 = int(math.Floor(x - pad))
	y0 = int(math.Floor(y - pad))
	x1 = int(math.Ceil(x + w + pad))
	y1 = int(math.Ceil(y + h + pad))
	if x0 < r.clip.Min.X {
		x0 = r.clip.Min.X
	}
	if y0 < r.clip.Min.Y {
		y0 = r.clip.Min.Y
	}
	if x1 > r.clip.Max.X {
		x1 = r.clip.Max.X
	}
	if y1 > r.clip.Max.Y {
		y1 = r.clip.Max.Y
	}
	return
}

// fillRR fills a rounded rectangle; col2 (if a>0) makes a diagonal gradient.
func (r *Renderer) fillRR(x, y, w, h, rad float64, col rgba, col2 *rgba) {
	x, y, w, h, rad = x*r.s, y*r.s, w*r.s, h*r.s, math.Min(rad*r.s, math.Min(w, h)/2)
	x0, y0, x1, y1 := r.bounds(x, y, w, h, 1)
	for py := y0; py < y1; py++ {
		for px := x0; px < x1; px++ {
			cov := clamp01(.5 - sdf(float64(px)+.5, float64(py)+.5, x, y, w, h, rad))
			if cov == 0 {
				continue
			}
			k := col
			if col2 != nil {
				t := clamp01(((float64(px)+.5-x)/w + (float64(py)+.5-y)/h) / 2)
				k = rgba{col.r + (col2.r-col.r)*t, col.g + (col2.g-col.g)*t, col.b + (col2.b-col.b)*t, col.a + (col2.a-col.a)*t}
			}
			r.blend(px, py, k, cov)
		}
	}
}

// strokeRR draws an inside outline of the given thickness.
func (r *Renderer) strokeRR(x, y, w, h, rad, t float64, col rgba) {
	x, y, w, h, rad, t = x*r.s, y*r.s, w*r.s, h*r.s, math.Min(rad*r.s, math.Min(w, h)/2), math.Max(1, t*r.s)
	x0, y0, x1, y1 := r.bounds(x, y, w, h, 1)
	for py := y0; py < y1; py++ {
		for px := x0; px < x1; px++ {
			fx, fy := float64(px)+.5, float64(py)+.5
			outer := clamp01(.5 - sdf(fx, fy, x, y, w, h, rad))
			if outer == 0 {
				continue
			}
			inner := clamp01(.5 - sdf(fx, fy, x+t, y+t, w-2*t, h-2*t, math.Max(rad-t, 0)))
			r.blend(px, py, col, outer-inner)
		}
	}
}

// glow adds a soft halo outside a rounded rectangle.
func (r *Renderer) glow(x, y, w, h, rad, blur float64, col rgba) {
	x, y, w, h, rad, blur = x*r.s, y*r.s, w*r.s, h*r.s, rad*r.s, blur*r.s
	x0, y0, x1, y1 := r.bounds(x, y, w, h, blur*2)
	for py := y0; py < y1; py++ {
		for px := x0; px < x1; px++ {
			d := sdf(float64(px)+.5, float64(py)+.5, x, y, w, h, rad)
			if d <= 0 {
				continue
			}
			k := d / blur
			r.blend(px, py, col, math.Exp(-k*k*1.6))
		}
	}
}

func (r *Renderer) measure(s string, px float64, semi bool) float64 {
	return float64(font.MeasureString(r.fonts.face(px*r.s, semi), s)) / 64 / r.s
}

// text draws s with its left edge at x and its visual middle at cy.
func (r *Renderer) text(x, cy float64, s string, px float64, semi bool, col rgba) {
	if s == "" {
		return
	}
	face := r.fonts.face(px*r.s, semi)
	capH := face.Metrics().CapHeight
	if capH == 0 {
		capH = face.Metrics().Ascent * 7 / 10
	}
	dst := r.img.SubImage(r.clip).(*image.RGBA)
	d := &font.Drawer{
		Dst:  dst,
		Src:  image.NewUniform(color.NRGBA{uint8(col.r), uint8(col.g), uint8(col.b), uint8(col.a*255 + .5)}),
		Face: face,
		Dot:  fixed.Point26_6{X: fixed.Int26_6(x * r.s * 64), Y: fixed.Int26_6(cy*r.s*64) + capH/2},
	}
	d.DrawString(s)
}

// fit shortens s with an ellipsis to fit maxW logical pixels.
func (r *Renderer) fit(s string, px float64, semi bool, maxW float64) string {
	if r.measure(s, px, semi) <= maxW {
		return s
	}
	rs := []rune(s)
	for len(rs) > 1 {
		rs = rs[:len(rs)-1]
		t := strings.TrimRight(string(rs), " ") + "…"
		if r.measure(t, px, semi) <= maxW {
			return t
		}
	}
	return "…"
}
