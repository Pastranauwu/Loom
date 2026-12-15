package executor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Pastranauwu/loom/internal/idioma"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

// OpenCode wraps the opencode CLI (https://opencode.ai).
type OpenCode struct{}

// agenteOpenCode es el --agent de cada rol, definido en entornoOpenCode.
var agenteOpenCode = map[Rol]string{
	RolImplementador: "loom-implementador",
	RolTexto:         "loom-texto",
	RolPlanificador:  "loom-planificador",
	// ponytail: opencode no tiene un agente de solo lectura; el del
	// planificador lee y corre comandos. Uno propio si hace falta cerrarlo.
	RolVisual: "loom-planificador",
}

// entornoOpenCode trae los agentes de loom sin tocar la config del
// usuario (proveedores y credenciales siguen siendo los suyos). Medido
// con un "responde ok": el agente por defecto arranca con 10,3k tokens,
// el implementador con 5,8k y el de texto con 2,1k. Las skills del
// usuario (~/.config/opencode/skills, token-saver-caveman incluida)
// viajan en la descripción de la herramienta skill: apagarla las saca;
// las variables DISABLE cubren las de .claude y las externas.
//
// opencode topa la salida en min(limit.output del modelo, 32000). Un
// modelo que razona (deepseek-v4-flash, 384k de salida real) gastó los
// 32000 pensando el plan y cortó con finish "length" sin escribir el
// JSON. El min con el límite del modelo mantiene válido el tope alto.
var entornoOpenCode = []string{
	`OPENCODE_CONFIG_CONTENT={"agent":{` +
		`"loom-implementador":{"mode":"primary","tools":{"webfetch":false,"task":false,"todowrite":false,"todoread":false,"skill":false}},` +
		`"loom-texto":{"mode":"primary","tools":{"*":false}},` +
		`"loom-planificador":{"mode":"primary","tools":{"*":false,"read":true,"bash":true}}}}`,
	"OPENCODE_DISABLE_CLAUDE_CODE_SKILLS=1",
	"OPENCODE_DISABLE_EXTERNAL_SKILLS=1",
	"OPENCODE_EXPERIMENTAL_OUTPUT_TOKEN_MAX=128000",
}

func (OpenCode) Name() string { return "opencode" }

func (OpenCode) Available() error {
	bin, err := findBinary("opencode")
	if err != nil {
		return err
	}
	if out, err := exec.Command(bin, "--version").Output(); err != nil || len(strings.TrimSpace(string(out))) == 0 {
		return errors.New(idioma.T("opencode no responde a --version · verifica la instalación"))
	}
	return nil
}

// Models devuelve el catálogo real de `opencode models`, en el formato
// provider/model que el CLI exige. Sin esto loom inventaba ids como
// "glm-5.2" que el servidor rechaza: cada invocación moría en dos
// segundos sin gastar un token y sin dejar rastro.
func (OpenCode) Models(ctx context.Context) ([]string, error) {
	return modelosDeCLI(ctx, "opencode", "models")
}

type infoModeloOpenCode struct {
	Contexto  int
	Variantes map[string]bool
}

var (
	catalogoOpenCodeMu    sync.Mutex
	catalogoOpenCodeCache = map[string]map[string]infoModeloOpenCode{}
)

// catalogoModelosOpenCode lee y cachea una vez por ruta de binario la salida
// de `opencode models --verbose` (ventanas de contexto y variantes de
// esfuerzo). Compartir el cache evita invocar `models --verbose` de nuevo al
// resolver `--variant`.
func catalogoModelosOpenCode(ctx context.Context, tope time.Duration) map[string]infoModeloOpenCode {
	bin, err := findBinary("opencode")
	if err != nil {
		return nil
	}
	catalogoOpenCodeMu.Lock()
	if cat, ok := catalogoOpenCodeCache[bin]; ok {
		catalogoOpenCodeMu.Unlock()
		return cat
	}
	catalogoOpenCodeMu.Unlock()

	cctx := ctx
	if cctx == nil {
		cctx = context.Background()
	}
	lim := 5 * time.Second
	if tope > 0 && tope < lim {
		lim = tope
	}
	cctx, cancel := context.WithTimeout(cctx, lim)
	defer cancel()

	out, err := exec.CommandContext(cctx, bin, "models", "--verbose").Output()
	if err != nil {
		return nil
	}
	cat := parseOpenCodeModelos(string(out))
	catalogoOpenCodeMu.Lock()
	catalogoOpenCodeCache[bin] = cat
	catalogoOpenCodeMu.Unlock()
	return cat
}

