package addons

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go.mau.fi/whatsmeow/proto/waE2E"

	"whatsbot-go/internal/core"
)

type ssCaptureCtx struct {
	msgs      []*waE2E.Message
	texts     []string
	reactions []string
}

func (c *ssCaptureCtx) ctx(args ...string) *core.Context {
	return &core.Context{
		Command: "ss",
		Args:    args,
		SendHook: func(m *waE2E.Message) error {
			c.msgs = append(c.msgs, m)
			if m.GetConversation() != "" {
				c.texts = append(c.texts, m.GetConversation())
			}
			if m.GetExtendedTextMessage() != nil {
				c.texts = append(c.texts, m.GetExtendedTextMessage().GetText())
			}
			return nil
		},
		ReactHook: func(e string) error {
			c.reactions = append(c.reactions, e)
			return nil
		},
	}
}

func TestSsCommands(t *testing.T) {
	got := Ss{}.Commands()
	if len(got) != 2 || got[0] != "ss" || got[1] != "screenshot" {
		t.Fatalf("comandos inesperados: %#v", got)
	}
}

func TestSsNormalizeURL(t *testing.T) {
	casos := map[string]string{
		"google.com":          "https://google.com",
		"https://x.com/u":     "https://x.com/u",
		"HTTP://EJEMPLO.TEST": "http://EJEMPLO.TEST",
		"":                    "",
		"ftp://x.com":         "",
		"javascript:alert(1)": "",
	}
	for entrada, want := range casos {
		if got := ssNormalizeURL(entrada); got != want {
			t.Fatalf("ssNormalizeURL(%q)=%q, esperaba %q", entrada, got, want)
		}
	}
}

func TestSsAyudaSinURL(t *testing.T) {
	c := &ssCaptureCtx{}
	if err := (Ss{}).Handle(c.ctx()); err != nil {
		t.Fatalf("Handle error: %v", err)
	}
	if len(c.reactions) != 1 || c.reactions[0] != "⚠️" {
		t.Fatalf("reacciones=%#v", c.reactions)
	}
	if len(c.texts) != 1 || !strings.Contains(c.texts[0], "Captura páginas web") {
		t.Fatalf("ayuda inesperada: %#v", c.texts)
	}
}

func TestSsCapturaYEnvia(t *testing.T) {
	prev := ssCapture
	var capturada string
	ssCapture = func(url, outPath string) error {
		capturada = url
		return os.WriteFile(outPath, make([]byte, ssMinBytes+10), 0o600)
	}
	t.Cleanup(func() { ssCapture = prev })

	c := &ssCaptureCtx{}
	if err := (Ss{}).Handle(c.ctx("example.com")); err != nil {
		t.Fatalf("Handle error: %v", err)
	}
	if capturada != "https://example.com" {
		t.Fatalf("url capturada=%q", capturada)
	}
	if len(c.msgs) != 1 || c.msgs[0].GetImageMessage() == nil {
		t.Fatalf("esperaba imagen: %#v", c.msgs)
	}
	if got := c.msgs[0].GetImageMessage().GetCaption(); !strings.Contains(got, "https://example.com") {
		t.Fatalf("caption=%q", got)
	}
	if len(c.reactions) != 2 || c.reactions[len(c.reactions)-1] != "✅" {
		t.Fatalf("reacciones=%#v", c.reactions)
	}
}

func TestSsFallaCaptura(t *testing.T) {
	prev := ssCapture
	ssCapture = func(string, string) error { return errors.New("sin chrome") }
	t.Cleanup(func() { ssCapture = prev })

	c := &ssCaptureCtx{}
	if err := (Ss{}).Handle(c.ctx("example.com")); err != nil {
		t.Fatalf("Handle error: %v", err)
	}
	if len(c.reactions) == 0 || c.reactions[len(c.reactions)-1] != "❌" {
		t.Fatalf("reacciones=%#v", c.reactions)
	}
}

func TestSsCapturaVacia(t *testing.T) {
	prev := ssCapture
	ssCapture = func(url, outPath string) error { return os.WriteFile(outPath, []byte("x"), 0o600) }
	t.Cleanup(func() { ssCapture = prev })

	c := &ssCaptureCtx{}
	if err := (Ss{}).Handle(c.ctx("example.com")); err != nil {
		t.Fatalf("Handle error: %v", err)
	}
	if len(c.reactions) == 0 || c.reactions[len(c.reactions)-1] != "❌" {
		t.Fatalf("reacciones=%#v", c.reactions)
	}
}

