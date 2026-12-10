package tui

import (
	"strconv"
	"testing"
	"time"

	"github.com/Pastranauwu/loom/internal/loop"
)

func entero(n int) *int { return &n }

func TestMotivoFallo(t *testing.T) {
	casos := []struct {
		nombre string
		a      loop.Attempt
		quiero string
	}{
		{"el fallo gana al error del agente", loop.Attempt{Fallo: "  --- FAIL: TestX  ", ErrorAgente: "boom"}, "--- FAIL: TestX"},
		{"sin fallo, el error del agente", loop.Attempt{ErrorAgente: "exit 1: modelo no existe"}, "exit 1: modelo no existe"},
		{"revisor que pidió cambios", loop.Attempt{Revision: &loop.Revision{Aprobada: false, Cambios: "falta el caso vacío"}}, "el revisor pidió cambios: falta el caso vacío"},
		{"revertidos fuera de alcance", loop.Attempt{RevertidosFueraDeAlcance: []string{"a.go", "b.go"}}, "salió de su alcance: a.go, b.go"},
		{"nada registrado", loop.Attempt{Revision: &loop.Revision{Aprobada: true}}, "falló sin motivo registrado"},
	}
	for _, c := range casos {
		if got := motivoFallo(c.a); got != c.quiero {
			t.Errorf("%s: %q, quiero %q", c.nombre, got, c.quiero)
		}
	}
}

func TestIntentoAprobado(t *testing.T) {
	casos := []struct {
		nombre string
		a      loop.Attempt
		quiero bool
	}{
		{"verde sin revisor", loop.Attempt{SalidaCodigo: entero(0)}, true},
		{"el revisor pidió cambios", loop.Attempt{SalidaCodigo: entero(0), Revision: &loop.Revision{Aprobada: false}}, false},
		{"salida distinta de cero", loop.Attempt{SalidaCodigo: entero(1)}, false},
		{"salida sin medir", loop.Attempt{}, false},
	}
	for _, c := range casos {
		if got := intentoAprobado(c.a); got != c.quiero {
			t.Errorf("%s: %v, quiero %v", c.nombre, got, c.quiero)
		}
	}
}

func TestMarcaIntento(t *testing.T) {
	casos := []struct {
		aprobado, plano bool
		quiero          string
	}{
		{true, false, "✓"},
		{false, false, "✗"},
		{true, true, "ok"},
		{false, true, "x"},
	}
	for _, c := range casos {
		if got := marcaIntento(c.aprobado, c.plano); got != c.quiero {
			t.Errorf("marcaIntento(%v,%v) = %q, quiero %q", c.aprobado, c.plano, got, c.quiero)
		}
	}
}

func TestResumenIntento(t *testing.T) {
	inicio := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	casos := []struct {
		nombre string
		a      loop.Attempt
		quiero string
	}{
		{"modelo, duración y costo", loop.Attempt{Modelo: "sonnet", Inicio: inicio, Fin: inicio.Add(125 * time.Second), Tokens: loop.Tokens{CostoUSD: 0.4234}}, "sonnet · 2m05s · 0.42 USD"},
		{"sin costo, tokens", loop.Attempt{Modelo: "sonnet", Inicio: inicio, Fin: inicio.Add(30 * time.Second), Tokens: loop.Tokens{Entrada: 1200, Salida: 300}}, "sonnet · 30s · 1200↑/300↓ tokens"},
		{"costo mínimo", loop.Attempt{Tokens: loop.Tokens{CostoUSD: 0.004}}, "<0.01 USD"},
		{"nada", loop.Attempt{}, ""},
	}
	for _, c := range casos {
		if got := resumenIntento(c.a); got != c.quiero {
			t.Errorf("%s: %q, quiero %q", c.nombre, got, c.quiero)
		}
	}
}

func TestCortarCeldas(t *testing.T) {
	casos := []struct {
		s      string
		ancho  int
		quiero string
	}{
		{"hola", 10, "hola"},
		{"árbol de módulos", 8, "árbol d…"},
		{"任务列表测试", 5, "任务…"},
		{"abc", 0, "abc"},
		{"abcdef", 1, "…"},
	}
	for _, c := range casos {
		if got := cortarCeldas(c.s, c.ancho); got != c.quiero {
			t.Errorf("cortarCeldas(%q,%d) = %q, quiero %q", c.s, c.ancho, got, c.quiero)
		}
	}
}

func lineasDetalle(n int) []lineaSticker {
	ls := make([]lineaSticker, n)
	for i := range ls {
		ls[i] = lineaSticker{texto: strconv.Itoa(i)}
	}
	return ls
}

func textos(ls []lineaSticker) []string {
	out := make([]string, len(ls))
	for i, l := range ls {
		out[i] = l.texto
	}
	return out
}

func iguales(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestEncajarDetalle(t *testing.T) {
	casos := []struct {
		nombre     string
		total      int
		desplazado int
		alto       int
		quiero     []string
		quieroDesp int
	}{
		{"cabe entero", 5, 0, 10, []string{"0", "1", "2", "3", "4"}, 0},
		{"desde arriba", 30, 0, 10, append(append([]string{""}, textos(lineasDetalle(8))...), "↓ 22 líneas más abajo"), 0},
		{"pasado el final", 30, 99, 10, append(append([]string{"↑ 22 líneas más arriba"}, textos(lineasDetalle(30)[22:])...), ""), 22},
		{"a media lista", 30, 5, 10, append(append([]string{"↑ 5 líneas más arriba"}, textos(lineasDetalle(30)[5:13])...), "↓ 17 líneas más abajo"), 5},
		{"alto cero", 30, 0, 0, textos(lineasDetalle(30)), 0},
	}
	for _, c := range casos {
		ls, desp := encajarDetalle(lineasDetalle(c.total), c.desplazado, c.alto)
		if !iguales(textos(ls), c.quiero) {
			t.Errorf("%s: líneas %q, quiero %q", c.nombre, textos(ls), c.quiero)
		}
		if desp != c.quieroDesp {
			t.Errorf("%s: desplazado %d, quiero %d", c.nombre, desp, c.quieroDesp)
		}
	}
}
