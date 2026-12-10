package ship

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Pastranauwu/loom/internal/fronteras"
	"github.com/Pastranauwu/loom/internal/idioma"
)

func TestFronterasInactivo(t *testing.T) {
	if p, ok := pasoFronteras(false, []string{"x"}, []string{"a.go"}); ok || p != (Paso{}) {
		t.Fatalf("sin arquetipo no hay paso: %+v %v", p, ok)
	}
	if s := seccionFronteras(false, []string{"x"}); s != "" {
		t.Fatalf("sin arquetipo no hay sección: %q", s)
	}
}

func TestFronterasSinViolaciones(t *testing.T) {
	p, ok := pasoFronteras(true, nil, []string{"a.go"})
	if !ok || !p.OK || p.Nombre != "fronteras" || p.Detalle != fronteras.AvisoDatos() {
		t.Fatalf("paso = %+v %v", p, ok)
	}
	s := seccionFronteras(true, nil)
	if !strings.Contains(s, "## ") || !strings.Contains(s, fronteras.AvisoDatos()) || strings.Contains(s, "- [ ]") {
		t.Fatalf("sección = %q", s)
	}
}

func TestFronterasConViolaciones(t *testing.T) {
	vs := []string{"frontera uno", "frontera dos"}
	p, ok := pasoFronteras(true, vs, []string{"a.go"})
	if !ok || !p.OK {
		t.Fatalf("el paso nunca rechaza: %+v %v", p, ok)
	}
	cabecera := fmt.Sprintf(idioma.T("%d fronteras rotas"), len(vs))
	if !strings.HasPrefix(p.Detalle, cabecera) || !strings.Contains(p.Detalle, "frontera uno") ||
		!strings.Contains(p.Detalle, "frontera dos") || !strings.Contains(p.Detalle, fronteras.AvisoDatos()) {
		t.Fatalf("detalle = %q", p.Detalle)
	}
	s := seccionFronteras(true, vs)
	iUno, iDos := strings.Index(s, "- [ ] frontera uno"), strings.Index(s, "- [ ] frontera dos")
	if iUno < 0 || iDos < 0 || iUno > iDos {
		t.Fatalf("sección sin las dos líneas en orden: %q", s)
	}
	if strings.Count(s, "- [ ] ") != 2 || !strings.Contains(s[iDos:], fronteras.AvisoDatos()) {
		t.Fatalf("sección = %q", s)
	}
}

func TestFronterasLenguajeSinCubrir(t *testing.T) {
	p, ok := pasoFronteras(true, nil, []string{"lib.rs"})
	aviso := fronteras.AvisoNoCubiertos([]string{".rs"})
	if !ok || aviso == "" || !strings.Contains(p.Detalle, aviso) || !strings.Contains(p.Detalle, fronteras.AvisoDatos()) {
		t.Fatalf("paso = %+v aviso = %q", p, aviso)
	}
}
