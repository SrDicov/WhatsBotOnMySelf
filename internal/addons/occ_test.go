package addons

import (
	"bytes"
	"image"
	"image/png"
	"strings"
	"testing"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	wastore "go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"whatsbot-go/internal/core"
)

type occCapture struct {
	msgs      []*waE2E.Message
	texts     []string
	reactions []string
}

func (c *occCapture) ctx(quoted *waE2E.Message, args ...string) *core.Context {
	info := &waE2E.ContextInfo{}
	if quoted != nil {
		info.QuotedMessage = quoted
	}
	return &core.Context{
		Command: "occ",
		Args:    args,
		Message: &events.Message{
			Info: types.MessageInfo{MessageSource: types.MessageSource{
				Chat:   types.NewJID("1205", types.GroupServer),
				Sender: types.NewJID("58412345678", types.DefaultUserServer),
			}},
			Message: &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
				Text:        proto.String(".occ"),
				ContextInfo: info,
			}},
		},
		SendHook: func(m *waE2E.Message) error {
			c.msgs = append(c.msgs, m)
			c.texts = append(c.texts, messageText(m))
			return nil
		},
		ReactHook: func(e string) error {
			c.reactions = append(c.reactions, e)
			return nil
		},
	}
}

func occStubEncode(t *testing.T) {
	t.Helper()
	prevE, prevA, prevX := occEncodeWebPFn, occEncodeAnimatedWebPFn, occApplyExifFn
	occEncodeWebPFn = func([]byte) ([]byte, error) { return []byte("RIFF0000WEBP"), nil }
	occEncodeAnimatedWebPFn = func([][]byte, int) ([]byte, error) { return []byte("RIFF0000WEBP"), nil }
	occApplyExifFn = func(b []byte) []byte { return b }
	t.Cleanup(func() { occEncodeWebPFn, occEncodeAnimatedWebPFn, occApplyExifFn = prevE, prevA, prevX })
}

func TestOccCommands(t *testing.T) {
	got := Occ{}.Commands()
	if len(got) != 2 || got[0] != "occ" || got[1] != "ocurrencia" {
		t.Fatalf("comandos inesperados: %#v", got)
	}
}

func TestOccUsage(t *testing.T) {
	c := &occCapture{}
	if err := (Occ{}).Handle(c.ctx(nil)); err != nil {
		t.Fatalf("Handle error: %v", err)
	}
	if len(c.reactions) != 1 || c.reactions[0] != "⚠️" {
		t.Fatalf("reacciones=%#v", c.reactions)
	}
	if len(c.texts) != 1 || !strings.Contains(c.texts[0], "Sticker OCC") {
		t.Fatalf("textos=%#v", c.texts)
	}
}

func TestOccHandleText(t *testing.T) {
	occStubEncode(t)
	c := &occCapture{}
	quoted := &waE2E.Message{Conversation: proto.String("Hola, ¿cómo estás?")}
	if err := (Occ{}).Handle(c.ctx(quoted)); err != nil {
		t.Fatalf("Handle error: %v", err)
	}
	if len(c.msgs) != 1 || c.msgs[0].GetStickerMessage() == nil {
		t.Fatalf("esperaba sticker: %#v", c.msgs)
	}
	if c.msgs[0].GetStickerMessage().GetIsAnimated() {
		t.Fatal("el sticker debía ser estático")
	}
	if len(c.reactions) != 2 || c.reactions[0] != "⏳" || c.reactions[1] != "✅" {
		t.Fatalf("reacciones=%#v", c.reactions)
	}
}

func TestOccHandleArgsText(t *testing.T) {
	occStubEncode(t)
	c := &occCapture{}
	if err := (Occ{}).Handle(c.ctx(nil, "Hola", "mundo")); err != nil {
		t.Fatalf("Handle error: %v", err)
	}
	if len(c.msgs) != 1 || c.msgs[0].GetStickerMessage() == nil {
		t.Fatalf("esperaba sticker: %#v", c.msgs)
	}
}

