package loop

import (
	"context"
	"strings"
	"testing"
)

func TestConsultaDelAgente(t *testing.T) {
	for texto, quiero := range map[string]string{
		"Listo, sin dudas.": "",
		"Falta un dato.\n\nQUESTION: ¿borrar o archivar?\n(recomiendo archivar)": "¿borrar o archivar? (recomiendo archivar)",
		"**QUESTION:** ¿cuál puerto?":                                            "¿cuál puerto?",
		"QUESTION: <one question, with your options>":                            "",
		"Cierro con la línea QUESTION: solo si hace falta":                       "",
		"QUESTION: primera\nQUESTION: segunda":                                   "segunda",
	} {
		if got := consultaDelAgente(texto); got != quiero {
			t.Errorf("%q → %q, quiero %q", texto, got, quiero)
		}
	}
}

// Un agente bloqueado que pregunta detiene la tarea en ese intento; con la
// respuesta, la corrida siguiente continúa su sesión y la lleva en el prompt.
func TestPreguntaDetieneYLaRespuestaContinua(t *testing.T) {
	root := repoConCommit(t)
	ag := &agenteFalso{nombre: "claude", sesion: "s-1", texto: "QUESTION: ¿borrar o archivar?", tokens: Tokens{Entrada: 10, Turnos: 1, UltimoTurno: 1000}}
	ag.hacer = func(int, Request) (string, int, error) { return "", 0, nil }
	o := optsDePrueba(t, root, ag, tareaDePrueba())
	o.Ventana, o.ResumeBelowPct = 200_000, 70

	out, err := Run(context.Background(), o)
	if err != nil || out.Verde || out.Intentos != 1 || !out.NoEscalar || out.Consulta != "¿borrar o archivar?" || out.Sesion != "s-1" {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if err := GuardarRespuesta(root, "T-001", out.Consulta, "archivar"); err != nil {
		t.Fatal(err)
	}

	for _, caso := range []struct{ sesion, inicio string }{
		{"s-1", "Continue the task"}, // sesión viva: prompt corto
		{"", ""},                     // sin sesión: prompt entero
	} {
		var primero Request
		ag.veces = 0
		ag.hacer = func(veces int, req Request) (string, int, error) {
			if veces == 1 {
				primero = req
			}
			escribir(t, req.RoomPath, "src/done.txt", "x\n")
			return "", 0, nil
		}
		o.SesionInicial, o.UltimoTurnoInicial = caso.sesion, 1000
		// verde aunque el texto siga trayendo una pregunta
		out, err = Run(context.Background(), o)
		if err != nil || !out.Verde || out.Consulta != "" {
			t.Fatalf("out=%+v err=%v", out, err)
		}
		if primero.Sesion != caso.sesion || !strings.HasPrefix(primero.Prompt, caso.inicio) || !strings.Contains(primero.Prompt, "A: archivar") {
			t.Errorf("sesion=%q prompt=%q", primero.Sesion, primero.Prompt)
		}
	}
}
