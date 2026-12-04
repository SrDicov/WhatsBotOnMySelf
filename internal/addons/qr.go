// qr.go porta addons/qr.js: generación y lectura de códigos QR.
package addons

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"strings"
	"unicode/utf16"

	"github.com/disintegration/imaging"
	"github.com/liyue201/goqr"
	qrcode "github.com/skip2/go-qrcode"
	_ "golang.org/x/image/webp"

	"whatsbot-go/internal/core"
)

const (
	qrMaxText       = 1000
	qrMaxImageBytes = 16 * 1024 * 1024
	qrMaxDecoded    = 1500
)

// qrScales replica las escalas que usaba `.scan` y añade la imagen original.
var qrScales = []int{1200, 800, 1600, 2000, 600, 2400, 0}

// qrEncode y qrDecode son inyectables para las pruebas.
var qrEncode = func(text string) ([]byte, error) {
	return qrcode.Encode(text, qrcode.Medium, 640)
}

var qrDecode = func(img image.Image) (string, error) {
	codes, err := goqr.Recognize(img)
	if err != nil {
		return "", err
	}
	for _, code := range codes {
		if code != nil && len(code.Payload) > 0 {
			return string(code.Payload), nil
		}
	}
	return "", nil
}

// Qr porta el addon .qr.
type Qr struct{}

// Commands cumple core.Addon.
func (Qr) Commands() []string { return []string{"qr"} }

// Handle replica los dos modos del addon original.
func (q Qr) Handle(ctx *core.Context) error {
	if ctx == nil {
		return nil
	}

	text := strings.TrimSpace(strings.Join(ctx.Args, " "))

	if text == "" {
		buffer, hasImage, err := qrSourceImage(ctx)
		if err != nil {
			return qrFail(ctx, err)
		}
		if !hasImage || len(buffer) == 0 {
			if reactErr := ctx.React("⚠️"); reactErr != nil {
				return reactErr
			}
			return ctx.Reply("📱 *Códigos QR*\n\n• `.qr <texto o url>` → genera un QR\n• Responde a una imagen con `.qr` → lee su contenido")
		}

		if len(buffer) > qrMaxImageBytes {
			if reactErr := ctx.React("⚠️"); reactErr != nil {
				return reactErr
			}
			return ctx.Reply("❌ Imagen demasiado grande (máx 16MB).")
		}

		if reactErr := ctx.React("🔍"); reactErr != nil {
			return reactErr
		}
		decoded, err := qrDecodeBuffer(buffer)
		if err != nil {
			return qrFail(ctx, err)
		}
		clean := qrClean(decoded)
		if clean == "" {
			if reactErr := ctx.React("❌"); reactErr != nil {
				return reactErr
			}
			return ctx.Reply("No encontré ningún QR legible en esa imagen. Acércala, mejora la luz o mándala en mejor calidad.")
		}

		if reactErr := ctx.React("✅"); reactErr != nil {
			return reactErr
		}
		if qrJSLength(clean) > qrMaxDecoded {
			clean = qrTruncate(clean, qrMaxDecoded) + "…"
		}
		return ctx.Reply("🔓 *Contenido del QR:*\n\n" + clean)
	}

	if qrJSLength(text) > qrMaxText {
		if reactErr := ctx.React("⚠️"); reactErr != nil {
			return reactErr
		}
		return ctx.Reply(fmt.Sprintf("❌ Máximo %d caracteres.", qrMaxText))
	}

	if reactErr := ctx.React("⏳"); reactErr != nil {
		return reactErr
	}
	png, err := qrEncode(text)
	if err != nil {
		return qrFail(ctx, err)
	}
	if err := ctx.SendImage(png, fmt.Sprintf("📱 QR de %d caracteres", qrJSLength(text))); err != nil {
		return qrFail(ctx, err)
	}
	return ctx.React("✅")
}

// qrSourceImage devuelve la imagen adjunta al mensaje o la citada.
func qrSourceImage(ctx *core.Context) ([]byte, bool, error) {
	if ctx.Message != nil && ctx.Message.Message != nil && ctx.Message.Message.GetImageMessage() != nil {
		data, err := ctx.DownloadMedia()
		return data, true, err
	}
	if quoted := ctx.QuotedMessage(); quoted != nil && quoted.GetImageMessage() != nil {
		data, err := ctx.DownloadQuoted()
		return data, true, err
	}
	return nil, false, nil
}

// qrDecodeBuffer prueba varias escalas y una variante en grises para leer QR
// pequeños, borrosos o con poco contraste (antes vivía en `.scan`).
func qrDecodeBuffer(buffer []byte) (string, error) {
	img, _, err := image.Decode(bytes.NewReader(buffer))
	if err != nil {
		return "", err
	}
	for _, side := range qrScales {
		candidate := img
		if side > 0 {
			candidate = qrFitInside(img, side)
		}
		if data, err := qrDecode(candidate); err == nil && data != "" {
			return data, nil
		}
	}
	if data, err := qrDecode(qrGrayscale(img)); err == nil && data != "" {
		return data, nil
	}
	return "", nil
}

// qrGrayscale convierte a gris conservando el tamaño original.
func qrGrayscale(img image.Image) image.Image {
	b := img.Bounds()
	out := image.NewGray(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			out.Set(x, y, img.At(x, y))
		}
	}
	return out
}

// qrClean normaliza saltos de línea y elimina bytes nulos antes de responder.
func qrClean(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.ReplaceAll(text, "\x00", "")
	return strings.TrimSpace(text)
}

// qrFitInside replica resize({fit:'inside', withoutEnlargement:true}) sobre un
// cuadro cuadrado, preservando alfa (ensureAlpha).
func qrFitInside(img image.Image, side int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	maxDim := w
	if h > maxDim {
		maxDim = h
	}
	var out image.Image = img
	if maxDim > side && maxDim > 0 {
		scale := float64(side) / float64(maxDim)
		out = imaging.Resize(img, int(float64(w)*scale), int(float64(h)*scale), imaging.Lanczos)
	}
	rgba := image.NewNRGBA(image.Rect(0, 0, out.Bounds().Dx(), out.Bounds().Dy()))
	draw.Draw(rgba, rgba.Bounds(), out, out.Bounds().Min, draw.Src)
	return rgba
}

func qrFail(ctx *core.Context, err error) error {
	if err != nil {
		fmt.Printf("❌ [qr]: %v\n", err)
	}
	if reactErr := ctx.React("❌"); reactErr != nil {
		return reactErr
	}
	return nil
}

// qrJSLength imita String.length de JavaScript (unidades UTF-16).
func qrJSLength(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

func qrTruncate(s string, units int) string {
	var b strings.Builder
	used := 0
	for _, r := range s {
		rl := utf16.RuneLen(r)
		if used+rl > units {
			break
		}
		b.WriteRune(r)
		used += rl
	}
	return b.String()
}

func init() { core.Register(Qr{}) }
