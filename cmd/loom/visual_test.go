package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Pastranauwu/loom/internal/executor"
	"github.com/Pastranauwu/loom/internal/loop"
	"github.com/Pastranauwu/loom/internal/task"
)

func TestParseVisual(t *testing.T) {
	cumple, cambios, _, ok := parseVisual("Miré las capturas.\n```json\n{\"cumple\": false, \"cambios\": [\"el fondo es plano\"]}\n```")
	if !ok || cumple || len(cambios) != 1 {
		t.Fatalf("%v %v %v", cumple, cambios, ok)
	}
	if _, _, _, ok := parseVisual("no pude abrir las imágenes"); ok {
		t.Error("sin JSON no hay veredicto")
	}
}

func TestVeImagenes(t *testing.T) {
	for modelo, quiero := range map[string]bool{
		"claude-sonnet-5-5":             true,
		"gpt-5":                         true,
		"deepseek/deepseek-flash":       false,
		"openrouter/anthropic/claude-x": true,
		"google/gemini-3-pro":           true,
		"opencode/qwen3-coder-free":     false,
	} {
		if got := veImagenes(modelo, "claude"); got != quiero {
			t.Errorf("veImagenes(%q) = %v, quiero %v", modelo, got, quiero)
		}
	}
	if veImagenes("", "opencode") {
		t.Error("opencode sin modelo no garantiza visión")
	}
}

// La crítica va a la raíz de la cadena de interfaz: ahí viven paleta y
// componentes. Una pantalla que depende de ella no es la de diseño.
func TestTareaDeDisenoEsLaRaizDeLaInterfaz(t *testing.T) {
	pantalla := task.Task{ID: "T-002", DependeDe: []string{"T-001"}}
	diseno := task.Task{ID: "T-001", DependeDe: []string{"T-000"}} // T-000 no es de interfaz
	if got := tareaDeDiseno([]task.Task{pantalla, diseno}); got.ID != "T-001" {
		t.Errorf("tareaDeDiseno = %s, quiero T-001", got.ID)
	}
}

// La reapertura visual deja la crítica y la marca (tope de una vez) y no
// toca listo_cuando: lo que se pide es que se vea.
func TestConCriticaVisualMarcaYNoTocaListoCuando(t *testing.T) {
	x := conCriticaVisual(task.Task{ListoCuando: "go test ./...", Notas: "reglas"}, "más contraste")
	if x.ListoCuando != "go test ./..." {
		t.Errorf("listo_cuando cambió: %q", x.ListoCuando)
	}
	if !strings.Contains(x.Notas, marcaVisual) || !strings.Contains(x.Notas, "más contraste") || !strings.HasPrefix(x.Notas, "reglas") {
		t.Errorf("notas sin crítica o sin marca: %q", x.Notas)
	}
}

// Si todas las rutas salieron iguales (redirigen al login) y ningún flujo
// dejó capturas, no hay pantalla que juzgar: es el entorno, no el agente.
func TestSoloLoginSaltaLaRevisionVisual(t *testing.T) {
	login := []string{"v/01-login-celular.png", "v/01-login-escritorio.png"}
	rep := []string{"02-tablero-celular.png", "02-tablero-escritorio.png"}
	if !soloLogin(append([]string{"v/00-muestra-celular.png"}, login...), rep) {
		t.Error("solo quedó el login: no se revisa")
	}
	if soloLogin(append(login, "v/flujos/01-tablero.png"), rep) {
		t.Error("un flujo llegó a su pantalla: se revisa")
	}
	if soloLogin(login, nil) {
		t.Error("sin repetidas no hay señal de redirección")
	}
}

func TestTerminalCiega(t *testing.T) {
	dir := t.TempDir()
	escribir := func(nombre, texto string) string {
		f := filepath.Join(dir, nombre)
		if err := os.WriteFile(f, []byte(texto), 0o644); err != nil {
			t.Fatal(err)
		}
		return f
	}
	blancas := []string{escribir("00-inicio-80x24.txt", "  \n"), escribir("00-inicio-120x40.txt", "")}
	if !terminalCiega(blancas) {
		t.Error("todo en blanco debe ser ciega")
	}
	soloInicio := []string{escribir("00-inicio-80x24.txt", "vacío"), escribir("00-inicio-120x40.txt", "vacío ancho")}
	if terminalCiega(soloInicio) {
		t.Error("solo la inicial, con texto, se juzga")
	}
	iguales := append(soloInicio, escribir("01-Tab-80x24.txt", "vacío"), escribir("01-Tab-120x40.txt", "vacío ancho"))
	if !terminalCiega(iguales) {
		t.Error("rutas iguales a la inicial en cada tamaño deben ser ciega")
	}
	distinta := append(soloInicio, escribir("01-Tab-80x24.txt", "otra"), escribir("01-Tab-120x40.txt", "vacío ancho"))
	if terminalCiega(distinta) {
		t.Error("una ruta que llegó a otra pantalla se juzga")
	}
}

