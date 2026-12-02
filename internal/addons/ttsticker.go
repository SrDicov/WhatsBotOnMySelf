package addons

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/k4wai1/tiktok-sticker-to-any/pkg/extractor"
	"go.mau.fi/whatsmeow/proto/waE2E"

	"whatsbot-go/internal/core"
)

func init() { core.Register(TTSticker{}) }

// TTSticker convierte capturas o grabaciones de un sticker de TikTok en
// stickers de WhatsApp usando el paquete pkg/extractor.
type TTSticker struct{}

func (TTSticker) Commands() []string { return []string{"ttst", "ttsticker", "tiktokst", "tkst"} }

func (TTSticker) IsHeavy() bool { return true }

type ttstMedia struct {
	Data  []byte
	Mime  string
	Video bool
}

type ttstOptions struct {
	BG     string
	NoLoop bool
}

var (
	ttstProcessFn  = extractor.Process
	ttstMkdirTemp  = func(string, string) (string, error) { return stickerNewWorkDir() }
	ttstRemoveAll  = os.RemoveAll
	ttstExtractFn  = ttstExtractMedia
	ttstStaticFn   = stickersProcessStatic
	ttstAnimatedFn = stickersProcessAnimated
	ttstSendFn     = func(ctx *core.Context, data []byte, animated bool) error {
		return ctx.SendStickerQuoted(data, animated, ctx.Message)
	}
	ttstNow = time.Now
)

func ttstParseArgs(args []string) ttstOptions {
	out := ttstOptions{BG: "auto"}
	for _, arg := range args {
		for _, part := range strings.Fields(strings.ToLower(arg)) {
			switch part {
			case "fondo", "keep", "bg":
				out.BG = "keep"
			case "sinfondo", "nobg", "remove":
				out.BG = "remove"
			case "ambos", "both":
				out.BG = "both"
			case "auto":
				out.BG = "auto"
			case "noloop":
				out.NoLoop = true
			}
		}
	}
	return out
}

func ttstExtractMedia(ctx *core.Context) (ttstMedia, error) {
	if ctx == nil {
		return ttstMedia{}, nil
	}
	if ctx.Message != nil {
		if media, ok := ttstMediaOf(ctx.Message.Message); ok {
			data, err := ctx.DownloadMedia()
			if err != nil {
				return ttstMedia{}, err
			}
			media.Data = data
			return media, nil
		}
	}
	if quoted := saUnwrapMessage(ctx.QuotedMessage()); quoted != nil {
		if media, ok := ttstMediaOf(quoted); ok {
			data, err := ctx.DownloadQuoted()
			if err != nil {
				return ttstMedia{}, err
			}
			media.Data = data
			return media, nil
		}
	}
	return ttstMedia{}, nil
}

func ttstMediaOf(msg *waE2E.Message) (ttstMedia, bool) {
	msg = saUnwrapMessage(msg)
	if msg == nil {
		return ttstMedia{}, false
	}
	if img := msg.GetImageMessage(); img != nil {
		mime := img.GetMimetype()
		if mime == "" {
			mime = "image/jpeg"
		}
		return ttstMedia{Mime: mime}, true
	}
	if vid := msg.GetVideoMessage(); vid != nil {
		mime := vid.GetMimetype()
		if mime == "" {
			mime = "video/mp4"
		}
		return ttstMedia{Mime: mime, Video: true}, true
	}
	return ttstMedia{}, false
}

func ttstInputExt(media ttstMedia) string {
	switch strings.ToLower(media.Mime) {
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "video/webm":
		return ".webm"
	case "video/quicktime":
		return ".mov"
	case "video/x-matroska":
		return ".mkv"
	}
	if media.Video {
		return ".mp4"
	}
	return ".jpg"
}

func (TTSticker) Handle(ctx *core.Context) error {
	if ctx == nil {
		return nil
	}
	opts := ttstParseArgs(ctx.Args)
	_ = ctx.React("⏳")

	media, err := ttstExtractFn(ctx)
	if err != nil {
		return ttstFail(ctx, fmt.Errorf("descargando medio: %w", err))
	}
	if len(media.Data) == 0 {
		_ = ctx.React("⚠️")
		return ctx.Reply("Envía o responde a una captura o video de un sticker de TikTok previsualizado y vuelve a intentarlo.")
	}

	tmpDir, err := ttstMkdirTemp("", "ttsticker_*")
	if err != nil {
		return ttstFail(ctx, err)
	}
	defer ttstRemoveAll(tmpDir)

	inputPath := filepath.Join(tmpDir, "input"+ttstInputExt(media))
	if err := os.WriteFile(inputPath, media.Data, 0o600); err != nil {
		return ttstFail(ctx, err)
	}

	format := "png"
	if media.Video {
		// El WebP animado que produce el extractor no lo puede decodificar
		// ffmpeg, así que pedimos GIF (conserva alfa y resolución nativa).
		format = "gif"
	}
	outPath := filepath.Join(tmpDir, "sticker."+format)
	res, err := ttstProcessFn(extractor.Options{
		Input:  inputPath,
		Output: outPath,
		Format: format,
		BG:     opts.BG,
		NoLoop: opts.NoLoop,
	})
	if err != nil {
		return ttstFail(ctx, err)
	}

	sent := 0
	for i, out := range res.Outputs {
		raw, err := os.ReadFile(out)
		if err != nil {
			return ttstFail(ctx, err)
		}
		final, err := ttstConvert(raw, res.Image, tmpDir, fmt.Sprintf("%d_%d", ttstNow().UnixNano(), i))
		if err != nil {
			return ttstFail(ctx, err)
		}
		limit := stickersStaticLimit
		animated := !res.Image
		if animated {
			limit = stickersAnimatedLimit
		}
		if len(final) == 0 || len(final) > limit {
			return ttstFail(ctx, fmt.Errorf("sticker fuera del límite de peso"))
		}
		if err := ttstSendFn(ctx, stickersApplyExif(final, limit), animated); err != nil {
			return ttstFail(ctx, err)
		}
		sent++
	}
	if sent == 0 {
		return ttstFail(ctx, fmt.Errorf("el extractor no devolvió archivos"))
	}
	return ctx.React("✅")
}

func ttstConvert(raw []byte, image bool, dir, id string) ([]byte, error) {
	if image {
		return ttstStaticFn(raw, false, "none", dir, id, stickersStaticLimit, "png", false)
	}
	return ttstAnimatedFn(raw, "default", false, false, "none", dir, id, "gif", stickersAnimatedLimit, true, false)
}

func ttstFail(ctx *core.Context, err error) error {
	slog.Error("❌ [ttsticker] Error:", "error", err)
	if ctx == nil {
		return nil
	}
	_ = ctx.React("❌")
	low := strings.ToLower(err.Error())
	if strings.Contains(low, "modal") || strings.Contains(low, "previsualiz") || strings.Contains(low, "sticker centrado") {
		return ctx.Reply("No encontré el sticker abierto en pantalla. Toca el sticker en TikTok para previsualizarlo antes de tomar la captura o grabar.")
	}
	return ctx.Reply("❌ No pude extraer el sticker. Asegúrate de enviar una captura o grabación donde el sticker de TikTok se vea completo.")
}
