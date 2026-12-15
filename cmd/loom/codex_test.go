package main

import (
	"slices"
	"testing"

	"github.com/Pastranauwu/loom/internal/config"
	"github.com/Pastranauwu/loom/internal/executor"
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
	uno := delta{nuevos: []req{{ID: "R1"}}}
	if !cambioChico(cfg, true, true, uno) {
		t.Error("un requerimiento nuevo sobre arquitectura previa: quiero vía corta")
	}
	tres := delta{nuevos: []req{{ID: "R1"}, {ID: "R2"}}, cambiados: []cambio{{ahora: req{ID: "R3"}}}}
	casos := map[string]struct {
		cfg       config.Config
		plan, arq bool
		d         delta
	}{
		"sin plan previo":      {cfg, false, true, uno},
		"sin ARCHITECTURE.md":  {cfg, true, false, uno},
		"económico apagado":    {config.Config{}, true, true, uno},
		"más de cambiosChicos": {cfg, true, true, tres},
		"solo reglas":          {cfg, true, true, delta{}},
		"con retirados":        {cfg, true, true, delta{nuevos: uno.nuevos, retirados: []req{{ID: "R9"}}}},
	}
	for nombre, c := range casos {
		if cambioChico(c.cfg, c.plan, c.arq, c.d) {
			t.Errorf("%s: quiero arquitecto", nombre)
		}
	}
}
