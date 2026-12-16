package ship

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Pastranauwu/loom/internal/loop"
	"github.com/Pastranauwu/loom/internal/sealed"
	"github.com/Pastranauwu/loom/internal/task"
)

// Quemar la suite al fallar dejaba el paso saltado en el siguiente ship
// (sin suite sellada se omite en silencio): la misma tarea que la
// compuerta acababa de frenar salía en un PR con solo repetir el comando.
func TestSuiteOcultaNoSeQuemaAlFallar(t *testing.T) {
	root := repoConCommit(t)
	tarea := taskTitulo("una tarea")
	s := sealed.SuiteOculta{Content: "no importa el contenido\n", Archivo: "oculta_test.txt"}
	if err := sealed.Write(root, tarea.ID, s); err != nil {
		t.Fatal(err)
	}

	_, detalle, ok := verificarSuiteOculta(context.Background(), root, root, tarea, "false", time.Minute)
	if ok {
		t.Fatalf("un examen que falla no puede aprobar la compuerta · detalle=%q", detalle)
	}
	if !sealed.Exists(root, tarea.ID) {
		t.Fatal("la suite se quemó al fallar: el siguiente ship saltaría el paso")
	}

	// y el reintento vuelve a examinar, no salta
	if _, _, ok := verificarSuiteOculta(context.Background(), root, root, tarea, "false", time.Minute); ok {
		t.Error("el reintento aprobó sin haber arreglado nada")
	}
}

func TestSuiteOcultaSeQuemaAlAprobar(t *testing.T) {
	root := repoConCommit(t)
	tarea := taskTitulo("una tarea")
	s := sealed.SuiteOculta{Content: "no importa el contenido\n", Archivo: "oculta_test.txt"}
	if err := sealed.Write(root, tarea.ID, s); err != nil {
		t.Fatal(err)
	}

	if _, _, ok := verificarSuiteOculta(context.Background(), root, root, tarea, "true", time.Minute); !ok {
		t.Fatal("el examen pasó y la compuerta lo rechazó")
	}
	if sealed.Exists(root, tarea.ID) {
		t.Error("el examen aprobado debe consumirse, no volver a correr")
	}
}

// Una suite oculta que no compila no juzga nada y el implementador no
// puede arreglarla: el motivo tiene que nombrar qué borrar, o la tarea
// queda frenada para siempre sin pista.
func TestSuiteOcultaQueNoCompilaLoDice(t *testing.T) {
	root := repoConCommit(t)
	tarea := taskTitulo("una tarea")
	s := sealed.SuiteOculta{Content: "contenido\n", Archivo: "cmd/calc/loom_hidden_test.go"}
	if err := sealed.Write(root, tarea.ID, s); err != nil {
		t.Fatal(err)
	}
	salida := "# calc/cmd/calc_test\ncmd/calc/loom_hidden_test.go:8:2: imported as main and not used\nFAIL\tcalc/cmd/calc [build failed]\n"
	if !noCompila(salida, s.Archivo) {
		t.Fatal("un fallo de compilación del examen tiene que reconocerse")
	}
	// un fallo de aserción normal no es lo mismo
	if noCompila("--- FAIL: TestX\nFAIL\tcalc/cmd/calc\t0.01s\n", s.Archivo) {
		t.Error("una prueba que falla no es una suite que no compila")
	}
}

func TestSuiteOcultaOmitidaDiceElMotivo(t *testing.T) {
	root := t.TempDir()
	tk := task.Task{ID: "T-001"}
	if _, d, ok := verificarSuiteOculta(context.Background(), root, root, tk, "true", time.Second); d != "" || !ok {
		t.Fatalf("sin suite ni motivo no hay paso: %q %v", d, ok)
	}
	dir := filepath.Join(loop.RunsDir(root), tk.ID)
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "examinador.log"), []byte("el examinador no devolvió suite oculta\n"), 0o644)
	_, d, ok := verificarSuiteOculta(context.Background(), root, root, tk, "true", time.Second)
	if !ok || !strings.Contains(d, "no devolvió suite oculta") {
		t.Fatalf("la omisión debe pasar y decir por qué: %q %v", d, ok)
	}
}

