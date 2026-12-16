package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Pastranauwu/loom/internal/idioma"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Pastranauwu/loom/internal/capturas"
	"github.com/Pastranauwu/loom/internal/config"
	dnaarq "github.com/Pastranauwu/loom/internal/dna"
	"github.com/Pastranauwu/loom/internal/esqueleto"
	"github.com/Pastranauwu/loom/internal/examiner"
	"github.com/Pastranauwu/loom/internal/executor"
	"github.com/Pastranauwu/loom/internal/loop"
	"github.com/Pastranauwu/loom/internal/plan"
	"github.com/Pastranauwu/loom/internal/room"
	"github.com/Pastranauwu/loom/internal/ship"
	"github.com/Pastranauwu/loom/internal/skills"
	"github.com/Pastranauwu/loom/internal/spec"
	"github.com/Pastranauwu/loom/internal/state"
	"github.com/Pastranauwu/loom/internal/task"
	"github.com/Pastranauwu/loom/internal/tui"
	"github.com/Pastranauwu/loom/internal/ventanas"
)

// correccionesEsqueleto es cuántas veces se le devuelve al arquitecto lo
// que la verificación encontró antes de rendirse.
const correccionesEsqueleto = 2

// timeoutArquitecto: escribir el esqueleto de un proyecto es la
// invocación más larga de la corrida (un plan en prosa ya tardó 19
// minutos sin escribir un archivo).
const timeoutArquitecto = 45 * time.Minute

// notaCambio va en las tareas que cambian código que ya funciona: no hay
// stub que rellenar y lo que ya existe no se puede romper.
const notaCambio = "You are changing code that already works. First write the test of the new behavior in the file that done_when runs, with the \"Cases:\" above; then make the change. Do not change signatures, names or exports other modules use unless the contract asks for it, and existing tests must keep passing. Of a test that already existed you may only change what the contract declares in \"Obsolete:\"; the rest of its cases stay the same. If a comment in the file describes what you change, update or delete it: leave no comments that contradict the code. The context is in " + esqueleto.Documento + "."

// notaPara elige la nota según lo que toca la tarea: rellenar un stub o
// cambiar código existente.
func notaPara(ctx context.Context, dir string, tocar []string) string {
	if esqueleto.ConStub(ctx, dir, tocar) {
		return notaRelleno
	}
	return notaCambio
}

// notaRelleno va en las notas de cada tarea de relleno: el agente barato
// no necesita más que saber qué reemplazar, dónde está el contrato y que
// la prueba sale de sus casos.
const notaRelleno = "First write the test of the file that done_when runs with the \"Cases:\" of each stub's contract (and the edge cases the contract names): one test per case, no variants testing the same thing; dependencies on other modules use fakes. Then fill in the bodies that throw \"" + esqueleto.Marca + "\" following the contract's \"Idea:\": the design is already decided, do not change it or look for another. Do not change signatures, names or exports: other modules already depend on them. The contract is in each stub's comment and in " + esqueleto.Documento + ". When done, the contract comment stops being an instruction for you and becomes documentation: reduce it to what whoever maintains the code needs (what it does and what is not obvious) and delete \"Idea:\", \"Cases:\", the list of who calls whom and any mock-up or step the code already says; the cases live in the test."

const notaRellenoExamen = "An independent examiner writes the visible test from the skeleton's signatures and Cases: before you start. Do not edit tests: implement the stubs that throw \"" + esqueleto.Marca + "\" following the contract's Idea: and make done_when pass. Keep signatures and exports. When done, reduce the contract comments to useful documentation and delete Idea: and Cases:."

// soltarSinRastro descarta el cuarto y la rama de una tarea que no dejó
// nada en .loom/runs: son de otra corrida, no de esta. Los cuartos
// viven fuera del repo y las ramas sobreviven a un reset; con .loom
// borrado, los ids se repiten y Ensure reusaba el trabajo de la corrida
// anterior como si fuera el de la tarea nueva, que al integrar chocaba
// con su propia versión vieja. Toda tarea que corrió, y el
// esqueleto cortado que se retoma, tiene su carpeta en runs.
//
// Con carpeta en runs pero sin contrato, la rama se descarta si no parte
// de la base actual: es un esqueleto de una versión que se abandonó sin
// archivar. La carpeta se queda (con su respuesta guardada); el cuarto se
// rehace sobre la base de hoy.
func soltarSinRastro(ctx context.Context, root, id string) {
	if !room.RamaExiste(ctx, root, id) {
		return
	}
	if _, err := os.Stat(filepath.Join(loop.RunsDir(root), id)); err == nil {
		_, sinContrato := os.Stat(filepath.Join(config.TasksDir(root), id+".md"))
		cfg, _ := config.Load(root)
		if sinContrato == nil || cfg.Base == "" || exec.Command("git", "-C", root, "merge-base", "--is-ancestor", cfg.Base, room.Branch(id)).Run() == nil {
			return
		}
	}
	if err := room.Destroy(ctx, root, id); err != nil {
		out.Line(idioma.T("· %s tiene una rama de otra corrida que no se pudo descartar · %s"), id, err)
		return
	}
	out.Line(idioma.T("· %s tenía cuarto y rama de otra corrida · descartados"), id)
}

// exigeDocker decide si el arquitecto escribe y verifica el despliegue con
// docker: solo si el pedido lo pide ("con docker" / "with docker"). Una
// app chica, un CLI o una librería no se despliegan con compose, y
// exigirlo costaba salida del arquitecto y rondas de corrección; sobre
// código existente, además, borró un docker-compose.yml en uso. Las
// imágenes se construyen solo en un release.
func exigeDocker(pedido string) bool {
	p := strings.ToLower(pedido)
	return strings.Contains(p, "con docker") || strings.Contains(p, "with docker")
}

