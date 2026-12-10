// Package fronteras finds the imports that cross a module boundary of a
// modular monolith, as pure functions over the import graph.
package fronteras

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/Pastranauwu/loom/internal/dna"
	"github.com/Pastranauwu/loom/internal/graph"
	"github.com/Pastranauwu/loom/internal/idioma"
)

// Arquetipo is the DNA name that turns the check on.
const Arquetipo = dna.ModularMonolith

// RaizPorDefecto is the modules root when the config does not set one.
const RaizPorDefecto = "modules"

// Compartido is the shared kernel's module name under the root.
const Compartido = "shared"

// Violacion is one import that crosses a module boundary by the wrong door.
type Violacion struct {
	Archivo string `json:"archivo"` // repo-relative file that imports
	Import  string `json:"import"`  // resolved graph key it imports
	Puerta  string `json:"puerta"`  // gate it should have used; empty when no import of that module is allowed (shared importing a module)
}

var extNoCubiertas = map[string]struct{}{
	".rs":    {},
	".java":  {},
	".kt":    {},
	".rb":    {},
	".php":   {},
	".cs":    {},
	".swift": {},
	".c":     {},
	".cc":    {},
	".cpp":   {},
	".h":     {},
	".scala": {},
	".ex":    {},
	".exs":   {},
}

func normalizarRaiz(raiz string) string {
	raiz = strings.TrimRight(raiz, "/")
	if raiz == "" {
		return RaizPorDefecto
	}
	return raiz
}

func moduloArchivo(clave, raiz string) (string, bool) {
	prefijo := raiz + "/"
	if !strings.HasPrefix(clave, prefijo) {
		return "", false
	}
	mod, _, ok := strings.Cut(clave[len(prefijo):], "/")
	if !ok || mod == "" {
		return "", false
	}
	return mod, true
}

func modulo(clave, raiz string) (string, bool) {
	prefijo := raiz + "/"
	if !strings.HasPrefix(clave, prefijo) {
		return "", false
	}
	mod, _, _ := strings.Cut(clave[len(prefijo):], "/")
	if mod == "" {
		return "", false
	}
	return mod, true
}

func esPuerta(clave, raiz, m string) bool {
	base := raiz + "/" + m
	return clave == base || clave == base+"/index" || clave == base+"/__init__"
}

// Activo says whether the modular-monolith archetype is among the project's DNA.
func Activo(dna []string) bool {
	for _, d := range dna {
		if d == Arquetipo {
			return true
		}
	}
	return false
}

// Violaciones returns every boundary violation in the graph, sorted by file
// and then by import. raiz is the modules root ("" means RaizPorDefecto).
func Violaciones(g *graph.Graph, raiz string) []Violacion {
	if g == nil {
		return nil
	}
	raiz = normalizarRaiz(raiz)
	var vs []Violacion
	for archivo, nodo := range g.Files {
		origen, enMod := moduloArchivo(archivo, raiz)
		for _, imp := range nodo.Imports {
			dest, ok := modulo(imp, raiz)
			if !ok {
				continue
			}
			if enMod && origen == dest {
				continue
			}
			if enMod && origen == Compartido && dest != Compartido {
				vs = append(vs, Violacion{Archivo: archivo, Import: imp})
				continue
			}
			if enMod && dest == Compartido {
				continue
			}
			if esPuerta(imp, raiz, dest) {
				continue
			}
			vs = append(vs, Violacion{Archivo: archivo, Import: imp, Puerta: raiz + "/" + dest})
		}
	}
	sort.Slice(vs, func(i, j int) bool {
		if vs[i].Archivo != vs[j].Archivo {
			return vs[i].Archivo < vs[j].Archivo
		}
		return vs[i].Import < vs[j].Import
	})
	return vs
}

// Introducidas keeps the violations whose file is among the changed files,
// in the same order: the ones the current diff is responsible for.
func Introducidas(vs []Violacion, cambiados []string) []Violacion {
	if len(vs) == 0 || len(cambiados) == 0 {
		return nil
	}
	set := make(map[string]struct{}, len(cambiados))
	for _, c := range cambiados {
		set[c] = struct{}{}
	}
	var out []Violacion
	for _, v := range vs {
		if _, ok := set[v.Archivo]; ok {
			out = append(out, v)
		}
	}
	return out
}

// NoCubiertos returns, sorted and without repeats, the extensions of the
// changed source files whose boundaries this package cannot verify: known code
// files outside Go, JS/TS and Python.
func NoCubiertos(archivos []string) []string {
	var seen map[string]struct{}
	for _, a := range archivos {
		ext := strings.ToLower(path.Ext(a))
		if _, ok := extNoCubiertas[ext]; !ok {
			continue
		}
		if seen == nil {
			seen = map[string]struct{}{}
		}
		seen[ext] = struct{}{}
	}
	if len(seen) == 0 {
		return nil
	}
	out := make([]string, 0, len(seen))
	for ext := range seen {
		out = append(out, ext)
	}
	sort.Strings(out)
	return out
}

// Mensaje is the human line of one violation, through idioma.T, lowercase
// and without final period.
func Mensaje(v Violacion) string {
	dir := path.Dir(v.Archivo)
	if v.Puerta == "" {
		return fmt.Sprintf(
			idioma.T("frontera rota · %s importa %s · el núcleo compartido no importa otros módulos"),
			dir, v.Import,
		)
	}
	return fmt.Sprintf(
		idioma.T("frontera rota · %s importa %s · usa %s"),
		dir, v.Import, v.Puerta,
	)
}

// AvisoNoCubiertos is the warning for a diff that touches languages the
// check does not cover, through idioma.T; empty when exts is empty.
func AvisoNoCubiertos(exts []string) string {
	if len(exts) == 0 {
		return ""
	}
	return fmt.Sprintf(
		idioma.T("fronteras sin verificar en %s · revisa a mano que no crucen módulos"),
		strings.Join(exts, ", "),
	)
}

// AvisoDatos is the fixed declaration that data ownership between modules
// is not checked by code, through idioma.T.
func AvisoDatos() string {
	return idioma.T("dueño de los datos sin verificar · ningún chequeo impide que un módulo lea o escriba tablas de otro")
}

// Acoplamiento counts, for every module under raiz that has at least one
// file in the graph, how many other modules import its gate. Code outside
// raiz does not count; a module never counts itself. raiz "" means
// RaizPorDefecto; a nil graph returns an empty map.
func Acoplamiento(g *graph.Graph, raiz string) map[string]int {
	res := map[string]int{}
	if g == nil {
		return res
	}
	raiz = normalizarRaiz(raiz)
	modulos := map[string]struct{}{}
	importadores := map[string]map[string]struct{}{}
	for archivo, nodo := range g.Files {
		origen, enMod := moduloArchivo(archivo, raiz)
		if !enMod {
			continue
		}
		modulos[origen] = struct{}{}
		for _, imp := range nodo.Imports {
			dest, ok := modulo(imp, raiz)
			if !ok || dest == origen || !esPuerta(imp, raiz, dest) {
				continue
			}
			if importadores[dest] == nil {
				importadores[dest] = map[string]struct{}{}
			}
			importadores[dest][origen] = struct{}{}
		}
	}
	for m := range modulos {
		res[raiz+"/"+m] = len(importadores[m])
	}
	return res
}
