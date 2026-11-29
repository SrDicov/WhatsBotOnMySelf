package addons

import (
	"bytes"
	"errors"
	"fmt"
	"image/png"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

func TestChannelReporteFormato(t *testing.T) {
	now := time.Date(2026, 11, 30, 22, 0, 0, 0, time.UTC)
	precio := 1089.0
	data := &channelData{BCVUSD: 928.5454, BCVEUR: 1016.3022, BinanceUSDT: &precio, Now: now}
	serie := channelSerie{
		datos: map[string]chartPunto{
			"2026-11-29": {Date: "2026-11-29", BCVUSD: 924.7, BCVEUR: 1012.5, BinanceUSDT: 1091.7},
		},
		fechas: []string{"2026-11-29"},
	}
	msg := channelReporte(data, serie)
	for _, want := range []string{"REPORTE CAMBIARIO", "Bs. 928,55", "Bs. 1.016,30", "Bs. 1.089,00", "EUR"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("mensaje sin %q:\n%s", want, msg)
		}
	}
	for _, noQuiero := range []string{"Evolución", "Periodo", "vs Ayer", "vs 7d", "vs 30d", "```"} {
		if strings.Contains(msg, noQuiero) {
			t.Fatalf("mensaje no debería contener %q:\n%s", noQuiero, msg)
		}
	}
	if strings.Contains(msg, "928,54540000") {
		t.Fatalf("decimales crudos:\n%s", msg)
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
	for _, want := range []string{"Bs. 928,55", "Bs. 1.082,00", "REPORTE CAMBIARIO"} {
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
	var enviado []string
	channelSendImageFn = func(_ *whatsmeow.Client, _ types.JID, _ []byte, caption string) error {
		enviado = append(enviado, "imagen:"+caption)
		return nil
	}
	channelSendTextFn = func(_ *whatsmeow.Client, _ types.JID, texto string) error {
		enviado = append(enviado, "texto:"+texto)
		return nil
	}

	if err := channelPublicar(nil, types.JID{}, "hola", true); err != nil {
		t.Fatalf("channelPublicar: %v", err)
	}
	if len(enviado) != 1 || enviado[0] != "imagen:hola" {
		t.Fatalf("envíos=%v, esperaba [imagen:hola]", enviado)
	}
	if err := channelPublicar(nil, types.JID{}, "solo", false); err != nil {
		t.Fatalf("channelPublicar texto: %v", err)
	}
	if len(enviado) != 2 || enviado[1] != "texto:solo" {
		t.Fatalf("envíos=%v", enviado)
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

	if err := channelPublicar(nil, types.JID{}, "reporte", true); err != nil {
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
	if err := channelPublicar(nil, types.JID{}, "reporte", true); err != nil {
		t.Fatalf("la falla de imagen no debe abortar el texto: %v", err)
	}
	if len(textos) != 1 {
		t.Fatalf("textos=%v", textos)
	}

	// Si falla el texto, la publicación falla.
	channelSendImageFn = func(*whatsmeow.Client, types.JID, []byte, string) error { return nil }
	channelSendTextFn = func(*whatsmeow.Client, types.JID, string) error { return errors.New("texto roto") }
	if err := channelPublicar(nil, types.JID{}, "reporte", false); err == nil {
		t.Fatal("esperaba error al fallar el texto")
	}
}

func TestChannelBinanceMediana(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"adv":{"price":"100"}},{"adv":{"price":"300"}},{"adv":{"price":"200"}},{"adv":{"price":"9999"}},{"adv":{"price":"400"}}]}`))
	}))
	defer srv.Close()
	prev := channelBinanceURL
	channelBinanceURL = srv.URL
	t.Cleanup(func() { channelBinanceURL = prev })

	got, err := channelFetchBinance()
	if err != nil {
		t.Fatalf("channelFetchBinance: %v", err)
	}
	if math.Abs(got-300) > 0.001 {
		t.Fatalf("mediana=%v, esperaba 300", got)
	}
}

func TestChannelScheduleVET(t *testing.T) {
	casos := []struct {
		utc  string
		want int
	}{
		{"2026-11-30T10:00:00Z", 6},
		{"2026-11-30T02:00:00Z", 18},
		{"2026-11-30T05:00:00Z", -1},
	}
	for _, c := range casos {
		ts, _ := time.Parse(time.RFC3339, c.utc)
		if got := channelTargetHour(ts); got != c.want {
			t.Fatalf("%s VET -> %d, esperaba %d", c.utc, got, c.want)
		}
	}
}

func TestChannelChartPNG(t *testing.T) {
	dir := t.TempDir()
	hist := filepath.Join(dir, "rates_history.json")
	var b strings.Builder
	b.WriteString(`{"daily":[`)
	for i := 1; i <= 30; i++ {
		if i > 1 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"date":"2026-10-%02d","bcv_usd":%d,"binance_usdt":%d}`, i, 900+i, 1000+i)
	}
	b.WriteString(`]}`)
	if err := os.WriteFile(hist, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	prevHist, prevOut := chartHistPath, chartOutput
	chartHistPath = func() string { return hist }
	chartOutput = func() string { return filepath.Join(dir, "chart.png") }
	t.Cleanup(func() { chartHistPath, chartOutput = prevHist, prevOut })

	data, err := channelChartPNG()
	if err != nil {
		t.Fatalf("channelChartPNG: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("png: %v", err)
	}
	if img.Bounds().Dx() != 1200 || img.Bounds().Dy() != 720 {
		t.Fatalf("tamaño=%dx%d", img.Bounds().Dx(), img.Bounds().Dy())
	}
}

func TestChannelChartPocosDatos(t *testing.T) {
	dir := t.TempDir()
	hist := filepath.Join(dir, "rates_history.json")
	if err := os.WriteFile(hist, []byte(`{"daily":[{"date":"2026-10-01","bcv_usd":900,"binance_usdt":1000}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	prevHist, prevOut := chartHistPath, chartOutput
	chartHistPath = func() string { return hist }
	chartOutput = func() string { return filepath.Join(dir, "chart.png") }
	t.Cleanup(func() { chartHistPath, chartOutput = prevHist, prevOut })

	if _, err := channelChartPNG(); err == nil {
		t.Fatal("esperaba error con menos de 2 días")
	}
}
