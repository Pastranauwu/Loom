package main

import (
	"io"
	"slices"
	"strings"
	"testing"
	_ "unsafe"

	"github.com/Pastranauwu/loom/internal/config"
	"github.com/Pastranauwu/loom/internal/dna"
	"github.com/Pastranauwu/loom/internal/fronteras"
	"github.com/Pastranauwu/loom/internal/graph"
	"github.com/Pastranauwu/loom/internal/ship"
	"github.com/Pastranauwu/loom/internal/spec"
	"github.com/Pastranauwu/loom/internal/topo"
	"github.com/Pastranauwu/loom/internal/ui"
)

//go:linkname pasoFronteras github.com/Pastranauwu/loom/internal/ship.pasoFronteras
func pasoFronteras(activo bool, violaciones, archivos []string) (ship.Paso, bool)

//go:linkname seccionFronteras github.com/Pastranauwu/loom/internal/ship.seccionFronteras
func seccionFronteras(activo bool, violaciones []string) string

func commitFronteras(t *testing.T, root, msg string) {
	t.Helper()
	if out, err := gitEn(root, "add", "-A"); err != nil {
		t.Fatalf("git add: %v\n%s", err, out)
	}
	if out, err := gitEn(root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-m", msg); err != nil {
		t.Fatalf("git commit: %v\n%s", err, out)
	}
}

func acoplamientoDe(m topo.Mapa, ruta string) int {
	for _, mod := range m.Modulos {
		if mod.Ruta == ruta && mod.Acoplamiento != nil {
			return *mod.Acoplamiento
		}
	}
	return -1
}

func TestFronterasE2E(t *testing.T) {
	out = ui.New(io.Discard, false)

	root, base := repoFronteras(t, map[string]string{
		"go.mod":                                "module ejemplo.test/tienda\n\ngo 1.22\n",
		"modules/pedidos/pedidos.go":            "package pedidos\n",
		"modules/pedidos/internal/repo/repo.go": "package repo\n",
		"modules/shared/dinero/dinero.go":       "package dinero\n",
		"modules/pagos/app/app.go":              "package app\n\nimport _ \"ejemplo.test/tienda/modules/pedidos\"\n",
	})
	escribirFronteras(t, root, ".loom/config.yml", "base: main\n")

	if err := runDNA(root, []string{"add", dna.ModularMonolith}); err != nil {
		t.Fatalf("runDNA add: %v", err)
	}
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	if !slices.Contains(cfg.DNA, dna.ModularMonolith) {
		t.Fatalf("dna = %v, quiero modular-monolith", cfg.DNA)
	}

	f := fronterasDe(cfg)
	if lineas := f(root, base); len(lineas) != 0 {
		t.Fatalf("sin cruces: lineas = %q, quiero nada", lineas)
	}

	escribirFronteras(t, root, "modules/pagos/app/app.go", `package app

import (
	_ "ejemplo.test/tienda/modules/pedidos"
	_ "ejemplo.test/tienda/modules/pedidos/internal/repo"
)
`)
	commitFronteras(t, root, "pagos cruza la frontera")

	lineas := f(root, base)
	if len(lineas) != 1 || !strings.Contains(lineas[0], "modules/pedidos") {
		t.Fatalf("lineas = %q, quiero una que nombre modules/pedidos", lineas)
	}

	paso, ok := pasoFronteras(true, lineas, []string{"modules/pagos/app/app.go"})
	if !ok || !paso.OK {
		t.Fatalf("paso = %+v %v, quiero consultivo y OK", paso, ok)
	}
	if !strings.Contains(paso.Detalle, lineas[0]) || !strings.Contains(paso.Detalle, fronteras.AvisoDatos()) {
		t.Fatalf("detalle = %q, quiero la violación y el aviso de datos", paso.Detalle)
	}

	if seccion := seccionFronteras(true, lineas); !strings.Contains(seccion, "- [ ] "+lineas[0]) {
		t.Fatalf("sección = %q, quiero la violación como pendiente", seccion)
	}

	g, _, err := graph.Update(root, t.TempDir())
	if err != nil {
		t.Fatalf("graph.Update: %v", err)
	}
	mapa := topo.Construir(topo.Entrada{Grafo: g, RaizModulos: "modules"})
	if n := acoplamientoDe(mapa, "modules/pedidos"); n != 1 {
		t.Fatalf("acoplamiento de modules/pedidos = %d, quiero 1", n)
	}

	if lista, cambio := activarModular(nil, true, &spec.Spec{Feature: "tienda en línea con pedidos y pagos"}); !cambio || !slices.Contains(lista, dna.ModularMonolith) {
		t.Fatalf("tienda nueva: lista = %v, cambio = %v", lista, cambio)
	}
	if lista, cambio := activarModular(nil, true, &spec.Spec{Feature: "una librería"}); cambio || len(lista) != 0 {
		t.Fatalf("librería: lista = %v, cambio = %v, quiero nada", lista, cambio)
	}

	if err := runDNA(root, []string{"rm", dna.ModularMonolith}); err != nil {
		t.Fatalf("runDNA rm: %v", err)
	}
	cfg, err = config.Load(root)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	if slices.Contains(cfg.DNA, dna.ModularMonolith) {
		t.Fatalf("dna = %v, quiero sin modular-monolith", cfg.DNA)
	}

	escribirFronteras(t, root, "modules/pagos/app/app.go", "package app\n\nimport _ \"ejemplo.test/tienda/modules/pedidos\"\n")
	commitFronteras(t, root, "pagos usa la puerta")
	if lineas := f(root, base); len(lineas) != 0 {
		t.Fatalf("corregido a la puerta: lineas = %q, quiero nada", lineas)
	}
}
