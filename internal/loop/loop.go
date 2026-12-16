package loop

import (
	"context"
	"errors"
	"fmt"
	"github.com/Pastranauwu/loom/internal/idioma"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Pastranauwu/loom/internal/config"
	"github.com/Pastranauwu/loom/internal/esqueleto"
	"github.com/Pastranauwu/loom/internal/plan"
	"github.com/Pastranauwu/loom/internal/room"
	"github.com/Pastranauwu/loom/internal/sealed"
	"github.com/Pastranauwu/loom/internal/skills"
	"github.com/Pastranauwu/loom/internal/state"
	"github.com/Pastranauwu/loom/internal/task"
)

// DefaultTimeout is the fallback for PruebaTimeout when Options no lo fija.
const DefaultTimeout = 5 * time.Minute

// DefaultAgentTimeout is the fallback for AgentTimeout. Más largo que
// DefaultTimeout a propósito: una invocación real de agente (edición
// multi-archivo, no solo correr pruebas) tarda más que una corrida de
// pruebas, y cortarla a los 5 minutos quemaba el intento antes de que el
// agente terminara — causa habitual de "se agotaron los intentos" sin PR.
const DefaultAgentTimeout = 20 * time.Minute

// Agent es lo mínimo que el bucle pide al ejecutor: una invocación por
// intento y el gasto de tokens que produjo. La interfaz se declara aquí,
// del lado del consumidor; los adaptadores de internal/executor la
// satisfacen con un shim en cmd/run, sin que el bucle dependa de un
// paquete en obra.
type Agent interface {
	Name() string
	Run(ctx context.Context, req Request) (Result, error)
}

// ErrDetener es un error que el agente devuelve cuando agotó sus propios
// caminos y reintentar no cambiaría nada. Lo produce la recursión
// (internal/recurse) cuando una subtarea quedó roja tras escalar de
// modelo y consultar al orquestador: hacer que el bucle del padre repita
// la descomposición entera quemaría los intentos restantes contra la
// misma pared. El bucle lo trata como detenida inmediata, sin correr
// listo_cuando ni gastar un intento más.
type ErrDetener struct{ Motivo string }

func (e *ErrDetener) Error() string { return e.Motivo }

// MotivoPresupuesto es el motivo con que se detiene una tarea cuando la
// corrida quemó su tope de tokens (`presupuesto_tokens` en config.yml).
// Es una constante para que la recursión y la interfaz lo reconozcan.
const MotivoPresupuesto = "presupuesto de tokens agotado · sube presupuesto_tokens en config.yml o dejalo en 0 para correr sin tope"

// MotivoVentanas es el motivo con que se detiene una tarea cuando su
// gasto pasaría un tope de una ventana rodante (5h/semanal/mensual) del
// proveedor (`presupuesto:` en config.yml). El ledger es global de la
// cuenta, así que vale entre proyectos.
const MotivoVentanas = "ventana de presupuesto agotada · revisa loom usage · sube el tope en el bloque presupuesto: de config.yml"

// Examinador genera la suite de pruebas ciega antes de que el
// implementador empiece. La interfaz vive en loop para evitar
// un ciclo de importación con el paquete examiner.
type Examinador interface {
	Run(ctx context.Context, roomPath string) (bool, error)
}

// Revisor juzga la implementación verde en tests contra su contrato
// (rol `revisor`). Tests verdes no implican contrato cumplido: con
// modelos livianos es habitual que pasen el examen sin hacer lo que
// decía la tarea (happy path, caso exacto del test). Un revisor que
// pide cambios deja la tarea roja y su veredicto entra como contexto
// del intento siguiente — es revisión temprana por tarea, no al final.
type Revisor interface {
	// Revisar devuelve si la tarea puede darse por cumplida y, si no,
	// qué corregir. El diff es el trabajo acumulado desde la base.
	Revisar(ctx context.Context, roomPath string, tarea task.Task, diff string, intento int) (aprobada bool, cambios string, tokens Tokens)
}

// Request es una invocación del agente dentro de su cuarto.
type Request struct {
	RoomPath     string
	Prompt       string
	AllowedGlobs []string
	Model        string
	Effort       string // "" = el default del CLI
	Timeout      time.Duration
	Env          []string
	// Texto pide un agente sin herramientas que solo responde (el
	// examinador); el implementador las necesita.
	Texto bool
	// Sesion continues a previous agent session (empty if the CLI gives none).
	Sesion string
	// Avance recibe, mientras el agente trabaja, lo importante que va
	// haciendo (un comando, un archivo leído, un turno terminado). Nil no
	// reporta nada.
	Avance func(string)
}

// Result es lo que devolvió una invocación.
type Result struct {
	Stdout   string
	Stderr   string // diagnóstico del CLI: por qué no llegó al modelo
	Text     string // respuesta textual del agente (campo "result" del JSON de claude)
	ExitCode int
	Tokens   Tokens
	Sesion   string
}

// Options lleva las dependencias del bucle.
type Options struct {
	Agent          Agent
	Root           string
	Room           room.Room
	Task           task.Task
	Model          string
	Effort         string        // esfuerzo del implementador; "" = default del CLI
	Base           string        // rama base para el diff de símbolos
	PatronesPrueba []string      // rutas de prueba que nunca se editan
	AgentTimeout   time.Duration // timeout de cada invocación del agente
	PruebaTimeout  time.Duration // timeout de cada listo_cuando
	Env            []string      // variables propias del cuarto (PORT, ...)
	// Ventana es el contexto del modelo y ResumeBelowPct el porcentaje bajo
	// el cual el siguiente intento continúa la sesión en vez de reenviar el prompt.
	Ventana        int
	ResumeBelowPct int
	// SesionInicial y UltimoTurnoInicial retoman la conversación de una
	// corrida anterior que murió a media tarea (stop, SIGKILL). Sin esto,
	// `run --retry` arrancaba con sesión vacía y volvía a mandar el prompt
	// entero, releyendo el repo: el gasto de contexto que el resume dentro
	// de una misma corrida ya evitaba, se repetía entre corridas.
	SesionInicial      string
	UltimoTurnoInicial int

	// Interfaces son las firmas congeladas de las tareas hermanas que
	// esta consume, ya resueltas por el que llama. Sin esto el
	// agente inventa la firma: las tareas de una misma oleada corren en
	// cuartos separados y no pueden leerse entre sí.
	Interfaces []string

	// Constitucion es el contenido de .loom/constitution.md,
	// ya cargado por quien llama. Si está vacío, no se inyecta nada.
	Constitucion string

	// Skills son las habilidades del rol asignado, solo
	// nombres — etiquetas descriptivas en el prompt.
	Skills []string

	// SkillsContenido es el cuerpo completo de los paquetes de skill real
	// (internal/skills) resueltos para este rol, ya cargado por quien
	// llama. Vacío si no hay ninguno instalado.
	SkillsContenido string

	// OnIntento, si no es nil, avisa cuándo empieza y termina cada
	// intento. Es la única señal de vida en modo plano: una invocación
	// de agente puede tardar veinte minutos y hasta ahora no imprimía
	// nada hasta el final de la corrida entera.
	OnIntento func(intento int, fase string)

	// OnAvance, si no es nil, recibe lo que el agente va haciendo dentro
	// del intento (un comando, un archivo leído, un turno). OnIntento dice
	// en qué fase está; OnAvance dice qué está haciendo ahí dentro.
	OnAvance func(string)

	// Examinador, si no es nil, se invoca una vez antes del bucle del
	// implementador para escribir la suite visible y sellar la oculta
	// Si falla, el bucle continúa sin pruebas ciegas.
	Examinador Examinador

	// Revisor, si no es nil, juzga cada intento verde en tests contra
	// el contrato. Si pide cambios, el intento queda rojo y su veredicto
	// se inyecta como contexto del siguiente. Su gasto cuenta igual que
	// el del agente (presupuesto y ventanas).
	Revisor Revisor

	// Presupuesto, si no es nil, recibe el gasto de cada intento. Devuelve
	// false cuando la corrida ya quemó su tope: el bucle se detiene con el
	// motivo en vez de gastar el intento siguiente. Solo los bucles hoja
	// lo reciben — el padre recursivo ya lo ve por sus subtareas y no
	// cuenta doble el agregado.
	Presupuesto interface{ Gastar(int) bool }

	// Proveedor es el proveedor del ejecutor (opencode | claude), para
	// atribuir el gasto al ledger de ventanas.
	Proveedor string
	// Ventanas registra el gasto de cada intento en el ledger de ventanas
	// rodantes (internal/ventanas), verde o rojo por igual. Devuelve false
	// cuando ese gasto pasaría un tope configurado para el proveedor: el
	// bucle se detiene con el motivo. Solo los bucles hoja lo reciben.
	Ventanas interface{ Registrar(string, int) bool }

	// SinSaldo, si no es nil, reconoce en el error del agente una cuenta
	// sin fondos o sin cupo: el intento siguiente daría lo mismo.
	SinSaldo func(msg string) bool
	// Estricto, si no es nil, devuelve lo que la esclusa de salida va a
	// rechazar del diff de la tarea ("" = nada). Se mira en cada intento
	// verde: lo arregla el agente ahora y no el humano al entregar.
	Estricto func(diff string, t task.Task) string

	// Fronteras, si no es nil, devuelve las fronteras de módulo rotas por
	// el intento; un verde con violaciones se reintenta una vez por Run.
	Fronteras func(dir, base string) []string
}

