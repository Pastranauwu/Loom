package tui

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/Pastranauwu/loom/internal/idioma"

	"github.com/Pastranauwu/loom/internal/config"
	"github.com/Pastranauwu/loom/internal/loop"
	"github.com/Pastranauwu/loom/internal/state"
	"github.com/Pastranauwu/loom/internal/task"
)

// detalleTarea arma el panel de detalle de una tarea: su contrato y lo
// que pasó en cada intento. Antes la tecla d salía del tablero a
// `loom logs` y había que volver a abrirlo para mirar la siguiente.
// Lo que no se puede leer se omite: el panel no falla.
func detalleTarea(root, id string, ancho int) []lineaSticker {
	ancho -= 2 * margenTablero
	if ancho < 20 {
		ancho = 76
	}
	var ls []lineaSticker
	campo := func(nombre, valor string, color [3]int) {
		if nombre != "" {
			nombre = idioma.T(nombre)
		}
		if valor == "" {
			return
		}
		for i, l := range envolver(valor, ancho-14) {
			if i > 0 {
				nombre = ""
			}
			ls = append(ls, lineaSticker{texto: nombre + strings.Repeat(" ", 14-len([]rune(nombre))) + l, color: color})
		}
	}

	t, _ := task.Load(config.TasksDir(root), id)
	st, _ := state.Get(root, id)
	ls = append(ls, lineaSticker{texto: id + "  " + t.Titulo, color: rgbPresion}, lineaSticker{})
	campo("estado", idioma.T(strings.ReplaceAll(st.Estado, "_", " ")), rgbTinta)
	for i, f := range frases(t.Porque) {
		nombre := "porque"
		if i > 0 {
			nombre = ""
		}
		campo(nombre, "· "+f, rgbTinta)
	}
	resumen, cmd := listoLegible(t.ListoCuando)
	campo("listo_cuando", resumen, rgbTinta)
	campo("", cmd, rgbApagado)
	campo("tocar_solo", strings.Join(t.TocarSolo, ", "), rgbTinta)
	campo("depende_de", strings.Join(t.DependeDe, ", "), rgbTinta)
	campo("peso", t.Peso, rgbTinta)
	campo("pregunta", st.Pregunta, rgbAlerta)

	intentos, _ := loop.ReadAttempts(root, id)
	ls = append(ls, lineaSticker{}, lineaSticker{texto: idioma.T("INTENTOS · ") + strconv.Itoa(len(intentos)), color: rgbPresion})
	switch {
	case len(intentos) == 0 && st.Estado == state.EnCurso:
		// el intento se anota al terminar: mientras corre el primero no hay nada en attempts.jsonl
		ls = append(ls, lineaSticker{texto: idioma.T("  el intento 1 está corriendo"), color: rgbEspera})
	case len(intentos) == 0:
		ls = append(ls, lineaSticker{texto: idioma.T("  la tarea todavía no corre"), color: rgbApagado})
	}
	for _, a := range intentos {
		salida, color := "—", rgbAlerta
		if a.SalidaCodigo != nil {
			salida = strconv.Itoa(*a.SalidaCodigo)
			if *a.SalidaCodigo == 0 && (a.Revision == nil || a.Revision.Aprobada) {
				color = rgbPresion
			}
		}
		ls = append(ls, lineaSticker{texto: "  " + strconv.Itoa(a.Intento) + idioma.T(" · salida ") + salida +
			" · +" + strconv.Itoa(a.LineasMas) + "/-" + strconv.Itoa(a.LineasMenos) +
			" · " + a.Modelo + " · " + strconv.Itoa(a.Tokens.Entrada) + "↑/" + strconv.Itoa(a.Tokens.Salida) + "↓ tokens", color: color})
		campo(idioma.T("    archivos"), strings.Join(a.ArchivosTocados, ", "), rgbApagado)
		campo(idioma.T("    revertido"), strings.Join(a.RevertidosFueraDeAlcance, ", "), rgbAlerta)
		campo("    agente", a.ErrorAgente, rgbAlerta)
		if a.Revision != nil {
			campo("    revisor", a.Revision.Cambios, rgbEspera)
			campo("    visual", a.Revision.Visual, rgbEspera)
		}
		campo("    log", a.Log, rgbApagado)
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

// listoLegible quita el prefijo de verificar que el esqueleto antepone a
// cada tarea (conVerificar: "<verificar> && (<prueba>)") y resume la
// prueba en palabras. Sin forma conocida, el resumen queda vacío y se ve
// solo el comando.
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
