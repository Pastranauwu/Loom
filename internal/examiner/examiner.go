// Package examiner implements the blind test examiner.
// The examiner sees only the task contract and the public boundary
// (expone signatures, endpoints, CLI). It never sees function bodies.
package examiner

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/Pastranauwu/loom/internal/idioma"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Pastranauwu/loom/internal/loop"
	"github.com/Pastranauwu/loom/internal/plan"
	"github.com/Pastranauwu/loom/internal/sealed"
	"github.com/Pastranauwu/loom/internal/spec"
	"github.com/Pastranauwu/loom/internal/task"
)

const (
	VisibleFileName = "loom_visible_test.go"
	HiddenFileName  = "loom_hidden_test.go"
	DefaultTimeout  = 3 * time.Minute
	maxIntentosRuta = 2
)

// Options configures one examiner run.
type Options struct {
	Agent   loop.Agent
	Task    task.Task
	Root    string
	Model   string
	Effort  string
	Timeout time.Duration
	OnUsage func(loop.Tokens)

	// Lenguaje es el stack del proyecto (config.DetectLanguage), y decide
	// cómo se arma y se valida la suite. Vacío se trata como go. Un stack
	// sin examinador (rust, node) salta el examen.
	Lenguaje string
}

// Runner implements loop.Examinador so cmd/run can wire it without a cycle.
type Runner struct{ Options }

func (r Runner) Run(ctx context.Context, roomPath string) (bool, error) {
	return Run(ctx, roomPath, r.Options)
}

