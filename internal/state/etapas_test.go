package state

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestEtapasSumaYOrdena(t *testing.T) {
	root := t.TempDir()
	hace := func(d time.Duration) time.Time { return time.Now().Add(-d) }
	Etapa(root, "T-001", "agente", hace(3*time.Second))
	Etapa(root, "T-001", "cuarto", hace(500*time.Millisecond))
	Etapa(root, "T-002", "agente", hace(2*time.Second))
	// una línea rota no tumba el resto
	f, _ := os.OpenFile(filepath.Join(EtapasDir(root), "T-002.jsonl"), os.O_APPEND|os.O_WRONLY, 0o644)
	f.WriteString("{roto\n")
	f.Close()

	got := Etapas(root)
	if len(got) != 2 {
		t.Fatalf("etapas = %+v, quiero 2", got)
	}
	if got[0].Etapa != "agente" || got[0].Veces != 2 || got[0].Segundos < 4.9 || got[0].Segundos > 5.2 {
		t.Errorf("primera = %+v, quiero agente ~5s en 2 veces", got[0])
	}
	if got[1].Etapa != "cuarto" || got[1].Veces != 1 {
		t.Errorf("segunda = %+v, quiero cuarto en 1 vez", got[1])
	}
}

func TestEtapasSinCorridas(t *testing.T) {
	if got := Etapas(t.TempDir()); len(got) != 0 {
		t.Errorf("sin corridas = %+v, quiero vacío", got)
	}
}
