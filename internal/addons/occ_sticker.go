package addons

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"

	"github.com/disintegration/imaging"
)

type occBubbleLayout struct {
	x, y, w, h              int
	padX, padTop, padBottom int
	nameSize, nameH         int
	textSize, textLineH     int
	textLines               []occLine
	quoteH                  int
	quoteLines              []occLine
	quoteNameH              int
	quoteLineH              int
	timeSize, timeH         int
	waveY, waveX, waveW     int
	avatarR                 int
	avatarCX, avatarCY      int
}

var occNamePalette = []color.NRGBA{
	{0x53, 0xbd, 0xeb, 0xff},
	{0x25, 0xd3, 0x66, 0xff},
	{0xff, 0xa5, 0x00, 0xff},
	{0xff, 0x7e, 0xb3, 0xff},
	{0xb3, 0x88, 0xff, 0xff},
	{0xff, 0xd1, 0x66, 0xff},
	{0x7e, 0xd3, 0x7e, 0xff},
}

func occNameColor(name string) color.NRGBA {
	var h uint32 = 2166136261
	for _, r := range name {
		h ^= uint32(r)
		h *= 16777619
	}
	return occNamePalette[int(h)%len(occNamePalette)]
}

func occDrawSticker(r *occRenderer, dst *image.NRGBA, m occModel, progress float64) {
	S := occScale
	lay := occLayoutBubble(r, m)
	y := (occCanvas - lay.h) / 2
	if y < 8*S {
		y = 8 * S
	}
	if y+lay.h > occCanvas-8*S {
		y = occCanvas - 8*S - lay.h
	}
	lay.y = y
	lay.avatarCY = y + lay.avatarR
	occDrawAvatar(r, dst, m, lay.avatarCX, lay.avatarCY, lay.avatarR)
	occDrawTailTopLeft(dst, lay.x, lay.y, 12*S)
	occRoundRect(dst, lay.x, lay.y, lay.w, lay.h, 14*S, occColorBubble)
	occDrawBubbleContent(r, dst, m, lay, progress)
}

func occDrawTailTopLeft(dst *image.NRGBA, x, y, size int) {
	occTriangle(dst, x+8, y+2, x-2, y-size, x+size+6, y+2, occColorBubble)
}

func occLayoutBubble(r *occRenderer, m occModel) occBubbleLayout {
	S := occScale
	avD := 64 * S
	margin := 8 * S
	bubbleX := margin + avD + 8*S
	bubbleW := occCanvas - bubbleX - margin
	padX, padTop, padBottom := 12*S, 10*S, 8*S
	nameSize, nameH := 20*S, 26*S
	timeSize, timeH := 13*S, 18*S
	textMaxW := bubbleW - 2*padX

	quoteLines, quoteNameH, quoteLineH, quoteH := occLayoutQuote(r, m, textMaxW, S)
	gapQuote := 0
	if quoteH > 0 {
		gapQuote = 8 * S
	}

	lay := occBubbleLayout{
		x: bubbleX, w: bubbleW, padX: padX, padTop: padTop, padBottom: padBottom,
		nameSize: nameSize, nameH: nameH, quoteH: quoteH, quoteLines: quoteLines,
		quoteNameH: quoteNameH, quoteLineH: quoteLineH, timeSize: timeSize, timeH: timeH,
		avatarR: avD / 2, avatarCX: margin + avD/2,
	}

	if m.Audio {
		playerH := 78 * S
		lay.h = padTop + nameH + quoteH + gapQuote + playerH + padBottom
		return lay
	}

	fixedH := padTop + nameH + quoteH + gapQuote + timeH + padBottom
	maxTextH := occCanvas - 16*S - fixedH
	lay.textSize, lay.textLineH, lay.textLines = occLayoutTextFit(r, m.Text, textMaxW, maxTextH, S)
	lay.h = fixedH + len(lay.textLines)*lay.textLineH
	return lay
}

