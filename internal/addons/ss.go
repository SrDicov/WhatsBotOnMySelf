// ss.go porta addons/ss.js: captura de pantalla de una página web. Usa el
// CLI de Obscura como motor principal y Chrome/Chromium solo como fallback.
package addons

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/chromedp"

	"whatsbot-go/internal/core"
)

const (
	ssWidth              = 1280
	ssHeight             = 2400
	ssTimeout            = 60 * time.Second
	ssMinBytes           = 1000
	ssChromeFlag         = "SS_CHROME_BIN"
	ssObscuraFlag        = "SS_OBSCURA_BIN"
	ssObscuraStealthFlag = "SS_OBSCURA_STEALTH"
	ssObscuraTimeoutFlag = "SS_OBSCURA_TIMEOUT"
	ssObscuraHelpTimeout = 5 * time.Second
)

// ssChromePath permite forzar el binario; vacío = autodetección.
var ssChromePath string

// ssCapture, ssLookPath, ssExecLookPath y ssExec son inyectables en pruebas.
var ssLookPath = func(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

var ssExecLookPath = exec.LookPath

var ssExec = exec.CommandContext

// ssChromeShot se usa solo cuando Obscura no está instalado.
var ssChromeShot = ssShotWithChrome

var (
	ssStealthOnce sync.Once
	ssStealthOK   bool
)

// ssCapture elige Obscura si está disponible; si no, intenta Chromium.
var ssCapture = func(url, outPath string) error {
	if bin := ssResolveObscura(); bin != "" {
		return ssShotWithObscura(bin, url, outPath)
	}
	bin := ssResolveChrome()
	if bin == "" {
		return fmt.Errorf("no hay obscura ni navegador disponible")
	}
	return ssChromeShot(bin, url, outPath)
}

// Ss porta los comandos .ss y .screenshot.
type Ss struct{}

// Commands cumple core.Addon.
func (Ss) Commands() []string { return []string{"ss", "screenshot"} }
func (Ss) IsHeavy() bool      { return true }

// Handle captura la URL indicada.
func (s Ss) Handle(ctx *core.Context) error {
	if ctx == nil {
		return nil
	}

	raw := strings.TrimSpace(strings.Join(ctx.Args, " "))
	target := ssNormalizeURL(raw)
	if target == "" {
		if reactErr := ctx.React("⚠️"); reactErr != nil {
			return reactErr
		}
		return ctx.Reply("📸 Captura páginas web.\n\n• `.ss google.com`\n• `.ss https://x.com/usuario`")
	}

	if reactErr := ctx.React("📸"); reactErr != nil {
		return reactErr
	}

	tmpDir, err := os.MkdirTemp("", "ss_")
	if err != nil {
		return ssFail(ctx, err)
	}
	defer os.RemoveAll(tmpDir)

	outPath := filepath.Join(tmpDir, "shot.png")
	defer os.Remove(outPath)
	if err := ssCapture(target, outPath); err != nil {
		return ssFail(ctx, err)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		return ssFail(ctx, err)
	}
	if len(data) < ssMinBytes {
		return ssFail(ctx, fmt.Errorf("captura vacía"))
	}

	if err := ctx.SendImage(data, "📸 "+target); err != nil {
		return ssFail(ctx, err)
	}
	return ctx.React("✅")
}

func ssNormalizeURL(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return ""
	}
	if !regexp.MustCompile(`(?i)^https?://`).MatchString(u) {
		if regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*:`).MatchString(u) {
			return ""
		}
		u = "https://" + u
	}
	parsed, err := url.Parse(u)
	if err != nil {
		return ""
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return ""
	}
	return parsed.String()
}

// ssResolveObscura localiza el CLI de Obscura. SS_OBSCURA_BIN permite
// forzar la ruta; por defecto se busca en PATH y en las rutas típicas.
func ssResolveObscura() string {
	if forced := strings.TrimSpace(os.Getenv(ssObscuraFlag)); forced != "" {
		if path, err := ssExecLookPath(forced); err == nil && path != "" {
			return path
		}
		if ssLookPath(forced) {
			return forced
		}
	}
	if path, err := ssExecLookPath("obscura"); err == nil && path != "" {
		return path
	}
	for _, candidate := range []string{"/usr/local/bin/obscura", "/usr/bin/obscura"} {
		if ssLookPath(candidate) {
			return candidate
		}
	}
	return ""
}

// ssObscuraTimeout lee el timeout en segundos; valores inválidos caen a 60.
func ssObscuraTimeout() time.Duration {
	raw := strings.TrimSpace(os.Getenv(ssObscuraTimeoutFlag))
	if raw == "" {
		return ssTimeout
	}
	secs, err := strconv.Atoi(raw)
	if err != nil || secs < 1 {
		return ssTimeout
	}
	return time.Duration(secs) * time.Second
}

// ssStealthEnabled decide si se pasa --stealth. Se puede forzar con
// SS_OBSCURA_STEALTH=true/false; en modo auto se detecta una sola vez.
func ssStealthEnabled(bin string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(ssObscuraStealthFlag))) {
	case "true", "1", "yes":
		return true
	case "false", "0", "no":
		return false
	}
	ssStealthOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), ssObscuraHelpTimeout)
		defer cancel()
		out, err := ssExec(ctx, bin, "fetch", "--help").CombinedOutput()
		ssStealthOK = err == nil && strings.Contains(string(out), "--stealth")
	})
	return ssStealthOK
}

// ssShotWithObscura ejecuta `obscura fetch <url> --screenshot <out.png>`
// con un timeout acotado y limpia el archivo temporal si la captura falla.
func ssShotWithObscura(bin, target, outPath string) error {
	ctx, cancel := context.WithTimeout(context.Background(), ssObscuraTimeout())
	defer cancel()

	args := []string{"fetch", target, "--screenshot", outPath}
	if ssStealthEnabled(bin) {
		args = append(args, "--stealth")
	}
	out, err := ssExec(ctx, bin, args...).CombinedOutput()
	if err != nil {
		os.Remove(outPath)
		return fmt.Errorf("obscura: %w: %s", err, strings.TrimSpace(string(out)))
	}
	if st, statErr := os.Stat(outPath); statErr != nil || st.IsDir() {
		os.Remove(outPath)
		return fmt.Errorf("obscura no generó la captura: %v", statErr)
	}
	return nil
}

func ssResolveChrome() string {
	if ssChromePath != "" {
		return ssChromePath
	}
	candidates := []string{
		os.Getenv(ssChromeFlag),
		"/usr/bin/google-chrome-stable",
		"/usr/bin/google-chrome",
		"/usr/bin/chromium",
		"/usr/bin/chromium-browser",
	}
	for _, candidate := range candidates {
		if candidate != "" && ssLookPath(candidate) {
			return candidate
		}
	}
	return ""
}

func ssShotWithChrome(bin, target, outPath string) error {
	parent, cancelParent := context.WithTimeout(context.Background(), ssTimeout)
	defer cancelParent()

	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(bin),
		chromedp.NoSandbox,
		chromedp.DisableGPU,
		chromedp.Flag("disable-dev-shm-usage", true),
		chromedp.Flag("hide-scrollbars", true),
		chromedp.WindowSize(ssWidth, ssHeight),
		chromedp.Flag("virtual-time-budget", 9000),
	)
	allocCtx, cancelAlloc := chromedp.NewExecAllocator(parent, opts...)
	defer cancelAlloc()

	ctx, cancelCtx := chromedp.NewContext(allocCtx)
	defer cancelCtx()

	if _, err := chromedp.Run(ctx, chromedp.EmulateViewport(ssWidth, ssHeight)); err != nil {
		return err
	}
	if _, err := chromedp.Run(ctx, chromedp.Navigate(target)); err != nil {
		return err
	}
	if _, err := chromedp.Run(ctx, chromedp.Sleep(9*time.Second)); err != nil {
		return err
	}
	png, err := chromedp.Run(ctx, chromedp.CaptureScreenshot())
	if err != nil {
		return err
	}
	if len(png) < ssMinBytes {
		return fmt.Errorf("captura vacía")
	}
	return os.WriteFile(outPath, png, 0o644)
}

func ssFail(ctx *core.Context, err error) error {
	fmt.Printf("❌ [ss]: %v\n", err)
	if reactErr := ctx.React("❌"); reactErr != nil {
		return reactErr
	}
	msg := err.Error()
	if len(msg) > 150 {
		msg = msg[:150]
	}
	return ctx.Reply("❌ No pude capturar esa página: " + msg)
}

func init() { core.Register(Ss{}) }
