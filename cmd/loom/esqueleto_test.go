package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pastranauwu/loom/internal/capturas"
	"github.com/Pastranauwu/loom/internal/ui"
)

func TestRechazoProveedorNoEsSesionMuerta(t *testing.T) {
	if !rechazoProveedor(errors.New("opencode: 429 Your project has exceeded its monthly spending cap")) {
		t.Error("un 429 se leyó como sesión muerta y relanzaría el prompt entero")
	}
	if rechazoProveedor(errors.New("exit status 1")) || rechazoProveedor(nil) {
		t.Error("un fallo sin rastro del proveedor debe seguir siendo sesión muerta")
	}
}

func TestCapturasDeBaseSeReusanMientrasLaBaseNoCambie(t *testing.T) {
	previo := out
	out = ui.New(&bytes.Buffer{}, false)
	defer func() { out = previo }()

	root, cuarto := t.TempDir(), t.TempDir()
	git := func(a ...string) string {
		t.Helper()
		b, err := exec.Command("git", append([]string{"-C", cuarto, "-c", "user.name=t", "-c", "user.email=t@t"}, a...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", a, b)
		}
		return strings.TrimSpace(string(b))
	}
	commit := func(texto string) string {
		if err := os.WriteFile(filepath.Join(cuarto, "app.txt"), []byte(texto), 0o644); err != nil {
			t.Fatal(err)
		}
		git("add", "-A")
		git("commit", "-qm", texto)
		return git("rev-parse", "HEAD")
	}
	git("init", "-q")
	tomas := 0
	var ultima string
	tomar := func(dir string) []string {
		tomas++
		ultima = filepath.Join(dir, "inicio.png")
		_ = os.MkdirAll(dir, 0o755)
		_ = os.WriteFile(ultima, []byte("png"), 0o644)
		return []string{ultima}
	}
	p := capturas.Pantallas{Levantar: "serve", URL: "http://localhost:$PORT", Rutas: []string{"/"}}
	pide := func(paso, c string, quiere int) {
		t.Helper()
		if f := capturasDeBase(root, cuarto, c, p, tomar); len(f) != 1 || f[0] != ultima {
			t.Fatalf("%s: capturas = %v", paso, f)
		}
		if tomas != quiere {
			t.Fatalf("%s: %d tomas, quiero %d", paso, tomas, quiere)
		}
	}
	uno := commit("uno")
	pide("primera", uno, 1)
	pide("misma base", uno, 1)
	os.Remove(ultima)
	pide("foto borrada", uno, 2)
	p.Rutas = []string{"/", "/otra"}
	pide("otras rutas", uno, 3)
	dos := commit("dos")
	pide("otra base", dos, 4)

	// cuarto con trabajo del arquitecto: las de la base siguen valiendo, pero
	// lo que se fotografíe ahora no se guarda como base
	os.WriteFile(filepath.Join(cuarto, "app.txt"), []byte("a medias"), 0o644)
	pide("sucio con caché", dos, 4)
	os.Remove(ultima)
	pide("sucio sin caché", dos, 5)
	pide("sucio no se guardó", dos, 6)
}
