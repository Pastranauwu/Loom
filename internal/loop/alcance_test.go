package loop

import (
	"slices"
	"testing"

	"github.com/Pastranauwu/loom/internal/esqueleto"
)

func TestStubsPendientes(t *testing.T) {
	dir := repoConCommit(t)
	escribir(t, dir, "src/dialogos/Borrar.tsx", `throw new Error("`+esqueleto.Marca+`")`)
	escribir(t, dir, "src/dialogos/Borrar.test.tsx", `expect(() => f()).toThrow("`+esqueleto.Marca+`")`)
	escribir(t, dir, "src/otro/Ajeno.ts", `throw new Error("`+esqueleto.Marca+`")`)
	escribir(t, dir, "src/dialogos/Listo.tsx", `export const Listo = () => null`)

	got := stubsPendientes(dir, []string{"src/dialogos/**"})
	if !slices.Equal(got, []string{"src/dialogos/Borrar.tsx"}) {
		t.Fatalf("stubsPendientes = %v, quiero solo el stub del alcance que no es prueba", got)
	}
	if got := stubsPendientes(dir, nil); got != nil {
		t.Fatalf("sin tocar_solo no opina: %v", got)
	}
}
