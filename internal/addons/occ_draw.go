package addons

import (
	"image"
	"image/color"
	"image/draw"
	"math"
)

func occFillRect(dst *image.NRGBA, x, y, w, h int, c color.NRGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	r := image.Rect(x, y, x+w, y+h).Intersect(dst.Bounds())
	if r.Empty() {
		return
	}
	draw.Draw(dst, r, &image.Uniform{C: c}, image.Point{}, draw.Src)
}

func occInsideRoundRect(px, py, x, y, w, h, r int) bool {
	if px < x || py < y || px >= x+w || py >= y+h {
		return false
	}
	if r <= 0 {
		return true
	}
	if r > w/2 {
		r = w / 2
	}
	if r > h/2 {
		r = h / 2
	}
	cx, cy := x+r, y+r
	switch {
	case px < cx && py < cy:
		return (px-cx)*(px-cx)+(py-cy)*(py-cy) <= r*r
	case px >= x+w-r && py < cy:
		cx = x + w - r
		return (px-cx)*(px-cx)+(py-cy)*(py-cy) <= r*r
	case px < cx && py >= y+h-r:
		cy = y + h - r
		return (px-cx)*(px-cx)+(py-cy)*(py-cy) <= r*r
	case px >= x+w-r && py >= y+h-r:
		cx = x + w - r
		cy = y + h - r
		return (px-cx)*(px-cx)+(py-cy)*(py-cy) <= r*r
	}
	return true
}

func occRoundRect(dst *image.NRGBA, x, y, w, h, r int, c color.NRGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	for py := y; py < y+h; py++ {
		for px := x; px < x+w; px++ {
			if occInsideRoundRect(px, py, x, y, w, h, r) {
				dst.SetNRGBA(px, py, c)
			}
		}
	}
}

func occRoundRectStroke(dst *image.NRGBA, x, y, w, h, r, t int, c color.NRGBA) {
	if w <= 0 || h <= 0 || t <= 0 {
		return
	}
	ir := r - t
	if ir < 0 {
		ir = 0
	}
	for py := y; py < y+h; py++ {
		for px := x; px < x+w; px++ {
			if occInsideRoundRect(px, py, x, y, w, h, r) &&
				!occInsideRoundRect(px, py, x+t, y+t, w-2*t, h-2*t, ir) {
				dst.SetNRGBA(px, py, c)
			}
		}
	}
}

func occCircle(dst *image.NRGBA, cx, cy, r int, c color.NRGBA) {
	if r <= 0 {
		return
	}
	for py := cy - r; py <= cy+r; py++ {
		for px := cx - r; px <= cx+r; px++ {
			dx, dy := px-cx, py-cy
			if dx*dx+dy*dy <= r*r {
				if image.Pt(px, py).In(dst.Bounds()) {
					dst.SetNRGBA(px, py, c)
				}
			}
		}
	}
}

func occCircleStroke(dst *image.NRGBA, cx, cy, r, t int, c color.NRGBA) {
	if r <= 0 || t <= 0 {
		return
	}
	in := r - t
	if in < 0 {
		in = 0
	}
	for py := cy - r; py <= cy+r; py++ {
		for px := cx - r; px <= cx+r; px++ {
			dx, dy := px-cx, py-cy
			d := dx*dx + dy*dy
			if d <= r*r && d >= in*in {
				if image.Pt(px, py).In(dst.Bounds()) {
					dst.SetNRGBA(px, py, c)
				}
			}
		}
	}
}

func occAngleIn(ang, start, end float64) bool {
	for k := -2; k <= 2; k++ {
		a := ang + 2*math.Pi*float64(k)
		if a >= start && a <= end {
			return true
		}
	}
	return false
}

func occArc(dst *image.NRGBA, cx, cy, r, t int, start, end float64, c color.NRGBA) {
	if r <= 0 || t <= 0 {
		return
	}
	in := r - t
	if in < 0 {
		in = 0
	}
	for py := cy - r; py <= cy+r; py++ {
		for px := cx - r; px <= cx+r; px++ {
			dx, dy := px-cx, py-cy
			d := dx*dx + dy*dy
			if d < in*in || d > r*r {
				continue
			}
			ang := math.Atan2(float64(dy), float64(dx))
			if occAngleIn(ang, start, end) && image.Pt(px, py).In(dst.Bounds()) {
				dst.SetNRGBA(px, py, c)
			}
		}
	}
}

func occLineThick(dst *image.NRGBA, x1, y1, x2, y2, t int, c color.NRGBA) {
	if t < 1 {
		t = 1
	}
	steps := int(math.Max(math.Abs(float64(x2-x1)), math.Abs(float64(y2-y1))))
	if steps < 1 {
		steps = 1
	}
	rad := t / 2
	if rad < 1 {
		rad = 1
	}
	for i := 0; i <= steps; i++ {
		f := float64(i) / float64(steps)
		x := int(math.Round(float64(x1) + (float64(x2)-float64(x1))*f))
		y := int(math.Round(float64(y1) + (float64(y2)-float64(y1))*f))
		occCircle(dst, x, y, rad, c)
	}
}

func occTriangle(dst *image.NRGBA, x1, y1, x2, y2, x3, y3 int, c color.NRGBA) {
	minX := occMinInt(x1, occMinInt(x2, x3))
	maxX := occMaxInt(x1, occMaxInt(x2, x3))
	minY := occMinInt(y1, occMinInt(y2, y3))
	maxY := occMaxInt(y1, occMaxInt(y2, y3))
	den := float64((y2-y3)*(x1-x3) + (x3-x2)*(y1-y3))
	if den == 0 {
		return
	}
	for py := minY; py <= maxY; py++ {
		for px := minX; px <= maxX; px++ {
			a := float64((y2-y3)*(px-x3)+(x3-x2)*(py-y3)) / den
			b := float64((y3-y1)*(px-x3)+(x1-x3)*(py-y3)) / den
			cc := 1 - a - b
			if a >= -0.001 && b >= -0.001 && cc >= -0.001 && image.Pt(px, py).In(dst.Bounds()) {
				dst.SetNRGBA(px, py, c)
			}
		}
	}
}

func occMinInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func occMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
