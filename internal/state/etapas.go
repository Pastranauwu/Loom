package state

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// TiempoEtapa es una línea de .loom/runs/_etapas/<id>.jsonl: cuánto tardó
// una etapa de la corrida (cuarto, agente, listo_cuando, arquitecto.modelo...).
type TiempoEtapa struct {
	Etapa  string    `json:"etapa"`
	Inicio time.Time `json:"inicio"`
	Ms     int64     `json:"ms"`
}

// Etapa anota cuánto tardó una etapa desde inicio hasta ahora. Vive aquí y
// no en loop porque room también mide y no puede importar loop. Un fallo al
// escribir se ignora: medir nunca frena una corrida. No escribe en
// runs/<id>: esa carpeta es el rastro de que la tarea corrió aquí
// (soltarSinRastro) y medir el cuarto la creaba antes de tiempo.
func Etapa(root, id, nombre string, inicio time.Time) {
	b, err := json.Marshal(TiempoEtapa{Etapa: nombre, Inicio: inicio.UTC(), Ms: time.Since(inicio).Milliseconds()})
	if err != nil {
		return
	}
	dir := EtapasDir(root)
	if os.MkdirAll(dir, 0o755) != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, id+".jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(b, '\n'))
}

// EtapasDir guarda un etapas jsonl por tarea (o _integra).
func EtapasDir(root string) string { return filepath.Join(root, ".loom", "runs", "_etapas") }

// TotalEtapa suma lo que tardó una etapa en todas las corridas.
type TotalEtapa struct {
	Etapa    string  `json:"etapa"`
	Segundos float64 `json:"segundos"`
	Veces    int     `json:"veces"`
}

// Etapas suma los tiempos de todas las tareas y los ordena de la
// más lenta a la más rápida. Líneas ilegibles se saltan.
func Etapas(root string) []TotalEtapa {
	archivos, _ := filepath.Glob(filepath.Join(EtapasDir(root), "*.jsonl"))
	suma := map[string]*TotalEtapa{}
	for _, a := range archivos {
		f, err := os.Open(a)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			var t TiempoEtapa
			if json.Unmarshal(sc.Bytes(), &t) != nil || t.Etapa == "" {
				continue
			}
			s := suma[t.Etapa]
			if s == nil {
				s = &TotalEtapa{Etapa: t.Etapa}
				suma[t.Etapa] = s
			}
			s.Segundos += float64(t.Ms) / 1000
			s.Veces++
		}
		f.Close()
	}
	res := make([]TotalEtapa, 0, len(suma))
	for _, s := range suma {
		s.Segundos = float64(int(s.Segundos*10+0.5)) / 10
		res = append(res, *s)
	}
	sort.Slice(res, func(i, j int) bool {
		if res[i].Segundos != res[j].Segundos {
			return res[i].Segundos > res[j].Segundos
		}
		return res[i].Etapa < res[j].Etapa
	})
	return res
}
