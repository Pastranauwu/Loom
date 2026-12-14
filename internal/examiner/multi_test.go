package examiner

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Pastranauwu/loom/internal/loop"
	"github.com/Pastranauwu/loom/internal/sealed"
	"github.com/Pastranauwu/loom/internal/task"
)

type agentePorLlamada struct {
	pedidos    []string
	esfuerzos  []string
	respuestas []string
}

func (a *agentePorLlamada) Name() string { return "por-llamada" }
func (a *agentePorLlamada) Run(_ context.Context, req loop.Request) (loop.Result, error) {
	i := len(a.pedidos)
	a.pedidos = append(a.pedidos, req.Prompt)
	a.esfuerzos = append(a.esfuerzos, req.Effort)
	if i < len(a.respuestas) {
		return loop.Result{Text: a.respuestas[i]}, nil
	}
	return loop.Result{Text: a.respuestas[len(a.respuestas)-1]}, nil
}

func cuartoGitJS(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node no instalado")
	}
	root := t.TempDir()
	for _, c := range [][]string{
		{"init", "-q"},
		{"-c", "user.email=t@t", "-c", "user.name=t", "commit", "-q", "--allow-empty", "-m", "base"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", root}, c...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "package.json"), []byte(`{"type":"module"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestRunMultiArchivoUnSoloCommitYSellaTodas(t *testing.T) {
	room := cuartoGitJS(t)
	root := t.TempDir()
	tk := task.Task{
		ID:          "T-090",
		Titulo:      "trajes y configuración de riders",
		Expone:      []string{"loadSuits()", "riderConfig(id)"},
		TocarSolo:   []string{"src/**"},
		ListoCuando: "node --test tests/suitsRiders.test.js tests/riderConfig.test.js",
	}
	ag := &agentePorLlamada{
		respuestas: []string{
			`{"imports":["import { test } from 'node:test';","import { loadSuits } from '../src/suits.js';"],"visible":["test('suits', () => { loadSuits(); });"],"hidden":["test('suits hidden', () => { loadSuits(); });"]}`,
			`{"imports":["import { test } from 'node:test';","import { riderConfig } from '../src/rider.js';"],"visible":["test('rider', () => { riderConfig('a'); });"],"hidden":["test('rider hidden', () => { riderConfig(''); });"]}`,
		},
	}

	hay, err := Run(context.Background(), room, Options{Agent: ag, Task: tk, Root: root, Lenguaje: "node"})
	if !hay || err != nil {
		t.Fatalf("hay=%v err=%v", hay, err)
	}
	if len(ag.pedidos) != 2 {
		t.Fatalf("llamadas al examinador = %d, quiero 2", len(ag.pedidos))
	}
	if ag.esfuerzos[0] != "low" || ag.esfuerzos[1] != "low" {
		t.Errorf("el examinador debe pedir Effort=low por defecto: %v", ag.esfuerzos)
	}
	if !strings.Contains(ag.pedidos[0], "tests/suitsRiders.test.js") || !strings.Contains(ag.pedidos[1], "tests/riderConfig.test.js") {
		t.Errorf("cada llamada debe pedir su archivo:\n0=%s\n1=%s", ag.pedidos[0], ag.pedidos[1])
	}

	for _, rel := range []string{"tests/suitsRiders.test.js", "tests/riderConfig.test.js"} {
		if _, err := os.Stat(filepath.Join(room, rel)); err != nil {
			t.Errorf("falta visible %s: %v", rel, err)
		}
	}

	// un único commit exam: suite visible con todas las rutas visibles
	logOut, err := exec.Command("git", "-C", room, "log", "--format=%s").Output()
	if err != nil {
		t.Fatal(err)
	}
	commits := strings.Split(strings.TrimSpace(string(logOut)), "\n")
	if len(commits) != 2 || commits[0] != mensajeExamen {
		t.Fatalf("commits = %v, quiero [exam: suite visible, base]", commits)
	}
	showOut, err := exec.Command("git", "-C", room, "show", "--name-only", "--format=", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	enCommit := strings.Fields(string(showOut))
	for _, rel := range []string{"tests/suitsRiders.test.js", "tests/riderConfig.test.js"} {
		if !slices.Contains(enCommit, rel) {
			t.Errorf("el commit del examen no incluye %s: %v", rel, enCommit)
		}
	}

	s, err := sealed.Read(root, "T-090")
	if err != nil {
		t.Fatalf("sealed.Read: %v", err)
	}
	ocultas := s.Ocultas()
	if len(ocultas) != 2 || ocultas[0].Archivo != "tests/loom_hidden_suitsRiders.test.js" || ocultas[1].Archivo != "tests/loom_hidden_riderConfig.test.js" {
		t.Fatalf("ocultas selladas = %+v", ocultas)
	}

	// relanzar no vuelve a pagar ninguna de las dos
	hay, err = Run(context.Background(), room, Options{Agent: ag, Task: tk, Root: root, Lenguaje: "node"})
	if !hay || err != nil || len(ag.pedidos) != 2 {
		t.Errorf("relanzar: hay=%v err=%v llamadas=%d, quiero 2", hay, err, len(ag.pedidos))
	}
}

func TestRunReintentaRutaFallidaUnaVez(t *testing.T) {
	room := cuartoGitJS(t)
	root := t.TempDir()
	tk := task.Task{
		ID:          "T-091",
		Titulo:      "dos suites con un tropiezo",
		Expone:      []string{"loadSuits()", "riderConfig(id)"},
		TocarSolo:   []string{"src/**"},
		ListoCuando: "node --test tests/suitsRiders.test.js tests/riderConfig.test.js",
	}
	ag := &agentePorLlamada{
		respuestas: []string{
			`{"imports":["import { test } from 'node:test';","import { loadSuits } from '../src/suits.js';"],"visible":["test('suits', () => { loadSuits(); });"],"hidden":["test('h1', () => {});"]}`,
			`respuesta sin json`,
			`{"imports":["import { test } from 'node:test';","import { riderConfig } from '../src/rider.js';"],"visible":["test('rider', () => { riderConfig('a'); });"],"hidden":["test('h2', () => {});"]}`,
		},
	}

	hay, err := Run(context.Background(), room, Options{Agent: ag, Task: tk, Root: root, Lenguaje: "node"})
	if !hay || err != nil {
		t.Fatalf("hay=%v err=%v", hay, err)
	}
	if len(ag.pedidos) != 3 {
		t.Fatalf("llamadas = %d, quiero 3 (1 + reintento de la segunda)", len(ag.pedidos))
	}
	for _, rel := range []string{"tests/suitsRiders.test.js", "tests/riderConfig.test.js"} {
		if _, err := os.Stat(filepath.Join(room, rel)); err != nil {
			t.Errorf("falta visible %s: %v", rel, err)
		}
	}
}

func TestRunSaltaPruebaExistenteEnBaseYPublicaLaFaltante(t *testing.T) {
	room := cuartoGitJS(t)
	root := t.TempDir()
	fija := filepath.Join(room, "tests", "suitsRiders.test.js")
	if err := os.MkdirAll(filepath.Dir(fija), 0o755); err != nil {
		t.Fatal(err)
	}
	const original = "// prueba fija de la base\n"
	if err := os.WriteFile(fija, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][]string{
		{"add", "tests/suitsRiders.test.js"},
		{"-c", "user.email=t@t", "-c", "user.name=t", "commit", "-q", "-m", "suite previa"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", room}, c...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}

	tk := task.Task{
		ID:          "T-092",
		Titulo:      "una fija y una nueva",
		Expone:      []string{"riderConfig(id)"},
		TocarSolo:   []string{"src/**"},
		ListoCuando: "node --test tests/suitsRiders.test.js tests/riderConfig.test.js",
	}
	ag := &agentePorLlamada{
		respuestas: []string{
			`{"imports":["import { test } from 'node:test';","import { riderConfig } from '../src/rider.js';"],"visible":["test('rider', () => { riderConfig('a'); });"],"hidden":["test('h', () => {});"]}`,
		},
	}

	hay, err := Run(context.Background(), room, Options{Agent: ag, Task: tk, Root: root, Lenguaje: "node"})
	if !hay || err != nil {
		t.Fatalf("hay=%v err=%v", hay, err)
	}
	if len(ag.pedidos) != 1 {
		t.Fatalf("llamadas = %d, quiero 1 (solo la prueba que faltaba)", len(ag.pedidos))
	}
	gotFija, _ := os.ReadFile(fija)
	if string(gotFija) != original {
		t.Errorf("la prueba fija fue alterada: %q", gotFija)
	}
	if _, err := os.Stat(filepath.Join(room, "tests", "riderConfig.test.js")); err != nil {
		t.Errorf("falta la segunda prueba: %v", err)
	}
}
