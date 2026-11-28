package core

import (
	"bytes"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"whatsbot-go/internal/store"
)

type fakeAddon struct {
	cmds []string
	err  error

	mu    sync.Mutex
	calls int
	got   *Context
}

func (f *fakeAddon) Commands() []string { return f.cmds }

func (f *fakeAddon) Handle(ctx *Context) error {
	f.mu.Lock()
	f.calls++
	f.got = ctx
	f.mu.Unlock()
	return f.err
}

func (f *fakeAddon) stats() (int, *Context) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls, f.got
}

func (f *fakeAddon) waitCalls(t *testing.T, want int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if n, _ := f.stats(); n >= want {
			return
		}
		if time.Now().After(deadline) {
			n, _ := f.stats()
			t.Fatalf("esperaba %d ejecuciones, hubo %d", want, n)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestParseCommandTabla(t *testing.T) {
	prefixes := []string{",", "!", "/"}

	casos := []struct {
		nombre  string
		texto   string
		ok      bool
		prefijo string
		comando string
		args    []string
		restart bool
	}{
		{"coma con args", ",dado 20", true, ",", "dado", []string{"20"}, false},
		{"exclamacion", "!moneda", true, "!", "moneda", nil, false},
		{"barra mayúsculas", "/DADO", true, "/", "dado", nil, false},
		{"args múltiples", ",dado 20 extra", true, ",", "dado", []string{"20", "extra"}, false},
		{"espacios internos", ",dado    8", true, ",", "dado", []string{"8"}, false},
		{"restart coma", ",restart", true, ",", "", nil, true},
		{"restart exclamación con espacios", "  !restart  ", true, "!", "", nil, true},
		{"sin prefijo", "dado 20", false, "", "", nil, false},
		{"vacío", "", false, "", "", nil, false},
		{"solo prefijo", ",", false, "", "", nil, false},
		{"espacio antes del prefijo (como index.js)", " ,dado", false, "", "", nil, false},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			got, ok := ParseCommand(caso.texto, prefixes)
			if ok != caso.ok {
				t.Fatalf("ok=%v, esperaba %v (parsed=%#v)", ok, caso.ok, got)
			}
			if !ok {
				return
			}
			if got.Prefix != caso.prefijo || got.Command != caso.comando || got.Restart != caso.restart {
				t.Fatalf("parsed inesperado: %#v", got)
			}
			if len(got.Args) != len(caso.args) {
				t.Fatalf("args=%#v, esperaba %#v", got.Args, caso.args)
			}
			for i := range caso.args {
				if got.Args[i] != caso.args[i] {
					t.Fatalf("args=%#v, esperaba %#v", got.Args, caso.args)
				}
			}
		})
	}
}

func TestParseCommandPrefijosPersonalizados(t *testing.T) {
	got, ok := ParseCommand("#dado", []string{"#"})
	if !ok || got.Prefix != "#" || got.Command != "dado" {
		t.Fatalf("prefijo personalizado no reconocido: %#v ok=%v", got, ok)
	}

	_, ok = ParseCommand(",dado", []string{"#"})
	if ok {
		t.Fatal("un prefijo no configurado no debe enrutar")
	}
}

func TestExtractText(t *testing.T) {
	casos := []struct {
		nombre string
		msg    *waE2E.Message
		want   string
	}{
		{"conversación", &waE2E.Message{Conversation: proto.String(",dado")}, ",dado"},
		{"texto extendido", &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String("!moneda")}}, "!moneda"},
		{"caption imagen", &waE2E.Message{ImageMessage: &waE2E.ImageMessage{Caption: proto.String("/ping")}}, "/ping"},
		{"caption video", &waE2E.Message{VideoMessage: &waE2E.VideoMessage{Caption: proto.String(",ayuda")}}, ",ayuda"},
		{"caption documento", &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{Caption: proto.String(",lista")}}, ",lista"},
		{"sin texto", &waE2E.Message{ImageMessage: &waE2E.ImageMessage{}}, ""},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			if got := ExtractText(caso.msg); got != caso.want {
				t.Fatalf("ExtractText=%q, esperaba %q", got, caso.want)
			}
		})
	}

	if got := ExtractText(nil); got != "" {
		t.Fatalf("ExtractText(nil)=%q", got)
	}
}

