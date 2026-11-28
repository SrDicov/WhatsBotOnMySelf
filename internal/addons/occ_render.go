package addons

import (
	"image"
	"image/color"

	"github.com/disintegration/imaging"
	"golang.org/x/image/font"
)

const (
	occSize     = 512
	occScale    = 2
	occCanvas   = occSize * occScale
	occWaveBars = 32
)

var (
	occColorBubble  = color.NRGBA{0x1f, 0x2c, 0x34, 0xff}
	occColorQuote   = color.NRGBA{0x18, 0x22, 0x29, 0xff}
	occColorText    = color.NRGBA{0xe9, 0xed, 0xef, 0xff}
	occColorMuted   = color.NRGBA{0x86, 0x96, 0xa0, 0xff}
	occColorPending = color.NRGBA{0x59, 0x6a, 0x73, 0xff}
	occColorPlayed  = color.NRGBA{0xe9, 0xed, 0xef, 0xff}
	occColorDot     = color.NRGBA{0x53, 0xbd, 0xeb, 0xff}
)

type occRenderer struct {
	cache *citaFaceCache
}

func newOccRenderer() (*occRenderer, error) {
	normal, bold, err := citaLoadFonts()
	if err != nil {
		return nil, err
	}
	return &occRenderer{cache: &citaFaceCache{
		normal: normal, bold: bold, faces: make(map[[2]int]font.Face),
	}}, nil
}

func (r *occRenderer) face(bold bool, size int) font.Face {
	f, err := r.cache.face(bold, size)
	if err != nil {
		return nil
	}
	return f
}

func occMeasure(face font.Face, size int, text string) int {
	if face == nil {
		return 0
	}
	return citaMeasureMixed(face, size, text)
}

func occDrawText(r *occRenderer, dst *image.NRGBA, text string, x, baseline, size int, c color.NRGBA) {
	occDrawTextBold(r, dst, false, text, x, baseline, size, c)
}

func occDrawTextBold(r *occRenderer, dst *image.NRGBA, bold bool, text string, x, baseline, size int, c color.NRGBA) {
	face := r.face(bold, size)
	if face == nil || text == "" {
		return
	}
	citaDrawMixed(dst, image.NewUniform(c), face, size, x, baseline, text)
}

type occModel struct {
	Name       string
	Avatar     []byte
	Text       string
	Time       string
	QuotedName string
	QuotedText string
	Audio      bool
	Duration   int
	Wave       []float64
}

func occRender(m occModel) ([]byte, error) {
	r, err := newOccRenderer()
	if err != nil {
		return nil, err
	}
	canvas := image.NewNRGBA(image.Rect(0, 0, occCanvas, occCanvas))
	occDrawSticker(r, canvas, m, -1)
	final := imaging.Resize(canvas, occSize, occSize, imaging.Lanczos)
	return citaEncodePNG(final)
}

func occRenderFrames(m occModel, fps int) ([][]byte, error) {
	if fps < 1 {
		fps = 1
	}
	r, err := newOccRenderer()
	if err != nil {
		return nil, err
	}
	total := m.Duration * fps
	if total < 1 {
		total = 1
	}
	out := make([][]byte, 0, total)
	for i := 0; i < total; i++ {
		canvas := image.NewNRGBA(image.Rect(0, 0, occCanvas, occCanvas))
		progress := 1.0
		if total > 1 {
			progress = float64(i) / float64(total-1)
		}
		occDrawSticker(r, canvas, m, progress)
		final := imaging.Resize(canvas, occSize, occSize, imaging.Lanczos)
		png, err := citaEncodePNG(final)
		if err != nil {
			return nil, err
		}
		out = append(out, png)
	}
	return out, nil
}