// Run invokes the examiner agent, parses the response, writes the visible
// suite to the worktree and seals the hidden suite.
// El bool dice si la prueba visible del cuarto es del examinador: es lo
// que decide si el implementador tiene vedadas las pruebas.
// Returns (true, nil) when a hidden suite was sealed.
// Returns (true, err) cuando la visible quedó escrita y la oculta no se
// pudo sellar: la tarea tiene examen, el paso suite_oculta se omite.
// Returns (false, nil) when la tarea no es examinable: no hay examen que
// hacer y no falló nada.
// Returns (false, err) on graceful degradation, con el motivo: el error
// NO debe frenar al implementador, solo queda registrado. Degradar en
// silencio dejaba la tarea sin suite y sin rastro de por qué: la veda de
// rutas de prueba sigue activa, la reversión de alcance le quita al
// implementador las suyas y `listo_cuando` pasa sin ejecutar nada.
func Run(ctx context.Context, roomPath string, o Options) (bool, error) {
	if o.Agent == nil {
		return false, nil
	}
	// examen de caja negra: sin interfaz pública declarada no hay
	// frontera que probar. Tareas de andamiaje (init, wiring) no exponen
	// nada; examinarlas solo produce un test file de relleno que después
	// dispara falsos solapamientos entre ramas.
	if len(o.Task.Expone) == 0 && !o.Task.ExamenEsqueleto {
		return false, nil
	}
	// un stack sin examinador no se examina: emitir un archivo de otro
	// lenguaje solo rompería la compilación del cuarto.
	lenguaje := lenguajeDeTarea(o.Lenguaje, o.Task)
	if lenguaje == "" {
		return false, nil
	}
	// TS/JS sin esqueleto: las visibles son los archivos que listo_cuando
	// nombra y cada oculta vive al lado de la suya. Sin archivo nombrado no
	// hay dónde poner la suite.
	node := (lenguaje == "typescript" || lenguaje == "javascript") && !o.Task.ExamenEsqueleto
	if node && len(RutasNombradas(o.Task, lenguaje)) == 0 {
		return false, nil
	}
	var contrato string
	if o.Task.ExamenEsqueleto {
		var err error
		contrato, err = contratoDelEsqueleto(roomPath, o.Task)
		if err != nil {
			return false, fmt.Errorf(idioma.T("no se pudo leer el contrato ciego del esqueleto · %w"), err)
		}
		if contrato == "" {
			return false, fmt.Errorf(idioma.T("el esqueleto no tiene firmas y Casos: para esta tarea"))
		}
		v := o.Task.ExamenVisible
		if v == "" || filepath.IsAbs(v) || strings.HasPrefix(filepath.Clean(v), "..") {
			return false, fmt.Errorf(idioma.T("ruta de prueba visible inválida: %q"), v)
		}
	}
	if o.Timeout <= 0 {
		o.Timeout = DefaultTimeout
	}
	effort := o.Effort
	if effort == "" {
		effort = "low"
	}

	rutas := Rutas(o.Task, lenguaje)

	type rutaPendiente struct {
		ruta       Ruta
		pkg        string
		importPath string
	}
	var pendientes []rutaPendiente
	yaDelExaminador := 0
	for _, r := range rutas {
		if r.Visible == "" || filepath.IsAbs(r.Visible) || strings.HasPrefix(filepath.Clean(r.Visible), "..") {
			return false, fmt.Errorf(idioma.T("ruta de prueba visible inválida: %q"), r.Visible)
		}
		if !o.Task.ExamenEsqueleto && slices.Contains(o.Task.TocarSolo, r.Visible) {
			continue
		}
		// al retomar o escalar, o si la prueba ya venía en la base: no se
		// vuelve a pagar ni se pisa una prueba ajena.
		if _, err := os.Stat(filepath.Join(roomPath, filepath.FromSlash(r.Visible))); err == nil {
			if visibleDelExaminador(roomPath, r.Visible) {
				yaDelExaminador++
			}
			continue
		}
		// Todo lo que puede invalidar el examen de una ruta se resuelve
		// ANTES de invocar al modelo: descubrirlo después es pagar una
		// llamada entera para tirarla a la basura.
		var pkg, importPath string
		switch lenguaje {
		case "go":
			pkg, importPath = paqueteGoDeRuta(roomPath, r.Visible, o.Task, len(rutas) == 1)
			if pkg == "" || importPath == "" {
				continue
			}
		case "rust":
			if _, pkg = crateExaminableDeRuta(roomPath, r.Visible, o.Task.TocarSolo); pkg == "" {
				continue
			}
		default:
			_, pkg = inferDirPkg(o.Task.TocarSolo, roomPath)
		}
		pendientes = append(pendientes, rutaPendiente{ruta: r, pkg: pkg, importPath: importPath})
	}
	if len(pendientes) == 0 {
		return yaDelExaminador > 0, nil
	}

	// Un rol de texto no garantiza ceguera: algunos CLIs conservan acceso de
	// lectura al cwd. En el camino del esqueleto el modelo recibe únicamente
	// el contrato, desde un directorio vacío ajeno al cuarto de trabajo.
	cuartoExamen := roomPath
	if o.Task.ExamenEsqueleto {
		var err error
		cuartoExamen, err = os.MkdirTemp("", "loom-examen-")
		if err != nil {
			return false, fmt.Errorf(idioma.T("no se pudo aislar al examinador · %w"), err)
		}
		defer os.RemoveAll(cuartoExamen)
	}

	nombradas := o.Task.ExamenEsqueleto || len(RutasNombradas(o.Task, lenguaje)) > 0
	varias := len(rutas) > 1
	rotular := func(rel, msg string) string {
		if !varias {
			return msg
		}
		return rel + ": " + msg
	}

	var escritas []sealed.Archivo
	var ocultas []sealed.Archivo
	var errores []string
	var avisos []string

	for _, p := range pendientes {
		visibleRel := ""
		if nombradas {
			visibleRel = p.ruta.Visible
		}
		promptBase := buildPromptRuta(o.Task, p.pkg, lenguaje, visibleRel, varias)
		relPista := p.ruta.Visible
		if !nombradas && len(o.Task.TocarSolo) > 0 {
			relPista = o.Task.TocarSolo[0]
		}
		promptBase += pistaProyecto(roomPath, relPista, o.Task.ListoCuando)
		promptBase += contextoTarea(o.Root, o.Task)
		if contrato != "" {
			promptBase += "\nFIRMAS Y CASOS DEL ESQUELETO (sin cuerpos de implementación):\n" + contrato + "\n"
		}

		var visibleContent string
		var hidden, imports []string
		var ultimoErr error
		for intento := 1; intento <= maxIntentosRuta; intento++ {
			if intento > 1 && ctx != nil && ctx.Err() != nil {
				break
			}
			prompt := promptBase
			if ultimoErr != nil {
				prompt += fmt.Sprintf("\nPrevious attempt for %s was rejected: %s\nFix that issue and return ONLY the JSON.\n", p.ruta.Visible, ultimoErr)
			}
			res, err := o.Agent.Run(ctx, loop.Request{
				RoomPath: cuartoExamen,
				Prompt:   prompt,
				Model:    o.Model,
				Effort:   effort,
				Timeout:  o.Timeout,
				Texto:    true,
			})
			if o.OnUsage != nil {
				o.OnUsage(res.Tokens)
			}
			if o.Root != "" {
				if recordErr := guardarUso(o.Root, o.Task.ID, res.Tokens); recordErr != nil {
					return false, fmt.Errorf(idioma.T("no se pudo registrar el gasto del examinador · %w"), recordErr)
				}
			}
			if err != nil {
				ultimoErr = fmt.Errorf(idioma.T("el examinador no pudo invocar al modelo · %s"), err)
				continue
			}
			text := res.Text
			if strings.TrimSpace(text) == "" {
				text = res.Stdout
			}
			var visible []string
			visible, hidden, imports, err = parseRespText(text)
			if err != nil {
				ultimoErr = fmt.Errorf(idioma.T("la respuesta del examinador no se pudo leer · %s"), err)
				continue
			}
			if len(visible) == 0 {
				ultimoErr = fmt.Errorf(idioma.T("el examinador no devolvió ninguna prueba visible"))
				continue
			}
			if o.Task.ExamenEsqueleto || node || lenguaje == "typescript" || lenguaje == "javascript" {
				if roto := importRelativoRoto(roomPath, p.ruta.Visible, imports, o.Task.TocarSolo); roto != "" {
					ultimoErr = fmt.Errorf(idioma.T("la suite del examinador importa %s, que no existe desde %s"), roto, p.ruta.Visible)
					continue
				}
			}
			var okVisible bool
			visibleContent, okVisible = suiteCompleta(lenguaje, roomPath, p.pkg, p.importPath, imports, visible)
			if !okVisible {
				ultimoErr = fmt.Errorf(idioma.T("no se pudieron resolver los imports de la suite visible"))
				continue
			}
			if err := validarSintaxisEnProyecto(roomPath, lenguaje, p.ruta.Visible, visibleContent); err != nil {
				ultimoErr = fmt.Errorf(idioma.T("la suite visible del examinador no compila · %s"), err)
				continue
			}
			ultimoErr = nil
			break
		}
		if ultimoErr != nil {
			errores = append(errores, rotular(p.ruta.Visible, ultimoErr.Error()))
			continue
		}

		escritas = append(escritas, sealed.Archivo{Archivo: p.ruta.Visible, Content: visibleContent})

		if len(hidden) == 0 {
			avisos = append(avisos, rotular(p.ruta.Oculta, idioma.T("el examinador no devolvió suite oculta · el paso suite_oculta se omite")))
			continue
		}
		hiddenContent, okHidden := suiteCompleta(lenguaje, roomPath, p.pkg, p.importPath, imports, hidden)
		if !okHidden {
			avisos = append(avisos, rotular(p.ruta.Oculta, idioma.T("no se pudieron resolver los imports de la suite oculta · solo queda la visible")))
			continue
		}
		if err := validarSintaxisEnProyecto(roomPath, lenguaje, p.ruta.Oculta, hiddenContent); err != nil {
			avisos = append(avisos, rotular(p.ruta.Oculta, fmt.Sprintf(idioma.T("la suite oculta del examinador no compila · solo queda la visible · %s"), err)))
			continue
		}
		ocultas = append(ocultas, sealed.Archivo{Archivo: p.ruta.Oculta, Content: hiddenContent})
	}

	var absVisibles []string
	for _, e := range escritas {
		abs := filepath.Join(roomPath, filepath.FromSlash(e.Archivo))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return yaDelExaminador > 0, fmt.Errorf(idioma.T("no se pudo preparar la suite visible · %s"), err)
		}
		if err := os.WriteFile(abs, []byte(e.Content), 0o644); err != nil {
			return yaDelExaminador > 0, fmt.Errorf(idioma.T("no se pudo escribir la suite visible · %s"), err)
		}
		absVisibles = append(absVisibles, abs)
	}
	if len(absVisibles) > 0 {
		commitVisible(roomPath, absVisibles...)
	}

	hay := len(escritas) > 0 || yaDelExaminador > 0
	if len(ocultas) > 0 {
		todasOcultas := ocultas
		if yaDelExaminador > 0 {
			if prev, err := sealed.Read(o.Root, o.Task.ID); err == nil {
				nuevas := map[string]bool{}
				for _, a := range ocultas {
					nuevas[a.Archivo] = true
				}
				var combinadas []sealed.Archivo
				for _, a := range prev.Ocultas() {
					if !nuevas[a.Archivo] {
						combinadas = append(combinadas, a)
					}
				}
				todasOcultas = append(combinadas, ocultas...)
			}
		}
		if err := sealed.Write(o.Root, o.Task.ID, sealed.SuiteOculta{Archivos: todasOcultas}); err != nil {
			avisos = append(avisos, fmt.Sprintf(idioma.T("no se pudo sellar la suite oculta · solo queda la visible · %s"), err))
		}
	}

	mensajes := append(errores, avisos...)
	if len(mensajes) > 0 {
		return hay, fmt.Errorf("%s", strings.Join(mensajes, " · "))
	}
	return hay, nil
}

