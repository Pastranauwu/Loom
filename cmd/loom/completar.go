package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Pastranauwu/loom/internal/idioma"
	"strconv"
	"strings"

	"github.com/Pastranauwu/loom/internal/config"
	"github.com/Pastranauwu/loom/internal/esqueleto"
	"github.com/Pastranauwu/loom/internal/plan"
	"github.com/Pastranauwu/loom/internal/skills"
	"github.com/Pastranauwu/loom/internal/spec"
	"github.com/Pastranauwu/loom/internal/task"
)

// faltaContrato reporta si una tarea del spec rápido no llega a contrato:
// sin listo_cuando no hay "listo", y sin tocar_solo la esclusa de entrada
// no la deja correr junto a otras.
func faltaContrato(t task.Task, total int) bool {
	return strings.TrimSpace(t.ListoCuando) == "" || (total > 1 && len(t.TocarSolo) == 0)
}

func contarSinContrato(ts []task.Task) int {
	n := 0
	for _, t := range ts {
		if faltaContrato(t, len(ts)) {
			n++
		}
	}
	return n
}

// completarSpec deja que el planificador escriba lo que el humano no
// escribió. El spec rápido es una lista de títulos: quién decide QUÉ se
// hace sigue siendo el humano, y el modelo pone el cómo se verifica, qué
// toca y de qué depende. Lo que el humano sí escribió no se pisa.
func completarSpec(root string, s *spec.Spec) error {
	// En el modo Requirements as Code no hay tareas humanas que completar:
	// el planificador produce el IR entero a partir de intención y reglas.
	if len(s.Tasks) == 0 && len(s.Requirements) > 0 {
		return planearRequirements(root, s)
	}
	n := contarSinContrato(s.Tasks)
	if n == 0 {
		return nil
	}
	cfg, err := config.Load(root)
	if err != nil {
		return err
	}
	ex, err := elegirEjecutor(cfg.Cli)
	if err != nil {
		return err
	}
	modelo := config.ModeloRol(cfg, "planificador")
	pctx, zonas, patrones, err := contextoPlan(root, cfg, "")
	if err != nil {
		return err
	}
	// los ids van antes que el modelo: así puede escribir depende_de con
	// los ids que de verdad van a existir
	if s.Tasks, err = spec.AssignCorrelativeIDs(config.TasksDir(root), s.Tasks); err != nil {
		return err
	}

	var bs []plan.Borrador
	err = esperarPlan(fmt.Sprintf("completando %d tareas · %s", n, modelo), func(avance func(string)) error {
		var err error
		bs, err = plan.Completar(context.Background(), planGuardado{generadorPlan{ex: ex, modelo: modelo, root: root, effort: "medium", avance: avance}, root, ""}, pctx, s.Feature, s.Reglas, s.Tasks)
		return err
	})
	if err != nil {
		return err
	}
	sanearAlcance(bs, zonas, patrones, pctx.Ocupados)
	sanearSkills(bs, pctx.Skills)
	if pctx.PruebasPropias {
		ampliarPruebasPropias(bs)
	}

	ids := make([]string, len(s.Tasks))
	for i, t := range s.Tasks {
		ids[i] = t.ID
	}
	defLineas := task.DefaultLimiteLineas
	if s.Limites.Lineas > 0 {
		defLineas = s.Limites.Lineas
	}
	total := len(s.Tasks)
	for i := range s.Tasks {
		if faltaContrato(s.Tasks[i], total) {
			s.Tasks[i] = completarTarea(s.Tasks[i], bs[i], ids, defLineas, s.Agente)
		}
	}
	out.Line(idioma.T("· el planificador completó %d de %d tareas · revísalas con loom board"), n, total)
	return nil
}

