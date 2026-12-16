package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/Pastranauwu/loom/internal/config"
	"github.com/Pastranauwu/loom/internal/mcp"
	"github.com/Pastranauwu/loom/internal/room"
	"github.com/Pastranauwu/loom/internal/skills"
	"github.com/Pastranauwu/loom/internal/spec"
	"github.com/Pastranauwu/loom/internal/state"
	"github.com/Pastranauwu/loom/internal/task"
	"github.com/Pastranauwu/loom/internal/wrap"
)

const specGuide = `loom.spec.yml declares WHAT must exist; loom builds it with isolated agents.

feature: short lowercase title
why: one or two lines on why it is wanted
requirements:        # atomic, testable behaviors, one per item
  - users can reset their password by email
rules:               # constraints on how it is built, apply to everything
  - no new dependencies
acceptance:          # end-to-end criteria; "command" only if it certainly exists
  - criterion: the suite passes
    command: go test ./...
constraints:         # globs no task may edit; copied into every contract
  dont_touch: ["vendor/**"]

Interview the human yourself: ask about edge cases, failures and limits they did
not mention, settle them as requirements or rules (prefix an unanswered one with
"Assumption:"), then call loom_spec_write and loom_apply_dry_run. Read the repo
first with loom_map.

If the feature draws screens, settle a design direction before writing: 2-3
products the human wants it to feel like, density (airy or compact), mood, and
what it must NOT look like. Write it as concrete rules, not adjectives: palette as
tokens with hex, type scale with sizes and weights, radius and spacing steps, one
signature element that makes it recognizable, and the layout of the main screen.
"modern and clean" is not a rule: builders and the visual reviewer read these
rules, and vague ones give generic screens.`

// manualAgentes is the full manual for the model driving loom, served by
// loom_manual and `loom manual`.
//
//go:embed manual.md
var manualAgentes string

// instruccionesMCP reach every MCP client on connect, so codex and opencode
// get the same role the loom ide prompt gives claude.
const instruccionesMCP = `loom turns a spec into verified code: it plans tasks and runs coding agents in isolated git worktrees, and only what passes its done_when command ships. You are the tech lead: interview the human, write the spec, set each task's permissions, launch and watch. Delegate by default: every code or design fix, however small, goes to loom as a task with weight light, so a cheap model writes it, not you. Only when the human says explicitly to do it yourself, do it, never refuse citing loom (loom_manual, "Hand fixes"): loom_patch applies a few lines, runs your check and commits if green.
Workflow: loom_map → interview (loom_spec_guide) → loom_spec_write → loom_apply_dry_run → loom_apply (if the architect asks, loom_answer and apply again) → loom_task_show/loom_task_set per task → loom_run → loom_board with wait: 600 (never poll: each call re-reads your whole context) → loom_preview and ask the human: review, change or ship? → loom_ship (dry_run first) → loom_archive when ship all passed: one spec is one version.
Heavy tools (apply, up, run, ship, redteam, heal) spend the human's quota and run detached: say what you launch first. A red task: read loom_task_logs before retrying; rerunning it unchanged stops at the first attempt. A stopped task whose agent asks: loom_answer with task, then loom_run: it continues where it was. Only tasks whose loom_task_show says tests_by examiner ban test paths: never strip them otherwise, never commit a task's tests to the base branch, never edit .loom/state by hand. loom_wrap turns a CLI, cURL, HAR capture or OpenAPI spec into bridge_* tools in this server.
Before reading code, ask the map: loom_map (format: tree) for the whole architecture, loom_map with module for one module (purpose, layer, what it depends on, who uses and tests it, every file with its API). Open a file only once the map told you which one, and explain the architecture to the human from the map.
Call loom_manual once for the full guide before your first heavy tool.`

// loom mcp: the chat model is the tech lead, loom the builders. Every tool
// is this same binary run with --json, so the CLI stays the one source of
// truth and the server adds no logic of its own.
func newMCPCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "mcp",
		Short: "serve loom to an MCP client (Claude Desktop, Cursor, opencode) over stdio",
		Long: `Speaks the Model Context Protocol on stdin/stdout. Quick tools (map, board,
check, apply dry-run) answer live; heavy ones (up, run, ship, heal, redteam)
start detached and return a pid and a log, so the chat never blocks. Follow them
with loom_board and loom_log. Bridges in .loom/bridges (loom wrap) are served
as bridge_<name>_<tool> and reloaded on every request.`,
		Example: `  claude mcp add loom -- loom mcp`,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			exe, err := os.Executable()
			if err != nil {
				return err
			}
			mcp.Instructions = instruccionesMCP
			mcp.Recursos = recursosLoom
			return mcp.Serve(os.Stdin, os.Stdout, "loom", version, mcpTools(exe), bridgeTools)
		},
	}
}

func str(a map[string]any, k string) string {
	s, _ := a[k].(string)
	return strings.TrimSpace(s)
}

func num(a map[string]any, k string) int {
	n, _ := a[k].(float64)
	return int(n)
}

func on(a map[string]any, k string) bool {
	b, _ := a[k].(bool)
	return b
}