// mensajeExamen es el commit con que el examinador fija su prueba visible.
const mensajeExamen = "exam: suite visible"

// visibleDelExaminador reporta si la prueba en rel la escribió el
// examinador: su primer commit es el del examen.
func visibleDelExaminador(roomPath, rel string) bool {
	out, err := exec.Command("git", "-C", roomPath, "log", "--diff-filter=A", "--format=%s", "--", rel).Output()
	if err != nil {
		return false
	}
	l := strings.Split(strings.TrimSpace(string(out)), "\n")
	return l[len(l)-1] == mensajeExamen
}

// importRelativoRoto devuelve el primer import relativo de la suite que
// no lleva a ningún archivo del cuarto ni a uno que la tarea va a crear
// (tocar_solo), o "". Los de paquete (vitest, node:test) no se miran.
func importRelativoRoto(roomPath, visibleRel string, imports, tocarSolo []string) string {
	dir := filepath.Dir(filepath.Join(roomPath, filepath.FromSlash(visibleRel)))
	for _, imp := range imports {
		i := strings.LastIndexAny(imp, "'\"")
		if i < 0 {
			continue
		}
		j := strings.LastIndexAny(imp[:i], "'\"")
		if j < 0 {
			continue
		}
		ruta := imp[j+1 : i]
		if !strings.HasPrefix(ruta, ".") {
			continue
		}
		base := filepath.Join(dir, filepath.FromSlash(ruta))
		// TypeScript importa "./x.js" y el archivo es x.ts
		sinExt := strings.TrimSuffix(base, filepath.Ext(base))
		existe := false
		for _, c := range []string{base, base + ".ts", base + ".tsx", base + ".js", base + ".jsx", base + ".mjs", sinExt + ".ts", sinExt + ".tsx", filepath.Join(base, "index.ts"), filepath.Join(base, "index.js")} {
			if info, err := os.Stat(c); err == nil && !info.IsDir() {
				existe = true
				break
			}
		}
		if !existe && !dentroDeAlcance(roomPath, base, tocarSolo) {
			return ruta
		}
	}
	return ""
}

