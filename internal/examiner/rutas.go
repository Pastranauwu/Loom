package examiner

import (
	"path"
	"strings"

	"github.com/Pastranauwu/loom/internal/task"
)

// Ruta es un archivo del examen: la prueba visible que ve el implementador y
// la oculta que solo corre en la esclusa de salida. Viven una al lado de la otra.
type Ruta struct {
	Visible string
	Oculta  string
}

// Rutas devuelve todos los archivos del examen de la tarea, en orden: uno por
// cada archivo de prueba que listo_cuando nombra. Sin ninguno nombrado, el par
// por defecto del lenguaje.
//
// Es la única fuente de la que salen el examinador, la veda de pruebas, el
// alcance del plan y `loom task seal`: si el comando nombra dos pruebas, el
// examen tiene dos archivos, no uno.
func Rutas(t task.Task, lenguaje string) []Ruta {
	if rs := RutasNombradas(t, lenguaje); len(rs) > 0 {
		return rs
	}
	v, o := RutasSuite(t, lenguaje)
	return []Ruta{{Visible: v, Oculta: o}}
}

// RutasNombradas devuelve solo las rutas que la tarea nombra: los archivos de
// prueba tal cual aparecen en listo_cuando, más el examen_visible del
// esqueleto. Un path sin extensión aporta un único compañero —el primero que
// corresponda al lenguaje—: el runner lo busca y los cinco candidatos que
// inventa ArchivosDePrueba crearían archivos que nadie corre.
func RutasNombradas(t task.Task, lenguaje string) []Ruta {
	leng := lenguajeDeTarea(lenguaje, t)
	cd := ""
	if f := strings.Fields(t.ListoCuando); len(f) > 2 && f[0] == "cd" && f[2] == "&&" {
		cd = f[1]
	}
	var visibles []string
	visto := map[string]bool{}
	agregar := func(v string) {
		v = toRelPath(path.Clean(strings.TrimPrefix(v, "./")))
		if v == "" || v == "." || visto[v] {
			return
		}
		visto[v] = true
		visibles = append(visibles, v)
	}
	if t.ExamenVisible != "" && task.EsArchivoDePrueba(t.ExamenVisible) {
		agregar(t.ExamenVisible)
	}
	for _, tkn := range strings.Fields(t.ListoCuando) {
		f := strings.TrimPrefix(strings.Trim(tkn, "()\"'"), "./")
		if f == "" || strings.ContainsAny(f, "*?[$") || !task.EsArchivoDePrueba(f) {
			continue
		}
		if !extensionDelLenguaje(leng, f) {
			continue
		}
		agregar(rutaDeComando(f, cd, t.TocarSolo))
	}
	if len(visibles) == 0 {
		for _, cand := range task.ArchivosDePrueba(t.ListoCuando) {
			if strings.ContainsAny(cand, "*?[$") || !extensionDelLenguaje(leng, cand) {
				continue
			}
			agregar(rutaDeComando(cand, cd, t.TocarSolo))
			break
		}
	}
	rs := make([]Ruta, 0, len(visibles))
	for _, v := range visibles {
		rs = append(rs, Ruta{Visible: v, Oculta: nombreOculta(leng, v)})
	}
	return rs
}

// rutaDeComando resuelve la ruta de un archivo nombrado: relativa al `cd` del
// comando y, si tocar_solo trae una entrada que la nombra, esa manda.
func rutaDeComando(f, cd string, tocarSolo []string) string {
	for _, p := range tocarSolo {
		if p == f || strings.HasSuffix(p, "/"+f) {
			return p
		}
	}
	if cd != "" {
		return path.Join(cd, f)
	}
	return f
}

// nombreOculta deriva la suite oculta de la visible: vive a su lado y conserva
// lo que el runner necesita para descubrirla (sufijo _test.go, prefijo test_,
// .test.js). Deriva del nombre de la visible para que dos pruebas del mismo
// directorio no pisen la misma oculta.
func nombreOculta(leng, visible string) string {
	dir, base := path.Dir(visible), path.Base(visible)
	switch leng {
	case "python":
		return path.Join(dir, "test_loom_hidden_"+strings.TrimPrefix(base, "test_"))
	case "rust":
		return path.Join(dir, strings.TrimSuffix(base, ".rs")+"_hidden.rs")
	default:
		return path.Join(dir, "loom_hidden_"+base)
	}
}

// extensionDelLenguaje reporta si la ruta es un archivo de ese lenguaje.
func extensionDelLenguaje(leng, p string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case ".py":
		return leng == "python"
	case ".go":
		return leng == "go"
	case ".rs":
		return leng == "rust"
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs":
		return leng == "typescript" || leng == "javascript"
	}
	return false
}

func lenguajeDeRuta(p string) string {
	switch strings.ToLower(path.Ext(p)) {
	case ".py":
		return "python"
	case ".go":
		return "go"
	case ".rs":
		return "rust"
	case ".ts", ".tsx":
		return "typescript"
	case ".js", ".jsx", ".mjs", ".cjs":
		return "javascript"
	}
	return ""
}
