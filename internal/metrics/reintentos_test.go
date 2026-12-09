package metrics

import (
	"testing"

	"github.com/Pastranauwu/loom/internal/loop"
)

func TestReintentosListaCausas(t *testing.T) {
	uno, cero := 1, 0
	d := Datos{Attempts: map[string][]loop.Attempt{
		"T-001": {{SalidaCodigo: &cero}},
		"T-002": {
			{SalidaCodigo: &uno, Fallo: "x_test.go:12: want 3 got 2"},
			{SalidaCodigo: &uno, Fallo: "x_test.go:12: want 3 got 2"},
			{SalidaCodigo: &cero, Revision: &loop.Revision{Cambios: "falta el caso vacío\nmás"}},
			{SalidaCodigo: &cero, Revision: &loop.Revision{Aprobada: true}},
		},
		"T-003": {{ErrorAgente: "429 rate limit"}, {SalidaCodigo: &cero}},
	}}
	r := Reintentos(d)
	if len(r) != 2 || r[0].ID != "T-002" || r[0].Intentos != 4 || r[1].ID != "T-003" {
		t.Fatalf("orden o filtro: %+v", r)
	}
	want := []string{"listo_cuando: x_test.go:12: want 3 got 2", "revisor: falta el caso vacío"}
	if len(r[0].Causas) != 2 || r[0].Causas[0] != want[0] || r[0].Causas[1] != want[1] {
		t.Fatalf("causas: %q", r[0].Causas)
	}
	if r[1].Causas[0] != "agente: 429 rate limit" {
		t.Fatalf("causa del agente: %q", r[1].Causas)
	}
}
