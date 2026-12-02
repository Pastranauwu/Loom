# Contributing to loom

Thanks for looking. loom is a Go CLI (1.22+, static binary, no CGO).

## Build and test

```sh
go build -o loom ./cmd/loom
go vet ./...
go test ./...
```

Both `vet` and `test` must pass; CI runs them on every pull request.

Some tests skip when a tool is missing, they do not fail:

- screenshot tests need a headless browser: `npx --yes playwright install chromium-headless-shell`
- the IDE layout tests need `tmux`
- the sandbox uses `bwrap` when available and falls back to native execution

`loom doctor` reports what your machine has.

## Where things live

- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md): how each piece works.
- `CLAUDE.md` at the root: the rules that apply everywhere in the repo.
- `internal/<package>/CLAUDE.md` and `cmd/loom/CLAUDE.md`: the warnings of each package. Read the one for the package you touch before changing it.
- [docs/ROADMAP.md](docs/ROADMAP.md): what is pending.

## Language

The project started in Spanish. Package names, many identifiers, code comments and the internal docs are in Spanish; user-facing keys and flags are English by default with Spanish aliases (`done_when` / `listo_cuando`). Keep the language of the file you are editing. Issues and pull requests are welcome in English or Spanish.

## Rules that reviewers will check

These come from the root `CLAUDE.md`; the short version:

- **Verification is code, not a model.** Nothing new may depend on a prompt being obeyed. What matters is enforced by code.
- **Anything that decides "green" from an exit code goes through `loop.SinPruebas`.** A command that exits 0 without running tests is not green.
- **Anything that runs `done_when`, tests or acceptance uses `task.Shell` or `task.Argv`.** Never a hand-written `sh -c`: those helpers apply the sandbox and detach stdin.
- **What cannot be verified degrades in the open.** Warn and continue; never skip silently.
- **Use `room.Dir(root)`,** never a hand-built room path.
- **Look up checks and issues by name or `Code`,** never by index.
- **Two parsers, two territories:** `yaml.v3` for the human spec, `internal/kv` for contract frontmatter and config. Do not add a third.
- **No new heavy dependencies and nothing that listens on the network.**
- **Error messages:** lowercase, no trailing period, no apologies, what happened and what to do (`task rejected · done_when not executable · edit T-001 and retry`).
- **Output:** every command supports `--plain` and `--json`. No emojis.

## Pull requests

- One change per pull request, with a test that fails without it.
- [Conventional Commits](https://www.conventionalcommits.org) (`feat:`, `fix:`, `chore:`), in English.
- A new warning about a package goes in that package's `CLAUDE.md`: the rule, the function and one line of why.
- User-visible changes get a line in `CHANGELOG.md`.
- Scope decisions listed under "Decisiones de alcance" in the root `CLAUDE.md` (for example: no Homebrew, textual acceptance is not a gate) are settled. Open an issue before sending code that reopens one.

## Reporting bugs

Open an issue with the loom version (`loom --version`), your OS, the executor (`claude`, `opencode` or `codex`), the command you ran and the output. The files under `.loom/runs/<task>/` usually hold the answer; attach the relevant log after removing anything private.

Security problems: see [SECURITY.md](SECURITY.md).