// dentroDeAlcance reporta si el archivo abs (con o sin extensión) cae en
// tocar_solo: la tarea todavía no lo escribió, pero lo va a escribir.
func dentroDeAlcance(roomPath, abs string, tocarSolo []string) bool {
	r, err := filepath.Rel(roomPath, abs)
	if err != nil {
		return false
	}
	r = filepath.ToSlash(r)
	sin := strings.TrimSuffix(r, path.Ext(r))
	for _, p := range tocarSolo {
		p = filepath.ToSlash(p)
		if d, ok := strings.CutSuffix(p, "/**"); ok && strings.HasPrefix(r, d+"/") {
			return true
		}
		if p == r || strings.TrimSuffix(p, path.Ext(p)) == sin {
			return true
		}
		if ok, _ := path.Match(p, r); ok {
			return true
		}
		for _, ext := range []string{".ts", ".tsx", ".js", ".jsx", ".mjs"} {
			if ok, _ := path.Match(p, sin+ext); ok {
				return true
			}
		}
	}
	return false
}

// RutasNode devuelve la primera suite visible que el comando de una tarea
// TS/JS nombra, con la oculta que va a su lado. Sin prueba nombrada, "".
func RutasNode(t task.Task) (visible, oculta string) {
	for _, r := range RutasNombradas(t, "") {
		if extensionDelLenguaje("typescript", r.Visible) || extensionDelLenguaje("javascript", r.Visible) {
			return r.Visible, r.Oculta
		}
	}
	return "", ""
}

