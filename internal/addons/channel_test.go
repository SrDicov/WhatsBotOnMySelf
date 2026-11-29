package addons

import (
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"

	"whatsbot-go/internal/core"
)

func TestChannelCommands(t *testing.T) {
	if got := (Channel{}).Commands(); len(got) != 1 || got[0] != "graf" {
		t.Fatalf("comandos=%#v", got)
	}
}

func TestChannelParseVes(t *testing.T) {
	casos := []struct {
		entrada string
		want    float64
	}{
		{"1.009,07", 1009.07},
		{"1,009.07", 1009.07},
		{"36,50", 36.5},
		{"36.50", 36.5},
	}
	for _, caso := range casos {
		got := channelParseVes(caso.entrada)
		if got < caso.want-0.001 || got > caso.want+0.001 {
			t.Fatalf("channelParseVes(%q)=%v, esperaba %v", caso.entrada, got, caso.want)
		}
	}
}

func TestChannelBuildMessage(t *testing.T) {
	valores := map[string]channelValor{
		"dolar": {Valor: "1.009,07", Codigo: "USD", Nombre: "Dólar"},
		"euro":  {Valor: "1.100,50", Codigo: "EUR", Nombre: "Euro"},
	}
	precio := 1200.5
	msg := channelBuildMessage(valores, &precio, "24/11/2026")
	for _, want := range []string{"Actualización del Dólar & Euro", "24/11/2026", "Dólar (USD)", "BCV: 1.009,07", "Binance (USDT): 1200.50", "Brecha:", "Euro (EUR)", "Binance (Ref. USDT)"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("mensaje sin %q:\n%s", want, msg)
		}
	}

	sinBinance := channelBuildMessage(valores, nil, "Hoy")
	if !strings.Contains(sinBinance, "Binance: No disponible") {
		t.Fatalf("sin binance inesperado:\n%s", sinBinance)
	}
}

func TestChannelLastPost(t *testing.T) {
	dir := t.TempDir()
	prev := channelStatePath
	channelStatePath = func() string { return filepath.Join(dir, "channel_state.json") }
	t.Cleanup(func() { channelStatePath = prev })

	if got := channelLastPost(); got != "" {
		t.Fatalf("estado inicial=%q", got)
	}
	channelSaveLastPost("2026-11-24-18")
	if got := channelLastPost(); got != "2026-11-24-18" {
		t.Fatalf("estado guardado=%q", got)
	}
}

func TestChannelWantsChannel(t *testing.T) {
	for _, arg := range []string{"canal", "CANAL", "channel", "publicar", "news"} {
		if !channelWantsChannel([]string{arg}) {
			t.Fatalf("%q debería publicar en el canal", arg)
		}
	}
	for _, args := range [][]string{nil, {"hola"}, {"grafica"}} {
		if channelWantsChannel(args) {
			t.Fatalf("%v no debería publicar en el canal", args)
		}
	}
}

func TestChannelPublicarCanalTargetInvalido(t *testing.T) {
	prev := channelTargetID
	t.Cleanup(func() { channelTargetID = prev })

	casos := map[string]string{"": "NEWS_CHANNEL_ID", "123@s.whatsapp.net": "inválido"}
	for target, esperado := range casos {
		channelTargetID = func() string { return target }
		var textos []string
		var reacciones []string
		ctx := &core.Context{
			SendHook: func(m *waE2E.Message) error {
				textos = append(textos, messageText(m))
				return nil
			},
			ReactHook: func(e string) error {
				reacciones = append(reacciones, e)
				return nil
			},
		}
		if err := channelPublicarCanal(ctx, &channelData{Mensaje: "x"}); err != nil {
			t.Fatalf("target=%q: %v", target, err)
		}
		if len(textos) == 0 || !strings.Contains(textos[0], esperado) {
			t.Fatalf("target=%q respuesta=%v, esperaba %q", target, textos, esperado)
		}
		if len(reacciones) == 0 || reacciones[len(reacciones)-1] != "❌" {
			t.Fatalf("target=%q reacciones=%v", target, reacciones)
		}
	}
}

