package tui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Pastranauwu/loom/internal/config"
	"github.com/Pastranauwu/loom/internal/loop"
	"github.com/Pastranauwu/loom/internal/state"
	"github.com/Pastranauwu/loom/internal/task"
)

func TestListoLegible(t *testing.T) {
	casos := map[string]string{
		"go vet ./... && CGO_ENABLED=0 go build ./... && (go test -run '^TestCompilar$' ./internal/x)": "pasa TestCompilar en ./internal/x",
		"go test ./internal/y":                             "pasan las pruebas de ./internal/y",
		"bash v.sh && (pytest tests/test_a.py::test_b -q)": "pasa test_b en tests/test_a.py",
		"cd web && npx vitest run src/a.test.ts":           "pasan las pruebas de src/a.test.ts",
		"make check":                                       "make check",
	}
	for in, want := range casos {
		if got, _ := listoLegible(in); got != want {
			t.Errorf("%q: %q, quiero %q", in, got, want)
		}
	}
	if f := frases("Inserta encabezado; distribuye flujo. Cierra el ciclo."); len(f) != 3 || f[2] != "Cierra el ciclo" {
		t.Errorf("frases: %q", f)
	}
}

func repoConDetalle(t *testing.T, titulo string, intentos int, depende []string) string {
	t.Helper()
	root := t.TempDir()
	dir := config.TasksDir(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	tk := task.Task{
		Version:     1,
		ID:          "T-001",
		Titulo:      titulo,
		Porque:      "primero; segundo. tercero",
		ListoCuando: "go test ./internal/x",
		TocarSolo:   []string{"a.go", "b.go"},
		DependeDe:   depende,
		Peso:        "media",
	}
	if err := task.Save(dir, tk); err != nil {
		t.Fatal(err)
	}
	if err := state.Save(root, state.State{ID: "T-001", Estado: state.Detenida}); err != nil {
		t.Fatal(err)
	}
	inicio := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	var b strings.Builder
	for i := 1; i <= intentos; i++ {
		a := loop.Attempt{
			Intento:         i,
			Inicio:          inicio,
			Fin:             inicio.Add(65 * time.Second),
			SalidaCodigo:    entero(1),
			Fallo:           "FAIL TestX",
			Modelo:          "sonnet",
			Tokens:          loop.Tokens{CostoUSD: 0.42},
			ArchivosTocados: []string{"a.go", "b.go", "c.go"},
		}
		data, err := json.Marshal(a)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(data)
		b.WriteByte('\n')
	}
	runs := filepath.Join(loop.RunsDir(root), "T-001")
	if err := os.MkdirAll(runs, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runs, "attempts.jsonl"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// Recorrido del detalle con las teclas sobre un repo temporal: los tres
// bloques, el motivo del fallo y el despliegue de archivos con 'a'.
func TestDetalleRecorrido(t *testing.T) {
	root := repoConDetalle(t, "una tarea", 1, nil)
	m := boardModel{root: root, ancho: 80, alto: 24, params: DefaultPlasma(),
		detalleID: "T-001", detalle: detalleTarea(root, "T-001", 80, false)}

	v := stripANSI(m.View())
	for _, want := range []string{
		"Qué hace y por qué", "Cómo se verifica y qué puede tocar", "Intentos · 1",
		"Estado", "detenida", "Puede tocar", "a.go, b.go",
		"✗ FAIL TestX", "sonnet · 1m05s · 0.42 USD", "3 archivos · a despliega",
		"j/k desplaza · a archivos · d vuelve · q sale",
	} {
		if !strings.Contains(v, want) {
			t.Errorf("falta %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, "Espera a") {
		t.Errorf("depende_de vacío no debe dibujar Espera a:\n%s", v)
	}

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	m = next.(boardModel)
	expandido := strings.Join(textos(m.detalle), "\n")
	for _, f := range []string{"    a.go", "    b.go", "    c.go"} {
		if !strings.Contains(expandido, f) {
			t.Errorf("tras 'a' falta %q:\n%s", f, expandido)
		}
	}
	if strings.Contains(expandido, "3 archivos · a despliega") {
		t.Errorf("desplegado no debe contar los archivos:\n%s", expandido)
	}
}

func TestDetalleTituloLargoNoSeRecorta(t *testing.T) {
	root := repoConDetalle(t, strings.Repeat("título ", 30), 0, nil)
	ls := detalleTarea(root, "T-001", 80, false)
	cabecera := 0
	for _, l := range ls {
		if strings.Contains(l.texto, "título") {
			cabecera++
		}
		if strings.HasSuffix(strings.TrimRight(l.texto, " "), "…") {
			t.Errorf("el título no debe recortarse: %q", l.texto)
		}
	}
	if cabecera < 2 {
		t.Errorf("un título de 200 caracteres debe partirse en varias líneas, cabecera=%d", cabecera)
	}
}

func TestTableroEstrechoCortaCeldas(t *testing.T) {
	filas := []Fila{{ID: "T-001", Titulo: "título con acentos y 任务列表", Estado: state.Lista}}
	ls := encajarTablero(filas, "", "", "", nil, 40, 24)
	if texto := textoTablero(ls); !strings.Contains(texto, "q sale") {
		t.Errorf("la ayuda debe seguir visible:\n%s", texto)
	}
	for _, l := range ls {
		if n := lipgloss.Width(l.texto); n > 36 {
			t.Errorf("línea de %d celdas en una terminal de 40: %q", n, l.texto)
		}
	}
}

func TestDetalleLargoDesplaza(t *testing.T) {
	root := repoConDetalle(t, "larga", 60, nil)
	m := boardModel{root: root, ancho: 80, alto: 24, params: DefaultPlasma(),
		detalleID: "T-001", detalle: detalleTarea(root, "T-001", 80, false)}

	if v := stripANSI(m.View()); !strings.Contains(v, "líneas más abajo") || !strings.Contains(v, "q sale") {
		t.Errorf("faltan el indicador de abajo o la ayuda:\n%s", v)
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = next.(boardModel)
	if v := stripANSI(m.View()); !strings.Contains(v, "↑ 1 líneas más arriba") {
		t.Errorf("tras j falta el indicador de arriba:\n%s", v)
	}
}