// contextoTarea le da al examinador lo mismo que ve el implementador sobre
// el porqué de la tarea: requisitos que cubre, aceptación del feature,
// arquitectura recortada, notas y cómo la consumen las demás tareas. Sin
// eso prueba la firma en el vacío e inventa semántica que nadie pidió.
// Cada parte que no se puede leer se omite.
func contextoTarea(root string, t task.Task) string {
	if root == "" {
		return ""
	}
	var b strings.Builder
	if f, err := spec.LoadFeatureState(root); err == nil {
		ids := f.IDs()
		var reqs []string
		for i, id := range ids {
			for _, c := range t.Cubre {
				if c == id && i < len(f.Requirements) {
					reqs = append(reqs, "- "+id+": "+f.Requirements[i])
				}
			}
		}
		if len(reqs) > 0 {
			b.WriteString("\nREQUIREMENTS this task covers:\n" + strings.Join(reqs, "\n") + "\n")
		}
		if len(f.Acceptance) > 0 {
			b.WriteString("\nFEATURE ACCEPTANCE criteria:\n")
			for _, a := range f.Acceptance {
				fmt.Fprintf(&b, "- %s\n", a.Criterion)
			}
		}
	}
	notas := plan.SepararNotas(t.Notas)
	if notas.Arquitectura != "" {
		r := plan.RecortarArquitectura(notas.Arquitectura, t)
		comun := r.Comun
		if len(comun) > 3000 {
			comun = comun[:3000]
		}
		b.WriteString("\nARCHITECTURE (excerpt):\n" + strings.TrimSpace(strings.Join([]string{comun, r.Arbol, r.Firmas}, "\n")) + "\n")
	}
	if n := strings.TrimSpace(notas.Tarea); n != "" {
		b.WriteString("\nTASK NOTES:\n" + n + "\n")
	}
	if usos := usosDe(root, t); len(usos) > 0 {
		b.WriteString("\nHOW OTHER TASKS USE THIS (test what they rely on):\n" + strings.Join(usos, "\n") + "\n")
	}
	return b.String()
}

// usosDe devuelve las líneas `usa` de otras tareas que nombran un símbolo
// que esta tarea expone.
func usosDe(root string, t task.Task) []string {
	var nombres []string
	for _, e := range t.Expone {
		n := e
		if i := strings.IndexByte(n, '('); i >= 0 {
			n = n[:i]
		}
		n = strings.TrimSpace(n)
		if i := strings.LastIndexAny(n, ". "); i >= 0 {
			n = n[i+1:]
		}
		if n != "" {
			nombres = append(nombres, n)
		}
	}
	otras, err := task.List(filepath.Join(root, ".loom", "tasks"))
	if err != nil || len(nombres) == 0 {
		return nil
	}
	var out []string
	for _, o := range otras {
		if o.ID == t.ID {
			continue
		}
		for _, u := range o.Usa {
			for _, n := range nombres {
				if strings.Contains(u, n) {
					out = append(out, "- "+o.ID+": "+u)
					break
				}
			}
		}
	}
	return out
}

// manifiestos son los archivos donde un proyecto declara qué puede
// importar una prueba, en cualquier lenguaje.
var manifiestos = []string{"package.json", "go.mod", "pyproject.toml", "requirements.txt", "requirements-dev.txt", "setup.cfg", "Cargo.toml"}

// pistaProyecto le dice al examinador con qué corre la tarea sus pruebas y
// qué declara el proyecto (el manifiesto más cercano subiendo desde rel):
// sin verlo escribe una suite con un runner o un paquete que el proyecto
// no tiene, y esa suite no pasa nunca.
func pistaProyecto(roomPath, rel, listoCuando string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "\nThe suite runs with: %s\nUse only that runner and what the project declares below; anything else breaks the suite.\n", listoCuando)
	visto := map[string]bool{}
	dir := filepath.Dir(filepath.Join(roomPath, filepath.FromSlash(rel)))
	for strings.HasPrefix(dir, roomPath) {
		for _, m := range manifiestos {
			if visto[m] {
				continue
			}
			if data, err := os.ReadFile(filepath.Join(dir, m)); err == nil {
				visto[m] = true
				if len(data) > 1500 {
					data = data[:1500]
				}
				r, _ := filepath.Rel(roomPath, filepath.Join(dir, m))
				fmt.Fprintf(&b, "\n--- %s ---\n%s\n", filepath.ToSlash(r), data)
			}
		}
		if dir == roomPath {
			break
		}
		dir = filepath.Dir(dir)
	}
	return b.String()
}

// buildPrompt constructs the examiner instruction. lenguaje va explícito
// en el prompt: sin decirlo, el modelo asume Go y devuelve una suite que
// el proyecto no puede correr.
func buildPrompt(t task.Task, pkg, lenguaje string) string {
	v := t.ExamenVisible
	if !t.ExamenEsqueleto {
		v, _ = RutasNode(t)
	}
	return buildPromptRuta(t, pkg, lenguaje, v, false)
}

