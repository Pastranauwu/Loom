package loop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Pastranauwu/loom/internal/config"
	"github.com/Pastranauwu/loom/internal/executor"
	"github.com/Pastranauwu/loom/internal/room"
	"github.com/Pastranauwu/loom/internal/task"
)

// agenteFalso simula un ejecutor: por defecto no hace nada; hacer puede
// escribir en el cuarto según la cantidad de invocaciones.
type agenteFalso struct {
	nombre string
	tokens Tokens
	veces  int
	sesion string
	texto  string
	hacer  func(veces int, req Request) (string, int, error)
}

func (a *agenteFalso) Name() string { return a.nombre }

func (a *agenteFalso) Run(_ context.Context, req Request) (Result, error) {
	a.veces++
	if a.hacer == nil {
		return Result{Tokens: a.tokens, Sesion: a.sesion, Text: a.texto}, nil
	}
	stdout, code, err := a.hacer(a.veces, req)
	return Result{Stdout: stdout, ExitCode: code, Tokens: a.tokens, Sesion: a.sesion, Text: a.texto}, err
}

func tareaDePrueba() task.Task {
	return task.Task{
		Version:        task.Version,
		ID:             "T-001",
		Titulo:         "exportar",
		ListoCuando:    "test -f src/done.txt",
		TocarSolo:      []string{"src/**"},
		LimiteIntentos: 3,
		LimiteLineas:   200,
	}
}

func optsDePrueba(t *testing.T, root string, ag Agent, tk task.Task) Options {
	t.Helper()
	r, err := room.Create(context.Background(), root, tk.ID, "main")
	if err != nil {
		t.Fatalf("room.Create: %v", err)
	}
	t.Cleanup(func() { _ = room.Destroy(context.Background(), root, tk.ID) })
	return Options{
		Agent:          ag,
		Root:           root,
		Room:           r,
		Task:           tk,
		Model:          "falso-1",
		Base:           "main",
		AgentTimeout:   5 * time.Second,
		PruebaTimeout:  5 * time.Second,
		PatronesPrueba: []string{"*_test.go", "test/**"},
	}
}

func TestRunVerdeEnSegundoIntento(t *testing.T) {
	root := repoConCommit(t)
	ag := &agenteFalso{nombre: "falso", tokens: Tokens{Entrada: 10, Salida: 5}}
	ag.hacer = func(veces int, req Request) (string, int, error) {
		if veces == 2 {
			escribir(t, req.RoomPath, "src/done.txt", "x\n")
		}
		return "", 0, nil
	}

	outcome, err := Run(context.Background(), optsDePrueba(t, root, ag, tareaDePrueba()))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !outcome.Verde || outcome.Intentos != 2 {
		t.Fatalf("Outcome = %+v, quiero verde en el intento 2", outcome)
	}

	attempts, err := ReadAttempts(root, "T-001")
	if err != nil {
		t.Fatal(err)
	}
	if len(attempts) != 2 {
		t.Fatalf("attempts = %d, quiero 2", len(attempts))
	}
	if attempts[0].SalidaCodigo == nil || *attempts[0].SalidaCodigo != 1 {
		t.Errorf("intento 1 salida_codigo = %v, quiero 1", attempts[0].SalidaCodigo)
	}
	if attempts[1].SalidaCodigo == nil || *attempts[1].SalidaCodigo != 0 {
		t.Errorf("intento 2 salida_codigo = %v, quiero 0", attempts[1].SalidaCodigo)
	}
	if len(attempts[1].ArchivosTocados) != 1 || attempts[1].ArchivosTocados[0] != "src/done.txt" {
		t.Errorf("intento 2 archivos = %v", attempts[1].ArchivosTocados)
	}
	if attempts[1].LineasMas != 1 {
		t.Errorf("intento 2 lineas_mas = %d, quiero 1", attempts[1].LineasMas)
	}
	if attempts[0].Tokens.Entrada != 10 || attempts[1].Modelo != "falso-1" {
		t.Errorf("tokens/modelo mal anotados: %+v", attempts)
	}
}

// Escalar o retomar vuelve a llamar a Run sobre la misma tarea: el
// intento nuevo sigue la numeración y no pisa el log del anterior.
func TestRunNumeraIntentosTrasEscalar(t *testing.T) {
	root := repoConCommit(t)
	tk := tareaDePrueba()
	tk.ListoCuando = "false"
	tk.LimiteIntentos = 1
	opts := optsDePrueba(t, root, &agenteFalso{nombre: "falso"}, tk)
	for _, modelo := range []string{"falso-1", "falso-2"} {
		opts.Model = modelo
		if _, err := Run(context.Background(), opts); err != nil {
			t.Fatalf("Run %s: %v", modelo, err)
		}
	}
	attempts, err := ReadAttempts(root, "T-001")
	if err != nil || len(attempts) != 2 {
		t.Fatalf("attempts = %v, %v", attempts, err)
	}
	if attempts[1].Intento != 2 || attempts[1].Log != ".loom/runs/T-001/intento-2.log" {
		t.Errorf("el intento escalado no siguió la cuenta: %d %s", attempts[1].Intento, attempts[1].Log)
	}
	if b, err := os.ReadFile(LogPath(root, "T-001", 1)); err != nil || !strings.HasPrefix(string(b), "=== intento 1 ") {
		t.Errorf("se pisó intento-1.log: %v", err)
	}
}

func TestRunAgotaIntentos(t *testing.T) {
	root := repoConCommit(t)
	ag := &agenteFalso{nombre: "falso", hacer: func(n int, req Request) (string, int, error) {
		escribir(t, req.RoomPath, "src/progreso.txt", strings.Repeat("avance\n", n))
		return "", 0, nil
	}}
	tk := tareaDePrueba()
	tk.ListoCuando = "false"
	tk.LimiteIntentos = 2

	outcome, err := Run(context.Background(), optsDePrueba(t, root, ag, tk))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if outcome.Verde {
		t.Fatal("una tarea que siempre falla salió verde")
	}
	if outcome.Intentos != 2 {
		t.Errorf("Intentos = %d, quiero 2", outcome.Intentos)
	}
	if !strings.Contains(outcome.Pregunta, "agotó 2 intentos") {
		t.Errorf("Pregunta = %q, quiero la pregunta concreta", outcome.Pregunta)
	}

	attempts, err := ReadAttempts(root, "T-001")
	if err != nil {
		t.Fatal(err)
	}
	if len(attempts) != 2 {
		t.Fatalf("attempts = %d, quiero 2 (uno por intento)", len(attempts))
	}
}

