# loom architecture

How each piece works. This is the English translation of [ARQUITECTURA.md](ARQUITECTURA.md); the Spanish file is updated first, so if the two disagree, that one wins. The summary and the repo-wide rules live in the root `CLAUDE.md`; the warnings of each package, in its own `CLAUDE.md`.

Contract keys and flags are shown in English. Every one has a Spanish alias that keeps working (`done_when` / `listo_cuando`, `only_touch` / `tocar_solo`, `dont_touch` / `no_tocar`, `depends_on` / `depende_de`, `exposes` / `expone`, `uses` / `usa`, `weight` / `peso`). Go identifiers and package names are Spanish and are quoted as they appear in the code.

## Tasks as code and the task contract

Tasks are stored in `.loom/tasks/T-00N.md`.

```yaml
---
version: 1
id: T-001
title: export customers to CSV
why: support loses 3h/week copying by hand
done_when: npm test -- export.spec.ts        # REQUIRED: executable, must fail today
only_touch: ["src/export/**"]                # allowed globs
dont_touch: ["src/auth/**", "migrations/**"] # forbidden globs
depends_on: ["T-000"]                        # tasks that must be done first
exposes: ["export.ToCSV(rows []Row) []byte"] # public signatures promised
uses: ["config.Load(p string) error"]        # signatures consumed from other tasks
weight: light                                # light (haiku) | medium (sonnet) | heavy (opus)
agent: backend                               # archetype or role
max_retries: 3
max_lines: 200
---
Free notes: suggested approach for the executor.
```

## Requirements as code: the human spec (`loom.spec.yml`)

There are **two levels of specification**, and they are a pipeline, not alternatives: the human spec is the source, the task contracts are the generated IR.

```text
loom.spec.yml        → human source (WHAT must exist)
.loom/tasks/*.md     → generated task IR (HOW to execute and verify)
code + commits       → result of execution
```

### Level 1: human spec (the recommended interface)

```yaml
feature: password recovery

requirements:            # flat list or nested YAML categories
  functional:
    - request recovery by email
    - change the password using the token
  security:
    - single-use token

rules:                   # injected into the notes of every prompt
  - do not modify sessions

acceptance:
  - an expired token must be rejected       # textual: feeds the planner's reasoning
  - criterion: full flow                    # with command: deterministic oracle at integration
    command: go test ./... -run TestPasswordRecovery

constraints:
  dont_touch:
    - internal/session/**

ship: true               # `up` goes all the way to delivery
```

With `requirements` and no `tasks` (and with `up "<request>"`), `completarSpec` delegates to `planearRequirements` → `planearEsqueleto` (`cmd/loom/esqueleto.go`). See "The skeleton".

**Two forms of `acceptance` with different guarantees:**

- **Textual:** goes into the planner's prompt and must be covered by the plan. On its own it is **not** a deterministic gate; without recognizable coverage it comes out as a warning.
- **With `command`:** stored in `.loom/feature.json` (`spec.SaveFeatureState`) and run on the branch where every task has already been integrated. A non-zero exit stops the delivery.

`constraints.dont_touch` is applied in `Apply`, not in `Parse`: the globs are added to the `dont_touch` of **every** contract about to be written, whether it came from the YAML or from the planner. The human's restriction survives the trip from spec to IR.

The `architecture` and `delivery` fields are **reserved**: the parser accepts them and ignores them without error.

### Level 2: tasks written by hand in the spec (advanced interface, still supported)

1. **Quick mode:** one line per task (`- send magic packet over udp`). The planner fills in `done_when`, `only_touch`, dependencies and signatures, always respecting what the human wrote.
2. **Full mode:** a detailed list with global limits, shared rules, agents and `ship` configuration.
3. **Relative dependency resolution:** with no IDs assigned, `depends_on: ["T-001"]` is read relative to that spec, without colliding with tasks that already exist in the repo.

### The skeleton (`internal/esqueleto`, `planearEsqueleto`)