func buildPromptRuta(t task.Task, pkg, lenguaje, visibleRel string, varias bool) string {
	var b strings.Builder
	b.WriteString("You are loom's blind examiner. You write tests WITHOUT seeing the implementation.\n\n")
	fmt.Fprintf(&b, "Task: %s — %s\n", t.ID, t.Titulo)
	if t.Porque != "" {
		fmt.Fprintf(&b, "Why: %s\n", t.Porque)
	}
	fmt.Fprintf(&b, "Done when: %s\n", t.ListoCuando)
	if len(t.Expone) > 0 {
		fmt.Fprintf(&b, "Public contract (signatures it must expose): %s\n", strings.Join(t.Expone, "; "))
	}
	if visibleRel != "" {
		fmt.Fprintf(&b, "The visible test must live in %s and be discovered by done_when.\n", visibleRel)
		if varias {
			fmt.Fprintf(&b, "This call writes ONLY %s (the other test files in done_when are written in separate calls).\n", visibleRel)
		}
	}
	if len(t.TocarSolo) > 0 {
		fmt.Fprintf(&b, "Files it may touch: %s\n", strings.Join(t.TocarSolo, ", "))
	}
	if t.Riesgos != "" {
		fmt.Fprintf(&b, "Risks: %s\n", t.Riesgos)
	}
	fmt.Fprintf(&b, "Test language: %s · write ONLY in that language.\n", lenguaje)
	if lenguaje == "go" {
		fmt.Fprintf(&b, "Go package of the tests: %s_test\n", pkg)
	}
	if lenguaje == "rust" {
		obj := objetivoRust(t.ID)
		if visibleRel != "" {
			obj = strings.TrimSuffix(path.Base(visibleRel), ".rs")
		}
		fmt.Fprintf(&b, "Rust crate under test: %s · the suite runs with: cargo %s\n", pkg, strings.Join(ArgsCargo(crateDeRuta(visibleRel, t.TocarSolo), obj, false), " "))
	}
	b.WriteString(`
Rules:
- BLACK-BOX tests: test only the public interface declared in the contract.
- Do NOT write implementation code.
- 70% go in "visible": the implementer will see them as acceptance criteria.
- 30% go in "hidden": edge cases and limits the implementer will NOT see.
- "hidden" tests must fail if the implementation is superficial or only tuned for "visible".
- Each test function is independent.
- Test only behavior something states: the contract, Casos, requirements, acceptance criteria, task notes or how other tasks use it. Never invent semantics nothing states (None/null/empty handling, exception types, error messages); "hidden" probes the limits of stated behavior, not new behavior.
`)
	b.WriteString(reglasDe(lenguaje))
	return b.String()
}

type suiteJSON struct {
	Imports []string `json:"imports"`
	Visible []string `json:"visible"`
	Hidden  []string `json:"hidden"`
}

func parseRespText(text string) (visible, hidden, imports []string, err error) {
	t := strings.TrimSpace(text)
	t = strings.TrimPrefix(t, "```json")
	t = strings.TrimPrefix(t, "```")
	t = strings.TrimSuffix(t, "```")
	t = strings.TrimSpace(t)

	ini := strings.Index(t, "{")
	fin := strings.LastIndex(t, "}")
	if ini == -1 || fin <= ini {
		return nil, nil, nil, fmt.Errorf(idioma.T("no JSON in response"))
	}
	var s suiteJSON
	if err := json.Unmarshal([]byte(t[ini:fin+1]), &s); err != nil {
		return nil, nil, nil, err
	}
	return s.Visible, s.Hidden, s.Imports, nil
}

// buildGoFile assembles a complete Go external test file.
// importPath is the full import path of the package under test (e.g.
// "mymod/calculator"). Empty string means no package import is added.
// extra are stdlib packages declared by the examiner; only those a test
// body actually references are kept, so a package used only by the other
// suite does not turn into an "imported and not used" build error.
func buildGoFile(pkg, importPath string, requeridos, extra, funcs []string) string {
	body := strings.Join(funcs, "\n")

	var b strings.Builder
	// el encabezado le dice al implementador cómo tiene que llamarse su
	// paquete: la suite es externa (pkg_test) y, si él elige otro nombre,
	// Go responde "found packages X and pkg (…_test.go)" — un error que
	// no puede arreglar, porque esta ruta le está vedada.
	fmt.Fprintf(&b, "// loom · suite del examinador ciego: criterio de aceptación, no editable.\n")
	fmt.Fprintf(&b, "// El paquete de este directorio tiene que llamarse %q.\n\n", pkg)
	fmt.Fprintf(&b, "package %s_test\n\nimport (\n\t\"testing\"\n", pkg)
	if importPath != "" {
		fmt.Fprintf(&b, "\t%q\n", importPath)
	}
	for _, imp := range dedup(extra) {
		if !importPermitido(imp, importPath, requeridos) || imp == "testing" {
			continue
		}
		if !strings.Contains(body, selector(imp)+".") {
			continue
		}
		fmt.Fprintf(&b, "\t%q\n", imp)
	}
	b.WriteString(")\n\n")
	for _, f := range funcs {
		b.WriteString(f)
		if !strings.HasSuffix(strings.TrimSpace(f), "}") {
			b.WriteString("\n}")
		}
		b.WriteString("\n\n")
	}
	return b.String()
}