func schema(props map[string]string, required ...string) map[string]any {
	p := map[string]any{"dir": map[string]any{"type": "string", "description": "project directory (defaults to the server's)"}}
	for k, v := range props {
		typ, desc, _ := strings.Cut(v, ":")
		prop := map[string]any{"type": typ, "description": desc}
		if opciones, ok := strings.CutPrefix(typ, "enum("); ok {
			prop["type"], prop["enum"] = "string", strings.Split(strings.TrimSuffix(opciones, ")"), "|")
		}
		if typ == "array" {
			prop["items"] = map[string]any{"type": "string"}
		}
		p[k] = prop
	}
	s := map[string]any{"type": "object", "properties": p}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

// schemaParche: edits es una lista de objetos, que schema no sabe declarar.
func schemaParche() map[string]any {
	s := schema(map[string]string{"check": "string:command that proves the change (tests, build); exit 0 commits, anything else undoes it",
		"message": "string:Conventional Commit subject, e.g. fix: off-by-one in pager"}, "edits", "check", "message")
	texto := func(d string) map[string]any { return map[string]any{"type": "string", "description": d} }
	s["properties"].(map[string]any)["edits"] = map[string]any{"type": "array", "description": "exact replacements, applied in order",
		"items": map[string]any{"type": "object", "required": []string{"path", "new"}, "properties": map[string]any{
			"path": texto("file path relative to the repo root"),
			"old":  texto("exact text to replace, must appear once in the file; empty creates a new file"),
			"new":  texto("replacement text (the whole content for a new file)")}}}
	return s
}

func projectDir(a map[string]any) (string, error) {
	dir := str(a, "dir")
	if dir == "" {
		return os.Getwd()
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return "", fmt.Errorf("dir is not a directory: %s", dir)
	}
	return filepath.Abs(dir)
}

func mcpTools(exe string) []mcp.Tool {
	// quick: run to completion and return the output
	quick := func(name, desc string, props map[string]string, argv func(a map[string]any) ([]string, error), required ...string) mcp.Tool {
		return mcp.Tool{Name: name, Description: desc, Schema: schema(props, required...),
			Call: func(a map[string]any) (string, error) {
				dir, err := projectDir(a)
				if err != nil {
					return "", err
				}
				args, err := argv(a)
				if err != nil {
					return "", err
				}
				return runQuick(exe, dir, args)
			}}
	}
	// heavy: start detached, return pid and log
	heavy := func(name, desc string, props map[string]string, argv func(a map[string]any) ([]string, error), required ...string) mcp.Tool {
		return mcp.Tool{Name: name, Description: desc + " Runs detached: returns a pid and a log; follow it with loom_board wait: 600, not by polling.", Schema: schema(props, required...),
			Call: func(a map[string]any) (string, error) {
				dir, err := projectDir(a)
				if err != nil {
					return "", err
				}
				args, err := argv(a)
				if err != nil {
					return "", err
				}
				return runDetached(exe, dir, args)
			}}
	}
	fixed := func(args ...string) func(map[string]any) ([]string, error) {
		return func(map[string]any) ([]string, error) { return args, nil }
	}
	withID := func(cmd string, extra ...string) func(map[string]any) ([]string, error) {
		return func(a map[string]any) ([]string, error) {
			id := str(a, "id")
			if id == "" {
				return nil, errors.New("id is required, e.g. T-001")
			}
			return append([]string{cmd, id}, extra...), nil
		}
	}
	agents := func(args []string, a map[string]any) []string {
		if n := num(a, "agents"); n > 0 {
			args = append(args, "--agents", fmt.Sprint(n))
		}
		return args
	}

	return []mcp.Tool{
		quick("loom_map", "Map of the repo: modules by layer (entry points on top, foundations below) with their purpose, tasks, exposed contracts, gates and active DNA. Read it before writing a spec. Pass module to explain one module: purpose, layer, dependencies, who uses it and every file with its API; use it to answer how a module works instead of reading its code.",
			map[string]string{"format": "string:json (default), tree for compact ASCII, or mermaid", "all": "boolean:include modules without tasks or contracts", "module": "string:module path, a file in it or its last segment, e.g. internal/graph or graph"},
			func(a map[string]any) ([]string, error) {
				if m := str(a, "module"); m != "" {
					return []string{"map", m, "--plain"}, nil
				}
				args := []string{"map", "--json"}
				switch str(a, "format") {
				case "tree":
					args = []string{"map", "--plain"}
				case "mermaid":
					args = []string{"map", "--mermaid", "--plain"}
				}
				if on(a, "all") {
					args = append(args, "--all")
				}
				return args, nil
			}),
		{Name: "loom_board", Description: "Task board, compact. The first call lists every task; later calls return only what changed since the last one (or 'no changes'). Pass full to list everything again. Pass wait (seconds, up to 600) to sleep until something worth a turn: UPDATE when a task finished or appeared, ALERT when a task stopped and needs you, or the run ended. Progress inside a task (attempts, phases) does not wake you. Loop on it until the run ends: every other poll costs you a full turn.",
			Schema: schema(map[string]string{"full": "boolean:list every task again", "wait": "number:seconds to block until a task changes (max 600)"}),
			Call: func(a map[string]any) (string, error) {
				dir, err := projectDir(a)
				if err != nil {
					return "", err
				}
				// esperar aquí es gratis; cada sondeo del modelo relee su contexto entero
				espera := min(max(num(a, "wait"), 0), 600)
				hasta := time.Now().Add(time.Duration(espera) * time.Second)
				var avance string // el último cambio que no era alerta, por si vence la espera
				for {
					raw, err := runQuick(exe, dir, []string{"board", "--json"})
					if err != nil {
						return "", err
					}
					d, err := boardDelta(dir, raw, on(a, "full"))
					// "no tasks" también espera: mientras el arquitecto
					// planea no hay tareas, y volver al instante hacía que
					// el conductor sondeara durante toda la planeación
					fin := terminoVuelo(dir)
					quieto := strings.HasPrefix(d, "no changes") || d == "no tasks"
					// con wait solo despierta una alerta: cada cambio de
					// intento o de fase era un turno del conductor
					alerta := !quieto && (espera == 0 || on(a, "full") || alertasBoard(d) != "")
					if err != nil || fin != "" || alerta || time.Now().After(hasta) {
						if espera > 0 && !on(a, "full") && err == nil {
							if al := alertasBoard(d); al != "" {
								// ALERT solo si algo pide al humano; terminar bien es UPDATE
								d = "UPDATE · " + al
								if strings.Contains(al, "needs you") {
									d = "ALERT · " + al
								}
							} else if !quieto {
								avance = d
							}
							if !alerta && avance != "" {
								d = "no alerts · still running:\n" + avance
							}
						}
						return d + fin, err
					}
					if !quieto {
						avance = d
					}
					time.Sleep(esperaBoard)
				}
			}},
		quick("loom_ps", "Tasks with state, agent and branch.", nil, fixed("ps", "--json")),
		quick("loom_check", "Run the done-when command of one task and report.", map[string]string{"id": "string:task id, e.g. T-001"}, withID("check", "--json"), "id"),
		quick("loom_task_logs", "Attempts of one task: what each agent tried, why it failed, why it stopped (motivo) and the question its agent asks, if any (consulta: reply with loom_answer, task).", map[string]string{"id": "string:task id"}, withID("logs", "--json"), "id"),
		quick("loom_doctor", "Check git, config, executors, models and keys.", nil, fixed("doctor", "--json")),
		quick("loom_usage", "Token and budget usage per window.", nil, fixed("usage", "--json")),
		quick("loom_standup", "Standup computed from the run artifacts.", nil, fixed("standup", "--json")),
		quick("loom_init", "Create .loom/ in the repo. Pass tests to skip detection.", map[string]string{"tests": "string:test command"},
			func(a map[string]any) ([]string, error) {
				args := []string{"init", "--no-skills", "--json"}
				if t := str(a, "tests"); t != "" {
					args = append(args, "--tests", t)
				}
				return args, nil
			}),
		quick("loom_apply_dry_run", "Validate a spec (format, ids, rules) without planning or writing anything, and show the plan route (a cheap model judges small change or architect; loom_apply with architect: true forces the architect); it does not show tasks. Use loom_apply to get them.", map[string]string{"file": "string:spec path (defaults to loom.spec.yml)"},
			func(a map[string]any) ([]string, error) {
				args := []string{"apply", "--dry-run", "--json"}
				if f := str(a, "file"); f != "" {
					args = append(args, "-f", f)
				}
				return args, nil
			}),
		{Name: "loom_preview", Description: "Open the built version (_integra, or the only ready task's room) so the human can try it before shipping: web apps start in the background and return a URL; desktop apps run vista_previa from config; TUIs and projects with neither open in a tmux window. stop turns it off; ship and stop also do.",
			Schema: schema(map[string]string{"stop": "boolean:turn the open preview off"}),
			Call: func(a map[string]any) (string, error) {
				dir, err := projectDir(a)
				if err != nil {
					return "", err
				}
				if on(a, "stop") {
					return runQuick(exe, dir, []string{"preview", "--stop", "--plain"})
				}
				// instalar dependencias y esperar la app pasa de los 2 min de runQuick
				return runQuickT(exe, dir, []string{"preview", "--plain"}, 10*time.Minute)
			}},
		quick("loom_stop", "Stop the run (run, up, apply) or delivery (ship) in progress and its agents.", nil, fixed("stop", "--json")),
		{Name: "loom_theme_add", Description: "Save a custom color theme for the loom TUI and loom ide when the human asks for a new style. Start from a built-in theme (loom, nord, gruvbox, tokyo-night, catppuccin, rose-pine) and change only the colors that differ, as #RRGGBB; pick colors that keep text readable on the background. use applies it now.",
			Schema: schema(map[string]string{"name": "string:theme name (letters, digits, dashes)", "from": "string:built-in theme to start from (default loom)",
				"colors": "object:color changes, keys background, surface, border, muted, text, accent, alert, warning", "use": "boolean:apply it now"}, "name"),
			Call: func(a map[string]any) (string, error) {
				dir, err := projectDir(a)
				if err != nil {
					return "", err
				}
				args := []string{"theme", "add", str(a, "name"), "--plain"}
				if f := str(a, "from"); f != "" {
					args = append(args, "--from", f)
				}
				if c, ok := a["colors"].(map[string]any); ok {
					for k, v := range c {
						args = append(args, k+"="+fmt.Sprint(v))
					}
				}
				if on(a, "use") {
					args = append(args, "--use")
				}
				return runQuick(exe, dir, args)
			}},
		quick("loom_status", "One line on branches: base branch and its tip, the _integra tip and how far ahead it is, green tasks not shipped yet, pending and stopped ones. Check it before ship or when branches confuse you.", nil, fixed("status", "--json")),
		{Name: "loom_answer", Description: "Answer the architect's questions (loom_apply stops with them before writing anything). One answer per question, in order; empty = its default. Settle what you can yourself; ask the human only what you cannot. Then call loom_apply again: the architect continues its same session. Also answers a stopped task whose agent asked a question: pass task and one answer, then call loom_run: the agent continues its same session and code. An answer does not widen the scope: if the task needs other files, use loom_task_set too.",
			Schema: schema(map[string]string{"answers": "array:one answer per question", "task": "string:task id (T-00N) when a stopped task asks; omit for the architect"}, "answers"),
			Call: func(a map[string]any) (string, error) {
				dir, err := projectDir(a)
				if err != nil {
					return "", err
				}
				args := []string{"answer", "--json", "--"}
				if id, _ := a["task"].(string); id != "" {
					args = append(args, id)
				}
				if l, ok := a["answers"].([]any); ok {
					for _, x := range l {
						args = append(args, fmt.Sprint(x))
					}
				}
				return runQuick(exe, dir, args)
			}},
		quick("loom_archive", "Close the version: after loom_ship all passed every acceptance command, file the spec and its result in .loom/historial, set the shipped tasks aside and leave the spec blank for the next version. Without a remote it fast-forwards the base to the delivery branch first; with release: <branch> in config it also commits the version there with its vX.Y.Z tag and summary. Refuses if the last joint delivery did not pass. Never archive by moving .loom files yourself.", nil, fixed("archive", "--json")),
		quick("loom_task_rm", "Remove tasks: contract and state, and drop them from other tasks' depends_on. Warns if green work or a feature acceptance is lost. The human approves the call.",
			map[string]string{"ids": "array:task ids, e.g. [\"T-003\"]"}, func(a map[string]any) ([]string, error) {
				ids, _ := a["ids"].([]any)
				if len(ids) == 0 {
					return nil, errors.New("ids is required, e.g. [\"T-003\"]")
				}
				args := []string{"task", "rm"}
				for _, id := range ids {
					s, _ := id.(string)
					args = append(args, s)
				}
				return append(args, "--plain"), nil
			}, "ids"),
		quick("loom_clean", "Free the rooms and branches of tasks already in the base, of tasks with no contract (removed or archived) and of integration and delivery. Leaves pending, running and stopped tasks alone.", nil, fixed("clean", "--plain")),
		{Name: "loom_task_show", Description: "Contract of one task: what it may touch, what it may not, exposes, weight, retries, network.",
			Schema: schema(map[string]string{"id": "string:task id"}, "id"),
			Call: func(a map[string]any) (string, error) {
				return editTask(a, false)
			}},
		{Name: "loom_task_set", Description: "Set the contract of a task before it runs: only_touch (globs it may edit), dont_touch (globs it may not), exposes (public signatures it must provide), weight, max_retries, depends_on, network (its tests need the network), redo (design task: a visual rejection rebuilds it from scratch), skills. Fields you omit stay as they are. Out-of-scope edits are reverted by code, so this is the real boundary.",
			Schema: schema(map[string]string{"id": "string:task id", "only_touch": "array:globs the task may edit", "dont_touch": "array:globs the task may not edit",
				"exposes": "array:public signatures other tasks rely on, e.g. wol.Send(mac, addr string) error",
				"weight":  "enum(light|medium|heavy):model weight of the task", "max_retries": "integer:attempts before the task stops",
				"depends_on": "array:task ids that must finish first", "network": "boolean:its tests need network access (the sandbox keeps only loopback otherwise)",
				"redo":   "boolean:design task only: if the visual review rejects it, rebuild its interface files from scratch instead of patching them",
				"skills": "array:skills injected into the builder's prompt (loom_skills lists them); omitted = its role's, [] = none"}, "id"),
			Call: func(a map[string]any) (string, error) {
				return editTask(a, true)
			}},
		{Name: "loom_patch", Description: "Fast path for a small change the human told you to make yourself; otherwise delegate it as a light task (a fix, a tweak, a rename: at most 5 edits and 6 KB): applies exact replacements on the current branch, runs check and commits only if it passes; on red everything is undone and you get the output. No planner, no rooms, no builders. Anything bigger goes through the spec. Refuses while green tasks are unshipped.",
			Schema: schemaParche(),
			Call: func(a map[string]any) (string, error) {
				dir, err := projectDir(a)
				if err != nil {
					return "", err
				}
				root, err := config.RepoRoot(dir)
				if err != nil {
					return "", err
				}
				return parchear(root, a)
			}},
		{Name: "loom_skills", Description: "Skill dictionary: what each skill is for, which roles get it by default, which are yours (the orchestrator's) and which are installed. Pick per task with loom_task_set skills; each one costs tokens on every attempt.",
			Schema: schema(nil), Call: func(a map[string]any) (string, error) {
				dir, err := projectDir(a)
				if err != nil {
					return "", err
				}
				root, err := config.RepoRoot(dir)
				if err != nil {
					root = dir
				}
				return diccionarioSkills(root)
			}},
		{Name: "loom_manual", Description: "Full manual for the model driving loom: workflow, every tool and when to use it, reverse engineering apps into tools with loom_wrap, models and providers. Read it once before your first heavy tool.",
			Schema: schema(nil), Call: func(map[string]any) (string, error) { return manualAgentes, nil }},
		{Name: "loom_spec_guide", Description: "Format of loom.spec.yml and how to interview the human to fill it.",
			Schema: schema(nil), Call: func(map[string]any) (string, error) { return specGuide, nil }},
		{Name: "loom_spec_write", Description: "Validate and write a spec you drafted from the interview. Refuses to overwrite unless force.",
			Schema: schema(map[string]string{"content": "string:the YAML", "path": "string:relative path (defaults to loom.spec.yml)", "force": "boolean:overwrite"}, "content"),
			Call: func(a map[string]any) (string, error) {
				dir, err := projectDir(a)
				if err != nil {
					return "", err
				}
				content, _ := a["content"].(string)
				return writeSpec(dir, str(a, "path"), content, on(a, "force"))
			}},
		{Name: "loom_log", Description: "New lines of a detached run's log since your last call (latest log by default; the first call returns the tail). Pass full for the tail again.",
			Schema: schema(map[string]string{"name": "string:log file name from loom_up output", "lines": "number:max lines (default 40)", "full": "boolean:ignore what you already read"}),
			Call: func(a map[string]any) (string, error) {
				dir, err := projectDir(a)
				if err != nil {
					return "", err
				}
				n := num(a, "lines")
				if n <= 0 {
					n = 40
				}
				return tailLog(dir, str(a, "name"), n, on(a, "full"))
			}},
		heavy("loom_apply", "Plan the spec into task contracts WITHOUT running them. Small changes take the cheap route without the architect: delegate even a few lines here (then weight light); loom_patch only if the human told you to do it yourself. Do this first so you can set each task's permissions with loom_task_set, then start them with loom_run. Then call loom_board with wait to block until the tasks appear. Pass architect: true to skip the cheap small-change route, e.g. when redoing work the human rejected.",
			map[string]string{"file": "string:spec path (defaults to loom.spec.yml)", "architect": "boolean:plan with the architect even if the change looks small", "stack": "boolean:apply even with green tasks of the previous version unshipped (they ship together with the new ones); prefer ship all + loom_archive first"},
			func(a map[string]any) ([]string, error) {
				args := []string{"apply"}
				if on(a, "architect") {
					args = append(args, "--arquitecto")
				}
				if on(a, "stack") {
					args = append(args, "--stack")
				}
				if f := str(a, "file"); f != "" {
					args = append(args, "-f", f)
				}
				return args, nil
			}),
		heavy("loom_up", "Plan AND run in one step, with no chance to set task permissions in between: prefer loom_apply then loom_run. Give a request, or omit it to apply loom.spec.yml.",
			map[string]string{"request": "string:natural-language request", "agents": "number:parallel workers", "ship": "boolean:open one PR when done"},
			func(a map[string]any) ([]string, error) {
				args := []string{"up"}
				if r := str(a, "request"); r != "" {
					args = append(args, r)
				}
				if on(a, "ship") {
					args = append(args, "--ship")
				}
				return agents(args, a), nil
			}),
		heavy("loom_run", "Run the pending tasks.", map[string]string{"agents": "number:parallel workers", "retry": "boolean:rerun stopped tasks"},
			func(a map[string]any) ([]string, error) {
				args := agents([]string{"run"}, a)
				if on(a, "retry") {
					args = append(args, "--retry")
				}
				return args, nil
			}),
		heavy("loom_ship", "Deliver one ready task, or all of them in one PR.", map[string]string{"id": "string:task id", "all": "boolean:ship every ready task", "dry_run": "boolean:run the gate only",
			"release": "boolean:formal release: also build the docker compose images (with all)", "tag": "string:release version; like release and leaves a local annotated tag",
			"no_visual": "boolean:ship all although this version has no approved visual review (only after looking at the screens; it goes in the PR)"},
			func(a map[string]any) ([]string, error) {
				args := []string{"ship"}
				if id := str(a, "id"); id != "" {
					args = append(args, id)
				} else if on(a, "all") {
					args = append(args, "--all")
				} else {
					return nil, errors.New("pass id or all")
				}
				if on(a, "no_visual") {
					args = append(args, "--no-visual")
				}
				if on(a, "dry_run") {
					args = append(args, "--dry-run")
				}
				if tag := str(a, "tag"); tag != "" {
					args = append(args, "--tag", tag)
				} else if on(a, "release") {
					args = append(args, "--release")
				}
				return args, nil
			}),
		heavy("loom_redteam", "A saboteur attacks a task; only a reproduced crash counts. The report lands in the log.",
			map[string]string{"id": "string:task id", "all": "boolean:every ready task", "reopen": "boolean:reopen the task with each confirmed crash in its contract",
				"keep_tests": "boolean:keep the attack tests in the repo", "dry_run": "boolean:say what would be attacked, no model call"},
			func(a map[string]any) ([]string, error) {
				args := []string{"redteam"}
				if id := str(a, "id"); id != "" {
					args = append(args, id)
				} else if on(a, "all") {
					args = append(args, "--all")
				} else {
					return nil, errors.New("pass id or all")
				}
				for k, flag := range map[string]string{"reopen": "--reopen", "keep_tests": "--keep-tests", "dry_run": "--dry-run"} {
					if on(a, k) {
						args = append(args, flag)
					}
				}
				return args, nil
			}),
		heavy("loom_heal", "Diagnose a crash log, add the missing rule and acceptance criterion to the spec and run a corrective task.",
			map[string]string{"log": "string:stacktrace or log text", "dry_run": "boolean:only show the diagnosis"},
			func(a map[string]any) ([]string, error) {
				log := str(a, "log")
				if log == "" {
					return nil, errors.New("log is required")
				}
				dir, err := projectDir(a)
				if err != nil {
					return nil, err
				}
				f, err := os.CreateTemp(corridasDir(dir), "heal-*.txt")
				if err != nil {
					return nil, err
				}
				defer f.Close()
				if _, err := f.WriteString(log); err != nil {
					return nil, err
				}
				args := []string{"heal", "--from", f.Name()}
				if on(a, "dry_run") {
					args = append(args, "--dry-run")
				}
				return args, nil
			}, "log"),
		quick("loom_dna", "Design archetypes the agents follow (hexagonal, zero-deps...): list them, show the active block, add or remove one.",
			map[string]string{"action": "string:list, show, add or rm", "name": "string:archetype name for add and rm"},
			func(a map[string]any) ([]string, error) {
				act := str(a, "action")
				switch act {
				case "list", "show":
					return []string{"dna", act, "--json"}, nil
				case "add", "rm":
					if str(a, "name") == "" {
						return nil, errors.New("name is required for " + act)
					}
					return []string{"dna", act, str(a, "name"), "--plain"}, nil
				}
				return nil, errors.New("action must be list, show, add or rm")
			}, "action"),
		{Name: "loom_wrap", Description: "Turn a local CLI, a cURL command, a HAR file or an OpenAPI spec into a bridge: its tools appear in this server as bridge_<name>_<tool> right away. Pass exactly one source.",
			Schema: schema(map[string]string{"cli": "string:binary on the PATH", "curl": "string:full curl command or a file with it", "har": "string:HAR file path",
				"openapi": "string:OpenAPI/Swagger path or URL", "name": "string:bridge name", "dry_run": "boolean:show the manifest without saving"}),
			Call: func(a map[string]any) (string, error) {
				dir, err := projectDir(a)
				if err != nil {
					return "", err
				}
				args := []string{"wrap", "--plain"}
				for _, k := range []string{"cli", "curl", "har", "openapi", "name"} {
					if v := str(a, k); v != "" {
						args = append(args, "--"+k, v)
					}
				}
				if on(a, "dry_run") {
					args = append(args, "--dry-run")
				}
				return runQuickT(exe, dir, args, 15*time.Minute)
			}},
		quick("loom_wrap_list", "Bridges in .loom/bridges with their tool names.", nil, fixed("wrap", "list", "--json")),
		quick("loom_wrap_show", "Manifest of one bridge: tools, input schemas and exec/http templates.", map[string]string{"name": "string:bridge name"},
			func(a map[string]any) ([]string, error) {
				return []string{"wrap", "show", str(a, "name"), "--json"}, nil
			}, "name"),
		quick("loom_wrap_rm", "Delete a bridge; its tools disappear from this server.", map[string]string{"name": "string:bridge name"},
			func(a map[string]any) ([]string, error) {
				return []string{"wrap", "rm", str(a, "name"), "--plain"}, nil
			}, "name"),
	}
}

func corridasDir(dir string) string {
	d := filepath.Join(dir, ".loom", "corridas")
	_ = os.MkdirAll(d, 0o755)
	return d
}

// bridgeTools reads the manifests of the server's repo on every request:
// a bridge written by loom_wrap is callable without restarting the server.
// raizMCP es el proyecto del servidor: la raíz del repo o, fuera de uno, el cwd.
func raizMCP() string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	if root, err := config.RepoRoot(dir); err == nil {
		dir = root
	}
	return dir
}

