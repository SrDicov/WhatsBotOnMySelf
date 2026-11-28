package addons

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"

	"whatsbot-go/internal/core"
)

const occAudioFPS = 10

var (
	occNow                  = time.Now
	occDownloadFn           = saDownloadFn
	occPrepareAudioFn       = saPrepareAudio
	occDecodeWaveFn         = occDecodeWavePCM
	occEncodeWebPFn         = occEncodeWebP
	occRenderFramesFn       = occRenderFrames
	occEncodeAnimatedWebPFn = occEncodeAnimatedWebP
	occApplyExifFn          = saApplyExif
	occBuildAudioStickerFn  = saBuildAudioSticker
	occUploadFn             = func(client *whatsmeow.Client, data []byte, mt whatsmeow.MediaType) (whatsmeow.UploadResponse, error) {
		if client == nil {
			return whatsmeow.UploadResponse{FileLength: uint64(len(data))}, nil
		}
		return saUploadFn(client, data, mt)
	}
)

type Occ struct{}

func init() { core.Register(Occ{}) }

func (Occ) Commands() []string { return []string{"occ", "ocurrencia"} }

func (Occ) IsHeavy() bool { return true }

func (Occ) Handle(ctx *core.Context) error {
	if ctx == nil || ctx.Message == nil || ctx.Message.Message == nil {
		return nil
	}
	quoted := saUnwrapMessage(ctx.QuotedMessage())
	var (
		text      string
		audioData []byte
		audioSecs float64
		audioPTT  bool
		isAudio   bool
		targetRaw string
	)
	if quoted != nil {
		info := ctx.ContextInfo()
		targetRaw = info.GetParticipant()
		if targetRaw == "" {
			targetRaw = ctx.ChatJID().String()
		}
		media := saClassify(quoted)
		switch {
		case media.Kind == saKindAudio:
			isAudio = true
			audioPTT = media.PTT
			audioSecs = float64(quoted.GetAudioMessage().GetSeconds())
			data, err := occDownloadFn(ctx, media.Download)
			if err != nil {
				return occFail(ctx, fmt.Errorf("descargando audio: %w", err))
			}
			audioData = data
		case media.NestedAudio != nil:
			isAudio = true
			audioPTT = media.NestedAudio.GetPTT()
			audioSecs = float64(media.NestedAudio.GetSeconds())
			data, err := occDownloadFn(ctx, media.NestedAudio)
			if err != nil {
				return occFail(ctx, fmt.Errorf("descargando audio: %w", err))
			}
			audioData = data
		default:
			text = occTextOf(quoted)
			if text == "" {
				text = occMediaPlaceholder(quoted)
			}
		}
	}

	if !isAudio && strings.TrimSpace(text) == "" {
		text = strings.TrimSpace(strings.Join(ctx.Args, " "))
		targetRaw = ctx.SenderJID().String()
	}
	if !isAudio && strings.TrimSpace(text) == "" {
		_ = ctx.React("⚠️")
		return ctx.Reply(occUsageText())
	}
	if isAudio && len(audioData) == 0 {
		return occFail(ctx, fmt.Errorf("audio citado vacío"))
	}
	if err := ctx.React("⏳"); err != nil {
		return err
	}
	name, avatar, quotedName, quotedText := occIdentity(ctx, quoted, targetRaw)
	model := occModel{
		Name:       name,
		Avatar:     avatar,
		Text:       occCleanText(text),
		Time:       occNow().Format("15:04"),
		QuotedName: quotedName,
		QuotedText: occCleanText(quotedText),
		Audio:      isAudio,
	}

	if isAudio {
		ogg, seconds, err := occPrepareAudioFn(ctx, audioData, audioSecs, saStaticMaxAudio, 0)
		if err != nil {
			return occFail(ctx, fmt.Errorf("preparando audio: %w", err))
		}
		if seconds == 0 {
			seconds = 1
		}
		model.Duration = int(seconds)
		model.Wave = occDecodeWaveFn(ogg, occWaveBars)
		if len(model.Wave) == 0 {
			model.Wave = occFallbackWave(ogg, occWaveBars)
		}
		frames, err := occRenderFramesFn(model, occAudioFPS)
		if err != nil {
			return occFail(ctx, err)
		}
		webp, err := occEncodeAnimatedWebPFn(frames, occAudioFPS)
		if err != nil {
			return occFail(ctx, err)
		}
		webp = occApplyExifFn(webp)
		if err := occSendAudioSticker(ctx, webp, ogg, seconds, audioPTT); err != nil {
			return occFail(ctx, err)
		}
		return ctx.React("✅")
	}
	png, err := occRender(model)
	if err != nil {
		return occFail(ctx, err)
	}
	webp, err := occEncodeWebPFn(png)
	if err != nil {
		return occFail(ctx, err)
	}
	webp = occApplyExifFn(webp)
	if err := ctx.SendSticker(webp, false); err != nil {
		return occFail(ctx, err)
	}
	return ctx.React("✅")
}

