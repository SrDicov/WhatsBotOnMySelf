package addons

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestDlCommands(t *testing.T) {
	got := Dl{}.Commands()
	for _, want := range []string{"dl", "yt", "x", "twitter"} {
		found := false
		for _, c := range got {
			if c == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("falta el comando %q en %#v", want, got)
		}
	}
}

func TestDlDeteccion(t *testing.T) {
	if !dlIsURL("https://ejemplo.test/a.pdf") || dlIsURL("hola") {
		t.Fatal("dlIsURL incorrecto")
	}
	if !dlKnownMedia("https://youtu.be/abc") || !dlKnownMedia("https://www.tiktok.com/x") {
		t.Fatal("dlKnownMedia no detectó sitios conocidos")
	}
	if dlKnownMedia("https://ejemplo.test/a.pdf") {
		t.Fatal("dlKnownMedia falso positivo")
	}
}

func TestDlDirectDescarga(t *testing.T) {
	prevRoot := dlTempRootFn
	dlTempRootFn = func() string { return t.TempDir() }
	t.Cleanup(func() { dlTempRootFn = prevRoot })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", `attachment; filename="doc.pdf"`)
		_, _ = w.Write([]byte("hola mundo"))
	}))
	defer srv.Close()

	file, err := dlDirect(srv.URL + "/archivo")
	if err != nil {
		t.Fatalf("dlDirect: %v", err)
	}
	defer os.Remove(file.Path)
	if file.Filename != "doc.pdf" || file.Size != int64(len("hola mundo")) {
		t.Fatalf("archivo inesperado: %+v", file)
	}
	data, err := os.ReadFile(file.Path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hola mundo" {
		t.Fatalf("contenido=%q", data)
	}
}

func TestDlDirectHTML(t *testing.T) {
	prevRoot := dlTempRootFn
	dlTempRootFn = func() string { return t.TempDir() }
	t.Cleanup(func() { dlTempRootFn = prevRoot })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<html></html>"))
	}))
	defer srv.Close()

	if _, err := dlDirect(srv.URL); err != errDLHTML {
		t.Fatalf("esperaba errDLHTML, obtuve %v", err)
	}
}

func TestDlDirectLimite(t *testing.T) {
	prevRoot := dlTempRootFn
	dlTempRootFn = func() string { return t.TempDir() }
	prevCap := dlHardCapBytes
	dlHardCapBytes = 10
	t.Cleanup(func() {
		dlTempRootFn = prevRoot
		dlHardCapBytes = prevCap
	})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", "100")
		_, _ = w.Write(make([]byte, 100))
	}))
	defer srv.Close()

	_, err := dlDirect(srv.URL)
	if err == nil || !strings.Contains(err.Error(), "límite") {
		t.Fatalf("esperaba error de límite, obtuve %v", err)
	}
}

func TestDlBudget(t *testing.T) {
	prevRoot := dlTempRootFn
	dlTempRootFn = func() string { return t.TempDir() }
	t.Cleanup(func() { dlTempRootFn = prevRoot })

	budget, err := dlBudget()
	if err != nil {
		t.Fatalf("dlBudget: %v", err)
	}
	if budget <= 0 || budget > dlHardCapBytes {
		t.Fatalf("presupuesto inesperado: %d", budget)
	}
}

func TestDlDirectLimiteEnvio(t *testing.T) {
	prevRoot := dlTempRootFn
	prevSend := dlSendMaxBytes
	dlTempRootFn = func() string { return t.TempDir() }
	dlSendMaxBytes = 10
	t.Cleanup(func() { dlTempRootFn = prevRoot; dlSendMaxBytes = prevSend })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", "100")
		_, _ = w.Write(make([]byte, 100))
	}))
	defer srv.Close()

	_, err := dlDirect(srv.URL)
	if err != errDLTooBigSend {
		t.Fatalf("esperaba errDLTooBigSend, obtuve %v", err)
	}
}
