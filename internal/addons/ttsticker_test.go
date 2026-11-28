package addons

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/k4wai1/tiktok-sticker-to-any/pkg/extractor"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"whatsbot-go/internal/core"
)

type ttstCapture struct {
	texts     []string
	reactions []string
}

func (c *ttstCapture) ctx(args ...string) *core.Context {
	return &core.Context{
		Command: "ttst",
		Args:    args,
		Message: &events.Message{
			Info: types.MessageInfo{MessageSource: types.MessageSource{
				Chat:   types.NewJID("1205", types.GroupServer),
				Sender: types.NewJID("58412345678", types.DefaultUserServer),
			}},
			Message: &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
				Text: proto.String(".ttst"),
			}},
		},
		SendHook: func(m *waE2E.Message) error {
			c.texts = append(c.texts, messageText(m))
			return nil
		},
		ReactHook: func(e string) error {
			c.reactions = append(c.reactions, e)
			return nil
		},
	}
}

func TestTTStickerRegistro(t *testing.T) {
	var _ core.HeavyAddon = TTSticker{}
	if !(TTSticker{}).IsHeavy() {
		t.Fatal("TTSticker debe ser pesado")
	}
	want := []string{"ttst", "ttsticker", "tiktokst", "tkst"}
	got := TTSticker{}.Commands()
	if len(got) != len(want) {
		t.Fatalf("comandos=%v", got)
	}
	for i, cmd := range want {
		if got[i] != cmd {
			t.Fatalf("comando[%d]=%q, esperaba %q", i, got[i], cmd)
		}
		addon, ok := core.DefaultRouter().Lookup(cmd)
		if !ok {
			t.Fatalf("comando %q no registrado", cmd)
		}
		if _, ok := addon.(TTSticker); !ok {
			t.Fatalf("comando %q lo ocupa otro addon", cmd)
		}
	}
}

func TestTTStickerParseArgs(t *testing.T) {
	cases := []struct {
		args []string
		bg   string
		loop bool
	}{
		{nil, "auto", true},
		{[]string{"fondo"}, "keep", true},
		{[]string{"keep"}, "keep", true},
		{[]string{"sinfondo"}, "remove", true},
		{[]string{"nobg"}, "remove", true},
		{[]string{"ambos"}, "both", true},
		{[]string{"both"}, "both", true},
		{[]string{"noloop"}, "auto", false},
		{[]string{"AUTO", "NoLoop"}, "auto", false},
		{[]string{"sinfondo", "fondo"}, "keep", true},
	}
	for _, tc := range cases {
		got := ttstParseArgs(tc.args)
		if got.BG != tc.bg || got.NoLoop != !tc.loop {
			t.Fatalf("args=%v -> %+v, esperaba bg=%q noloop=%v", tc.args, got, tc.bg, !tc.loop)
		}
	}
}

func TestTTStickerSinMedia(t *testing.T) {
	c := &ttstCapture{}
	if err := (TTSticker{}).Handle(c.ctx()); err != nil {
		t.Fatalf("Handle error: %v", err)
	}
	if len(c.texts) == 0 || !strings.Contains(strings.ToLower(c.texts[0]), "sticker") {
		t.Fatalf("respuesta=%v", c.texts)
	}
	if len(c.reactions) == 0 || c.reactions[len(c.reactions)-1] != "⚠️" {
		t.Fatalf("reacciones=%v", c.reactions)
	}
}

func TestTTStickerSinModal(t *testing.T) {
	prevExtract, prevProcess := ttstExtractFn, ttstProcessFn
	ttstExtractFn = func(*core.Context) (ttstMedia, error) {
		return ttstMedia{Data: []byte("imagen"), Mime: "image/jpeg"}, nil
	}
	ttstProcessFn = func(extractor.Options) (extractor.Result, error) {
		return extractor.Result{}, errors.New("no se encontró el modal de previsualización (panel inferior ausente)")
	}
	t.Cleanup(func() { ttstExtractFn, ttstProcessFn = prevExtract, prevProcess })

	c := &ttstCapture{}
	if err := (TTSticker{}).Handle(c.ctx()); err != nil {
		t.Fatalf("Handle error: %v", err)
	}
	if len(c.texts) == 0 || !strings.Contains(c.texts[0], "No encontré el sticker abierto") {
		t.Fatalf("respuesta=%v", c.texts)
	}
	if len(c.reactions) == 0 || c.reactions[len(c.reactions)-1] != "❌" {
		t.Fatalf("reacciones=%v", c.reactions)
	}
}