// Outcome es el resultado de correr el bucle sobre una tarea.
type Outcome struct {
	Verde       bool   `json:"verde"`
	Intentos    int    `json:"intentos"`
	UltimoError string `json:"ultimo_error,omitempty"`
	Pregunta    string `json:"pregunta,omitempty"`
	// NoEscalar marca un rojo que un modelo más caro no arregla: la
	// prueba ni llegó a correr, el agente solo tocó lo que la reversión
	// de alcance quita, o la tarea ya gastó su tope. En una corrida real, la
	// escalera a qwen-max pagó el 95% de la corrida contra una prueba
	// que no existía.
	NoEscalar bool `json:"no_escalar,omitempty"`
	// Consulta es la pregunta con que el agente cerró un rojo: la tarea se
	// detiene y, contestada con `loom answer`, sigue en su misma sesión.
	Consulta string `json:"consulta,omitempty"`
	// Infra marca que el agente nunca llegó al modelo (credencial, cuota
	// de un momento, red): no es un rojo de la tarea. Quien llama releva
	// a otro proveedor o la deja pendiente.
	Infra bool `json:"infra,omitempty"`
	// Sesion y UltimoTurno son la conversación que dejó el bucle y el
	// contexto de su último turno, para que quien llama la persista y una
	// corrida posterior la retome. Vacíos si el CLI no da sesión.
	Sesion      string   `json:"sesion,omitempty"`
	UltimoTurno int      `json:"ultimo_turno,omitempty"`
	Fronteras   []string `json:"fronteras,omitempty"`
}

// esperasInfra son las pausas antes de repetir una invocación que no
// llegó al modelo. Variable para que las pruebas no esperen.
var esperasInfra = []time.Duration{5 * time.Second, 20 * time.Second}

// esperasCuota reemplazan a esperasInfra cuando el proveedor respondió con
// límite de cuota (infraCuota): 5 s no alcanzan para que se abra la
// ventana. claude espera el reset exacto dentro del adaptador; esto cubre
// a codex y opencode, que no lo informan en un formato conocido.
var esperasCuota = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute}

