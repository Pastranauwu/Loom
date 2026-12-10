package dna

// ModularMonolith is the built-in archetype of modules under modules/<name>/
// with layers and one public gate; internal/fronteras checks its boundaries.
const ModularMonolith = "modular-monolith"

// palabrasSinModulos are the words that mark a spec as a CLI or a library:
// a new project that describes one does not get the modular monolith.
var palabrasSinModulos = []string{"cli", "command-line", "librería", "library", "sdk", "paquete", "package"}

// MonolitoPorDefecto decides whether a project gets modular-monolith on its
// own: only a new project (esVacio, the same criterion the skeleton uses,
// plan.Contexto.EsVacio) whose texts (feature, why and requirements of the
// spec) name none of palabrasSinModulos. Like the docker opt-in, it is a
// pure decision; saving it to the config is the caller's job.
//
// Idea: lowercase every text and look for each word as a whole word: the
// characters around it must not be letters or digits (unicode), so "cli"
// does not match "client" nor "package" match "packages"; a hyphen or
// punctuation around it is a boundary.
// Cases:
//   - esVacio false, any text → false
//   - esVacio true, "tienda en línea con pedidos y pagos" → true
//   - esVacio true, "una CLI para convertir archivos" → false
//   - esVacio true, "a command-line tool" → false
//   - esVacio true, "un SDK de pagos" → false
//   - esVacio true, "librería de fechas" → false
//   - esVacio true, "portal de clientes" → true (cli inside a word)
//   - esVacio true, "gestor de packages internos" → true
//   - esVacio true, no texts → true
//   - esVacio true, texts "app web", "expone un package de utilidades" → false (any text counts)
func MonolitoPorDefecto(esVacio bool, textos ...string) bool {
	panic("loom: sin implementar")
}
