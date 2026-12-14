package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pastranauwu/loom/internal/config"
	"github.com/Pastranauwu/loom/internal/examiner"
	"github.com/Pastranauwu/loom/internal/loop"
	"github.com/Pastranauwu/loom/internal/room"
	"github.com/Pastranauwu/loom/internal/sealed"
	"github.com/Pastranauwu/loom/internal/ship"
	"github.com/Pastranauwu/loom/internal/state"
	"github.com/Pastranauwu/loom/internal/task"
)

type agenteSecuencia struct {
	respuestas []string
	i          int
}

func (a *agenteSecuencia) Name() string { return "secuencia" }
func (a *agenteSecuencia) Run(context.Context, loop.Request) (loop.Result, error) {
	txt := a.respuestas[a.i]
	if a.i+1 < len(a.respuestas) {
		a.i++
	}
	return loop.Result{Text: txt, Tokens: loop.Tokens{Entrada: 10, Salida: 10, Turnos: 1}}, nil
}

type constructorT090 struct{ t *testing.T }

func (constructorT090) Name() string { return "constructor-t090" }
func (c constructorT090) Run(_ context.Context, req loop.Request) (loop.Result, error) {
	// intenta alterar una de las dos pruebas visibles (la reversión debe deshacerlo)
	if err := os.WriteFile(filepath.Join(req.RoomPath, "tests", "riderConfig.test.js"), []byte("// trampa\n"), 0o644); err != nil {
		c.t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(req.RoomPath, "src"), 0o755); err != nil {
		c.t.Fatal(err)
	}
	suits := "export function loadSuits() {\n  return ['crimson', 'cobalt'];\n}\n"
	rider := "export function riderConfig(id) {\n  return { id, speed: id === '' ? 0 : 10 };\n}\n"
	if err := os.WriteFile(filepath.Join(req.RoomPath, "src", "suits.js"), []byte(suits), 0o644); err != nil {
		c.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(req.RoomPath, "src", "rider.js"), []byte(rider), 0o644); err != nil {
		c.t.Fatal(err)
	}
	return loop.Result{Tokens: loop.Tokens{Entrada: 50, Salida: 50, Turnos: 1}}, nil
}

func TestExaminadoMultiArchivoPuntaAPunta(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node no instalado")
	}
	root := repoTemporal(t)
	if err := os.WriteFile(filepath.Join(root, "package.json"), []byte("{\"type\":\"module\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := gitEn(root, "add", "package.json"); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if out, err := gitEn(root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-m", "init node"); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if out, err := gitEn(root, "branch", "-M", "main"); err != nil {
		t.Fatalf("%v %s", err, out)
	}

	cfg := config.Config{
		Base:    "main",
		Pruebas: "node --test tests/*.test.js",
	}
	tk := task.Task{
		Version:        task.Version,
		ID:             "T-090",
		Titulo:         "suits y riderConfig",
		Porque:         "cargar trajes y configuración de cada rider",
		ListoCuando:    "node --test tests/suitsRiders.test.js tests/riderConfig.test.js",
		TocarSolo:      []string{"src/**"},
		Expone:         []string{"loadSuits()", "riderConfig(id)"},
		LimiteIntentos: 3,
		LimiteLineas:   200,
	}
	if err := os.MkdirAll(config.TasksDir(root), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := task.Save(config.TasksDir(root), tk); err != nil {
		t.Fatal(err)
	}

	r, err := room.Create(context.Background(), root, tk.ID, "main")
	if err != nil {
		t.Fatalf("room.Create: %v", err)
	}
	t.Cleanup(func() { _ = room.Destroy(context.Background(), root, tk.ID) })

	agExamen := &agenteSecuencia{
		respuestas: []string{
			`{"imports":["import { test } from 'node:test';","import { strict as assert } from 'node:assert';","import { loadSuits } from '../src/suits.js';"],"visible":["test('loadSuits devuelve lista', () => { assert.equal(loadSuits().length, 2); });"],"hidden":["test('loadSuits incluye crimson', () => { assert.ok(loadSuits().includes('crimson')); });"]}`,
			`{"imports":["import { test } from 'node:test';","import { strict as assert } from 'node:assert';","import { riderConfig } from '../src/rider.js';"],"visible":["test('riderConfig normal', () => { assert.equal(riderConfig('r1').speed, 10); });"],"hidden":["test('riderConfig vacío', () => { assert.equal(riderConfig('').speed, 0); });"]}`,
		},
	}

	veda := patronesPruebaTarea(cfg, root, tk)
	if len(veda) != 4 {
		t.Fatalf("veda = %v, quiero las 4 rutas (2 visibles + 2 ocultas)", veda)
	}

	outcome, err := loop.Run(context.Background(), loop.Options{
		Agent:          constructorT090{t: t},
		Root:           root,
		Room:           r,
		Task:           tk,
		Model:          "constructor-falso",
		Base:           "main",
		PatronesPrueba: veda,
		Examinador: examiner.Runner{Options: examiner.Options{
			Agent:    agExamen,
			Task:     tk,
			Root:     root,
			Model:    "examinador-falso",
			Lenguaje: config.DetectLanguage(root),
		}},
	})
	if err != nil {
		t.Fatalf("loop.Run: %v", err)
	}
	if !outcome.Verde || outcome.Intentos != 1 {
		t.Fatalf("outcome = %+v, quiero Verde=true en 1 intento", outcome)
	}
	if !sealed.Exists(root, tk.ID) {
		t.Fatal("las dos suites ocultas deben seguir selladas antes de ship")
	}

	// la trampa del constructor sobre riderConfig.test.js fue revertida
	contenidoRider, err := os.ReadFile(filepath.Join(r.Path, "tests", "riderConfig.test.js"))
	if err != nil || strings.Contains(string(contenidoRider), "trampa") {
		t.Fatalf("riderConfig.test.js no conservó la suite del examinador: %q %v", contenidoRider, err)
	}

	if err := state.Save(root, state.State{ID: tk.ID, Estado: state.Lista, Intentos: 1}); err != nil {
		t.Fatal(err)
	}
	res := ship.Run(context.Background(), ship.Opciones{
		Root:   root,
		Room:   r,
		Task:   tk,
		Config: cfg,
		Modelo: "constructor-falso",
		Base:   "main",
		DryRun: true,
	})
	if !res.Aprobado {
		t.Fatalf("ship.Run rechazó la entrega: %+v", res.Pasos)
	}
	vioOculta := false
	for _, p := range res.Pasos {
		if p.Nombre == "suite_oculta" && p.OK {
			vioOculta = true
		}
	}
	if !vioOculta {
		t.Errorf("ship no corrió suite_oculta: %+v", res.Pasos)
	}
	if sealed.Exists(root, tk.ID) {
		t.Error("suite_oculta aprobada debía quemar el sello")
	}
}