// Run dirige el bucle de intentos e instrumenta cada uno en attempts.jsonl.
// Devuelve el Outcome; solo error si el mecanismo falla (no si la tarea
// se agotó: detenerse es un resultado válido, no un fallo).
func Run(ctx context.Context, o Options) (out Outcome, err error) {
	// sesion y ultimoTurno viven aquí para estamparse en cualquier salida:
	// quien llama persiste la conversación y una corrida posterior la retoma
	// sin reenviar el prompt entero. El defer corre también en los retornos
	// por agotamiento o presupuesto, que es justo cuando hay trabajo previo.
	var sesion string
	var ultimoTurno int
	defer func() {
		if out.Sesion == "" {
			out.Sesion = sesion
		}
		if out.UltimoTurno == 0 {
			out.UltimoTurno = ultimoTurno
		}
	}()

	if o.Agent == nil {
		return Outcome{}, errors.New(idioma.T("bucle sin ejecutor · elige uno con loom doctor"))
	}
	if o.Room.Path == "" {
		return Outcome{}, errors.New(idioma.T("bucle sin cuarto · crea el worktree antes de correr"))
	}
	if o.AgentTimeout <= 0 {
		o.AgentTimeout = DefaultAgentTimeout
	}
	if o.PruebaTimeout <= 0 {
		o.PruebaTimeout = DefaultTimeout
	}
	// el .venv del cuarto va delante en el PATH del agente y de la prueba
	o.Env = append(append([]string(nil), o.Env...), room.Entorno(o.Room.Path)...)
	// la prueba que listo_cuando nombra y ya estaba cuando arrancó la
	// tarea es el oráculo que alguien más escribió (el esqueleto, el
	// humano): se protege como ruta de prueba. Solo anula al examinador si
	// no falta ninguna otra prueba nombrada en listo_cuando.
	sinVedaInicial := o.PatronesPrueba != nil && len(o.PatronesPrueba) == 0
	obsoletas := pruebasObsoletas(o.Room, o.Base, o.Task)
	fijas := slices.DeleteFunc(pruebasFijas(o.Room, o.Base, o.Task), func(f string) bool { return slices.Contains(obsoletas, f) })
	if len(fijas) > 0 {
		if len(task.PruebasSinEscribir(o.Room.Path, o.Task.ListoCuando)) == 0 {
			o.Examinador = nil
		}
		o.PatronesPrueba = append(append([]string{}, o.PatronesPrueba...), fijas...)
	}
	if sinVedaInicial {
		o.Task.TocarSolo = conPruebasPropias(o.Task)
	}
	if o.PatronesPrueba == nil {
		o.PatronesPrueba = config.DefaultTestPatterns()
	}
	limite := o.Task.LimiteIntentos
	if limite < 1 {
		limite = task.DefaultLimiteIntentos
	}

	base := o.Base
	if base == "" {
		base = "HEAD"
	}
	if hash, err := resolveCommit(o.Room.Path, base); err == nil {
		base = hash
	}

	s, err := openStore(o.Root, o.Task.ID)
	if err != nil {
		return Outcome{}, err
	}
	// escalar de modelo o retomar vuelve a llamar a Run: el límite es por
	// llamada, pero el número que se registra sigue la cuenta de la tarea
	// para que un intento nuevo no pise el intento-N.log de otro
	previos, _ := ReadAttempts(o.Root, o.Task.ID)
	anclaPrevia := ""  // archivo:línea del último rechazo del revisor
	huellaPrevia := "" // salida del rojo anterior de esta corrida, sin tiempos

	// tope por tarea, no por llamada: escalar, retomar y --reintentar
	// vuelven a llamar a Run, y un límite de 3 terminó en 15 intentos.
	// Editar el contrato lo reinicia: cuenta desde la última edición.
	// Tampoco cuentan los intentos contra otra base: cuando lo roto
	// estaba ahí, arreglarla y reintentar es lo que se le pidió al humano.
	partida := o.Room.Commit
	if partida == "" {
		partida = base
	}
	arbolBase, _ := gitRun(o.Room.Path, "rev-parse", "--verify", "--quiet", partida+"^{tree}")
	arbolBase = strings.TrimSpace(arbolBase)
	tope := TopeIntentos * limite
	// editar el contrato reinicia el tope: sin un techo total, un
	// conductor podía editar y reintentar sin fin. Al doble, decide el humano
	if total := intentosPagados(previos, time.Time{}, ""); total >= 2*tope {
		motivo := fmt.Sprintf(idioma.T("%d intentos pagados sin verde, contando ediciones del contrato · la tarea necesita una decisión del humano: dividirla, cambiar el spec o quitarla"), total)
		return Outcome{Intentos: 0, UltimoError: motivo, Pregunta: motivo, NoEscalar: true}, nil
	}
	// una respuesta del humano cambia lo que el agente sabe, como editar el
	// contrato: el tope por edición y el "sin progreso" cuentan desde ahí
	respuestas, contestado := respuestasPara(o.Root, o.Task.ID)
	desde := contratoEditado(o.Root, o.Task.ID)
	if contestado.After(desde) {
		desde = contestado
	}
	porLeer := respuestas != "" && intentosPagados(previos, contestado, "") == 0
	if usados := intentosPagados(previos, desde, arbolBase); usados >= tope {
		motivo := fmt.Sprintf(idioma.T("tope de %d intentos agotado · edita %s (listo_cuando, tocar_solo o notas) y reintenta"), tope, o.Task.ID)
		return Outcome{Intentos: 0, UltimoError: motivo, Pregunta: motivo, NoEscalar: true}, nil
	} else if tope-usados < limite {
		limite = tope - usados
	}

	falloPrevio := falloAnterior(previos, desde, arbolBase, o.Model)

	// el latido es el único estado en vivo: attempts.jsonl no se escribe
	// hasta que el intento termina, y un intento puede durar veinte
	// minutos. Se borra al salir, pase lo que pase.
	var acumulado Tokens
	var latMu sync.Mutex
	var latActual Latido
	avisar := func(intento int, fase string) {
		l := Latido{
			ID: o.Task.ID, Intento: intento, Limite: limite, Fase: fase,
			Modelo: o.Model, DesdeFase: time.Now().UTC(), Tokens: acumulado,
		}
		latMu.Lock()
		latActual = l
		latMu.Unlock()
		EscribirLatido(o.Root, l)
		if o.OnIntento != nil {
			o.OnIntento(intento, fase)
		}
	}
	// anotar guarda lo que el agente va haciendo dentro de la fase. No
	// escribe a disco por cada línea (serían miles): el latidor lo
	// persiste en cada LatidoIntervalo. En modo plano OnAvance lo imprime
	// al instante. La cola es corta a propósito: es para mirar, no un log.
	anotar := func(msg string) {
		if msg == "" {
			return
		}
		latMu.Lock()
		latActual.Actividad = msg
		latActual.Senal = time.Now().UTC()
		latActual.Actividades = append(latActual.Actividades, msg)
		if len(latActual.Actividades) > avanceCola {
			latActual.Actividades = latActual.Actividades[len(latActual.Actividades)-avanceCola:]
		}
		latMu.Unlock()
		if o.OnAvance != nil {
			o.OnAvance(msg)
		}
	}
	defer BorrarLatido(o.Root, o.Task.ID)

	// Latir dentro de la fase, no solo al cambiarla. Una fase `agente`
	// dura lo que dure la invocación; sin refresco el latido se vuelve
	// rancio solo y la tarea viva se vería como interrumpida. El defer va
	// DESPUÉS del de BorrarLatido para correr antes que él (LIFO): si se
	// borrara primero, el latidor podría recrear el archivo de una tarea
	// que ya terminó y dejarla en curso para siempre.
	pararLatido := make(chan struct{})
	var latiendo sync.WaitGroup
	latiendo.Add(1)
	go func() {
		defer latiendo.Done()
		t := time.NewTicker(LatidoIntervalo)
		defer t.Stop()
		for {
			select {
			case <-pararLatido:
				return
			case <-t.C:
				latMu.Lock()
				l := latActual
				latMu.Unlock()
				if l.ID != "" {
					EscribirLatido(o.Root, l)
				}
			}
		}
	}()
	defer func() {
		close(pararLatido)
		latiendo.Wait() // que no quede una escritura en vuelo tras el borrado
	}()

	// una suite sellada a mano (loom task seal) manda sobre el
	// examinador automático: el usuario ya pagó esas pruebas y volver a
	// generarlas las pisaría.
	var fallaExamen string
	var liberada, sinExamen, examinada bool
	if sealed.Exists(o.Root, o.Task.ID) {
		examinada = true
		suiteManualEnCuarto(o.Root, o.Task.ID, o.Room.Path)
	} else if o.Examinador != nil {
		avisar(1, FaseExamen)
		// degrada en abierto: un examinador que falla no frena al
		// implementador. Pero deja de degradar en SILENCIO: el motivo va
		// a examinador.log y al diagnóstico de la tarea sin suite, que
		// era imposible de depurar sin volver a correrla.
		// hayExamen: la prueba visible es del examinador. Puede venir
		// con error (la oculta no se pudo sellar) y sigue valiendo.
		inicioExamen := time.Now()
		hayExamen, err := o.Examinador.Run(ctx, o.Room.Path)
		state.Etapa(o.Root, o.Task.ID, "examen", inicioExamen)
		examinada = hayExamen
		if err != nil {
			fallaExamen = err.Error()
			guardarExamen(o.Root, o.Task.ID, err)
		} else {
			// un motivo viejo haría que ship diga "omitida" de una suite sellada y ya consumida
			_ = os.Remove(filepath.Join(RunsDir(o.Root), o.Task.ID, "examinador.log"))
		}
		if !hayExamen {
			// Una suite que no se pudo generar no debe dejar a la tarea
			// imposible, en ningún lenguaje: el implementador recupera
			// sus pruebas (salvo las fijas que ya traía la base).
			sinExamen = len(o.PatronesPrueba) > len(fijas)
			o.PatronesPrueba = append([]string{}, fijas...)
			o.Task.TocarSolo = conPruebasPropias(o.Task)
			if o.Task.ExamenVisible != "" {
				o.Task.TocarSolo = append(o.Task.TocarSolo, o.Task.ExamenVisible)
			}
		}
		// Si el examinador publicó una suite parcial y dejó otra prueba de
		// listo_cuando sin escribir y vedada, no sirve correr el pre-flight
		// ni gastar intentos del constructor contra una pared estructural.
		if hayExamen {
			if inalcanzables := pruebasInalcanzables(o.Room.Path, o.Task.ListoCuando, o.Task.TocarSolo, o.PatronesPrueba); len(inalcanzables) > 0 {
				motivo := fmt.Sprintf(
					idioma.T("faltan pruebas de listo_cuando que el implementador tiene vedadas (%s) · relanza con loom run --retry %s o séllalas a mano con loom task seal %s"),
					strings.Join(inalcanzables, ", "), o.Task.ID, o.Task.ID,
				)
				if fallaExamen != "" {
					motivo += " · " + fallaExamen
				}
				return Outcome{Intentos: 0, UltimoError: motivo, Pregunta: motivo, NoEscalar: true}, nil
			}
		}
		// Una suite que el implementador no puede tocar y que no llega al
		// código no pasa nunca, sea cual sea el lenguaje o el motivo
		// (runner equivocado, paquete ausente, import roto). Se mide
		// corriendo listo_cuando una vez, no adivinando por lenguaje.
		if hayExamen && o.Task.ListoCuando != "" {
			if suite := suiteDelExamen(o.Room.Path); juzgaSuite(o.Task, suite) {
				salida, code := runPrueba(ctx, o.Room.Path, o.Task.ListoCuando, o.PruebaTimeout, o.Env, o.Task.Red)
				if motivo := suiteSinAlcance(o.Task, salida, code); motivo != "" {
					liberada = true
					examinada = false
					o.PatronesPrueba = append([]string{}, fijas...)
					o.Task.TocarSolo = append(conPruebasPropias(o.Task), suite...)
					_ = sealed.Burn(o.Root, o.Task.ID)
					fallaExamen = "the examiner's suite (" + strings.Join(suite, ", ") + ") " + motivo + ". It is yours now: fix or rewrite it from the contract and make it pass.\n" + ultimasLineas(salida, 40, 1500)
					guardarExamen(o.Root, o.Task.ID, errors.New(fallaExamen))
				}
			}
		}
	}

	if inalcanzables := pruebasInalcanzables(o.Room.Path, o.Task.ListoCuando, o.Task.TocarSolo, o.PatronesPrueba); len(inalcanzables) > 0 {
		var motivo string
		if examinada {
			motivo = fmt.Sprintf(
				idioma.T("faltan pruebas de listo_cuando que el implementador tiene vedadas (%s) · relanza con loom run --retry %s o séllalas a mano con loom task seal %s"),
				strings.Join(inalcanzables, ", "), o.Task.ID, o.Task.ID,
			)
			if fallaExamen != "" {
				motivo += " · " + fallaExamen
			}
		} else {
			motivo = fmt.Sprintf(
				idioma.T("faltan pruebas de listo_cuando fuera del alcance del implementador (%s) · agrégalas a tocar_solo en %s, relanza el examen con loom run --retry %s o séllalas con loom task seal %s"),
				strings.Join(inalcanzables, ", "), o.Task.ID, o.Task.ID, o.Task.ID,
			)
		}
		return Outcome{Intentos: 0, UltimoError: motivo, Pregunta: motivo, NoEscalar: true}, nil
	}

	var prevErr string
	if liberada {
		prevErr = fallaExamen
	} else if o.Task.ExamenEsqueleto && len(o.PatronesPrueba) == len(fijas) {
		prevErr = "The blind exam could not be prepared. Write the test in " + o.Task.ExamenVisible + " from Cases: and make it pass. " + fallaExamen
	} else if sinExamen {
		prevErr = "The blind exam could not be prepared. Write the tests yourself from the contract and make done_when pass. " + fallaExamen
	}
	var noCorrio bool
	var fronteras []string
	reintentoFronteras := false
	// retomar la conversación de una corrida anterior: el agente ya leyó el
	// repo y tiene el contrato. Solo se retoma si el CLI la continúa y la
	// sesión no está por encima del umbral de contexto.
	// Con el contrato editado desde que esa sesión lo leyó va el prompt
	// entero: el corto no lo trae y el agente seguía con el alcance viejo.
	if !contratoEditado(o.Root, o.Task.ID).After(inicioDeSesion(previos)) {
		sesion, ultimoTurno = o.SesionInicial, o.UltimoTurnoInicial
	}
	infra := 0 // repeticiones por fallo del proveedor, que no gastan intento
	for intento := 1; intento <= limite; intento++ {
		inicio := time.Now().UTC()
		avisar(intento, FaseAgente)

		// el punto contra el que se mide ESTE intento. No sirve HEAD al
		// final: si el agente commitea por su cuenta dentro del cuarto,
		// HEAD ya se movió y el intento mediría cero. Si no se puede
		// resolver, "HEAD" al menos compara contra el árbol de trabajo.
		antes := "HEAD"
		if h, err := resolveCommit(o.Room.Path, "HEAD"); err == nil {
			antes = h
		}

		completo := promptPara(o.Task, o.Interfaces, o.Constitucion, o.Skills, o.SkillsContenido, prevErr, len(o.PatronesPrueba) == len(fijas)) + respuestas + alcancePara(o.Room.Path)
		req := Request{
			RoomPath:     o.Room.Path,
			Prompt:       completo,
			AllowedGlobs: o.Task.TocarSolo,
			Model:        o.Model,
			Effort:       o.Effort,
			Timeout:      o.AgentTimeout,
			Env:          o.Env,
			Avance:       anotar,
		}
		reanudado := puedeReanudar(o, sesion, ultimoTurno)
		if reanudado {
			req.Sesion, req.Prompt = sesion, promptContinuar(prevErr)
			if intento == 1 && porLeer {
				req.Prompt += "\n" + respuestas
			}
		}
		inicioAgente := time.Now()
		res, agentErr := o.Agent.Run(ctx, req)
		if reanudado && res.Tokens.Turnos == 0 {
			// sesión muerta: sin turnos no hubo modelo, se repite entero
			reanudado, req.Sesion, req.Prompt = false, "", completo
			res, agentErr = o.Agent.Run(ctx, req)
		}
		state.Etapa(o.Root, o.Task.ID, "agente", inicioAgente)
		if res.Sesion != "" {
			sesion = res.Sesion
		}
		ultimoTurno = res.Tokens.UltimoTurno
		numero := len(previos) + intento + infra
		logRel := guardarLog(o.Root, o.Task.ID, numero, req.Prompt, res, agentErr)

		// la recursión agotó sus caminos: no hay que correr listo_cuando
		// ni gastar los intentos restantes, se detiene con su motivo
		var detener *ErrDetener
		errors.As(agentErr, &detener)

		revertidos, parche, err := revertirConParche(o.Room.Path, antes, o.Task.TocarSolo, o.PatronesPrueba, obsoletas...)
		if err != nil {
			return Outcome{}, err
		}
		desde := o.Room.Commit
		if desde == "" {
			desde = o.Base
		}
		revertidos = unir(revertidos, restaurarPruebasBorradas(o.Room.Path, antes, desde, o.Task))
		parcheRel := ""
		if parche != "" {
			parcheRel = filepath.Join(".loom", "runs", o.Task.ID, "fuera-de-alcance.patch")
			if os.WriteFile(filepath.Join(o.Root, parcheRel), []byte(parche), 0o644) != nil {
				parcheRel = ""
			}
		}
		// indexar lo que queda (todo dentro de alcance) para que los
		// archivos nuevos del intento cuenten en el diff
		if _, err := gitRun(o.Room.Path, "add", "-A"); err != nil {
			return Outcome{}, err
		}
		archivos, err := filesSince(o.Room.Path, antes)
		if err != nil {
			return Outcome{}, err
		}
		mas, menos, err := numstatSince(o.Room.Path, antes)
		if err != nil {
			return Outcome{}, err
		}
		simbolos, err := simbolosExportados(o.Room.Path, base)
		if err != nil {
			return Outcome{}, err
		}

		// el punto de restauración se guarda antes de verificar, para
		// que el trabajo verde quede commiteado y ship pueda aplanarlo
		if err := commitWip(o.Room.Path, o.Task.ID, numero); err != nil {
			return Outcome{}, err
		}

		avisar(intento, FaseVerificando)
		var salida string
		var code *int
		rojoFronteras := false
		repite := false
		huella := "" // solo lo que dijo el comando: los rojos que pone loom no se comparan
		if detener == nil {
			inicioPrueba := time.Now()
			salida, code = runPrueba(ctx, o.Room.Path, o.Task.ListoCuando, o.PruebaTimeout, o.Env, o.Task.Red)
			if code != nil && *code != 0 && agentErr == nil {
				huella = sinTiempos(ultimasLineas(sinMarcos(salida), 8, 800))
			}
			repite = huella != "" && huella == huellaPrevia
			huellaPrevia = huella
			// verde sin la prueba de la tarea: el runner ignoró el archivo
			// que listo_cuando nombra y todavía no existe, y corrió solo las
			// pruebas viejas. El comportamiento nuevo no lo juzgó nadie.
			if code != nil && *code == 0 {
				if f := task.PruebaSinEscribir(o.Room.Path, o.Task.ListoCuando); f != "" {
					uno := 1
					code = &uno
					salida = mensajePruebaSinEscribir(f, examinada || len(o.PatronesPrueba) > len(fijas))
				} else if s := stubsPendientes(o.Room.Path, o.Task.TocarSolo); len(s) > 0 {
					uno := 1
					code = &uno
					salida = "done_when passed, but these files in your scope still throw \"" + esqueleto.Marca + "\": " + strings.Join(s, ", ") + ". Implement every stub; the app crashes on them once integrated."
				} else if h := estrictoDe(o, base); h != "" {
					uno := 1
					code = &uno
					salida = "done_when passed, but loom's delivery gate rejects this code. Fix every item and keep done_when green:\n" + h
				} else if len(o.PatronesPrueba) == 0 && pruebaComplaciente(ctx, o, base) {
					uno := 1
					code = &uno
					salida = "The test you wrote passes WITHOUT your implementation: the code was restored to how it was before the task, your test was kept and done_when stayed green. That proves nothing the contract asks for. Rewrite it so it exercises the new code and fails without it (call what you implemented and compare with the contract's Cases:)."
				}
			}
			if code != nil && *code == 0 && o.Fronteras != nil {
				v := o.Fronteras(o.Room.Path, base)
				if len(v) > 0 && !reintentoFronteras {
					reintentoFronteras = true
					rojoFronteras = true
					uno := 1
					code = &uno
					var b strings.Builder
					b.WriteString("Module boundaries broken; import only the public gate of other modules:")
					for _, x := range v {
						b.WriteString("\n- " + x)
					}
					salida = b.String()
				} else if reintentoFronteras {
					fronteras = v
				}
			}
			state.Etapa(o.Root, o.Task.ID, "listo_cuando", inicioPrueba)
		}
		pasaron, fallaron := ParseTestCounts(salida)
		fin := time.Now().UTC()

		// los campos de lista son arrays en el contrato, no null: un
		// intento sin cambios ni reversiones es [], no nada
		if archivos == nil {
			archivos = []string{}
		}
		if revertidos == nil {
			revertidos = []string{}
		}

		acumulado.Entrada += res.Tokens.Entrada
		acumulado.Salida += res.Tokens.Salida
		acumulado.CacheLeida += res.Tokens.CacheLeida
		acumulado.CacheEscrita += res.Tokens.CacheEscrita
		acumulado.Turnos += res.Tokens.Turnos
		acumulado.CostoUSD += res.Tokens.CostoUSD
		if acumulado.PrimerTurno == 0 {
			acumulado.PrimerTurno, acumulado.PrimerTurnoEscrita = res.Tokens.PrimerTurno, res.Tokens.PrimerTurnoEscrita
		}

		codigoAgente := res.ExitCode
		a := Attempt{
			Intento:                  numero,
			Base:                     arbolBase,
			Inicio:                   inicio,
			Fin:                      fin,
			SalidaCodigo:             code,
			TestsPasaron:             pasaron,
			TestsFallaron:            fallaron,
			ArchivosTocados:          archivos,
			SimbolosExportados:       simbolos,
			LineasMas:                mas,
			LineasMenos:              menos,
			RevertidosFueraDeAlcance: revertidos,
			Tokens:                   res.Tokens,
			Reanudado:                reanudado,
			Modelo:                   o.Model,
			AgenteSalidaCodigo:       &codigoAgente,
			Log:                      logRel,
		}
		if agentErr != nil {
			a.ErrorAgente = diagnostico(res, agentErr)
		}
		if code == nil || *code != 0 {
			a.Fallo = causa(resumenFallo(o.Task.ListoCuando, code, salida))
		}

		// el gasto de este intento ya ocurrió: se registra (verde o rojo)
		// y, si deja un tope al límite o lo pasa, el intento siguiente no
		// se gasta. Un intento verde siempre gana sobre el corte: el
		// trabajo está hecho, no se descarta por haber pasado el tope.
		n := res.Tokens.Gasto()
		if o.Ventanas != nil && o.Proveedor != "" {
			if !o.Ventanas.Registrar(o.Proveedor, n) {
				_ = s.Append(a)
				if code != nil && *code == 0 {
					return Outcome{Verde: true, Intentos: intento, Fronteras: fronteras}, nil
				}
				return Outcome{Verde: false, Intentos: intento, UltimoError: MotivoVentanas, Pregunta: MotivoVentanas}, nil
			}
		}
		if o.Presupuesto != nil && !o.Presupuesto.Gastar(n) {
			_ = s.Append(a)
			if code != nil && *code == 0 {
				return Outcome{Verde: true, Intentos: intento, Fronteras: fronteras}, nil
			}
			motivo := MotivoPresupuesto
			if m, ok := o.Presupuesto.(interface{ Motivo() string }); ok && m.Motivo() != "" {
				motivo = m.Motivo()
			}
			return Outcome{Verde: false, Intentos: intento, UltimoError: motivo, Pregunta: motivo}, nil
		}

		// la cuenta se quedó sin fondos a media tarea: el trabajo parcial
		// ya está commiteado y otro intento choca con lo mismo
		if agentErr != nil && o.SinSaldo != nil && o.SinSaldo(a.ErrorAgente) && (code == nil || *code != 0) {
			_ = s.Append(a)
			return Outcome{Intentos: intento, UltimoError: a.ErrorAgente, Pregunta: a.ErrorAgente, Sesion: sesion, UltimoTurno: ultimoTurno}, nil
		}

		// la recursión dijo "no hay más camino": detenerse es el
		// resultado, no un fallo del mecanismo (mismo criterio que
		// agotar intentos), pero con el motivo exacto de la hoja roja
		if detener != nil {
			_ = s.Append(a)
			return Outcome{Verde: false, Intentos: intento, UltimoError: detener.Motivo, Pregunta: detener.Motivo}, nil
		}

		// salir con 0 sin haber ejecutado una sola prueba no es verde:
		// no hay oráculo que juzgue la tarea. Pasa cuando el
		// implementador escribió su propia suite y la reversión de
		// alcance la quitó, o cuando el examinador ciego degradó
		// y nunca hubo suite. Reintentar no lo arregla —el agente no
		// puede tocar las pruebas—, así que se detiene con el motivo.
		if code != nil && *code == 0 && SinPruebas(salida) {
			motivo := fmt.Sprintf(idioma.T("listo_cuando pasó sin ejecutar ninguna prueba · %s no tiene suite que lo juzgue · sella una con loom task seal %s o apunta listo_cuando a pruebas que existan"), o.Task.ID, o.Task.ID)
			if fallaExamen != "" {
				motivo += " · " + fallaExamen
			}
			if err := s.Append(a); err != nil {
				return Outcome{}, err
			}
			return Outcome{Verde: false, Intentos: intento, UltimoError: motivo, Pregunta: motivo}, nil
		}

		// listo_cuando mal escrito (grep con patrón que empieza con "-"):
		// el agente no puede tocar el contrato, reintentar solo gasta
		if code != nil && *code != 0 {
			if l := task.ComandoRoto(salida); l != "" {
				if err := s.Append(a); err != nil {
					return Outcome{}, err
				}
				motivo := fmt.Sprintf(idioma.T("listo_cuando mal escrito · %s · corrige el comando en %s y reintenta"), l, o.Task.ID)
				return Outcome{Intentos: intento, UltimoError: l, Pregunta: motivo, NoEscalar: true}, nil
			}
		}

		// tests verdes no implican contrato cumplido: el revisor juzga
		// el diff contra la tarea y puede vetar. Si pide cambios, el
		// intento queda rojo y su veredicto va al prompt siguiente.
		// Degrada en abierto: un revisor que no responde no frena
		// trabajo que ya está verde.
		if code != nil && *code == 0 && o.Revisor != nil {
			avisar(intento, FaseRevision)
			inicioRev := time.Now()
			var rev Tokens
			// cerrar deja en el intento lo que costó juzgarlo, antes de guardarlo
			cerrar := func() {
				a.Revision.Tokens, a.Revision.Segundos = &rev, int(time.Since(inicioRev).Seconds())
				state.Etapa(o.Root, o.Task.ID, "revisor", inicioRev)
			}
			gastar := func(tk Tokens) {
				rev.Entrada += tk.Entrada
				rev.Salida += tk.Salida
				rev.CacheLeida += tk.CacheLeida
				rev.CacheEscrita += tk.CacheEscrita
				rev.Turnos += tk.Turnos
				rev.CostoUSD += tk.CostoUSD
				acumulado.Entrada += tk.Entrada
				acumulado.Salida += tk.Salida
				acumulado.CacheLeida += tk.CacheLeida
				acumulado.CacheEscrita += tk.CacheEscrita
				m := tk.Gasto()
				if o.Ventanas != nil && o.Proveedor != "" {
					_ = o.Ventanas.Registrar(o.Proveedor, m)
				}
				if o.Presupuesto != nil {
					_ = o.Presupuesto.Gastar(m)
				}
			}
			aprobada, motivo := true, ""
			a.Revision = &Revision{Aprobada: true}
			if o.Revisor != nil {
				var diffClaro string
				if d, err := gitRun(o.Room.Path, "diff", base+"...HEAD"); err == nil {
					diffClaro = d
				}
				var cambios string
				var tk Tokens
				aprobada, cambios, tk = o.Revisor.Revisar(ctx, o.Room.Path, o.Task, diffClaro, intento)
				a.Revision = &Revision{Aprobada: aprobada, Cambios: cambios}
				gastar(tk)
				motivo = "the reviewer asks for changes on green tests:\n" + cambios
				// el mismo rechazo dos veces seguidas es un choque entre el
				// agente y el contrato, no falta de intentos ni de modelo:
				// repetir solo paga otra vuelta para el mismo veredicto
				if ancla := anclaRevision(cambios); !aprobada && ancla != "" && ancla == anclaPrevia {
					cerrar()
					if err := s.Append(a); err != nil {
						return Outcome{}, err
					}
					pregunta := fmt.Sprintf(idioma.T("el revisor rechazó dos veces seguidas lo mismo (%s) · el agente no lo resuelve solo · si ese caso dejó de valer, ponlo en Obsoleto: del contrato; si sigue valiendo, dile en el contrato que no lo cambie"), ancla)
					return Outcome{Verde: false, Intentos: intento, UltimoError: motivo, Pregunta: pregunta, NoEscalar: true}, nil
				} else if !aprobada {
					anclaPrevia = ancla
				}
			}
			cerrar()
			if err := s.Append(a); err != nil {
				return Outcome{}, err
			}
			if aprobada {
				return Outcome{Verde: true, Intentos: intento, Fronteras: fronteras}, nil
			}
			prevErr = motivo
			continue
		}

		if err := s.Append(a); err != nil {
			return Outcome{}, err
		}

		if code != nil && *code == 0 {
			return Outcome{Verde: true, Intentos: intento, Fronteras: fronteras}, nil
		}

		// el agente no llegó al modelo. Un 401 o un 429 del proveedor suelen
		// ser de un momento: se espera y se repite sin gastar el intento.
		// Un 429 a media tarea también: el trabajo parcial ya está en el wip:
		// y el siguiente intento lo continúa. Si insiste, reintentar más solo
		// retrasa el diagnóstico.
		if falloDeInfra(res, agentErr, archivos) || (agentErr != nil && infraCuota(a.ErrorAgente)) {
			esperas := esperasInfra
			if infraCuota(a.ErrorAgente) {
				esperas = esperasCuota
			}
			if infra < len(esperas) && !infraPermanente(a.ErrorAgente) && ctx.Err() == nil {
				select {
				case <-time.After(esperas[infra]):
				case <-ctx.Done():
				}
				infra++
				intento--
				continue
			}
			motivo := fmt.Sprintf(idioma.T("el agente no pudo ejecutarse (%s) · revisa el modelo y la key con loom doctor"), a.ErrorAgente)
			if logRel != "" {
				motivo += " · detalle en " + logRel
			}
			return Outcome{Verde: false, Intentos: intento, UltimoError: a.ErrorAgente, Pregunta: motivo, Infra: true}, nil
		}

		// el agente preguntó: repetir sin respuesta paga el mismo bloqueo.
		// Cuarto, wip: y sesión quedan para continuar cuando la tenga.
		if q := consultaDelAgente(res.Text); q != "" {
			motivo := fmt.Sprintf(idioma.T("el agente pregunta: %s · contesta con loom answer %s \"<respuesta>\" y loom run la continúa"), q, o.Task.ID)
			return Outcome{Intentos: intento, UltimoError: resumenFallo(o.Task.ListoCuando, code, salida), Pregunta: motivo, Consulta: q, NoEscalar: true}, nil
		}

		// el agente editó una prueba que ya estaba antes de la tarea y el
		// rojo sale de ella: el cambio la contradice y solo quien planea
		// puede declararla obsoleta. Repetir paga el mismo choque.
		if code != nil && *code != 0 && agentErr == nil {
			if viejas := pruebasViejasRojas(o, desde, revertidos, salida); len(viejas) > 0 {
				motivo := fmt.Sprintf(idioma.T("la prueba que ya existía %s falla y el agente intentó cambiarla fuera de su alcance · si el cambio la deja obsoleta, agrega su ruta exacta a tocar_solo y Obsoleto: en las notas; si no, el código debe respetarla"), strings.Join(viejas, ", "))
				return Outcome{Intentos: intento, UltimoError: resumenFallo(o.Task.ListoCuando, code, salida), Pregunta: motivo + dichoPorElAgente(res.Text), NoEscalar: true}, nil
			}
		}

		// un intento que no dejó nada dentro del alcance deja el código
		// igual que el anterior: repetir da el mismo rojo. No se compara
		// la salida, que cambia por tiempos (vitest) aunque nada cambie.
		// Al relanzar sin editar nada, el primer intento ya cuenta como
		// repetido si vuelve al rojo con que terminó la corrida anterior.
		relanzado := falloPrevio != "" && sinTiempos(a.Fallo) == falloPrevio
		if (intento > 1 || relanzado) && len(archivos) == 0 && !rojoFronteras {
			motivo := idioma.T("sin progreso: el intento no dejó cambios dentro del alcance · revisa el contrato")
			if len(revertidos) > 0 {
				motivo = fmt.Sprintf(idioma.T("sin progreso: el agente solo tocó archivos fuera de tocar_solo (%s) y se revirtieron · agrégalos a tocar_solo si la tarea los necesita"), strings.Join(revertidos, ", "))
				if parcheRel != "" {
					motivo += fmt.Sprintf(idioma.T(" · si arregla algo que ya estaba roto en la base, su cambio quedó en %s: aplícalo en la base con git apply, haz commit y reintenta"), parcheRel)
				}
			}
			motivo += pistaPrueba(o) + dichoPorElAgente(res.Text)
			return Outcome{Intentos: intento, UltimoError: resumenFallo(o.Task.ListoCuando, code, salida), Pregunta: motivo, NoEscalar: len(revertidos) > 0 || PruebaNoCorrio(o.Task.ListoCuando, code, salida)}, nil
		}
		// cambió código y la prueba dijo exactamente lo mismo: otro intento
		// con este modelo repite. Puede subir de escalón: trabajo sí hubo.
		if repite {
			motivo := fmt.Sprintf(idioma.T("dos intentos seguidos con el mismo fallo aunque cambió el código · %s"), a.Fallo)
			motivo += pistaPrueba(o) + dichoPorElAgente(res.Text)
			return Outcome{Intentos: intento, UltimoError: resumenFallo(o.Task.ListoCuando, code, salida), Pregunta: motivo, NoEscalar: PruebaNoCorrio(o.Task.ListoCuando, code, salida)}, nil
		}
		prevErr = resumenFallo(o.Task.ListoCuando, code, salida)
		noCorrio = PruebaNoCorrio(o.Task.ListoCuando, code, salida)
		if agentErr != nil {
			prevErr = strings.TrimSpace(a.ErrorAgente + " · " + prevErr)
		}
	}

	pregunta := fmt.Sprintf(idioma.T("agotó %d intentos · falla: %s"), limite, prevErr)
	return Outcome{
		Verde:       false,
		Intentos:    limite,
		UltimoError: prevErr,
		Pregunta:    pregunta,
		NoEscalar:   noCorrio,
	}, nil
}

