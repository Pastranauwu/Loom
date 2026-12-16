package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Pastranauwu/loom/internal/capturas"
	"github.com/Pastranauwu/loom/internal/config"
	"github.com/Pastranauwu/loom/internal/executor"
	"github.com/Pastranauwu/loom/internal/idioma"
	"github.com/Pastranauwu/loom/internal/loop"
	"github.com/Pastranauwu/loom/internal/plan"
	"github.com/Pastranauwu/loom/internal/room"
	"github.com/Pastranauwu/loom/internal/skills"
	"github.com/Pastranauwu/loom/internal/spec"
	"github.com/Pastranauwu/loom/internal/state"
	"github.com/Pastranauwu/loom/internal/task"
)

// revisorVisual levanta la interfaz, la captura en tamaño celular y le
// pide a un modelo que ve imágenes que juzgue si se nota lo pedido. Las
// pruebas de UI solo saben que una clase existe: en una corrida real, 9
// tareas "liquid glass" salieron verdes y en la pantalla no había vidrio.
// Degrada en abierto: sin capturas o sin respuesta, aprueba.
type revisorVisual struct {
	ex        executor.Executor
	modelo    string
	root      string
	pantallas capturas.Pantallas
	// respaldo juzga si ex falla (sin saldo, caído); se usa una vez
	respaldo       executor.Executor
	modeloRespaldo string
}

// revisorVisualPara arma el revisor visual con el rol `revisor_visual`, o
// el modelo medio: con opus y 38 capturas fue un tercio del gasto de una
// tarea, y sonnet ve lo mismo en pocas fotos. nil si el proyecto no
// declara cómo levantar su interfaz o ningún modelo ve imágenes.
func revisorVisualPara(root string, cfg config.Config, ex executor.Executor) *revisorVisual {
	if cfg.Pantallas.Vacia() || ex == nil {
		return nil
	}
	modelo, cambio := modeloVisual(cfg, ex.Name())
	if cambio != "" {
		avisoVisual.Do(func() { out.Line("%s", cambio) })
	}
	if modelo == "" {
		return nil
	}
	rv := &revisorVisual{ex: ejecutorPara(ex, modelo), modelo: modelo, root: root, pantallas: cfg.Pantallas}
	// un revisor sin saldo o caído dejaba la app sin juzgar: se prueba una
	// vez con otro peso que también vea
	if m := respaldoVisual(cfg, ex.Name(), modelo); m != "" {
		rv.respaldo, rv.modeloRespaldo = ejecutorPara(ex, m), m
	}
	return rv
}

// modeloVisual es el modelo que juzgaría las capturas: el rol
// `revisor_visual`, o el modelo medio. Un modelo sin visión rechaza con
// "no puedo ver imágenes" y quema un intento: se busca otro peso que sí
// vea, y si ninguno ve, "" y el aviso. Una TUI se captura en texto:
// cualquier modelo la lee.
func modeloVisual(cfg config.Config, cli string) (modelo, aviso string) {
	modelo = config.ModeloRol(cfg, "revisor_visual")
	if modelo == "" {
		modelo = cfg.ModeloPeso("media")
	}
	if cfg.Pantallas.EsTerminal() || veImagenes(modelo, cli) {
		return modelo, ""
	}
	for _, peso := range []string{"media", "pesada", "liviana"} {
		if m := cfg.ModeloPeso(peso); m != "" && veImagenes(m, cli) {
			return m, fmt.Sprintf(idioma.T("· revisión visual con %s · %s no ve imágenes"), m, modelo)
		}
	}
	return "", fmt.Sprintf(idioma.T("· revisión visual apagada · %s no ve imágenes y ningún peso de modelos: ve · pon un modelo claude en el rol revisor_visual"), modelo)
}

// respaldoVisual es otro modelo de los pesos que también ve imágenes.
func respaldoVisual(cfg config.Config, cli, modelo string) string {
	for _, peso := range []string{"media", "pesada", "liviana"} {
		if m := cfg.ModeloPeso(peso); m != "" && m != modelo && (cfg.Pantallas.EsTerminal() || veImagenes(m, cli)) {
			return m
		}
	}
	return ""
}

var avisoVisual sync.Once

// veImagenes dice si el modelo acepta capturas. claude y codex sí; de
// opencode solo las familias conocidas con visión (deepseek, por ejemplo,
// es solo texto). Sin modelo decide el CLI.
func veImagenes(modelo, cli string) bool {
	m := strings.ToLower(modelo)
	if m == "" {
		return executor.Caps(cli).VeImagenes
	}
	if !strings.Contains(m, "/") {
		return true
	}
	for _, f := range []string{"claude", "gpt", "gemini", "vision", "-vl"} {
		if strings.Contains(m, f) {
			return true
		}
	}
	return false
}

