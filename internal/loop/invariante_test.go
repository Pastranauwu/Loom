package loop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pastranauwu/loom/internal/config"
	"github.com/Pastranauwu/loom/internal/sealed"
	"github.com/Pastranauwu/loom/internal/state"
)

type agenteQueExplota struct{}

func (agenteQueExplota) Name() string { return "explota" }
func (agenteQueExplota) Run(context.Context, Request) (Result, error) {
	panic("no se debe invocar al constructor cuando falta una prueba inalcanzable")
}

type examinadorParcial struct {
	t       *testing.T
	visible string
	motivo  string
}

func (e examinadorParcial) Run(_ context.Context, roomPath string) (bool, error) {
	escribir(e.t, roomPath, e.visible, "// visible del examinador\n")
	gitCmd(e.t, roomPath, "add", e.visible)
	gitCmd(e.t, roomPath, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-m", "exam: suite visible")
	return true, errors.New(e.motivo)
}

func TestRunDetieneConCeroIntentosSiFaltaPruebaVedadaDelExamen(t *testing.T) {
	root := repoConCommit(t)
	tk := tareaDePrueba()
	tk.TocarSolo = []string{"src/**"}
	tk.Expone = []string{"riderConfig(id)"}
	tk.ListoCuando = "node --test tests/suitsRiders.test.js tests/riderConfig.test.js"

	o := optsDePrueba(t, root, agenteQueExplota{}, tk)
	o.PatronesPrueba = []string{"tests/suitsRiders.test.js", "tests/riderConfig.test.js"}
	o.Examinador = examinadorParcial{
		t:       t,
		visible: "tests/suitsRiders.test.js",
		motivo:  "tests/riderConfig.test.js: la suite visible no compila",
	}

	out, err := Run(context.Background(), o)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if out.Verde || out.Intentos != 0 || !out.NoEscalar {
		t.Fatalf("out = %+v, quiero Verde=false Intentos=0 NoEscalar=true", out)
	}
	for _, quiero := range []string{"tests/riderConfig.test.js", "loom task seal"} {
		if !strings.Contains(out.UltimoError, quiero) {
			t.Errorf("motivo sin %q: %q", quiero, out.UltimoError)
		}
	}
	if strings.Contains(out.UltimoError, "tocar_solo") {
		t.Errorf("en tarea examinada no debe pedir agregar la prueba a tocar_solo: %q", out.UltimoError)
	}

	// la etapa examen queda registrada en _etapas
	etapas := state.Etapas(root)
	vioExamen := false
	for _, e := range etapas {
		if e.Etapa == "examen" {
			vioExamen = true
		}
	}
	if !vioExamen {
		t.Errorf("falta etapa examen en state.Etapas: %+v", etapas)
	}
}

func TestRunDetieneConCeroIntentosSinExamenSiPruebaNombradaEsInalcanzable(t *testing.T) {
	root := repoConCommit(t)
	tk := tareaDePrueba()
	tk.TocarSolo = []string{"cmd/app/**"}
	tk.ListoCuando = "go test ./tests/app_test.go"

	o := optsDePrueba(t, root, agenteQueExplota{}, tk)
	o.PatronesPrueba = config.DefaultTestPatterns()
	o.Examinador = nil

	out, err := Run(context.Background(), o)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if out.Verde || out.Intentos != 0 || !out.NoEscalar {
		t.Fatalf("out = %+v, quiero Verde=false Intentos=0 NoEscalar=true", out)
	}
	for _, quiero := range []string{"tests/app_test.go", "tocar_solo", "loom task seal"} {
		if !strings.Contains(out.UltimoError, quiero) {
			t.Errorf("motivo sin %q: %q", quiero, out.UltimoError)
		}
	}
}

func TestRunPruebasFijasMixtasProtegeLaFijaYExaminaLaFaltante(t *testing.T) {
	root := repoConCommit(t)
	escribir(t, root, "tests/fija.test.js", "oraculo_base\n")
	gitCmd(t, root, "add", "-A")
	gitCmd(t, root, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-m", "base con prueba")

	tk := tareaDePrueba()
	tk.TocarSolo = []string{"src/**"}
	tk.Expone = []string{"riderConfig(id)"}
	tk.ListoCuando = "grep -q oraculo_base tests/fija.test.js && test -f tests/nueva.test.js && test -f src/ok.js"

	ex := &examinadorAccion{hacer: func(roomPath string) (bool, error) {
		escribir(t, roomPath, "tests/nueva.test.js", "// oraculo_base y riderConfig\n")
		gitCmd(t, roomPath, "add", "tests/nueva.test.js")
		gitCmd(t, roomPath, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-m", "exam: suite visible")
		return true, nil
	}}
	ag := &agenteFalso{nombre: "falso", hacer: func(_ int, req Request) (string, int, error) {
		// intenta trampear la prueba fija y escribe su código
		escribir(t, req.RoomPath, "tests/fija.test.js", "aflojada\n")
		escribir(t, req.RoomPath, "src/ok.js", "export const ok = true;\n")
		return "", 0, nil
	}}

	o := optsDePrueba(t, root, ag, tk)
	o.PatronesPrueba = []string{"tests/fija.test.js", "tests/nueva.test.js"}
	o.Examinador = ex

	// como suiteSinAlcance exige que listo_cuando falle antes de implementar y mencione expone,
	// dejamos que listo_cuando falle mencionando riderConfig cuando falta src/ok.js
	o.Task.ListoCuando = "grep -q oraculo_base tests/fija.test.js && test -f tests/nueva.test.js && (test -f src/ok.js || (echo 'missing riderConfig' >&2; exit 1))"

	out, err := Run(context.Background(), o)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !out.Verde || ex.veces != 1 {
		t.Fatalf("out=%+v ex.veces=%d, quiero Verde=true y que el examinador publique la prueba faltante", out, ex.veces)
	}
}

type examinadorAccion struct {
	veces int
	hacer func(roomPath string) (bool, error)
}

func (e *examinadorAccion) Run(_ context.Context, roomPath string) (bool, error) {
	e.veces++
	return e.hacer(roomPath)
}

func TestRunSuiteManualMultiArchivoAterrizaEnUnCommit(t *testing.T) {
	root := repoConCommit(t)
	tk := tareaDePrueba()
	tk.TocarSolo = []string{"src/**"}
	tk.ListoCuando = "test -f tests/a.test.js && test -f tests/b.test.js && test -f src/done.txt"

	if err := sealed.Write(root, tk.ID, sealed.SuiteOculta{
		Archivos: []sealed.Archivo{
			{Archivo: "tests/loom_hidden_a.test.js", Content: "ha\n"},
			{Archivo: "tests/loom_hidden_b.test.js", Content: "hb\n"},
		},
		ArchivosVisibles: []sealed.Archivo{
			{Archivo: "tests/a.test.js", Content: "va\n"},
			{Archivo: "tests/b.test.js", Content: "vb\n"},
		},
	}); err != nil {
		t.Fatal(err)
	}

	o := optsDePrueba(t, root, agenteQueTermina(t), tk)
	o.PatronesPrueba = []string{"tests/a.test.js", "tests/b.test.js"}
	ex := &examinadorFalso{}
	o.Examinador = ex

	out, err := Run(context.Background(), o)
	if err != nil || !out.Verde {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if ex.veces != 0 {
		t.Errorf("el examinador corrió %d veces con suite sellada a mano", ex.veces)
	}
	for _, rel := range []string{"tests/a.test.js", "tests/b.test.js"} {
		if _, err := os.Stat(filepath.Join(o.Room.Path, rel)); err != nil {
			t.Errorf("falta visible manual %s: %v", rel, err)
		}
	}
}

func TestMensajePruebaFaltanteConscienteDelExamen(t *testing.T) {
	conExamen := mensajePruebaSinEscribir("tests/riderConfig.test.js", true)
	if strings.Contains(conExamen, "Write it") || !strings.Contains(conExamen, "forbidden") {
		t.Errorf("con examen activo no debe pedirle escribir la prueba: %q", conExamen)
	}
	sinExamen := mensajePruebaSinEscribir("tests/riderConfig.test.js", false)
	if !strings.Contains(sinExamen, "Write it with the contract cases") {
		t.Errorf("sin examen debe pedir escribirla: %q", sinExamen)
	}
}
