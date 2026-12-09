package tui

import "testing"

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
