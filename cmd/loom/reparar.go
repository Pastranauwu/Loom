package main

import (
	"errors"
	"fmt"
	"github.com/Pastranauwu/loom/internal/idioma"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Pastranauwu/loom/internal/config"
	"github.com/Pastranauwu/loom/internal/room"
	"github.com/Pastranauwu/loom/internal/ship"
	"github.com/Pastranauwu/loom/internal/state"
	"github.com/Pastranauwu/loom/internal/task"
)

func newRepararCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "repair [id]",
		Aliases: []string{"reparar"},
		Short:   "reabre la tarea que rompió la última entrega conjunta",
		Long: `Cuando ship --all frena al probar el conjunto (integradas o aceptación),
reparar reabre la tarea responsable con el fallo en su contrato y la corre
de nuevo en su cuarto. Sin id elige la tarea que toca el código que cubre
la prueba que falló; con id reabre esa.

No se crea un agente nuevo: quien repara es la tarea que hizo el cambio,
con su contrato delante, y con modelo medio como mínimo. Decidir si está
mal el código o la prueba vieja no es trabajo para el modelo liviano.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := projectRoot()
			if err != nil {
				return err
			}
			a, hay := ship.LeerAceptacion(root)
			if !hay || a.Fallo == nil {
				return errors.New(idioma.T("la última entrega no frenó al probar el conjunto · nada que reparar (corre loom ship --all)"))
			}
			dir := config.TasksDir(root)
			var entregadas []task.Task
			for _, id := range a.Tareas {
				if t, err := task.Load(dir, id); err == nil {
					entregadas = append(entregadas, t)
				}
			}
			var id string
			if len(args) == 1 {
				id = args[0]
				if err := validTaskID(id); err != nil {
					return err
				}
			} else {
				ids := responsables(entregadas, a.Fallo.Pruebas)
				switch len(ids) {
				case 1:
					id = ids[0]
				case 0:
					// no hay tarea que reabrir cuando lo que falta es la
					// prueba misma: nadie la escribió (se borró
					// la tarea final y la aceptación la seguía pidiendo)
					if f := task.PruebaSinEscribir(root, a.Fallo.Comando); f != "" {
						return fmt.Errorf(idioma.T("%s no existe y ninguna tarea la escribe · no hay nada que reabrir · crea la tarea que la escriba (loom task add) o quita `%s` de la aceptación en .loom/feature.json"), f, a.Fallo.Comando)
					}
					return fmt.Errorf(idioma.T("no sé qué tarea rompió %s · %s · di cuál con loom reparar T-00N"), a.Fallo.Comando, a.Fallo.Salida)
				default:
					return fmt.Errorf(idioma.T("varias tareas tocan ese código: %s · di cuál con loom reparar T-00N"), strings.Join(ids, ", "))
				}
			}
			return repararTarea(root, id, *a.Fallo)
		},
	}
}

// repararTarea reabre una tarea lista con el fallo del conjunto en su
// contrato y la corre de nuevo en su cuarto.
func repararTarea(root, id string, f ship.Fallo) error {
	if _, err := reabrir(root, id, f); err != nil {
		return err
	}
	out.Line(idioma.T("· %s reabierta con el fallo de %s en su contrato · se reusa su cuarto"), id, f.Paso)
	return runCmd(1, "", "", true, false)
}

// reabrir guarda el contrato con el fallo del conjunto y deja la tarea
// lista como pendiente, con su cuarto, puerto y punto de partida.
func reabrir(root, id string, f ship.Fallo) (task.Task, error) {
	dir := config.TasksDir(root)
	t, err := task.Load(dir, id)
	if err != nil {
		return t, err
	}
	st, err := state.Get(root, id)
	if err != nil {
		return t, err
	}
	if st.Estado != state.Lista {
		return t, fmt.Errorf(idioma.T("%s no está lista (estado %s) · reparar reabre tareas que ya habían salido verdes"), id, st.Estado)
	}
	if strings.Contains(t.Notas, marcaReparar) && !strings.Contains(t.Notas, marcaRehacer) {
		// la reparación ya falló una vez: parchar encima del mismo
		// enfoque no arregla, se rehace desde el contrato
		if err := rehacerDeCero(filepath.Join(room.Dir(root), id), st.Commit, id, nil); err != nil {
			return t, err
		}
		t.Notas = strings.TrimSpace(t.Notas) + "\n\n" + marcaRehacer + "The repair did not fix the integration, so every file you changed was reset to where you started. Build it again from this contract with a new approach; do not rebuild what failed. The failure:\n" + fallaron(f) + f.Salida
	} else {
		t = reabierta(t, f)
	}
	if err := task.Save(dir, t); err != nil {
		return t, err
	}
	return t, state.Save(root, state.State{ID: id, Estado: state.Pendiente, Rama: st.Rama, Puerto: st.Puerto, Commit: st.Commit})
}

// idEnCorrida es la tarea que se repara dentro de la corrida: la única
// responsable que ya está integrada y no se reparó antes.
func idEnCorrida(listas []task.Task, f ship.Fallo, integrada map[string]bool) string {
	id := autoReparable(listas, f)
	for _, t := range listas {
		if t.ID == id && integrada[id] && !strings.Contains(t.Notas, marcaReparar) {
			return id
		}
	}
	return ""
}

// marcaReparar abre la nota que reabierta deja en el contrato.
const marcaReparar = "REPAIR. "

// marcaRehacer abre la nota de la segunda vuelta, que rehace desde el
// contrato; después decide el humano.
const marcaRehacer = "REDO. "

// frenoConjunto es la entrega que frenó al probar el conjunto con una
// sola tarea responsable: up la repara sola una vez.
type frenoConjunto struct {
	error
	id    string
	fallo ship.Fallo
}

// autoReparable dice qué tarea reabrir sin preguntar: una sola
// responsable que no se haya rehecho ya. La primera vuelta repara, la
// segunda rehace de cero; una tercera es del humano.
func autoReparable(listas []task.Task, f ship.Fallo) string {
	ids := responsables(listas, f.Pruebas)
	if len(ids) != 1 {
		return ""
	}
	for _, t := range listas {
		if t.ID == ids[0] && !strings.Contains(t.Notas, marcaRehacer) {
			return t.ID
		}
	}
	return ""
}

// responsables son las tareas que tocan el código que cubre una prueba
// fallida: su archivo de código se llama como la prueba.
//
// ponytail: empareja por nombre de archivo (tutoriales.test.ts ↔
// tutoriales.ts). Una prueba que cubre varios módulos o que no se llama
// como ninguno no encuentra a nadie y hay que dar el id a mano. Seguir
// los imports de la prueba si esto se queda corto.
func responsables(tareas []task.Task, pruebas []string) []string {
	var ids []string
	for _, t := range tareas {
		for _, f := range t.TocarSolo {
			if task.EsArchivoDePrueba(f) {
				continue
			}
			for _, p := range pruebas {
				if raiz(f) == raiz(p) && !slices.Contains(ids, t.ID) {
					ids = append(ids, t.ID)
				}
			}
		}
	}
	if len(ids) > 0 {
		return masRecientes(tareas, ids)
	}
	// ningún módulo se llama como la prueba (una de integración, de punta
	// a punta): responde la tarea que la escribió
	for _, t := range tareas {
		for _, p := range pruebas {
			if slices.Contains(t.TocarSolo, p) && !slices.Contains(ids, t.ID) {
				ids = append(ids, t.ID)
			}
		}
	}
	return masRecientes(tareas, ids)
}

// masRecientes quita de ids cada tarea de la que otra de ids depende,
// directa o indirectamente: el código que reemplazó la última es suyo.
func masRecientes(tareas []task.Task, ids []string) []string {
	deps := map[string][]string{}
	for _, t := range tareas {
		deps[t.ID] = t.DependeDe
	}
	var alcanza func(desde, hasta string, visto map[string]bool) bool
	alcanza = func(desde, hasta string, visto map[string]bool) bool {
		for _, d := range deps[desde] {
			if d == hasta {
				return true
			}
			if !visto[d] {
				visto[d] = true
				if alcanza(d, hasta, visto) {
					return true
				}
			}
		}
		return false
	}
	var quedan []string
	for _, id := range ids {
		if !slices.ContainsFunc(ids, func(o string) bool { return o != id && alcanza(o, id, map[string]bool{}) }) {
			quedan = append(quedan, id)
		}
	}
	return quedan
}

// raiz es el nombre de un archivo sin extensión ni marcas de prueba.
func raiz(f string) string {
	b := path.Base(f)
	b = strings.TrimSuffix(b, path.Ext(b))
	for _, s := range []string{".test", ".spec", "_test"} {
		b = strings.TrimSuffix(b, s)
	}
	return strings.TrimPrefix(b, "test_")
}

// reabierta es el contrato de una tarea que vuelve a correr para reparar
// lo que rompió al integrarse: el fallo entra a su listo_cuando y a sus
// notas, y las pruebas que fallaron entran a su alcance.
func reabierta(t task.Task, f ship.Fallo) task.Task {
	comando := f.Comando
	// la suite completa en el cuarto de una tarea puede fallar por lo que
	// todavía no tiene de sus hermanas: se corre solo lo que falló
	// en la forma que entiende su runner (Selectores); un fallo guardado
	// antes de que existieran solo trae los archivos
	solo := f.Selectores
	if len(solo) == 0 {
		solo = f.Pruebas
	}
	if len(solo) > 0 && len(task.ArchivosDePrueba(comando)) == 0 {
		comando += " " + strings.Join(solo, " ")
	}
	if !strings.Contains(t.ListoCuando, comando) {
		t.ListoCuando += " && (" + comando + ")"
	}
	for _, p := range f.Pruebas {
		if !slices.Contains(t.TocarSolo, p) {
			t.TocarSolo = append(t.TocarSolo, p)
		}
	}
	// decidir entre "mi código está mal" y "la prueba vieja quedó
	// obsoleta" pide leer el contrato con cuidado: no es del liviano
	if t.Peso == "" || t.Peso == "liviana" {
		t.Peso = "media"
	}
	t.Notas = strings.TrimSpace(t.Notas) + "\n\n" + marcaReparar + "Your work went green alone, but on integration with the other tasks `" + f.Comando + "` failed:\n" + fallaron(f) + f.Salida +
		"\nObsolete: of the tests that already existed (" + strings.Join(f.Pruebas, ", ") + ") only what this contract explicitly asked to change. If the contract asked for that change, update only that assertion; if it did not, the test is right and what you fix is your code. Do not delete or relax any other case."
	return t
}

// fallaron es la línea de las notas que nombra las pruebas que fallaron.
func fallaron(f ship.Fallo) string {
	if len(f.Nombres) == 0 {
		return ""
	}
	return "Pruebas que fallaron: " + strings.Join(f.Nombres, ", ") + "\n"
}