func TestOccHandleAudio(t *testing.T) {
	occStubEncode(t)
	prevD, prevP, prevW, prevF := occDownloadFn, occPrepareAudioFn, occDecodeWaveFn, occRenderFramesFn
	occDownloadFn = func(*core.Context, whatsmeow.DownloadableMessage) ([]byte, error) {
		return []byte("audio"), nil
	}
	occPrepareAudioFn = func(*core.Context, []byte, float64, float64, float64) ([]byte, uint32, error) {
		return []byte("ogg"), 7, nil
	}
	occDecodeWaveFn = func([]byte, int) []float64 { return []float64{0.2, 0.6, 1} }
	occRenderFramesFn = func(occModel, int) ([][]byte, error) { return [][]byte{[]byte("png")}, nil }
	t.Cleanup(func() {
		occDownloadFn, occPrepareAudioFn, occDecodeWaveFn, occRenderFramesFn = prevD, prevP, prevW, prevF
	})

	c := &occCapture{}
	quoted := &waE2E.Message{AudioMessage: &waE2E.AudioMessage{Seconds: proto.Uint32(7)}}
	if err := (Occ{}).Handle(c.ctx(quoted)); err != nil {
		t.Fatalf("Handle error: %v", err)
	}

	if len(c.msgs) != 1 {
		t.Fatalf("esperaba 1 mensaje, obtuve %d", len(c.msgs))
	}
	msg := c.msgs[0]
	if msg.GetAudioStickerMessage() == nil && msg.GetStickerMessage().GetAudio() == nil {
		t.Fatalf("esperaba sticker con audio: %#v", msg)
	}
	if len(c.reactions) != 2 || c.reactions[1] != "✅" {
		t.Fatalf("reacciones=%#v", c.reactions)
	}
}

func TestOccRenderTextPNG(t *testing.T) {
	data, err := occRender(occModel{Name: "Contacto", Text: "Hola mundo", Time: "13:20"})
	if err != nil {
		t.Fatalf("occRender error: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("png.Decode error: %v", err)
	}
	if img.Bounds().Dx() != occSize || img.Bounds().Dy() != occSize {
		t.Fatalf("tamaño=%v", img.Bounds())
	}
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Fatalf("la esquina debe ser transparente, alpha=%d", a)
	}
	if _, _, _, a := img.At(occSize-1, occSize-1).RGBA(); a != 0 {
		t.Fatalf("la esquina debe ser transparente, alpha=%d", a)
	}
	if _, _, _, a := img.At(occSize/2, 4).RGBA(); a != 0 {
		t.Fatalf("no debe haber header arriba, alpha=%d", a)
	}
	if _, _, _, a := img.At(occSize/2, occSize-5).RGBA(); a != 0 {
		t.Fatalf("no debe haber barra de entrada abajo, alpha=%d", a)
	}
}

func TestOccRenderAudioPNG(t *testing.T) {
	wave := make([]float64, occWaveBars)
	for i := range wave {
		wave[i] = 0.5
	}
	data, err := occRender(occModel{Name: "Contacto", Audio: true, Time: "13:20", Duration: 12, Wave: wave})
	if err != nil {
		t.Fatalf("occRender audio error: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("png.Decode error: %v", err)
	}
	if img.Bounds().Dx() != occSize {
		t.Fatalf("ancho=%d", img.Bounds().Dx())
	}
}

func occDotX(t *testing.T, data []byte) float64 {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("png.Decode error: %v", err)
	}
	sum, n := 0.0, 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bb, _ := img.At(x, y).RGBA()
			R, G, B := uint8(r>>8), uint8(g>>8), uint8(bb>>8)
			if B > 200 && G > 150 && R < 120 && B > R+80 {
				sum += float64(x)
				n++
			}
		}
	}
	if n == 0 {
		t.Fatal("no se encontró el punto azul")
	}
	return sum / float64(n)
}

func TestOccFramesDotAdvances(t *testing.T) {
	wave := make([]float64, occWaveBars)
	for i := range wave {
		wave[i] = 0.5
	}
	frames, err := occRenderFrames(occModel{
		Name: "Félix", Audio: true, Time: "13:20", Duration: 2, Wave: wave,
	}, 4)
	if err != nil {
		t.Fatalf("occRenderFrames error: %v", err)
	}
	if len(frames) < 2 {
		t.Fatalf("frames=%d", len(frames))
	}
	first := occDotX(t, frames[0])
	last := occDotX(t, frames[len(frames)-1])
	if last <= first {
		t.Fatalf("el punto no avanzó: first=%v last=%v", first, last)
	}
}

