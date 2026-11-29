package addons

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"whatsbot-go/internal/core"
)

type chartPunto struct {
	Date        string `json:"date"`
	BCVUSD      any    `json:"bcv_usd"`
	BCVEUR      any    `json:"bcv_eur"`
	BinanceUSDT any    `json:"binance_usdt"`
}

type chartHistorial struct {
	Daily    []chartPunto `json:"daily"`
	Intraday []chartPunto `json:"intraday"`
}

var (
	chartHistPath = func() string { return core.DataPath("assets", "statistics", "rates_history.json") }
	chartOutput   = func() string { return core.DataPath("assets", "statistics", "rates_chart.png") }
)

func init() { channelGenerateChart = channelChartPNG }

func chartNumero(raw any) float64 {
	switch v := raw.(type) {
	case float64:
		return v
	case float32:
		return float64(v)
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case json.Number:
		f, _ := v.Float64()
		return f
	case string:
		return channelParseVes(v)
	}
	return 0
}

func chartEtiqueta(fecha string) string {
	if len(fecha) == 10 && fecha[4] == '-' && fecha[7] == '-' {
		return fecha[8:10] + "/" + fecha[5:7]
	}
	return fecha
}

func chartSeleccionarDatos(h chartHistorial) []chartPunto {
	unico := map[string]chartPunto{}
	for _, item := range append(append([]chartPunto{}, h.Daily...), h.Intraday...) {
		if chartNumero(item.BCVUSD) > 0 && chartNumero(item.BinanceUSDT) > 0 {
			unico[item.Date] = item
		}
	}
	sorted := make([]chartPunto, 0, len(unico))
	for _, item := range unico {
		sorted = append(sorted, item)
	}
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Date < sorted[j].Date })
	var nums []float64
	for _, item := range sorted {
		if n := chartNumero(item.BCVUSD); n > 0 {
			nums = append(nums, n)
		}
	}
	sort.Float64s(nums)
	mediana := 0.0
	if len(nums) > 0 {
		mediana = nums[len(nums)/2]
	}
	if mediana > 100 {
		limpio := sorted[:0]
		for _, item := range sorted {
			if chartNumero(item.BCVUSD) >= 10 {
				limpio = append(limpio, item)
			}
		}
		sorted = limpio
	}
	if len(sorted) > 30 {
		sorted = sorted[len(sorted)-30:]
	}
	return sorted
}

var (
	chartFacesMu sync.Mutex
	chartFaces   = map[[2]int]font.Face{}
	chartBold    *opentype.Font
	chartReg     *opentype.Font
)

func chartFace(size float64, bold bool) font.Face {
	key := [2]int{int(size), 0}
	if bold {
		key[1] = 1
	}
	chartFacesMu.Lock()
	defer chartFacesMu.Unlock()
	if f := chartFaces[key]; f != nil {
		return f
	}
	if chartBold == nil {
		chartBold, _ = opentype.Parse(gobold.TTF)
		chartReg, _ = opentype.Parse(goregular.TTF)
	}
	src := chartReg
	if bold {
		src = chartBold
	}
	if src == nil {
		return nil
	}
	face, err := opentype.NewFace(src, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return nil
	}
	chartFaces[key] = face
	return face
}

func chartTexto(img *image.RGBA, s string, x, y int, size float64, bold bool, c color.Color) {
	face := chartFace(size, bold)
	if face == nil {
		return
	}
	d := &font.Drawer{Dst: img, Src: image.NewUniform(c), Face: face, Dot: fixed.P(x, y)}
	d.DrawString(s)
}

func chartEtiquetaLinea(img *image.RGBA, s string, x, baseline int, size float64, bold bool, c color.Color) {
	w := chartAncho(s, size, bold)
	alto := int(size) + int(size/4) + 8
	chartRoundRect(img, x-8, baseline-int(size)-4, w+16, alto, 8, chartBG)
	chartTexto(img, s, x, baseline, size, bold, c)
}

func chartAncho(s string, size float64, bold bool) int {
	face := chartFace(size, bold)
	if face == nil {
		return 0
	}
	d := &font.Drawer{Face: face}
	return d.MeasureString(s).Round()
}

