package main

import (
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pastranauwu/loom/internal/loop"
	"github.com/Pastranauwu/loom/internal/state"
	"github.com/Pastranauwu/loom/internal/ui"
)

func TestConsultaContinuacionYPendiente(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(loop.RunsDir(root), "T-001", "consulta.json")
	c := consulta{Pedido: "h", Sesion: "s", Resumen: "un panel", Preguntas: []string{"¿borrar o archivar? (archivar)", "¿CSV? (no)"}}
	if err := guardarConsulta(p, c); err != nil {
		t.Fatal(err)
	}
	got, pend, err := consultaPendiente(root)
	if err != nil || got != p || len(pend.Preguntas) != 2 {
		t.Fatalf("pendiente = %q %v %v", got, pend, err)
	}
	pend.Respuestas = []string{"borrar", ""}
	if err := guardarConsulta(p, pend); err != nil {
		t.Fatal(err)
	}
	if _, _, err := consultaPendiente(root); err == nil {
		t.Error("ya contestada: no queda pendiente")
	}
	txt := pend.continuacion()
	if !strings.Contains(txt, "→ borrar") || !strings.Contains(txt, "→ (use your default)") || !strings.Contains(txt, "complete JSON") {
		t.Errorf("continuacion = %q", txt)
	}
	if s := (consulta{}).continuacion(); strings.Contains(s, "Answers") {
		t.Errorf("sin preguntas no hay bloque de respuestas: %q", s)
	}
}

func TestContestarTareaLaDejaPendienteConSuSesion(t *testing.T) {
	previo := out
	out = ui.New(io.Discard, false)
	t.Cleanup(func() { out = previo })
	root := t.TempDir()
	st := state.State{ID: "T-004", Estado: state.Detenida, Rama: "loom/T-004", Puerto: 4100, Commit: "abc", Sesion: "s-1", UltimoTurno: 900}
	if err := state.Save(root, st); err != nil {
		t.Fatal(err)
	}
	if err := contestarTarea(root, "T-004", "archivar"); err == nil {
		t.Error("sin pregunta pendiente debe fallar")
	}
	st.Consulta = "¿borrar o archivar?"
	if err := state.Save(root, st); err != nil {
		t.Fatal(err)
	}
	if err := contestarTarea(root, "T-004", "archivar"); err != nil {
		t.Fatal(err)
	}
	got, err := state.Get(root, "T-004")
	if err != nil || got.Estado != state.Pendiente || got.Consulta != "" || got.Sesion != "s-1" || got.UltimoTurno != 900 || got.Rama != st.Rama || got.Commit != "abc" {
		t.Errorf("estado = %+v %v", got, err)
	}
}
