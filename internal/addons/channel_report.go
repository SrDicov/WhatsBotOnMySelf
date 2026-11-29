package addons

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"whatsbot-go/internal/core"
)

func channelFmtVES(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "—"
	}
	s := fmt.Sprintf("%.2f", math.Abs(v))
	parts := strings.SplitN(s, ".", 2)
	ent := parts[0]
	var b strings.Builder
	for i, r := range ent {
		if i > 0 && (len(ent)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	out := b.String() + "," + parts[1]
	if v < 0 {
		out = "-" + out
	}
	return out
}

func channelFmtPct(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "—"
	}
	sign := ""
	if v > 0 {
		sign = "+"
	}
	return sign + channelFmtVES(v) + "%"
}

func channelFmtBs(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "—"
	}
	sign := ""
	if v > 0 {
		sign = "+"
	}
	return sign + channelFmtVES(v) + " Bs"
}

func channelSigno(v float64) string {
	switch {
	case v > 0:
		return "📈"
	case v < 0:
		return "📉"
	default:
		return "➖"
	}
}

var (
	channelDias  = [...]string{"Domingo", "Lunes", "Martes", "Miércoles", "Jueves", "Viernes", "Sábado"}
	channelMeses = [...]string{"Ene", "Feb", "Mar", "Abr", "May", "Jun", "Jul", "Ago", "Sep", "Oct", "Nov", "Dic"}
)

func channelFechaHora(t time.Time) string {
	t = t.In(channelVET)
	hora := t.Hour() % 12
	if hora == 0 {
		hora = 12
	}
	ampm := "AM"
	if t.Hour() >= 12 {
		ampm = "PM"
	}
	return fmt.Sprintf("%s, %d %s %d • 🕒 %d:%02d %s (VET)",
		channelDias[int(t.Weekday())], t.Day(), channelMeses[int(t.Month())-1], t.Year(), hora, t.Minute(), ampm)
}

type channelSerie struct {
	fechas []string
	datos  map[string]chartPunto
}

func channelSerieActual() channelSerie {
	var h chartHistorial
	_ = core.ReadJSON(channelHistoryPath(), &h)
	s := channelSerie{datos: map[string]chartPunto{}}
	for _, p := range append(append([]chartPunto{}, h.Daily...), h.Intraday...) {
		if chartNumero(p.BCVUSD) > 0 && chartNumero(p.BinanceUSDT) > 0 {
			s.datos[p.Date] = p
		}
	}
	for d := range s.datos {
		s.fechas = append(s.fechas, d)
	}
	sort.Strings(s.fechas)
	return s
}

func (s channelSerie) hasta(fecha string) (chartPunto, bool) {
	i := sort.SearchStrings(s.fechas, fecha+"z") - 1
	if i >= 0 && i < len(s.fechas) {
		return s.datos[s.fechas[i]], true
	}
	return chartPunto{}, false
}

func channelVarPct(actual, prev float64) float64 {
	if prev == 0 || math.IsNaN(prev) {
		return math.NaN()
	}
	return (actual - prev) / prev * 100
}

type channelVar struct {
	bcv, eur, bin, brecha float64
}

func channelVariacion(serie channelSerie, fecha string, bcv, eur, bin, brecha float64) channelVar {
	p, ok := serie.hasta(fecha)
	if !ok {
		n := math.NaN()
		return channelVar{n, n, n, n}
	}
	out := channelVar{
		bcv: channelVarPct(bcv, chartNumero(p.BCVUSD)),
		eur: channelVarPct(eur, chartNumero(p.BCVEUR)),
		bin: channelVarPct(bin, chartNumero(p.BinanceUSDT)),
	}
	pb, pbin := chartNumero(p.BCVUSD), chartNumero(p.BinanceUSDT)
	if pb > 0 && pbin > 0 && !math.IsNaN(brecha) {
		out.brecha = brecha - (pbin-pb)/pb*100
	} else {
		out.brecha = math.NaN()
	}
	return out
}