// veredictoVisual separa "nadie juzgó" de "conforme": los dos dejan
// seguir, pero solo uno puede decir que la pantalla se vio.
type veredictoVisual int

const (
	visualSinJuicio veredictoVisual = iota
	visualConforme
	visualConCambios
)

// revisar levanta la app de dir en puerto, la captura en outDir y la
// juzga contra pide.
func (r *revisorVisual) revisar(ctx context.Context, dir string, puerto int, outDir, pide string) (veredictoVisual, string, loop.Tokens) {
	if r.pantallas.EsTerminal() {
		// texto: barato, se ve todo; una pantalla igual a la inicial dice
		// que la tecla no hizo nada, y eso el revisor lo debe ver
		fotos, _ := tomarCapturas(ctx, dir, r.pantallas, puerto, outDir)
		if terminalCiega(fotos) {
			// juzgar una pantalla vacía o la misma en cada ruta reabría la
			// tarea por algo que el agente no puede arreglar: falla el arranque
			return sinJuicio(idioma.T("· las capturas de terminal salieron en blanco o iguales en cada ruta · sin revisión visual · ajusta screens_terminal, screens_seed o screens_routes"), loop.Tokens{})
		}
		return r.juzgar(ctx, dir, fotos, pide)
	}
	tomadas, corte := tomarCapturas(ctx, dir, r.pantallas, puerto, outDir)
	todas, repetidas := capturas.SinRepetir(tomadas)
	if len(repetidas) > 0 {
		out.Line(idioma.T("· %d capturas iguales a otra pantalla (¿redirige al login?) · fuera de la revisión · captura con sesión en screens_script"), len(repetidas))
	}
	if soloLogin(todas, repetidas) {
		// juzgar el login como si fuera la pantalla pedida es un rechazo
		// que ningún agente puede resolver: falla el entorno
		return sinJuicio(idioma.T("· ninguna captura llegó a su pantalla · sin revisión visual · arregla screens_script o la cuenta de capturas"), loop.Tokens{})
	}
	fotos := capturas.Elegir(todas, r.pantallas.Tope())
	if len(fotos) < len(todas) {
		out.Line(idioma.T("· revisión visual con %d de %d capturas · sube pantallas_max en config.yml para ver más"), len(fotos), len(todas))
	}
	if len(repetidas) > 0 {
		// sin esto el revisor pide "la captura del tablero", que el agente
		// no puede dar: es la configuración de capturas la que falla
		pide += "\nThese screens could not be captured (they showed another screen, likely a login redirect); do not ask for them: " + strings.Join(repetidas, ", ")
	}
	if corte != "" {
		// sin esto pide las pantallas que el script no alcanzó, o rechaza
		// la última por un timeout del entorno
		pide += "\nThe flow script stopped here, so later flow screens are missing; do not ask for them: " + corte
	}
	return r.juzgar(ctx, dir, fotos, pide)
}

// terminalCiega dice si las capturas de texto no muestran nada que
// juzgar: todas en blanco, o con rutas, todas iguales dentro de cada
// tamaño (ninguna tecla llegó a otra pantalla).
func terminalCiega(fotos []string) bool {
	if len(fotos) == 0 {
		return false
	}
	porTamanio := map[string]map[string]bool{}
	blancas := 0
	for _, f := range fotos {
		b, _ := os.ReadFile(f)
		texto := strings.TrimSpace(string(b))
		if texto == "" {
			blancas++
		}
		base := filepath.Base(f)
		tam := base[strings.LastIndex(base, "-")+1:]
		if porTamanio[tam] == nil {
			porTamanio[tam] = map[string]bool{}
		}
		porTamanio[tam][texto] = true
	}
	if blancas == len(fotos) {
		return true
	}
	if len(fotos) <= len(porTamanio) {
		return false // sin rutas: solo la inicial, que puede bastar
	}
	for _, distintas := range porTamanio {
		if len(distintas) > 1 {
			return false
		}
	}
	return true
}

// soloLogin dice si lo único que quedó tras quitar repetidas es una
// pantalla por tamaño: todas las rutas mostraron lo mismo y ningún flujo
// dejó capturas. La hoja de componentes no cuenta.
//
// ponytail: un script que captura el login con su error de credenciales
// deja PNG distintos y pasa por bueno. Comparar contra la captura de la
// ruta de login si esto se queda corto.
func soloLogin(unicas, repetidas []string) bool {
	if len(repetidas) == 0 {
		return false
	}
	n := 0
	for _, f := range unicas {
		if !strings.HasPrefix(filepath.Base(f), "00-muestra-") {
			n++
		}
	}
	return n <= len(capturas.Tamanios)
}