// planearRequirements convierte la intención del spec en el pedido del
// arquitecto: requirements, reglas y aceptación, numerados para que el
// esqueleto pueda citar a qué requisito responde cada módulo.
func planearRequirements(root string, s *spec.Spec) error {
	var pedido strings.Builder
	fmt.Fprintf(&pedido, "Feature: %s\n", s.Feature)
	d := deltaRequirements(reqsDe(s.Previos, s.PreviosIDs), reqsDe(s.Requirements, s.IDs()))
	tareas, _ := task.List(config.TasksDir(root))
	if len(d.hechos) > 0 {
		pedido.WriteString("Ya implementados en un cambio anterior (están en el código y en " + esqueleto.Documento + "; no generes tareas para ellos salvo que lo nuevo los cambie):\n")
		for _, r := range d.hechos {
			fmt.Fprintf(&pedido, "- [%s] %s\n", r.ID, r.Texto)
		}
	}
	if len(d.cambiados) > 0 {
		pedido.WriteString("Cambiaron (mismo id, texto nuevo): ajusta lo que ya existe, no lo dupliques:\n")
		for _, c := range d.cambiados {
			fmt.Fprintf(&pedido, "- [%s] antes: %s\n  ahora: %s\n", c.ahora.ID, c.antes.Texto, c.ahora.Texto)
			pedido.WriteString(cubiertoPor(tareas, c.ahora.ID))
		}
	}
	if len(d.retirados) > 0 {
		// un id sin declarar sale del texto: reescribir la redacción llega
		// aquí y como nuevo. Decir "quítalos" hacía borrar funcionalidad
		// que el humano solo redactó
		pedido.WriteString("Ya no están en el spec (pueden haberse reescrito abajo con otro texto). Quita del código y de " + esqueleto.Documento + " solo lo que ningún requerimiento vigente siga pidiendo:\n")
		for _, r := range d.retirados {
			fmt.Fprintf(&pedido, "- [%s] %s\n", r.ID, r.Texto)
			pedido.WriteString(cubiertoPor(tareas, r.ID))
		}
	}
	if len(d.nuevos) > 0 {
		pedido.WriteString("Requerimientos obligatorios (pon su id en \"cubre\" de cada tarea que los implemente):\n")
		for _, r := range d.nuevos {
			fmt.Fprintf(&pedido, "[%s] %s\n", r.ID, r.Texto)
		}
	} else if len(d.cambiados) == 0 {
		pedido.WriteString("Los requerimientos no cambiaron: cambiaron las reglas, la aceptación o las restricciones. Ajusta solo lo que eso exige.\n")
	}
	if len(s.Previos) > 0 {
		pedido.WriteString(deltaDeclarado(s.Delta))
	} else {
		if len(s.Reglas) > 0 {
			pedido.WriteString("Reglas obligatorias:\n")
			for _, r := range s.Reglas {
				fmt.Fprintf(&pedido, "- %s\n", r)
			}
		}
		if len(s.Acceptance) > 0 {
			pedido.WriteString("Aceptación global (la prueba de integración tiene que cubrirla):\n")
			for _, a := range s.Acceptance {
				fmt.Fprintf(&pedido, "- %s\n", textoAceptacion(a))
			}
		}
		if len(s.Constraints.NoTocar) > 0 {
			fmt.Fprintf(&pedido, "No tocar: %s\n", strings.Join(s.Constraints.NoTocar, ", "))
		}
	}
	cambios := len(d.nuevos) + len(d.cambiados)
	if len(s.Previos) > 0 && cambios == 1 && len(d.retirados) == 0 {
		out.Line(idioma.T("· un solo cambio sobre lo ya hecho · si son pocas líneas, loom_patch lo aplica desde loom ide sin arquitecto ni agentes (ctrl+c para cancelar)"))
	}
	out.Line(idioma.T("· vía del plan: %s"), viaPlan(root, s))
	if cfg, err := config.Load(root); err == nil {
		arq, errArq := gitEn(root, "show", cfg.Base+":"+esqueleto.Documento)
		if cambioChico(cfg, errArq == nil, d) && juezDiceChico(root, cfg, arq, pedido.String(), d) {
			err := planearDirecto(root, cfg, s, pedido.String(), d)
			if err == nil {
				return nil
			}
			out.Line(idioma.T("· el planificador no resolvió el cambio chico · %v · sigue el arquitecto"), err)
		}
	}
	return planearEsqueleto(root, s, pedido.String(), cambios)
}

// textoChico es el tope, en caracteres, del texto de los requerimientos
// nuevos o cambiados cuando el juez no responde: entonces se decide por
// el largo, la única medida que queda sin modelo.
const textoChico = 1500

// Tope del plan de la vía corta (planearDirecto): más tareas o más
// entradas en tocar_solo y el cambio no era chico, aunque el juez lo
// creyera. Es la red por código bajo el juicio del modelo.
const (
	tareasChicas   = 3
	archivosChicos = 8
)