// activarModular agrega modular-monolith a un repo nuevo si corresponde y
// todavía no está; guardar la configuración queda en el borde.
func activarModular(dna []string, esVacio bool, s *spec.Spec) ([]string, bool) {
	if slices.Contains(dna, dnaarq.ModularMonolith) {
		return dna, false
	}
	textos := append([]string{s.Feature, s.Motivo}, s.Requirements...)
	if !dnaarq.MonolitoPorDefecto(esVacio, textos...) {
		return dna, false
	}
	return append(append([]string(nil), dna...), dnaarq.ModularMonolith), true
}

// planearEsqueleto es el camino de requirements: el modelo grande
// escribe el esqueleto en el cuarto de la primera tarea, loom lo
// verifica sin modelo y lo deja como tarea `lista`; cada módulo stub
// pasa a ser una tarea de relleno que depende de él. run lo integra por
// sembrarVerdesPrevias como cualquier verde de una corrida anterior.
// cambios son los requerimientos nuevos o cambiados: decide si el
// arquitecto económico alcanza (arquitectos).
func planearEsqueleto(root string, s *spec.Spec, pedido string, cambios int) error {
	cfg, err := config.Load(root)
	if err != nil {
		return err
	}
	ex, err := elegirEjecutor(cfg.Cli)
	if err != nil {
		return err
	}
	pctx, zonas, _, err := contextoPlan(root, cfg, pedido)
	if err != nil {
		return err
	}
	if lista, cambio := activarModular(cfg.DNA, pctx.EsVacio, s); cambio {
		cfg.DNA = lista
		if err := cfg.Save(root); err != nil {
			return err
		}
		out.Line(idioma.T("· monolito modular · se quita con loom dna rm modular-monolith"))
		pctx, zonas, _, err = contextoPlan(root, cfg, pedido)
		if err != nil {
			return err
		}
	}
	ids, err := idsCorrelativos(config.TasksDir(root), 2)
	if err != nil {
		return err
	}
	id := ids[0]
	ctx := context.Background()
	// Ensure y no Create: si una corrida anterior del arquitecto se cortó
	// o no pasó la verificación, lo que escribió sigue ahí y se corrige
	// el panel de `loom ide` ve la preparación (cuarto, dependencias,
	// capturas, suite) y lo que pasa entre correcciones, no solo al modelo
	anotar, cerrar := tui.AnotarAvance(root, "arquitecto · prepara "+id)
	defer cerrar()
	room.Aviso = func(m string) { anotar(m); out.Line("· %s …", m) }
	capturas.Aviso = room.Aviso
	defer func() { room.Aviso, capturas.Aviso = nil, nil }()
	// etapa anota en runs/_etapas/<id>.jsonl cuánto tardó cada paso del arquitecto
	etapa := func(nombre string, desde time.Time) {
		state.Etapa(root, id, "arquitecto."+nombre, desde)
		if d := time.Since(desde); d >= time.Second {
			anotar(nombre + " · " + tui.Duracion(d))
		}
	}
	desde := time.Now()
	soltarSinRastro(ctx, root, id)
	r, err := room.Ensure(ctx, root, id, cfg.Base)
	etapa("cuarto", desde)
	if err != nil {
		return err
	}
	// de la base y no del cuarto: al retomar, el cuarto ya tiene el
	// ARCHITECTURE.md que escribió este mismo arquitecto
	previo, err := gitEn(root, "show", cfg.Base+":"+esqueleto.Documento)
	if err != nil {
		previo = ""
	}
	sinDocker := !exigeDocker(pedido)
	if sinDocker {
		out.Line(idioma.T("· sin docker · pídelo con \"con docker\" en el spec"))
	}
	// cómo se ve hoy, si ya se sabe levantar: el arquitecto planea un
	// cambio visual contra la pantalla, no contra el código
	desde = time.Now()
	if !cfg.Pantallas.Vacia() {
		anotar(idioma.T("capturas de la interfaz actual"))
	}
	antes, sinSesion := capturas.SinRepetir(capturasDeBase(root, r.Path, r.Commit, cfg.Pantallas, func(dir string, p capturas.Pantallas) []string {
		fotos, _ := tomarCapturas(ctx, r.Path, p, r.Puerto, dir)
		return fotos
	}))
	etapa("capturas", desde)
	pd := esqueleto.Pedido{Texto: pedido, Previo: previo, PrimerID: ids[1], Zonas: zonas, SinDocker: sinDocker, Modular: slices.Contains(cfg.DNA, dnaarq.ModularMonolith), RaizModulos: cfg.RaizDeModulos(), Capturas: antes, SinSesion: sinSesion}
	// la respuesta guardada se busca por el pedido sin el estado de la
	// suite: su salida cambia por tiempos y tiraría un plan ya pagado
	clave := esqueleto.Prompt(pd, pctx)

	modelo, respaldo := arquitectos(cfg, previo != "", cambios)
	ex = ejecutorPara(ex, modelo)
	timeout := timeoutArquitecto
	if t := time.Duration(cfg.TimeoutAgente) * time.Second; t > timeout {
		timeout = t
	}
	pruebaTimeout := loop.DefaultTimeout
	if cfg.TimeoutPruebas > 0 {
		pruebaTimeout = time.Duration(cfg.TimeoutPruebas) * time.Second
	}
	reg := ventanas.Nuevo(ventanas.LedgerPath(), cfg.PresupuestoVentanas)

	var res esqueleto.Resultado
	// sesion es la conversación del arquitecto: una corrección la continúa
	// en vez de releer el repo desde cero, que cuesta decenas de turnos
	// para un cambio de pocas líneas. La dan claude y opencode; con codex queda vacía.
	guardada, sesion := respuestaEsqueleto(root, id, clave)
	// con código y sin plan pagado: ¿la suite ya falla en la base? Se
	// mira en el cuarto recién creado; uno retomado ya trae cambios
	if sucio, _ := gitEn(r.Path, "status", "--porcelain"); guardada == "" && !pctx.EsVacio && strings.TrimSpace(cfg.Pruebas) != "" && strings.TrimSpace(sucio) == "" {
		out.Line(idioma.T("· corriendo la suite en la base antes de planear · %s …"), cfg.Pruebas)
		anotar("suite en la base · " + cfg.Pruebas)
		desde = time.Now()
		pd.SuiteRota = esqueleto.SuiteBase(ctx, r.Path, cfg.Pruebas, pruebaTimeout, room.Entorno(r.Path))
		etapa("suite_base", desde)
		if pd.SuiteRota != "" {
			ultima := pd.SuiteRota[strings.LastIndex(pd.SuiteRota, "⏎")+1:]
			out.Line(idioma.T("· la suite ya falla en %s antes de cualquier cambio · %s"), cfg.Base, strings.TrimSpace(strings.TrimPrefix(ultima, "⏎")))
			out.Line(idioma.T("· el arquitecto lo recibe como dato · si es algo de la base, arreglarlo ahí primero (ctrl+c) sale más barato"))
		}
	}
	original := esqueleto.Prompt(pd, pctx)
	prompt := original
	if !executor.ContinuaSesion(ex.Name()) {
		sesion = ""
	}
	// paso 1: qué hará y si tiene dudas, en la misma sesión que luego
	// escribe el esqueleto (executor.Capacidades.Consulta)
	inicio := ""
	if guardada == "" && sesion == "" && executor.Caps(ex.Name()).Consulta {
		base := executor.Request{RoomPath: r.Path, Prompt: original, Model: modelo, Timeout: timeout, Env: room.Entorno(r.Path), Effort: "medium", TopeUSD: cfg.TopeArquitectoUSD}
		desde = time.Now()
		s, i, err := consultarArquitecto(ctx, root, id, ex, base, clave, func(res executor.Result) {
			reg.Registrar(ex.Name(), tokensDe(res.Tokens).Gasto())
			guardarLogConsulta(root, id, base.Prompt+pasoConsulta, res)
		})
		etapa("consulta", desde)
		if err != nil {
			return err
		}
		sesion, inicio = s, i
	}
	var problemas, previos []string
	// correcciones cuenta las del modelo actual: al subir al planificador
	// arranca de cero, con lo que el modelo medio dejó en el cuarto
	correcciones := 0
	sesionPedida := false // el aviso de capturas sin sesión ya se mandó una vez
	jsonPrevio := ""      // el JSON de la vuelta anterior, por si la corrección dice "unchanged"
	for vuelta := 0; ; vuelta++ {
		// corto: el panel de `loom ide` mide ~45 columnas
		corto := modelo[strings.LastIndex(modelo, "/")+1:]
		titulo := fmt.Sprintf("arquitecto · esqueleto %s · %s", id, corto)
		if vuelta > 0 {
			titulo = fmt.Sprintf("arquitecto · corrige %d/%d · %s", correcciones, correccionesEsqueleto, corto)
		}
		var texto string
		if vuelta == 0 && guardada != "" {
			// el esqueleto ya se pagó: lo que falló fue loom después
			// (instalar, parsear, verificar). Se reverifica sin llamarlo.
			out.Line(idioma.T("· reusando la respuesta guardada del arquitecto · borra %s para rehacerlo"), rutaRespuestaEsqueleto(root, id))
			texto, err = guardada, nil
		} else {
			desde = time.Now()
			err = esperarPlan(titulo, func(avance func(string)) error {
				req := executor.Request{
					RoomPath: r.Path,
					Prompt:   prompt,
					Model:    modelo,
					Timeout:  timeout,
					Env:      room.Entorno(r.Path),
					Effort:   "medium",
					Avance:   avance,
					TopeUSD:  cfg.TopeArquitectoUSD,
				}
				if vuelta > 0 && sesion != "" {
					req.Sesion, req.Prompt = sesion, esqueleto.PromptCorregirSesion(problemas)
				} else if vuelta == 0 && inicio != "" {
					req.Sesion, req.Prompt = sesion, inicio
				}
				out, err := ex.Run(ctx, req)
				guardarLogEsqueleto(root, id, vuelta, req.Prompt, out)
				reg.Registrar(ex.Name(), tokensDe(out.Tokens).Gasto())
				// la sesión ya no existe (se borró ~/.claude, cambió el
				// cuarto): cero turnos. Se corrige como antes, de cero.
				// Un 429 también llega con cero turnos y relanzar el
				// prompt entero solo repite el rechazo
				if req.Sesion != "" && out.Tokens.Turns == 0 && !errors.Is(err, executor.ErrTope) && !rechazoProveedor(err) {
					avance("la sesión del arquitecto ya no existe · corrige desde cero")
					req.Sesion, req.Prompt = "", prompt
					out, err = ex.Run(ctx, req)
					guardarLogEsqueleto(root, id, vuelta, req.Prompt, out)
					reg.Registrar(ex.Name(), tokensDe(out.Tokens).Gasto())
				}
				// el proveedor rechazó (429, tope de gasto, sin saldo): sigue
				// otro proveedor de modelos:, de cero sobre lo ya escrito en
				// el cuarto; la sesión no cruza de proveedor
				for rechazoProveedor(err) {
					agotados.Store(proveedorDe(ex, modelo), true)
					m := relevoArquitecto(cfg, ex)
					if m == "" {
						break
					}
					avance(fmt.Sprintf("%s caído o sin saldo · sigue con %s", proveedorDe(ex, modelo), m))
					ex, modelo = ejecutorPara(ex, m), m
					if respaldo == modelo {
						respaldo = ""
					}
					req.Model, req.Sesion, req.Prompt = m, "", original
					if vuelta > 0 {
						req.Prompt = esqueleto.PromptCorregir(original, problemas)
					}
					out, err = ex.Run(ctx, req)
					guardarLogEsqueleto(root, id, vuelta, req.Prompt, out)
					reg.Registrar(ex.Name(), tokensDe(out.Tokens).Gasto())
				}
				sesion = out.Sesion
				texto = out.Text
				if req.Sesion != "" && jsonPrevio != "" && esqueleto.SinCambios(texto) {
					texto = jsonPrevio
				}
				if texto != "" {
					guardarRespuestaEsqueleto(root, id, clave, texto, sesion)
				}
				return err
			})
			etapa("modelo", desde)
		}
		if texto != "" {
			jsonPrevio = texto
		}
		if errors.Is(err, executor.ErrTope) {
			return fmt.Errorf(idioma.T("el arquitecto no terminó · %w · sube tope_arquitecto_usd en .loom/config.yml o acota el spec · lo escrito sigue en %s"), err, r.Path)
		}
		if err != nil {
			return fmt.Errorf(idioma.T("el arquitecto no terminó · %w · lo escrito sigue en %s, vuelve a correr para que lo corrija"), err, r.Path)
		}
		// lo que el arquitecto instaló después de crear el cuarto
		// (package.json nuevo, pyproject) también tiene que estar. Si no
		// instala es un error del arquitecto (un paquete que no existe):
		// se le devuelve para que lo corrija, no se tira lo pagado
		problemas = nil
		desde = time.Now()
		if err := room.InstalarDependencias(ctx, r.Path); err != nil {
			problemas = append(problemas, "las dependencias no instalan (corrige el manifiesto: quita o reemplaza lo que no existe en el registro): "+err.Error())
		}
		etapa("dependencias", desde)
		desde = time.Now()
		res, err = esqueleto.Parse(texto)
		if err != nil {
			problemas = append(problemas, err.Error())
		} else {
			problemas = append(problemas, esqueleto.Problemas(ctx, esqueleto.Verificacion{
				Dir: r.Path, Base: r.Commit, Docker: !sinDocker, Zonas: zonas, Previo: previo, Timeout: pruebaTimeout, Env: room.Entorno(r.Path),
			}, res)...)
			etapa("verificacion", desde)
			// sin script, la revisión visual solo ve cada ruta recién
			// abierta: en una corrida real, el formulario que se cambiaba solo aparece
			// después de elegir una foto, y nadie lo vio nunca
			if p, _ := cfg.Pantallas.Completar(res.Pantallas); !p.Vacia() && !p.EsTerminal() && p.Script == "" && tocaUI(res.Tareas) {
				problemas = append(problemas, "hay tareas de interfaz y falta \"pantallas.script\": escribe un script que recorra con un navegador los flujos que cambian (p. ej. elegir una foto y ver el formulario) y guarde un PNG por paso en $CAPTURAS; sin él la revisión visual no ve esas pantallas")
			}
			// las rutas cayeron en el login: sin sesión en el script nadie
			// ve el panel, y la luz verde visual no vale
			// solo si alguna tarea toca la interfaz: un arreglo de backend
			// gastaba sus dos correcciones reparando el script de capturas
			ui := tocaUI(res.Tareas)
			// capturas iguales no prueban un login (un canvas en blanco sale
			// igual): se exige una vez; si el arquitecto lo descarta, se sigue
			if p, _ := cfg.Pantallas.Completar(res.Pantallas); ui && len(sinSesion) > 0 && p.Script != "" && !capturas.UsaSesion(r.Path, p.Script) {
				if sesionPedida {
					out.Line(idioma.T("· %d capturas salieron iguales y el arquitecto no puso sesión en el script · se sigue sin exigirla"), len(sinSesion))
				} else {
					sesionPedida = true
					problemas = append(problemas, "las rutas "+strings.Join(sinSesion, ", ")+" redirigen al login y \"pantallas.script\" no inicia sesión: la semilla debe crear el usuario $SCREENS_USER / $SCREENS_PASSWORD y el script entrar con él antes de capturar")
				}
			}
			// un script roto le muestra al revisor una página de error y le
			// hace rechazar tareas que no lo son; se prueba antes de repartir
			if p, _ := cfg.Pantallas.Completar(res.Pantallas); ui && len(problemas) == 0 && p.Script != "" && !p.Vacia() && capturas.Navegador() != "" {
				dir := filepath.Join(loop.RunsDir(root), id, fmt.Sprintf("flujos-prueba-%d", vuelta))
				desde = time.Now()
				err := capturas.ProbarFlujos(ctx, r.Path, p, r.Puerto, room.Entorno(r.Path), dir)
				etapa("flujos", desde)
				// la app ya no levantaba antes de que el arquitecto tocara
				// nada: es del entorno, y devolvérselo como script roto
				// gastaba las correcciones y tiraba el esqueleto
				if errors.Is(err, capturas.ErrNoLevanta) && !cfg.Pantallas.Vacia() && len(antes) == 0 {
					out.Line(idioma.T("· sin probar \"pantallas.script\" · %s"), err)
				} else if capturas.SinNavegadorDelScript(err) {
					// el navegador de Playwright/Puppeteer sin descargar no
					// lo arregla el arquitecto: se avisa y no cuesta ronda
					out.Line(idioma.T("· sin probar \"pantallas.script\" · falta el navegador de su librería · %s"), err)
				} else if err != nil {
					problemas = append(problemas, "\"pantallas.script\" no funciona contra la app levantada (revisa rutas, selectores y que el navegador que usa esté instalado): "+err.Error())
				}
			}
			// lo que la entrega va a frenar del código que el arquitecto
			// escribió (firmas sin tipos, any): ninguna tarea lo arregla
			desde = time.Now()
			if _, err := gitEn(r.Path, "add", "-A"); err == nil {
				if d, err := gitEn(r.Path, "diff", "--cached", r.Commit); err == nil {
					if h := ship.Estricto(d, task.Task{}); h != "" {
						problemas = append(problemas, "loom's delivery gate rejects this code you wrote; fix every item:\n"+h)
					}
				}
			}
			etapa("estricto", desde)
			// una sola vez y solo sobre un plano recién pagado: si el
			// arquitecto mantiene su reparto, se acepta
			if p := esqueleto.Demasiadas(res); p != "" && vuelta == 0 && guardada == "" {
				problemas = append(problemas, p)
			}
			deps := dependenciasDelPlan(root, res.Tareas)
			if cadena, si := spec.EnFila(deps); si && vuelta == 0 && guardada == "" {
				problemas = append(problemas, fmt.Sprintf("the blueprint is a chain: %d of its %d tasks wait for one another, so agents cannot work at the same time. Split so tasks touch disjoint files and receive their collaborators by parameter, or merge consecutive tasks that share files. If the order is truly needed, keep it and answer again", cadena, len(deps)))
			}
			if c := cicloDelPlan(root, res.Tareas); c != nil {
				problemas = append(problemas, "dependencia circular en depende_de: "+strings.Join(c, " → ")+" · quita una de esas dependencias")
			}
			// "no hay nada que cambiar" contra un pedido lo confirma quien
			// solo mira la pantalla. En una corrida real, el arquitecto vio los inputs
			// de archivo sin estilo, dijo que las capturas estaban viejas y
			// le creyó al código dos veces seguidas
			if len(problemas) == 0 && len(res.Tareas) == 0 && len(antes) > 0 {
				if rv := revisorVisualPara(root, cfg, ex); rv != nil {
					v, cambios, tk := rv.juzgar(ctx, r.Path, antes, pedido)
					reg.Registrar(rv.ex.Name(), tk.Gasto())
					if v == visualConCambios {
						problemas = append(problemas, "dijiste que no hay nada que cambiar, pero una revisión de las capturas actuales (son del código de ahora) dice que no cumple el pedido:\n"+cambios)
					}
				}
			}
		}
		if len(problemas) == 0 {
			break
		}
		// lo mismo, palabra por palabra, dos veces: otra ronda del mismo
		// modelo cuesta minutos y no lo mueve
		atascado := slices.Equal(problemas, previos)
		previos = problemas
		if correcciones == correccionesEsqueleto || atascado {
			if respaldo == "" {
				return fmt.Errorf(idioma.T("el esqueleto no pasó la verificación · %s · lo escrito sigue en %s"), strings.Join(problemas, " · "), r.Path)
			}
			out.Line(idioma.T("· %s no dejó un esqueleto válido · sube a %s, que corrige sobre lo ya escrito"), modelo, respaldo)
			modelo, respaldo, correcciones = respaldo, "", 0
			ex = ejecutorPara(ex, modelo)
			sesion = "" // otro modelo: conversación nueva sobre lo ya escrito
			previos = nil
		}
		correcciones++
		for _, p := range problemas {
			out.Line("  · %s", p)
		}
		prompt = esqueleto.PromptCorregir(original, problemas)
	}

	if len(res.Tareas) == 0 {
		// el arquitecto no encontró nada que cambiar: lo que haya tocado
		// en el cuarto (ARCHITECTURE.md) no se entrega sin tareas
		_ = room.Destroy(ctx, root, id)
		out.Line(idioma.T("· el arquitecto no encontró nada que cambiar · el código ya cumple el pedido"))
		return nil
	}
	if salida, err := gitEn(r.Path, "add", "-A"); err != nil {
		return fmt.Errorf(idioma.T("no se pudo indexar el esqueleto · %s"), strings.TrimSpace(salida))
	}
	// al retomar, el esqueleto puede estar ya commiteado: nada que agregar
	if _, err := gitEn(r.Path, "diff", "--cached", "--quiet"); err != nil {
		if salida, err := gitEn(r.Path, "-c", "user.name=loom", "-c", "user.email=loom@local", "commit", "--quiet", "-m", "wip: "+id+" esqueleto"); err != nil {
			return fmt.Errorf(idioma.T("no se pudo commitear el esqueleto · %s"), strings.TrimSpace(salida))
		}
	}
	creados, err := gitEn(r.Path, "diff", "--name-only", r.Commit, "HEAD")
	if err != nil {
		return fmt.Errorf(idioma.T("no se pudo listar lo que creó el esqueleto · %s"), strings.TrimSpace(creados))
	}
	// cómo levantar y recorrer la interfaz: lo usan el revisor visual y
	// la entrega. Lo declarado en config manda; lo nuevo se suma
	if p, cambio := cfg.Pantallas.Completar(res.Pantallas); cambio {
		cfg.Pantallas = p
		if err := cfg.Save(root); err != nil {
			return err
		}
		flujos := ""
		if p.Script != "" {
			flujos = " · con script de flujos"
		}
		out.Line(idioma.T("· pantallas del proyecto · %s · %d rutas%s"), p.Levantar, len(p.Rutas), flujos)
	}
	// la suite que la esclusa de salida y la integración van a exigir
	if strings.TrimSpace(cfg.Pruebas) == "" && res.Pruebas != "" {
		cfg.Pruebas = res.Pruebas
		if err := cfg.Save(root); err != nil {
			return err
		}
		out.Line(idioma.T("· pruebas del proyecto · %s"), res.Pruebas)
	}
	// un plan de solo cambios a código existente puede no tocar nada en
	// el esqueleto: sin cambios no hay tarea de esqueleto que entregar ni
	// de la que depender (T-055 vacío frenó la entrega)
	vacio := strings.TrimSpace(creados) == ""
	if vacio {
		_ = room.Destroy(ctx, root, id)
	} else if err := state.Save(root, state.State{ID: id, Estado: state.Lista, Rama: r.Rama, Puerto: r.Puerto, Commit: r.Commit}); err != nil {
		return err
	}

	bs := res.Tareas
	// sin patrones de prueba: con el plano, cada tarea escribe su prueba
	sanearAlcance(bs, zonas, []string{}, pctx.Ocupados)
	// la interfaz la hace el modelo pesado: en una corrida real, 9 tareas de modelos
	// baratos dieron parches sin diseño, y el arquitecto sigue marcando
	// "media" aunque el prompt pida "pesada"
	for i := range bs {
		if skills.TocaUI(bs[i].TocarSolo) {
			bs[i].Peso = "pesada"
		}
	}
	idsRelleno, err := idsCorrelativos(config.TasksDir(root), len(bs)+1)
	if err != nil {
		return err
	}
	idsRelleno = idsRelleno[1:]
	traducirDependencias(bs, idsRelleno, idsPrevios(config.TasksDir(root)))
	intentos := s.Limites.Intentos
	if intentos < 1 {
		intentos = task.DefaultLimiteIntentos
	}
	var deEsqueleto []string
	if !vacio {
		deEsqueleto = []string{id}
		s.Tasks = append(s.Tasks, task.Task{
			Version: task.Version, ID: id, Titulo: "esqueleto · " + s.Feature,
			Porque:      "estructura, interfaces, stubs y pruebas que cada tarea rellena",
			ListoCuando: res.Verificar, TocarSolo: strings.Fields(creados), Peso: "pesada",
			Notas: res.Arquitectura, LimiteIntentos: intentos,
		})
	}
	for i, b := range bs {
		// las firmas viven en el código y las valida el compilador: sin
		// expone/usa en prosa no hay nada que comparar a mano
		pruebaVisible := pruebaVisibleDeTarea(b.TocarSolo, b.ListoCuando)
		examenCiego := esqueleto.ConStub(ctx, r.Path, b.TocarSolo) && !idioma.Tiene(b.Como, idioma.Obsoleto) &&
			pruebaVisible != "" && examiner.Examinable(r.Path, task.Task{TocarSolo: b.TocarSolo, ExamenEsqueleto: true, ExamenVisible: pruebaVisible}, config.DetectLanguage(r.Path))
		alcance := b.TocarSolo
		nota := notaPara(ctx, r.Path, b.TocarSolo)
		if examenCiego {
			alcance = sinPruebasDeTarea(b.TocarSolo)
			nota = notaRellenoExamen
		}
		s.Tasks = append(s.Tasks, task.Task{
			Version: task.Version, ID: idsRelleno[i], Titulo: b.Titulo, Porque: b.Porque,
			ListoCuando: conVerificar(res.Verificar, b.ListoCuando), TocarSolo: alcance, NoTocar: b.NoTocar,
			DependeDe: append(append([]string(nil), deEsqueleto...), b.DependeDe...), Peso: task.NormalizarPeso(b.Peso), Agente: b.Agente,
			Skills: b.Skills, Cubre: b.Cubre, Notas: b.Como + "\n\n" + nota,
			ExamenEsqueleto: examenCiego,
			ExamenVisible:   pruebaVisible,
			LimiteIntentos:  intentos, LimiteLineas: s.Limites.Lineas,
		})
	}
	if res.Verificar != "" {
		s.Acceptance = append(s.Acceptance, spec.Acceptance{Criterion: "build y typecheck del proyecto integrado", Command: res.Verificar})
	}
	// las imágenes no entran a la aceptación diaria: se construyen solo en
	// un release (loom ship --all --release), sobre lo integrado
	if res.Integracion != "" {
		s.Acceptance = append(s.Acceptance, spec.Acceptance{Criterion: "flujo de punta a punta del esqueleto", Command: res.Integracion})
	}
	out.Line(idioma.T("· esqueleto %s listo · %d tareas de relleno · integración: %s"), id, len(bs), valorO(res.Integracion, "sin prueba de punta a punta"))
	return nil
}

