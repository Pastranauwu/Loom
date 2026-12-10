// Package fronteras finds the imports that cross a module boundary of a
// modular monolith, as pure functions over the import graph.
package fronteras

import (
	"github.com/Pastranauwu/loom/internal/dna"
	"github.com/Pastranauwu/loom/internal/graph"
)

// Arquetipo is the DNA name that turns the check on.
const Arquetipo = dna.ModularMonolith

// RaizPorDefecto is the modules root when the config does not set one.
const RaizPorDefecto = "modules"

// Compartido is the shared kernel's module name under the root.
const Compartido = "shared"

// Violacion is one import that crosses a module boundary by the wrong door.
type Violacion struct {
	Archivo string `json:"archivo"` // repo-relative file that imports
	Import  string `json:"import"`  // resolved graph key it imports
	Puerta  string `json:"puerta"`  // gate it should have used; empty when no import of that module is allowed (shared importing a module)
}

// Activo says whether the modular-monolith archetype is among the project's DNA.
//
// Idea: exact name match against Arquetipo, no trimming of case.
// Cases:
//   - []string{"crash-early", "modular-monolith"} → true
//   - []string{"crash-early"} → false
//   - nil → false
func Activo(dna []string) bool {
	panic("loom: sin implementar")
}

// Violaciones returns every boundary violation in the graph, sorted by file
// and then by import. raiz is the modules root without trailing slash
// ("" means RaizPorDefecto).
//
// Idea: the module of a key is its second segment when the key starts with
// raiz+"/" and has at least two segments ("modules/pedidos/app/x" → pedidos);
// files directly in raiz or outside it belong to no module. The gate of
// module m is raiz/m; the graph keys a Go package by its directory, a TS
// index.* and a Python __init__ also by their directory, so the keys
// raiz/m, raiz/m/index and raiz/m/__init__ all count as the gate. For each
// file and each of its imports that falls in a module m:
// importing file in m → allowed; importing file in shared and m != shared →
// violation with empty Puerta; importing file in another module and m ==
// shared → allowed; any other case → allowed only if the key is the gate,
// else violation with Puerta raiz/m. Imports outside raiz are ignored.
// A nil graph returns nil.
// Cases:
//   - modules/pagos/app/x.go imports modules/pedidos/internal/repo → {modules/pagos/app/x.go, modules/pedidos/internal/repo, modules/pedidos}
//   - modules/pagos/app/x.go imports modules/pedidos → none
//   - modules/pagos/app/x.ts imports modules/pedidos/index → none
//   - modules/pagos/app/x.py imports modules/pedidos/domain/orden → violation with Puerta modules/pedidos
//   - modules/pagos/app/x.go imports modules/pagos/internal/repo → none (own module)
//   - modules/pagos/app/x.go imports modules/shared/dinero → none
//   - modules/shared/x.go imports modules/pedidos → violation with Puerta ""
//   - cmd/app/main.go imports modules/pedidos/internal/repo → violation with Puerta modules/pedidos
//   - cmd/app/main.go imports modules/shared/dinero → violation with Puerta modules/shared
//   - cmd/app/main.go imports internal/util → none (outside raiz)
//   - raiz "src/mods": src/mods/a/x.go imports src/mods/b/internal/y → violation with Puerta src/mods/b
//   - nil graph → nil
func Violaciones(g *graph.Graph, raiz string) []Violacion {
	panic("loom: sin implementar")
}

// Introducidas keeps the violations whose file is among the changed files,
// in the same order: the ones the current diff is responsible for.
//
// Idea: set of cambiados, filter by Archivo.
// Cases:
//   - vs in a.go and b.go, cambiados [b.go] → only the b.go one
//   - cambiados empty → nil
func Introducidas(vs []Violacion, cambiados []string) []Violacion {
	panic("loom: sin implementar")
}

// NoCubiertos returns, sorted and without repeats, the extensions of the
// changed source files whose boundaries this package cannot verify: code
// files that are not .go, .ts, .tsx, .js, .jsx, .mjs or .py.
//
// Idea: only known code extensions count as uncovered (.rs, .java, .kt,
// .rb, .php, .cs, .swift, .c, .cc, .cpp, .h, .scala, .ex, .exs); docs,
// config and data files are ignored, so a diff of README and yml says
// nothing. Test files are not special.
// Cases:
//   - [src/lib.rs, a.go] → [".rs"]
//   - [a.go, b.ts, c.py, README.md, x.yml] → nil
//   - [x.rs, y.rs, z.java] → [".java", ".rs"]
func NoCubiertos(archivos []string) []string {
	panic("loom: sin implementar")
}

// Mensaje is the human line of one violation, through idioma.T, lowercase
// and without final period.
//
// Idea: "frontera rota · %s importa %s · usa %s" with the importing file's
// directory, the import and the gate; with empty Puerta,
// "frontera rota · %s importa %s · el núcleo compartido no importa otros módulos".
// Both texts get their English version in internal/idioma.
// Cases:
//   - {modules/pagos/app/x.go, modules/pedidos/internal/repo, modules/pedidos} → "frontera rota · modules/pagos/app importa modules/pedidos/internal/repo · usa modules/pedidos" (Spanish)
//   - {modules/shared/x.go, modules/pedidos, ""} → "frontera rota · modules/shared importa modules/pedidos · el núcleo compartido no importa otros módulos" (Spanish)
func Mensaje(v Violacion) string {
	panic("loom: sin implementar")
}

// AvisoNoCubiertos is the warning for a diff that touches languages the
// check does not cover, through idioma.T; empty when exts is empty.
//
// Idea: "fronteras sin verificar en %s · revisa a mano que no crucen módulos"
// with the extensions joined by ", ".
// Cases:
//   - [".rs"] → "fronteras sin verificar en .rs · revisa a mano que no crucen módulos" (Spanish)
//   - nil → ""
func AvisoNoCubiertos(exts []string) string {
	panic("loom: sin implementar")
}

// AvisoDatos is the fixed declaration that data ownership between modules
// is not checked by code, through idioma.T.
//
// Idea: "dueño de los datos sin verificar · ningún chequeo impide que un módulo lea o escriba tablas de otro"
// Cases:
//   - Spanish → that exact text; English → its translation, non-empty and different
func AvisoDatos() string {
	panic("loom: sin implementar")
}

// Acoplamiento counts, for every module under raiz that has at least one
// file in the graph, how many other modules import its gate. Code outside
// raiz does not count; a module never counts itself. raiz "" means
// RaizPorDefecto; a nil graph returns an empty map.
//
// Idea: same module and gate rules as Violaciones; for each file in module
// A and each import that is the gate of module B != A, add A to the set of
// B; the result maps "raiz/B" to the size of the set, with 0 for modules
// nobody imports.
// Cases:
//   - pagos and envios import modules/pedidos, cmd/main.go imports modules/pagos → {modules/pedidos: 2, modules/pagos: 0, modules/envios: 0}
//   - pagos imports modules/pedidos twice from two files → modules/pedidos: 1
//   - pagos imports modules/pedidos/internal/repo (not the gate) → modules/pedidos: 0
func Acoplamiento(g *graph.Graph, raiz string) map[string]int {
	panic("loom: sin implementar")
}