// Ventanas lee la ventana de contexto real de cada modelo desde
// `opencode models --verbose`. La salida es la id "provider/model" en una
// línea y, debajo, un objeto JSON con "limit": {"context": N}. Sin esto
// loom medía todos los modelos contra la tabla de 200k y sobreestimaba
// los chicos (32k–128k), así que puedeReanudar continuaba sesiones que el
// proveedor ya no sostiene.
//
// Degrada en abierto: si el CLI no responde o cambia el formato, el mapa
// queda vacío y SubVentana cae a la tabla. Es información para decidir,
// no un oráculo que deba frenar la corrida.
func (OpenCode) Ventanas(ctx context.Context) map[string]int {
	cat := catalogoModelosOpenCode(ctx, 0)
	if len(cat) == 0 {
		return nil
	}
	ventanas := make(map[string]int, len(cat))
	for id, info := range cat {
		if info.Contexto > 0 {
			ventanas[id] = info.Contexto
		}
	}
	return ventanas
}

func parseOpenCodeVentanas(salida string) map[string]int {
	cat := parseOpenCodeModelos(salida)
	ventanas := make(map[string]int, len(cat))
	for id, info := range cat {
		if info.Contexto > 0 {
			ventanas[id] = info.Contexto
		}
	}
	return ventanas
}

// parseOpenCodeModelos recorre la salida de `models --verbose`: una id
// "provider/model" seguida de un objeto JSON. Extrae limit.context y las
// claves de variants de cada modelo, indexado por su id completo.
//
// El bloque se delimita contando llaves, no buscando una línea "{" o "}":
// los objetos anidados (limit, cost, capabilities) abren con su propia
// llave en la misma línea ("limit": {), y cortar en la primera "}" daba
// un JSON truncado y sin ventana.
func parseOpenCodeModelos(salida string) map[string]infoModeloOpenCode {
	modelos := map[string]infoModeloOpenCode{}
	var id string
	var buf strings.Builder
	profundidad := 0
	guardar := func() {
		if info, ok := infoDelJSON(buf.String()); ok {
			modelos[id] = info
		}
		id = ""
		buf.Reset()
	}
	for _, linea := range strings.Split(salida, "\n") {
		t := strings.TrimSpace(linea)
		if profundidad == 0 {
			if t == "" {
				continue
			}
			if strings.HasPrefix(t, "{") {
				buf.Reset()
				buf.WriteString(linea + "\n")
				profundidad += strings.Count(linea, "{") - strings.Count(linea, "}")
				if profundidad == 0 && id != "" {
					guardar()
				}
				continue
			}
			id = t
			continue
		}
		buf.WriteString(linea + "\n")
		profundidad += strings.Count(linea, "{") - strings.Count(linea, "}")
		if profundidad == 0 && id != "" {
			guardar()
		}
	}
	return modelos
}

func infoDelJSON(bloque string) (infoModeloOpenCode, bool) {
	var m struct {
		Limit struct {
			Context int `json:"context"`
		} `json:"limit"`
		Variants map[string]json.RawMessage `json:"variants"`
	}
	if json.Unmarshal([]byte(bloque), &m) != nil {
		return infoModeloOpenCode{}, false
	}
	var vars map[string]bool
	if len(m.Variants) > 0 {
		vars = make(map[string]bool, len(m.Variants))
		for k := range m.Variants {
			vars[k] = true
		}
	}
	if m.Limit.Context <= 0 && len(vars) == 0 {
		return infoModeloOpenCode{}, false
	}
	return infoModeloOpenCode{Contexto: m.Limit.Context, Variantes: vars}, true
}

// varianteOpenCode adapta el esfuerzo pedido a las variantes que el modelo
// declara en opencode. DeepSeek, por ejemplo, declara {low, high, max} sin
// medium: pasar --variant medium hacía que opencode lo ignorara y cayera al
// razonamiento máximo por defecto en cada turno. Si el catálogo no tiene datos
// del modelo, devuelve effort sin tocar.
func varianteOpenCode(ctx context.Context, tope time.Duration, model, effort string) string {
	if effort == "" || model == "" {
		return effort
	}
	cat := catalogoModelosOpenCode(ctx, tope)
	if len(cat) == 0 {
		return effort
	}
	info, ok := cat[model]
	if !ok {
		base := model
		if i := strings.LastIndex(model, "/"); i >= 0 {
			base = model[i+1:]
		}
		for id, v := range cat {
			ultimo := id
			if i := strings.LastIndex(id, "/"); i >= 0 {
				ultimo = id[i+1:]
			}
			if ultimo == base {
				info, ok = v, true
				break
			}
		}
	}
	if !ok || len(info.Variantes) == 0 {
		return effort
	}
	if info.Variantes[effort] {
		return effort
	}
	var suplentes []string
	switch effort {
	case "medium":
		suplentes = []string{"low", "minimal"}
	case "low":
		suplentes = []string{"minimal"}
	case "high":
		suplentes = []string{"max", "medium"}
	}
	for _, s := range suplentes {
		if info.Variantes[s] {
			return s
		}
	}
	return ""
}

