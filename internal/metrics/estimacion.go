package metrics

import (
	"path/filepath"
	"sort"

	"github.com/Pastranauwu/loom/internal/config"
	"github.com/Pastranauwu/loom/internal/loop"
	"github.com/Pastranauwu/loom/internal/task"
)

// Estimacion es lo que costaría un lote de tareas según lo que costaron
// las de antes del mismo peso: minutos de agente (sumados, no de reloj:
// en paralelo tarda menos) y dólares. Muestras cero = sin historial.
type Estimacion struct {
	Minutos  float64 `json:"minutos"`
	USD      float64 `json:"usd"`
	Muestras int     `json:"muestras"`
}

type muestra struct{ min, usd float64 }

// Estimar suma, por cada peso pedido, la mediana de las tareas con
// intentos de .loom y de .loom/archivo/*. Un peso sin muestras usa la
// mediana de todas.
// ponytail: mediana por peso, sin mirar lenguaje ni tamaño del alcance;
// afinar por lenguaje si el error se nota.
func Estimar(root string, pesos []string) Estimacion {
	porPeso := map[string][]muestra{}
	var todas []muestra
	dirs, _ := filepath.Glob(filepath.Join(config.Dir(root), "archivo", "*"))
	dirs = append(dirs, config.Dir(root))
	for _, d := range dirs {
		ts, _ := task.List(filepath.Join(d, "tasks"))
		for _, t := range ts {
			as, err := loop.ReadAttemptsFile(filepath.Join(d, "runs", t.ID, "attempts.jsonl"))
			if err != nil || len(as) == 0 {
				continue
			}
			var m muestra
			for _, a := range as {
				if !a.Fin.IsZero() && a.Fin.After(a.Inicio) {
					m.min += a.Fin.Sub(a.Inicio).Minutes()
				}
				m.usd += a.Tokens.CostoUSD
				if a.Revision != nil && a.Revision.Tokens != nil {
					m.usd += a.Revision.Tokens.CostoUSD
				}
			}
			porPeso[t.Peso] = append(porPeso[t.Peso], m)
			todas = append(todas, m)
		}
	}
	e := Estimacion{Muestras: len(todas)}
	if len(todas) == 0 {
		return e
	}
	for _, p := range pesos {
		ms := porPeso[p]
		if len(ms) == 0 {
			ms = todas
		}
		e.Minutos += mediana(ms, func(m muestra) float64 { return m.min })
		e.USD += mediana(ms, func(m muestra) float64 { return m.usd })
	}
	return e
}

func mediana(ms []muestra, f func(muestra) float64) float64 {
	v := make([]float64, len(ms))
	for i, m := range ms {
		v[i] = f(m)
	}
	sort.Float64s(v)
	return v[len(v)/2]
}