// juzgar le muestra las capturas a un modelo que ve imágenes y le pide
// un veredicto contra lo pedido. Sin capturas o sin respuesta no hay juicio:
// se avisa, el texto devuelto es el motivo y quien llama sigue.
func (r *revisorVisual) juzgar(ctx context.Context, dir string, fotos []string, pide string) (veredictoVisual, string, loop.Tokens) {
	if len(fotos) == 0 {
		return sinJuicio(idioma.T("· no salió ninguna captura · sin revisión visual"), loop.Tokens{})
	}
	req := executor.Request{
		Rol:      executor.RolVisual,
		RoomPath: dir,
		Prompt:   promptVisual(pide, fotos),
		Model:    r.modelo,
		Effort:   "low",
		Timeout:  5 * time.Minute,
	}
	res, err := r.ex.Run(ctx, req)
	tk := tokensDe(res.Tokens)
	if err != nil && r.respaldo != nil {
		out.Line(idioma.T("· el revisor visual %s falló · pruebo con %s · %s"), r.modelo, r.modeloRespaldo, err)
		// el que falló no vuelve: la segunda pasada iría al mismo muro
		r.ex, r.modelo, r.respaldo = r.respaldo, r.modeloRespaldo, nil
		req.Model = r.modelo
		res, err = r.ex.Run(ctx, req)
		tk = tokensDe(res.Tokens) // lo del intento caído suele ser cero
	}
	if err != nil {
		return sinJuicio(fmt.Sprintf(idioma.T("· el revisor visual falló · sin revisión visual · %s"), err), tk)
	}
	cumple, cambios, ciego, ok := parseVisual(res.Text)
	if ciego {
		// la captura no llegó a lo pedido: pedir código por eso metía
		// cambios a ciegas en la tarea reabierta
		return sinJuicio(fmt.Sprintf(idioma.T("· las capturas no muestran lo pedido · sin revisión visual · %s"), strings.Join(cambios, " · ")), tk)
	}
	if !ok {
		return sinJuicio(idioma.T("· el revisor visual no dio un veredicto legible · sin revisión visual"), tk)
	}
	if cumple {
		return visualConforme, "", tk
	}
	return visualConCambios, strings.Join(cambios, "\n") + "\n(capturas en " + filepath.Dir(fotos[0]) + ")", tk
}

// sinJuicio avisa por qué nadie juzgó y lo devuelve como motivo.
func sinJuicio(motivo string, tk loop.Tokens) (veredictoVisual, string, loop.Tokens) {
	out.Line("%s", motivo)
	return visualSinJuicio, motivo, tk
}

func promptVisual(pide string, fotos []string) string {
	if strings.HasSuffix(fotos[0], ".txt") {
		return promptTerminal(pide, fotos)
	}
	var b strings.Builder
	b.WriteString("You are loom's VISUAL REVIEWER. Open these screenshots of the app (phone and desktop) with your file-reading tool, all of them in ONE turn. They are from now, of the current code:\n")
	for _, f := range fotos {
		b.WriteString("- " + f + "\n")
	}
	if strings.HasPrefix(filepath.Base(fotos[0]), "00-muestra-") {
		b.WriteString("The first ones are the component sheet: the visual identity (palette, typography, buttons, fields, cards, table, alerts) and a basic layout with everything together. Judge the identity there; the rest show it applied to real screens.\n")
	}
	fmt.Fprintf(&b, "\nWhat was asked:\n%s\n", pide)
	b.WriteString("\nInterface criteria:\n" + skills.UI + "\n")
	b.WriteString(`
Judge ONLY what shows in the screenshots, not the code:
- Is what the task asks for visible at a glance? An effect that is barely visible counts as not done.
- Does anything look broken or unfinished? Overlapping or clipped text, unstyled controls, unreadable contrast, misaligned spacing.
- Does it look generic: a template or framework default with flat hierarchy, no focal point and uniform spacing? If the task draws or redesigns screens, that counts as not done: say what would give each screen a point of view.
Do not ask for anything outside this task or for minor taste changes.
If the captures do not show the part of the app the task is about (a blank screen, only an empty state, another screen, keys that never reached it), the capture setup failed, not the code: do not ask for code changes. Answer instead:
{"complies": true, "unverifiable": true, "changes": ["what the capture setup must do to reach it (sample data, keys, arguments)"]}

Answer at the end with only this JSON:
{"complies": true, "changes": []}
or, if it does not comply, with concrete visual changes (which element, what it looks like today, how it should look):
{"complies": false, "changes": ["..."]}
`)
	b.WriteString(idioma.Instruccion())
	return b.String()
}