// TopeIntentos multiplica limite_intentos para dar el tope total de una
// tarea: su escalón y uno de escalada.
const TopeIntentos = 2

// intentosPagados cuenta los intentos que gastaron tokens desde que se
// editó el contrato y contra la base actual (arbolBase). Los que no
// llegaron al modelo (sin saldo, CLI caído) no cuentan: no costaron nada.
// Un intento sin base anotada es de antes de que se guardara y cuenta.
func intentosPagados(as []Attempt, desde time.Time, arbolBase string) int {
	n := 0
	for _, a := range as {
		if a.Inicio.Before(desde) || a.Tokens.Entrada+a.Tokens.Salida == 0 {
			continue
		}
		if a.Base != "" && arbolBase != "" && a.Base != arbolBase {
			continue
		}
		n++
	}
	return n
}

// tiempoRE es lo que cambia entre dos corridas iguales: duraciones, horas
// y direcciones. Los demás números se quedan: "got 2" donde antes decía
// "got 1" es avance.
var tiempoRE = regexp.MustCompile(`duration_ms:? *[\d.]+|\b\d{1,2}:\d{2}:\d{2}\b|\b\d+(\.\d+)? ?(ms|s|seconds?)\b|0x[0-9a-fA-F]+`)

// sinTiempos deja un fallo comparable con el de otra corrida.
func sinTiempos(s string) string {
	return strings.TrimSpace(tiempoRE.ReplaceAllString(s, "~"))
}

