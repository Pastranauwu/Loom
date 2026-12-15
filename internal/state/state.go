// Package state tracks the runtime state of each task in
// .loom/state/<id>.json. State files are machine-managed, so they
// are JSON; the contract stays in yaml for humans.
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Pastranauwu/loom/internal/idioma"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Task states. Transitions: pendiente → en_curso → lista | detenida.
const (
	Pendiente = "pendiente"
	EnCurso   = "en_curso"
	Lista     = "lista"
	Detenida  = "detenida"
)

// DatosFronteras holds a task's pending boundary violations. State embeds
// it through a pointer so State stays comparable; State.Fronteras is promoted.
type DatosFronteras struct {
	Fronteras []string `json:"fronteras,omitempty"`
}

// State is the runtime record of one task.
type State struct {
	ID          string `json:"id"`
	Estado      string `json:"estado"`
	Intentos    int    `json:"intentos"`
	Rama        string `json:"rama,omitempty"`
	Puerto      int    `json:"puerto,omitempty"`
	UltimoError string `json:"ultimo_error,omitempty"`
	Pregunta    string `json:"pregunta,omitempty"`
	// Consulta es la pregunta que hizo el agente y nadie ha contestado.
	// Pregunta es el motivo de cualquier paro; esta, solo la que espera
	// un `loom answer <id>`.
	Consulta string `json:"consulta,omitempty"`
	// Aviso marca una tarea lista que la suite del conjunto señala como
	// probable responsable de un fallo (ámbar en el tablero). Todo Save
	// nuevo lo borra: reabrirla o volver a correrla lo limpia.
	Aviso string `json:"aviso,omitempty"`
	// Commit es el commit desde el que se creó el cuarto. Es lo que
	// separa el trabajo propio de la tarea del que heredó de una oleada
	// anterior, y sobrevive a que `ship` aplane su rama: sin él, una
	// segunda pasada de la esclusa medía el cuarto entero contra la rama
	// base y el presupuesto salía inflado.
	Commit string `json:"commit,omitempty"`
	// Sesion y UltimoTurno son la conversación del agente en el cuarto y
	// el contexto de su último turno. Sobreviven a que el proceso muera
	// (stop, SIGKILL, laptop suspendida) para que `run --retry` continúe
	// esa conversación en vez de reenviar el prompt entero y releer el
	// repo. UltimoTurno importa porque `puedeReanudar` lo necesita para
	// no continuar una sesión que el proveedor ya no puede sostener.
	Sesion      string `json:"sesion,omitempty"`
	UltimoTurno int    `json:"ultimo_turno,omitempty"`
	// Fronteras son las violaciones de frontera de módulo que quedaron en
	// un verde tras su reintento; ship las muestra en su paso consultivo.
	*DatosFronteras
}

// SetFronteras guarda las violaciones que sobrevivieron al reintento.
func (s *State) SetFronteras(v []string) {
	if len(v) == 0 {
		s.DatosFronteras = nil
		return
	}
	s.DatosFronteras = &DatosFronteras{Fronteras: v}
}

// Dir returns the state directory of the repository at root.
func Dir(root string) string {
	return filepath.Join(root, ".loom", "state")
}

func path(root, id string) string {
	return filepath.Join(Dir(root), id+".json")
}

// Get reads the state of a task. A task without file is pendiente.
func Get(root, id string) (State, error) {
	data, err := os.ReadFile(path(root, id))
	if errors.Is(err, os.ErrNotExist) {
		return State{ID: id, Estado: Pendiente}, nil
	}
	if err != nil {
		return State{}, err
	}
	var s State
	if err := json.Unmarshal(data, &s); err != nil {
		return State{}, fmt.Errorf(idioma.T("state/%s.json corrupto · %s · bórralo y reintenta"), id, err)
	}
	// un estado listo anterior a este campo no trae fronteras: se inicializa
	// para que s.Fronteras siempre se pueda leer.
	if s.Estado == Lista && s.DatosFronteras == nil {
		s.DatosFronteras = &DatosFronteras{}
	}
	return s, nil
}

// Save writes the state of a task.
func Save(root string, s State) error {
	if err := os.MkdirAll(Dir(root), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path(root, s.ID), append(data, '\n'), 0o644)
}

// List returns every state file, sorted by ID.
func List(root string) ([]State, error) {
	entries, err := os.ReadDir(Dir(root))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var states []State
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		s, err := Get(root, strings.TrimSuffix(e.Name(), ".json"))
		if err != nil {
			return nil, err
		}
		states = append(states, s)
	}
	sort.Slice(states, func(i, j int) bool { return states[i].ID < states[j].ID })
	return states, nil
}

// Remove deletes the state file of a task.
func Remove(root, id string) error {
	err := os.Remove(path(root, id))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
