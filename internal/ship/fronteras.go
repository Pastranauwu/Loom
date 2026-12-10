package ship

import (
	"fmt"
	"strings"

	"github.com/Pastranauwu/loom/internal/fronteras"
	"github.com/Pastranauwu/loom/internal/idioma"
)

// pasoFronteras is the advisory boundary step: it never rejects (OK is
// always true) and its Detalle makes the boundary state visible.
func pasoFronteras(activo bool, violaciones, archivos []string) (Paso, bool) {
	if !activo {
		return Paso{}, false
	}
	var partes []string
	if len(violaciones) > 0 {
		partes = append(partes, fmt.Sprintf(idioma.T("%d fronteras rotas"), len(violaciones))+" · "+strings.Join(violaciones, "; "))
	}
	if aviso := fronteras.AvisoNoCubiertos(fronteras.NoCubiertos(archivos)); aviso != "" {
		partes = append(partes, aviso)
	}
	partes = append(partes, fronteras.AvisoDatos())
	return Paso{Nombre: "fronteras", OK: true, Detalle: strings.Join(partes, " · ")}, true
}

// seccionFronteras is the handoff section of a modular monolith; empty when
// activo is false.
func seccionFronteras(activo bool, violaciones []string) string {
	if !activo {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n## " + idioma.T("Fronteras") + "\n")
	for _, v := range violaciones {
		b.WriteString("- [ ] " + v + "\n")
	}
	b.WriteString("- " + fronteras.AvisoDatos() + "\n")
	return b.String()
}