var (
	chartBG      = color.NRGBA{0x1E, 0x24, 0x33, 0xFF}
	chartCard    = color.NRGBA{0x2A, 0x34, 0x47, 0xFF}
	chartGrid    = color.NRGBA{0x94, 0xA3, 0xB8, 0x40}
	chartText    = color.NRGBA{0xF1, 0xF5, 0xF9, 0xFF}
	chartMuted   = color.NRGBA{0xCB, 0xD5, 0xE1, 0xFF}
	chartBCV     = color.NRGBA{0x93, 0xC5, 0xFD, 0xFF}
	chartEUR     = color.NRGBA{0xC4, 0xB5, 0xFD, 0xFF}
	chartBinance = color.NRGBA{0xFD, 0xBA, 0x74, 0xFF}
	chartGreen   = color.NRGBA{0x86, 0xEF, 0xAC, 0xFF}
	chartRed     = color.NRGBA{0xFC, 0xA5, 0xA5, 0xFF}
	chartAmber   = color.NRGBA{0xFC, 0xD3, 0x4D, 0xFF}
)

func chartRoundRect(img *image.RGBA, x, y, w, h, r int, c color.Color) {
	if r < 1 {
		r = 1
	}
	draw.Draw(img, image.Rect(x+r, y, x+w-r, y+h), &image.Uniform{C: c}, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(x, y+r, x+w, y+h-r), &image.Uniform{C: c}, image.Point{}, draw.Src)
	wagoCirculo(img, x+r, y+r, r, c)
	wagoCirculo(img, x+w-r-1, y+r, r, c)
	wagoCirculo(img, x+r, y+h-r-1, r, c)
	wagoCirculo(img, x+w-r-1, y+h-r-1, r, c)
}

func chartPoligonoAlpha(img *image.RGBA, pts [][2]int, c color.NRGBA) {
	if len(pts) < 3 {
		return
	}
	minX, minY, maxX, maxY := pts[0][0], pts[0][1], pts[0][0], pts[0][1]
	for _, p := range pts {
		minX = chartMin(minX, p[0])
		minY = chartMin(minY, p[1])
		maxX = chartMax(maxX, p[0])
		maxY = chartMax(maxY, p[1])
	}
	minX, minY = chartMax(minX, 0), chartMax(minY, 0)
	maxX, maxY = chartMin(maxX, img.Bounds().Dx()-1), chartMin(maxY, img.Bounds().Dy()-1)
	if maxX <= minX || maxY <= minY {
		return
	}
	mask := image.NewAlpha(image.Rect(0, 0, maxX-minX+1, maxY-minY+1))
	dentro := func(px, py int) bool {
		inside := false
		j := len(pts) - 1
		for i := 0; i < len(pts); i++ {
			xi, yi := pts[i][0], pts[i][1]
			xj, yj := pts[j][0], pts[j][1]
			if (yi > py) != (yj > py) && float64(px) < float64(xj-xi)*float64(py-yi)/float64(yj-yi)+float64(xi) {
				inside = !inside
			}
			j = i
		}
		return inside
	}
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			if dentro(x, y) {
				mask.SetAlpha(x-minX, y-minY, color.Alpha{A: 255})
			}
		}
	}
	draw.DrawMask(img, image.Rect(minX, minY, maxX+1, maxY+1), &image.Uniform{C: c}, image.Point{}, mask, image.Point{}, draw.Over)
}