func occTextOf(msg *waE2E.Message) string {
	msg = saUnwrapMessage(msg)
	if msg == nil {
		return ""
	}
	if t := msg.GetConversation(); t != "" {
		return t
	}
	if ext := msg.GetExtendedTextMessage(); ext != nil && ext.GetText() != "" {
		return ext.GetText()
	}
	if img := msg.GetImageMessage(); img != nil && img.GetCaption() != "" {
		return img.GetCaption()
	}
	if vid := msg.GetVideoMessage(); vid != nil && vid.GetCaption() != "" {
		return vid.GetCaption()
	}
	if doc := msg.GetDocumentMessage(); doc != nil && doc.GetCaption() != "" {
		return doc.GetCaption()
	}
	return ""
}

func occMediaPlaceholder(msg *waE2E.Message) string {
	msg = saUnwrapMessage(msg)
	if msg == nil {
		return ""
	}
	switch {
	case msg.GetImageMessage() != nil:
		return "Foto"
	case msg.GetVideoMessage() != nil:
		return "Vídeo"
	case msg.GetStickerMessage() != nil:
		return "Sticker"
	case msg.GetDocumentMessage() != nil:
		return "Documento"
	case msg.GetLocationMessage() != nil:
		return "Ubicación"
	case msg.GetContactMessage() != nil:
		return "Contacto"
	}
	return ""
}

func occCleanText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, "\t", " ")
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) > 1200 {
		r = append(r[:1200], '…')
	}
	return string(r)
}

func occChatName(ctx *core.Context) string {
	if ctx == nil {
		return "Contacto"
	}
	jid := ctx.ChatJID()
	if ctx.Store != nil {
		if name := strings.TrimSpace(ctx.Store.Name(jid.String())); name != "" {
			return name
		}
		if c, ok := ctx.Store.Get(jid.String()); ok {
			for _, k := range []string{"subject", "name", "verifiedName", "notify"} {
				if v, ok := c[k].(string); ok && strings.TrimSpace(v) != "" {
					return v
				}
			}
		}
	}
	if jid.Server == types.GroupServer {
		return "Grupo"
	}
	return "Contacto"
}

func occOutgoing(ctx *core.Context) bool {
	if ctx == nil || ctx.Message == nil || ctx.Client == nil ||
		ctx.Client.Store == nil || ctx.Client.Store.ID == nil {
		return false
	}
	info := ctx.ContextInfo()
	if info == nil || info.GetParticipant() == "" {
		return false
	}
	jid, err := types.ParseJID(info.GetParticipant())
	if err != nil {
		return false
	}
	return jid.User == ctx.Client.Store.ID.User
}

func occUsageText() string {
	return "🪄 *Sticker OCC (.occ)*\n" +
		"• Responde a un *texto* con `.occ` para recrear una captura de WhatsApp.\n" +
		"• Responde a un *audio* con `.occ` para crear la nota de voz con su audio.\n" +
		"• También puedes escribir `.occ tu texto`.\n" +
		"Modo oscuro, burbuja y onda incluidas."
}

func occFail(ctx *core.Context, err error) error {
	slog.Error("❌ [occ] Error:", "error", err)
	if ctx == nil {
		return nil
	}
	_ = ctx.React("❌")
	return ctx.Reply("❌ No pude crear el sticker OCC. Revisa el texto o audio e inténtalo de nuevo.")
}

func occEncodeWebP(pngData []byte) ([]byte, error) {
	dir, err := saMkdirTemp("", "occ_webp_")
	if err != nil {
		return nil, err
	}
	defer saRemoveAll(dir)
	in := filepath.Join(dir, "occ.png")
	out := filepath.Join(dir, "occ.webp")
	if err := os.WriteFile(in, pngData, 0o600); err != nil {
		return nil, err
	}
	return saEncodeStaticWebP(in, out, saStaticLimit, "scale=512:512")
}