func occLayoutQuote(r *occRenderer, m occModel, maxW, S int) (lines []occLine, nameH, lineH, totalH int) {
	if strings.TrimSpace(m.QuotedText) == "" {
		return nil, 0, 0, 0
	}
	lineSize := 16 * S
	nameH, lineH = 22*S, 21*S
	pad, bar := 8*S, 4*S
	innerW := maxW - bar - pad*2
	if innerW < 40*S {
		innerW = 40 * S
	}
	face := r.face(false, lineSize)
	lines = occWrapText(face, lineSize, m.QuotedText, innerW)
	if len(lines) > 3 {
		lines = lines[:3]
		lines[2].Text = occEllipsize(face, lineSize, lines[2].Text+"…", innerW)
		lines[2].Width = occMeasure(face, lineSize, lines[2].Text)
	}
	totalH = pad*2 + nameH + len(lines)*lineH
	return lines, nameH, lineH, totalH
}

func occLayoutTextFit(r *occRenderer, text string, maxW, maxH, S int) (size, lineH int, lines []occLine) {
	text = strings.TrimSpace(text)
	if text == "" {
		text = " "
	}
	for sz := 22 * S; sz >= 15*S; sz -= S {
		face := r.face(false, sz)
		ls := occWrapText(face, sz, text, maxW)
		lh := int(math.Round(float64(sz) * 1.32))
		if len(ls)*lh <= maxH {
			return sz, lh, ls
		}
	}
	size = 15 * S
	face := r.face(false, size)
	lines = occWrapText(face, size, text, maxW)
	lineH = int(math.Round(float64(size) * 1.32))
	maxLines := maxH / lineH
	if maxLines < 1 {
		maxLines = 1
	}
	if len(lines) > maxLines {
		lines = lines[:maxLines]
		last := len(lines) - 1
		lines[last].Text = occEllipsize(face, size, lines[last].Text+"…", maxW)
		lines[last].Width = occMeasure(face, size, lines[last].Text)
	}
	return size, lineH, lines
}

func occDrawBubbleContent(r *occRenderer, dst *image.NRGBA, m occModel, lay occBubbleLayout, progress float64) {
	S := occScale
	x := lay.x + lay.padX
	y := lay.y + lay.padTop
	nameFace := r.face(true, lay.nameSize)
	name := m.Name
	if name == "" {
		name = "~"
	}
	name = occEllipsize(nameFace, lay.nameSize, name, lay.w-2*lay.padX)
	occDrawTextBold(r, dst, true, name, x, y+18*S, lay.nameSize, occNameColor(name))
	cursorY := y + lay.nameH

	if lay.quoteH > 0 {
		qPad, bar := 8*S, 4*S
		qX := x
		qY := cursorY
		qW := lay.w - 2*lay.padX
		occRoundRect(dst, qX, qY, qW, lay.quoteH, 8*S, occColorQuote)
		occRoundRect(dst, qX+6*S, qY+6*S, bar, lay.quoteH-12*S, 2*S, occNameColor(m.QuotedName))
		qFace := r.face(true, 16*S)
		qName := m.QuotedName
		if qName == "" {
			qName = "~"
		}
		qName = occEllipsize(qFace, 16*S, qName, qW-24*S)
		occDrawTextBold(r, dst, true, qName, qX+16*S, qY+qPad+15*S, 16*S, occNameColor(qName))
		for i, line := range lay.quoteLines {
			base := qY + qPad + lay.quoteNameH + i*lay.quoteLineH + 14*S
			occDrawText(r, dst, line.Text, qX+16*S, base, 16*S, occColorMuted)
		}
		cursorY += lay.quoteH + 8*S
	}

	if m.Audio {
		occDrawAudioPlayer(r, dst, m, lay, cursorY, progress)
		return
	}
	for i, line := range lay.textLines {
		base := cursorY + int(math.Round(float64(lay.textSize)*0.95)) + i*lay.textLineH
		occDrawText(r, dst, line.Text, x, base, lay.textSize, occColorText)
	}
	tFace := r.face(false, lay.timeSize)
	tw := occMeasure(tFace, lay.timeSize, m.Time)
	tx := lay.x + lay.w - lay.padX - tw
	ty := lay.y + lay.h - lay.padBottom - 2*S
	occDrawText(r, dst, m.Time, tx, ty, lay.timeSize, occColorMuted)
}

