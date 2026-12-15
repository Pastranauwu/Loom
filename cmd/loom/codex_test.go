package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/Pastranauwu/loom/internal/config"
	"github.com/Pastranauwu/loom/internal/executor"
	"github.com/Pastranauwu/loom/internal/plan"
)

// config.Clis valida `cli:` y los providers sin poder importar executor:
// si las dos listas se separan, un CLI nuevo se instala y la config lo
// rechaza.
func TestClisDeConfigSonLosEjecutores(t *testing.T) {
	a, b := slices.Clone(config.Clis), executor.Nombres()
	slices.Sort(a)
	slices.Sort(b)
	if !slices.Equal(a, b) {
		t.Errorf("config.Clis = %v, executor.Todos = %v", a, b)
	}
}

func TestEjecutorParaMandaLosGPTACodex(t *testing.T) {
	if (executor.Codex{}).Available() != nil {
		t.Skip("codex no está instalado")
	}
	for _, m := range []string{"gpt-6-luna", "gpt-5.5"} {
		if e := ejecutorPara(executor.Claude{}, m); e.Name() != "codex" {
			t.Errorf("%s corre en %s, quiero codex", m, e.Name())
		}
	}
	if e := ejecutorPara(executor.Codex{}, "sonnet"); e.Name() == "codex" && (executor.Claude{}).Available() == nil {
		t.Error("sonnet no puede correr en codex")
	}
}

func TestEjecutorParaGemini(t *testing.T) {
	if (executor.OpenCode{}).Available() != nil {
		t.Skip("opencode no está instalado")
	}
	for _, m := range []string{"google/gemini-3.8-flash", "gemini-3.8-flash"} {
		if e := ejecutorPara(executor.Claude{}, m); e.Name() != "opencode" {
			t.Errorf("%s corre en %s, quiero opencode", m, e.Name())
		}
	}
}

func TestArquitectosEconomicoSoloSobreArquitecturaExistente(t *testing.T) {
	cfg := config.Config{Modelos: map[string]string{"liviana": "haiku", "media": "sonnet", "pesada": "opus"}}
	cfg.ArquitectoEconomico = false
	if m, r := arquitectos(cfg, true, 1); m != "opus" || r != "" {
		t.Errorf("apagado: %q respaldo %q, quiero opus sin respaldo", m, r)
	}
	cfg.ArquitectoEconomico = true
	if m, r := arquitectos(cfg, true, 1); m != "sonnet" || r != "opus" {
		t.Errorf("cambio incremental: %q respaldo %q, quiero sonnet y opus de respaldo", m, r)
	}
	if m, r := arquitectos(cfg, false, 1); m != "opus" || r != "" {
		t.Errorf("proyecto nuevo: %q respaldo %q, quiero opus directo", m, r)
	}
	if m, r := arquitectos(cfg, true, cambiosGrandes); m != "opus" || r != "" {
		t.Errorf("cambio grande: %q respaldo %q, quiero opus directo", m, r)
	}
	cfg.Modelos["media"] = "opus"
	if m, r := arquitectos(cfg, true, 1); m != "opus" || r != "" {
		t.Errorf("mismo modelo en los dos pesos: %q respaldo %q", m, r)
	}
}

func TestCambioChicoSinArquitecto(t *testing.T) {
	cfg := config.Config{ArquitectoEconomico: true}
	uno := delta{nuevos: []req{{ID: "R1", Texto: "pulsar P pausa"}}}
	if !cambioChico(cfg, true, uno) {
		t.Error("un requerimiento nuevo sobre arquitectura previa: quiero vía corta")
	}
	forzarArquitecto = true
	if cambioChico(cfg, true, uno) {
		t.Error("con --arquitecto no hay vía corta")
	}
	forzarArquitecto = false
	// una función chica partida en varias líneas, con supuestos: sigue chica
	partida := delta{nuevos: []req{{ID: "R1", Texto: "P congela"}, {ID: "R2", Texto: "P otra vez sigue"}, {ID: "R3", Texto: "en pausa no hay audio"}, {ID: "R4", Texto: "Assumption: " + strings.Repeat("x", textoChico)}}, cambiados: []cambio{{ahora: req{ID: "R5", Texto: "sin teclas"}}}}
	if !cambioChico(cfg, true, partida) {
		t.Error("cinco líneas cortas con un supuesto largo: quiero vía corta")
	}
	soloSupuestos := delta{nuevos: []req{{ID: "R1", Texto: "Assumption: algo"}}}
	casos := map[string]struct {
		cfg config.Config
		arq bool
		d   delta
	}{
		"sin ARCHITECTURE.md": {cfg, false, uno},
		"económico apagado":   {config.Config{}, true, uno},
		"solo supuestos":      {cfg, true, soloSupuestos},
		"solo reglas":         {cfg, true, delta{}},
		"con retirados":       {cfg, true, delta{nuevos: uno.nuevos, retirados: []req{{ID: "R9"}}}},
	}
	for nombre, c := range casos {
		if cambioChico(c.cfg, c.arq, c.d) {
			t.Errorf("%s: quiero arquitecto", nombre)
		}
	}
}

func TestLeerJuicio(t *testing.T) {
	chico, motivo, err := leerJuicio("```json\n{\"chico\": false, \"motivo\": \"diez piezas nuevas\"}\n```")
	if err != nil || chico || motivo != "diez piezas nuevas" {
		t.Errorf("con bloque de código: %v %q %v", chico, motivo, err)
	}
	if chico, _, err := leerJuicio(`{"chico": true, "motivo": "un ajuste"}`); err != nil || !chico {
		t.Errorf("chico: %v %v", chico, err)
	}
	for _, mal := range []string{"", "es chico", `{"motivo": "x"}`, `{"chico": "si"}`} {
		if _, _, err := leerJuicio(mal); err == nil {
			t.Errorf("%q: quiero error, sin veredicto no se decide", mal)
		}
	}
}

func TestPlanDemasiado(t *testing.T) {
	b := func(archivos ...string) plan.Borrador { return plan.Borrador{TocarSolo: archivos} }
	if m := planDemasiado([]plan.Borrador{b("a.go"), b("a.go", "b.go")}); m != "" {
		t.Errorf("dos tareas, dos archivos: %s", m)
	}
	if planDemasiado([]plan.Borrador{b(), b(), b(), b()}) == "" {
		t.Error("cuatro tareas: quiero arquitecto")
	}
	if planDemasiado([]plan.Borrador{b("1", "2", "3", "4", "5", "6", "7", "8", "9")}) == "" {
		t.Error("una tarea con nueve archivos: quiero arquitecto")
	}
}