// cambioChico dice si la vía corta se puede considerar: ARCHITECTURE.md
// en la base, ningún requerimiento retirado y al menos uno nuevo o
// cambiado que no sea supuesto. Si es chico de verdad lo decide
// juezDiceChico. El arquitecto abre un cuarto, toma capturas, corre la
// suite en la base y verifica en rondas: para un cambio chico costaba más
// que la tarea misma. arquitecto_economico: false la apaga. No exige plan
// previo: archive lo borra.
// forzarArquitecto lo pone `apply --arquitecto`: el humano ya vio que la
// vía barata no alcanza (un rehecho de algo que salió mal) y no se le
// pregunta al juez.
var forzarArquitecto bool

func cambioChico(cfg config.Config, hayArquitectura bool, d delta) bool {
	n, _ := largoCambio(d)
	return !forzarArquitecto && cfg.ArquitectoEconomico && hayArquitectura && n >= 1 && len(d.retirados) == 0
}

// juezDiceChico pregunta a un modelo barato, con el pedido y
// ARCHITECTURE.md, si el cambio cabe en pocas tareas sobre lo que ya
// existe. El largo del texto no mide el trabajo: "agrega diez niveles" es
// corto y grande, y un detalle largo de un ajuste es largo y chico. Si el
// juez falla o no se le entiende, se avisa y decide el largo del texto.
func juezDiceChico(root string, cfg config.Config, arquitectura, pedido string, d delta) bool {
	ex, err := elegirEjecutor(cfg.Cli)
	modelo := cfg.ModeloPeso("liviana")
	if modelo == "" {
		modelo = cfg.ModeloPeso("media")
	}
	if modelo == "" {
		modelo = medioPorDefecto(ex)
	}
	var chico bool
	var motivo string
	if err == nil {
		var resp string
		err = esperarPlan("juez del tamaño · "+modelo, func(avance func(string)) error {
			var e error
			resp, e = generadorPlan{ex: ejecutorPara(ex, modelo), modelo: modelo, root: root, effort: "low", avance: avance}.Generar(context.Background(), promptJuez(arquitectura, pedido))
			return e
		})
		if err == nil {
			chico, motivo, err = leerJuicio(resp)
		}
	}
	if err != nil {
		_, largo := largoCambio(d)
		out.Line(idioma.T("· el juez del tamaño no respondió · %v · decide el largo: %d de %d caracteres"), err, largo, textoChico)
		return largo <= textoChico
	}
	if chico {
		out.Line(idioma.T("· juez del tamaño: chico · %s"), motivo)
	} else {
		out.Line(idioma.T("· juez del tamaño: complejo · %s · sigue el arquitecto"), motivo)
	}
	return chico
}

func promptJuez(arquitectura, pedido string) string {
	if r := []rune(arquitectura); len(r) > 6000 {
		arquitectura = string(r[:6000]) + "\n[…]"
	}
	return `Decide si este cambio sobre un proyecto existente es CHICO o COMPLEJO. No explores el repositorio: basta con lo de abajo.

CHICO: cabe en 1 a 3 tareas sobre módulos que ya existen, sin módulo, pantalla ni sistema nuevo, sin cambiar la arquitectura y sin producir mucho contenido.
COMPLEJO: cualquier otra cosa. Pide muchas piezas nuevas (por ejemplo "agrega diez niveles" o "diez personajes nuevos"), un sistema nuevo (red, guardado, cuentas, pagos), toca varias capas a la vez o cambia la arquitectura. Si dudas, COMPLEJO.
Juzga el trabajo, no el largo del texto: un pedido corto puede ser enorme y uno largo puede ser un ajuste.

ARCHITECTURE.md:
` + arquitectura + `

Pedido:
` + pedido + `
Responde solo con JSON: {"chico": true o false, "motivo": "una frase"}`
}

