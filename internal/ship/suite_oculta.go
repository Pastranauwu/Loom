package ship

import (
	"context"
	"errors"
	"fmt"
	"github.com/Pastranauwu/loom/internal/idioma"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Pastranauwu/loom/internal/loop"
	"github.com/Pastranauwu/loom/internal/sealed"
	"github.com/Pastranauwu/loom/internal/task"
)

// verificarSuiteOculta runs the hidden test suite against the task's worktree.
// Returns:
//   - (nil, "", true) when there is no sealed suite — step skipped gracefully
//   - (nil, "omitida · motivo", true) when the examiner logged why it sealed none
//   - (&brecha, detalle, true) when hidden suite passed
//   - (&brecha, detalle, false) when hidden suite failed — block PR
func verificarSuiteOculta(ctx context.Context, root, roomPath string, t task.Task, pruebas string, timeout time.Duration) (brecha *float64, detalle string, ok bool) {
	s, err := sealed.Read(root, t.ID)
	if errors.Is(err, os.ErrNotExist) {
		// sin suite sellada el paso se omite, pero no callado: si el
		// examinador dejó dicho por qué no selló, el motivo sale en la esclusa
		if m, e := os.ReadFile(filepath.Join(loop.RunsDir(root), t.ID, "examinador.log")); e == nil && strings.TrimSpace(string(m)) != "" {
			return nil, idioma.T("omitida") + " · " + strings.TrimSpace(string(m)), true
		}
		return nil, "", true
	}
	if err != nil {
		return nil, "error leyendo suite sellada · " + err.Error(), false
	}

	ocultas := s.Ocultas()
	var escritas []string
	var rutasOcultas []string
	// el cuarto no se queda con el examen; la suite sellada sigue en el
	// repo principal salvo que este examen la consuma (ver abajo)
	defer func() {
		for _, p := range escritas {
			_ = os.Remove(p)
		}
	}()
	for _, a := range ocultas {
		hiddenPath := filepath.Join(roomPath, filepath.FromSlash(a.Archivo))
		if err := os.MkdirAll(filepath.Dir(hiddenPath), 0o755); err != nil {
			return nil, "no se pudo preparar la suite oculta · " + err.Error(), false
		}
		if err := os.WriteFile(hiddenPath, []byte(a.Content), 0o644); err != nil {
			return nil, "no se pudo escribir la suite oculta · " + err.Error(), false
		}
		escritas = append(escritas, hiddenPath)
		rutasOcultas = append(rutasOcultas, a.Archivo)
	}

	salida, code := runComando(ctx, roomPath, pruebas, timeout, t.Red)
	pasaron, fallaron := loop.ParseTestCounts(salida)
	brechaVal := calcularBrecha(root, t.ID, pasaron, fallaron)

	if code != nil && *code == 0 {
		// examen aprobado: se consume, no se vuelve a correr
		_ = sealed.Burn(root, t.ID)
		detalle = "suite oculta superada"
		if brechaVal != nil {
			detalle = fmt.Sprintf(idioma.T("suite oculta superada · brecha=%.1f%%"), *brechaVal)
		}
		return brechaVal, detalle, true
	}

	brechaStr := "sin datos"
	if brechaVal != nil {
		brechaStr = fmt.Sprintf("%.1f%%", *brechaVal)
	}
	// La suite NO se quema cuando falla: quemarla dejaba el paso saltado
	// en el siguiente `ship` —sin suite sellada se omite en silencio— y la
	// misma tarea que la compuerta acababa de frenar salía en un PR con
	// solo repetir el comando. Y con el examen borrado no quedaba nada que
	// mirar, así que el detalle también guarda la salida completa.
	// Una suite que no compila no juzga nada, y el implementador no puede
	// arreglarla: sin nombrar la salida, la tarea quedaba frenada para
	// siempre sin pista de qué borrar.
	if noCompila(salida, rutasOcultas...) {
		detalle = fmt.Sprintf(
			"la suite oculta no compila · %s · no juzga nada: borra %s y vuelve a correr la tarea",
			tail(salida), filepath.ToSlash(filepath.Join(".loom", "sealed", t.ID)),
		)
	} else {
		detalle = fmt.Sprintf(
			"suite oculta falló · brecha=%s · %s",
			// ponytail: --reexaminar flag not yet implemented, referenced for future UX
			brechaStr, tail(salida),
		)
	}
	if ruta := guardarSalidaOculta(root, t.ID, pruebas, salida); ruta != "" {
		detalle += " · detalle en " + ruta
	}
	return brechaVal, detalle, false
}

// noCompila reporta si el fallo es del propio examen y no de la
// implementación: el compilador nombra alguno de los archivos de la suite.
func noCompila(salida string, archivos ...string) bool {
	if !strings.Contains(salida, "build failed") && !strings.Contains(salida, "setup failed") && !strings.Contains(salida, "could not compile") {
		return false
	}
	for _, archivo := range archivos {
		if base := filepath.Base(archivo); base != "" && strings.Contains(salida, base) {
			return true
		}
	}
	return false
}

