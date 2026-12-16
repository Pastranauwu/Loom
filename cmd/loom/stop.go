package main

import (
	"errors"
	"github.com/Pastranauwu/loom/internal/idioma"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Pastranauwu/loom/internal/state"
	"github.com/spf13/cobra"
)

// corridaPath guarda el pid de la corrida viva (run o up), para que
// `loom stop` sepa a quién parar desde otra terminal o con la
// corrida en --background.
func corridaPath(root string) string {
	return filepath.Join(root, ".loom", "corrida.pid")
}

func entregaPath(root string) string {
	return filepath.Join(root, ".loom", "entrega.pid")
}

// pidsDe lee una marca: un pid por línea. Dos `run` a la vez son
// válidos (cada uno con sus tareas) y cada uno deja el suyo.
func pidsDe(marca string) []int {
	b, _ := os.ReadFile(marca)
	var pids []int
	for _, l := range strings.Fields(string(b)) {
		if n, err := strconv.Atoi(l); err == nil {
			pids = append(pids, n)
		}
	}
	return pids
}

func escribirPids(marca string, pids []int) error {
	if len(pids) == 0 {
		return os.Remove(marca)
	}
	var b strings.Builder
	for _, p := range pids {
		b.WriteString(strconv.Itoa(p) + "\n")
	}
	return os.WriteFile(marca, []byte(b.String()), 0o644)
}

// marcarCorrida suma este proceso a las corridas vivas y devuelve con
// qué soltarlo. Si ya está anotado (up que llama a run), no hace nada:
// así el run de adentro no borra la marca antes de que up entregue.
// Antes pisaba el pid de la otra corrida, y el segundo `run` se creía
// solo y retomaba las tareas en_curso del primero: dos agentes en un
// cuarto.
// ponytail: leer-y-escribir sin candado; dos arranques en el mismo
// milisegundo pueden perder un pid.
func marcarCorrida(root string) func() {
	pid := os.Getpid()
	var vivos []int
	for _, p := range pidsDe(corridaPath(root)) {
		if p == pid {
			return func() {}
		}
		if esLoom(p) {
			vivos = append(vivos, p)
		}
	}
	if escribirPids(corridaPath(root), append(vivos, pid)) != nil {
		return func() {}
	}
	return func() {
		var resto []int
		for _, p := range pidsDe(corridaPath(root)) {
			if p != pid {
				resto = append(resto, p)
			}
		}
		_ = escribirPids(corridaPath(root), resto)
	}
}

// otraCorridaViva reporta si hay otra corrida de loom trabajando en
// este repo: corrida.pid anota un proceso que existe y no es este.
func otraCorridaViva(root string) bool {
	for _, p := range pidsDe(corridaPath(root)) {
		if p != os.Getpid() && esLoom(p) {
			return true
		}
	}
	return false
}

func newStopCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "stop",
		Short: "para la corrida en curso y a sus agentes",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := projectRoot()
			if err != nil {
				return err
			}
			// la corrida (run, up, apply) y la entrega (ship) dejan cada
			// una su marca: loom stop para las dos
			var paradosPids []int
			for _, marca := range []string{corridaPath(root), entregaPath(root)} {
				for _, pid := range pidsDe(marca) {
					if !esLoom(pid) {
						continue
					}
					if err := pararProceso(pid); err != nil {
						return errors.New(idioma.T("no se pudo parar la corrida ") + strconv.Itoa(pid) + " · " + err.Error())
					}
					paradosPids = append(paradosPids, pid)
				}
				_ = os.Remove(marca)
			}
			if apagarVista(root) {
				out.Line(idioma.T("vista previa apagada"))
			}
			if len(paradosPids) == 0 {
				out.Line(idioma.T("no hay corrida en curso"))
				return nil
			}

			// lo que estaba en curso queda detenido: sin esto el tablero
			// la pinta corriendo hasta que el latido se pone rancio
			var paradas []string
			estados, _ := state.List(root)
			for _, s := range estados {
				if s.Estado != state.EnCurso {
					continue
				}
				s.Estado, s.UltimoError = state.Detenida, "parada con loom stop"
				if state.Save(root, s) == nil {
					paradas = append(paradas, s.ID)
				}
			}
			for _, pid := range paradosPids {
				out.Line(idioma.T("corrida %d parada"), pid)
			}
			if len(paradas) > 0 {
				out.Line(idioma.T("detenidas · %s · retómalas con loom run --retry"), strings.Join(paradas, ", "))
			}
			return nil
		},
	}
}

// tomarEntrega reserva la entrega del repo para este proceso. Dos `ship`
// a la vez rehacían el mismo cuarto de entrega uno debajo del otro, y el
// segundo corría las pruebas sobre un árbol a medio montar. Una marca de
// un proceso que ya murió no cuenta: se toma encima.
func tomarEntrega(root string) (func(), error) {
	p := entregaPath(root)
	pid := strconv.Itoa(os.Getpid())
	if b, err := os.ReadFile(p); err == nil {
		otro := strings.TrimSpace(string(b))
		if otro == pid {
			return func() {}, nil
		}
		if n, err := strconv.Atoi(otro); err == nil && esLoom(n) {
			return nil, errors.New(idioma.T("ya hay una entrega en curso (pid ") + otro + ") · espera a que termine o párala con loom stop")
		}
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(p, []byte(pid), 0o644); err != nil {
		return nil, err
	}
	// la vista previa ocupa puerto y carpeta de lo que se va a entregar
	apagarVista(root)
	return func() {
		if b, err := os.ReadFile(p); err == nil && strings.TrimSpace(string(b)) == pid {
			_ = os.Remove(p)
		}
	}, nil
}
