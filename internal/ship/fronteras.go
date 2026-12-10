package ship

// pasoFronteras is the advisory "fronteras" step of the exit gate for a
// project with modular-monolith in its DNA: it never rejects (OK is always
// true) and its Detalle makes the boundary state visible. violaciones are
// the lines the task loop saved in state.State.Fronteras; archivos are the
// files of the task's diff. activo false means the step does not exist.
//
// Idea: when activo is false return (Paso{}, false). Otherwise the detail
// joins three parts with " · ": the count of saved violations through
// idioma.T("%d fronteras rotas") followed by the lines joined with "; "
// (only if there are any), the warning AvisoNoCubiertos gives for the
// uncovered extensions NoCubiertos finds in archivos (only if not empty),
// and always the AvisoDatos text. Name "fronteras", OK true.
// Cases:
//   - activo false → (Paso{}, false)
//   - activo, no violations, [a.go] → OK true, Detalle == fronteras.AvisoDatos()
//   - activo, 2 violations, [a.go] → Detalle starts with the "2 fronteras rotas" text and contains both lines and AvisoDatos
//   - activo, no violations, [lib.rs] → Detalle contains AvisoNoCubiertos([".rs"]) and AvisoDatos
func pasoFronteras(activo bool, violaciones, archivos []string) (Paso, bool) {
	panic("loom: sin implementar")
}

// seccionFronteras is the handoff section of a modular monolith, appended
// after the body of generarHandoff; empty when activo is false.
//
// Idea: "\n## Fronteras\n" (through idioma.T for the title text), then one
// "- [ ] <violación>" line per violation (pending work), then a line
// "- " + fronteras.AvisoDatos(). Deterministic: same input, same bytes.
// Cases:
//   - activo false → ""
//   - activo, nil → contains "## " and AvisoDatos, no "- [ ]"
//   - activo, 2 violations → two "- [ ] " lines in the given order, then AvisoDatos
func seccionFronteras(activo bool, violaciones []string) string {
	panic("loom: sin implementar")
}