// pruebaVisibleDeTarea es el archivo de prueba de tocar_solo que corre
// listo_cuando. En un monorepo el comando lo nombra relativo a un `cd` o
// a un --prefix ("cd backend && pytest tests/test_x.py" para
// backend/tests/test_x.py): vale si el comando trae el resto de la ruta y
// también la carpeta que le falta.
func pruebaVisibleDeTarea(alcance []string, comando string) string {
	for _, p := range alcance {
		if !task.EsArchivoDePrueba(p) || strings.ContainsAny(p, "*?[") {
			continue
		}
		if strings.Contains(comando, p) {
			return p
		}
		partes := strings.Split(p, "/")
		for i := 1; i < len(partes); i++ {
			carpeta, resto := strings.Join(partes[:i], "/"), strings.Join(partes[i:], "/")
			if strings.Contains(comando, resto) && strings.Contains(comando, carpeta) {
				return p
			}
		}
	}
	return ""
}

func sinPruebasDeTarea(alcance []string) []string {
	var out []string
	for _, p := range alcance {
		if !task.EsArchivoDePrueba(p) {
			out = append(out, p)
		}
	}
	return out
}

// arquitectos decide con qué modelo arranca el esqueleto y a cuál sube si
// ese no logra uno válido ("" = no hay a dónde subir). Por defecto es el
// planificador y nada más. Con arquitecto_economico, un cambio sobre un
// proyecto que ya tiene arquitectura lo intenta primero el modelo medio:
// en una corrida real, el arquitecto fue el 37 % del gasto, y la mayor parte de
// un plano incremental es seguir lo que ARCHITECTURE.md ya decidió. Quien
// juzga si alcanzó es la verificación sin modelo, no un clasificador.
// Un proyecto nuevo siempre va con el planificador: ahí se decide todo.
// Un cambio grande (cambiosGrandes o más requerimientos nuevos o
// cambiados) también: es casi rediseñar, y el medio agotaba correcciones.
// cambiosGrandes requerimientos nuevos o cambiados devuelven el
// esqueleto al modelo pesado aunque haya arquitectura previa.
const cambiosGrandes = 4