// stdlibImport descarta paquetes externos: el primer segmento de la
// stdlib nunca lleva punto (dominio).
func stdlibImport(path string) bool {
	if path == "" {
		return false
	}
	first := path
	if i := strings.IndexByte(path, '/'); i >= 0 {
		first = path[:i]
	}
	return !strings.Contains(first, ".")
}

// importPermitido acepta la stdlib, los paquetes del mismo módulo que el
// paquete bajo prueba y los de los módulos que go.mod requiere. Filtrar por stdlibImport a secas tiraba el import
// hermano cuando la ruta del módulo lleva punto ("github.com/x/y"), y la
// suite quedaba con `ast.Number` sin importar ast: no compila y el
// implementador no puede tocarla.
func importPermitido(imp, importPath string, requeridos []string) bool {
	if stdlibImport(imp) {
		return true
	}
	for _, r := range requeridos {
		if imp == r || strings.HasPrefix(imp, r+"/") {
			return true
		}
	}
	a, b := primerSegmento(imp), primerSegmento(importPath)
	return a != "" && a == b
}

func primerSegmento(p string) string {
	if i := strings.IndexByte(p, '/'); i >= 0 {
		return p[:i]
	}
	return p
}

// selector devuelve el identificador con que se referencia un import:
// el último segmento de la ruta ("encoding/json" → "json").
func selector(path string) string {
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		return path[i+1:]
	}
	return path
}

func dedup(xs []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range xs {
		if x == "" || seen[x] {
			continue
		}
		seen[x] = true
		out = append(out, x)
	}
	return out
}

// resolveImportPath reads go.mod to find the module name, then computes
// the import path for the package in dir. Returns "" on any failure.
func resolveImportPath(roomPath, dir string) string {
	data, err := os.ReadFile(filepath.Join(roomPath, "go.mod"))
	if err != nil {
		return ""
	}
	// find "module <name>" line
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "module ") {
			continue
		}
		mod := strings.TrimSpace(strings.TrimPrefix(line, "module"))
		rel, err := filepath.Rel(roomPath, dir)
		if err != nil || rel == "." || rel == "" {
			return mod
		}
		return mod + "/" + filepath.ToSlash(rel)
	}
	return ""
}

// inferDirPkg returns the absolute worktree directory and the Go package
// name inferred from tocar_solo, skipping file-like entries (e.g. go.mod).
// Falls back to roomPath and "main".
func inferDirPkg(tocarSolo []string, roomPath string) (dir, pkg string) {
	absDir, relDir := inferDirFromTocarSolo(tocarSolo, roomPath)
	if relDir == "." {
		return absDir, "main"
	}
	parts := strings.Split(relDir, "/")
	pkg = parts[len(parts)-1]
	if pkg == "" || pkg == "." {
		pkg = "main"
	}
	return absDir, pkg
}

// paqueteGoDeRuta resuelve el nombre de paquete y el importPath del directorio
// donde cae visibleRel. Devuelve "", "" si es package main o no hay go.mod.
func paqueteGoDeRuta(roomPath, visibleRel string, t task.Task, unica bool) (pkg, importPath string) {
	relDir := path.Dir(toRelPath(visibleRel))
	absDir := roomPath
	if relDir == "." || relDir == "" {
		pkg = "main"
	} else {
		absDir = filepath.Join(roomPath, filepath.FromSlash(relDir))
		parts := strings.Split(relDir, "/")
		pkg = parts[len(parts)-1]
		if pkg == "" || pkg == "." {
			pkg = "main"
		}
	}
	switch real := paqueteReal(absDir); real {
	case "":
		if n := paqueteDeExponePara(t.Expone, pkg, unica); n != "" {
			pkg = n
		}
	case "main":
		return "", ""
	default:
		pkg = real
	}
	if pkg == "" || pkg == "main" {
		return "", ""
	}
	importPath = resolveImportPath(roomPath, absDir)
	if importPath == "" {
		return "", ""
	}
	return pkg, importPath
}