// leerJuicio saca el veredicto del juez de su respuesta, aunque venga
// envuelto en texto o en un bloque de código.
func leerJuicio(resp string) (chico bool, motivo string, err error) {
	i, j := strings.Index(resp, "{"), strings.LastIndex(resp, "}")
	if i < 0 || j < i {
		return false, "", errors.New(idioma.T("respuesta sin JSON"))
	}
	var v struct {
		Chico  *bool  `json:"chico"`
		Motivo string `json:"motivo"`
	}
	if err := json.Unmarshal([]byte(resp[i:j+1]), &v); err != nil {
		return false, "", err
	}
	if v.Chico == nil {
		return false, "", errors.New(idioma.T("respuesta sin veredicto"))
	}
	return *v.Chico, enUnaLinea(v.Motivo, 200), nil
}

// planDemasiado dice por qué un plan de la vía corta no era chico, o "".
func planDemasiado(bs []plan.Borrador) string {
	if len(bs) > tareasChicas {
		return fmt.Sprintf(idioma.T("el plan pide %d tareas, más de %d"), len(bs), tareasChicas)
	}
	archivos := map[string]bool{}
	for _, b := range bs {
		for _, a := range b.TocarSolo {
			archivos[a] = true
		}
	}
	if len(archivos) > archivosChicos {
		return fmt.Sprintf(idioma.T("el plan toca %d archivos, más de %d"), len(archivos), archivosChicos)
	}
	return ""
}

// largoCambio cuenta los requerimientos nuevos o cambiados que no son
// supuestos y la suma de su texto en caracteres.
func largoCambio(d delta) (n, largo int) {
	var textos []string
	for _, r := range d.nuevos {
		textos = append(textos, r.Texto)
	}
	for _, c := range d.cambiados {
		textos = append(textos, c.ahora.Texto)
	}
	for _, t := range textos {
		if supuesto(t) {
			continue
		}
		n++
		largo += len([]rune(t))
	}
	return n, largo
}

// viaPlan dice, sin gastar tokens, qué camino tomaría el plan del spec:
// lo imprime apply --dry-run para ver la decisión antes de pagarla.
func viaPlan(root string, s *spec.Spec) string {
	d := deltaRequirements(reqsDe(s.Previos, s.PreviosIDs), reqsDe(s.Requirements, s.IDs()))
	n, largo := largoCambio(d)
	cfg, err := config.Load(root)
	if err != nil {
		return fmt.Sprintf(idioma.T("arquitecto · sin config: %v"), err)
	}
	_, errArq := gitEn(root, "show", cfg.Base+":"+esqueleto.Documento)
	if cambioChico(cfg, errArq == nil, d) {
		return fmt.Sprintf(idioma.T("un modelo barato juzga el tamaño al aplicar · chico sin arquitecto, complejo con arquitecto · %d requerimientos, %d caracteres"), n, largo)
	}
	var motivo string
	switch {
	case forzarArquitecto:
		motivo = idioma.T("forzado con --arquitecto")
	case !cfg.ArquitectoEconomico:
		motivo = idioma.T("arquitecto_economico apagado")
	case errArq != nil:
		motivo = fmt.Sprintf(idioma.T("la base no tiene %s"), esqueleto.Documento)
	case len(d.retirados) > 0:
		motivo = fmt.Sprintf(idioma.T("%d requerimientos quitados"), len(d.retirados))
	case n == 0:
		motivo = idioma.T("solo supuestos o sin requerimientos nuevos")
	}
	return idioma.T("arquitecto · ") + motivo
}

// supuesto dice si un requerimiento es una decisión por defecto que el
// conductor marcó con "Assumption:" (manual.md, sketch).
func supuesto(t string) bool {
	t = strings.ToLower(strings.TrimSpace(t))
	return strings.HasPrefix(t, "assumption:") || strings.HasPrefix(t, "supuesto:")
}

