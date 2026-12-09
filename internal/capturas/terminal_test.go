package capturas

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCapturarTerminal(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("sin tmux")
	}
	p := Pantallas{Terminal: "printf hola; read x; printf adios; sleep 5", Rutas: []string{"Enter"}}
	if p.Vacia() || !p.EsTerminal() {
		t.Fatal("una TUI declarada no es vacía")
	}
	out := t.TempDir()
	fotos, err := CapturarTerminal(context.Background(), t.TempDir(), p, nil, out)
	if err != nil {
		t.Fatal(err)
	}
	if len(fotos) != 4 {
		t.Fatalf("2 pantallas × 2 tamaños, vino %v", fotos)
	}
	leer := func(n string) string { b, _ := os.ReadFile(filepath.Join(out, n)); return string(b) }
	if s := leer("00-inicio-80x24.txt"); !strings.Contains(s, "hola") || strings.Contains(s, "adios") {
		t.Fatalf("inicio: %q", s)
	}
	if s := leer(filepath.Base(fotos[2])); !strings.Contains(s, "adios") {
		t.Fatalf("tras Enter: %q", s)
	}
}