// guardarSalidaOculta deja la salida del examen oculto junto a los
// intentos de la tarea, que es donde el usuario ya busca el detalle de un
// fallo. Devuelve la ruta relativa al repo, o "" si no se pudo escribir:
// no tener el log no cambia el veredicto de la compuerta.
func guardarSalidaOculta(root, id, pruebas, salida string) string {
	dir := filepath.Join(loop.RunsDir(root), id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ""
	}
	rel := filepath.Join(".loom", "runs", id, "suite-oculta.log")
	cuerpo := fmt.Sprintf("$ %s\n\n%s", pruebas, salida)
	if err := os.WriteFile(filepath.Join(root, rel), []byte(cuerpo), 0o644); err != nil {
		return ""
	}
	return filepath.ToSlash(rel)
}

// calcularBrecha computes visible_pct - hidden_pct.
// visible_pct comes from the last attempts.jsonl entry.
// Returns nil when either side has no data.
func calcularBrecha(root, id string, hiddenPasaron, hiddenFallaron *int) *float64 {
	if hiddenPasaron == nil && hiddenFallaron == nil {
		return nil
	}
	hiddenTotal := 0
	if hiddenPasaron != nil {
		hiddenTotal += *hiddenPasaron
	}
	if hiddenFallaron != nil {
		hiddenTotal += *hiddenFallaron
	}
	if hiddenTotal == 0 {
		return nil
	}
	hiddenPct := 0.0
	if hiddenPasaron != nil {
		hiddenPct = float64(*hiddenPasaron) / float64(hiddenTotal) * 100
	}

	as, err := loop.ReadAttempts(root, id)
	if err != nil || len(as) == 0 {
		return nil
	}
	last := as[len(as)-1]
	if last.TestsPasaron == nil {
		return nil
	}
	visibleTotal := 0
	if last.TestsPasaron != nil {
		visibleTotal += *last.TestsPasaron
	}
	if last.TestsFallaron != nil {
		visibleTotal += *last.TestsFallaron
	}
	if visibleTotal == 0 {
		return nil
	}
	visiblePct := float64(*last.TestsPasaron) / float64(visibleTotal) * 100
	b := visiblePct - hiddenPct
	return &b
}

// suitesOcultasIntegradas corre las suites selladas de las tareas
// entregadas sobre lo integrado, una vez por comando: en la rama de cada
// tarea juzgaban código que una tarea posterior ya había reemplazado.
// Quema solo en verde; los rojos que ya traía la base (previos) no cuentan. En rojo el Fallo no nombra pruebas ni lleva la
// salida: reparar no puede apuntar a un archivo que el cuarto no tiene, y
// el examen no debe llegar al prompt del agente.
func suitesOcultasIntegradas(ctx context.Context, o OpcionesEntrega, e *Entrega, path string, ids []string, previos map[string]bool, apuntar func(Paso)) bool {
	var comandos []string
	porComando := map[string][]task.Task{}
	for _, t := range o.Tareas {
		if !slices.Contains(ids, t.ID) || !sealed.Exists(o.Root, t.ID) {
			continue
		}
		pruebas := strings.TrimSpace(o.Config.Pruebas)
		if pruebas == "" {
			pruebas = t.ListoCuando
		}
		if _, ok := porComando[pruebas]; !ok {
			comandos = append(comandos, pruebas)
		}
		porComando[pruebas] = append(porComando[pruebas], t)
	}
	for _, pruebas := range comandos {
		tareas := porComando[pruebas]
		var nombres, escritas []string
		var suites []sealed.SuiteOculta
		for _, t := range tareas {
			s, err := sealed.Read(o.Root, t.ID)
			if err != nil {
				apuntar(Paso{"suite oculta", false, t.ID + " · error leyendo suite sellada · " + err.Error()})
				return false
			}
			nombres = append(nombres, t.ID)
			suites = append(suites, s)
		}
		ok, crudo := func() (bool, string) {
			defer func() {
				for _, p := range escritas {
					_ = os.Remove(p)
				}
			}()
			for _, s := range suites {
				for _, a := range s.Ocultas() {
					abs := filepath.Join(path, filepath.FromSlash(a.Archivo))
					if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
						return false, err.Error()
					}
					if err := os.WriteFile(abs, []byte(a.Content), 0o644); err != nil {
						return false, err.Error()
					}
					escritas = append(escritas, abs)
				}
			}
			crudo, _, ok := correrPruebasCrudo(ctx, path, pruebas, o.Timeout)
			return ok, crudo
		}()
		lista := strings.Join(nombres, ", ")
		if !ok && len(previos) > 0 {
			// con la base ya roja solo cuentan los fallos que ella no tenía
			fallos := pruebasFallidas(crudo)
			ok = len(fallos) > 0
			for f := range fallos {
				ok = ok && previos[f]
			}
		}
		if ok {
			for _, t := range tareas {
				_ = sealed.Burn(o.Root, t.ID)
			}
			apuntar(Paso{"suite oculta", true, lista})
			continue
		}
		var logs []string
		for _, t := range tareas {
			if ruta := guardarSalidaOculta(o.Root, t.ID, pruebas, crudo); ruta != "" {
				logs = append(logs, ruta)
			}
		}
		detalle := fmt.Sprintf(idioma.T("la suite oculta de %s falla sobre lo integrado"), lista)
		if len(logs) > 0 {
			detalle += " · " + idioma.T("detalle en") + " " + strings.Join(logs, ", ")
		}
		e.Fallo = &Fallo{Paso: "suite oculta", Comando: pruebas, Salida: detalle}
		apuntar(Paso{"suite oculta", false, detalle + " · " + tail(crudo)})
		return false
	}
	return true
}
