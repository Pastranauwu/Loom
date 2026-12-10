package main

import (
	"github.com/Pastranauwu/loom/internal/config"
)

// fronterasDe is the boundary check the task loop gets in
// loop.Options.Fronteras: nil when modular-monolith is not in cfg.DNA, so
// the loop does nothing. The returned function looks at a room and the
// commit its attempt started from and returns the violation lines the
// attempt's diff introduced (fronteras.Mensaje of each), sorted.
//
// Idea: build the room's import graph with graph.Update(dir, tmp), where tmp
// is an os.MkdirTemp removed at the end (never write repo-graph.json into
// the room: the agent's commit would carry it); list the changed files with
// git diff --name-only base...HEAD in dir plus untracked files; then
// fronteras.Introducidas(fronteras.Violaciones(g, cfg.RaizDeModulos()),
// cambiados) mapped through fronteras.Mensaje. If the graph or git fails,
// it cannot verify: return nil (degrade open; the ship step still warns).
// Cases:
//   - cfg.DNA without modular-monolith → nil function
//   - room where the attempt adds modules/b/app/x.go importing <module>/modules/a/internal/repo → one line naming modules/a
//   - same import already present in a file the attempt did not touch → no lines
//   - dir that is not a git repo → nil, no panic
func fronterasDe(cfg config.Config) func(dir, base string) []string {
	panic("loom: sin implementar")
}
