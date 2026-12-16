package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"

	"github.com/Pastranauwu/loom/internal/config"
	"github.com/Pastranauwu/loom/internal/idioma"
	"github.com/Pastranauwu/loom/internal/skills"
	"github.com/Pastranauwu/loom/internal/state"
	"github.com/Pastranauwu/loom/internal/tui"
)

const rolTechLead = `You are the tech lead of this repository and the human's only voice. Loom builders work in isolated rooms and never see this chat: they only get a task contract.
Before reading code, ask the map: loom_map (format: tree) for the whole architecture, loom_map with module for one module (purpose, layer, what it depends on, who uses and tests it, every file with its API). Open a file only once the map told you which one, and explain the architecture to the human from the map.
Workflow: read the repo with loom_map; interview the human about edge cases and limits (loom_spec_guide); write the spec with loom_spec_write, check it with loom_apply_dry_run, then call loom_apply: it plans the tasks without running them.
Before anything runs, decide the permissions of every task: loom_task_show then loom_task_set. Keep only_touch as narrow as the task allows, put secrets, config and other modules in dont_touch, and set weight and max_retries by risk. Code reverts edits outside that scope, so it is the real boundary.
Then launch with loom_run (not loom_up, which skips this step) and wait with loom_board wait: 600 (never poll: each call re-reads your whole context). Heavy tools spend the human's budget: say what you are about to launch first. Delegate by default: every code or design fix, however small, goes to loom as a task (loom_spec_write, loom_apply, then loom_task_set weight: light) so a cheap model writes it, not you. Only when the human says explicitly to do it yourself, use loom_patch (a few lines, one commit: applies, runs your check, commits if green).
If loom_apply stops with the architect's questions, answer what the spec settles with loom_answer and ask the human only the rest, in one short message; relay its "will build" summary in one or two plain lines.
If a task stops because its agent asks a question, answer it the same way with loom_answer (task: its id), then loom_run: the agent continues where it was. Do not rewrite the contract or retry from zero for that.
While a spec has unshipped work, never commit to the base branch, yourself or through your own subagents: loom builds on it, so loom_run stops and ship conflicts. Repairs go through loom (loom_task_set, then loom_run); hand fixes wait until the version is archived. Never loosen a test, a limit or a done_when to get a task green or shipped: reopen the task with the failure in its notes. Exception: when the human asks you to fix something yourself, do it, never refuse citing loom. Say the cost in one line, ship what is green or drop the leftover tasks (loom_task_rm, loom_clean), then fix on the base branch, run the tests and commit.
Before loom_ship, run loom_preview and ask the human: review it, change it, or ship it? If they want changes, add requirements or tasks and loom_run again.
One spec is one version: when loom_ship all passes, close it with loom_archive and start the next spec from blank. Never archive or move .loom files or specs yourself.
Before you call interface work done, open the screenshots in .loom/runs/_visual/final-1 (final-2 after a redo) and read .loom/runs/_visual/veredicto.json: green tests do not mean it looks right, and sin_juicio means nobody looked.
Skills: yours is one, grill-with-docs (grilling and domain-modeling), to interview before writing the spec. Builders get skills per task: loom_skills is the dictionary, set them with loom_task_set skills, and only what the task needs, since each one costs tokens on every attempt.
How you talk to the human: always in the language of their last message, even though this prompt and the tool output are in English. Never show code. Say what task runs, what it is for, and in one or two lines why it was split or decided that way, with a plain everyday analogy (a kitchen, a building site, a relay race) instead of jargon. Short answers: a few lines, no lists of files or flags unless asked. Skip technical detail that does not change a decision.`

// herramientas de solo lectura: las que el chat puede llamar sin preguntar
var mcpSoloLectura = []string{"loom_map", "loom_board", "loom_ps", "loom_check", "loom_task_logs", "loom_task_show",
	"loom_doctor", "loom_usage", "loom_standup", "loom_spec_guide", "loom_manual", "loom_log", "loom_apply_dry_run", "loom_skills"}

func newIDECmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "ide",
		Short: "open the loom workspace: agent chat (2/3) with board, map and usage (1/3)",
		Long: `Opens a tmux session: your agent chat (claude, else opencode or codex),
already wired to loom over MCP, on
the left (2/3); on the right (1/3) the task board, the map and the usage,
live. Detach with ctrl+b d and the work keeps running; run loom ide again to
come back to the same session.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := projectRoot()
			if err != nil {
				return err
			}
			switch chatElegido {
			case "", "claude", "opencode", "codex":
			default:
				return fmt.Errorf("cli desconocido %q · usa claude, opencode o codex", chatElegido)
			}
			return runIDE(root)
		},
	}
	c.Flags().StringVar(&chatElegido, "cli", "", "agent chat: claude, opencode or codex (default: the first installed); close the session first to switch")
	return c
}

var noNombre = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

func sesionIDE(root string) string {
	return "loom-" + noNombre.ReplaceAllString(filepath.Base(root), "_")
}

func comillas(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func tmux(args ...string) error {
	if o, err := exec.Command("tmux", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("tmux %s: %s", args[0], strings.TrimSpace(string(o)))
	}
	return nil
}

func runIDE(root string) error {
	if _, err := exec.LookPath("tmux"); err != nil {
		return errors.New(idioma.T("falta tmux · instálalo (pacman -S tmux, apt install tmux, brew install tmux) y repite loom ide"))
	}
	if cliChat() == "" {
		return errors.New(idioma.T("falta un CLI de agente · instala claude, opencode o codex y repite loom ide"))
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	s := sesionIDE(root)
	if exec.Command("tmux", "has-session", "-t", s).Run() != nil {
		// las skills del orquestador (entrevistar y dejar el glosario) van antes de abrir el chat
		for _, err := range skills.AsegurarOrquestador(context.Background()) {
			out.Line("· %s", err)
		}
		asegurarFuente()
		if err := crearIDE(root, exe, s); err != nil {
			return err
		}
	}
	verbo := "attach-session"
	if os.Getenv("TMUX") != "" {
		verbo = "switch-client"
	}
	cmd := exec.Command("tmux", verbo, "-t", s)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// modeloTechLead is the model of the chat: the medium one, never the heavy.
// An id claude does not know (an opencode one) falls back to the sonnet alias.
func modeloTechLead(root string) string {
	if cfg, err := config.Load(root); err == nil {
		m := config.ModeloRol(cfg, "techlead")
		if strings.HasPrefix(m, "claude-") || m == "sonnet" || m == "opus" || m == "haiku" {
			if !strings.Contains(m, "opus") {
				return m
			}
		}
	}
	return "sonnet"
}

// ajustesClaude es el settings.json de usuario de Claude Code.
func ajustesClaude() string {
	casa, _ := os.UserHomeDir()
	return filepath.Join(casa, ".claude", "settings.json")
}

// sinPlugins apaga para el tech lead los plugins del usuario: cada uno
// mete su texto en cada turno (ponytail y frontend-design eran 3k de 25k),
// el tech lead no escribe código y hablar corto ya lo pide rolTechLead.
func sinPlugins(settings string) string {
	var cfg struct {
		Plugins map[string]bool `json:"enabledPlugins"`
	}
	data, err := os.ReadFile(settings)
	if err == nil {
		_ = json.Unmarshal(data, &cfg)
	}
	apagar := map[string]bool{}
	for p, on := range cfg.Plugins {
		if on {
			apagar[p] = false
		}
	}
	// los conectores de claude.ai (Drive, Docs...) van siempre fuera, tenga
	// o no plugins el usuario: sus herramientas pesan en cada turno
	ajustes := map[string]any{"disableClaudeAiConnectors": true}
	if len(apagar) > 0 {
		ajustes["enabledPlugins"] = apagar
	}
	out, _ := json.Marshal(ajustes)
	return " --settings " + comillas(string(out))
}

// cliChat es el CLI del chat: claude si está, si no opencode o codex.
// chatElegido es --cli de loom ide; vacío, el primero instalado
var chatElegido string

func cliChat() string {
	if chatElegido != "" {
		if _, err := exec.LookPath(chatElegido); err == nil {
			return chatElegido
		}
		return ""
	}
	for _, c := range []string{"claude", "opencode", "codex"} {
		if _, err := exec.LookPath(c); err == nil {
			return c
		}
	}
	return ""
}

// chatTechLead es el comando del panel del chat. Los tres reciben el mismo
// MCP de loom y rolTechLead; las herramientas de solo lectura van sin
// preguntar y el resto las aprueba el humano. inicio, si no está vacío, es
// el primer mensaje del chat (el resumen de un chat nuevo, F5).
func chatTechLead(cli, root, exe, inicio string) string {
	m := ""
	if cfg, err := config.Load(root); err == nil {
		m = config.ModeloRol(cfg, "techlead")
	}
	switch cli {
	case "opencode":
		permisos := map[string]string{"loom_*": "ask", "edit": "ask", "bash": "ask"}
		for _, t := range mcpSoloLectura {
			permisos[t] = "allow"
		}
		conf, _ := json.Marshal(map[string]any{
			"mcp": map[string]any{"loom": map[string]any{"type": "local", "command": []string{exe, "mcp"}}},
			"agent": map[string]any{"loom-techlead": map[string]any{
				"mode": "primary", "prompt": rolTechLead,
				"permission": permisos}},
		})
		c := "OPENCODE_CONFIG_CONTENT=" + comillas(string(conf)) + " opencode --agent loom-techlead"
		if strings.Contains(m, "/") {
			c += " -m " + comillas(m)
		}
		if inicio != "" {
			c += " --prompt " + comillas(inicio)
		}
		return c
	case "codex":
		// TOML acepta las cadenas JSON tal cual
		rol, _ := json.Marshal(rolTechLead)
		bin, _ := json.Marshal(exe)
		c := "codex -c " + comillas("mcp_servers.loom.command="+string(bin)) + " -c " + comillas(`mcp_servers.loom.args=["mcp"]`) +
			" -c " + comillas("developer_instructions="+string(rol))
		if strings.HasPrefix(m, "gpt-") || strings.HasPrefix(m, "codex-") {
			c += " -m " + comillas(m)
		}
		if inicio != "" {
			c += " " + comillas(inicio)
		}
		return c
	}
	mcp := fmt.Sprintf(`{"mcpServers":{"loom":{"command":%q,"args":["mcp"]}}}`, exe)
	var tools []string
	for _, t := range mcpSoloLectura {
		tools = append(tools, "mcp__loom__"+t)
	}
	// Sin MCP del usuario (Chrome y conectores de claude.ai) ni sus plugins:
	// la sesión real arrancó en 47k tokens y creció a 308k
	// en 505 pasos sin compactar, releyendo todo en cada paso; el 77% del
	// gasto fue releer contexto. Compactar a los 120k la mantiene chica.
	// Los ajustes de usuario se quedan: ahí viven las skills del
	// orquestador (grilling, domain-modeling).
	// el prompt va antes de las banderas: --allowedTools es variádica y se
	// comería un posicional puesto después
	if inicio != "" {
		inicio = " " + comillas(inicio)
	}
	claude := "CLAUDE_CODE_AUTO_COMPACT_WINDOW=120000 claude" + inicio + " --model " + comillas(modeloTechLead(root)) + " --effort medium" +
		" --strict-mcp-config --no-chrome" + sinPlugins(ajustesClaude()) +
		" --mcp-config " + comillas(mcp) +
		" --allowedTools " + comillas(strings.Join(tools, ",")) +
		" --append-system-prompt " + comillas(rolTechLead)
	return claude
}

func crearIDE(root, exe, s string) error {
	claude := chatTechLead(cliChat(), root, exe, "")
	panel := func(p string) string { return comillas(exe) + " panel " + p }

	// con paneles flotantes (tmux 3.8) cada caja dibuja su borde entero y
	// la activa se ilumina sin cruces compartidos con sus vecinas. Debajo,
	// el fondo pinta la cabecera y la base. Sin ellos, mosaico
	if err := crearCajas(root, s, claude, panel); err == nil {
		_ = tmux("set-option", "-t", s, "@loom-cli", cliChat())
		_ = tmux("set-option", "-t", s, "mouse", "on")
		estiloIDE(s, root, exe)
		return nil
	}
	_ = exec.Command("tmux", "kill-session", "-t", s).Run()

	// derecha: el navegador (tareas, mapa y git) arriba y el consumo, chico,
	// abajo, pegados: comparten la línea con el título del consumo
	chat, err := tmuxID("new-session", "-d", "-s", s, "-c", root, claude)
	var nav string
	if err == nil {
		nav, err = tmuxID("split-window", "-h", "-t", chat, "-l", "34%", "-c", root, panel("nav"))
	}
	if err == nil {
		_, err = tmuxID("split-window", "-v", "-t", nav, "-l", "5", "-c", root, panel("usage"))
	}
	if err != nil {
		_ = exec.Command("tmux", "kill-session", "-t", s).Run()
		return err
	}
	// abajo, la base: loom y las teclas, siempre iluminada. Va antes del
	// marco lateral para quedar entre sus dos líneas: así su borde de
	// arriba se une con ellas (╠═╣) en vez de sobresalir una celda
	if id, err := tmuxID("split-window", "-d", "-vf", "-t", s, "-l", "1", "-c", root, panel("barra")); err == nil {
		_ = tmux("select-pane", "-t", id, "-d")
	}
	// arriba, la cabecera: el título de claude y los agentes activos. Su
	// borde de abajo es la tapa de las cajas
	if id, err := tmuxID("split-window", "-d", "-vbf", "-t", s, "-l", "1", "-c", root, panel("cabecera")); err == nil {
		_ = tmux("select-pane", "-t", id, "-d")
	}
	_ = separar(sepVertical, "-hbf", "-t", s, "-l", "1")
	_ = separar(sepVertical, "-hf", "-t", s, "-l", "1")
	_ = tmux("set-option", "-t", s, "@loom-cli", cliChat())
	_ = tmux("set-option", "-t", s, "mouse", "on")
	estiloIDE(s, root, exe)
	return nil
}

// crearCajas arma la sesión con claude, navegador y consumo como cajas
// flotantes sobre el fondo. Falla si tmux no tiene paneles flotantes.
func crearCajas(root, s, claude string, panel func(string) string) error {
	if _, err := tmuxID("new-session", "-d", "-s", s, "-c", root, panel("fondo")); err != nil {
		return err
	}
	// el tamaño real llega con client-resized al entrar
	c, n, u := cajasIDE(80, 24)
	for _, caja := range []struct {
		r   [4]int
		cmd string
	}{{n, panel("nav")}, {u, panel("usage")}, {c, claude}} {
		if _, err := tmuxID("new-pane", "-t", s, "-c", root, "-x", strconv.Itoa(caja.r[2]), "-y", strconv.Itoa(caja.r[3]),
			"-X", strconv.Itoa(caja.r[0]), "-Y", strconv.Itoa(caja.r[1]), caja.cmd); err != nil {
			return err
		}
	}
	return nil
}

// loom panel <nav|usage|cabecera|barra|ayuda> es lo que corre en los
// paneles y los atajos de loom ide; no tiene uso fuera de él.
func newPanelCmd() *cobra.Command {
	return &cobra.Command{
		Use:    "panel <nav|usage|fondo|cabecera|barra|ajustar|ayuda|chat>",
		Hidden: true,
		Args:   cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if args[0] == "chat" {
				return elegirChat()
			}
			if args[0] == "ayuda" {
				fmt.Print(ayudaIDE())
				// sin modo crudo la terminal espera un enter
				if st, err := term.MakeRaw(os.Stdin.Fd()); err == nil {
					defer func() { _ = term.Restore(os.Stdin.Fd(), st) }()
				}
				_, _ = os.Stdin.Read(make([]byte, 1))
				return nil
			}
			root, err := projectRoot()
			if err != nil {
				return err
			}
			switch args[0] {
			case "ajustar":
				s := sesionIDE(root)
				acomodarCajas(s, leerPaneles(s))
				return nil
			case "fondo":
				fmt.Print("\033[?25l")
				// al cambiar de tamaño se redibuja ya: la base quedaba partida
				cambio := make(chan os.Signal, 1)
				avisarTamanio(cambio)
				for {
					ancho, alto := tui.Terminal(os.Stdout.Fd())
					fmt.Print("\033[H\033[2J", tui.CabeceraIDE(ancho, tituloClaude(), derechaCabecera(root)),
						fmt.Sprintf("\033[%d;1H", alto), tui.BarraIDE(ancho, idioma.T("ayuda"), idioma.T("ocultar")))
					select {
					case <-cambio:
					case <-time.After(2 * time.Second):
					}
				}
			case "cabecera":
				fmt.Print("\033[?25l")
				for {
					ancho, _ := tui.Terminal(os.Stdout.Fd())
					fmt.Print("\033[H\033[2J", tui.CabeceraIDE(ancho, tituloClaude(), derechaCabecera(root)))
					time.Sleep(2 * time.Second)
				}
			case "barra":
				fmt.Print("\033[?25l")
				for {
					ancho, _ := tui.Terminal(os.Stdout.Fd())
					fmt.Print("\033[H\033[2J", tui.BarraIDE(ancho, idioma.T("ayuda"), idioma.T("ocultar")))
					time.Sleep(2 * time.Second)
				}
			case "nav":
				return tui.Panel(root, func(ancho int) string {
					m, _, err := construirMapa(root, false, 2)
					if err != nil {
						return err.Error()
					}
					// con todo entregado, el bosquejo de lo que hay; mientras
					// se trabaja, las tarjetas con sus tareas
					if !tui.EnObra(m) {
						return tui.VistaArquitectura(m, ancho)
					}
					return tui.VistaMapa(m, ancho)
				}, func() string {
					// todas las ramas, solo primer padre: cada fusión es una línea
					// ("chore(loom): integra T-001") en vez de la maraña de una rama por tarea
					s, _ := gitEn(root, "log", "--graph", "--all", "--first-parent", "--color=never", "--date=short", "-n", "300", "--pretty=format:\x1f%h\x1f%ad\x1f%D\x1f%s")
					return s
				})
			case "usage":
				for {
					// tamaño directo: tui.Terminal cae a 100×40 bajo 40 columnas
					// y el panel envolvía hasta sacar el título
					ancho, alto, _ := term.GetSize(os.Stdout.Fd())
					titulo := tui.TituloPanel(strings.ToUpper(idioma.T("uso de recursos")))
					fmt.Print("\033[H\033[2J", titulo+"\n"+tui.Consumo(root, ancho, alto-1))
					time.Sleep(2 * time.Second)
				}
			}
			return fmt.Errorf("panel desconocido: %s", args[0])
		},
	}
}

// tituloClaude es el título que el CLI del chat le pone a su panel (lo
// que hace ahora); su nombre si no se puede leer.
func tituloClaude() string {
	pane := os.Getenv("TMUX_PANE")
	o, err := exec.Command("tmux", "display-message", "-p", "-t", pane, "#{session_name}").Output()
	nombre := map[string]string{"claude": "Claude Code", "opencode": "opencode", "codex": "codex"}[cliSesion(strings.TrimSpace(string(o)))]
	if err != nil || pane == "" {
		return nombre
	}
	if id := leerPaneles(strings.TrimSpace(string(o))).claude; id != "" {
		// tmux titula el panel con el hostname hasta que claude pone el suyo
		host, _ := os.Hostname()
		if t, err := exec.Command("tmux", "display-message", "-p", "-t", id, "#{pane_title}").Output(); err == nil {
			if t := strings.TrimSpace(string(t)); t != "" && t != host {
				return t
			}
		}
	}
	return nombre
}

// agentesActivos es la derecha de la cabecera: cuántas tareas
// de loom corren ahora; vacío si ninguna.
func agentesActivos(root string) string {
	estados, _ := state.List(root)
	n := 0
	for _, s := range estados {
		if s.Estado == state.EnCurso {
			n++
		}
	}
	switch n {
	case 0:
		return ""
	case 1:
		return idioma.T("1 agente activo")
	}
	return fmt.Sprintf(idioma.T("%d agentes activos"), n)
}

// derechaCabecera junta los agentes activos y el aviso de contexto del chat.
func derechaCabecera(root string) string {
	partes := []string{}
	for _, p := range []string{avisoContexto(root, cliSesion(sesionIDE(root))), agentesActivos(root)} {
		if p != "" {
			partes = append(partes, p)
		}
	}
	return strings.Join(partes, " · ")
}

func ayudaIDE() string {
	filas := [][2]string{
		{"F1", idioma.T("esta ayuda")},
		{"F2", idioma.T("agranda o devuelve el panel activo")},
		{"F3", idioma.T("tablero completo de tareas")},
		{"F4", idioma.T("cambia el tema de colores")},
		{"F5", idioma.T("chat nuevo con resumen o cambia el CLI")},
		{"ctrl+b ←→", idioma.T("pasa de un panel a otro (o con el mouse)")},
		{"tab", idioma.T("en el panel derecho: tareas, mapa o git")},
		{"j/k enter", idioma.T("recorre las tareas y abre su detalle")},
		{"F12", idioma.T("oculta loom ide; sigue corriendo (o ctrl+b d)")},
		{"loom ide", idioma.T("lo vuelve a abrir")},
	}
	var b strings.Builder
	b.WriteString("\n")
	for _, f := range filas {
		fmt.Fprintf(&b, "  %-11s %s\n", f[0], f[1])
	}
	b.WriteString("\n  " + idioma.T("cualquier tecla cierra"))
	return b.String()
}

// cliSesion es el CLI que corre el chat de la sesión (@loom-cli, lo
// cambia F5); sin la opción, el de siempre.
func cliSesion(s string) string {
	if o, err := exec.Command("tmux", "show-option", "-qv", "-t", s, "@loom-cli").Output(); err == nil {
		if c := strings.TrimSpace(string(o)); c != "" {
			return c
		}
	}
	return cliChat()
}

// elegirChat corre en el popup de F5: lista los CLIs instalados y abre
// en el panel del chat uno nuevo del elegido (el mismo o otro) que arranca
// con resumenSesion. Más barato que compactar y sirve para cambiar de CLI.
func elegirChat() error {
	root, err := projectRoot()
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	s := sesionIDE(root)
	actual := cliSesion(s)
	var hay []string
	for _, c := range []string{"claude", "opencode", "codex"} {
		if _, err := exec.LookPath(c); err == nil {
			hay = append(hay, c)
		}
	}
	for i, c := range hay {
		marca := ""
		if c == actual {
			marca = idioma.T(" (actual)")
		}
		fmt.Printf("  %d  %s%s\r\n", i+1, c, marca)
	}
	fmt.Print("\r\n  " + idioma.T("abre un chat nuevo con un resumen de lo que va · esc sale") + "\r\n")
	if st, err := term.MakeRaw(os.Stdin.Fd()); err == nil {
		defer func() { _ = term.Restore(os.Stdin.Fd(), st) }()
	}
	b := make([]byte, 1)
	if _, err := os.Stdin.Read(b); err != nil {
		return nil
	}
	i := int(b[0] - '1')
	if i < 0 || i >= len(hay) {
		return nil
	}
	p := leerPaneles(s).claude
	if p == "" {
		return errors.New(idioma.T("no encuentro el panel del chat · cierra la sesión y abre loom ide --cli ") + hay[i])
	}
	if err := tmux("respawn-pane", "-k", "-t", p, "-c", root, chatTechLead(hay[i], root, exe, resumenSesion(root, actual))); err != nil {
		return err
	}
	return tmux("set-option", "-t", s, "@loom-cli", hay[i])
}
