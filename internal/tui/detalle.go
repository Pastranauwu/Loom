package tui

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/Pastranauwu/loom/internal/config"
	"github.com/Pastranauwu/loom/internal/idioma"
	"github.com/Pastranauwu/loom/internal/loop"
	"github.com/Pastranauwu/loom/internal/state"
	"github.com/Pastranauwu/loom/internal/task"
)

func detalleTarea(root, id string, ancho int, archivos bool) []lineaSticker {
	ancho -= 2 * margenTablero
	if ancho < 20 {
		ancho = 76
	}
	var ls []lineaSticker

	t, _ := task.Load(config.TasksDir(root), id)
	st, _ := state.Get(root, id)

	columna := lipgloss.Width(id) + 2
	for i, l := range envolver(t.Titulo, max(ancho-columna, 1)) {
		if i == 0 {
			ls = append(ls, lineaSticker{texto: id + "  " + l, color: rgbPresion})
		} else {
			ls = append(ls, lineaSticker{texto: strings.Repeat(" ", columna) + l, color: rgbPresion})
		}
	}

	bloque := func(titulo string) {
		ls = append(ls, lineaSticker{}, lineaSticker{texto: idioma.T(titulo), color: rgbPresion})
	}
	campo := func(nombre, valor string, color [3]int) {
		if valor == "" {
			return
		}
		etiqueta := strings.Repeat(" ", anchoEtiqueta)
		if nombre != "" {
			n := idioma.T(nombre)
			etiqueta = n + strings.Repeat(" ", max(anchoEtiqueta-lipgloss.Width(n), 0))
		}
		for i, l := range envolver(valor, max(ancho-anchoEtiqueta, 1)) {
			if i > 0 {
				etiqueta = strings.Repeat(" ", anchoEtiqueta)
			}
			ls = append(ls, lineaSticker{texto: etiqueta + l, color: color})
		}
	}

	bloque("Qué hace y por qué")
	campo("Estado", idioma.T(strings.ReplaceAll(st.Estado, "_", " ")), rgbTinta)
	for i, f := range frases(t.Porque) {
		nombre := "Por qué"
		if i > 0 {
			nombre = ""
		}
		campo(nombre, "· "+f, rgbTinta)
	}
	campo("Pregunta", st.Pregunta, rgbAlerta)

	bloque("Cómo se verifica y qué puede tocar")
	resumen, cmd := listoLegible(t.ListoCuando)
	campo("Termina cuando", resumen, rgbTinta)
	if cmd != "" && cmd != resumen {
		campo("", cmd, rgbApagado)
	}
	campo("Puede tocar", strings.Join(t.TocarSolo, ", "), rgbTinta)
	campo("Espera a", strings.Join(t.DependeDe, ", "), rgbTinta)
	campo("Peso", t.Peso, rgbTinta)

	intentos, _ := loop.ReadAttempts(root, id)
	ls = append(ls, lineaSticker{}, lineaSticker{texto: idioma.T("Intentos") + " · " + strconv.Itoa(len(intentos)), color: rgbPresion})
	switch {
	case len(intentos) == 0 && st.Estado == state.EnCurso:
		ls = append(ls, lineaSticker{texto: idioma.T("  el intento 1 está corriendo"), color: rgbEspera})
	case len(intentos) == 0:
		ls = append(ls, lineaSticker{texto: idioma.T("  la tarea todavía no corre"), color: rgbApagado})
	}
	for _, a := range intentos {
		if intentoAprobado(a) {
			ls = append(ls, lineaSticker{texto: marcaIntento(true, false) + " " + idioma.T("intento ") + strconv.Itoa(a.Intento), color: rgbPresion})
		} else {
			for i, l := range envolver(motivoFallo(a), max(ancho-2, 1)) {
				prefijo := "  "
				if i == 0 {
					prefijo = marcaIntento(false, false) + " "
				}
				ls = append(ls, lineaSticker{texto: prefijo + l, color: rgbAlerta})
			}
		}
		if r := resumenIntento(a); r != "" {
			ls = append(ls, lineaSticker{texto: "  " + r, color: rgbApagado})
		}
		if n := len(a.ArchivosTocados); n > 0 {
			if archivos {
				for _, f := range a.ArchivosTocados {
					ls = append(ls, lineaSticker{texto: "    " + f, color: rgbApagado})
				}
			} else {
				ls = append(ls, lineaSticker{texto: "  " + strconv.Itoa(n) + idioma.T(" archivos") + idioma.T(" · a despliega"), color: rgbApagado})
			}
		}
		if a.Revision != nil && a.Revision.Visual != "" {
			ls = append(ls, lineaSticker{texto: "  " + a.Revision.Visual, color: rgbEspera})
		}
		if a.Log != "" {
			ls = append(ls, lineaSticker{texto: "  " + a.Log, color: rgbApagado})
		}
	}
	return ls
}

