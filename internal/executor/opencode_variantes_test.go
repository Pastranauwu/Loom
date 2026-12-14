package executor

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenCodeAdaptaVarianteSegunElCatalogoDelModelo(t *testing.T) {
	dir := t.TempDir()
	contador := filepath.Join(dir, "verbose.count")
	script := `if [ "$1" = "models" ] && [ "$2" = "--verbose" ]; then
  echo x >> "` + contador + `"
  cat <<'EOF'
deepseek/deepseek-flash
{
  "id": "deepseek-flash",
  "limit": { "context": 1048576, "output": 393216 },
  "variants": {
    "low": { "reasoningEffort": "low" },
    "high": { "reasoningEffort": "high" },
    "max": { "reasoningEffort": "max" }
  }
}
google/gemini-4-neon
{
  "id": "gemini-4-neon",
  "limit": { "context": 1048576, "output": 65536 },
  "variants": {
    "low": {},
    "medium": {},
    "high": {}
  }
}
EOF
  exit 0
fi
printf '%s\n' "$@"
`
	fakeBin(t, "opencode", script)

	// deepseek-flash no define "medium": debe bajar a "low" en vez de caer al máximo por defecto
	req := reqDePrueba()
	req.Model = "deepseek/deepseek-flash"
	req.Effort = "medium"
	res, err := (OpenCode{}).Run(context.Background(), req)
	if err != nil {
		t.Fatalf("Run deepseek: %v", err)
	}
	if !strings.Contains(res.Stdout, "--variant\nlow\n") {
		t.Fatalf("deepseek con Effort=medium debía usar --variant low, recibió:\n%s", res.Stdout)
	}

	// gemini-4-neon sí define "medium": lo conserva
	req.Model = "google/gemini-4-neon"
	req.Effort = "medium"
	res, err = (OpenCode{}).Run(context.Background(), req)
	if err != nil {
		t.Fatalf("Run gemini: %v", err)
	}
	if !strings.Contains(res.Stdout, "--variant\nmedium\n") {
		t.Fatalf("gemini con Effort=medium debía conservar --variant medium, recibió:\n%s", res.Stdout)
	}

	// Ventanas reusa la misma lectura cacheada de models --verbose
	v := (OpenCode{}).Ventanas(context.Background())
	if v["deepseek/deepseek-flash"] != 1048576 {
		t.Errorf("Ventanas = %v", v)
	}
	raw, _ := os.ReadFile(contador)
	if n := len(strings.Split(strings.TrimSpace(string(raw)), "\n")); n != 1 {
		t.Errorf("models --verbose corrió %d veces, quiero 1 sola por binario", n)
	}
}
