package addons

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func llmStub(t *testing.T, status int, content string, seen *string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if seen != nil {
			*seen = body.Model
		}
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": content}}},
		})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestLLMUsaServidorPrimero(t *testing.T) {
	var modelo string
	primario := llmStub(t, http.StatusOK, "respuesta del servidor", &modelo)
	respaldo := llmStub(t, http.StatusOK, "respuesta de deepseek", nil)

	prevURL, prevKey, prevModel := llmServerURL, llmServerKey, llmServerModel
	llmServerURL = func() string { return primario.URL }
	llmServerKey = func() string { return "clave-prueba" }
	llmServerModel = func() string { return "modelo-servidor" }
	t.Cleanup(func() { llmServerURL, llmServerKey, llmServerModel = prevURL, prevKey, prevModel })

	got, err := llmChat(context.Background(), llmRequest{
		Messages:    []any{map[string]any{"role": "user", "content": "hola"}},
		FallbackURL: respaldo.URL,
		FallbackKey: "clave-respaldo",
	})
	if err != nil {
		t.Fatalf("llmChat: %v", err)
	}
	if got != "respuesta del servidor" {
		t.Fatalf("respuesta=%q", got)
	}
	if modelo != "modelo-servidor" {
		t.Fatalf("modelo=%q", modelo)
	}
}

func TestLLMCaeAlRespaldo(t *testing.T) {
	primario := llmStub(t, http.StatusServiceUnavailable, "caído", nil)
	var modelo string
	respaldo := llmStub(t, http.StatusOK, "respuesta de deepseek", &modelo)

	prevURL, prevKey := llmServerURL, llmServerKey
	llmServerURL = func() string { return primario.URL }
	llmServerKey = func() string { return "clave-prueba" }
	t.Cleanup(func() { llmServerURL, llmServerKey = prevURL, prevKey })

	got, err := llmChat(context.Background(), llmRequest{
		Messages:      []any{map[string]any{"role": "user", "content": "hola"}},
		FallbackURL:   respaldo.URL,
		FallbackKey:   "clave-respaldo",
		FallbackModel: "modelo-respaldo",
	})
	if err != nil {
		t.Fatalf("llmChat: %v", err)
	}
	if got != "respuesta de deepseek" {
		t.Fatalf("respuesta=%q", got)
	}
	if modelo != "modelo-respaldo" {
		t.Fatalf("modelo de respaldo=%q", modelo)
	}
}

func TestLLMSinServidorUsaRespaldo(t *testing.T) {
	var modelo string
	respaldo := llmStub(t, http.StatusOK, "solo respaldo", &modelo)

	prevURL, prevKey := llmServerURL, llmServerKey
	llmServerURL = func() string { return "" }
	llmServerKey = func() string { return "" }
	t.Cleanup(func() { llmServerURL, llmServerKey = prevURL, prevKey })

	got, err := llmChat(context.Background(), llmRequest{
		Messages:    []any{map[string]any{"role": "user", "content": "hola"}},
		FallbackURL: respaldo.URL,
		FallbackKey: "clave-respaldo",
	})
	if err != nil {
		t.Fatalf("llmChat: %v", err)
	}
	if got != "solo respaldo" {
		t.Fatalf("respuesta=%q", got)
	}
	if modelo != llmFallbackModel {
		t.Fatalf("modelo=%q, esperaba %q", modelo, llmFallbackModel)
	}
}

func TestLLMSinProveedores(t *testing.T) {
	t.Setenv("DEEPSEEK_API_KEY", "")
	prevURL, prevKey := llmServerURL, llmServerKey
	llmServerURL = func() string { return "" }
	llmServerKey = func() string { return "" }
	t.Cleanup(func() { llmServerURL, llmServerKey = prevURL, prevKey })

	if llmAvailable() {
		t.Fatal("llmAvailable debería ser false")
	}
	_, err := llmChat(context.Background(), llmRequest{
		Messages: []any{map[string]any{"role": "user", "content": "hola"}},
	})
	if err == nil || !strings.Contains(err.Error(), "DEEPSEEK_API_KEY") {
		t.Fatalf("error inesperado: %v", err)
	}
}

func TestLLMAvailable(t *testing.T) {
	t.Setenv("DEEPSEEK_API_KEY", "")
	prevURL, prevKey := llmServerURL, llmServerKey
	t.Cleanup(func() { llmServerURL, llmServerKey = prevURL, prevKey })

	llmServerURL = func() string { return "http://servidor/v1" }
	llmServerKey = func() string { return "clave" }
	if !llmAvailable() {
		t.Fatal("debería haber proveedor con servidor configurado")
	}
	llmServerKey = func() string { return "" }
	if llmAvailable() {
		t.Fatal("sin key no debería haber proveedor")
	}
}