func arquitectos(cfg config.Config, hayArquitectura bool, cambios int) (modelo, respaldo string) {
	pesado := config.ModeloRol(cfg, "planificador")
	medio := cfg.ModeloPeso("media")
	if !cfg.ArquitectoEconomico || !hayArquitectura || cambios >= cambiosGrandes || medio == "" || medio == pesado {
		return pesado, ""
	}
	return medio, pesado
}

// conVerificar antepone el build/typecheck del esqueleto al listo_cuando
// de una tarea de relleno. La prueba sola no basta: en una corrida real, vitest
// pasaba las 29 tareas y la integración, y `npm run build` (tsc) tenía 7
// errores de tipos que nadie corrió. Con esto el agente los ve y los
// arregla en su intento, no el humano al levantar la app.
func conVerificar(verificar, cmd string) string {
	if strings.TrimSpace(verificar) == "" || strings.TrimSpace(cmd) == "" {
		return cmd
	}
	return verificar + " && (" + cmd + ")"
}

func valorO(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

func rutaRespuestaEsqueleto(root, id string) string {
	return filepath.Join(loop.RunsDir(root), id, "esqueleto-respuesta.json")
}

// respuestaEsqueleto es la última respuesta del arquitecto para este
// mismo pedido y la sesión del CLI que la dio; "" si no hay o si el spec
// cambió desde entonces.
func respuestaEsqueleto(root, id, pedido string) (texto, sesion string) {
	b, err := os.ReadFile(rutaRespuestaEsqueleto(root, id))
	if err != nil {
		return "", ""
	}
	var g struct{ Prompt, Texto, Sesion string }
	if json.Unmarshal(b, &g) != nil || g.Prompt != fmt.Sprintf("%x", sha256.Sum256([]byte(pedido))) {
		return "", ""
	}
	return g.Texto, g.Sesion
}

func guardarRespuestaEsqueleto(root, id, pedido, texto, sesion string) {
	b, _ := json.Marshal(struct{ Prompt, Texto, Sesion string }{fmt.Sprintf("%x", sha256.Sum256([]byte(pedido))), texto, sesion})
	_ = os.WriteFile(rutaRespuestaEsqueleto(root, id), b, 0o644)
}

// guardarLogConsulta deja el paso 1 del arquitecto junto a sus vueltas.
func guardarLogConsulta(root, id, prompt string, res executor.Result) {
	_ = os.MkdirAll(filepath.Join(loop.RunsDir(root), id), 0o755)
	contenido := fmt.Sprintf("=== consulta · %d de salida · $%.3f\n--- prompt\n%s\n--- respuesta\n%s\n", res.Tokens.Output, res.Tokens.CostUSD, prompt, res.Text)
	_ = os.WriteFile(filepath.Join(loop.RunsDir(root), id, "consulta.log"), []byte(contenido), 0o644)
}

// guardarLogEsqueleto deja el prompt y la salida del arquitecto junto a
// los intentos de la tarea: sin eso un esqueleto fallido no se depura.
func guardarLogEsqueleto(root, id string, vuelta int, prompt string, res executor.Result) {
	dir := filepath.Join(loop.RunsDir(root), id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	contenido := fmt.Sprintf("=== esqueleto %d · %d tokens de entrada · %d de salida · $%.3f\n--- prompt\n%s\n--- respuesta\n%s\n--- stderr\n%s\n",
		vuelta+1, res.Tokens.Input, res.Tokens.Output, res.Tokens.CostUSD, prompt, res.Text, res.Stderr)
	_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("esqueleto-%d.log", vuelta+1)), []byte(contenido), 0o644)
	if b, err := json.Marshal(res.Tokens); err == nil {
		_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("esqueleto-%d.usage.json", vuelta+1)), b, 0o644)
	}
}