// promptTerminal pone en línea las capturas de texto de una TUI: cada
// una es la pantalla entera tras las teclas de su nombre.
func promptTerminal(pide string, fotos []string) string {
	var b strings.Builder
	b.WriteString("You are loom's VISUAL REVIEWER for a terminal interface (TUI). Below are plain-text captures of the app running in tmux, from now, of the current code. Each file name says the keys sent from a fresh start (00-inicio = no keys) and the terminal size; colors are not shown.\n")
	for _, f := range fotos {
		t, _ := os.ReadFile(f)
		fmt.Fprintf(&b, "\n%s\n```\n%s```\n", filepath.Base(f), strings.TrimRight(string(t), "\n")+"\n")
	}
	fmt.Fprintf(&b, "\nWhat was asked:\n%s\n", pide)
	b.WriteString(`
Judge ONLY what shows in the captures, not the code:
- Is what the task asks for visible? A screen identical to 00-inicio after keys means the keys did nothing.
- Does it fit the terminal size? Text cut at the edge, wrapped lines, borders that do not close, columns out of line, content missing at 80x24 count as broken.
- Is there a clear hierarchy (title, focus, content) and are the available keys visible somewhere?
Do not ask for anything outside this task or for minor taste changes.
If the captures do not show the part of the app the task is about (a blank screen, only an empty state, another screen, keys that never reached it), the capture setup failed, not the code: do not ask for code changes. Answer instead:
{"complies": true, "unverifiable": true, "changes": ["what the capture setup must do to reach it (sample data, keys, arguments)"]}

Answer at the end with only this JSON:
{"complies": true, "changes": []}
or, if it does not comply, with concrete changes (which element, what it looks like today, how it should look):
{"complies": false, "changes": ["..."]}
`)
	b.WriteString(idioma.Instruccion())
	return b.String()
}

// parseVisual reads the last JSON with "complies" (or "cumple") from the
// response. ciego: the reviewer could not see what was asked.
func parseVisual(texto string) (cumple bool, cambios []string, ciego, ok bool) {
	i := max(strings.LastIndex(texto, `"complies"`), strings.LastIndex(texto, `"cumple"`))
	if i < 0 {
		return false, nil, false, false
	}
	j := strings.LastIndex(texto[:i], "{")
	if j < 0 {
		return false, nil, false, false
	}
	var crudo json.RawMessage
	if err := json.NewDecoder(strings.NewReader(texto[j:])).Decode(&crudo); err != nil {
		return false, nil, false, false
	}
	var v struct {
		Cumple  bool     `json:"cumple"`
		Cambios []string `json:"cambios"`
		Ciego   bool     `json:"unverifiable"`
	}
	if json.Unmarshal(idioma.NormalizarClaves(crudo, map[string]string{"complies": "cumple", "changes": "cambios"}), &v) != nil {
		return false, nil, false, false
	}
	return v.Cumple, v.Cambios, v.Ciego, true
}

// retoqueVisual dice si la tarea fue reabierta por la revisión visual:
// sin esto el tablero y ship la mostraban como una tarea más sin correr.
func retoqueVisual(t task.Task) bool {
	return strings.Contains(t.Notas, marcaVisual) || strings.Contains(t.Notas, marcaTemprana)
}

// marcaVisual abre la nota que la revisión visual final deja en el
// contrato de la tarea de diseño: con ella no se reabre otra vez.
// marcaTemprana es la de la revisión temprana (visualTemprana): con ella,
// el rechazo final rehace de cero en vez de retocar.
const (
	marcaVisual   = "VISUAL REVIEW. "
	marcaTemprana = "VISUAL CHECK (design only). "
)

// deInterfaz dice si la tarea toca archivos de interfaz (o de TUI, con
// pantallas de terminal).
func deInterfaz(root string, cfg config.Config, t task.Task) bool {
	if skills.TocaUI(t.TocarSolo) {
		return true
	}
	return cfg.Pantallas.EsTerminal() && (skills.TocaTUI(filepath.Join(room.Dir(root), "_integra"), t.TocarSolo) || skills.TocaTUI(root, t.TocarSolo))
}