func channelReporte(data *channelData, serie channelSerie) string {
	now := data.Now
	if now.IsZero() {
		now = channelNow()
	}
	hoy := now.In(channelVET).Format("2006-01-02")
	bcv, eur := data.BCVUSD, data.BCVEUR
	bin := 0.0
	if data.BinanceUSDT != nil {
		bin = *data.BinanceUSDT
	}
	brecha := math.NaN()
	if bcv > 0 && bin > 0 {
		brecha = (bin - bcv) / bcv * 100
	}
	dia, _ := time.Parse("2006-01-02", hoy)
	vAyer := channelVariacion(serie, dia.AddDate(0, 0, -1).Format("2006-01-02"), bcv, eur, bin, brecha)
	v7 := channelVariacion(serie, dia.AddDate(0, 0, -7).Format("2006-01-02"), bcv, eur, bin, brecha)
	v30 := channelVariacion(serie, dia.AddDate(0, 0, -30).Format("2006-01-02"), bcv, eur, bin, brecha)
	var b strings.Builder
	b.WriteString("💵 *REPORTE CAMBIARIO — VENEZUELA*\n")
	b.WriteString("📅 " + channelFechaHora(now) + "\n\n")
	b.WriteString("🏛 *BCV Oficial*\n")
	b.WriteString("• USD: *Bs. " + channelFmtVES(bcv) + "*  " + channelSigno(vAyer.bcv) + " " + channelFmtPct(vAyer.bcv) + " (" + channelFmtBs(bcv*vAyer.bcv/100) + ")\n")
	b.WriteString("• EUR: *Bs. " + channelFmtVES(eur) + "*  " + channelSigno(vAyer.eur) + " " + channelFmtPct(vAyer.eur) + " (" + channelFmtBs(eur*vAyer.eur/100) + ")\n\n")
	b.WriteString("🔸 *Binance P2P (Mediana)*\n")
	if data.BinanceUSDT == nil || bin <= 0 {
		b.WriteString("• USDT: No disponible\n\n")
	} else {
		b.WriteString("• USDT: *Bs. " + channelFmtVES(bin) + "*  " + channelSigno(vAyer.bin) + " " + channelFmtPct(vAyer.bin) + " (" + channelFmtBs(bin*vAyer.bin/100) + ")\n\n")
	}
	b.WriteString("⚖️ *Indicadores*\n")
	if !math.IsNaN(brecha) {
		b.WriteString("• Brecha USD/USDT: *" + channelFmtVES(brecha) + "%* (" + channelFmtBs(bin-bcv) + ")\n")
		b.WriteString("• Promedio (BCV/P2P): *Bs. " + channelFmtVES((bcv+bin)/2) + "*\n\n")
	} else {
		b.WriteString("• Brecha USD/USDT: —\n• Promedio (BCV/P2P): —\n\n")
	}
	b.WriteString("📊 *Evolución del Dólar (Comparativa)*\n```\n")
	b.WriteString(fmt.Sprintf("%-7s | %8s | %8s | %8s\n", "Periodo", "BCV", "P2P", "Brecha"))
	b.WriteString(fmt.Sprintf("%-7s | %8s | %8s | %8s\n", "Hoy", channelFmtVES(bcv), channelFmtVES(bin), channelFmtVES(brecha)+"%"))
	b.WriteString(fmt.Sprintf("%-7s | %8s | %8s | %8s\n", "vs Ayer", channelFmtPct(vAyer.bcv), channelFmtPct(vAyer.bin), channelFmtPct(vAyer.brecha)))
	b.WriteString(fmt.Sprintf("%-7s | %8s | %8s | %8s\n", "vs 7d", channelFmtPct(v7.bcv), channelFmtPct(v7.bin), channelFmtPct(v7.brecha)))
	b.WriteString(fmt.Sprintf("%-7s | %8s | %8s | %8s\n", "vs 30d", channelFmtPct(v30.bcv), channelFmtPct(v30.bin), channelFmtPct(v30.brecha)))
	b.WriteString("```")
	return strings.TrimSpace(b.String())
}

type channelHistorialArchivo struct {
	LastUpdate string `json:"lastUpdate"`
	Daily      []any  `json:"daily"`
	Intraday   []any  `json:"intraday"`
}

func channelFechaDe(it any) string {
	m, ok := it.(map[string]any)
	if !ok {
		return ""
	}
	d, _ := m["date"].(string)
	return d
}

func channelHistActualizar(h *channelHistorialArchivo, bcv, eur, bin float64, now time.Time) {
	hoy := now.Format("2006-01-02")
	entry := map[string]any{
		"timestamp":    now.UTC().Format(time.RFC3339),
		"date":         hoy,
		"bcv_usd":      bcv,
		"bcv_eur":      eur,
		"binance_usdt": bin,
	}
	h.Intraday = append(h.Intraday, entry)
	corte7 := now.AddDate(0, 0, -7).Format("2006-01-02")
	intra := h.Intraday[:0]
	for _, it := range h.Intraday {
		if d := channelFechaDe(it); d >= corte7 {
			intra = append(intra, it)
		}
	}
	h.Intraday = intra
	reemplazado := false
	for i, it := range h.Daily {
		if channelFechaDe(it) == hoy {
			if m, ok := it.(map[string]any); ok {
				for k, v := range entry {
					m[k] = v
				}
				h.Daily[i] = m
			}
			reemplazado = true
			break
		}
	}
	if !reemplazado {
		h.Daily = append(h.Daily, entry)
	}
	corte90 := now.AddDate(0, 0, -90).Format("2006-01-02")
	daily := h.Daily[:0]
	for _, it := range h.Daily {
		if d := channelFechaDe(it); d >= corte90 {
			daily = append(daily, it)
		}
	}
	h.Daily = daily
	h.LastUpdate = now.UTC().Format(time.RFC3339)
}