func TestTTStickerVideoAmbos(t *testing.T) {
	prevExtract, prevProcess := ttstExtractFn, ttstProcessFn
	prevAnimated, prevSend := ttstAnimatedFn, ttstSendFn

	var gotOpts extractor.Options
	dir := t.TempDir()
	out1 := filepath.Join(dir, "a.gif")
	out2 := filepath.Join(dir, "b.gif")
	if err := os.WriteFile(out1, []byte("gif1"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out2, []byte("gif2"), 0o600); err != nil {
		t.Fatal(err)
	}

	ttstExtractFn = func(*core.Context) (ttstMedia, error) {
		return ttstMedia{Data: []byte("video"), Mime: "video/mp4", Video: true}, nil
	}
	ttstProcessFn = func(o extractor.Options) (extractor.Result, error) {
		gotOpts = o
		return extractor.Result{Image: false, Outputs: []string{out1, out2}}, nil
	}
	var ext string
	var isGif bool
	ttstAnimatedFn = func(_ []byte, _ string, _, _ bool, _, _, _, e string, _ int, gif, _ bool) ([]byte, error) {
		ext, isGif = e, gif
		return []byte("webp"), nil
	}
	var enviados []bool
	ttstSendFn = func(_ *core.Context, _ []byte, animated bool) error {
		enviados = append(enviados, animated)
		return nil
	}
	t.Cleanup(func() {
		ttstExtractFn, ttstProcessFn = prevExtract, prevProcess
		ttstAnimatedFn, ttstSendFn = prevAnimated, prevSend
	})

	c := &ttstCapture{}
	if err := (TTSticker{}).Handle(c.ctx("ambos", "noloop")); err != nil {
		t.Fatalf("Handle error: %v", err)
	}
	if gotOpts.Format != "gif" {
		t.Fatalf("format=%q, esperaba gif", gotOpts.Format)
	}
	if gotOpts.BG != "both" || !gotOpts.NoLoop {
		t.Fatalf("opciones=%+v", gotOpts)
	}
	if ext != "gif" || !isGif {
		t.Fatalf("convertidor ext=%q isGif=%v", ext, isGif)
	}
	if len(enviados) != 2 || !enviados[0] || !enviados[1] {
		t.Fatalf("enviados=%v", enviados)
	}
	if len(c.reactions) == 0 || c.reactions[len(c.reactions)-1] != "✅" {
		t.Fatalf("reacciones=%v", c.reactions)
	}
}

func TestTTStickerImagenEstatica(t *testing.T) {
	prevExtract, prevProcess := ttstExtractFn, ttstProcessFn
	prevStatic, prevSend := ttstStaticFn, ttstSendFn

	var gotOpts extractor.Options
	out := filepath.Join(t.TempDir(), "a.png")
	if err := os.WriteFile(out, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	ttstExtractFn = func(*core.Context) (ttstMedia, error) {
		return ttstMedia{Data: []byte("img"), Mime: "image/jpeg"}, nil
	}
	ttstProcessFn = func(o extractor.Options) (extractor.Result, error) {
		gotOpts = o
		return extractor.Result{Image: true, Outputs: []string{out}}, nil
	}
	var ext string
	ttstStaticFn = func(_ []byte, _ bool, _, _, _ string, _ int, e string, _ bool) ([]byte, error) {
		ext = e
		return []byte("webp"), nil
	}
	var animated []bool
	ttstSendFn = func(_ *core.Context, _ []byte, a bool) error {
		animated = append(animated, a)
		return nil
	}
	t.Cleanup(func() {
		ttstExtractFn, ttstProcessFn = prevExtract, prevProcess
		ttstStaticFn, ttstSendFn = prevStatic, prevSend
	})

	c := &ttstCapture{}
	if err := (TTSticker{}).Handle(c.ctx("fondo")); err != nil {
		t.Fatalf("Handle error: %v", err)
	}
	if gotOpts.Format != "png" || gotOpts.BG != "keep" {
		t.Fatalf("opciones=%+v", gotOpts)
	}
	if ext != "png" {
		t.Fatalf("convertidor ext=%q", ext)
	}
	if len(animated) != 1 || animated[0] {
		t.Fatalf("enviados=%v", animated)
	}
}

func TestTTStickerMediaOf(t *testing.T) {
	if m, ok := ttstMediaOf(&waE2E.Message{ImageMessage: &waE2E.ImageMessage{}}); !ok || m.Video || m.Mime != "image/jpeg" {
		t.Fatalf("imagen=%+v ok=%v", m, ok)
	}
	if m, ok := ttstMediaOf(&waE2E.Message{VideoMessage: &waE2E.VideoMessage{}}); !ok || !m.Video || m.Mime != "video/mp4" {
		t.Fatalf("video=%+v ok=%v", m, ok)
	}
	if _, ok := ttstMediaOf(&waE2E.Message{Conversation: proto.String("hola")}); ok {
		t.Fatal("texto no debe ser media")
	}
}