// falloAnterior es el rojo con que terminó la última corrida de la tarea,
// si nada cambió desde entonces: mismo modelo, misma base y el contrato sin
// editar. "" si no hay con qué comparar.
func falloAnterior(previos []Attempt, editado time.Time, arbolBase, modelo string) string {
	if len(previos) == 0 {
		return ""
	}
	u := previos[len(previos)-1]
	if u.Inicio.Before(editado) || u.Modelo != modelo || u.Base == "" || u.Base != arbolBase {
		return ""
	}
	return sinTiempos(u.Fallo)
}

// pistaPrueba nombra la prueba sellada que corre listo_cuando: si
// contradice el contrato, el agente no puede arreglarla y repetir no sirve.
func pistaPrueba(o Options) string {
	for _, f := range task.ArchivosDePrueba(o.Task.ListoCuando) {
		if esPrueba(f, o.PatronesPrueba) {
			return fmt.Sprintf(idioma.T(" · el agente no puede tocar %s: compárala con el contrato antes de reintentar"), f)
		}
	}
	return ""
}

// dichoPorElAgente es el final de su respuesta, en una línea: cuando no
// avanza suele decir por qué, y quedaba solo en el log.
func dichoPorElAgente(texto string) string {
	t := strings.Join(strings.Fields(texto), " ")
	if t == "" {
		return ""
	}
	if r := []rune(t); len(r) > 400 {
		t = "…" + string(r[len(r)-400:])
	}
	return idioma.T(" · el agente dijo: ") + t
}