func TestSsIsHeavy(t *testing.T) {
	var s Ss
	if !s.IsHeavy() {
		t.Fatal(".ss debe ser un comando pesado")
	}
}

func ssFakeObscuraScript(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "obscura")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSsObscuraEsMotorPrincipal(t *testing.T) {
	bin := ssFakeObscuraScript(t, `printf '%s\n' "$@" > "$SS_TEST_ARGS"
while [ "$#" -gt 0 ]; do
  if [ "$1" = "--screenshot" ]; then
    shift
    dd if=/dev/zero of="$1" bs=1000 count=2 status=none
    break
  fi
  shift
done`)

	prevLook, prevExec, prevShot := ssExecLookPath, ssExec, ssChromeShot
	ssExecLookPath = func(name string) (string, error) {
		if name == "obscura" {
			return bin, nil
		}
		return "", exec.ErrNotFound
	}
	ssExec = exec.CommandContext
	chromeLlamado := false
	ssChromeShot = func(string, string, string) error {
		chromeLlamado = true
		return errors.New("no debió usar Chromium")
	}
	t.Cleanup(func() {
		ssExecLookPath, ssExec, ssChromeShot = prevLook, prevExec, prevShot
	})

	t.Setenv("SS_OBSCURA_BIN", "")
	t.Setenv("SS_OBSCURA_STEALTH", "true")
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	t.Setenv("SS_TEST_ARGS", argsFile)

	outPath := filepath.Join(t.TempDir(), "shot.png")
	if err := ssCapture("https://example.com", outPath); err != nil {
		t.Fatalf("ssCapture: %v", err)
	}
	if chromeLlamado {
		t.Fatal("Obscura disponible no debe caer a Chromium")
	}
	if st, err := os.Stat(outPath); err != nil || st.Size() < ssMinBytes {
		t.Fatalf("captura no generada: %v", err)
	}
	args, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	got := string(args)
	for _, want := range []string{"fetch", "https://example.com", "--screenshot", outPath, "--stealth"} {
		if !strings.Contains(got, want+"\n") {
			t.Fatalf("faltó %q en los argumentos: %q", want, got)
		}
	}
}

func TestSsFallbackChromiumSinObscura(t *testing.T) {
	prevLook, prevPath, prevShot := ssExecLookPath, ssLookPath, ssChromeShot
	ssExecLookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	ssLookPath = func(path string) bool { return path == "/usr/bin/chromium" }
	llamado := ""
	ssChromeShot = func(bin, target, outPath string) error {
		llamado = bin + "|" + target
		return os.WriteFile(outPath, make([]byte, ssMinBytes+1), 0o600)
	}
	t.Cleanup(func() {
		ssExecLookPath, ssLookPath, ssChromeShot = prevLook, prevPath, prevShot
	})
	t.Setenv("SS_OBSCURA_BIN", "")

	outPath := filepath.Join(t.TempDir(), "shot.png")
	if err := ssCapture("https://example.com", outPath); err != nil {
		t.Fatalf("ssCapture: %v", err)
	}
	if llamado != "/usr/bin/chromium|https://example.com" {
		t.Fatalf("fallback inesperado: %q", llamado)
	}
}

func TestSsObscuraFallaSinCaerAChromium(t *testing.T) {
	bin := ssFakeObscuraScript(t, `echo fallo >&2
exit 1`)

	prevLook, prevShot := ssExecLookPath, ssChromeShot
	ssExecLookPath = func(name string) (string, error) {
		if name == "obscura" {
			return bin, nil
		}
		return "", exec.ErrNotFound
	}
	chromeLlamado := false
	ssChromeShot = func(string, string, string) error {
		chromeLlamado = true
		return nil
	}
	t.Cleanup(func() {
		ssExecLookPath, ssChromeShot = prevLook, prevShot
	})
	t.Setenv("SS_OBSCURA_BIN", "")
	t.Setenv("SS_OBSCURA_STEALTH", "false")

	outPath := filepath.Join(t.TempDir(), "shot.png")
	if err := os.WriteFile(outPath, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := ssCapture("https://example.com", outPath)
	if err == nil || !strings.Contains(err.Error(), "obscura") {
		t.Fatalf("esperaba error de obscura, obtuve %v", err)
	}
	if chromeLlamado {
		t.Fatal("un fallo de Obscura no debe caer a Chromium")
	}
	if _, statErr := os.Stat(outPath); !os.IsNotExist(statErr) {
		t.Fatalf("el temporal debe limpiarse tras el fallo: %v", statErr)
	}
}
