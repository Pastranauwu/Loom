package tui

import (
	"encoding/json"
	"fmt"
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

func repoDetalleVista(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	dir := config.TasksDir(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	titulo := string([]rune(strings.Repeat("árbol de decisión con acentos ", 10))[:150])
	tk := task.Task{
		Version:     1,
		ID:          "T-001",
		Titulo:      titulo,
		Porque:      "guarda el pedido. avisa al cliente",
		ListoCuando: "go test -run ^TestX$ ./internal/x",
		TocarSolo:   []string{"internal/x/x.go", "internal/x/y.go"},
		Peso:        "media",
	}
	if err := os.WriteFile(filepath.Join(dir, "T-001.md"), tk.Marshal(), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := state.Save(root, state.State{ID: "T-001", Estado: state.Detenida}); err != nil {
		t.Fatal(err)
	}

	inicio := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	muchos := make([]string, 40)
	for i := range muchos {
		muchos[i] = fmt.Sprintf("archivo%02d.go", i+1)
	}
	intentos := []loop.Attempt{
		{Intento: 1, Inicio: inicio, Fin: inicio.Add(65 * time.Second), SalidaCodigo: entero(1),
			Fallo: "FAIL TestX", Modelo: "sonnet", Tokens: loop.Tokens{CostoUSD: 0.42},
			ArchivosTocados: []string{"a.go", "b.go", "c.go"}},
		{Intento: 2, SalidaCodigo: entero(1), RevertidosFueraDeAlcance: []string{"d.go"}},
		{Intento: 3, SalidaCodigo: entero(1), ArchivosTocados: muchos},
	}
	var b strings.Builder
	for _, a := range intentos {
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

func TestDetalleVista(t *testing.T) {
	root := repoDetalleVista(t)
	filas, err := Tablero(root)
	if err != nil {
		t.Fatal(err)
	}
	m := boardModel{root: root, filas: filas, todas: filas, ancho: 80, alto: 24, params: DefaultPlasma()}
	next, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m = next.(boardModel)
	m, _ = teclas(m, "d")
	if m.detalleID != "T-001" {
		t.Fatalf("d no abrió el detalle de T-001: %q", m.detalleID)
	}

	v := stripANSI(m.View())
	i1 := strings.Index(v, "Qué hace y por qué")
	i2 := strings.Index(v, "Cómo se verifica y qué puede tocar")
	i3 := strings.Index(v, "Intentos · 3")
	if i1 < 0 || i2 < 0 || i3 < 0 || !(i1 < i2 && i2 < i3) {
		t.Errorf("los bloques no aparecen en orden (%d, %d, %d):\n%s", i1, i2, i3, v)
	}
	for _, want := range []string{"Termina cuando", "Puede tocar"} {
		if !strings.Contains(v, want) {
			t.Errorf("falta la etiqueta llana %q:\n%s", want, v)
		}
	}
	for _, proscrito := range []string{"listo_cuando", "tocar_solo", "Espera a"} {
		if strings.Contains(v, proscrito) {
			t.Errorf("no debe verse el campo crudo %q:\n%s", proscrito, v)
		}
	}

	ls := textos(m.detalle)
	idx := -1
	for i, l := range ls {
		if strings.Contains(l, "FAIL TestX") {
			idx = i
			break
		}
	}
	if idx < 0 || !strings.Contains(ls[idx], "✗") {
		t.Fatalf("el intento 1 no abre con ✗: %q", ls)
	}
	if idx+1 >= len(ls) || !strings.Contains(ls[idx+1], "0.42 USD") || strings.Contains(ls[idx+1], "tokens") {
		t.Errorf("bajo el intento 1 falta '0.42 USD' o sobra 'tokens': %q", ls[idx+1:])
	}
	detalle := strings.Join(ls, "\n")
	for _, want := range []string{"salió de su alcance", "falló sin motivo registrado", "3 archivos"} {
		if !strings.Contains(detalle, want) {
			t.Errorf("falta %q en el detalle:\n%s", want, detalle)
		}
	}

	m, _ = teclas(m, "a")
	if !m.archivos {
		t.Fatal("'a' no desplegó los archivos")
	}
	if desplegado := strings.Join(textos(m.detalle), "\n"); !strings.Contains(desplegado, "    a.go") {
		t.Errorf("tras 'a' no se ve la ruta del primer archivo:\n%s", desplegado)
	}

	v = stripANSI(m.View())
	if !strings.Contains(v, "↓") || !strings.Contains(v, "líneas más abajo") {
		t.Errorf("el detalle largo debe indicar más abajo:\n%s", v)
	}

	m, _ = teclas(m, "jjj")
	v = stripANSI(m.View())
	if !strings.Contains(v, "↑") || !strings.Contains(v, "líneas más arriba") {
		t.Errorf("tras 'j' debe indicar líneas más arriba:\n%s", v)
	}

	lineas := strings.Split(v, "\n")
	ultima := ""
	for _, l := range lineas {
		if strings.ContainsAny(l, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ") {
			ultima = l
		}
	}
	if !strings.Contains(ultima, "q sale") {
		t.Errorf("la ayuda no está en la última línea con texto: %q", ultima)
	}
	if len(lineas) > 24 {
		t.Errorf("%d líneas no caben en 24", len(lineas))
	}
	for _, l := range lineas {
		if w := lipgloss.Width(l); w > 80 {
			t.Errorf("línea de %d celdas en una terminal de 80: %q", w, l)
		}
	}

	p := panelModel{root: t.TempDir(), ancho: 40, alto: 24, filas: []Fila{
		{ID: "T-001", Titulo: "任务 árbol de módulos y dependencias profundas del repositorio", Estado: state.Lista},
	}}
	pv := stripANSI(p.View())
	if !strings.Contains(pv, "T-001") {
		t.Errorf("el panel no lista la tarea:\n%s", pv)
	}
	for _, l := range strings.Split(pv, "\n") {
		if w := lipgloss.Width(l); w > 40 {
			t.Errorf("panel en 40: línea de %d celdas: %q", w, l)
		}
	}
}