// planearDirecto pide al planificador, con el modelo medio, las tareas
// del cambio chico: una llamada, sin cuarto, sin capturas ni esqueleto.
// Si falla, quien llama vuelve al arquitecto: nada queda a medias.
func planearDirecto(root string, cfg config.Config, s *spec.Spec, pedido string, d delta) error {
	ex, err := elegirEjecutor(cfg.Cli)
	if err != nil {
		return err
	}
	modelo := cfg.ModeloPeso("media")
	if modelo == "" {
		modelo = config.ModeloRol(cfg, "planificador")
	}
	ex = ejecutorPara(ex, modelo)
	pctx, zonas, patrones, err := contextoPlan(root, cfg, pedido)
	if err != nil {
		return err
	}
	var bs []plan.Borrador
	err = esperarPlan("cambio chico sin arquitecto · "+modelo, func(avance func(string)) error {
		var err error
		bs, err = plan.Generar(context.Background(), planGuardado{generadorPlan{ex: ex, modelo: modelo, root: root, effort: "medium", avance: avance}, root, ""}, pctx, pedido)
		return err
	})
	if err != nil {
		return err
	}
	if len(bs) == 0 {
		return errors.New(idioma.T("el planificador no propuso tareas"))
	}
	if motivo := planDemasiado(bs); motivo != "" {
		return errors.New(motivo)
	}
	sanearAlcance(bs, zonas, patrones, pctx.Ocupados)
	sanearSkills(bs, pctx.Skills)
	if pctx.PruebasPropias {
		ampliarPruebasPropias(bs)
	}
	dir := config.TasksDir(root)
	ids, err := idsCorrelativos(dir, len(bs))
	if err != nil {
		return err
	}
	traducirDependencias(bs, ids, idsPrevios(dir))
	var cubre []string
	for _, r := range d.nuevos {
		cubre = append(cubre, r.ID)
	}
	for _, c := range d.cambiados {
		cubre = append(cubre, c.ahora.ID)
	}
	intentos := s.Limites.Intentos
	if intentos < 1 {
		intentos = task.DefaultLimiteIntentos
	}
	for i, b := range bs {
		peso := task.NormalizarPeso(b.Peso)
		// igual que en el esqueleto: la interfaz la hace el modelo pesado
		if skills.TocaUI(b.TocarSolo) {
			peso = "pesada"
		}
		if len(b.Cubre) == 0 {
			b.Cubre = cubre
		}
		s.Tasks = append(s.Tasks, task.Task{
			Version: task.Version, ID: ids[i], Titulo: b.Titulo, Porque: b.Porque,
			ListoCuando: b.ListoCuando, TocarSolo: b.TocarSolo, NoTocar: b.NoTocar,
			DependeDe: b.DependeDe, Expone: b.Expone, Usa: b.Usa, Riesgos: b.Riesgos,
			Peso: peso, Agente: b.Agente, Skills: b.Skills, Cubre: b.Cubre, Notas: b.Como,
			LimiteIntentos: intentos, LimiteLineas: plan.AcotarLimiteLineas(b.LimiteLineas, task.DefaultLimiteLineas),
		})
	}
	out.Line(idioma.T("· cambio chico sin arquitecto · %d tareas · %s"), len(bs), strings.Join(ids, ", "))
	return nil
}

// req es un requerimiento con su id.
type req struct{ ID, Texto string }

func reqsDe(textos, ids []string) []req {
	ids = spec.Spec{Requirements: textos, RequirementIDs: ids}.IDs()
	out := make([]req, len(textos))
	for i, t := range textos {
		out[i] = req{ID: ids[i], Texto: t}
	}
	return out
}

type cambio struct{ antes, ahora req }

type delta struct {
	nuevos, hechos, retirados []req
	cambiados                 []cambio
}

// deltaRequirements separa el spec actual contra el último planeado, por
// id: nuevos, los que ya estaban igual, los que cambiaron de texto con
// el mismo id (id explícito en el spec) y los que se quitaron. Sin plan
// previo, todo es nuevo.
func deltaRequirements(previos, actuales []req) delta {
	var d delta
	antes := map[string]req{}
	for _, r := range previos {
		antes[r.ID] = r
	}
	ahora := map[string]bool{}
	for _, r := range actuales {
		ahora[r.ID] = true
		p, ok := antes[r.ID]
		switch {
		case !ok:
			d.nuevos = append(d.nuevos, r)
		case p.Texto != r.Texto:
			d.cambiados = append(d.cambiados, cambio{antes: p, ahora: r})
		default:
			d.hechos = append(d.hechos, r)
		}
	}
	for _, r := range previos {
		if !ahora[r.ID] {
			d.retirados = append(d.retirados, r)
		}
	}
	return d
}

