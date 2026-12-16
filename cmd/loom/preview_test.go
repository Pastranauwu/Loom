package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Pastranauwu/loom/internal/capturas"
	"github.com/Pastranauwu/loom/internal/config"
	"github.com/Pastranauwu/loom/internal/room"
	"github.com/Pastranauwu/loom/internal/state"
)

func TestModoVista(t *testing.T) {
	casos := []struct {
		cfg  config.Config
		modo string
	}{
		{config.Config{VistaPrevia: "./app", Pantallas: capturas.Pantallas{Levantar: "npm start"}}, "comando"},
		{config.Config{Pantallas: capturas.Pantallas{Terminal: "./tui"}}, "terminal"},
		{config.Config{Pantallas: capturas.Pantallas{Levantar: "npm start", URL: "http://localhost:$PORT"}}, "web"},
		{config.Config{}, "shell"},
	}
	for _, c := range casos {
		if m, _ := modoVista(c.cfg); m != c.modo {
			t.Errorf("%+v: modo %s, quería %s", c.cfg, m, c.modo)
		}
	}
}

func TestCarpetaArmada(t *testing.T) {
	root := t.TempDir()
	if d, base, err := carpetaArmada(root); err != nil || !base || d != root {
		t.Fatalf("sin nada: %s %v %v", d, base, err)
	}
	cuarto := filepath.Join(room.Dir(root), "T-001")
	_ = os.MkdirAll(cuarto, 0o755)
	if err := state.Save(root, state.State{ID: "T-001", Estado: state.Lista}); err != nil {
		t.Fatal(err)
	}
	if d, base, _ := carpetaArmada(root); base || d != cuarto {
		t.Fatalf("una lista: %s %v", d, base)
	}
	_ = os.MkdirAll(filepath.Join(room.Dir(root), "T-002"), 0o755)
	_ = state.Save(root, state.State{ID: "T-002", Estado: state.Lista})
	if _, _, err := carpetaArmada(root); err == nil {
		t.Fatal("dos listas sin integrar deberían pedir loom run")
	}
	integra := filepath.Join(room.Dir(root), "_integra")
	_ = os.MkdirAll(integra, 0o755)
	if d, _, _ := carpetaArmada(root); d != integra {
		t.Fatalf("con _integra: %s", d)
	}
}
