package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pastranauwu/loom/internal/config"
)

func repoFronteras(t *testing.T, archivos map[string]string) (string, string) {
	t.Helper()
	root := t.TempDir()
	if out, err := gitEn(root, "init", "-b", "main"); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	for rel, contenido := range archivos {
		escribirFronteras(t, root, rel, contenido)
	}
	if out, err := gitEn(root, "add", "-A"); err != nil {
		t.Fatalf("git add: %v\n%s", err, out)
	}
	if out, err := gitEn(root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-m", "init"); err != nil {
		t.Fatalf("git commit: %v\n%s", err, out)
	}
	out, err := gitEn(root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("git rev-parse: %v\n%s", err, out)
	}
	return root, strings.TrimSpace(out)
}

func escribirFronteras(t *testing.T, root, rel, contenido string) {
	t.Helper()
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(contenido), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFronterasDeSinModularMonolith(t *testing.T) {
	if f := fronterasDe(config.Config{DNA: []string{"crash-early"}}); f != nil {
		t.Fatal("fronterasDe con dna sin modular-monolith debe ser nil")
	}
}

func TestFronterasDeDetectaImportDeOtroModulo(t *testing.T) {
	root, base := repoFronteras(t, map[string]string{
		"go.mod":                          "module loom.test/m\n\ngo 1.22\n",
		"modules/a/a.go":                  "package a\n",
		"modules/a/internal/repo/repo.go": "package repo\n",
		"modules/b/b.go":                  "package b\n",
	})
	escribirFronteras(t, root, "modules/b/app/x.go", "package app\n\nimport _ \"loom.test/m/modules/a/internal/repo\"\n")

	f := fronterasDe(config.Config{DNA: []string{"modular-monolith"}})
	lineas := f(root, base)
	if len(lineas) != 1 {
		t.Fatalf("lineas = %q, quiero una violación", lineas)
	}
	if !strings.Contains(lineas[0], "modules/a/internal/repo") || !strings.Contains(lineas[0], "modules/b/app") {
		t.Fatalf("línea = %q, quiero el import y el archivo que lo rompe", lineas[0])
	}
}

func TestFronterasDeIgnoraViolacionPrevia(t *testing.T) {
	root, base := repoFronteras(t, map[string]string{
		"go.mod":                          "module loom.test/m\n\ngo 1.22\n",
		"modules/a/a.go":                  "package a\n",
		"modules/a/internal/repo/repo.go": "package repo\n",
		"modules/b/otro/y.go":             "package otro\n\nimport _ \"loom.test/m/modules/a/internal/repo\"\n",
	})
	escribirFronteras(t, root, "modules/b/app/x.go", "package app\n")

	f := fronterasDe(config.Config{DNA: []string{"modular-monolith"}})
	if lineas := f(root, base); len(lineas) != 0 {
		t.Fatalf("lineas = %q, quiero ninguna: la violación ya estaba en la base", lineas)
	}
}

func TestFronterasDeSinRepoGit(t *testing.T) {
	f := fronterasDe(config.Config{DNA: []string{"modular-monolith"}})
	if lineas := f(t.TempDir(), "HEAD"); lineas != nil {
		t.Fatalf("lineas = %q, quiero nil sin repo git", lineas)
	}
}