func TestParseVisualCiego(t *testing.T) {
	cumple, cambios, ciego, ok := parseVisual(`{"complies": true, "unverifiable": true, "changes": ["cargar datos"]}`)
	if !ok || !cumple || !ciego || len(cambios) != 1 {
		t.Fatalf("cumple=%v ciego=%v ok=%v cambios=%v", cumple, ciego, ok, cambios)
	}
}

func TestGastoVisualSuma(t *testing.T) {
	dir := t.TempDir()
	anotarGastoVisual(dir, loop.Tokens{Entrada: 10, Salida: 2, CostoUSD: 0.01})
	anotarGastoVisual(dir, loop.Tokens{})
	anotarGastoVisual(dir, loop.Tokens{Entrada: 5, CostoUSD: 0.02})
	g, ok := gastoVisual(filepath.Join(dir, "gasto.jsonl"))
	if !ok || g.Intentos != 2 || g.Entrada != 15 || g.Salida != 2 || g.CostoUSD < 0.029 {
		t.Fatalf("gasto %+v", g)
	}
	if _, ok := gastoVisual(filepath.Join(dir, "no")); ok {
		t.Fatal("sin archivo no hay fila")
	}
}

type visualFalso struct {
	executor.Executor
	texto string
	err   error
}

func (v visualFalso) Run(context.Context, executor.Request) (executor.Result, error) {
	return executor.Result{Text: v.texto}, v.err
}

// Sin juicio no es conforme: la entrega decía que la pantalla estaba bien
// cuando nadie la había visto.
func TestJuzgarSeparaSinJuicioDeConforme(t *testing.T) {
	foto := []string{"x/a.png"}
	for nombre, c := range map[string]struct {
		fotos  []string
		ex     visualFalso
		quiero veredictoVisual
	}{
		"sin capturas":       {nil, visualFalso{texto: `{"complies": true}`}, visualSinJuicio},
		"ejecutor caído":     {foto, visualFalso{err: errors.New("sin saldo")}, visualSinJuicio},
		"respuesta ilegible": {foto, visualFalso{texto: "no pude"}, visualSinJuicio},
		"no llegó a lo pedido": {foto, visualFalso{texto: `{"complies": false, "unverifiable": true, "changes": ["x"]}`},
			visualSinJuicio},
		"conforme":    {foto, visualFalso{texto: `{"complies": true}`}, visualConforme},
		"con cambios": {foto, visualFalso{texto: `{"complies": false, "changes": ["x"]}`}, visualConCambios},
	} {
		rv := &revisorVisual{ex: c.ex}
		if v, _, _ := rv.juzgar(context.Background(), "", c.fotos, "algo"); v != c.quiero {
			t.Errorf("%s: veredicto = %v, quiero %v", nombre, v, c.quiero)
		}
	}
}

// Un revisor caído (sin saldo) no deja la pantalla sin juzgar si hay otro
// peso que vea imágenes: reintenta una vez con él.
func TestJuzgarReintentaConRespaldo(t *testing.T) {
	rv := &revisorVisual{ex: visualFalso{err: errors.New("sin saldo")}, modelo: "a",
		respaldo: visualFalso{texto: `{"complies": true}`}, modeloRespaldo: "b"}
	if v, _, _ := rv.juzgar(context.Background(), "", []string{"x/a.png"}, "algo"); v != visualConforme {
		t.Fatalf("veredicto = %v, quiero conforme con el respaldo", v)
	}
	if rv.modelo != "b" || rv.respaldo != nil {
		t.Fatalf("modelo = %q, respaldo = %v: el respaldo se usa una vez", rv.modelo, rv.respaldo)
	}
}

// Sin juicio tiene que verse: el veredicto queda escrito con su motivo y el
// aviso lo repite; conforme no avisa y un veredicto de otra corrida tampoco.
func TestAvisoJuicio(t *testing.T) {
	root := t.TempDir()
	salida := filepath.Join(loop.RunsDir(root), "_visual")
	if err := os.MkdirAll(salida, 0o755); err != nil {
		t.Fatal(err)
	}
	guardarJuicio(salida, visualSinJuicio, "· sin saldo", "")
	if a := avisoJuicio(root, time.Time{}); !strings.Contains(a, "sin saldo") {
		t.Fatalf("aviso = %q, quiero el motivo", a)
	}
	if a := avisoJuicio(root, time.Now().Add(time.Hour)); a != "" {
		t.Fatalf("veredicto viejo avisó: %q", a)
	}
	guardarJuicio(salida, visualConforme, "", "")
	if a := avisoJuicio(root, time.Time{}); a != "" {
		t.Fatalf("conforme avisó: %q", a)
	}
}
