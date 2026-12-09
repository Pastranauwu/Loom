package esqueleto

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pastranauwu/loom/internal/idioma"
)

func TestBloquesALinea(t *testing.T) {
	src := "  /**\n   * Suma dos números.\n   *\n   * Idea: a+b\n   */\n  export function f() {}\n/** una */ const x = 1\n"
	got := bloquesALinea(src)
	want := "  // Suma dos números.\n  //\n  // Idea: a+b\n  export function f() {}\n// una\nconst x = 1\n"
	if got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	if sin := "/** abierto\n * nunca cierra\n"; bloquesALinea(sin) != sin {
		t.Fatal("un bloque sin cerrar cambió")
	}
}

func TestNormalizarEtiquetas(t *testing.T) {
	dir := t.TempDir()
	src := "/**\n * **Idea:** pila\n * Cases (with mocks): 1 → 2\n */\nfunction f() { throw new Error(\"" + Marca + "\") }\n"
	py := "# Ejemplos: 1 → 2\n# idea : pila\ndef f():\n    raise NotImplementedError(\"" + Marca + "\")\n"
	viejo := "/** no se toca */\n"
	for f, s := range map[string]string{"a.ts": src, "b.py": py, "c.ts": viejo + Marca} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	normalizar(dir, []string{"a.ts", "b.py", "c.ts"}, map[string]bool{"c.ts": true})
	a, _ := os.ReadFile(filepath.Join(dir, "a.ts"))
	if strings.Contains(string(a), "/**") || !idioma.Tiene(string(a), idioma.Idea) || !strings.Contains(string(a), "// Cases: 1 → 2") {
		t.Fatalf("a.ts sin normalizar:\n%s", a)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "b.py"))
	if !strings.Contains(string(b), "# Casos: 1 → 2") || !strings.Contains(string(b), "# Idea: pila") {
		t.Fatalf("b.py sin normalizar:\n%s", b)
	}
	c, _ := os.ReadFile(filepath.Join(dir, "c.ts"))
	if !strings.HasPrefix(string(c), viejo) {
		t.Fatal("un archivo previo cambió")
	}
}
