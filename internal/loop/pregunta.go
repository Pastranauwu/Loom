package loop

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var reConsulta = regexp.MustCompile(`(?m)^[\s>*_#-]*QUESTION:`)

// consultaDelAgente es la pregunta con que el agente cerró su respuesta
// (skills.Base le dice cómo); vacía si no preguntó. Solo se mira tras un
// rojo: preguntar no vuelve verde nada ni tapa un verde.
func consultaDelAgente(texto string) string {
	ms := reConsulta.FindAllStringIndex(texto, -1)
	if len(ms) == 0 {
		return ""
	}
	q := strings.Trim(strings.Join(strings.Fields(texto[ms[len(ms)-1][1]:]), " "), "*_ ")
	// "<…>" es la plantilla de la instrucción repetida, no una pregunta
	if strings.HasPrefix(q, "<") {
		return ""
	}
	if r := []rune(q); len(r) > 800 {
		q = string(r[:800]) + "…"
	}
	return q
}

func rutaRespuestas(root, id string) string {
	return filepath.Join(RunsDir(root), id, "respuestas.md")
}

// GuardarRespuesta agrega una pregunta del agente y su respuesta. Vive en
// archivo y no en el estado porque todo prompt entero posterior la
// necesita: sesión muerta, otro modelo, otro proveedor.
func GuardarRespuesta(root, id, pregunta, respuesta string) error {
	p := rutaRespuestas(root, id)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(f, "Q: %s\nA: %s\n\n", pregunta, respuesta); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// respuestasPara es el bloque del prompt con lo ya contestado y la hora de
// la última respuesta; vacío y cero si no hay.
func respuestasPara(root, id string) (string, time.Time) {
	p := rutaRespuestas(root, id)
	info, err := os.Stat(p)
	if err != nil {
		return "", time.Time{}
	}
	b, err := os.ReadFile(p)
	if err != nil || len(b) == 0 {
		return "", time.Time{}
	}
	return "\nAnswers to the questions you asked on this task (decided: follow them, do not ask again):\n" + string(b), info.ModTime()
}