// envolver parte s en líneas de hasta ancho columnas, por palabras; una
// palabra más larga que el ancho queda entera en su línea.
func envolver(s string, ancho int) []string {
	var out []string
	linea := ""
	for _, p := range strings.Fields(s) {
		if linea != "" && len([]rune(linea))+1+len([]rune(p)) > ancho {
			out = append(out, linea)
			linea = ""
		}
		if linea != "" {
			linea += " "
		}
		linea += p
	}
	return append(out, linea)
}

// frases parte el porqué en frases cortas, una por línea: el modelo lo
// escribe de corrido y en el panel se lee mejor en pasos.
func frases(s string) []string {
	var out []string
	for _, f := range regexp.MustCompile(`\s*(?:·|;|\. )\s*`).Split(strings.TrimSpace(s), -1) {
		if f = strings.TrimSuffix(strings.TrimSpace(f), "."); f != "" {
			out = append(out, f)
		}
	}
	return out
}

var (
	reGoTest  = regexp.MustCompile(`go test\b[^&|;]*`)
	reRun     = regexp.MustCompile(`-run[ =]['"]?\^?([\w|/]+?)\$?['"]?(?:\s|$)`)
	rePaquete = regexp.MustCompile(`(?:^|\s)(\.{1,2}/\S*)`)
	rePytest  = regexp.MustCompile(`pytest\b[^&|;]*?\s([\w./-]+\.py)(?:::(\w+))?`)
	reJS      = regexp.MustCompile(`(?:vitest|jest)\b[^&|;]*?\s([\w./-]+\.(?:test|spec)\.[jt]sx?)`)
	reCargo   = regexp.MustCompile(`cargo test(?:\s+([\w:]+))?`)
)

// listoLegible resume la prueba de listo_cuando en palabras; si no
// reconoce el comando, devuelve el comando como resumen y cmd vacío.
func listoLegible(listo string) (resumen, cmd string) {
	cmd = strings.TrimSpace(listo)
	if i := strings.Index(cmd, " && ("); i >= 0 && strings.HasSuffix(cmd, ")") {
		cmd = cmd[i+5 : len(cmd)-1]
	}
	if g := reGoTest.FindString(cmd); g != "" {
		pkg := "./..."
		if m := rePaquete.FindStringSubmatch(g); m != nil {
			pkg = m[1]
		}
		if m := reRun.FindStringSubmatch(g); m != nil {
			return idioma.T("pasa ") + strings.ReplaceAll(m[1], "|", ", ") + idioma.T(" en ") + pkg, cmd
		}
		return idioma.T("pasan las pruebas de ") + pkg, cmd
	}
	if m := rePytest.FindStringSubmatch(cmd); m != nil {
		if m[2] != "" {
			return idioma.T("pasa ") + m[2] + idioma.T(" en ") + m[1], cmd
		}
		return idioma.T("pasan las pruebas de ") + m[1], cmd
	}
	if m := reJS.FindStringSubmatch(cmd); m != nil {
		return idioma.T("pasan las pruebas de ") + m[1], cmd
	}
	if m := reCargo.FindStringSubmatch(cmd); m != nil {
		if m[1] != "" {
			return idioma.T("pasa ") + m[1] + " (cargo)", cmd
		}
		return idioma.T("pasan las pruebas de cargo"), cmd
	}
	return cmd, ""
}