// tomarCapturas fotografía la interfaz si el proyecto declara cómo
// levantarla. Degrada en abierto: sin navegador (y sin poder instalarlo)
// o si la app no levanta, avisa y sigue sin capturas. corte dice dónde se
// cortó el script de flujos, o "".
func tomarCapturas(ctx context.Context, dir string, p capturas.Pantallas, puerto int, outDir string) (fotos []string, corte string) {
	if p.Vacia() {
		return nil, ""
	}
	if !p.EsTerminal() && capturas.Navegador() == "" {
		out.Line(idioma.T("· instalando chrome-headless-shell para las capturas (una vez por máquina)"))
		if err := capturas.Instalar(ctx); err != nil {
			out.Line(idioma.T("· sin capturas · %s"), err)
			return nil, ""
		}
	}
	fotos, errScript, err := capturas.Tomar(ctx, dir, p, puerto, room.Entorno(dir), outDir)
	if err != nil {
		out.Line(idioma.T("· sin capturas · %s"), err)
		return nil, ""
	}
	if errScript != nil {
		corte = strings.SplitN(errScript.Error(), "\n", 2)[0]
		out.Line(idioma.T("· el script de flujos se cortó · quedan las capturas anteriores · %s"), corte)
	}
	return fotos, corte
}

// capturasDeBase devuelve las capturas de la interfaz en el commit de partida
// y las reusa mientras no cambien ni el código ni cómo se levanta: cada toma
// arranca la app entera. También sirven las de la última revisión visual
// (`guardarComoBase`) si su árbol es el de la base. El directorio es uno solo
// y fijo porque sus rutas van en el prompt con que se busca la respuesta ya
// pagada. Las tomadas aquí no corren el script de flujos: tardaba minutos en
// cada plan y las rutas ya dicen cómo se ve hoy.
// ponytail: los datos y el entorno fuera del árbol no cuentan en la clave;
// borrar .loom/runs/_base obliga a repetirlas.
func capturasDeBase(root, cuarto, commit string, p capturas.Pantallas, tomar func(dir string, p capturas.Pantallas) []string) []string {
	if p.Vacia() {
		return nil
	}
	dir := filepath.Join(loop.RunsDir(root), "_base")
	indice := filepath.Join(dir, "clave")
	clave := claveCapturas(cuarto, commit, p)
	if b, err := os.ReadFile(indice); err == nil && clave != "" {
		l := strings.Split(string(b), "\n")
		falta := slices.ContainsFunc(l[1:], func(f string) bool { _, err := os.Stat(f); return err != nil })
		if l[0] == clave && len(l) > 1 && !falta {
			out.Line(idioma.T("· reusando las capturas de la interfaz · la base no cambió"))
			return l[1:]
		}
	}
	_ = os.RemoveAll(dir)
	sinScript := p
	sinScript.Script = ""
	fotos := tomar(dir, sinScript)
	// un cuarto retomado ya trae cambios del arquitecto: sus fotos no son las
	// de la base y no se guardan como si lo fueran
	if clave != "" && limpioEn(cuarto, commit) && len(fotos) > 0 {
		_ = os.WriteFile(indice, []byte(clave+"\n"+strings.Join(fotos, "\n")), 0o644)
	}
	return fotos
}