// visualTemprana juzga la tarea de diseño en la oleada en que se integra
// (recien), antes de que
// las demás pantallas se construyan sobre ella: al final, rehacer la base
// cuesta todo lo de encima. Una sola revisión de más por versión; si pide
// cambios, la reabre una vez y la final juzga el resultado.
func visualTemprana(ctx context.Context, root string, cfg config.Config, ex executor.Executor, aprobadas []task.Task, recien map[string]bool, instalar func() error, gastar func(executor.Executor, loop.Tokens), reparar func(task.Task) runResult) *runResult {
	var uis []task.Task
	for _, t := range aprobadas {
		if deInterfaz(root, cfg, t) {
			uis = append(uis, t)
		}
	}
	if len(uis) < 2 || cfg.Pantallas.Vacia() {
		return nil
	}
	diseno := tareaDeDiseno(uis)
	if !recien[diseno.ID] || retoqueVisual(diseno) || !faltanSobre(root, diseno, uis) {
		return nil
	}
	rv := revisorVisualPara(root, cfg, ex)
	if rv == nil {
		return nil
	}
	if err := instalar(); err != nil {
		out.Line(idioma.T("· sin revisión temprana · no se pudo preparar la rama de integración · %s"), err)
		return nil
	}
	puerto, err := room.FreePort()
	if err != nil {
		return nil
	}
	salida := filepath.Join(loop.RunsDir(root), "_visual")
	capturas := filepath.Join(salida, "temprana")
	os.RemoveAll(capturas)
	out.Line(idioma.T("· revisión visual temprana de %s"), diseno.ID)
	pide := "Only the design base is built so far: " + diseno.Titulo + ". Other screens come later: do not ask for missing screens or features. Judge palette, typography, components and overall direction.\n" + pedidoVisual(diseno, []task.Task{diseno}, aceptacionVisual(root))
	v, texto, tk := rv.revisar(ctx, filepath.Join(room.Dir(root), "_integra"), puerto, capturas, pide)
	gastar(rv.ex, tk)
	anotarGastoVisual(salida, tk)
	if v != visualConCambios {
		return nil
	}
	out.Line(idioma.T("⚠ la revisión temprana pide cambios · %s se reabre antes de seguir"), diseno.ID)
	t, err := reabrirVisual(root, diseno.ID, marcaTemprana, texto, false)
	if err != nil {
		out.Line(idioma.T("· no se pudo reabrir %s · %s"), diseno.ID, err)
		return nil
	}
	r := reparar(t)
	if r.Estado == "lista" {
		if s, err := room.Integrar(ctx, root, diseno.ID); err != nil {
			out.Line(idioma.T("· %s corregida pero no se pudo reintegrar · %s"), diseno.ID, s)
		}
	}
	return &r
}

// faltanSobre dice si alguna tarea de interfaz que depende de la de
// diseño sigue sin correr: si ya todas salieron, la revisión final basta.
func faltanSobre(root string, diseno task.Task, uis []task.Task) bool {
	for _, t := range uis {
		if st, _ := state.Get(root, t.ID); slices.Contains(t.DependeDe, diseno.ID) && st.Estado != state.Lista {
			return true
		}
	}
	return false
}

