package tui

import (
	"os"
	"path/filepath"
	"testing"
)

// una etapa anidada (el modelo dentro de la preparación del arquitecto)
// devuelve el panel a la de fuera al cerrar, y la de fuera lo borra
func TestAvanceAnidado(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".loom"), 0o755); err != nil {
		t.Fatal(err)
	}
	anotar, cerrar := AnotarAvance(root, "fuera")
	anotar("cuarto")
	_, cerrarDentro := AnotarAvance(root, "dentro")
	if ls := leerAvance(root, 3); len(ls) != 1 || ls[0] != "dentro" {
		t.Fatalf("dentro: %q", ls)
	}
	cerrarDentro()
	if ls := leerAvance(root, 3); len(ls) != 2 || ls[0] != "fuera" {
		t.Fatalf("al cerrar dentro: %q", ls)
	}
	cerrar()
	if ls := leerAvance(root, 3); ls != nil {
		t.Fatalf("al cerrar fuera: %q", ls)
	}
}