func (e OpenCode) Run(ctx context.Context, req Request) (Result, error) {
	model := req.Model
	if strings.HasPrefix(model, "gemini-") {
		model = "google/" + model
	}
	args := []string{"run", req.Prompt, "--dir", req.RoomPath, "--format", "json", "--auto", "--agent", agenteOpenCode[req.Rol]}
	if model != "" {
		args = append(args, "--model", model)
	}
	// Sin --variant deepseek razona con su esfuerzo por defecto en cada
	// turno: medido con el prompt real del revisor en flash, low tardó
	// 32 s y 5k tokens razonando; sin variante, 96 s y 15k. Si el modelo
	// no define la variante pedida (deepseek no tiene medium), se adapta a
	// la más cercana inferior del catálogo para no caer al máximo.
	if variante := varianteOpenCode(ctx, req.Timeout, model, req.Effort); variante != "" {
		args = append(args, "--variant", variante)
	}
	if req.Sesion != "" {
		args = append(args, "--session", req.Sesion)
	}
	req.Env = append(append([]string(nil), req.Env...), entornoOpenCode...)
	req.avanceDe = avanceOpenCode(req.RoomPath)
	stdout, stderr, code, err := run(ctx, req, "opencode", args...)
	res := Result{Stdout: stdout, Stderr: stderr, ExitCode: code}
	res.FilesChanged, res.Text, res.Tokens = parseOpenCodeEvents(stdout)
	res.Sesion = sesionOpenCode(stdout)
	if msg := errorDeOpenCode(stdout); msg != "" {
		res.Stderr += msg + "\n"
		if err != nil {
			err = fmt.Errorf(idioma.T("opencode: %s"), msg)
		}
	}
	return res, err
}

// sesionOpenCode es el id de la conversación, que opencode repite en cada
// evento: con él una corrección o un reintento continúa (--session) en vez
// de releer el repo (un arquitecto sin sesión: 71, 42 y 53 turnos en tres
// vueltas del mismo plano).
var reSesionOpenCode = regexp.MustCompile(`"sessionID":"(ses_[A-Za-z0-9]+)"`)

func sesionOpenCode(stdout string) string {
	if m := reSesionOpenCode.FindStringSubmatch(stdout); m != nil {
		return m[1]
	}
	return ""
}

// errorDeOpenCode saca el error del proveedor que opencode reporta como
// evento en stdout (con --format json no escribe nada en stderr). Sin
// esto un 402 de saldo agotado llegaba al usuario como "exit status 1".
func errorDeOpenCode(stdout string) string {
	for _, line := range strings.Split(stdout, "\n") {
		var ev struct {
			Type  string `json:"type"`
			Error struct {
				Name string `json:"name"`
				Data struct {
					Message    string `json:"message"`
					StatusCode int    `json:"statusCode"`
				} `json:"data"`
			} `json:"error"`
		}
		if json.Unmarshal([]byte(strings.TrimSpace(line)), &ev) != nil || ev.Type != "error" {
			continue
		}
		msg := ev.Error.Data.Message
		if msg == "" {
			msg = ev.Error.Name
		}
		if ev.Error.Data.StatusCode != 0 {
			msg = fmt.Sprintf("%d %s", ev.Error.Data.StatusCode, msg)
		}
		return msg
	}
	return ""
}