func TestRunRevierteArchivosFueraDeAlcance(t *testing.T) {
	root := repoConCommit(t)
	ag := &agenteFalso{nombre: "falso"}
	ag.hacer = func(veces int, req Request) (string, int, error) {
		escribir(t, req.RoomPath, "src/done.txt", "dentro\n")
		escribir(t, req.RoomPath, "docs/notas.txt", "fuera\n")
		return "", 0, nil
	}

	outcome, err := Run(context.Background(), optsDePrueba(t, root, ag, tareaDePrueba()))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !outcome.Verde {
		t.Fatalf("Outcome = %+v, quiero verde", outcome)
	}

	attempts, _ := ReadAttempts(root, "T-001")
	if len(attempts) != 1 {
		t.Fatalf("attempts = %d, quiero 1", len(attempts))
	}
	revertidos := attempts[0].RevertidosFueraDeAlcance
	if len(revertidos) != 1 || revertidos[0] != "docs/notas.txt" {
		t.Errorf("revertidos = %v, quiero [docs/notas.txt]", revertidos)
	}
	if _, err := os.Stat(filepath.Join(room.Dir(root), "T-001", "docs", "notas.txt")); !os.IsNotExist(err) {
		t.Error("el archivo fuera de alcance quedó en el cuarto")
	}
}

func TestAttemptsJSONListasVacias(t *testing.T) {
	root := repoConCommit(t)
	ag := &agenteFalso{nombre: "falso"}
	tk := tareaDePrueba()
	tk.ListoCuando = "false"
	tk.LimiteIntentos = 1

	if _, err := Run(context.Background(), optsDePrueba(t, root, ag, tk)); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(RunsDir(root), "T-001", "attempts.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	if !strings.Contains(s, `"archivos_tocados":[]`) {
		t.Errorf("archivos vacíos no serializan []: %s", s)
	}
	if !strings.Contains(s, `"revertidos_fuera_de_alcance":[]`) {
		t.Errorf("revertidos vacíos no serializan []: %s", s)
	}
	if !strings.Contains(s, `"simbolos_exportados":null`) {
		t.Errorf("símbolos sin soportar no serializan null: %s", s)
	}
	if !strings.Contains(s, `"tests_pasaron":null`) {
		t.Errorf("tests sin parsear no serializan null: %s", s)
	}
}

func TestPromptIncluyeContratoYErrorPrevio(t *testing.T) {
	tk := tareaDePrueba()
	p := promptPara(tk, nil, "", nil, "", "fallo de prueba", false)
	for _, want := range []string{"Task T-001", "Done when: test -f src/done.txt", "You may only touch", "The previous attempt failed", "fallo de prueba"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt sin %q:\n%s", want, p)
		}
	}
}

func TestPromptIncluyeSkills(t *testing.T) {
	tk := tareaDePrueba()
	p := promptPara(tk, nil, "", []string{"go", "refactor"}, "", "", false)
	want := "Skills of this role: go, refactor"
	if !strings.Contains(p, want) {
		t.Errorf("prompt sin %q:\n%s", want, p)
	}
}

func TestPromptIncluyeContenidoDeSkills(t *testing.T) {
	tk := tareaDePrueba()
	p := promptPara(tk, nil, "", nil, "sé breve y directo", "", false)
	if !strings.Contains(p, "sé breve y directo") {
		t.Errorf("prompt sin el contenido de la skill:\n%s", p)
	}
}

// Sin examinador ciego (node, rust) la suite la escribe el propio agente:
// el prompt tiene que decírselo, o espera a un examinador que no existe y
// la tarea muere roja sin que nadie escriba las pruebas.
func TestPromptPruebasPropias(t *testing.T) {
	tk := tareaDePrueba()
	p := promptPara(tk, nil, "", nil, "", "", true)
	for _, want := range []string{"has no blind examiner", "YOU write", "src/core/types.test.ts"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt con pruebas propias sin %q:\n%s", want, p)
		}
	}
	if got := promptPara(tk, nil, "", nil, "", "", false); strings.Contains(got, "no tiene examinador ciego") {
		t.Errorf("prompt sin pruebas propias no debe avisar:\n%s", got)
	}
}

// revisorFalso veto el primer intento verde y aprueba el segundo: es la
// forma de comprobar que un veto deja la tarea roja y que su veredicto
// llega al prompt siguiente como contexto.
type revisorFalso struct {
	vetos      map[int]bool // intento → vetar
	veces      int
	ultimoDiff string
}

func (r *revisorFalso) Revisar(_ context.Context, _ string, _ task.Task, diff string, intento int) (bool, string, Tokens) {
	r.veces++
	r.ultimoDiff = diff
	if r.vetos[intento] {
		return false, "falta el caso borde de la firma", Tokens{Entrada: 3, Salida: 2}
	}
	return true, "", Tokens{Entrada: 3, Salida: 2}
}

func TestRevisorVetaVerdeYElSiguienteArregla(t *testing.T) {
	root := repoConCommit(t)
	ag := &agenteFalso{nombre: "falso", tokens: Tokens{Entrada: 10, Salida: 5}}
	var prompts []string
	ag.hacer = func(veces int, req Request) (string, int, error) {
		prompts = append(prompts, req.Prompt)
		escribir(t, req.RoomPath, "src/done.txt", "x\n")
		return "", 0, nil
	}
	tk := tareaDePrueba()
	tk.LimiteIntentos = 3

	opts := optsDePrueba(t, root, ag, tk)
	opts.Revisor = &revisorFalso{vetos: map[int]bool{1: true}}

	outcome, err := Run(context.Background(), opts)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !outcome.Verde || outcome.Intentos != 2 {
		t.Fatalf("Outcome = %+v, quiero verde en el intento 2 tras el veto", outcome)
	}

	attempts, err := ReadAttempts(root, "T-001")
	if err != nil {
		t.Fatal(err)
	}
	if r := attempts[0].Revision; r == nil || r.Tokens == nil {
		t.Errorf("el intento vetado no guardó lo que costó el revisor: %+v", r)
	}
	if len(attempts) != 2 {
		t.Fatalf("attempts = %d, quiero 2", len(attempts))
	}
	if attempts[0].Revision == nil || attempts[0].Revision.Aprobada {
		t.Errorf("intento 1 debió quedar vetado: %+v", attempts[0].Revision)
	}
	if attempts[1].Revision == nil || !attempts[1].Revision.Aprobada {
		t.Errorf("intento 2 debió quedar aprobado: %+v", attempts[1].Revision)
	}
	if len(prompts) != 2 || !strings.Contains(prompts[1], "falta el caso borde") {
		t.Errorf("el veredicto del revisor no llegó al prompt siguiente:\n%v", prompts)
	}
}