func paqueteDeExponePara(expone []string, basePkg string, unica bool) string {
	for _, f := range expone {
		f = strings.TrimSpace(f)
		if i := strings.Index(f, "."); i > 0 && esIdentificador(f[:i]) && f[:i] == basePkg {
			return basePkg
		}
	}
	if unica || basePkg == "main" {
		return paqueteDeExpone(expone)
	}
	return ""
}

// paqueteDeExpone saca el nombre de paquete del prefijo de las firmas
// prometidas ("numeros.Media(xs []float64) (float64, error)" → numeros).
// Devuelve "" si ninguna firma viene calificada.
func paqueteDeExpone(expone []string) string {
	for _, f := range expone {
		f = strings.TrimSpace(f)
		i := strings.Index(f, ".")
		if i <= 0 {
			continue
		}
		n := f[:i]
		if !esIdentificador(n) {
			continue
		}
		return n
	}
	return ""
}

// esIdentificador filtra prefijos que no son un nombre de paquete Go
// (rutas, firmas sin calificar, ruido del planificador).
func esIdentificador(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r == '_':
		case r >= '0' && r <= '9' && i > 0:
		default:
			return false
		}
	}
	return true
}

// paqueteReal lee el nombre de paquete declarado en los .go que ya viven
// en dir. Devuelve "" si el directorio no existe o todavía no tiene
// código.
//
// Adivinarlo desde el nombre del directorio rompía en el caso más común
// de Go: `cmd/algo` declara `package main`, no `package algo`. La suite
// salía como `package algo_test` en el mismo directorio y `go build`
// respondía "found packages algo (…_test.go) and main (main.go)" — un
// error que el implementador no puede arreglar, porque las rutas de
// prueba le están vedadas. La tarea quedaba roja para siempre.
func paqueteReal(dir string) string {
	entradas, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	fset := token.NewFileSet()
	for _, e := range entradas {
		nombre := e.Name()
		if e.IsDir() || !strings.HasSuffix(nombre, ".go") || strings.HasSuffix(nombre, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, nombre), nil, parser.PackageClauseOnly)
		if err != nil || f.Name == nil {
			continue
		}
		return f.Name.Name
	}
	return ""
}

func toRelPath(p string) string { return filepath.ToSlash(p) }

// commitVisible commits all visible test files to the worktree in a single
// commit so the implementer loop won't revert them (the revert applies to
// changes, not to already-committed files).
func commitVisible(roomPath string, absPaths ...string) {
	var rels []string
	for _, absPath := range absPaths {
		rel, err := filepath.Rel(roomPath, absPath)
		if err == nil {
			rels = append(rels, rel)
		}
	}
	if len(rels) == 0 {
		return
	}
	git := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", roomPath}, args...)...)
		_ = cmd.Run()
	}
	git(append([]string{"-c", "user.name=loom", "-c", "user.email=loom@local", "add", "--"}, rels...)...)
	git("-c", "user.name=loom", "-c", "user.email=loom@local", "commit", "-m", mensajeExamen)
}

// inferDirFromTocarSolo finds the best directory from tocar_solo:
//   - "internal/wol/**" → "internal/wol" (strip glob)
//   - "calculator/calculator.go" → "calculator" (take parent of a specific file)
//   - "go.mod" → skip (top-level dotfile, not a package dir)
//
// Falls back to roomPath when no useful entry is found.
func inferDirFromTocarSolo(tocarSolo []string, roomPath string) (absDir, relDir string) {
	for _, g := range tocarSolo {
		rel := strings.TrimRight(g, "/*")
		if rel == "" || rel == "." {
			return roomPath, "."
		}
		base := filepath.Base(rel)
		if strings.Contains(base, ".") {
			// specific file — use its parent directory
			parent := filepath.Dir(rel)
			if parent == "." || parent == "" {
				// top-level file like "go.mod" — skip to next entry
				continue
			}
			if roomPath != "" {
				return filepath.Join(roomPath, parent), parent
			}
			return parent, parent
		}
		if roomPath != "" {
			return filepath.Join(roomPath, rel), rel
		}
		return rel, rel
	}
	return roomPath, "."
}