// visualFinal juzga la app integrada una sola vez, al cerrar la última
// oleada: por tarea se juzgaban pantallas a medio hacer y cada revisión
// levantaba la app entera. Si rechaza, reabre una vez la tarea de diseño
// con la crítica en sus notas (listo_cuando igual), la reintegra y mira
// otra vez. Lo que siga sin cumplir queda en un archivo y en un aviso: la
// entrega no se frena por el gusto de un modelo. Devuelve el resultado
// nuevo de la tarea reabierta, o nil.
func visualFinal(ctx context.Context, root string, cfg config.Config, ex executor.Executor, aprobadas []task.Task, conIntegra bool, instalar func() error, gastarAntes func(executor.Executor, loop.Tokens), reparar func(task.Task) runResult) *runResult {
	var uis []task.Task
	for _, t := range aprobadas {
		if st, _ := state.Get(root, t.ID); st.Estado == state.Lista && deInterfaz(root, cfg, t) {
			uis = append(uis, t)
		}
	}
	if len(uis) == 0 {
		return nil
	}
	salida := filepath.Join(loop.RunsDir(root), "_visual")
	// lo de una corrida anterior confunde a quien abre las capturas; el
	// gasto se queda, es historia
	for _, viejo := range []string{"final-1", "final-2", "pendiente.md", archivoJuicio} {
		os.RemoveAll(filepath.Join(salida, viejo))
	}
	// cada salida deja su juicio: el conductor por MCP y ship lo leen, y
	// una línea perdida en el log no basta para saber que nadie miró
	v, texto, capturas := visualSinJuicio, "", ""
	defer func() { guardarJuicio(salida, v, texto, capturas, versionArmada(root)) }()
	if cfg.Pantallas.Vacia() {
		texto = idioma.T("config.yml no declara screens_start, screens_url y screens_routes")
		return nil
	}
	rv := revisorVisualPara(root, cfg, ex)
	if rv == nil {
		texto = idioma.T("ningún modelo configurado ve imágenes · pon un modelo claude en el rol revisor_visual")
		return nil
	}
	diseno := tareaDeDiseno(uis)
	dir := filepath.Join(room.Dir(root), "_integra")
	puerto := 0
	if conIntegra {
		if err := instalar(); err != nil {
			texto = fmt.Sprintf(idioma.T("· sin revisión visual · no se pudo preparar la rama de integración · %s"), err)
			out.Line("%s", texto)
			return nil
		}
		p, err := room.FreePort()
		if err != nil {
			texto = fmt.Sprintf(idioma.T("· sin revisión visual · %s"), err)
			out.Line("%s", texto)
			return nil
		}
		puerto = p
	} else {
		// sin rama de integración cada cuarto tiene solo su trabajo:
		// juzgar uno como si fuera la app entera daría críticas falsas
		if len(uis) > 1 {
			texto = fmt.Sprintf(idioma.T("· sin revisión visual · %d tareas de interfaz sin rama de integración · ninguna tiene la app entera"), len(uis))
			out.Line("%s", texto)
			return nil
		}
		st, _ := state.Get(root, diseno.ID)
		dir, puerto = filepath.Join(room.Dir(root), diseno.ID), st.Puerto
	}
	pide := pedidoVisual(diseno, uis, aceptacionVisual(root))
	gastar := func(e executor.Executor, tk loop.Tokens) {
		gastarAntes(e, tk)
		anotarGastoVisual(salida, tk)
	}
	out.Line(idioma.T("· revisión visual de la app integrada"))
	capturas = filepath.Join(salida, "final-1")
	var tk loop.Tokens
	v, texto, tk = rv.revisar(ctx, dir, puerto, capturas, pide)
	gastar(rv.ex, tk)
	if conIntegra {
		guardarComoBase(root, dir, cfg.Pantallas, capturas)
	}
	if v != visualConCambios {
		cerrarVisual(v, idioma.T("✓ revisión visual conforme"))
		return nil
	}
	if !conIntegra || strings.Contains(diseno.Notas, marcaVisual) {
		pendienteVisual(salida, texto)
		return nil
	}
	// segundo rechazo (ya la retocó la temprana) o pedido a mano: retocar
	// el mismo código no cambió nada en las corridas; se rehace de cero
	deCero := diseno.Rehacer || strings.Contains(diseno.Notas, marcaTemprana)
	if deCero {
		out.Line(idioma.T("⚠ la revisión visual pide cambios · %s se rehace de cero con la crítica"), diseno.ID)
	} else {
		out.Line(idioma.T("⚠ la revisión visual pide cambios · %s se reabre una vez con la crítica"), diseno.ID)
	}
	t, err := reabrirVisual(root, diseno.ID, marcaVisual, texto, deCero)
	if err != nil {
		out.Line(idioma.T("· no se pudo reabrir %s · %s"), diseno.ID, err)
		pendienteVisual(salida, texto)
		return nil
	}
	r := reparar(t)
	if r.Estado != "lista" {
		out.Line(idioma.T("· %s no salió verde tras la crítica visual (%s) · queda abierta"), diseno.ID, r.Estado)
		pendienteVisual(salida, texto)
		return &r
	}
	if s, err := room.Integrar(ctx, root, diseno.ID); err != nil {
		out.Line(idioma.T("· %s corregida pero no se pudo reintegrar · %s"), diseno.ID, s)
		pendienteVisual(salida, texto)
		return &r
	}
	capturas = filepath.Join(salida, "final-2")
	v, texto, tk = rv.revisar(ctx, dir, puerto, capturas, pide)
	gastar(rv.ex, tk)
	guardarComoBase(root, dir, cfg.Pantallas, capturas)
	if v != visualConCambios {
		cerrarVisual(v, fmt.Sprintf(idioma.T("✓ revisión visual conforme tras corregir %s"), diseno.ID))
		return &r
	}
	pendienteVisual(salida, texto)
	return &r
}

// archivoJuicio, en runs/_visual, es el último juicio sobre la app
// integrada.
const archivoJuicio = "veredicto.json"

type juicioVisual struct {
	Veredicto string `json:"veredicto"` // conforme, cambios o sin_juicio
	Motivo    string `json:"motivo,omitempty"`
	Capturas  string `json:"capturas,omitempty"`
	Commit    string `json:"commit,omitempty"` // la versión armada que se juzgó
}

