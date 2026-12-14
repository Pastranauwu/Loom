package examiner

import (
	"testing"

	"github.com/Pastranauwu/loom/internal/task"
)

func TestRutasUnaPorArchivoNombrado(t *testing.T) {
	tk := task.Task{ListoCuando: "node --test tests/suitsRiders.test.js tests/riderConfig.test.js"}
	rs := Rutas(tk, "node")
	quiero := []Ruta{
		{Visible: "tests/suitsRiders.test.js", Oculta: "tests/loom_hidden_suitsRiders.test.js"},
		{Visible: "tests/riderConfig.test.js", Oculta: "tests/loom_hidden_riderConfig.test.js"},
	}
	if len(rs) != len(quiero) {
		t.Fatalf("rutas = %v, quiero %v", rs, quiero)
	}
	for i := range quiero {
		if rs[i] != quiero[i] {
			t.Fatalf("ruta %d = %v, quiero %v", i, rs[i], quiero[i])
		}
	}
}

func TestRutasNombradasSinNombradosEstaVacia(t *testing.T) {
	// un comodín no nombra ningún archivo: el comando no afirma que exista
	tk := task.Task{ListoCuando: "node --test tests/*.test.js", TocarSolo: []string{"src/**"}}
	if rs := RutasNombradas(tk, "node"); len(rs) != 0 {
		t.Fatalf("nombradas = %v, quiero ninguna", rs)
	}
	// sin nombradas, el examen cae al par por defecto del lenguaje
	rs := Rutas(tk, "node")
	if len(rs) != 1 || rs[0].Visible != "src/loom_visible.test.ts" || rs[0].Oculta != "src/loom_hidden.test.ts" {
		t.Fatalf("rutas = %v, quiero el par por defecto en src/", rs)
	}
}

func TestRutasSinNombradosUsaElParPorDefectoDeGo(t *testing.T) {
	tk := task.Task{TocarSolo: []string{"internal/wol/**"}, ListoCuando: "go test ./internal/wol"}
	rs := Rutas(tk, "go")
	if len(rs) != 1 || rs[0].Visible != "internal/wol/loom_visible_test.go" || rs[0].Oculta != "internal/wol/loom_hidden_test.go" {
		t.Fatalf("rutas = %v, quiero el par por defecto de Go", rs)
	}
}

func TestRutasConCdYEntradaDeTocarSolo(t *testing.T) {
	tk := task.Task{ListoCuando: "cd web && npx vitest run src/a.test.ts", TocarSolo: []string{"web/src/a.ts"}}
	rs := Rutas(tk, "node")
	if len(rs) != 1 || rs[0].Visible != "web/src/a.test.ts" || rs[0].Oculta != "web/src/loom_hidden_a.test.ts" {
		t.Fatalf("rutas = %v, quiero web/src/a.test.ts con su oculta al lado", rs)
	}
	// la entrada de tocar_solo que nombra la prueba manda sobre la del comando
	tk = task.Task{ListoCuando: "npx vitest run src/a.test.ts", TocarSolo: []string{"web/src/a.test.ts"}}
	rs = Rutas(tk, "node")
	if len(rs) != 1 || rs[0].Visible != "web/src/a.test.ts" {
		t.Fatalf("rutas = %v, quiero la ruta de tocar_solo", rs)
	}
}

func TestRutasEsqueletoUneExamenVisibleSinDuplicar(t *testing.T) {
	tk := task.Task{ExamenEsqueleto: true, ExamenVisible: "tests/doble.test.js", ListoCuando: "node --test tests/doble.test.js tests/extra.test.js"}
	rs := Rutas(tk, "node")
	quiero := []string{"tests/doble.test.js", "tests/extra.test.js"}
	if len(rs) != len(quiero) {
		t.Fatalf("rutas = %v, quiero %v", rs, quiero)
	}
	for i, v := range quiero {
		if rs[i].Visible != v {
			t.Fatalf("ruta %d = %v, quiero %s", i, rs[i], v)
		}
	}
}

func TestRutasModuloSinExtensionTomaUnSoloCompanero(t *testing.T) {
	// vitest busca el compañero del módulo: un solo archivo, no los cinco
	// candidatos que inventa ArchivosDePrueba
	tk := task.Task{ListoCuando: "npx vitest run src/core/types"}
	rs := Rutas(tk, "node")
	if len(rs) != 1 || rs[0].Visible != "src/core/types.test.ts" {
		t.Fatalf("rutas = %v, quiero solo src/core/types.test.ts", rs)
	}
}

func TestRutasOcultaPorLenguaje(t *testing.T) {
	casos := []struct {
		lenguaje string
		visible  string
		oculta   string
	}{
		{"python", "backend/tests/test_suma.py", "backend/tests/test_loom_hidden_suma.py"},
		{"rust", "crates/core/tests/foo.rs", "crates/core/tests/foo_hidden.rs"},
		{"go", "internal/wol/wol_test.go", "internal/wol/loom_hidden_wol_test.go"},
	}
	for _, c := range casos {
		tk := task.Task{ListoCuando: "run " + c.visible}
		rs := Rutas(tk, c.lenguaje)
		if len(rs) != 1 || rs[0].Visible != c.visible || rs[0].Oculta != c.oculta {
			t.Errorf("%s: rutas = %v, quiero %s → %s", c.lenguaje, rs, c.visible, c.oculta)
		}
	}
}

func TestRutasNodeDevuelveLaPrimeraNombrada(t *testing.T) {
	tk := task.Task{ListoCuando: "node --test tests/a.test.js tests/b.test.js"}
	v, o := RutasNode(tk)
	if v != "tests/a.test.js" || o != "tests/loom_hidden_a.test.js" {
		t.Fatalf("RutasNode = %q %q", v, o)
	}
	if v, _ := RutasNode(task.Task{ListoCuando: "go test ./..."}); v != "" {
		t.Fatalf("RutasNode sin prueba node = %q, quiero vacía", v)
	}
}