func TestChannelObtenerMensajeTLS(t *testing.T) {
	bcv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`
			<div id="dolar"><strong> 928,55 </strong></div>
			<div id="euro"><strong> 1.010,20 </strong></div>
			<span>Fecha Valor: <span>28/11/2026</span></span>`))
	}))
	defer bcv.Close()
	binance := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"adv":{"price":"1082.00"}}]}`))
	}))
	defer binance.Close()

	prevBCV, prevBinance := channelBCVURL, channelBinanceURL
	channelBCVURL, channelBinanceURL = bcv.URL, binance.URL
	t.Cleanup(func() { channelBCVURL, channelBinanceURL = prevBCV, prevBinance })

	data, err := channelObtenerMensaje()
	if err != nil {
		t.Fatalf("channelObtenerMensaje: %v", err)
	}
	for _, want := range []string{"BCV: 928,55", "Binance (USDT): 1082.00", "28/11/2026"} {
		if !strings.Contains(data.Mensaje, want) {
			t.Fatalf("mensaje sin %q:\n%s", want, data.Mensaje)
		}
	}
	if math.Abs(data.BCVUSD-928.55) > 0.001 {
		t.Fatalf("BCVUSD=%v", data.BCVUSD)
	}
}

func TestChannelPublicarOrden(t *testing.T) {
	prevChart, prevImg, prevTxt := channelGenerateChart, channelSendImageFn, channelSendTextFn
	t.Cleanup(func() { channelGenerateChart, channelSendImageFn, channelSendTextFn = prevChart, prevImg, prevTxt })

	channelGenerateChart = func() ([]byte, error) { return []byte("png"), nil }
	var orden []string
	channelSendImageFn = func(_ *whatsmeow.Client, _ types.JID, _ []byte, caption string) error {
		if caption != "" {
			t.Fatalf("la gráfica no debe llevar caption: %q", caption)
		}
		orden = append(orden, "imagen")
		return nil
	}
	channelSendTextFn = func(_ *whatsmeow.Client, _ types.JID, texto string) error {
		orden = append(orden, "texto:"+texto)
		return nil
	}

	if err := channelPublicar(nil, types.JID{}, "hola"); err != nil {
		t.Fatalf("channelPublicar: %v", err)
	}
	if len(orden) != 2 || orden[0] != "imagen" || orden[1] != "texto:hola" {
		t.Fatalf("orden=%v, esperaba [imagen texto:hola]", orden)
	}
}

func TestChannelPublicarSinGrafica(t *testing.T) {
	prevChart, prevImg, prevTxt := channelGenerateChart, channelSendImageFn, channelSendTextFn
	t.Cleanup(func() { channelGenerateChart, channelSendImageFn, channelSendTextFn = prevChart, prevImg, prevTxt })

	channelGenerateChart = func() ([]byte, error) { return nil, errors.New("sin historial") }
	imagen := false
	channelSendImageFn = func(*whatsmeow.Client, types.JID, []byte, string) error {
		imagen = true
		return nil
	}
	var textos []string
	channelSendTextFn = func(_ *whatsmeow.Client, _ types.JID, texto string) error {
		textos = append(textos, texto)
		return nil
	}

	if err := channelPublicar(nil, types.JID{}, "reporte"); err != nil {
		t.Fatalf("channelPublicar: %v", err)
	}
	if imagen {
		t.Fatal("no debe enviar imagen sin gráfica")
	}
	if len(textos) != 1 || textos[0] != "reporte" {
		t.Fatalf("textos=%v", textos)
	}
}

func TestChannelPublicarErrores(t *testing.T) {
	prevChart, prevImg, prevTxt := channelGenerateChart, channelSendImageFn, channelSendTextFn
	t.Cleanup(func() { channelGenerateChart, channelSendImageFn, channelSendTextFn = prevChart, prevImg, prevTxt })

	channelGenerateChart = func() ([]byte, error) { return []byte("png"), nil }

	// Si falla la imagen, el texto debe enviarse igual.
	channelSendImageFn = func(*whatsmeow.Client, types.JID, []byte, string) error {
		return errors.New("imagen rota")
	}
	var textos []string
	channelSendTextFn = func(_ *whatsmeow.Client, _ types.JID, texto string) error {
		textos = append(textos, texto)
		return nil
	}
	if err := channelPublicar(nil, types.JID{}, "reporte"); err != nil {
		t.Fatalf("la falla de imagen no debe abortar el texto: %v", err)
	}
	if len(textos) != 1 {
		t.Fatalf("textos=%v", textos)
	}

	// Si falla el texto, la publicación falla.
	channelSendImageFn = func(*whatsmeow.Client, types.JID, []byte, string) error { return nil }
	channelSendTextFn = func(*whatsmeow.Client, types.JID, string) error { return errors.New("texto roto") }
	if err := channelPublicar(nil, types.JID{}, "reporte"); err == nil {
		t.Fatal("esperaba error al fallar el texto")
	}
}