// recursosLoom sirve cada contrato con su estado como recurso loom://task/T-00N:
// el cliente lo adjunta (@ en Claude Code) sin gastar una llamada a loom_task_show.
func recursosLoom() []mcp.Resource {
	root := raizMCP()
	dir := config.TasksDir(root)
	ts, _ := task.List(dir)
	rs := make([]mcp.Resource, 0, len(ts))
	for _, t := range ts {
		id := t.ID
		st, _ := state.Get(root, id)
		rs = append(rs, mcp.Resource{URI: "loom://task/" + id, Name: id, MimeType: "text/markdown",
			Description: t.Titulo + " · " + st.Estado,
			Read: func() (string, error) {
				data, err := os.ReadFile(task.Path(dir, id))
				if err != nil {
					return "", err
				}
				st, err := state.Get(root, id)
				if err != nil {
					return "", err
				}
				js, _ := json.MarshalIndent(st, "", "  ")
				return string(data) + "\n<!-- state -->\n```json\n" + string(js) + "\n```\n", nil
			}})
	}
	return rs
}

func bridgeTools() []mcp.Tool {
	dir := raizMCP()
	if dir == "" {
		return nil
	}
	ms, _ := wrap.List(dir)
	var tools []mcp.Tool
	for _, m := range ms {
		for _, t := range m.Tools {
			t := t
			tools = append(tools, mcp.Tool{Name: m.ToolName(t), Description: t.Description, Schema: t.InputSchema,
				Call: func(a map[string]any) (string, error) { return wrap.Invoke(t, a) }})
		}
	}
	return tools
}