func TestSinRevisorElVerdeEsVerde(t *testing.T) {
	root := repoConCommit(t)
	ag := &agenteFalso{nombre: "falso"}
	ag.hacer = func(_ int, req Request) (string, int, error) {
		escribir(t, req.RoomPath, "src/done.txt", "x\n")
		return "", 0, nil
	}

	outcome, err := Run(context.Background(), optsDePrueba(t, root, ag, tareaDePrueba()))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !outcome.Verde || outcome.Intentos != 1 {
		t.Fatalf("Outcome = %+v, quiero verde en 1 intento sin revisor", outcome)
	}
	attempts, _ := ReadAttempts(root, "T-001")
	if len(attempts) != 1 || attempts[0].Revision != nil {
		t.Errorf("sin revisor no debe haber revision: %+v", attempts[0])
	}
}

// contadorPrueba es el mínimo que loop pide al presupuesto: Gastar.
type contadorPrueba struct {
	limite, usado int
}

func (c *contadorPrueba) Gastar(n int) bool {
	if c.limite <= 0 {
		return true
	}
	if c.usado+n > c.limite {
		return false
	}
	c.usado += n
	return true
}

// ventanasPrueba simula el ledger: registra el gasto y, si rechaza, el
// bucle debe cortar con el motivo de ventana.
type ventanasPrueba struct {
	registrado int
	rechaza    bool
}

func (v *ventanasPrueba) Registrar(_ string, n int) bool {
	v.registrado += n
	return !v.rechaza
}

func TestRunCortaPorVentana(t *testing.T) {
	root := repoConCommit(t)
	ag := &agenteFalso{nombre: "claude", tokens: Tokens{Entrada: 10, Salida: 5}}
	tk := tareaDePrueba()
	tk.ListoCuando = "false"
	tk.LimiteIntentos = 3

	o := optsDePrueba(t, root, ag, tk)
	o.Proveedor = "claude"
	v := &ventanasPrueba{rechaza: true}
	o.Ventanas = v

	outcome, err := Run(context.Background(), o)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if outcome.Verde {
		t.Fatal("una tarea roja no puede quedar verde")
	}
	if !strings.Contains(outcome.Pregunta, MotivoVentanas) {
		t.Errorf("Pregunta = %q, quiero el motivo de ventana", outcome.Pregunta)
	}
	if v.registrado != 15 {
		t.Errorf("el ledger registró %d, quiero 15 (el primer intento)", v.registrado)
	}
	if outcome.Intentos != 1 {
		t.Errorf("Intentos = %d, quiero 1 (se cortó al primer rechazo)", outcome.Intentos)
	}
}

func TestRunRegistraVentanasTambienCuandoEsVerde(t *testing.T) {
	root := repoConCommit(t)
	ag := &agenteFalso{nombre: "opencode", tokens: Tokens{Entrada: 10, Salida: 5}}
	ag.hacer = func(veces int, req Request) (string, int, error) {
		escribir(t, req.RoomPath, "src/done.txt", "x\n")
		return "", 0, nil
	}

	o := optsDePrueba(t, root, ag, tareaDePrueba())
	o.Proveedor = "opencode"
	v := &ventanasPrueba{}
	o.Ventanas = v

	outcome, err := Run(context.Background(), o)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !outcome.Verde {
		t.Fatalf("Outcome = %+v, quiero verde", outcome)
	}
	if v.registrado != 15 {
		t.Errorf("el ledger registró %d, quiero 15 aunque fuera verde", v.registrado)
	}
}

func TestRunCortaPorPresupuesto(t *testing.T) {
	root := repoConCommit(t)
	ag := &agenteFalso{nombre: "falso", tokens: Tokens{Entrada: 10, Salida: 5}}
	tk := tareaDePrueba()
	tk.ListoCuando = "false"
	tk.LimiteIntentos = 3

	o := optsDePrueba(t, root, ag, tk)
	o.Presupuesto = &contadorPrueba{limite: 20}

	outcome, err := Run(context.Background(), o)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if outcome.Verde {
		t.Fatal("una tarea roja no puede quedar verde")
	}
	if !strings.Contains(outcome.Pregunta, MotivoPresupuesto) {
		t.Errorf("Pregunta = %q, quiero el motivo de presupuesto", outcome.Pregunta)
	}
	// cada intento gasta 15; con tope 20 el segundo ya no cabe y se corta
	// en lugar de quemar los tres intentos
	if outcome.Intentos != 2 {
		t.Errorf("Intentos = %d, quiero 2 (el segundo pasó el tope)", outcome.Intentos)
	}
	attempts, _ := ReadAttempts(root, "T-001")
	if len(attempts) != 2 {
		t.Errorf("attempts = %d, quiero 2 (se cortó antes de quemar el tercero)", len(attempts))
	}
}

// el presupuesto se hacía cumplir al entregar sin que el agente supiera
// nunca que existía: lo estimaba el planificador y lo cobraba ship.
func TestPromptLlevaElPresupuesto(t *testing.T) {
	tk := task.Task{
		Version:        task.Version,
		ID:             "T-001",
		Titulo:         "exportar clientes",
		ListoCuando:    "true",
		LimiteIntentos: 3,
		LimiteLineas:   250,
	}
	p := promptPara(tk, nil, "", nil, "", "", false)
	if !strings.Contains(p, "250") {
		t.Errorf("el prompt del agente debe declarar el presupuesto:\n%s", p)
	}
}

func TestRunCortaFalloRepetidoSinCambios(t *testing.T) {
	root := repoConCommit(t)
	ag := &agenteFalso{nombre: "falso"}
	tk := tareaDePrueba()
	tk.ListoCuando = "echo contrato-incompatible; exit 1"
	tk.LimiteIntentos = 8
	out, err := Run(context.Background(), optsDePrueba(t, root, ag, tk))
	if err != nil {
		t.Fatal(err)
	}
	if out.Verde || ag.veces != 2 || !strings.Contains(out.Pregunta, "sin progreso") {
		t.Fatalf("%+v, llamadas=%d", out, ag.veces)
	}
	as, err := ReadAttempts(root, tk.ID)
	if err != nil || len(as) != 2 {
		t.Fatalf("intentos=%d, error=%v", len(as), err)
	}
}