func occSendAudioSticker(ctx *core.Context, webp, ogg []byte, seconds uint32, ptt bool) error {
	if ctx == nil {
		return nil
	}
	webpResp, err := occUploadFn(ctx.Client, webp, whatsmeow.MediaImage)
	if err != nil {
		return fmt.Errorf("subiendo WebP: %w", err)
	}
	audioResp, err := occUploadFn(ctx.Client, ogg, whatsmeow.MediaAudio)
	if err != nil {
		return fmt.Errorf("subiendo OGG: %w", err)
	}
	msg := occBuildAudioStickerFn(webpResp, audioResp, seconds, true, ptt, saWrap134Enabled())
	return ctx.SendMessage(msg)
}

func occDecodeWavePCM(data []byte, bars int) []float64 {
	if bars <= 0 || len(data) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-i", "pipe:0",
		"-f", "s16le", "-ac", "1", "-ar", "8000", "pipe:1")
	cmd.Stdin = bytes.NewReader(data)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil
	}
	raw := out.Bytes()
	samples := len(raw) / 2
	if samples == 0 {
		return nil
	}
	amps := make([]float64, bars)
	for i := 0; i < bars; i++ {
		start := i * samples / bars
		end := (i + 1) * samples / bars
		if end <= start {
			end = start + 1
		}
		sum := 0.0
		count := 0
		for j := start; j < end && j < samples; j++ {
			v := float64(int16(binary.LittleEndian.Uint16(raw[j*2:]))) / 32768.0
			sum += v * v
			count++
		}
		if count > 0 {
			amps[i] = math.Sqrt(sum / float64(count))
		}
	}
	peak := 0.0
	for _, a := range amps {
		if a > peak {
			peak = a
		}
	}
	if peak < 1e-4 {
		peak = 1
	}
	for i := range amps {
		amps[i] = math.Sqrt(amps[i] / peak)
		if amps[i] < 0.12 {
			amps[i] = 0.12
		}
		if amps[i] > 1 {
			amps[i] = 1
		}
	}
	return amps
}

func occFallbackWave(data []byte, bars int) []float64 {
	if bars <= 0 {
		return nil
	}
	var seed uint32 = 2166136261
	for _, b := range data {
		seed ^= uint32(b)
		seed *= 16777619
	}
	out := make([]float64, bars)
	state := seed
	for i := range out {
		state = state*1664525 + 1013904223
		out[i] = 0.15 + 0.85*math.Abs(math.Sin(float64(i)*0.55+float64(state%97)/97.0))
	}
	return out
}

func occEncodeAnimatedWebP(frames [][]byte, fps int) ([]byte, error) {
	if len(frames) == 0 {
		return nil, fmt.Errorf("sin frames para el sticker animado")
	}
	if fps < 1 {
		fps = 1
	}
	dir, err := saMkdirTemp("", "occ_anim_")
	if err != nil {
		return nil, err
	}
	defer saRemoveAll(dir)
	for i, frame := range frames {
		name := filepath.Join(dir, fmt.Sprintf("frame_%04d.png", i+1))
		if err := os.WriteFile(name, frame, 0o600); err != nil {
			return nil, err
		}
	}

	pattern := filepath.Join(dir, "frame_%04d.png")
	out := filepath.Join(dir, "occ.webp")
	var best []byte
	for _, q := range []int{90, 80, 70, 60, 50, 40, 30, 20} {
		args := []string{"-y", "-framerate", strconv.Itoa(fps), "-i", pattern,
			"-c:v", "libwebp", "-lossless", "0", "-q:v", strconv.Itoa(q),
			"-compression_level", "4", "-loop", "0", "-pix_fmt", "yuva420p", "-an", out}
		if err := saRunFFmpeg(args...); err != nil {
			return nil, err
		}
		data, err := os.ReadFile(out)
		if err != nil {
			return nil, err
		}
		if len(data) <= saAnimatedLimit {
			best = data
			break
		}
	}
	if best == nil {
		return nil, fmt.Errorf("no se pudo ajustar el WebP animado al límite")
	}
	return best, nil
}