// versionArmada es el commit de lo que se entregaría (carpetaArmada), o ""
// si no se puede leer.
func versionArmada(root string) string {
	dir, _, err := carpetaArmada(root)
	if err != nil {
		return ""
	}
	h, err := gitEn(dir, "rev-parse", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(h)
}

func guardarJuicio(salida string, v veredictoVisual, texto, capturas, commit string) {
	j := juicioVisual{Veredicto: "sin_juicio", Motivo: strings.TrimPrefix(texto, "· "), Capturas: capturas, Commit: commit}
	switch v {
	case visualConforme:
		j.Veredicto, j.Motivo = "conforme", ""
	case visualConCambios:
		j.Veredicto, j.Motivo = "cambios", filepath.Join(salida, "pendiente.md")
	}
	if _, err := os.Stat(capturas); err != nil {
		j.Capturas = ""
	}
	b, _ := json.Marshal(j)
	if os.MkdirAll(salida, 0o755) == nil {
		_ = os.WriteFile(filepath.Join(salida, archivoJuicio), b, 0o644)
	}
}

// avisoJuicio es una línea para el humano o el conductor cuando la app
// no quedó conforme, o "" si quedó conforme o no hay juicio guardado
// posterior a desde. Con version (ship), un juicio de otra versión o
// ninguno también avisa: lo que se entrega nadie lo miró.
func avisoJuicio(root string, desde time.Time, version string) string {
	f := filepath.Join(loop.RunsDir(root), "_visual", archivoJuicio)
	var j juicioVisual
	info, err := os.Stat(f)
	if err == nil {
		b, _ := os.ReadFile(f)
		err = json.Unmarshal(b, &j)
	}
	if version != "" && (err != nil || j.Commit != version) {
		return "visual review: this version has none (the verdict is missing or from another version) · run loom run to review it, or look at the screens yourself before shipping"
	}
	if err != nil || info.ModTime().Before(desde) || j.Veredicto == "conforme" {
		return ""
	}
	linea := "visual review: nobody judged the screens · " + j.Motivo
	if j.Veredicto == "cambios" {
		linea = "visual review: still asks for changes · see " + j.Motivo
	}
	if j.Capturas != "" {
		linea += " · screenshots in " + j.Capturas
	}
	return linea + " · look at the screens yourself before shipping"
}

// cerrarVisual solo imprime conforme si alguien juzgó las capturas.
func cerrarVisual(v veredictoVisual, conforme string) {
	if v != visualConforme {
		conforme = idioma.T("⚠ la app queda sin revisión visual · ship --all la frena · mírala (loom preview) y entrega con --no-visual")
	}
	out.Line("%s", conforme)
}

// pendienteVisual deja la crítica que nadie resolvió para el humano.
func pendienteVisual(dir, cambios string) {
	f := filepath.Join(dir, "pendiente.md")
	if err := os.MkdirAll(dir, 0o755); err == nil {
		_ = os.WriteFile(f, []byte(cambios+"\n"), 0o644)
	}
	out.Line(idioma.T("⚠ la revisión visual sigue pidiendo cambios · ship --all la frena · revisa %s"), f)
}

// tareaDeDiseno es la raíz de la cadena de interfaz: la primera, por id,
// que no depende de otra tarea de interfaz. Ahí viven la paleta y los
// componentes que la crítica suele pedir cambiar.
func tareaDeDiseno(uis []task.Task) task.Task {
	slices.SortFunc(uis, func(a, b task.Task) int { return strings.Compare(a.ID, b.ID) })
	for _, t := range uis {
		if !slices.ContainsFunc(t.DependeDe, func(id string) bool {
			return slices.ContainsFunc(uis, func(u task.Task) bool { return u.ID == id })
		}) {
			return t
		}
	}
	return uis[0]
}

// pedidoVisual es lo que el revisor compara contra las capturas: las
// reglas del spec (dirección de diseño: paleta, tono, referencias; sin
// ellas juzgaba contra su gusto genérico) y las pantallas construidas.
func pedidoVisual(diseno task.Task, uis []task.Task, criterios []string) string {
	var b strings.Builder
	b.WriteString("The whole app as built in this run. Screens and design tasks:\n")
	for _, t := range uis {
		fmt.Fprintf(&b, "- %s\n", t.Titulo)
	}
	if reglas := plan.SepararNotas(diseno.Notas).Reglas; reglas != "" {
		b.WriteString("\n" + reglas + "\n")
	}
	if len(criterios) > 0 {
		b.WriteString("\nAcceptance criteria about how it looks (no test can check these; judge them from the screenshots):\n")
		for _, c := range criterios {
			fmt.Fprintf(&b, "- %s\n", c)
		}
	}
	return b.String()
}

// palabrasAspecto delatan una aceptación sobre cómo se ve.
// ponytail: lista de palabras, falla con redacciones raras; un modelo barato si hace falta
var palabrasAspecto = []string{"visual", "look", "se ve", "aspecto", "diseño", "design", "color", "colour", "layout", "silueta", "silhouette", "estilo", "style", "tipograf", "typograph", "font", "paleta", "palette", "contraste", "contrast", "espaciado", "spacing", "icono", "ícono", "icon", "animaci", "animation"}

// aceptacionVisual es la aceptación textual (sin command) que habla del
// aspecto: las pruebas de medidas no la ven, así que la juzga el revisor visual.
func aceptacionVisual(root string) []string {
	s, err := spec.LoadFeatureState(root)
	if err != nil {
		return nil
	}
	return criteriosDeAspecto(s.Acceptance)
}

func criteriosDeAspecto(as []spec.Acceptance) []string {
	var out []string
	for _, a := range as {
		c := strings.ToLower(a.Criterion)
		if a.Command == "" && slices.ContainsFunc(palabrasAspecto, func(p string) bool { return strings.Contains(c, p) }) {
			out = append(out, a.Criterion)
		}
	}
	return out
}

// reabrirVisual devuelve a pendiente la tarea de diseño con la crítica en
// sus notas. listo_cuando no cambia: lo que se pide es que se vea. El
// estado nuevo no lleva sesión: el agente arranca una conversación nueva.
// Con deCero, además, sus archivos de interfaz vuelven a la base.
func reabrirVisual(root, id, marca, cambios string, deCero bool) (task.Task, error) {
	dir := config.TasksDir(root)
	t, err := task.Load(dir, id)
	if err != nil {
		return t, err
	}
	st, err := state.Get(root, id)
	if err != nil {
		return t, err
	}
	if deCero {
		if err := rehacerDeCero(filepath.Join(room.Dir(root), id), st.Commit, id, skills.TocaUI); err != nil {
			return t, err
		}
	}
	t = conCriticaVisual(t, marca, cambios, deCero)
	if err := task.Save(dir, t); err != nil {
		return t, err
	}
	return t, state.Save(root, state.State{ID: id, Estado: state.Pendiente, Rama: st.Rama, Puerto: st.Puerto, Commit: st.Commit})
}

func conCriticaVisual(t task.Task, marca, cambios string, deCero bool) task.Task {
	pide := "Your work went green, but a review of screenshots of the whole integrated app (phone and desktop) asks for these visual changes. Make them in the files you own; keep every test passing:\n"
	if deCero {
		pide = "The screenshot review rejected your design twice, so your interface files were reset to the base. Build them again from scratch, with a new approach; do not rebuild what was rejected. Keep every test passing. The critique:\n"
	}
	t.Notas = strings.TrimSpace(t.Notas) + "\n\n" + marca + pide + cambios
	return t
}

// rehacerDeCero deja en el cuarto los archivos que la tarea cambió desde
// desde (su punto de partida) como estaban ahí, en un commit; con que,
// solo los que calzan.
// Ensure lo rebasea sobre la integración: lo ya integrado se descarta y
// queda la vuelta atrás.
func rehacerDeCero(cuarto, desde, id string, que func([]string) bool) error {
	if desde == "" {
		return fmt.Errorf(idioma.T("%s sin punto de partida · no se puede rehacer de cero"), id)
	}
	lista, err := gitEn(cuarto, "diff", "--name-only", desde, "HEAD")
	if err != nil {
		return fmt.Errorf(idioma.T("no se pudo leer el cuarto de %s · %s"), id, lista)
	}
	tocados := 0
	for _, f := range strings.Split(strings.TrimSpace(lista), "\n") {
		if f == "" || que != nil && !que([]string{f}) {
			continue
		}
		if _, err := gitEn(cuarto, "cat-file", "-e", desde+":"+f); err == nil {
			_, err = gitEn(cuarto, "checkout", desde, "--", f)
		} else {
			_, err = gitEn(cuarto, "rm", "-q", "--", f)
		}
		if err != nil {
			return fmt.Errorf(idioma.T("no se pudo devolver %s a la base · %v"), f, err)
		}
		tocados++
	}
	if tocados == 0 {
		return nil
	}
	if s, err := gitEn(cuarto, "-c", "user.name=loom", "-c", "user.email=loom@local", "commit", "-q", "-m", "wip: "+id+" rehacer de cero"); err != nil {
		return fmt.Errorf(idioma.T("no se pudo guardar la vuelta a la base de %s · %s"), id, s)
	}
	return nil
}

// anotarGastoVisual suma una revisión a runs/_visual/gasto.jsonl, que
// `loom usage` muestra como fila propia.
func anotarGastoVisual(salida string, tk loop.Tokens) {
	if tk == (loop.Tokens{}) {
		return
	}
	b, _ := json.Marshal(tk)
	if os.MkdirAll(salida, 0o755) != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(salida, "gasto.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	f.Write(append(b, '\n'))
}
