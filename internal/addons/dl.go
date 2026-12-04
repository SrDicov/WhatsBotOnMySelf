// dl.go: descargador único. Detecta el dominio y elige motor:
// X/Twitter nativo, yt-dlp para sitios de video o HTTP directo para archivos.
package addons

import (
	"errors"
	"net/http"
	"os"
	"strings"

	"whatsbot-go/internal/core"
)

type Dl struct{}

func init() { core.Register(Dl{}) }

func (Dl) Commands() []string {
	return []string{"dl", "yt", "ytdl", "ytdlp", "youtube", "x", "tw", "twitter"}
}
func (Dl) IsHeavy() bool { return true }

var dlMediaHosts = []string{
	"youtube.com", "youtu.be", "tiktok.com", "instagram.com", "facebook.com",
	"fb.watch", "vimeo.com", "soundcloud.com", "twitch.tv", "dailymotion.com",
	"spotify.com", "music.apple.com", "pinterest.", "snapchat.com", "reddit.com",
}

func dlIsURL(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

func dlRaw(ctx *core.Context) string {
	raw := strings.TrimSpace(strings.Join(ctx.Args, " "))
	if raw == "" {
		raw = strings.TrimSpace(ctx.RawText)
	}
	return raw
}

func dlKnownMedia(raw string) bool {
	lower := strings.ToLower(raw)
	for _, host := range dlMediaHosts {
		if strings.Contains(lower, host) {
			return true
		}
	}
	return false
}

func (Dl) Handle(ctx *core.Context) error {
	if ctx == nil {
		return nil
	}
	raw := dlRaw(ctx)
	if raw == "" {
		if err := ctx.React("❓"); err != nil {
			return err
		}
		return ctx.SendText(dlHelpText(ctx))
	}

	// X/Twitter: manejador nativo ya existente.
	if statusID, _ := twitterStatusID(raw); statusID != "" {
		return (Twitter{}).Handle(ctx)
	}

	// Texto sin URL = búsqueda en yt-dlp.
	if !dlIsURL(raw) {
		return (Ytdl{}).Handle(ctx)
	}

	// Sitios de video conocidos: yt-dlp.
	if dlKnownMedia(raw) {
		return (Ytdl{}).Handle(ctx)
	}

	// Cualquier otra URL: intento HTTP directo.
	if err := ctx.React("⏳"); err != nil {
		return err
	}
	file, err := dlDirect(raw)
	if errors.Is(err, errDLHTML) {
		return (Ytdl{}).Handle(ctx)
	}
	if errors.Is(err, errDLTooBigSend) {
		_ = ctx.React("✅")
		return ctx.SendText("📦 El archivo es demasiado grande para enviarlo desde el VPS. Descárgalo directo:\n" + raw)
	}
	if err != nil {
		_ = ctx.React("❌")
		return ctx.SendText("❌ No pude descargar ese enlace: " + err.Error())
	}
	defer os.Remove(file.Path)

	if file.Size > dlSendMaxBytes {
		_ = ctx.React("✅")
		return ctx.SendText("📦 El archivo pesa " + dlFmtBytes(file.Size) + " y no cabe en memoria para enviarlo. Descárgalo directo:\n" + raw)
	}
	data, err := os.ReadFile(file.Path)
	if err != nil {
		_ = ctx.React("❌")
		return ctx.SendText("❌ No pude leer el archivo descargado.")
	}
	ct := file.ContentType
	if ct == "" {
		ct = http.DetectContentType(data)
	}
	switch {
	case strings.HasPrefix(ct, "image/"):
		if err := ctx.SendImage(data, ""); err != nil {
			return dlFail(ctx, err)
		}
	case strings.HasPrefix(ct, "video/"):
		if len(data) > ytdlWarnSize {
			if err := ctx.SendDocument(data, file.Filename, ""); err != nil {
				return dlFail(ctx, err)
			}
		} else if err := ctx.SendVideo(data, "📥 "+file.Filename, false); err != nil {
			return dlFail(ctx, err)
		}
	case strings.HasPrefix(ct, "audio/"):
		if err := ctx.SendAudio(data, ct, false, 0); err != nil {
			return dlFail(ctx, err)
		}
	default:
		if err := ctx.SendDocument(data, file.Filename, ""); err != nil {
			return dlFail(ctx, err)
		}
	}
	return ctx.React("✅")
}

func dlFail(ctx *core.Context, err error) error {
	_ = ctx.React("❌")
	return ctx.SendText("❌ Error enviando el archivo: " + err.Error())
}

func dlHelpText(ctx *core.Context) string {
	p := ".dl"
	if ctx != nil && strings.TrimSpace(ctx.Prefix+ctx.Command) != "" {
		p = strings.TrimSpace(ctx.Prefix + ctx.Command)
	}
	return "📥 *Descargador*\n\n" +
		"Pega cualquier enlace y elijo el motor:\n" +
		"• YouTube/TikTok/redes → menú de formatos\n" +
		"• X/Twitter → descarga nativa\n" +
		"• Archivo directo → descarga HTTP\n\n" +
		"Ejemplos:\n• `" + p + " https://youtu.be/...`\n• `" + p + " https://x.com/.../status/...`\n• `" + p + " https://sitio.com/archivo.pdf`"
}
