package task

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

// repoConArchivos arma un repo git con los archivos dados: PruebaSinEscribir
// pregunta con `git ls-files`, y sin repo no opina.
func repoConArchivos(t *testing.T, archivos ...string) string {
	t.Helper()
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	for _, a := range archivos {
		abs := filepath.Join(dir, filepath.FromSlash(a))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte("// suite\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestPruebasSinEscribirListaTodasLasQueFaltan(t *testing.T) {
	dir := repoConArchivos(t)
	got := PruebasSinEscribir(dir, "npx vitest run tests/suitsRiders.test.js tests/riderConfig.test.js")
	quiero := []string{"tests/suitsRiders.test.js", "tests/riderConfig.test.js"}
	if !slices.Equal(got, quiero) {
		t.Fatalf("faltantes = %v, quiero %v", got, quiero)
	}
}

func TestPruebasSinEscribirSoloLasQueFaltan(t *testing.T) {
	dir := repoConArchivos(t, "tests/suitsRiders.test.js")
	got := PruebasSinEscribir(dir, "npx vitest run tests/suitsRiders.test.js tests/riderConfig.test.js")
	if !slices.Equal(got, []string{"tests/riderConfig.test.js"}) {
		t.Fatalf("faltantes = %v, quiero solo la segunda", got)
	}
}

func TestPruebasSinEscribirIgnoraComodinesYModulos(t *testing.T) {
	dir := repoConArchivos(t)
	// un módulo sin extensión no es un archivo de prueba nombrado: vitest
	// busca su compañero y el comando no afirma que exista.
	got := PruebasSinEscribir(dir, "npx vitest run src/core/types && node --test tests/*.test.js && go test ./internal/x")
	if len(got) != 0 {
		t.Fatalf("faltantes = %v, quiero ninguna", got)
	}
}

func TestPruebasSinEscribirAceptaRutaRelativaAUnCd(t *testing.T) {
	dir := repoConArchivos(t, "juego/tests/riderConfig.test.js")
	got := PruebasSinEscribir(dir, "cd juego && npx vitest run tests/riderConfig.test.js")
	if len(got) != 0 {
		t.Fatalf("faltantes = %v, quiero ninguna: la ruta existe bajo el cd", got)
	}
}

func TestPruebaSinEscribirDevuelveLaPrimera(t *testing.T) {
	dir := repoConArchivos(t)
	if got := PruebaSinEscribir(dir, "npx vitest run tests/suitsRiders.test.js tests/riderConfig.test.js"); got != "tests/suitsRiders.test.js" {
		t.Fatalf("primera faltante = %q, quiero tests/suitsRiders.test.js", got)
	}
}
