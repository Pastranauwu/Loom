package metrics

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Pastranauwu/loom/internal/loop"
	"github.com/Pastranauwu/loom/internal/task"
)

func sembrar(t *testing.T, dir, id, peso string, min int, usd float64) {
	t.Helper()
	tk := task.Task{Version: task.Version, ID: id, Titulo: "x", ListoCuando: "go test ./...", Peso: peso}
	os.MkdirAll(filepath.Join(dir, "tasks"), 0o755)
	if err := task.Save(filepath.Join(dir, "tasks"), tk); err != nil {
		t.Fatal(err)
	}
	ini := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	a := loop.Attempt{Inicio: ini, Fin: ini.Add(time.Duration(min) * time.Minute), Tokens: loop.Tokens{CostoUSD: usd}}
	b, _ := json.Marshal(a)
	run := filepath.Join(dir, "runs", id)
	os.MkdirAll(run, 0o755)
	os.WriteFile(filepath.Join(run, "attempts.jsonl"), append(b, '\n'), 0o644)
}

func TestEstimarUsaMedianaPorPesoConArchivo(t *testing.T) {
	root := t.TempDir()
	loom := filepath.Join(root, ".loom")
	sembrar(t, loom, "T-001", "liviana", 2, 0.10)
	sembrar(t, filepath.Join(loom, "archivo", "0001-x"), "T-001", "pesada", 30, 2.00)
	sembrar(t, filepath.Join(loom, "archivo", "0001-x"), "T-002", "pesada", 10, 1.00)

	if e := Estimar(t.TempDir(), []string{"media"}); e.Muestras != 0 || e.USD != 0 {
		t.Fatalf("sin historial: %+v", e)
	}
	e := Estimar(root, []string{"liviana", "pesada"})
	if e.Muestras != 3 || e.Minutos != 2+30 || e.USD != 0.10+2.00 {
		t.Fatalf("got %+v", e)
	}
	// peso sin muestras: mediana de todas (10 min, $1)
	if e := Estimar(root, []string{"media"}); e.Minutos != 10 {
		t.Fatalf("fallback: %+v", e)
	}
}