// avanceOpenCode traduce los eventos de opencode a avances legibles: qué
// comando corre, qué archivo lee y cuánto escribió cada turno. Es lo que
// deja ver si el planificador trabaja sobre el repo o está alucinando.
func avanceOpenCode(dir string) func(string) string {
	turno := 0
	return func(linea string) string {
		var ev struct {
			Type string `json:"type"`
			Part struct {
				Tool   string `json:"tool"`
				Text   string `json:"text"`
				Reason string `json:"reason"`
				State  struct {
					Input map[string]any `json:"input"`
				} `json:"state"`
				Tokens struct {
					Output    int `json:"output"`
					Reasoning int `json:"reasoning"`
				} `json:"tokens"`
			} `json:"part"`
		}
		if json.Unmarshal([]byte(linea), &ev) != nil {
			return ""
		}
		switch ev.Type {
		case "tool_use":
			in := ev.Part.State.Input
			if c, ok := in["command"].(string); ok {
				return "$ " + recortar(c, 100)
			}
			if f, ok := in["filePath"].(string); ok {
				return "lee " + strings.TrimPrefix(strings.TrimPrefix(f, dir), "/")
			}
			return ev.Part.Tool
		case "text":
			t := strings.TrimSpace(ev.Part.Text)
			if strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[") || strings.HasPrefix(t, "```") {
				return fmt.Sprintf("respuesta escrita · %d caracteres", len(t))
			}
			return recortar(t, 100)
		case "step_finish":
			turno++
			msg := fmt.Sprintf("turno %d · %d tokens escritos", turno, ev.Part.Tokens.Output)
			if ev.Part.Tokens.Reasoning > 0 {
				msg += fmt.Sprintf(" · %d razonando", ev.Part.Tokens.Reasoning)
			}
			if ev.Part.Reason == "length" {
				msg += " · se agotó la salida"
			}
			return msg
		case "error":
			return "error · " + errorDeOpenCode(linea)
		}
		return ""
	}
}

// parseOpenCodeEvents walks the JSONL event stream best-effort:
// file paths from tool events, tokens from step finish events, and the
// assistant text from text parts.
func parseOpenCodeEvents(stdout string) ([]string, string, Usage) {
	seen := map[string]bool{}
	var files []string
	var usage Usage
	var textos []string

	// Split y no bufio.Scanner: leer una captura trae la imagen en base64
	// en una sola línea (1 MB o más); el scanner se cortaba ahí y perdía el
	// texto y los tokens de todo lo que venía después
	for _, line := range strings.Split(stdout, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] != '{' {
			continue
		}
		var event map[string]any
		if json.Unmarshal([]byte(line), &event) != nil {
			continue
		}
		collectPaths(event, "", 0, seen, &files)
		collectText(event, &textos)
		collectTokens(event, &usage)
	}
	return files, strings.Join(textos, "\n"), usage
}

// collectTokens suma el gasto de cada evento step_finish. opencode lo
// anida bajo "part", no en la raíz del evento: mirando solo la raíz el
// gasto salía siempre 0, lo que además hacía indistinguible una
// invocación que nunca llegó al modelo de una que sí trabajó.
//
// Cada step_finish es un turno: el primero da el contexto base.
//
// LastTurn es el tamaño del contexto del último turno, que opencode
// informa en tokens.total. Antes se calculaba como input+caché, pero en
// opencode input es solo el delta del turno: subestimaba el contexto y
// puedeReanudar creía que había espacio cuando la sesión ya estaba llena,
// así que --session recargaba una sesión al límite. Se prefiere total y,
// si no viene, se cae a la suma (que es lo que hacía el código antes).
func collectTokens(m map[string]any, usage *Usage) {
	if tokens, ok := m["tokens"].(map[string]any); ok {
		in, leida, escrita := intValue(tokens, "input"), 0, 0
		if cache, ok := tokens["cache"].(map[string]any); ok {
			leida, escrita = intValue(cache, "read"), intValue(cache, "write")
		}
		usage.Input += in
		usage.Output += intValue(tokens, "output") + intValue(tokens, "reasoning")
		usage.CacheRead += leida
		usage.CacheWrite += escrita
		usage.Turns++
		if c, ok := m["cost"].(float64); ok {
			usage.CostUSD += c
		}
		turno := in + leida + escrita
		if total := intValue(tokens, "total"); total > 0 {
			turno = total
		}
		if usage.Turns == 1 {
			usage.FirstTurn, usage.FirstTurnWrite = turno, escrita
		}
		usage.LastTurn = turno
		return
	}
	if part, ok := m["part"].(map[string]any); ok {
		collectTokens(part, usage)
	}
}

// collectText finds every "text" string field in the event, best-effort.
func collectText(m map[string]any, out *[]string) {
	if v, ok := m["text"].(string); ok && strings.TrimSpace(v) != "" {
		*out = append(*out, v)
	}
	for _, key := range []string{"part", "message", "state", "input"} {
		if nested, ok := m[key].(map[string]any); ok {
			collectText(nested, out)
		}
	}
}

// collectPaths finds file paths under well-known keys, one level deep.
func collectPaths(m map[string]any, _ string, depth int, seen map[string]bool, files *[]string) {
	if depth > 1 {
		return
	}
	for _, key := range []string{"path", "file", "filePath", "filename"} {
		if v, ok := m[key].(string); ok && looksLikePath(v) && !seen[v] {
			seen[v] = true
			*files = append(*files, v)
		}
	}
	for _, key := range []string{"part", "tool", "state", "input"} {
		if nested, ok := m[key].(map[string]any); ok {
			collectPaths(nested, key, depth+1, seen, files)
		}
	}
}

func looksLikePath(s string) bool {
	return strings.Contains(s, "/") || strings.Contains(s, ".")
}

func intValue(m map[string]any, key string) int {
	switch v := m[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	}
	return 0
}