The large model does not hand out prose: it writes the **blueprint in code**, with no logic and no tests (every line it writes is paid at the expensive model's price; in one real run, an architect that also wrote tests and wiring was 70% of the spend). It runs with the `planificador` model, with write tools, in the room of the first task (`T-00N`), and leaves:

- structure, manifests, `.gitignore` and installed dependencies;
- `ARCHITECTURE.md` at the root: modules, responsibilities, allowed dependencies, data flow. It is the source of truth that the next change **evolves** (the prompt passes it along if it already exists);
- types, entities, interfaces and ports as **declarations** only;
- everything else as a **stub**, wiring included: exact signature, a contract comment (inputs, output, errors, what it calls and who uses it, and `Casos:` with 2 to 5 examples) and a body that throws `loom: sin implementar` (`esqueleto.Marca`).

**There are no stubs over existing code:** what already works is changed, not replaced. A task that touches files already present in the base commit carries its contract with `Casos:` in `como`, its `done_when` runs a new test of the new behavior, and it gets `notaCambio` instead of `notaRelleno` (`notaPara` decides by the marker). The prompt orders the agent to respect the stack, libraries and design system already there.

- **Docker on request:** with "with docker" / "con docker" in the spec, one Dockerfile per service, `compose.yaml` at the root (`docker compose up --build` brings everything up), `.env.example` and `.dockerignore`. Without that phrase it is neither required nor verified: a small app, a CLI or a library does not need it, and it cost the architect rounds.
- **Web interface:** the design system the project already has; only if there is none, Tailwind and the standard library of its framework, installed with its CLI (generated components, not tokens).

Tests are written by **each fill-in task** from the `Casos:` of its contract, with fakes for its dependencies (so the fill-in is a single parallel wave). A final task writes the end-to-end test: it depends on all the others and its `done_when` is `integracion`.

The architect answers with a JSON holding `verificar` (a build/typecheck that passes with the stubs), `integracion` (the end-to-end test), `pruebas` and `tareas` (one per stub, with the stub and its test file in `only_touch`). **`esqueleto.Problemas` verifies it without a model:** `ARCHITECTURE.md` exists, `verificar` passes, every task has `done_when` and `only_touch`, every non-test file in `only_touch` exists and holds at least one stub with the marker and a `Casos:` block (`contrato`), and some task has `integracion` as its `done_when`. The marker and the file's `Casos:` are required only in files that are **new** relative to `Verificacion.Base` (the commit the room started from); a change to an existing file requires `Casos:` in `como`. With docker: `compose.yaml`, `.dockerignore` and, if docker is installed, `docker compose config -q`.

It does not run the `done_when` commands (the tests do not exist yet), except `integracion`: if it fails today, some task must have it as `done_when`; if it already passes, it is the regression suite of an existing project and no task may use it (the entry gate would reject it as "already passes"). A purely visual change leaves `integracion` as a regression with no final task.

If something fails, the architect receives the list with the same prompt in front (cache) and fixes it in the same room (with claude it continues its own session through `--resume` and receives only the list), up to `correccionesEsqueleto` times. `room.Ensure` reuses the room: an interrupted skeleton is corrected, not redone.

On success: commit `wip: T-00N esqueleto`, state **done** and a contract with `done_when: <verificar>`. Each stub is a fill-in task with `depends_on: [T-00N]`, **no `exposes`/`uses`** (the compiler validates the signatures) and the `notaRelleno` note. `verificar`, `integracion` and (with docker installed) `docker compose build` become `acceptance.command` entries. `run` integrates the skeleton through `sembrarVerdesPrevias`, like any previously green task. The architect's log is in `.loom/runs/T-00N/esqueleto-N.log`.

### Static analysis of the task graph (`spec.ValidatePlan`)

Runs in `Apply` over the IR once IDs are assigned, **before** writing tasks or spending on implementation. An `Issue{Level:"error"}` aborts the whole `Apply`; a `"warning"` is only printed.

Errors (blocking): `cycle` (circular dependency), `missing_dependency`, `orphan_interface` (a `uses` nobody exposes), `incompatible_interface` (an exposed signature with the same name but a different signature), `duplicate_interface` (two tasks expose the same thing), `write_overlap` (`only_touch` globs that overlap).

Warnings (non-blocking): `requirement_coverage`, `acceptance_coverage` (no textual coverage recognized in titles, reasons, notes or commands) and `integration_test` (several tasks and no global acceptance). Coverage is estimated by matching words longer than 4 letters: it points at obvious gaps, it does **not** prove semantic correctness.

## The double gate

### Entry gate (`internal/gate`)

Before invoking the agent or spending a token:

1. Valid contract (`version: 1`, known fields).
2. `done_when` is executable and **fails today** (if it already passes, the task has no reason to exist).
3. `only_touch` does not overlap with active tasks in the same wave.
4. `only_touch` holds no forbidden zones (`migrations/**`, `go.sum`, CI, etc.).
5. `only_touch` does not point at test files (so the agent cannot alter tests to fake a green).
6. No orphan `uses` (it consumes no signature that no other task exposes).

### Exit gate (`internal/ship`)

A deterministic sequence of 9 to 10 steps in `loom ship`:

1. `base`: clean rebase onto the base branch.
2. `historial`: squashes the internal `wip:` commits into Conventional Commits with the trailer `Agent: <model>`.
3. `ruido`: scans for debug prints (`console.log`, `fmt.Println`), commented-out code blocks and temporary files.
4. `secretos`: detects private keys, API keys and plaintext credentials.
5. `presupuesto`: checks that lines and files respect `max_lines`.
6. `interfaces`: checks that the diff really implements what `exposes` promised.
7. `dependencias` (conditional): validates the import graph against `reglas_import`.
8. `bisectable`: checks that each commit compiles and passes the test suite on its own.
9. `handoff`: generates a deterministic report (what changed, what was NOT done, risks and verification).
10. `pr`: publishes to GitHub (`gh pr create`) or delivers to the local branch `loom/_entrega` with the description in `.loom/pr/`.

In the joint delivery (`ship --all` → `ship.EntregarTodas`) the sequence over the integrated result is: per-task gate → integration commit by commit → `integradas` step (the project's `pruebas` suite) → **`aceptación`** step (one per `acceptance.command` of the spec, read from `.loom/feature.json`) → `pr`. The first acceptance command that fails stops the delivery. This step **exists only in `--all`**: the `ship` of a single task has no integrated set to accept.

## Isolation and the work loop (`internal/loop`, `internal/room`)

- Each task runs in an isolated room: `~/.loom/rooms/<project>-<hash>/T-00N/` (`room.Dir`, outside the project tree), mounted with `git worktree` on the branch `loom/T-00N`.
- On each attempt:
  1. The prompt gets, first what is shared and then what belongs to the task: `skills.Base` (how to work, clean code in brief, no narration), the constitution, rules, shared architecture; then the skills the task declares in `skills:` (or those of its role if the contract has no such field), the contract, exposed/used interfaces, a trimmed tree and signatures, the budget and the error or diagnosis of the previous attempt.
  2. The agent (`claude`, `opencode` or `codex`) makes its changes.
  3. `revertFueraDeAlcance` reverts any file modified outside `only_touch` or inside `patrones_prueba`.
  4. A backup commit `wip: <id> intento <n>` is created.
  5. `done_when` runs.
  6. If it passes: the `revisor` (a model that judges intent) reviews the diff. If it asks for changes, the attempt is marked red and its critique goes into the next prompt.
  7. If it fails: the last lines of the error are captured and it retries, up to `max_retries`.
- **Heartbeat:** a goroutine refreshes `latido.json` every 15 seconds. If a process dies by SIGKILL (laptop suspend, dropped SSH), the heartbeat goes stale after 90 seconds and the system detects an interrupted run, which can be resumed with `run --retry`.

## Overlap detection in 3 levels (`internal/overlap`)

1. **Level 1 (textual):** `git merge-tree` between pairs of active branches.
2. **Level 2 (semantic):** exported symbols modified in common (extracted from `attempts.jsonl`).
3. **Level 3 (functional):** runs **after** the wave on suspicious green pairs. It builds the merge in a temporary worktree and runs the `done_when` of both tasks to catch the critical case: **two branches that are green apart and break together**.

## Blind examiner and sealed suite (`internal/examiner`, `internal/sealed`)

- Covers Go, Python, Rust (crates with a library) and, for skeleton tasks, TypeScript/JavaScript. A TS/JS task without a skeleton is examined if it has `exposes` and its `done_when` names its test file(s).
- Before the agent implements, `examiner.Rutas` derives one visible/hidden pair per test file named by `done_when` (or the language's default pair when none is named) and generates tests from the public boundary only (`exposes` or skeleton signatures and `Cases:`).
- All visible files land in a single `exam: suite visible` commit (70% of the tests); all hidden files (the remaining 30%) are sealed together with a hash in `.loom/sealed/<id>/` in the main repository and run only once, at the exit gate (`ship`). `loom task seal` accepts repeatable `--visible`/`--hidden` pairs on those same routes.
- Before the first constructor attempt, `loop` verifies that every test file named in `done_when` either exists or can be created by the constructor; if a forbidden test is missing, the task stops with zero paid attempts.

## Budget and rolling windows (`internal/ventanas`, `internal/budget`)

- AI providers cap spending in 5-hour, weekly and monthly windows.
- loom keeps a ledger in `~/.loom/ventanas.jsonl` (global to the machine, shared across projects). If a run is about to exceed the configured budget, it stops with a warning before the quota runs out.

## Background execution (`--background`)

- Available in `loom up --background` and `loom run --background`.
- It asks the interactive questions first; once the environment is ready, it detaches from the terminal (`setsid` on Unix, detached-process flags on Windows) and redirects output to `.loom/corridas/<date>.log`.
- It survives a closed terminal or a lost connection.

## Bridges (`loom wrap`)

- Source → manifest: `--cli` reads `--help` (or `man -P cat`, 16 KB), `--curl` and `--har` are reduced to calls with the shape of body and response (header secrets become `{variable}`); all three go through the planner (`wrap.Prompt`/`wrap.Parse`, answer saved in `.loom/wrap-crudo.json`). `--openapi` is converted by code (`wrap.FromOpenAPI`): only required parameters and required scalar fields of the body.
- Gate (`wrap.Verify`) before saving: names match `[a-z0-9_]`, a single `exec` or `http` per tool, a plain `bin` outside the list of shells and interpreters, every `{var}` is a required property of the `inputSchema`, http(s) url; smoke test with `--version`/`--help` (a missing binary is rejected, a silent one warns).
- Execution (`wrap.Invoke`): schema types checked, substitution in one pass and per argv element; in http, the url is escaped with `QueryEscape` and the body with JSON escaping.
- `loom mcp` rereads `.loom/bridges/*.json` on every request (`mcp.Serve(..., dyn)`); a dynamic tool never overrides a static one.

## Verification sandbox (bwrap)

- Every `done_when`, `pruebas`, acceptance command and red-team attack runs through `task.Shell`/`task.Argv`. With a usable bwrap (probed once): read-only root, a clean `/tmp`, the room and the shared `.git` writable, user caches mounted (`~/.cache`, `~/.npm`, `~/.cargo`, `~/go`...), and `--unshare-net` unless the task sets `network: true`. The skeleton and the joint delivery keep network access (they install and compile everything).
- Without bwrap, or with user namespaces blocked, it runs natively in the room with a warning. `sandbox: off` in `config.yml` disables it; `loom doctor` reports the state.

## Docker only on release

- The daily loop and a normal `ship` never build images. `loom ship --all --release` (or `--tag <version>`, which also leaves a local annotated tag) adds the `docker` step (`docker compose build`) over the integrated set, outside the sandbox.