// contratoEditado es la última modificación del contrato de la tarea;
// cero si no está (las subtareas de la recursión no tienen archivo).
func contratoEditado(root, id string) time.Time {
	info, err := os.Stat(task.Path(config.TasksDir(root), id))
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

// inicioDeSesion es cuándo arrancó la conversación del último intento:
// los reanudados la heredan de uno anterior. Cero si no hay intentos.
func inicioDeSesion(previos []Attempt) time.Time {
	for i := len(previos) - 1; i >= 0; i-- {
		if !previos[i].Reanudado || i == 0 {
			return previos[i].Inicio
		}
	}
	return time.Time{}
}

// suiteManualEnCuarto copia al cuarto la suite visible que el usuario
// selló con `loom task seal`. Aterriza en la misma ruta que usaría el
// examinador automático, así que de acá para abajo nadie distingue el
// origen. Degrada igual que el examinador: si algo falla, el implementador
// corre sin suite visible, pero nunca se lo frena.
func suiteManualEnCuarto(root, id, roomPath string) {
	s, err := sealed.Read(root, id)
	if err != nil {
		return
	}
	visibles := s.Visibles()
	if len(visibles) == 0 {
		return
	}
	var rels []string
	for _, v := range visibles {
		if v.Archivo == "" || v.Content == "" {
			continue
		}
		abs := filepath.Join(roomPath, filepath.FromSlash(v.Archivo))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return
		}
		if err := os.WriteFile(abs, []byte(v.Content), 0o644); err != nil {
			return
		}
		rels = append(rels, v.Archivo)
	}
	if len(rels) == 0 {
		return
	}
	// commitear en un solo commit o revertFueraDeAlcance las borra en el primer
	// intento: git status lista lo que cambió, no lo ya commiteado.
	_, _ = gitRun(roomPath, append([]string{"add", "--"}, rels...)...)
	_, _ = gitRun(roomPath, "-c", "user.name=loom", "-c", "user.email=loom@local",
		"commit", "-m", "exam: suite visible sellada a mano")
}

func mensajePruebaSinEscribir(archivo string, examinada bool) string {
	if examinada {
		return "done_when passed without " + archivo + ": the examiner's suite is incomplete and test paths are forbidden in examined mode, so you cannot write this file."
	}
	return "done_when passed without this task's test: " + archivo + " does not exist. Write it with the contract cases; the command's other tests already passed before your change."
}

// pruebasInalcanzables devuelve los archivos de prueba que listo_cuando nombra,
// no existen en el cuarto y el constructor tampoco puede crear porque caen
// fuera de tocar_solo o en rutas de prueba vedadas.
func pruebasInalcanzables(roomPath, listoCuando string, tocarSolo, patrones []string) []string {
	faltan := task.PruebasSinEscribir(roomPath, listoCuando)
	if len(faltan) == 0 {
		return nil
	}
	cd := ""
	if f := strings.Fields(listoCuando); len(f) > 2 && f[0] == "cd" && f[2] == "&&" {
		cd = f[1]
	}
	var out []string
	for _, f := range faltan {
		if !constructorPuedeCrear(f, cd, tocarSolo, patrones) {
			out = append(out, f)
		}
	}
	return out
}

func constructorPuedeCrear(f, cd string, tocarSolo, patrones []string) bool {
	var cands []string
	for _, lista := range [][]string{tocarSolo, patrones} {
		for _, p := range lista {
			p = filepath.ToSlash(p)
			if strings.ContainsAny(p, "*?[") {
				continue
			}
			if p == f || strings.HasSuffix(p, "/"+f) {
				cands = append(cands, p)
			}
		}
	}
	if cd != "" {
		cands = append(cands, filepath.ToSlash(path.Clean(path.Join(cd, f))))
	}
	if len(cands) == 0 {
		cands = []string{f}
	}
	for _, c := range cands {
		if enAlcance(c, tocarSolo) && !esPrueba(c, patrones) {
			return true
		}
	}
	return false
}

// commitWip guarda el punto de restauración interno: un commit `wip:` en
// la rama del cuarto. Sin cambios que guardar, no hace nada. Los wip son
// basura intencional que ship aplana; nunca llegan al PR.
func commitWip(roomPath, id string, intento int) error {
	if _, err := gitRun(roomPath, "diff", "--cached", "--quiet"); err == nil {
		return nil // nada que guardar
	}
	msg := fmt.Sprintf("wip: %s intento %d", id, intento)
	if _, err := gitRun(roomPath, "-c", "user.name=loom", "-c", "user.email=loom@local", "commit", "-m", msg); err != nil {
		return fmt.Errorf(idioma.T("no se pudo guardar el punto de restauración · %s"), err)
	}
	return nil
}

// runPrueba ejecuta listo_cuando dentro del cuarto y devuelve la salida
// combinada y su código de salida (nil si ni siquiera arrancó).
func runPrueba(ctx context.Context, dir, cmdStr string, timeout time.Duration, env []string, red bool) (string, *int) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := task.Shell(ctx, dir, cmdStr, red)
	cmd.Env = append(os.Environ(), env...)

	out, err := cmd.CombinedOutput()
	code := 0
	if ctx.Err() == context.DeadlineExceeded {
		code = 124
		return string(out), &code
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code = exitErr.ExitCode()
			return string(out), &code
		}
		return string(out) + err.Error(), nil
	}
	return string(out), &code
}