func occDrawAudioPlayer(r *occRenderer, dst *image.NRGBA, m occModel, lay occBubbleLayout, top int, progress float64) {
	S := occScale
	if progress < 0 {
		progress = 0
	}
	if progress > 1 {
		progress = 1
	}
	innerX := lay.x + lay.padX
	innerW := lay.w - 2*lay.padX
	playerH := lay.h - (top - lay.y) - lay.padBottom
	waveTop := top + 8*S
	waveBottom := top + playerH - 24*S
	waveCY := (waveTop + waveBottom) / 2
	pauseCX := innerX + 20*S
	barW, barH := 5*S, 22*S
	occRoundRect(dst, pauseCX-barW-3*S, waveCY-barH/2, barW, barH, 2*S, occColorPlayed)
	occRoundRect(dst, pauseCX+3*S, waveCY-barH/2, barW, barH, 2*S, occColorPlayed)

	bars := len(m.Wave)
	if bars == 0 {
		bars = occWaveBars
	}
	wave := m.Wave
	if len(wave) == 0 {
		wave = occFallbackWave([]byte(m.Time), bars)
	}
	pillW := 44 * S
	waveX := pauseCX + 26*S
	waveW := innerX + innerW - pillW - 10*S - waveX
	if waveW < 60*S {
		waveW = 60 * S
	}
	bw := 3 * S
	gap := 1 * S
	if bars > 1 {
		gap = (waveW - bars*bw) / (bars - 1)
	}
	if gap < 1*S {
		gap = 1 * S
	}
	waveH := waveBottom - waveTop
	for i := 0; i < bars && i < len(wave); i++ {
		amp := wave[i]
		if amp < 0 {
			amp = 0
		}
		if amp > 1 {
			amp = 1
		}
		h := 6*S + int(amp*float64(waveH-6*S))
		c := occColorPending
		if float64(i) < progress*float64(bars) {
			c = occColorPlayed
		}
		occRoundRect(dst, waveX+i*(bw+gap), waveCY-h/2, bw, h, bw/2, c)
	}
	dotX := waveX + int(progress*float64(waveW))
	occCircle(dst, dotX, waveCY, 5*S, occColorDot)

	elapsed := int(math.Round(progress * float64(m.Duration)))
	if elapsed < 0 {
		elapsed = 0
	}
	if elapsed > m.Duration {
		elapsed = m.Duration
	}
	occDrawText(r, dst, occFormatDuration(elapsed), innerX, top+playerH-6*S, 13*S, occColorMuted)
	pillX := innerX + innerW - pillW
	pillY := waveCY - 12*S
	occRoundRect(dst, pillX, pillY, pillW, 24*S, 12*S, occColorQuote)
	pFace := r.face(true, 12*S)
	pText := "1×"
	pw := occMeasure(pFace, 12*S, pText)
	occDrawTextBold(r, dst, true, pText, pillX+(pillW-pw)/2, pillY+16*S, 12*S, occColorMuted)
}

func occDrawAvatar(r *occRenderer, dst *image.NRGBA, m occModel, cx, cy, radius int) {
	if len(m.Avatar) > 0 {
		if img, _, err := image.Decode(bytes.NewReader(m.Avatar)); err == nil {
			d := radius * 2
			fill := imaging.Fill(img, d, d, imaging.Center, imaging.Lanczos)
			occCircleAlpha(fill)
			draw.Draw(dst, image.Rect(cx-radius, cy-radius, cx+radius, cy+radius), fill, image.Point{}, draw.Over)
			return
		}
	}
	occCircle(dst, cx, cy, radius, occAvatarColor(m.Name))
	initial := occInitial(m.Name)
	size := int(float64(radius) * 0.95)
	face := r.face(true, size)
	w := occMeasure(face, size, initial)
	occDrawTextBold(r, dst, true, initial, cx-w/2, cy+size/3, size, color.NRGBA{255, 255, 255, 255})
}

func occCircleAlpha(img *image.NRGBA) {
	b := img.Bounds()
	d := b.Dx()
	r := float64(d) / 2
	for y := 0; y < d; y++ {
		for x := 0; x < d; x++ {
			dx := float64(x) + 0.5 - r
			dy := float64(y) + 0.5 - r
			dist := math.Hypot(dx, dy)
			a := 1.0
			if dist > r-1 {
				a = math.Max(0, r-dist)
			}
			if dist >= r {
				a = 0
			}
			c := img.NRGBAAt(b.Min.X+x, b.Min.Y+y)
			c.A = uint8(float64(c.A) * a)
			img.SetNRGBA(b.Min.X+x, b.Min.Y+y, c)
		}
	}
}