func TestRunContinuaConCambiosAunqueFalloSeaIgual(t *testing.T) {
	root := repoConCommit(t)
	ag := &agenteFalso{nombre: "falso", hacer: func(n int, req Request) (string, int, error) {
		escribir(t, req.RoomPath, "src/progreso.txt", strings.Repeat("avance\n", n))
		if n == 3 {
			escribir(t, req.RoomPath, "src/done.txt", "listo")
		}
		return "", 0, nil
	}}
	out, err := Run(context.Background(), optsDePrueba(t, root, ag, tareaDePrueba()))
	if err != nil || !out.Verde || ag.veces != 3 {
		t.Fatalf("%+v, error=%v, llamadas=%d", out, err, ag.veces)
	}
}

// cambiar código sin mover el fallo no es avanzar; el tiempo de la corrida
// no cuenta como diferencia y lo que dijo el agente llega al humano.
func TestRunCortaElMismoFalloAunqueCambieElCodigo(t *testing.T) {
	root := repoConCommit(t)
	escribir(t, root, "test/a.test.js", "x\n")
	gitCmd(t, root, "add", ".")
	gitCmd(t, root, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-qm", "prueba")
	ag := &agenteFalso{nombre: "falso", texto: "la prueba espera 3\ny el contrato dice 2", hacer: func(n int, req Request) (string, int, error) {
		escribir(t, req.RoomPath, "src/n.txt", strings.Repeat("x\n", n))
		return "", 0, nil
	}}
	tk := tareaDePrueba()
	tk.ListoCuando = `echo "expected 3, got 2 ($(wc -l < src/n.txt) ms)"; exit 1 # test/a.test.js`
	tk.LimiteIntentos = 5
	out, err := Run(context.Background(), optsDePrueba(t, root, ag, tk))
	if err != nil {
		t.Fatal(err)
	}
	if ag.veces != 2 || out.NoEscalar || !strings.Contains(out.Pregunta, "la prueba espera 3 y el contrato dice 2") || !strings.Contains(out.Pregunta, "test/a.test.js") {
		t.Fatalf("%+v, llamadas=%d", out, ag.veces)
	}
	// otro número en el fallo sí es avance: sigue hasta agotar
	ag.veces, tk.LimiteIntentos = 0, 3
	tk.ID, tk.ListoCuando = "T-002", `echo "expected 9, got $(wc -l < src/n.txt)"; exit 1`
	if _, err := Run(context.Background(), optsDePrueba(t, root, ag, tk)); err != nil || ag.veces != 3 {
		t.Fatalf("error=%v, llamadas=%d", err, ag.veces)
	}
}

// relanzar sin editar nada y volver al mismo rojo sin tocar un archivo
// corta en el primer intento; con otro modelo no hay con qué comparar.
func TestRunRelanzadaSinCambiosCortaEnElPrimero(t *testing.T) {
	root := repoConCommit(t)
	ag := &agenteFalso{nombre: "falso"}
	tk := tareaDePrueba()
	tk.ListoCuando = "echo contrato-incompatible; exit 1"
	opts := optsDePrueba(t, root, ag, tk)
	for i, c := range []struct {
		modelo string
		veces  int
	}{{"falso-1", 2}, {"falso-1", 1}, {"falso-2", 2}} {
		ag.veces, opts.Model = 0, c.modelo
		if _, err := Run(context.Background(), opts); err != nil || ag.veces != c.veces {
			t.Fatalf("corrida %d: error=%v, llamadas=%d, quería %d", i, err, ag.veces, c.veces)
		}
	}
}

// el agente reescribía cada vez la prueba que la reversión
// quitaba; el intento no dejaba nada y la escalera pagaba qwen-max.
func TestRunSinProgresoPorReversionNoEscala(t *testing.T) {
	root := repoConCommit(t)
	ag := &agenteFalso{nombre: "falso", hacer: func(n int, req Request) (string, int, error) {
		escribir(t, req.RoomPath, "fuera/x.txt", "otra vez")
		return "", 0, nil
	}}
	tk := tareaDePrueba()
	tk.ListoCuando = "exit 1"
	tk.LimiteIntentos = 5
	out, err := Run(context.Background(), optsDePrueba(t, root, ag, tk))
	if err != nil {
		t.Fatal(err)
	}
	if ag.veces != 2 || !out.NoEscalar || !strings.Contains(out.Pregunta, "fuera/x.txt") {
		t.Fatalf("%+v, llamadas=%d", out, ag.veces)
	}
}

func TestRunTopePorTareaSumaLlamadas(t *testing.T) {
	root := repoConCommit(t)
	ag := &agenteFalso{nombre: "falso", hacer: func(n int, req Request) (string, int, error) {
		escribir(t, req.RoomPath, "src/progreso.txt", strings.Repeat("avance\n", n))
		return "", 0, nil
	}}
	tk := tareaDePrueba()
	tk.ListoCuando = "exit 1"
	tk.LimiteIntentos = 2
	opts := optsDePrueba(t, root, ag, tk)
	for i := 0; i < 3; i++ {
		if _, err := Run(context.Background(), opts); err != nil {
			t.Fatal(err)
		}
	}
	as, _ := ReadAttempts(root, tk.ID)
	// el agente falso no reporta tokens: ningún intento cuenta como
	// pagado y el tope no corta
	if len(as) != 6 {
		t.Fatalf("intentos=%d", len(as))
	}
	if n := intentosPagados(as, time.Time{}, ""); n != 0 {
		t.Fatalf("pagados=%d", n)
	}
	for i := range as {
		as[i].Tokens.Entrada = 1
	}
	if n := intentosPagados(as, as[3].Inicio, ""); n != 3 {
		t.Fatalf("desde el cuarto: pagados=%d", n)
	}
	// los intentos contra otra base no gastan el tope de esta; los que
	// no anotaron base (anteriores a que se guardara) siguen contando
	if as[0].Base == "" {
		t.Fatal("el intento no anotó el árbol de su base")
	}
	as[0].Base, as[1].Base, as[2].Base = "otra", "otra", ""
	if n := intentosPagados(as, time.Time{}, as[3].Base); n != 4 {
		t.Fatalf("contra la base actual: pagados=%d, quiero 4", n)
	}
}

func TestPruebaNoCorrio(t *testing.T) {
	uno, cuatro, cero, ciento := 1, 4, 0, 127
	casos := []struct {
		cmd    string
		code   *int
		salida string
		quiero bool
	}{
		{"pytest backend/tests/test_base.py", &cuatro, "ERROR: file or directory not found", true},
		{"npm test -- x.test.tsx", &uno, "No test files found, exiting with code 1", true},
		{"go test ./nada/...", &uno, "go: warning: \"./nada/...\" matched no packages", true},
		{"foo", &ciento, "sh: foo: not found", true},
		{"pytest", &uno, "1 failed, 2 passed", false},
		{"go test ./...", &uno, "--- FAIL: TestX", false},
		{"pytest", &cero, "", false},
		{"pytest", nil, "", true},
	}
	for _, c := range casos {
		if got := PruebaNoCorrio(c.cmd, c.code, c.salida); got != c.quiero {
			t.Errorf("%q %q = %v", c.cmd, c.salida, got)
		}
	}
}

type examinadorContado struct{ veces int }

func (e *examinadorContado) Run(context.Context, string) (bool, error) { e.veces++; return true, nil }

// la prueba del esqueleto ya está en el commit con que arranca la tarea:
// es el oráculo, el agente barato no la puede aflojar ni se examina encima
func TestRunProtegeLaPruebaQueYaExistia(t *testing.T) {
	root := repoConCommit(t)
	escribir(t, root, "src/suma.test.js", "original\n")
	gitCmd(t, root, "add", "-A")
	gitCmd(t, root, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-m", "esqueleto")
	ag := &agenteFalso{nombre: "falso", hacer: func(n int, req Request) (string, int, error) {
		escribir(t, req.RoomPath, "src/suma.test.js", "aflojada\n")
		escribir(t, req.RoomPath, "src/suma.js", strings.Repeat("x\n", n))
		return "", 0, nil
	}}
	tk := tareaDePrueba()
	tk.ListoCuando = "grep -q aflojada src/suma.test.js"
	tk.LimiteIntentos = 1
	opts := optsDePrueba(t, root, ag, tk)
	opts.PatronesPrueba = []string{}
	ex := &examinadorContado{}
	opts.Examinador = ex
	out, err := Run(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if out.Verde || ex.veces != 0 {
		t.Fatalf("verde=%v examinador=%d", out.Verde, ex.veces)
	}
	as, _ := ReadAttempts(root, tk.ID)
	if len(as) != 1 || strings.Join(as[0].RevertidosFueraDeAlcance, ",") != "src/suma.test.js" {
		t.Fatalf("%+v", as)
	}
}

func TestAlcanceParaListaLosArchivosDelCuarto(t *testing.T) {
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if alcancePara(dir) != "" {
		t.Error("un cuarto vacío no tiene nada que listar")
	}
	if err := os.WriteFile(filepath.Join(dir, "a.ts"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if p := alcancePara(dir); !strings.Contains(p, "\na.ts\n") {
		t.Errorf("falta el archivo en la lista:\n%s", p)
	}
}

// Si el contrato nombra la prueba vieja en tocar_solo, quien planeó
// decidió que el cambio la deja obsoleta: el agente la puede actualizar.
func TestRunDejaActualizarLaPruebaViejaQueElContratoNombra(t *testing.T) {
	root := repoConCommit(t)
	escribir(t, root, "src/suma.test.js", "original\n")
	gitCmd(t, root, "add", "-A")
	gitCmd(t, root, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-m", "base")
	ag := &agenteFalso{nombre: "falso", hacer: func(n int, req Request) (string, int, error) {
		escribir(t, req.RoomPath, "src/suma.test.js", "actualizada\n")
		return "", 0, nil
	}}
	tk := tareaDePrueba()
	tk.ListoCuando = "grep -q actualizada src/suma.test.js"
	tk.TocarSolo = []string{"src/suma.js", "src/suma.test.js"}
	tk.LimiteIntentos = 1
	opts := optsDePrueba(t, root, ag, tk)
	opts.PatronesPrueba = []string{}
	out, err := Run(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	as, _ := ReadAttempts(root, tk.ID)
	if !out.Verde || len(as) != 1 || len(as[0].RevertidosFueraDeAlcance) != 0 {
		t.Fatalf("verde=%v intentos=%+v", out.Verde, as)
	}
}

// vitest y jest ignoran el archivo que falta y corren el resto: verde sin
// la prueba de la tarea no es verde.
func TestRunNoEsVerdeSinLaPruebaQueListoCuandoNombra(t *testing.T) {
	root := repoConCommit(t)
	var prompts []string
	ag := &agenteFalso{nombre: "falso", hacer: func(n int, req Request) (string, int, error) {
		prompts = append(prompts, req.Prompt)
		escribir(t, req.RoomPath, "src/done.txt", "x\n")
		if n > 1 {
			escribir(t, req.RoomPath, "src/nuevo.test.js", "prueba\n")
		}
		return "", 0, nil
	}}
	tk := tareaDePrueba()
	tk.ListoCuando = "test -f src/done.txt && true src/nuevo.test.js"
	tk.LimiteIntentos = 2
	opts := optsDePrueba(t, root, ag, tk)
	opts.PatronesPrueba = []string{}
	out, err := Run(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Verde || out.Intentos != 2 {
		t.Fatalf("el primer intento no escribió la prueba y no puede ser verde: %+v", out)
	}
	if len(prompts) != 2 || !strings.Contains(prompts[1], "src/nuevo.test.js does not exist") {
		t.Errorf("el segundo intento debe saber qué faltó:\n%v", prompts)
	}
}

// El agente escribe código y prueba. Si la prueba pasa igual con el
// código de antes de la tarea, no prueba el cambio: el intento es rojo.
func TestRunRechazaLaPruebaQuePasaSinLaImplementacion(t *testing.T) {
	root := repoConCommit(t)
	var prompts []string
	ag := &agenteFalso{nombre: "falso", hacer: func(n int, req Request) (string, int, error) {
		prompts = append(prompts, req.Prompt)
		escribir(t, req.RoomPath, "src/suma.js", "hecho\n")
		// primer intento: una prueba que no mira el código; segundo: sí
		escribir(t, req.RoomPath, "src/suma.test.js", "ok\n")
		return "", 0, nil
	}}
	tk := tareaDePrueba()
	tk.LimiteIntentos = 2
	tk.ListoCuando = "grep -q ok src/suma.test.js"
	opts := optsDePrueba(t, root, ag, tk)
	opts.PatronesPrueba = []string{}
	out, err := Run(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if out.Verde {
		t.Fatal("una prueba que pasa sin la implementación no puede dar verde")
	}
	if len(prompts) != 2 || !strings.Contains(prompts[1], "passes WITHOUT your implementation") {
		t.Errorf("el siguiente intento debe saber por qué: %v", len(prompts))
	}
	// el cuarto queda con el trabajo del agente, no con el código de antes
	if b, err := os.ReadFile(filepath.Join(opts.Room.Path, "src/suma.js")); err != nil || string(b) != "hecho\n" {
		t.Errorf("la comprobación debe restaurar el cuarto: %q %v", b, err)
	}

	// la misma tarea con una prueba que sí depende del código es verde
	root2 := repoConCommit(t)
	tk.ListoCuando = "grep -q ok src/suma.test.js && grep -q hecho src/suma.js"
	opts = optsDePrueba(t, root2, ag, tk)
	opts.PatronesPrueba = []string{}
	if out, err := Run(context.Background(), opts); err != nil || !out.Verde || out.Intentos != 1 {
		t.Fatalf("una prueba que falla sin el código es legítima: %+v %v", out, err)
	}
}

func TestReanudaLaSesionBajoElUmbral(t *testing.T) {
	for _, c := range []struct {
		nombre   string
		contexto int
		reanuda  bool
	}{{"bajo el umbral", 50_000, true}, {"sobre el umbral", 150_000, false}} {
		t.Run(c.nombre, func(t *testing.T) {
			root := repoConCommit(t)
			ag := &agenteFalso{nombre: "claude", sesion: "s-1", tokens: Tokens{Turnos: 1, UltimoTurno: c.contexto}}
			var segundo Request
			ag.hacer = func(veces int, req Request) (string, int, error) {
				if veces == 2 {
					segundo = req
					escribir(t, req.RoomPath, "src/done.txt", "x\n")
				}
				return "", 0, nil
			}
			o := optsDePrueba(t, root, ag, tareaDePrueba())
			o.Ventana, o.ResumeBelowPct = 200_000, 70
			if _, err := Run(context.Background(), o); err != nil {
				t.Fatal(err)
			}
			if got := segundo.Sesion == "s-1"; got != c.reanuda {
				t.Fatalf("reanudó = %v, quiero %v", got, c.reanuda)
			}
			if c.reanuda != strings.HasPrefix(segundo.Prompt, "Continue the task") {
				t.Errorf("prompt = %.60q", segundo.Prompt)
			}
		})
	}
}

func TestSesionMuertaVuelveAlPromptCompleto(t *testing.T) {
	root := repoConCommit(t)
	ag := &agenteFalso{nombre: "claude", sesion: "s-1", tokens: Tokens{Turnos: 1, UltimoTurno: 1000}}
	var prompts []string
	ag.hacer = func(veces int, req Request) (string, int, error) {
		prompts = append(prompts, req.Prompt)
		if req.Sesion != "" {
			ag.tokens.Turnos = 0
		} else {
			ag.tokens.Turnos = 1
			if veces > 1 {
				escribir(t, req.RoomPath, "src/done.txt", "x\n")
			}
		}
		return "", 0, nil
	}
	o := optsDePrueba(t, root, ag, tareaDePrueba())
	o.Ventana, o.ResumeBelowPct = 200_000, 70
	if out, err := Run(context.Background(), o); err != nil || !out.Verde {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if len(prompts) != 3 || !strings.HasPrefix(prompts[1], "Continue the task") || strings.HasPrefix(prompts[2], "Continue the task") {
		t.Errorf("prompts = %d: sesión muerta debe repetir con el prompt completo", len(prompts))
	}
}

// Una corrida que murió a media tarea deja su sesión; `run --retry` la
// pasa como SesionInicial y el primer intento continúa la conversación en
// vez de reenviar el prompt entero y releer el repo. Y el bucle devuelve
// la sesión que dejó, para que quien llama la persista.
func TestRetomaLaSesionDeUnaCorridaAnterior(t *testing.T) {
	root := repoConCommit(t)
	ag := &agenteFalso{nombre: "claude", sesion: "s-1", tokens: Tokens{Turnos: 1, UltimoTurno: 1000}}
	var primero Request
	ag.hacer = func(veces int, req Request) (string, int, error) {
		if veces == 1 {
			primero = req
			escribir(t, req.RoomPath, "src/done.txt", "x\n")
		}
		return "", 0, nil
	}
	o := optsDePrueba(t, root, ag, tareaDePrueba())
	o.Ventana, o.ResumeBelowPct = 200_000, 70
	o.SesionInicial, o.UltimoTurnoInicial = "s-0", 1000

	out, err := Run(context.Background(), o)
	if err != nil || !out.Verde {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if primero.Sesion != "s-0" || !strings.HasPrefix(primero.Prompt, "Continue the task") {
		t.Errorf("el primer intento no retomó la sesión previa: sesion=%q prompt=%.40q", primero.Sesion, primero.Prompt)
	}
	if out.Sesion != "s-1" || out.UltimoTurno != 1000 {
		t.Errorf("Outcome debe devolver la sesión que dejó: %q %d", out.Sesion, out.UltimoTurno)
	}
}

// Una sesión previa por encima del umbral no se retoma: continuarla
// recargaría una conversación que el proveedor ya no sostiene, y el
// prompt entero en una sesión nueva sale más sano.
func TestSesionPreviaSobreElUmbralNoSeRetoma(t *testing.T) {
	root := repoConCommit(t)
	ag := &agenteFalso{nombre: "claude", sesion: "s-1", tokens: Tokens{Turnos: 1, UltimoTurno: 1000}}
	var primero Request
	ag.hacer = func(veces int, req Request) (string, int, error) {
		if veces == 1 {
			primero = req
			escribir(t, req.RoomPath, "src/done.txt", "x\n")
		}
		return "", 0, nil
	}
	o := optsDePrueba(t, root, ag, tareaDePrueba())
	o.Ventana, o.ResumeBelowPct = 200_000, 70
	o.SesionInicial, o.UltimoTurnoInicial = "s-0", 150_000

	if out, err := Run(context.Background(), o); err != nil || !out.Verde {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if primero.Sesion != "" || strings.HasPrefix(primero.Prompt, "Continue the task") {
		t.Errorf("no debía retomar sobre el umbral: sesion=%q", primero.Sesion)
	}
}

// revisorTerco rechaza siempre lo mismo, como cuando el agente y el
// contrato chocan sobre una prueba que existía
type revisorTerco struct{}

func (revisorTerco) Revisar(context.Context, string, task.Task, string, int) (bool, string, Tokens) {
	return false, "tests/test_total.py:10: el diff cambia un caso que ya existía y la tarea no declara Obsolete:", Tokens{}
}

func TestMismoRechazoDosVecesPasaAlHumano(t *testing.T) {
	root := repoConCommit(t)
	ag := &agenteFalso{nombre: "falso"}
	ag.hacer = func(veces int, req Request) (string, int, error) {
		escribir(t, req.RoomPath, "src/done.txt", fmt.Sprintf("%d\n", veces))
		return "", 0, nil
	}
	tk := tareaDePrueba()
	tk.LimiteIntentos = 6
	opts := optsDePrueba(t, root, ag, tk)
	opts.Revisor = revisorTerco{}
	out, err := Run(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if out.Verde || out.Intentos != 2 || !out.NoEscalar || !strings.Contains(out.Pregunta, "tests/test_total.py:10") {
		t.Fatalf("dos rechazos iguales cortan en el intento 2, sin escalar: %+v", out)
	}
	if anclaRevision("falta el caso borde") != "" || anclaRevision("a/b.py:3 — x") != "a/b.py:3" {
		t.Error("ancla mal leída")
	}
}

func TestSuiteSinAlcance(t *testing.T) {
	tk := task.Task{Expone: []string{"precios.CalcularTotal(xs []int) int"}}
	n := func(i int) *int { return &i }
	casos := []struct {
		salida string
		code   *int
		roto   bool
	}{
		{"panic: loom: sin implementar", n(1), false},                      // stub alcanzado
		{"ImportError: cannot import name 'calculartotal'", n(1), false},   // símbolo aún sin escribir
		{"Error: Cannot find package 'vitest'", n(1), true},                // paquete ausente
		{"ModuleNotFoundError: No module named 'pytest_mock'", n(4), true}, // runner sin plugin
		{"ok", n(0), true},               // pasa sin nada hecho
		{"", n(124), false},              // timeout: no se juzga
		{"sh: no such file", nil, false}, // no arrancó
	}
	for _, c := range casos {
		if got := suiteSinAlcance(tk, c.salida, c.code) != ""; got != c.roto {
			t.Errorf("suiteSinAlcance(%q) roto=%v, quiero %v", c.salida, got, c.roto)
		}
	}
	if juzgaSuite(task.Task{ListoCuando: "pytest tests/test_b.py"}, []string{"tests/test_a.py"}) {
		t.Error("juzga una suite que listo_cuando no corre")
	}
}

func TestSinSaldoAMediaTareaNoGastaOtroIntento(t *testing.T) {
	root := repoConCommit(t)
	ag := &agenteFalso{nombre: "falso", tokens: Tokens{Entrada: 10, Salida: 5}}
	ag.hacer = func(_ int, req Request) (string, int, error) {
		escribir(t, req.RoomPath, "src/a-medias.txt", "x\n")
		return "429 Your project has exceeded its monthly spending cap", 1, errors.New("exit status 1")
	}
	opts := optsDePrueba(t, root, ag, tareaDePrueba())
	opts.SinSaldo = func(m string) bool { return strings.Contains(m, "spending cap") }
	outcome, err := Run(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if ag.veces != 1 || outcome.Verde || !strings.Contains(outcome.UltimoError, "spending cap") {
		t.Fatalf("llamadas = %d, outcome = %+v; quiero un intento y el motivo del proveedor", ag.veces, outcome)
	}
}

func TestFalloDeInfraSeRepiteSinGastarIntento(t *testing.T) {
	root := repoConCommit(t)
	ag := &agenteFalso{nombre: "falso"}
	caidas := 2
	ag.hacer = func(veces int, req Request) (string, int, error) {
		if veces <= caidas {
			return "401 Upstream request failed: Invalid credential", 1, errors.New("exit status 1")
		}
		ag.tokens = Tokens{Entrada: 10, Salida: 5}
		escribir(t, req.RoomPath, "src/done.txt", "x\n")
		return "", 0, nil
	}
	outcome, err := Run(context.Background(), optsDePrueba(t, root, ag, tareaDePrueba()))
	if err != nil {
		t.Fatal(err)
	}
	if !outcome.Verde || outcome.Intentos != 1 || ag.veces != 3 {
		t.Fatalf("llamadas = %d, outcome = %+v; quiero verde en el intento 1 tras dos caídas", ag.veces, outcome)
	}

	// el proveedor no vuelve: se marca Infra para que quien llama releve
	root = repoConCommit(t)
	ag, caidas = &agenteFalso{nombre: "falso", hacer: ag.hacer}, 99
	outcome, err = Run(context.Background(), optsDePrueba(t, root, ag, tareaDePrueba()))
	if err != nil {
		t.Fatal(err)
	}
	if outcome.Verde || !outcome.Infra || outcome.Intentos != 1 || ag.veces != 3 {
		t.Fatalf("llamadas = %d, outcome = %+v; quiero Infra tras tres llamadas y un intento", ag.veces, outcome)
	}
}

func TestFalloDeInfraPermanenteCortaYCuotaEsperaMas(t *testing.T) {
	casos := []struct {
		msg   string
		veces int
	}{
		{"Error: model not found: claude-sonet-9", 1},                 // esperar no arregla un modelo mal escrito
		{"Invalid API key · Please run /login", 1},                    // ni una key ausente
		{"last status: 429 Too Many Requests", 1 + len(esperasCuota)}, // la cuota sí vuelve
		{"401 Upstream request failed", 1 + len(esperasInfra)},
	}
	for _, c := range casos {
		root := repoConCommit(t)
		ag := &agenteFalso{nombre: "falso", hacer: func(int, Request) (string, int, error) {
			return c.msg, 1, errors.New("exit status 1")
		}}
		outcome, err := Run(context.Background(), optsDePrueba(t, root, ag, tareaDePrueba()))
		if err != nil {
			t.Fatal(err)
		}
		if !outcome.Infra || outcome.Intentos != 1 || ag.veces != c.veces {
			t.Errorf("%q: llamadas = %d, outcome = %+v; quiero Infra tras %d llamadas", c.msg, ag.veces, outcome, c.veces)
		}
	}
}

func TestLoQueLaEsclusaRechazaraEsRojoEnElIntento(t *testing.T) {
	root := repoConCommit(t)
	ag := &agenteFalso{nombre: "falso", tokens: Tokens{Entrada: 10, Salida: 5}}
	var prompts []string
	ag.hacer = func(_ int, req Request) (string, int, error) {
		prompts = append(prompts, req.Prompt)
		escribir(t, req.RoomPath, "src/done.txt", strings.Repeat("x\n", len(prompts)))
		return "", 0, nil
	}
	opts := optsDePrueba(t, root, ag, tareaDePrueba())
	vistas := 0
	opts.Estricto = func(string, task.Task) string {
		if vistas++; vistas == 1 {
			return "- Python sin tipos en src/a.py\n"
		}
		return ""
	}
	outcome, err := Run(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !outcome.Verde || outcome.Intentos != 2 || !strings.Contains(prompts[1], "Python sin tipos en src/a.py") {
		t.Fatalf("outcome = %+v; quiero rojo con el hallazgo en el segundo prompt y verde después", outcome)
	}
}

func TestCuotaAMediaTareaNoGastaIntento(t *testing.T) {
	root := repoConCommit(t)
	ag := &agenteFalso{nombre: "falso", tokens: Tokens{Entrada: 10, Salida: 5}}
	ag.hacer = func(veces int, req Request) (string, int, error) {
		if veces == 1 {
			escribir(t, req.RoomPath, "src/a-medias.txt", "x\n")
			return "429 Your project is temporarily rate-limited to prevent exceeding its monthly spending cap. Please raise your project spend cap or wait before retrying.", 1, errors.New("exit status 1")
		}
		escribir(t, req.RoomPath, "src/done.txt", "x\n")
		return "", 0, nil
	}
	opts := optsDePrueba(t, root, ag, tareaDePrueba())
	opts.SinSaldo = executor.SinSaldo
	outcome, err := Run(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !outcome.Verde || outcome.Intentos != 1 || ag.veces != 2 {
		t.Fatalf("llamadas = %d, outcome = %+v; quiero verde en el intento 1 tras esperar la cuota", ag.veces, outcome)
	}
}

func TestCausaEligeLaLineaQueDiceQueFallo(t *testing.T) {
	s := "=== RUN TestX\n    x_test.go:9: want 1 got 2\n--- FAIL: TestX\nFAIL\tpkg\t0.01s"
	if got := causa(s); got != "x_test.go:9: want 1 got 2" {
		t.Fatalf("causa = %q", got)
	}
	if got := causa("solo esto"); got != "solo esto" {
		t.Fatalf("sin coincidencia = %q", got)
	}
}

// Editar el contrato entre corridas obliga al prompt entero: el corto no
// lo trae y el agente seguía con el alcance viejo. La edición se mide
// contra el arranque de la sesión, no contra su último intento.
func TestContratoEditadoNoRetomaLaSesion(t *testing.T) {
	ahora := time.Now().UTC()
	for nombre, c := range map[string]struct {
		editado time.Time
		retoma  bool
	}{
		"editado después":            {ahora, false},
		"editado a media sesión":     {ahora.Add(-90 * time.Minute), false},
		"sin editar desde la sesión": {ahora.Add(-3 * time.Hour), true},
	} {
		t.Run(nombre, func(t *testing.T) {
			root := repoConCommit(t)
			tk := tareaDePrueba()
			if err := os.MkdirAll(config.TasksDir(root), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := task.Save(config.TasksDir(root), tk); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(task.Path(config.TasksDir(root), tk.ID), c.editado, c.editado); err != nil {
				t.Fatal(err)
			}
			s, err := openStore(root, tk.ID)
			if err != nil {
				t.Fatal(err)
			}
			for i, a := range []Attempt{
				{Inicio: ahora.Add(-2 * time.Hour)},
				{Inicio: ahora.Add(-1 * time.Hour), Reanudado: true},
			} {
				a.Intento = i + 1
				if err := s.Append(a); err != nil {
					t.Fatal(err)
				}
			}
			ag := &agenteFalso{nombre: "claude", sesion: "s-1", tokens: Tokens{Turnos: 1, UltimoTurno: 1000}}
			var primero Request
			ag.hacer = func(veces int, req Request) (string, int, error) {
				if veces == 1 {
					primero = req
					escribir(t, req.RoomPath, "src/done.txt", "x\n")
				}
				return "", 0, nil
			}
			o := optsDePrueba(t, root, ag, tk)
			o.Ventana, o.ResumeBelowPct = 200_000, 70
			o.SesionInicial, o.UltimoTurnoInicial = "s-0", 1000
			if out, err := Run(context.Background(), o); err != nil || !out.Verde {
				t.Fatalf("out=%+v err=%v", out, err)
			}
			if retomo := primero.Sesion == "s-0"; retomo != c.retoma {
				t.Errorf("retomó = %v, quiero %v", retomo, c.retoma)
			}
		})
	}
}

// el agente reescribía una prueba que ya existía y la reversión la
// devolvía: cada intento pagaba el mismo choque hasta agotar el tope.
func TestRunPruebaViejaRojaPreguntaAlPrimero(t *testing.T) {
	// web/app.test.js no casa con los patrones de fábrica: se reconoce
	// por pruebasConocidas
	for _, vieja := range []string{"test/viejo_test.go", "web/app.test.js"} {
		root := repoConCommit(t)
		escribir(t, root, vieja, "viejo\n")
		gitCmd(t, root, "add", "-A")
		gitCmd(t, root, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-m", "prueba vieja")
		ag := &agenteFalso{nombre: "falso", hacer: func(n int, req Request) (string, int, error) {
			escribir(t, req.RoomPath, vieja, "cambiada\n")
			escribir(t, req.RoomPath, "src/a.txt", strings.Repeat("a\n", n))
			return "", 0, nil
		}}
		tk := tareaDePrueba()
		tk.ListoCuando = "echo 'FAIL " + vieja + "'; exit 1"
		tk.LimiteIntentos = 5
		out, err := Run(context.Background(), optsDePrueba(t, root, ag, tk))
		if err != nil {
			t.Fatal(err)
		}
		if ag.veces != 1 || !out.NoEscalar || !strings.Contains(out.Pregunta, vieja) {
			t.Fatalf("%s: %+v, llamadas=%d", vieja, out, ag.veces)
		}
	}
}