// pruebaComplaciente dice si la prueba que el agente escribió pasa también
// sin su implementación. Es la mutación más barata que hay: se devuelve
// todo el código que no es de prueba a como estaba al empezar la tarea,
// se deja la prueba nueva y se corre listo_cuando. Si sigue verde, la
// prueba no ejercita el cambio. Es el contrapeso sin modelo a que el
// mismo agente escriba código y prueba (37 de 38 tareas verdes
// al primer intento, juzgadas por su propia prueba).
//
// Solo opina cuando listo_cuando nombra un archivo de prueba y la tarea
// cambió código que no es de prueba: un Dockerfile verificado con
// `docker compose config` o una tarea que solo escribe pruebas pasarían
// igual sin el cambio y no son complacientes.
func pruebaComplaciente(ctx context.Context, o Options, inicio string) bool {
	if o.Room.Commit != "" {
		inicio = o.Room.Commit
	}
	if inicio == "" || len(task.ArchivosDePrueba(o.Task.ListoCuando)) == 0 {
		return false
	}
	cambiados, err := filesSince(o.Room.Path, inicio)
	if err != nil {
		return false
	}
	var codigo []string
	for _, f := range cambiados {
		if !task.EsArchivoDePrueba(f) {
			codigo = append(codigo, f)
		}
	}
	if len(codigo) == 0 {
		return false
	}
	// pase lo que pase, el cuarto vuelve al commit del intento
	defer func() {
		_, _ = gitRun(o.Room.Path, "checkout", "HEAD", "--", ".")
	}()
	for _, f := range codigo {
		if _, err := gitRun(o.Room.Path, "cat-file", "-e", inicio+":"+f); err == nil {
			if _, err := gitRun(o.Room.Path, "checkout", inicio, "--", f); err != nil {
				return false
			}
		} else if err := os.Remove(filepath.Join(o.Room.Path, f)); err != nil && !os.IsNotExist(err) {
			return false
		}
	}
	salida, code := runPrueba(ctx, o.Room.Path, o.Task.ListoCuando, o.PruebaTimeout, o.Env, o.Task.Red)
	return code != nil && *code == 0 && !SinPruebas(salida)
}

// conPruebasPropias suma a tocar_solo los archivos de prueba que corre
// listo_cuando. Sin examinador el prompt le pide al agente escribirlos,
// pero si no están en su alcance la reversión los borra: la tarea era
// imposible por diseño. En una corrida real, T-003 (`npm --prefix frontend test --
// src/image/compress.test.ts`) quemó 15 intentos y la escalera a otro
// modelo así. La ruta puede ser relativa a un --prefix o a un `cd`, por
// eso también entra con cualquier prefijo.
// pruebasFijas devuelve los archivos de prueba de listo_cuando que ya
// existían en el commit con que arrancó el cuarto. Se mira ese commit y
// no el árbol: la prueba que el agente escribió en un intento anterior
// sigue siendo suya al escalar o retomar.
//
// Salvo las que el contrato nombra en tocar_solo con su ruta exacta (un
// glob amplio como "src/**" no cuenta: no es una decisión): ahí quien planeó decidió
// que el cambio las deja obsoletas y que la tarea las actualiza. Antes se
// congelaban igual, y una tarea que cambia un comportamiento ya probado
// no podía cerrar: el código nuevo rompe la prueba vieja y la prueba
// vieja no se podía tocar. El contrapeso es el revisor, que ve el diff de
// la prueba contra lo que el contrato declaró obsoleto.
func pruebasFijas(r room.Room, base string, t task.Task) []string {
	nombradas := task.ArchivosDePrueba(t.ListoCuando)
	if len(nombradas) == 0 {
		return nil
	}
	desde := r.Commit
	if desde == "" {
		desde = base
	}
	if desde == "" {
		desde = "HEAD"
	}
	out, err := gitRun(r.Path, "ls-tree", "-r", "--name-only", desde)
	if err != nil {
		return nil
	}
	var fijas []string
	for _, p := range nombradas {
		p = strings.TrimPrefix(p, "./")
		patrones := []string{p, "**/" + p}
		for _, f := range strings.Split(out, "\n") {
			if f != "" && config.MatchesAny(patrones, f) && !slices.Contains(t.TocarSolo, f) {
				fijas = append(fijas, f)
			}
		}
	}
	return fijas
}

// pruebasObsoletas son las pruebas del commit de arranque que las notas
// nombran por ruta junto a "Obsoleto:": el agente puede cambiarlas sin
// que además estén en tocar_solo. Exigir las dos cosas cortaba la tarea
// cuando quien planeó solo escribió la nota. La suite del examen nunca.
func pruebasObsoletas(r room.Room, base string, t task.Task) []string {
	if !idioma.Tiene(t.Notas, idioma.Obsoleto) {
		return nil
	}
	desde := r.Commit
	if desde == "" {
		desde = base
	}
	if desde == "" {
		desde = "HEAD"
	}
	out, err := gitRun(r.Path, "ls-tree", "-r", "--name-only", desde)
	if err != nil {
		return nil
	}
	examen := suiteDelExamen(r.Path)
	var obs []string
	for _, f := range strings.Split(out, "\n") {
		if f != "" && esPrueba(f, pruebasConocidas()) && strings.Contains(t.Notas, f) && !slices.Contains(examen, f) {
			obs = append(obs, f)
		}
	}
	return obs
}

// pruebasViejasRojas son las pruebas revertidas que ya existían en el
// commit de arranque, no son del examinador y el rojo nombra.
func pruebasViejasRojas(o Options, desde string, revertidos []string, salida string) []string {
	if len(revertidos) == 0 {
		return nil
	}
	patrones := append(pruebasConocidas(), o.PatronesPrueba...)
	examen := suiteDelExamen(o.Room.Path)
	var out []string
	for _, f := range revertidos {
		if !esPrueba(f, patrones) || slices.Contains(examen, f) || !strings.Contains(salida, filepath.Base(f)) {
			continue
		}
		if _, err := gitRun(o.Room.Path, "cat-file", "-e", desde+":"+f); err == nil {
			out = append(out, f)
		}
	}
	return out
}

// suiteDelExamen lista los archivos que agregó el commit del examinador.
func suiteDelExamen(roomPath string) []string {
	out, err := gitRun(roomPath, "log", "--diff-filter=A", "--format=", "--name-only", "--fixed-strings", "--grep=exam: suite visible")
	if err != nil {
		return nil
	}
	return strings.Fields(out)
}

// juzgaSuite: solo se juzga una suite que listo_cuando corre. En el
// esqueleto la visible es la prueba de listo_cuando; fuera de él, solo si
// listo_cuando la nombra (si no, su rojo es la prueba que falta escribir).
func juzgaSuite(t task.Task, suite []string) bool {
	if len(suite) == 0 {
		return false
	}
	if t.ExamenEsqueleto {
		return true
	}
	for _, f := range suite {
		if strings.Contains(t.ListoCuando, f) {
			return true
		}
	}
	return false
}

// suiteSinAlcance dice por qué la suite del examinador no puede guiar al
// implementador, o "" si sirve. Sin mirar el lenguaje: un rojo que llega al
// código menciona la marca de los stubs o un símbolo de expone; uno que no
// los menciona se cayó antes (runner, paquete, import).
// ponytail: un listo_cuando que corre más pruebas puede mostrar la marca
// por otra y salvar una suite rota; se ve en el primer intento.
func suiteSinAlcance(t task.Task, salida string, code *int) string {
	if code == nil || *code == 124 {
		return "" // no se puede juzgar: se queda la suite
	}
	if *code == 0 {
		return "passes before anything is implemented"
	}
	low := strings.ToLower(salida)
	if strings.Contains(low, esqueleto.Marca) {
		return ""
	}
	for _, f := range t.Expone {
		n := task.NombreDeFirma(f)
		if i := strings.LastIndexAny(n, "./"); i >= 0 {
			n = n[i+1:]
		}
		if len(n) >= 3 && strings.Contains(low, strings.ToLower(n)) {
			return ""
		}
	}
	return "fails before reaching the code"
}

func conPruebasPropias(t task.Task) []string {
	alcance := append([]string(nil), t.TocarSolo...)
	for _, p := range task.ArchivosDePrueba(t.ListoCuando) {
		p = strings.TrimPrefix(p, "./")
		if config.MatchesAny(alcance, p) {
			continue
		}
		alcance = append(alcance, p)
		if !strings.HasPrefix(p, "/") {
			alcance = append(alcance, "**/"+p)
		}
	}
	return alcance
}

