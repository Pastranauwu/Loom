# loom

[![ci](https://github.com/Pastranauwu/Loom/actions/workflows/ci.yml/badge.svg)](https://github.com/Pastranauwu/Loom/actions/workflows/ci.yml)
[![release](https://img.shields.io/github/v/release/Pastranauwu/Loom)](https://github.com/Pastranauwu/Loom/releases/latest)
[![license](https://img.shields.io/github/license/Pastranauwu/Loom)](LICENSE)

AI coding agents hallucinate, touch forbidden files, and claim "done!" while breaking production. `loom` is a deterministic, spec-driven orchestrator that locks Claude Code, Codex, and OpenCode inside isolated git worktrees, runs blind examiner tests, and blocks PRs until every gate passes.

## The workspace: `loom ide`

```sh
loom ide
```

![loom ide](docs/demo.gif)

One command opens the whole workspace in tmux. On the left (2/3), a Claude session already wired to loom over MCP: you talk to it like a tech lead, it reads the repo map, interviews you about edge cases, writes the spec, decides each task's permissions and launches the agents. On the right (1/3), live:

- **Tasks:** the board with what each agent is doing; `enter` opens a task's contract and its attempts.
- **Map:** the repo's modules with the tasks in progress on top.
- **Git:** the graph of every branch, what was merged and each release.
- **Usage:** tokens and windows for each CLI.
- **F3** opens the full board and **F1** the key help.

Detach with `ctrl+b d` and the work keeps running; `loom ide` again brings you back to the same session.

Everything the chat does goes through the same gates as the CLI: it plans and launches, but code, not the model, decides what is green. It needs `tmux` and `claude` (Linux or macOS; Windows is on the roadmap).

**Declare what software must exist. loom decides how to build it and refuses to deliver it unless it passes its gates.** Spanish edition: [README.es.md](README.es.md). Everything below works in Spanish too: contracts, specs and flags accept both languages, and `language: es` in `.loom/config.yml` makes loom write human-facing prose in Spanish.

## Green task != working feature

A calculator built by 5 agents in parallel (lexer → parser → evaluator → CLI). All 5 tasks green. Integration green. Then `-2^2` returned `unknown binary operator: ^`.

The lexer and the parser had `^` in their contracts. The evaluator's contract never asked for it. No per-task check could see it, because each task was correct against its own contract. The bug lived in the seam between tasks, and the functional overlap level cannot see it either: it runs those same commands.

loom closes that seam with two mechanisms:

- **Seam test.** The final task depends on all the others, consumes everything the plan promises through `exposes`/`uses`, implements nothing and writes an end-to-end test. Its command also becomes feature acceptance, so it runs twice: in its own room and on the integrated result.
- **Blind examiner.** A separate model writes tests from the public boundary only (signatures and examples), in a directory with no access to the implementation. Part of that suite is sealed and runs at delivery, so an agent cannot tune its code to tests it has seen.

Both are written by a model, so their quality is not guaranteed. If you declare an `acceptance.command`, the seam is yours.

## The product interface is a spec, not an agent

`loom.spec.yml` describes the feature, its requirements, rules, constraints and acceptance criteria. loom inspects the repository, generates internal task contracts, validates their graph, runs the work in isolation, integrates the changes and delivers a verified pull request.

```text
Requirements as Code
        ↓
Planning / Task Graph
        ↓
Internal Task Contracts
        ↓
Parallel Agents
        ↓
Task Verification
        ↓
Integration / Feature Acceptance
        ↓
PR
```

Agents are part of execution, not the product interface. Coordination happens through contracts, dependencies, interfaces, Git and tests.

## Quick start

New here? Run `loom tutorial` for a guided tour, and pick your language in `loom init` (or `loom language es`): what you read follows your language, what the models get is always English.

At the root of your project, create `loom.spec.yml`:

```yaml
feature: password recovery

requirements:
  functional:
    - request recovery by email
    - change the password using the token
  security:
    - single-use token

rules:
  - do not modify sessions

acceptance:
  - an expired token must be rejected
  - criterion: full flow
    command: go test ./... -run TestPasswordRecovery

constraints:
  dont_touch:
    - internal/session/**

ship: true
```

Then run:

```bash
loom up
```

Behind the scenes, loom:

1. reads `requirements`, `rules` and `acceptance`;
2. inspects the language, tests and conventions of the repository;
3. generates task contracts in `.loom/tasks/`;
4. builds and validates the task graph;
5. runs the tasks in isolated `git worktree`s;
6. verifies each task with executable commands and its gates;
7. integrates one clean commit per task, respecting dependencies;
8. runs the project suite on the integrated set;
9. runs the global feature acceptance commands;
10. creates the PR, or a local delivery if there is no remote.

You normally do not need to define tasks, files, agents, interfaces or per-task commands. The planner generates those details from the desired state and the repository. With `ship: true`, `up` goes all the way to delivery; without it, it stops after running the tasks.

Install:

```sh
curl -fsSL https://github.com/Pastranauwu/loom/releases/latest/download/install.sh | sh
# or: go install github.com/Pastranauwu/loom/cmd/loom@latest
```

## Two levels of specification

### Human Spec — `loom.spec.yml`

The recommended interface. It mainly describes **what the system must achieve**:

- `feature`: name of the change and default title of the delivery;
- `requirements`: a flat list or nested YAML categories;
- `rules`: rules shared by the whole feature;
- `acceptance`: textual criteria and global acceptance commands;
- `constraints.dont_touch`: paths forbidden to every contract of the feature;
- `ship`: deliver when done;
- advanced options such as `agents`, `agent` and `max_retries` / `max_lines`.

The parser accepts nested YAML for requirements and acceptance. The global constraints implemented today are limited to `constraints.dont_touch`; its globs are added to the `dont_touch` of every contract when the spec is applied, whether the task was written in the YAML or generated by the planner from requirements.

### Internal Task Contracts — `.loom/tasks/*.md`

The IR generated by the planner: how to run and verify each unit of work. They include:

- `title` and `why`;
- `done_when`;
- `only_touch` and `dont_touch`;
- `depends_on`;
- `exposes` and `uses`;
- `risks`, `weight` and `agent`;
- a retry limit and, optionally, a line limit chosen by the human.

They remain editable and runnable as an advanced interface. You can also write full tasks in the spec or manage contracts by hand.

```text
loom.spec.yml        → human source
.loom/tasks/*.md     → generated task IR
code + commits           → execution result
```

It is not a formal compiler: the planner uses a model and its contracts can be wrong. Deterministic checks decide what may advance.

## The spec is living state

The spec is the declared state of the system, not a disposable ticket. loom keeps the last applied hash per requirement, rule, acceptance and constraint in `.loom/state.json`. Edit the spec and run `loom apply --dry-run` to see the semantic delta (`+` added, `~` modified, `-` removed) without spending a token. A real `apply` or `up` sends the planner only that delta plus a compact map of the repository, and leaves what is already built and verified alone. Several specs can live side by side: `loom.spec.yml` plus `specs/*.yml`.

For large repositories, `loom graph` keeps an incremental index of exported symbols and imports in `.loom/repo-graph.json`. It re-parses only the files changed since the last indexed commit, and the planner and architect read a relevant slice of it instead of exploring the repository.

## Architecture and delegation

The planner uses `modelos.pesada` if there is no explicit model for the `planificador` role. In a single call it defines the architecture, file layout, responsibilities and contracts between modules, and proposes the tasks. These decisions stay in the notes of the contracts and are passed on to recursive subtasks. The instructions ask to assign the shared base to `architect` with weight `heavy`, and the already-defined implementation to `light` agents; the effective weights depend on the generated plan and your configuration.

The planner answers with `{"architecture": "decisions and file tree", "tasks": [...]}`. Arrays of contracts from earlier versions are still accepted, and so are the Spanish keys. Architectural decisions are instructions for agents; the scope, interface and test checks remain the executable gates.

With earlier tasks in the repo, the planner receives the id its first task will have and the signatures the earlier ones already expose, so `depends_on` and `uses` point to what really exists.

While planning, loom shows how long it has been running and what the model is doing: the commands it runs, the files it reads and how many tokens it wrote in each turn.

The planner's raw answer is saved in `.loom/plan-crudo.json`. If the run fails after planning (malformed JSON, invalid plan) and you repeat it without any contract having been written, loom reuses that answer instead of paying for another plan. To force a new one, delete that file.

New tasks have `max_lines: 0` (no cap). The model cannot impose a limit or change one you declared in the spec or contract. Existing contracts with a positive value keep that limit; you can set it to `0` to remove it. Token and attempt limits still apply.

If an attempt repeats exactly the previous failure without leaving code changes, the loop ends before spending the remaining attempts and records `no progress`. Two consecutive attempts with the same failure also end it, even if the code changed. Recursive recovery can then escalate the model; for normal tasks the diagnosis is available to fix the contract.

## Progressive disclosure

### Level 1 — normal

Just declare the outcome:

```yaml
feature: markdown notes

requirements:
  - create notes
  - edit notes
  - search notes
```

```bash
loom up
```

If the spec has requirements but no `tasks`, loom generates the whole task IR automatically. At this level `up` runs the tasks but does not create the PR unless you add `ship: true` or pass `--ship`.

### Level 2 — control

Add rules, acceptance, constraints and delivery when they matter:

```yaml
feature: markdown notes

requirements:
  functional:
    - create and edit notes
    - search by content
  security:
    - prevent paths outside the notes directory

rules:
  - local storage
  - keep compatibility with the current API

acceptance:
  - a search finds a note that was just edited
  - criterion: full notes workflow
    command: go test ./... -run TestNotesWorkflow

constraints:
  dont_touch:
    - internal/auth/**

ship: true
```

### Level 3 — advanced

Decide concrete tasks when you need to control the IR:

```yaml
feature: wake on lan with alexa
agents: 3
ship: true

tasks:
  - title: send magic packet over udp
    done_when: go test ./internal/wol/...
    only_touch: ["internal/wol/**"]
    exposes: ["wol.Send(mac, addr string) error"]
  - store the mac in json
  - title: alexa skill endpoint
    why: exposes the feature to automation
    done_when: go test ./internal/alexa/...
    only_touch: ["internal/alexa/**"]
    dont_touch: ["internal/auth/**"]
    depends_on: ["T-001"]
    uses: ["wol.Send(mac, addr string) error"]
```

A line like `- send magic packet over udp` is a quick task: the planner completes the contract. In a detailed task, loom keeps the fields you wrote and fills in the gaps. Specs with full tasks, quick tasks and manual contracts remain supported, but the recommended way to start is Requirements as Code.

## Automatic generation and acceptance

When there are `requirements` and no `tasks`, the planner receives:

- the feature and all requirements;
- the mandatory rules;
- the acceptance criteria;
- the detected language, test command and constitution;
- the forbidden zones and the scopes already taken.

Its output is contracts with verifiable commands, scopes, dependencies and interfaces. Then loom assigns ids, sanitizes impossible scopes and validates the graph before saving or running the tasks.

There are two forms of acceptance with different guarantees:

```yaml
acceptance:
  - an expired token must be rejected
  - criterion: full recovery
    command: go test ./... -run TestPasswordRecovery
```

- **Textual acceptance:** enters the planner's reasoning and must be covered by the plan. On its own it is not a deterministic gate.
- **Acceptance with `command`:** saved in `.loom/feature.json` and executed on the branch where all tasks were already integrated. A non-zero exit code blocks delivery.

If you need deterministic feature acceptance, declare an executable command. The text explains the intent; the command acts as the oracle.

**If you declare none, loom derives one.** When the plan has several chained tasks and the spec has no `command`, loom adds a final task that tests the seam: it depends on all of them, consumes everything the plan promises, implements nothing and writes tests in `test/integracion/`. Its command also becomes the feature acceptance, so it runs twice: in its own room and on the integrated set. The output shows it as `· T-00N tests the seam between tasks`.

### A green task does not imply a correct feature

Each contract keeps its own `done_when`, but a task can pass in isolation and break when combined with the others. That is why joint delivery adds verification on the integrated result:

```text
Task verification + per-task quality/security gates
        ↓
Integration
        ↓
Project test suite
        ↓
Feature acceptance commands
        ↓
PR
```

First each task passes its individual gate. Then loom integrates one commit per task, runs the project's `pruebas` command on the set and finally executes each `acceptance.command`. The PR is created only if everything is green.

The hole this closes: each `done_when` tests what its own contract asks, so a task can support a case its consumer never asked for and nobody exercises it. Five green tasks building a calculator left `-2^2` returning `unknown binary operator: ^`, because the operator was in the lexer's and parser's contract and not in the evaluator's. Only a test that enters through the final boundary catches it, and that is why one now always exists.

## Static analysis of the task graph

Before running agents, loom validates the IR whenever it already has the plan. Structural errors block the whole apply, before writing the tasks or spending implementation work:

- circular dependencies;
- dependencies that do not exist;
- interfaces in `uses` that nobody declares in `exposes`;
- interfaces incompatible with an exposed signature of the same name;
- the same interface exposed by more than one task;
- `only_touch` zones that may overlap.

It also emits warnings, not blocks, when:

- it does not recognize coverage of a requirement in the contracts;
- it does not recognize coverage of a textual acceptance criterion;
- there are several tasks and no global acceptance was declared.

Coverage is estimated from the text of titles, reasons, notes and commands.

## What it does, concretely

1. Reads the desired state from requirements.
2. Inspects the repository and generates a plan compatible with its stack.
3. Turns the plan into verifiable task contracts.
4. Analyzes dependencies, interfaces and scopes before running.
5. Freezes the relevant boundaries between tasks in `exposes`/`uses`.
6. Runs each task in an isolated worktree.
7. Reverts changes outside `only_touch`, even if the agent committed them.
8. Verifies through commands and exit codes, not the model's opinion. A command that exits with zero without running tests does not count as green.
9. Integrates the tasks in dependency order and tests the set again.
10. Runs feature acceptance and delivers the PR only if the gates pass.

In Go and Python, a blind examiner can write tests from the public boundary before the implementation. In tasks born from the skeleton it can also do so for TypeScript and JavaScript from signatures and `Cases:`; it works in a separate directory with no access to the room's code. In both paths it seals part of the suite for delivery. The individual gate checks rebase, history, noise, secrets, budget, interfaces, import rules, bisectability, hidden suite and handoff.

**Code for agents, not for people.** The code loom produces is meant to be read and maintained by agents. The prompts ask for dense code with no comments for humans, no dead code and no wrapper functions added only for readability, and the noise gate rejects a diff that adds commented-out code, `TODO`/`FIXME`/`HACK`/`NOTE` markers or comment blocks longer than two lines (compiler directives such as `//go:build` and `//nolint` are exempt).

**Context under control.** loom counts the context of each agent session. With claude, while a session uses less than `resume_below_pct` (default 70) of the model's window, the next attempt continues it with `--resume` and a short message instead of resending the whole prompt; above that, it starts a fresh session with the full prompt. `loom usage` shows the peak context and the resumes per task. opencode and codex only measure for now.

## Install

```sh
curl -fsSL https://github.com/Pastranauwu/loom/releases/latest/download/install.sh | sh
```

Leaves the binary in `~/.local/bin`. Alternative:

```sh
go install github.com/Pastranauwu/loom/cmd/loom@latest
```

loom ships no model. It drives a CLI you already have and pay for: [Claude Code](https://docs.anthropic.com/claude-code) (`claude`), [OpenCode](https://opencode.ai) (`opencode`) or [Codex](https://developers.openai.com/codex/cli) (`codex`). You need one installed and authenticated, plus `git`. For GitHub PRs you need `gh`; without an `origin` remote, loom creates the `loom/_entrega` branch and a local description in `.loom/pr/`.

`loom doctor` checks the environment's dependencies.

`loom archive` saves the already-tested spec in `.loom/historial/` with its result and the `why:` you declared, and empties it for the next feature: commits say what changed; the history says why it was asked for.

After archiving, an adjustment goes in a **new spec that contains only the change**, not the whole previous spec: what was archived is already built, and declaring it again would make loom plan it as if it were missing. The previous spec stays in `.loom/historial/` for reference.

## Commands

Main flow:

| Command | What it does |
|---|---|
| `loom ide` | Opens the workspace: a Claude session wired to loom over MCP, with the board, the map and the usage live beside it. |
| `loom up ["<request>"]` | Without a request, finds and applies the repo's spec; with text, generates a plan from that request. Then runs the tasks. `--ship` delivers. |
| `loom apply [-f file]` | Reads a spec, completes/generates contracts and saves them. `--dry-run` validates and shows the delta without spending tokens or writing; `--run` executes afterwards. |
| `loom board` | Shows ready, running, stopped and pending tasks. |
| `loom run [--retry]` | Runs pending tasks; `--retry` revives stopped ones, reusing their work. |
| `loom stop` | Stops the current run (also with `--background`) and its agents; whatever was running ends up stopped. |
| `loom ship T-001` | Passes the gate and delivers one task. |
| `loom ship --all` | Verifies and integrates all ready tasks, runs the global tests and creates a single PR. |
| `loom logs T-001` | Shows attempts and diagnostics of a task. |

Planning, diagnosis and operation:

| Command | What it does |
|---|---|
| `loom plan "<request>" [--approve]` | Generates a proposal of contracts. `--export-spec file.yml` exports it. |
| `loom graph` | Updates the incremental repo index in `.loom/repo-graph.json`. |
| `loom map` (alias `view`) | Draws the system without opening code: modules, the contracts each exposes and who consumes them, imports, active DNA and gate state. `--mermaid` exports a diagram for Markdown or a PR, `--json` the full structure. |
| `loom tutorial` | A paged guided tour of loom for new developers, in your language. |
| `loom language [en\|es]` | Sets the language of messages, help, the map and the tutorial. Prompts, spec and config keys always stay English. |
| `loom redteam [T-00N\|--all]` | A saboteur writes hostile tests against what a task exposes, in a throwaway worktree. Only a crash or race in the task's own code that reproduces twice is *confirmed*; invented assertions are just claims and broken tests are discarded. `--reopen` turns a confirmed crash into a failing test inside the task and reopens it. `redteam: warn\|block` in `config.yml` (or `loom ship --redteam`) runs it in the exit gate; `block` stops the PR only on a confirmed crash. |
| `loom sketch ["idea"]` | Interviews you with four edge-case questions and writes the spec. |
| `loom heal --from crash.log` | Reads a failure log, adds the missing rule and a reproducing acceptance criterion to the spec, and runs the corrective task. |
| `loom dna [add\|rm\|list]` | Picks design archetypes (`hexagonal`, `zero-deps`, `crash-early`, `functional-core`) injected into every prompt; `zero-deps` and `hexagonal` are also enforced by the exit gate. |
| `loom check T-001` | Runs the entry gate on a contract. |
| `loom ps` | Shows active tasks and worktrees, compose-style. |
| `loom standup` | Summarizes progress, blockers and collisions from artifacts, with no conversations between agents. |
| `loom report` | Shows the project's metrics and their trend. |
| `loom usage` | Shows consumption by windows and recorded spend per task, including peak context and resumes; USD is the list price reported by the CLI, not a subscription charge. |
| `loom doctor` | Verifies Git, configuration, credentials and executors. |
| `loom init` | Creates `.loom/` explicitly; `up` also prepares what is needed. |
| `loom constitution` | Generates `.loom/constitution.md`, which is incorporated into planning and prompts. |
| `loom skills sync` | Downloads the skills configured for the agents. |
| `loom task add\|edit\|rm\|list` | Manages contracts manually. |
| `loom task seal T-001` | Seals a hidden suite written by hand. |

All accept `--plain` for linear output and `--json` for structured output. In a terminal, where it applies, they use an interactive interface. The Spanish flags (`--agentes`, `--revisar`, `--integrar`, `--fondo`, `--reintentar`, `--todas`, `--ejecutor`, `--modelo`, `--aprobar`, `--forzar`, `--titulo`) remain as silent aliases of `--agents`, `--review`, `--merge`, `--background`, `--retry`, `--all`, `--executor`, `--model`, `--approve`, `--force` and `--title`.

Useful `up` variants:

```bash
loom up --ship                 # spec → tasks → run → delivery
loom up --agents 4             # force the run's parallelism
loom up --review               # create the PR and post a review of the diff
loom up --merge                # review and merge if no changes are requested
loom up --background           # leave the run in the background
loom up -f specs/auth.yml      # use a specific spec
```

`--review` and `--merge` imply the delivery phase. CLI flags win over the equivalent spec options.

### Working in the background

```text
$ loom up --ship --background
running in the background · pid 41287
log · .loom/corridas/2026-09-10T18-02-29.log
stop · loom stop · resume later · loom run --retry
```

Questions happen before the process is detached. If a run dies, `board` detects the stale heartbeat and lets you resume it with `run --retry`.

## Advanced contract format

Each task lives in `.loom/tasks/T-001.md`. `id`, `title` and `done_when` are mandatory when validating the contract:

```yaml
---
version: 1
id: T-001
title: export customers to CSV
why: support loses time copying data by hand
done_when: npm test -- export.spec.ts
only_touch: ["src/export/**"]
dont_touch: ["src/auth/**"]
depends_on: []
exposes: ["export.ToCSV(rows []Row) []byte"]
uses: []
risks: keep escapes and UTF-8 encoding
weight: light
agent: backend
max_retries: 3
max_lines: 200
---
Suggested approach for the implementation.
```

`done_when` must be executable, fail before the change and pass when the task is complete. The body after the frontmatter are notes for whoever implements; it does not replace the executable criterion.

The Spanish keys (`titulo`, `porque`, `listo_cuando`, `tocar_solo`, `no_tocar`, `depende_de`, `expone`, `usa`, `riesgos`, `peso`, `agente`, `limite_intentos`, `limite_lineas`) and weights (`liviana`, `media`, `pesada`) are still read, so existing projects keep working. loom writes the English ones.

An advanced spec can also include full contracts:

```yaml
version: 1
feature: customer export
agents: 2
ship: true
agent: backend
max_retries: 3
max_lines: 300
rules:
  - keep compatibility with the public API

tasks:
  - title: CSV serializer
    why: produces the downloadable format
    done_when: go test ./internal/export/... -run TestCSV
    only_touch: ["internal/export/**"]
    dont_touch: ["internal/auth/**"]
    exposes: ["export.ToCSV(rows []Row) []byte"]
    risks: escape commas, quotes and line breaks
    weight: medium
```

If no task carries an ID, references such as `T-001` in `depends_on` are resolved by position within that spec and then translated to the real IDs.

## Internal configuration

`up` creates `.loom/config.yml` when needed. Its keys are English (the old Spanish names are still read):

```yaml
base: main
language: en           # en | es: the language you read; prompts and keys stay English
tests: go test ./...
cli: claude
models:
  light: haiku
  medium: sonnet
  heavy: opus
strategy: balanced
agent_timeout: 1200
tests_timeout: 300
token_budget: 0
resume_below_pct: 70   # claude: resume the session below this % of the window (off to disable)
budget:
  claude: { 5h: 40000, weekly: 120000 }
forbidden_zones: ["go.sum", "migrations/**", ".github/**"]
test_patterns: ["*_test.go", "test/**", "*.spec.ts"]
agents:
  specialist: { provider: claude, model: sonnet, skills: ["python", "ml"] }
import_rules: ["api → domain → data"]
max_recursion: 0
dna: ["hexagonal", "zero-deps"]
redteam: off           # off | warn | block (a saboteur attacks each task before it ships)
```

Model selection, retries, budgets, timeouts, import rules and archetypes live here. The normal flow does not require you to manage them. The built-in archetypes are `ejecutor`, `backend`, `frontend`, `architect`, `tester` and `refactor`.

## When something fails

- **Invalid plan.** `apply` lists the conflicting cycle, dependency, interface or scope and writes no contract.
- **Coverage warning.** The analysis found no terms of the requirement or acceptance in the IR. It does not block: review the plan before running it.
- **Task rejected at entry.** Usually `done_when` already passes or the scope violates a protected zone. `loom check T-001` shows the cause.
- **Task stopped.** It ran out of attempts. Use `logs` and then `run --retry` to continue from its worktree.
- **Green without tests.** A command can exit with zero without running any test. loom detects several cases and stops the task instead of accepting it.
- **Red integration.** The tasks pass in isolation but the `pruebas` command fails on the set. No PR is created.
- **Red feature acceptance.** The `acceptance.command` failed on the integrated branch. The output shows the command and the error.
- **Exit gate blocked.** The first failed gate stops publication and keeps the exact reason.
- **Budget exceeded.** The message shows lines and limit. Tests are counted apart from solution code.

## Security

- The agent works in its own worktree and changes outside `only_touch` are reverted before verifying.
- Credentials are not deliberately incorporated into prompts or logs.
- Each task passes secret and noise scanning before entering delivery.
- `loom ship --dry-run` goes through the gates without publishing the PR.
- loom's only direct HTTP call is Claude's account usage (`api/oauth/usage`, spends no tokens, at most once every 5 min); the agent CLIs and `gh` do use the network on their own.

## Cost and models

Cost depends on the plan, the context size, the model and the retries. A stopped task can escalate its model and reuse earlier work. `presupuesto_tokens` and the per-window budgets let you cut before running out of quota; `loom usage` shows the recorded state. Continuing a claude session instead of resending the prompt also lowers input cost.

Model and agent details stay in `.loom/config.yml` or in the IR. They are not needed in the human spec unless you want to impose them.

## Honest limits

loom raises the level of evidence; it does not prove software correct.

- **Output quality depends on the requirements.** An omission or ambiguity can produce an incomplete plan and green code that does not solve the intent.
- **Textual acceptance is not a gate.** It helps the planner and generates coverage warnings, but only an executable `command` runs as deterministic global acceptance.
- **A wrong command can also lie.** If it checks too little, it passes without proving the feature; if it depends on the environment, it can fail correct code.
- **Contracts are generated by models.** They can split work badly, invent paths, choose weak tests or freeze wrong interfaces.
- **Static analysis is structural.** It detects cycles, broken references, inconsistent signatures and some overlaps; it does not prove semantic compatibility or real behavior coverage.
- **The seam test is written by a model.** It guarantees that an end-to-end test exists and runs on the integrated set, not that it is exhaustive. It is derived only in Go, Node and Python, and only when the spec does not already declare an `acceptance.command`: if you declare one, the seam is yours.
- **`done_when` must fail before the change.** A general suite that is already green does not prove that a new task exists.
- **The automatic exam does not cover every language or task.** Go and Python require an importable boundary; skeleton stubs can also be examined in TypeScript/JavaScript if the project has its toolchain. `package main`, Rust and old Node tasks without a skeleton contract stay outside the new flow.
- **The hidden suite depends on the examiner's answer.** If it does not produce the hidden block, that gate is skipped; the visible suite may still exist.
- **Hidden tests are separated, not hardened.** They live outside the worktree and carry a hash against accidental corruption, but they are not a cryptographic secret against an attacker with access to the repository.
- **Worktrees are not a security sandbox.** They isolate branches and directories; they do not isolate network, processes, system credentials or user permissions.
- **Agents and quotas are external.** A CLI with no login, no quota or down stops the run; loom diagnoses the problem, it does not remove it.
- **Context resume is claude-only for now.** opencode and codex do not expose sessions the same way, so they only measure context until their adapters support it.
- **The mature YAML interface applies to the human spec.** Contracts and other internal files still use loom's reduced parser.

## License

MIT.