func TestRegisterYLookup(t *testing.T) {
	r := NewRouter(nil)
	addon := &fakeAddon{cmds: []string{"Dado", " moneda "}}
	r.Register(addon)

	if got := r.Commands(); len(got) != 2 {
		t.Fatalf("comandos registrados inesperados: %#v", got)
	}
	if _, ok := r.Lookup("dado"); !ok {
		t.Fatal("dado debe estar registrado en minúsculas")
	}
	if _, ok := r.Lookup("moneda"); !ok {
		t.Fatal("moneda debe estar registrada sin espacios")
	}
	if _, ok := r.Lookup("otro"); ok {
		t.Fatal("otro no debería existir")
	}
}

func TestRegistroDuplicadoGanaElUltimo(t *testing.T) {
	r := NewRouter(nil)
	primero := &fakeAddon{cmds: []string{"eco"}}
	segundo := &fakeAddon{cmds: []string{"eco"}}
	r.Register(primero)
	r.Register(segundo)

	if _, err := r.Lookup("eco"); !err {
		t.Fatal("eco debe existir")
	}
	if err := r.Dispatch(&Context{Command: "eco"}); err != nil {
		t.Fatalf("Dispatch devolvió error: %v", err)
	}
	segundo.waitCalls(t, 1)
	if llamadas, _ := primero.stats(); llamadas != 0 {
		t.Fatalf("el primer addon no debió ejecutarse: %d", llamadas)
	}
}

func TestDispatchDesconocido(t *testing.T) {
	r := NewRouter(nil)
	err := r.Dispatch(&Context{Command: "nada"})
	if !errors.Is(err, ErrUnknownCommand) {
		t.Fatalf("esperaba ErrUnknownCommand, obtuve %v", err)
	}
}

