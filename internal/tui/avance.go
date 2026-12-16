package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Pastranauwu/loom/internal/config"
)

func rutaAvance(root string) string { return filepath.Join(config.Dir(root), "avance.log") }

// AnotarAvance deja en .loom/avance.log el título y cada avance del
// planificador o del arquitecto, para que el panel de `loom ide` (otro
// proceso) muestre qué pasa mientras aún no hay tareas. Se anidan: cerrar
// devuelve lo que había al abrir (la etapa de fuera sigue en el panel) o
// lo borra si no había nada. Sin root o sin poder escribir, no anota nada.
func AnotarAvance(root, titulo string) (anotar func(string), cerrar func()) {
	ruta := rutaAvance(root)
	previo := strings.Join(leerAvance(root, 1<<30), "\n")
	if root == "" || os.WriteFile(ruta, []byte(titulo+"\n"), 0o644) != nil {
		return func(string) {}, func() {}
	}
	var mu sync.Mutex
	return func(s string) {
			mu.Lock()
			defer mu.Unlock()
			if f, err := os.OpenFile(ruta, os.O_APPEND|os.O_WRONLY, 0); err == nil {
				// sin el tiempo desde el inicio: "0s · …" parecía colgado y el
				// panel ya dice cuánto lleva la última línea
				fmt.Fprintln(f, strings.ReplaceAll(s, "\n", " "))
				f.Close()
			}
		}, func() {
			if previo == "" {
				_ = os.Remove(ruta)
				return
			}
			_ = os.WriteFile(ruta, []byte(previo+"\n"), 0o644)
		}
}

// leerAvance devuelve el título y los últimos n avances. Un archivo sin
// tocar en 10 minutos es de un proceso que murió sin borrarlo.
func leerAvance(root string, n int) []string {
	ruta := rutaAvance(root)
	if fi, err := os.Stat(ruta); err != nil || time.Since(fi.ModTime()) > 10*time.Minute {
		return nil
	}
	b, err := os.ReadFile(ruta)
	if err != nil {
		return nil
	}
	ls := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(ls) > n+1 {
		ls = append(ls[:1], ls[len(ls)-n:]...)
	}
	return ls
}