func TestOccWrapText(t *testing.T) {
	r, err := newOccRenderer()
	if err != nil {
		t.Fatalf("renderer error: %v", err)
	}
	face := r.face(false, 15)
	lines := occWrapText(face, 15, "Hola mundo esto es una prueba de ajuste de texto", 100)
	if len(lines) < 2 {
		t.Fatalf("esperaba varias líneas: %#v", lines)
	}
	for _, l := range lines {
		if l.Width > 100 {
			t.Fatalf("línea demasiado ancha: %#v", l)
		}
	}
}

func TestOccFormatDuration(t *testing.T) {
	casos := map[int]string{0: "0:00", 7: "0:07", 65: "1:05", -3: "0:00"}
	for in, want := range casos {
		if got := occFormatDuration(in); got != want {
			t.Fatalf("occFormatDuration(%d)=%q, esperaba %q", in, got, want)
		}
	}
}

func TestOccCleanNameFallback(t *testing.T) {
	if got := occCleanName("", ""); got != "~" {
		t.Fatalf("nombre vacío=%q, esperaba ~", got)
	}
	if got := occCleanName("Usuario Oculto", "123"); got != "~" {
		t.Fatalf("nombre oculto=%q, esperaba ~", got)
	}
	if got := occCleanName("58412345678", "58412345678"); got != "~" {
		t.Fatalf("teléfono sin nombre=%q, esperaba ~", got)
	}
	if got := occCleanName("Félix", "58412345678"); got != "Félix" {
		t.Fatalf("nombre válido=%q", got)
	}
	if got := occInitial(""); got != "~" {
		t.Fatalf("inicial vacía=%q, esperaba ~", got)
	}
}

func TestOccAvatarFallback(t *testing.T) {
	r, err := newOccRenderer()
	if err != nil {
		t.Fatalf("renderer error: %v", err)
	}
	dst := image.NewNRGBA(image.Rect(0, 0, occCanvas, occCanvas))
	occDrawAvatar(r, dst, occModel{}, 64, 64, 64)
	if _, _, _, a := dst.At(64, 64).RGBA(); a == 0 {
		t.Fatal("el avatar de respaldo debe ser opaco")
	}
	if got := occInitial("Félix"); got != "F" {
		t.Fatalf("inicial=%q, esperaba F", got)
	}
}

func TestOccOutgoing(t *testing.T) {
	client := &whatsmeow.Client{Store: &wastore.Device{ID: &types.JID{
		User: "58412345678", Server: types.DefaultUserServer,
	}}}
	ctx := &core.Context{
		Client: client,
		Message: &events.Message{Message: &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text: proto.String(".occ"),
			ContextInfo: &waE2E.ContextInfo{
				Participant: proto.String("58412345678@s.whatsapp.net"),
			},
		}}},
	}
	if !occOutgoing(ctx) {
		t.Fatal("esperaba mensaje saliente")
	}
	ctx.Message.Message.ExtendedTextMessage.ContextInfo.Participant = proto.String("58499999999@s.whatsapp.net")
	if occOutgoing(ctx) {
		t.Fatal("esperaba mensaje entrante")
	}
}

func TestOccMediaPlaceholder(t *testing.T) {
	casos := []struct {
		msg  *waE2E.Message
		want string
	}{
		{&waE2E.Message{ImageMessage: &waE2E.ImageMessage{}}, "Foto"},
		{&waE2E.Message{VideoMessage: &waE2E.VideoMessage{}}, "Vídeo"},
		{&waE2E.Message{StickerMessage: &waE2E.StickerMessage{}}, "Sticker"},
	}
	for _, caso := range casos {
		if got := occMediaPlaceholder(caso.msg); got != caso.want {
			t.Fatalf("occMediaPlaceholder=%q, esperaba %q", got, caso.want)
		}
	}
}