// claveCapturas identifica qué se fotografió: el árbol del commit y cómo se
// levanta la app. Vacía si git no responde.
func claveCapturas(dir, commit string, p capturas.Pantallas) string {
	arbol, err := gitEn(dir, "rev-parse", commit+"^{tree}")
	if err != nil || commit == "" {
		return ""
	}
	cfg, _ := json.Marshal(p)
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.TrimSpace(arbol)+string(cfg))))
}

// limpioEn dice si dir está en commit y sin cambios sin guardar.
func limpioEn(dir, commit string) bool {
	cabeza, errCabeza := gitEn(dir, "rev-parse", "HEAD")
	sucio, errSucio := gitEn(dir, "status", "--porcelain")
	return errCabeza == nil && errSucio == nil && strings.TrimSpace(cabeza) == commit && strings.TrimSpace(sucio) == ""
}

// guardarComoBase copia a runs/_base las capturas de la revisión visual de
// la app integrada: cuando esa versión se entrega su árbol es el de la base,
// y el siguiente plan las reusa en vez de levantar la app otra vez. Copia, no
// rutas: la revisión siguiente borra sus carpetas. Solo con dir limpio.
func guardarComoBase(root, dir string, p capturas.Pantallas, desde string) {
	cabeza, err := gitEn(dir, "rev-parse", "HEAD")
	cabeza = strings.TrimSpace(cabeza)
	if err != nil || p.Vacia() || !limpioEn(dir, cabeza) {
		return
	}
	clave := claveCapturas(dir, cabeza, p)
	fotos, _ := filepath.Glob(filepath.Join(desde, "*.png"))
	flujos, _ := filepath.Glob(filepath.Join(desde, "flujos", "*.png"))
	if clave == "" || len(fotos)+len(flujos) == 0 {
		return
	}
	base := filepath.Join(loop.RunsDir(root), "_base")
	_ = os.RemoveAll(base)
	var copias []string
	for _, f := range append(fotos, flujos...) {
		rel, _ := filepath.Rel(desde, f)
		destino := filepath.Join(base, rel)
		b, err := os.ReadFile(f)
		if err != nil || os.MkdirAll(filepath.Dir(destino), 0o755) != nil || os.WriteFile(destino, b, 0o644) != nil {
			return
		}
		copias = append(copias, destino)
	}
	_ = os.WriteFile(filepath.Join(base, "clave"), []byte(clave+"\n"+strings.Join(copias, "\n")), 0o644)
}