func TestSuiteOcultaMultiplesArchivosEscribeLimpiaYQuema(t *testing.T) {
	root := repoConCommit(t)
	tarea := taskTitulo("dos suites ocultas")
	s := sealed.SuiteOculta{
		Archivos: []sealed.Archivo{
			{Archivo: "tests/loom_hidden_a.test.js", Content: "a\n"},
			{Archivo: "tests/loom_hidden_b.test.js", Content: "b\n"},
		},
	}
	if err := sealed.Write(root, tarea.ID, s); err != nil {
		t.Fatal(err)
	}

	cmd := "test -f tests/loom_hidden_a.test.js && test -f tests/loom_hidden_b.test.js"
	if _, detalle, ok := verificarSuiteOculta(context.Background(), root, root, tarea, cmd, time.Minute); !ok {
		t.Fatalf("las dos suites ocultas debían estar en el cuarto durante la corrida: %s", detalle)
	}
	for _, rel := range []string{"tests/loom_hidden_a.test.js", "tests/loom_hidden_b.test.js"} {
		if _, err := os.Stat(filepath.Join(root, rel)); !os.IsNotExist(err) {
			t.Errorf("la suite oculta %s no se limpió del cuarto", rel)
		}
	}
	if sealed.Exists(root, tarea.ID) {
		t.Error("el sello aprobado debía quemarse")
	}

	// fallo de compilación en el segundo archivo oculto también se reconoce
	if !noCompila("pkg/loom_hidden_b_test.go:4:1: syntax\nFAIL pkg [build failed]\n", "pkg/loom_hidden_a_test.go", "pkg/loom_hidden_b_test.go") {
		t.Error("noCompila debía detectar el segundo archivo oculto")
	}
}

func TestMismosFallosQueLaBaseCacheaPorCommitBase(t *testing.T) {
	root := repoConCommit(t)
	contador := filepath.Join(root, ".loom", "base.runs")
	if err := os.MkdirAll(filepath.Dir(contador), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := "sh -c 'echo x >> " + contador + "; echo \"--- FAIL: TestPrevio (0.00s)\"; exit 1'"
	crudo := "--- FAIL: TestPrevio (0.00s)\nFAIL\n"

	if _, mismos := mismosFallosQueLaBase(context.Background(), root, "main", "main", cmd, time.Minute, crudo); !mismos {
		t.Fatal("primera comparación contra base debía reconocer el mismo fallo")
	}
	if _, mismos := mismosFallosQueLaBase(context.Background(), root, "main", "main", cmd, time.Minute, crudo); !mismos {
		t.Fatal("segunda comparación contra base debía reconocer el mismo fallo")
	}
	raw, err := os.ReadFile(contador)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(strings.Split(strings.TrimSpace(string(raw)), "\n")); n != 1 {
		t.Errorf("la suite en base corrió %d veces para el mismo commit, quiero 1", n)
	}
}

// En la entrega conjunta las suites ocultas corren juntas sobre lo
// integrado: verde quema, rojo no quema y no filtra el examen al Fallo, y
// un rojo que la base ya traía no cuenta.
func TestSuitesOcultasSobreLoIntegrado(t *testing.T) {
	root := repoConCommit(t)
	a, b := taskTitulo("a"), taskTitulo("b")
	b.ID = "T-002"
	for _, tk := range []task.Task{a, b} {
		if err := sealed.Write(root, tk.ID, sealed.SuiteOculta{Content: "x\n", Archivo: tk.ID + "_oculta.txt"}); err != nil {
			t.Fatal(err)
		}
	}
	nada := func(Paso) {}
	o := OpcionesEntrega{Root: root, Tareas: []task.Task{a, b}, Timeout: time.Minute}
	ids := []string{a.ID, b.ID}

	o.Config.Pruebas = "sh -c 'echo \"--- FAIL: TestPrevio (0.00s)\"; exit 1'"
	var e Entrega
	if suitesOcultasIntegradas(context.Background(), o, &e, root, ids, nil, nada) {
		t.Fatal("un examen rojo aprobó")
	}
	if !sealed.Exists(root, a.ID) || e.Fallo == nil || len(e.Fallo.Pruebas) > 0 || len(e.Fallo.Nombres) > 0 {
		t.Fatalf("rojo: debe quedar sellada y sin nombres en el Fallo · %+v", e.Fallo)
	}
	if !suitesOcultasIntegradas(context.Background(), o, &e, root, ids, map[string]bool{"TestPrevio": true}, nada) {
		t.Error("un rojo que la base ya traía frenó")
	}

	sealed.Write(root, a.ID, sealed.SuiteOculta{Content: "x\n", Archivo: "a_oculta.txt"})
	o.Config.Pruebas = "test -f a_oculta.txt"
	if !suitesOcultasIntegradas(context.Background(), o, &Entrega{}, root, ids, nil, nada) {
		t.Fatal("el examen verde no aprobó")
	}
	if sealed.Exists(root, a.ID) || sealed.Exists(root, b.ID) {
		t.Error("verde sin quemar")
	}
	if _, err := os.Stat(filepath.Join(root, "a_oculta.txt")); err == nil {
		t.Error("la suite oculta quedó escrita en el árbol")
	}
}
