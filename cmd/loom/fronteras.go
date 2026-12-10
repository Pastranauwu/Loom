package main

import (
	"os"
	"sort"
	"strings"

	"github.com/Pastranauwu/loom/internal/config"
	"github.com/Pastranauwu/loom/internal/fronteras"
	"github.com/Pastranauwu/loom/internal/graph"
)

// fronterasDe builds the loop's boundary check from cfg: nil without
// modular-monolith. It degrades open when the graph or git fails.
func fronterasDe(cfg config.Config) func(dir, base string) []string {
	if !fronteras.Activo(cfg.DNA) {
		return nil
	}
	raiz := cfg.RaizDeModulos()
	return func(dir, base string) []string {
		tmp, err := os.MkdirTemp("", "loom-fronteras-")
		if err != nil {
			return nil
		}
		defer os.RemoveAll(tmp)
		g, _, err := graph.Update(dir, tmp)
		if err != nil {
			return nil
		}
		cambiados, err := archivosDelIntento(dir, base)
		if err != nil {
			return nil
		}
		vs := fronteras.Introducidas(fronteras.Violaciones(g, raiz), cambiados)
		if len(vs) == 0 {
			return nil
		}
		lineas := make([]string, len(vs))
		for i, v := range vs {
			lineas[i] = fronteras.Mensaje(v)
		}
		sort.Strings(lineas)
		return lineas
	}
}

func archivosDelIntento(dir, base string) ([]string, error) {
	diff, err := gitEn(dir, "diff", "--name-only", base+"...HEAD")
	if err != nil {
		return nil, err
	}
	nuevos, err := gitEn(dir, "ls-files", "-o", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	var archivos []string
	for _, l := range strings.Split(diff+"\n"+nuevos, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			archivos = append(archivos, l)
		}
	}
	return archivos, nil
}