// cubiertoPor dice qué tareas implementaron un requerimiento y qué
// archivos tocaron: es por donde el arquitecto empieza a cambiarlo o
// quitarlo, sin adivinar en todo el repo.
func cubiertoPor(tareas []task.Task, id string) string {
	var b strings.Builder
	for _, t := range tareas {
		for _, c := range t.Cubre {
			if c == id {
				fmt.Fprintf(&b, "  lo implementó %s «%s» en %s\n", t.ID, t.Titulo, strings.Join(t.TocarSolo, ", "))
			}
		}
	}
	return b.String()
}

// completarTarea rellena los campos vacíos de t con los del borrador.
func completarTarea(t task.Task, b plan.Borrador, ids []string, defLineas int, agenteSpec string) task.Task {
	if strings.TrimSpace(t.ListoCuando) == "" {
		t.ListoCuando = b.ListoCuando
	}
	if len(t.TocarSolo) == 0 {
		t.TocarSolo = b.TocarSolo
	}
	if len(t.NoTocar) == 0 {
		t.NoTocar = b.NoTocar
	}
	if len(t.DependeDe) == 0 {
		t.DependeDe = dependenciasDelModelo(b.DependeDe, ids, nil)
	}
	if len(t.Expone) == 0 {
		t.Expone = b.Expone
	}
	if len(t.Usa) == 0 {
		t.Usa = b.Usa
	}
	if t.Porque == "" {
		t.Porque = b.Porque
	}
	if t.Riesgos == "" {
		t.Riesgos = b.Riesgos
	}
	if t.Peso == "" {
		t.Peso = b.Peso
	}
	// el agente por defecto del spec es una decisión del humano
	if t.Agente == "" && agenteSpec == "" {
		t.Agente = b.Agente
	}
	if t.Skills == nil {
		t.Skills = b.Skills
	}
	if t.Notas == "" {
		t.Notas = b.Como
	} else if b.Como != "" && b.Como != t.Notas {
		t.Notas += "\n\n" + b.Como
	}
	// El límite del contrato o del spec lo decide el humano.
	if t.LimiteLineas == 0 {
		t.LimiteLineas = plan.AcotarLimiteLineas(b.LimiteLineas, defLineas)
	}
	return t
}

// dependenciasDelModelo acepta tal cual los ids de la lista y los de
// tareas previas y, si el modelo numeró por su cuenta ("T-001" sin estar
// en ninguna), lo lee como posición.
func dependenciasDelModelo(deps, ids []string, previas map[string]bool) []string {
	enLista := make(map[string]bool, len(ids))
	for _, id := range ids {
		enLista[id] = true
	}
	var out []string
	for _, d := range deps {
		// "2" con un plan que arranca en T-002 es el id, no la segunda
		// tarea: el prompt dice desde qué id numera. Leído como posición
		// armaba ciclos (2 → T-003)
		if n, err := strconv.Atoi(strings.TrimSpace(d)); err == nil && enLista[fmt.Sprintf("T-%03d", n)] {
			d = fmt.Sprintf("T-%03d", n)
		}
		if !enLista[d] && !previas[d] {
			d = task.DependenciasPorPosicion([]string{d}, ids)[0]
		}
		out = append(out, d)
	}
	return out
}

func textoAceptacion(a spec.Acceptance) string {
	if a.Command == "" {
		return a.Criterion
	}
	return a.Criterion + " · comando: " + a.Command
}

// deltaDeclarado lista solo lo que cambió en reglas, aceptación y
// restricciones desde el último plan: lo demás ya está construido.
func deltaDeclarado(d spec.Delta) string {
	var b strings.Builder
	for _, g := range []struct{ clase, titulo string }{
		{spec.ClaseRegla, "reglas"},
		{spec.ClaseAceptacion, "aceptación global"},
		{spec.ClaseRestriccion, "no tocar"},
	} {
		x := d.De(g.clase)
		for _, c := range x.Agregado {
			fmt.Fprintf(&b, "Nueva en %s: %s\n", g.titulo, c.Ahora)
		}
		for _, c := range x.Modificado {
			fmt.Fprintf(&b, "Cambió en %s: antes «%s», ahora «%s»\n", g.titulo, c.Antes, c.Ahora)
		}
		for _, c := range x.Eliminado {
			fmt.Fprintf(&b, "Ya no está en %s: %s\n", g.titulo, c.Antes)
		}
	}
	if b.Len() > 0 {
		return "Cambios en lo declarado (solo ajusta los módulos que esto afecta):\n" + b.String()
	}
	return ""
}