// dependenciasDelPlan traduce las dependencias del plan a los ids que van a
// tener sus tareas, sin tocar el plan.
func dependenciasDelPlan(root string, bs []plan.Borrador) map[string][]string {
	copia, ids := planConIDs(root, bs)
	deps := map[string][]string{}
	for i, b := range copia {
		deps[ids[i]] = b.DependeDe
	}
	return deps
}

// cicloDelPlan busca un ciclo en las dependencias del plan, sin tocarlo.
func cicloDelPlan(root string, bs []plan.Borrador) []string {
	copia, ids := planConIDs(root, bs)
	return ciclo(copia, ids)
}

func planConIDs(root string, bs []plan.Borrador) ([]plan.Borrador, []string) {
	ids, err := idsCorrelativos(config.TasksDir(root), len(bs)+1)
	if err != nil || len(ids) < 2 {
		return nil, nil
	}
	copia := make([]plan.Borrador, len(bs))
	for i, b := range bs {
		copia[i] = b
		copia[i].DependeDe = append([]string(nil), b.DependeDe...)
	}
	traducirDependencias(copia, ids[1:], idsPrevios(config.TasksDir(root)))
	return copia, ids[1:]
}

func tocaUI(bs []plan.Borrador) bool {
	for _, b := range bs {
		if skills.TocaUI(b.TocarSolo) {
			return true
		}
	}
	return false
}

// rechazoProveedor: cuota, tope de gasto o sin saldo. No es sesión muerta.
func rechazoProveedor(err error) bool {
	return err != nil && (executor.SinSaldo(err.Error()) || strings.Contains(err.Error(), "429"))
}