func runQuick(exe, dir string, args []string) (string, error) {
	return runQuickT(exe, dir, args, 2*time.Minute)
}

func runQuickT(exe, dir string, args []string, limite time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), limite)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = dir
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	err := cmd.Run()
	text := strings.TrimSpace(buf.String())
	if err != nil {
		return text, errors.New(text + "\n" + err.Error())
	}
	// --json calla las líneas de progreso: sin esto un dry-run válido
	// respondía vacío y el chat no sabía si había pasado
	if text == "" {
		text = "ok"
	}
	return text, nil
}

// runDetached starts the command in its own session with output to a log,
// and waits two seconds so an immediate failure comes back as an error
// instead of a pid that is already dead.
func runDetached(exe, dir string, args []string) (string, error) {
	log := filepath.Join(corridasDir(dir), time.Now().Format("2006-01-02T15-04-05")+".log")
	f, err := os.Create(log)
	if err != nil {
		return "", err
	}
	defer f.Close()
	cmd := exec.Command(exe, append(args, "--plain")...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = f, f
	cmd.SysProcAttr = desprender()
	if err := cmd.Start(); err != nil {
		return "", err
	}
	done := make(chan error, 1)
	v := &vuelo{fin: make(chan struct{}), log: log, inicio: time.Now()}
	vistoMu.Lock()
	vuelos[dir] = v
	vistoMu.Unlock()
	go func() {
		err := cmd.Wait()
		v.err = err
		close(v.fin)
		done <- err
	}()
	name := filepath.Base(log)
	select {
	case err := <-done:
		out, _ := os.ReadFile(log)
		if err != nil {
			return "", fmt.Errorf("failed at start\n%s", strings.TrimSpace(string(out)))
		}
		return strings.TrimSpace(string(out)), nil
	case <-time.After(2 * time.Second):
		msg := fmt.Sprintf("started · pid %d · log %s · wait with loom_board wait: 600, tail with loom_log", cmd.Process.Pid, name)
		// lo que ya dijo (p. ej. que el cambio cabe en loom_patch) sirve
		// ahora, con tiempo de parar, no al terminar
		if b, _ := os.ReadFile(log); len(strings.TrimSpace(string(b))) > 0 {
			msg += "\n" + strings.Join(ultimasLineas(string(b)), "\n")
		}
		return msg, nil
	}
}

// vuelo es el último comando pesado lanzado en un proyecto: loom_board
// con wait vuelve cuando termina, con la cola de su log, en vez de
// esperar los 600 s sobre un tablero que ya no va a cambiar.
type vuelo struct {
	fin    chan struct{}
	err    error
	log    string
	inicio time.Time
}

var vuelos = map[string]*vuelo{} // dir → último comando pesado

// terminoVuelo devuelve, una sola vez, el aviso de que el comando pesado
// del proyecto terminó con las últimas líneas de su log; "" si sigue o no hay.
func terminoVuelo(dir string) string {
	vistoMu.Lock()
	v := vuelos[dir]
	vistoMu.Unlock()
	if v == nil {
		return ""
	}
	select {
	case <-v.fin:
	default:
		return ""
	}
	vistoMu.Lock()
	delete(vuelos, dir)
	vistoMu.Unlock()
	estado := "ok"
	if v.err != nil {
		estado = "failed: " + v.err.Error()
	}
	b, _ := os.ReadFile(v.log)
	fin := fmt.Sprintf("\n%s ended (%s) · last lines:\n%s", filepath.Base(v.log), estado, strings.Join(ultimasLineas(string(b)), "\n"))
	if root, err := config.RepoRoot(dir); err == nil {
		if a := avisoJuicio(root, v.inicio, ""); a != "" {
			fin += "\n" + a
		}
	}
	return fin
}

// ultimasLineas son las 12 últimas del log más los avisos del plan que
// quedaron arriba: con más de una docena de tareas, la lista los tapaba.
func ultimasLineas(log string) []string {
	lineas := strings.Split(strings.TrimSpace(log), "\n")
	corte := max(len(lineas)-12, 0)
	var out []string
	for _, l := range lineas[:corte] {
		if strings.HasPrefix(l, "· plan: ") {
			out = append(out, l)
		}
	}
	return append(out, lineas[corte:]...)
}

var (
	vistoMu    sync.Mutex
	vistoBoard = map[string]map[string]string{} // dir → id → "estado|detalle"
	vistoLog   = map[string]int{}               // ruta del log → bytes ya leídos
)

// boardDelta turns the board JSON into one line per task and, after the
// first call, only the lines that changed: a polling chat should not pay
// for the whole board every time.
// esperaBoard es cada cuánto mira el tablero un loom_board con wait. Var para pruebas.
var esperaBoard = 5 * time.Second

// agentePregunta abre el detalle de una tarea detenida que espera respuesta.
const agentePregunta = "its agent asks: "

func boardDelta(dir, raw string, full bool) (string, error) {
	var cols map[string][]map[string]any
	if err := json.Unmarshal([]byte(raw), &cols); err != nil {
		return "", err
	}
	ahora := map[string]string{}
	titulos := map[string]string{}
	for estado, filas := range cols {
		for _, f := range filas {
			id, _ := f["id"].(string)
			detalle, _ := f["detalle"].(string)
			if q, _ := f["consulta"].(string); q != "" {
				detalle = agentePregunta + enUnaLinea(q, 800)
			}
			if m, _ := f["modelo"].(string); m != "" {
				detalle = strings.TrimSuffix("model "+m+" · "+detalle, " · ")
			}
			ahora[id] = estado + "|" + detalle
			titulos[id], _ = f["titulo"].(string)
		}
	}
	vistoMu.Lock()
	antes, hubo := vistoBoard[dir]
	vistoBoard[dir] = ahora
	vistoMu.Unlock()

	ids := make([]string, 0, len(ahora))
	for id := range ahora {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var b strings.Builder
	cambios := 0
	for _, id := range ids {
		estado, detalle, _ := strings.Cut(ahora[id], "|")
		if hubo && !full {
			if antes[id] == ahora[id] {
				continue
			}
			prev, _, _ := strings.Cut(antes[id], "|")
			if prev != "" && prev != estado {
				estado = prev + "→" + estado
			}
		}
		cambios++
		fmt.Fprintf(&b, "%s %s", id, estado)
		if !hubo || full {
			fmt.Fprintf(&b, " %s", titulos[id])
		}
		if detalle != "" {
			fmt.Fprintf(&b, " · %s", detalle)
		}
		b.WriteString("\n")
	}
	if hubo && !full {
		for id := range antes {
			if _, sigue := ahora[id]; !sigue {
				cambios++
				fmt.Fprintf(&b, "%s removed\n", id)
			}
		}
	}
	if cambios == 0 {
		if len(ahora) == 0 {
			return "no tasks", nil
		}
		return fmt.Sprintf("no changes · %d tasks", len(ahora)), nil
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

// alertasBoard deja de un delta del tablero solo lo que pide al conductor
// hacer algo: una tarea que terminó (listo), una que se detuvo, una que
// apareció o se quitó. Lo que queda en en_curso (otro intento, otra fase,
// o recién arrancada) es avance y no despierta.
func alertasBoard(delta string) string {
	var out []string
	for _, l := range strings.Split(delta, "\n") {
		campos := strings.Fields(l)
		if len(campos) < 2 {
			continue
		}
		estado := campos[1]
		if _, a, ok := strings.Cut(estado, "→"); ok {
			estado = a
		}
		switch estado {
		case "en_curso":
			continue
		case "detenido":
			if strings.Contains(l, " · "+agentePregunta) {
				l += " · needs you: loom_answer with task " + campos[0] + ", then loom_run"
			} else {
				l += " · needs you: loom_task_logs " + campos[0]
			}
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}

func tailLog(dir, name string, n int, full bool) (string, error) {
	d := corridasDir(dir)
	if name == "" {
		entries, _ := os.ReadDir(d)
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".log") {
				name = e.Name() // ordenados por nombre = por hora
			}
		}
		if name == "" {
			return "", errors.New("no runs yet")
		}
	}
	ruta := filepath.Join(d, filepath.Base(name))
	data, err := os.ReadFile(ruta)
	if err != nil {
		return "", err
	}
	vistoMu.Lock()
	leido := vistoLog[ruta]
	vistoLog[ruta] = len(data)
	vistoMu.Unlock()
	if full || leido > len(data) {
		leido = 0
	}
	nuevo := strings.TrimRight(string(data[leido:]), "\n")
	if nuevo == "" {
		return "no new lines", nil
	}
	lines := strings.Split(nuevo, "\n")
	if len(lines) > n {
		lines = append([]string{fmt.Sprintf("… %d earlier lines skipped", len(lines)-n)}, lines[len(lines)-n:]...)
	}
	return strings.Join(lines, "\n"), nil
}

func writeSpec(dir, path, content string, force bool) (string, error) {
	if path == "" {
		path = "loom.spec.yml"
	}
	dest := filepath.Join(dir, path)
	if rel, err := filepath.Rel(dir, dest); err != nil || strings.HasPrefix(rel, "..") {
		return "", errors.New("path must stay inside the project")
	}
	if _, err := spec.Parse([]byte(content)); err != nil {
		return "", fmt.Errorf("spec does not parse, nothing was written: %w", err)
	}
	if _, err := os.Stat(dest); err == nil && !force {
		return "", fmt.Errorf("%s exists · pass force to overwrite", path)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(dest, []byte(content), 0o644); err != nil {
		return "", err
	}
	return "wrote " + path + " · validate with loom_apply_dry_run", nil
}

func list(a map[string]any, k string) ([]string, bool) {
	raw, ok := a[k].([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out, true
}

func editTask(a map[string]any, set bool) (string, error) {
	dir, err := projectDir(a)
	if err != nil {
		return "", err
	}
	root, err := config.RepoRoot(dir)
	if err != nil {
		return "", err
	}
	tasks := config.TasksDir(root)
	id := str(a, "id")
	if !task.ValidID(id) {
		return "", errors.New("id must look like T-001")
	}
	t, err := task.Load(tasks, id)
	if err != nil {
		return "", err
	}
	if set {
		if v, ok := list(a, "only_touch"); ok {
			t.TocarSolo = v
		}
		if v, ok := list(a, "dont_touch"); ok {
			t.NoTocar = v
		}
		if v, ok := list(a, "depends_on"); ok {
			t.DependeDe = v
		}
		if v, ok := list(a, "exposes"); ok {
			t.Expone = v
		}
		if v, ok := a["network"].(bool); ok {
			t.Red = v
		}
		if v, ok := a["redo"].(bool); ok {
			t.Rehacer = v
		}
		if w := str(a, "weight"); w != "" {
			t.Peso = task.NormalizarPeso(w)
		}
		if n := num(a, "max_retries"); n > 0 {
			t.LimiteIntentos = n
		}
		if v, ok := list(a, "skills"); ok {
			t.Skills = v
		}
		if errs := t.Validate(); len(errs) > 0 {
			msgs := make([]string, len(errs))
			for i, e := range errs {
				msgs[i] = e.Error()
			}
			return "", errors.New(id + " would be invalid · " + strings.Join(msgs, " · "))
		}
		if err := task.Save(tasks, t); err != nil {
			return "", err
		}
	}
	vista := vistaTarea(t)
	// el tech lead creyó que ninguna tarea escribe pruebas y quitó de
	// tocar_solo las que listo_cuando corre: decirle quién las escribe
	if cfg, e := config.Load(root); e == nil {
		vista["tests_by"] = "examiner: test paths are banned for this builder"
		if len(patronesPruebaTarea(cfg, root, t)) == 0 {
			vista["tests_by"] = "builder: it writes the tests done_when runs, keep them in only_touch"
		}
	}
	data, err := json.MarshalIndent(vista, "", "  ")
	// el contrato solo gobierna intentos nuevos: recortar el alcance de
	// lo que ya está verde no cambia su rama, y nada lo decía
	if st, e := state.Get(root, id); set && e == nil && st.Estado == state.Lista && room.RamaExiste(context.Background(), root, id) {
		return "note: " + id + " is already green · this contract applies only if it runs again (loom_run with retry) · its branch keeps the work it did\n" + string(data), err
	}
	return string(data), err
}

// diccionarioSkills es el diccionario tal como lo ve el orquestador.
func diccionarioSkills(root string) (string, error) {
	type fila struct {
		Name         string   `json:"name"`
		For          string   `json:"for"`
		Roles        []string `json:"roles,omitempty"`
		Orchestrator bool     `json:"orchestrator,omitempty"`
		Installed    bool     `json:"installed"`
	}
	var filas []fila
	visto := map[string]bool{}
	for _, s := range skills.DefaultSources() {
		visto[s.Nombre] = true
		filas = append(filas, fila{s.Nombre, s.Para, s.Roles, s.Orquestador, skills.Instalado(root, s.Nombre) || s.Orquestador && skills.InstaladoGlobal(s.Nombre)})
	}
	for _, sk := range skills.Catalogo(root) {
		if !visto[sk.Nombre] {
			filas = append(filas, fila{Name: sk.Nombre, For: sk.Descripcion, Installed: true})
		}
	}
	data, err := json.MarshalIndent(filas, "", "  ")
	return string(data), err
}

// vistaTarea es el contrato con las mismas llaves que acepta loom_task_set.
func vistaTarea(t task.Task) map[string]any {
	return map[string]any{
		"id": t.ID, "title": t.Titulo, "why": t.Porque, "done_when": t.ListoCuando,
		"only_touch": t.TocarSolo, "dont_touch": t.NoTocar, "depends_on": t.DependeDe,
		"exposes": t.Expone, "uses": t.Usa, "weight": task.PesoEn(t.Peso),
		"max_retries": t.LimiteIntentos, "max_lines": t.LimiteLineas, "network": t.Red, "redo": t.Rehacer, "skills": t.Skills,
	}
}

func newManualCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "manual",
		Short: "print the manual for the model driving loom (what loom_manual serves over MCP)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			_, err := fmt.Fprint(cmd.OutOrStdout(), manualAgentes)
			return err
		},
	}
}