func TestDispatchHandleNoBloqueaNiPropagaError(t *testing.T) {
	r := NewRouter(nil)
	addon := &fakeAddon{cmds: []string{"falla"}, err: errors.New("boom")}
	r.Register(addon)

	reacciones := make(chan string, 1)
	ctx := &Context{Command: "falla", ReactHook: func(e string) error {
		reacciones <- e
		return nil
	}}
	if err := r.Dispatch(ctx); err != nil {
		t.Fatalf("Dispatch no debe propagar errores del addon: %v", err)
	}
	addon.waitCalls(t, 1)
	select {
	case emoji := <-reacciones:
		if emoji != "❌" {
			t.Fatalf("reacción=%q, esperaba ❌", emoji)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("el error del addon debió reaccionar con ❌")
	}
}

func TestProcessMessageEnrutaYAlimentaStore(t *testing.T) {
	dir := t.TempDir()
	st := store.New(filepath.Join(dir, "baileys_store_cache.json"))
	prefixes := []string{","}
	r := NewRouter(func() []string { return prefixes })
	r.Store = st

	addon := &fakeAddon{cmds: []string{"dado"}}
	r.Register(addon)

	msg := &events.Message{
		Info: types.MessageInfo{
			MessageSource: types.MessageSource{
				Chat:   types.NewJID("120363000000000000", types.GroupServer),
				Sender: types.NewJID("58412345678", types.DefaultUserServer),
			},
			PushName: "Luis",
			ID:       "ABC123",
		},
		Message: &waE2E.Message{Conversation: proto.String(",dado 20")},
	}
	r.ProcessMessage(msg)

	addon.waitCalls(t, 1)
	calls, got := addon.stats()
	if calls != 1 {
		t.Fatalf("el addon debió ejecutarse una vez, se ejecutó %d", calls)
	}
	if got.Command != "dado" || got.Prefix != "," || len(got.Args) != 1 || got.Args[0] != "20" {
		t.Fatalf("contexto inesperado: %#v", got)
	}
	if got.RawText != ",dado 20" {
		t.Fatalf("RawText inesperado: %q", got.RawText)
	}
	if got := st.Notify("58412345678@s.whatsapp.net"); got != "Luis" {
		t.Fatalf("pushName no guardado, notify=%q", got)
	}
}

func TestProcessMessageIgnoraSinTexto(t *testing.T) {
	r := NewRouter(nil)
	addon := &fakeAddon{cmds: []string{"dado"}}
	r.Register(addon)

	r.ProcessMessage(&events.Message{Message: &waE2E.Message{ImageMessage: &waE2E.ImageMessage{}}})
	r.ProcessMessage(nil)
	r.ProcessMessage(&events.Message{})
	if calls, _ := addon.stats(); calls != 0 {
		t.Fatalf("no debió ejecutarse, se ejecutó %d veces", calls)
	}
}

func TestProcessMessageRestart(t *testing.T) {
	r := NewRouter(func() []string { return []string{",", "!", "/"} })
	addon := &fakeAddon{cmds: []string{"dado"}}
	r.Register(addon)

	var salida int
	r.Exit = func(code int) { salida = code }

	r.ProcessMessage(&events.Message{
		Info:    types.MessageInfo{MessageSource: types.MessageSource{Chat: types.NewJID("1", types.DefaultUserServer)}},
		Message: &waE2E.Message{Conversation: proto.String("  !restart ")},
	})

	if salida != 1 {
		t.Fatalf("esperaba Exit(1), obtuve %d", salida)
	}
	if calls, _ := addon.stats(); calls != 0 {
		t.Fatal("restart no debe llegar al addon")
	}
}

func TestPrefijosDinamicos(t *testing.T) {
	actuales := []string{","}
	r := NewRouter(func() []string { return actuales })
	addon := &fakeAddon{cmds: []string{"dado"}}
	r.Register(addon)

	nuevo := &events.Message{Message: &waE2E.Message{Conversation: proto.String("#dado")}}
	r.ProcessMessage(nuevo)
	if calls, _ := addon.stats(); calls != 0 {
		t.Fatal("# no está configurado todavía")
	}

	actuales = []string{"#"}
	r.ProcessMessage(nuevo)
	addon.waitCalls(t, 1)
	if calls, _ := addon.stats(); calls != 1 {
		t.Fatal("tras cambiar los prefijos, #dado debe enrutar")
	}
}

func TestRegisterBackgroundSeEjecuta(t *testing.T) {
	r := NewRouter(nil)
	var ejecutado bool
	r.RegisterBackground("prueba", func(_ *whatsmeow.Client, _ *store.Store) error {
		ejecutado = true
		return nil
	})
	if err := r.StartBackgrounds(nil, store.New(filepath.Join(t.TempDir(), "c.json"))); err != nil {
		t.Fatalf("StartBackgrounds error: %v", err)
	}
	if !ejecutado {
		t.Fatal("el proceso en segundo plano no se ejecutó")
	}
}

func TestRegisterBackgroundAceptaAddonConInit(t *testing.T) {
	r := NewRouter(nil)
	addon := &initAddon{}
	r.Register(addon)

	if err := r.StartBackgrounds(nil, store.New(filepath.Join(t.TempDir(), "c.json"))); err != nil {
		t.Fatalf("StartBackgrounds error: %v", err)
	}
	if !addon.iniciado {
		t.Fatal("Init del BackgroundAddon no se ejecutó")
	}

	// Registrar de nuevo no debe repetir el Init.
	r.Register(addon)
	if err := r.StartBackgrounds(nil, nil); err != nil {
		t.Fatalf("StartBackgrounds error: %v", err)
	}
	if addon.veces != 1 {
		t.Fatalf("Init se ejecutó %d veces, esperaba 1", addon.veces)
	}
}

type initAddon struct {
	iniciado bool
	veces    int
}

func (i *initAddon) Commands() []string    { return []string{"initdemo"} }
func (i *initAddon) Handle(*Context) error { return nil }
func (i *initAddon) Init(*whatsmeow.Client, *store.Store) error {
	i.iniciado = true
	i.veces++
	return nil
}

func TestNormalizeCommand(t *testing.T) {
	if got := NormalizeCommand("  DADO "); got != "dado" {
		t.Fatalf("NormalizeCommand=%q", got)
	}
	if got := NormalizeCommand(""); got != "" {
		t.Fatalf("NormalizeCommand vacío=%q", got)
	}
}

func TestTextMessageHelper(t *testing.T) {
	msg := TextMessage("hola")
	if msg.GetConversation() != "hola" {
		t.Fatalf("TextMessage inesperado: %v", msg)
	}
	if !strings.Contains(msg.String(), "hola") {
		t.Fatal("el mensaje debe contener el texto")
	}
}

type funcAddon struct {
	cmds []string
	run  func(*Context) error
}

func (f *funcAddon) Commands() []string        { return f.cmds }
func (f *funcAddon) Handle(ctx *Context) error { return f.run(ctx) }

type heavyFuncAddon struct{ funcAddon }

func (h *heavyFuncAddon) IsHeavy() bool { return true }

type signalBuffer struct {
	mu     sync.Mutex
	buf    bytes.Buffer
	signal chan struct{}
}

func (b *signalBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	n, err := b.buf.Write(p)
	b.mu.Unlock()
	select {
	case b.signal <- struct{}{}:
	default:
	}
	return n, err
}

func (b *signalBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestDispatchHeavyNoBloqueaLigero(t *testing.T) {
	r := NewRouter(nil)

	entroPesado := make(chan struct{})
	liberar := make(chan struct{})
	pesado := &heavyFuncAddon{funcAddon: funcAddon{cmds: []string{"pesado"}, run: func(*Context) error {
		close(entroPesado)
		<-liberar
		return nil
	}}}
	ligeroTermino := make(chan struct{})
	ligero := &funcAddon{cmds: []string{"ping"}, run: func(*Context) error {
		close(ligeroTermino)
		return nil
	}}
	r.Register(pesado)
	r.Register(ligero)

	if _, ok := any(ligero).(HeavyAddon); ok {
		t.Fatal("un comando ligero no debe implementar HeavyAddon")
	}
	if err := r.Dispatch(&Context{Command: "pesado"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-entroPesado:
	case <-time.After(3 * time.Second):
		t.Fatal("el comando pesado no arrancó")
	}

	if err := r.Dispatch(&Context{Command: "ping"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ligeroTermino:
	case <-time.After(3 * time.Second):
		t.Fatal("un comando ligero quedó bloqueado por el pesado")
	}
	close(liberar)
}

func TestDispatchHeavyExclusionMutua(t *testing.T) {
	t.Setenv("BOT_HEAVY_CONCURRENCY", "1")
	r := NewRouter(nil)

	var mu sync.Mutex
	actual, maximo := 0, 0
	entro := make(chan struct{}, 2)
	liberar := make(chan struct{})
	pesado := &heavyFuncAddon{funcAddon: funcAddon{cmds: []string{"pesado"}, run: func(*Context) error {
		mu.Lock()
		actual++
		if actual > maximo {
			maximo = actual
		}
		mu.Unlock()
		entro <- struct{}{}
		<-liberar
		mu.Lock()
		actual--
		mu.Unlock()
		return nil
	}}}
	r.Register(pesado)

	reacciones := make(chan string, 4)
	nuevoCtx := func() *Context {
		return &Context{Command: "pesado", ReactHook: func(e string) error {
			reacciones <- e
			return nil
		}}
	}
	if err := r.Dispatch(nuevoCtx()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-entro:
	case <-time.After(3 * time.Second):
		t.Fatal("el primer pesado no arrancó")
	}

	if err := r.Dispatch(nuevoCtx()); err != nil {
		t.Fatal(err)
	}
	select {
	case emoji := <-reacciones:
		if emoji != "🕒" {
			t.Fatalf("reacción=%q, esperaba 🕒 para el comando en cola", emoji)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("el segundo pesado debía avisar de que está en cola")
	}
	select {
	case <-entro:
		t.Fatal("los dos comandos pesados corrieron a la vez")
	case <-time.After(50 * time.Millisecond):
	}

	close(liberar)
	select {
	case <-entro:
	case <-time.After(3 * time.Second):
		t.Fatal("el segundo pesado no tomó el turno")
	}
	mu.Lock()
	pico := maximo
	mu.Unlock()
	if pico != 1 {
		t.Fatalf("concurrencia máxima=%d, esperaba estrictamente 1", pico)
	}
}

func TestDispatchRecuperaPanic(t *testing.T) {
	r := NewRouter(nil)
	out := &signalBuffer{signal: make(chan struct{}, 1)}
	r.SetLogger(slog.New(slog.NewJSONHandler(out, nil)))

	p := &funcAddon{cmds: []string{"panico"}, run: func(*Context) error {
		panic("boom")
	}}
	r.Register(p)

	reacciones := make(chan string, 1)
	ctx := &Context{Command: "panico", ReactHook: func(e string) error {
		reacciones <- e
		return nil
	}}
	if err := r.Dispatch(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case emoji := <-reacciones:
		if emoji != "❌" {
			t.Fatalf("reacción=%q, esperaba ❌", emoji)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("el panic debió reaccionar con ❌")
	}
	select {
	case <-out.signal:
	case <-time.After(3 * time.Second):
		t.Fatal("el panic debió registrarse con slog.Error")
	}
	logged := out.String()
	for _, want := range []string{"panic en addon", "boom", "goroutine"} {
		if !strings.Contains(logged, want) {
			t.Fatalf("el log no contiene %q: %s", want, logged)
		}
	}
}
