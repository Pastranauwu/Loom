package esqueleto

import (
	"strings"
	"testing"

	"github.com/Pastranauwu/loom/internal/plan"
)

func TestPromptModular(t *testing.T) {
	sin := Prompt(Pedido{Texto: "una tienda"}, plan.Contexto{})
	if strings.Contains(sin, "modules/<name>/") {
		t.Error("sin Modular el prompt no debe pedir modules/<name>/")
	}

	con := Prompt(Pedido{Texto: "una tienda", Modular: true}, plan.Contexto{})
	for _, frag := range []string{"modules/<name>/", "domain/", "app/", "adapters/", "modules/shared", "modules/<name>/migrations/"} {
		if !strings.Contains(con, frag) {
			t.Errorf("falta %q en el prompt modular", frag)
		}
	}

	custom := Prompt(Pedido{Texto: "una tienda", Modular: true, RaizModulos: "src/mods"}, plan.Contexto{})
	if !strings.Contains(custom, "src/mods/<name>/") || !strings.Contains(custom, "src/mods/shared") {
		t.Errorf("RaizModulos no se usó en el prompt:\n%s", custom)
	}
	if strings.Contains(custom, "modules/<name>/") {
		t.Errorf("el prompt sigue usando modules/<name>/ con raíz custom:\n%s", custom)
	}
}