func chartMax(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func chartMin(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func chartVarPct(actual, prev float64) float64 {
	if prev == 0 {
		return 0
	}
	return (actual - prev) / prev * 100
}

func chartKPICard(img *image.RGBA, x, y, w, h int, label, value, badge string, accent, badgeColor color.Color) {
	chartRoundRect(img, x, y, w, h, 18, chartCard)
	chartTexto(img, label, x+24, y+38, 20, false, chartMuted)
	chartTexto(img, value, x+24, y+94, 38, true, accent)
	chartTexto(img, badge, x+24, y+122, 18, false, badgeColor)
}

func chartFmt(v float64, dec int) string {
	s := strconv.FormatFloat(v, 'f', dec, 64)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	parts := strings.SplitN(s, ".", 2)
	ent := parts[0]
	var b strings.Builder
	for i, r := range ent {
		if i > 0 && (len(ent)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	out := b.String()
	if len(parts) == 2 {
		out += "," + parts[1]
	}
	if neg {
		out = "-" + out
	}
	return out
}

func chartBadge(v float64) string {
	sign := "+"
	if v < 0 {
		sign = ""
	}
	return sign + chartFmt(v, 2) + "%"
}

func channelChartPNG() ([]byte, error) {
	var h chartHistorial
	if err := core.ReadJSON(chartHistPath(), &h); err != nil {
		return nil, err
	}
	datos := chartSeleccionarDatos(h)
	if len(datos) < 2 {
		return nil, fmt.Errorf("se necesitan al menos 2 días de historial")
	}
	const W, H, S = 1200, 720, 2
	img := wagoLienzo(W*S, H*S, chartBG)
	sc := func(v int) int { return v * S }
	chartTexto(img, "REPORTE CAMBIARIO — VENEZUELA", sc(40), sc(62), 108, true, chartText)
	chartTexto(img, "Dólar y Euro • últimos 30 días", sc(40), sc(104), 60, false, chartMuted)
	last := datos[len(datos)-1]
	bcv := chartNumero(last.BCVUSD)
	eur := chartNumero(last.BCVEUR)
	bin := chartNumero(last.BinanceUSDT)
	brecha := 0.0
	if bcv > 0 {
		brecha = (bin - bcv) / bcv * 100
	}
	var bcvVar, eurVar, binVar float64
	if len(datos) >= 2 {
		prev := datos[len(datos)-2]
		bcvVar = chartVarPct(bcv, chartNumero(prev.BCVUSD))
		eurVar = chartVarPct(eur, chartNumero(prev.BCVEUR))
		binVar = chartVarPct(bin, chartNumero(prev.BinanceUSDT))
	}
	bcvVarColor, eurVarColor, binVarColor := chartGreen, chartGreen, chartGreen
	if bcvVar < 0 {
		bcvVarColor = chartRed
	}
	if eurVar < 0 {
		eurVarColor = chartRed
	}
	if binVar < 0 {
		binVarColor = chartRed
	}
	brechaColor := chartGreen
	if brecha > 25 {
		brechaColor = chartRed
	} else if brecha > 10 {
		brechaColor = chartAmber
	}
	metrico := func(x int, label, value, badge string, accent, badgeColor color.Color) {
		chartTexto(img, label, x, sc(172), 52, false, chartMuted)
		chartTexto(img, value, x, sc(228), 80, true, accent)
		chartTexto(img, badge, x, sc(268), 44, false, badgeColor)
	}
	metrico(sc(40), "BCV USD", chartFmt(bcv, 2), chartBadge(bcvVar)+" vs ayer", chartBCV, bcvVarColor)
	if eur > 0 {
		metrico(sc(330), "BCV EUR", chartFmt(eur, 2), chartBadge(eurVar)+" vs ayer", chartEUR, eurVarColor)
	} else {
		metrico(sc(330), "BCV EUR", "—", "sin datos", chartEUR, chartMuted)
	}
	metrico(sc(620), "Binance P2P", chartFmt(bin, 2), chartBadge(binVar)+" vs ayer", chartBinance, binVarColor)
	metrico(sc(910), "Brecha", chartFmt(brecha, 2)+"%", "Dif. Bs. "+chartFmt(bin-bcv, 2), brechaColor, chartMuted)

	left, right := sc(110), sc(1160)
	top, bottom := sc(310), sc(590)
	minV, maxV := chartNumero(datos[0].BCVUSD), chartNumero(datos[0].BCVUSD)
	for _, p := range datos {
		for _, v := range []float64{chartNumero(p.BCVUSD), chartNumero(p.BinanceUSDT)} {
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
		}
		if e := chartNumero(p.BCVEUR); e > 0 {
			if e < minV {
				minV = e
			}
			if e > maxV {
				maxV = e
			}
		}
	}
	pad := (maxV - minV) * 0.08
	if pad == 0 {
		pad = 1
	}
	minV -= pad
	maxV += pad
	yOf := func(v float64) int { return bottom - int((v-minV)/(maxV-minV)*float64(bottom-top)) }
	xOf := func(i int) int {
		if len(datos) == 1 {
			return left
		}
		return left + i*(right-left)/(len(datos)-1)
	}
	for i := 0; i <= 4; i++ {
		v := minV + (maxV-minV)*float64(i)/4
		y := yOf(v)
		draw.Draw(img, image.Rect(left, y, right, y+sc(1)), &image.Uniform{C: chartGrid}, image.Point{}, draw.Over)
		chartTexto(img, chartFmt(v, 0), sc(40), y+sc(8), 44, false, chartMuted)
	}
	bcvPts := make([][2]int, len(datos))
	binPts := make([][2]int, len(datos))
	eurPts := make([][2]int, len(datos))
	eurOK := make([]bool, len(datos))
	for i, p := range datos {
		bcvPts[i] = [2]int{xOf(i), yOf(chartNumero(p.BCVUSD))}
		binPts[i] = [2]int{xOf(i), yOf(chartNumero(p.BinanceUSDT))}
		if e := chartNumero(p.BCVEUR); e > 0 {
			eurPts[i] = [2]int{xOf(i), yOf(e)}
			eurOK[i] = true
		}
	}
	area := make([][2]int, 0, len(datos)*2)
	area = append(area, bcvPts...)
	for i := len(binPts) - 1; i >= 0; i-- {
		area = append(area, binPts[i])
	}
	chartPoligonoAlpha(img, area, color.NRGBA{0x93, 0xC5, 0xFD, 0x28})
	for i := 1; i < len(bcvPts); i++ {
		wagoLinea(img, bcvPts[i-1][0], bcvPts[i-1][1], bcvPts[i][0], bcvPts[i][1], sc(3), chartBCV)
		wagoLinea(img, binPts[i-1][0], binPts[i-1][1], binPts[i][0], binPts[i][1], sc(3), chartBinance)
		if eurOK[i] && eurOK[i-1] {
			wagoLinea(img, eurPts[i-1][0], eurPts[i-1][1], eurPts[i][0], eurPts[i][1], sc(3), chartEUR)
		}
	}
	lastBCV := bcvPts[len(bcvPts)-1]
	lastBin := binPts[len(binPts)-1]
	wagoCirculo(img, lastBCV[0], lastBCV[1], sc(5), chartBCV)
	wagoCirculo(img, lastBin[0], lastBin[1], sc(5), chartBinance)
	lb := "Bs. " + chartFmt(chartNumero(datos[len(datos)-1].BCVUSD), 2)
	chartEtiquetaLinea(img, lb, lastBCV[0]-chartAncho(lb, 44, true)-sc(30), lastBCV[1]+sc(10), 44, true, chartBCV)
	ln := "Bs. " + chartFmt(chartNumero(datos[len(datos)-1].BinanceUSDT), 2)
	chartEtiquetaLinea(img, ln, lastBin[0]-chartAncho(ln, 44, true)-sc(30), lastBin[1]-sc(20), 44, true, chartBinance)
	if eurOK[len(eurOK)-1] {
		lastEUR := eurPts[len(eurPts)-1]
		wagoCirculo(img, lastEUR[0], lastEUR[1], sc(8), chartEUR)
		le := "Bs. " + chartFmt(chartNumero(datos[len(datos)-1].BCVEUR), 2)
		chartEtiquetaLinea(img, le, lastEUR[0]-chartAncho(le, 44, true)-sc(30), lastEUR[1]+sc(10), 44, true, chartEUR)
	}
	step := len(datos) / 6
	if step < 1 {
		step = 1
	}
	for i := 0; i < len(datos); i += step {
		lbl := chartEtiqueta(datos[i].Date)
		chartTexto(img, lbl, xOf(i)-chartAncho(lbl, 44, false)/2, bottom+sc(36), 44, false, chartMuted)
	}
	wagoCirculo(img, sc(100), sc(676), sc(9), chartBCV)
	chartTexto(img, "BCV USD", sc(118), sc(686), 48, false, chartText)
	wagoCirculo(img, sc(320), sc(676), sc(9), chartEUR)
	chartTexto(img, "BCV EUR", sc(338), sc(686), 48, false, chartText)
	wagoCirculo(img, sc(540), sc(676), sc(9), chartBinance)
	chartTexto(img, "Binance P2P", sc(558), sc(686), 48, false, chartText)
	pie := time.Now().In(channelVET).Format("02/01/2006 15:04") + " VET • BCV + Binance"
	chartTexto(img, pie, W*S-chartAncho(pie, 36, false)-sc(40), sc(686), 36, false, chartMuted)
	final := image.NewRGBA(image.Rect(0, 0, W, H))
	xdraw.CatmullRom.Scale(final, final.Bounds(), img, img.Bounds(), draw.Src, nil)
	data := wagoPNG(final)
	_ = os.WriteFile(chartOutput(), data, 0o644)
	return data, nil
}