// promptPara arma el prompt de un intento: el contrato y, si lo hay, la
// salida del intento anterior. El agente nunca decide si terminó.
// pruebasPropias marca que el stack no tiene examinador ciego: la suite
// que listo_cuando ejecuta la escribe el propio agente, y decírselo
// evita que la deje sin crear esperando a un examinador que no existe.
//
// Primero va lo común a todas las tareas del plan —la base de loom,
// constitución, reglas y arquitectura—, idéntico byte a byte, y al final
// lo de la tarea (incluidas las skills que declara). Así el
// inicio del prompt se repite entre agentes e intentos y el caché de
// prompts del proveedor lo reutiliza. Nada variable (ids, rutas del
// cuarto, fechas) puede entrar en la parte común.
func promptPara(t task.Task, interfaces []string, constitucion string, etiquetas []string, skillsContenido string, prevErr string, pruebasPropias bool) string {
	notas := plan.SepararNotas(t.Notas)
	arq := plan.RecortarArquitectura(notas.Arquitectura, t)

	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n", skills.Base)
	if constitucion != "" {
		fmt.Fprintf(&b, "Project constitution (conventions every agent must follow):\n%s\n\n", constitucion)
	}
	if notas.Reglas != "" {
		fmt.Fprintf(&b, "%s\n\n", notas.Reglas)
	}
	if arq.Comun != "" {
		fmt.Fprintf(&b, "%s%s\n\n", plan.MarcaArquitectura, arq.Comun)
	}

	if len(etiquetas) > 0 {
		fmt.Fprintf(&b, "Skills of this role: %s\n\n", strings.Join(etiquetas, ", "))
	}
	if skillsContenido != "" {
		fmt.Fprintf(&b, "Skills for this task — follow their instructions:\n%s\n\n", skillsContenido)
	}
	if skills.TocaUI(t.TocarSolo) {
		fmt.Fprintf(&b, "%s\n\n", skills.UI)
	}
	fmt.Fprintf(&b, "Task %s: %s\n", t.ID, t.Titulo)
	if t.Porque != "" {
		fmt.Fprintf(&b, "Why: %s\n", t.Porque)
	}
	fmt.Fprintf(&b, "Done when: %s\n", t.ListoCuando)
	if pruebasPropias {
		fmt.Fprintf(&b, "This project has no blind examiner: YOU write the test suite that verifies your work. If done_when points to a test file (e.g. src/core/types.test.ts), create it besides the code.\n")
	}
	if len(t.TocarSolo) > 0 {
		fmt.Fprintf(&b, "You may only touch: %s\n", strings.Join(t.TocarSolo, ", "))
	}
	// la costura: lo que esta tarea debe exponer y lo que otras ya le
	// garantizan. Son contrato, no sugerencia: la esclusa de salida
	// verifica que `expone` aparezca en el diff.
	if len(t.Expone) > 0 {
		fmt.Fprintf(&b, "You must expose these exact signatures (other tasks already consume them): %s\n", strings.Join(t.Expone, "; "))
	}
	if len(interfaces) > 0 {
		fmt.Fprintf(&b, "Other tasks expose this; use it as is, do not redefine it: %s\n", strings.Join(interfaces, "; "))
	}
	// El presupuesto se verifica al entregar, pero el agente nunca se
	// enteraba de que existía: lo estima el planificador antes de que
	// haya código y se hace cumplir cuando el trabajo ya está verde.
	// Decirlo aquí es lo único que le da la chance de cumplirlo.
	if t.LimiteLineas > 0 {
		fmt.Fprintf(&b, "Budget: about %d added lines. Be direct and do not inflate the change. If the task truly does not fit, say so at the end instead of cutting the solution.\n", t.LimiteLineas)
	}
	if t.Riesgos != "" {
		fmt.Fprintf(&b, "Risks: %s\n", t.Riesgos)
	}
	// árbol y firmas recortados a lo que la tarea toca, usa o expone
	if arq.Arbol != "" {
		fmt.Fprintf(&b, "\n%s\n", arq.Arbol)
	}
	if arq.Firmas != "" {
		fmt.Fprintf(&b, "\n%s\n", arq.Firmas)
	}
	if notas.Tarea != "" {
		etiqueta := "Notes:"
		if notas.Arquitectura != "" {
			etiqueta = strings.TrimSuffix(plan.MarcaImplementacion, "\n")
		}
		fmt.Fprintf(&b, "\n%s\n%s\n", etiqueta, notas.Tarea)
	}
	if prevErr != "" {
		fmt.Fprintf(&b, "\nThe previous attempt failed:\n%s\n", prevErr)
	}
	return b.String()
}

// resumenFallo describe por qué falló listo_cuando, para el agente y para
// el usuario.
//
// Un comando que no imprime nada es normal y frecuente: el planificador
// escribe cosas como `go run . --help | grep -q -- --mac`, y `grep -q`
// calla por diseño. Antes eso producía literalmente "sin salida", que no
// le dice nada a nadie: el agente recibía ese texto como único dato del
// intento anterior y se quedaba sin saber qué arreglar. Diciendo el
// comando y su código de salida, al menos hay de dónde agarrarse.
func resumenFallo(listoCuando string, code *int, salida string) string {
	if cuerpo := ultimasLineas(sinMarcos(salida), 8, 800); cuerpo != "" {
		return cuerpo
	}
	estado := "failed"
	if code != nil {
		estado = fmt.Sprintf("exited with code %d", *code)
	}
	msg := fmt.Sprintf(idioma.T("done_when %s printing nothing · command: %s"), estado, strings.TrimSpace(listoCuando))
	if silencioso(listoCuando) {
		msg += " · the command silences its output, so there is no hint of the failure: run it by hand without -q to see what is missing"
	}
	return msg
}

// causaRE reconoce la línea que dice qué falló; la última suele ser el
// resumen del runner ("FAIL pkg 0.01s"), que no dice nada.
var causaRE = regexp.MustCompile(`(?i)(error|panic|assert|expected|traceback|_test\.go:\d+|\.(py|ts|js|rs):\d+|not found|no such)`)

// causa resume en una línea por qué quedó rojo un intento.
func causa(s string) string {
	ls := strings.Split(strings.TrimSpace(s), "\n")
	l := ls[len(ls)-1]
	for _, x := range ls {
		if causaRE.MatchString(x) {
			l = x
			break
		}
	}
	l = strings.TrimSpace(l)
	if r := []rune(l); len(r) > 160 {
		l = string(r[:160]) + "…"
	}
	return l
}

// silencioso reporta si el comando esconde su propia salida.
func silencioso(cmd string) bool {
	for _, patron := range []string{"grep -q", "-q --", "--quiet", "> /dev/null", ">/dev/null", "&>/dev/null"} {
		if strings.Contains(cmd, patron) {
			return true
		}
	}
	return false
}

// marcoRE reconoce los marcos de un stack trace: en jest o Java llenan la
// cola de la salida y empujan fuera el "Expected/Received" que el agente
// necesita para arreglar algo.
var marcoRE = regexp.MustCompile(`^\s*(at |File "|goroutine \d|\S+\.go:\d+ \+0x|\.\.\. \d+ more)`)

// sinMarcos quita de s las líneas de stack trace.
func sinMarcos(s string) string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if !marcoRE.MatchString(l) {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// ultimasLineas devuelve las últimas n líneas no vacías de s, acotadas a
// max caracteres. Cadena vacía si no hay nada que mostrar.
func ultimasLineas(s string, n, max int) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	var utiles []string
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) != "" {
			utiles = append(utiles, strings.TrimRight(l, " \t"))
		}
	}
	if len(utiles) == 0 {
		return ""
	}
	if len(utiles) > n {
		utiles = utiles[len(utiles)-n:]
	}
	out := strings.Join(utiles, "\n")
	if len(out) > max {
		out = "…" + out[len(out)-max:]
	}
	return out
}

// valorSalida distingue un proceso sin código de cualquier salida numérica.
func valorSalida(code *int) string {
	if code == nil {
		return "sin código"
	}
	return fmt.Sprint(*code)
}

// estrictoDe corre el chequeo estricto sobre el diff de la tarea.
func estrictoDe(o Options, base string) string {
	if o.Estricto == nil {
		return ""
	}
	d, err := gitRun(o.Room.Path, "diff", base+"...HEAD")
	if err != nil {
		return ""
	}
	return o.Estricto(d, o.Task)
}

// puedeReanudar decide si el intento continúa la sesión previa: el CLI
// la devolvió (claude y opencode; codex no da ninguna), sigue viva y contexto por debajo del umbral. Por encima, la
// sesión ya está llena y un intento nuevo con el prompt entero sale más sano.
func puedeReanudar(o Options, sesion string, ultimoTurno int) bool {
	return sesion != "" && o.ResumeBelowPct > 0 && o.Ventana > 0 &&
		ultimoTurno*100 < o.ResumeBelowPct*o.Ventana
}

// promptContinuar es el mensaje corto con que se continúa una sesión: el
// agente ya tiene el contrato, el alcance y su propio trabajo.
func promptContinuar(prevErr string) string {
	var b strings.Builder
	b.WriteString("Continue the task: the last attempt did not pass.\n")
	if prevErr != "" {
		b.WriteString("\n" + prevErr + "\n")
	}
	b.WriteString("\nAnything you changed outside your scope was reverted: re-read a file before editing it. Fix it and commit.")
	return b.String()
}

var reAncla = regexp.MustCompile(`(?m)^\s*([\w./-]+\.\w+:\d+)`)

// anclaRevision es el primer "archivo:línea" con que el revisor señala lo
// que rechaza; vacío si no señala ninguno.
func anclaRevision(cambios string) string {
	if m := reAncla.FindStringSubmatch(cambios); m != nil {
		return m[1]
	}
	return ""
}
