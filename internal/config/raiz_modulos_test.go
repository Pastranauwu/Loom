package config

import (
	"os"
	"strings"
	"testing"
)

func TestRaizDeModulosPorDefecto(t *testing.T) {
	if got := (Config{}).RaizDeModulos(); got != "modules" {
		t.Errorf("RaizDeModulos() sin campo = %q, quiero modules", got)
	}
}

func TestRaizDeModulosQuitaBarraFinal(t *testing.T) {
	if got := (Config{RaizModulos: "src/mods/"}).RaizDeModulos(); got != "src/mods" {
		t.Errorf("RaizDeModulos() = %q, quiero src/mods", got)
	}
}

func TestRaizModulosParseYSave(t *testing.T) {
	cfg, err := Parse([]byte("modules_root: src/mods\n"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if cfg.RaizModulos != "src/mods" {
		t.Errorf("RaizModulos = %q, quiero src/mods", cfg.RaizModulos)
	}

	root := t.TempDir()
	if err := os.MkdirAll(Dir(root), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg.Base = "main"
	if err := cfg.Save(root); err != nil {
		t.Fatalf("Save: %v", err)
	}
	b, err := os.ReadFile(Path(root))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "modules_root: src/mods") {
		t.Errorf("Save no escribió modules_root: src/mods:\n%s", b)
	}

	if err := (Config{Base: "main"}).Save(root); err != nil {
		t.Fatalf("Save vacío: %v", err)
	}
	b, _ = os.ReadFile(Path(root))
	if strings.Contains(string(b), "modules_root") {
		t.Errorf("Save escribió modules_root vacío:\n%s", b)
	}
}
