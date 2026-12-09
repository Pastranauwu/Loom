package main

import (
	"github.com/Pastranauwu/loom/internal/config"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestMarcarCorridaAnidada(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".loom"), 0o755); err != nil {
		t.Fatal(err)
	}
	soltarUp := marcarCorrida(root)
	soltarRun := marcarCorrida(root) // run adentro de up
	soltarRun()
	if _, err := os.Stat(corridaPath(root)); err != nil {
		t.Fatal("el run de adentro borró la marca de up")
	}
	soltarUp()
	if _, err := os.Stat(corridaPath(root)); !os.IsNotExist(err) {
		t.Fatal("up no soltó la marca al terminar")
	}
}

func TestTomarEntregaEsDeUnoALaVez(t *testing.T) {
	root := t.TempDir()
	soltar, err := tomarEntrega(root)
	if err != nil {
		t.Fatal(err)
	}
	// el mismo proceso (up que llama a ship) no se bloquea a sí mismo
	if _, err := tomarEntrega(root); err != nil {
		t.Fatalf("se bloqueó a sí mismo: %v", err)
	}
	soltar()
	// marca de un proceso muerto: se toma encima
	p := filepath.Join(root, ".loom", "entrega.pid")
	if err := os.WriteFile(p, []byte("999999999"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := tomarEntrega(root); err != nil {
		t.Fatalf("una marca rancia bloqueó la entrega: %v", err)
	}
}

// Repo que arrancó vacío: el package.json solo existe en el cuarto.
func TestPruebasDeLosCuartos(t *testing.T) {
	root := t.TempDir()
	cuarto := filepath.Join(root, ".loom", "rooms", "T-002")
	if err := os.MkdirAll(cuarto, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cuarto, "package.json"), []byte(`{"scripts":{"test":"node --test"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var cfg config.Config
	pruebasDeLosCuartos(root, &cfg, []string{"T-001", "T-002"})
	if cfg.Pruebas != "npm test" {
		t.Fatalf("pruebas = %q, quiero npm test", cfg.Pruebas)
	}
	// lo que el humano declaró no se pisa
	cfg.Pruebas = "make check"
	pruebasDeLosCuartos(root, &cfg, []string{"T-002"})
	if cfg.Pruebas != "make check" {
		t.Fatalf("pisó el comando del humano: %q", cfg.Pruebas)
	}
}

// Sin otra corrida viva nadie trabaja una tarea en_curso: tras un Ctrl-C
// el latido sigue fresco 90 s y `up` decía "sin tareas pendientes".
func TestOtraCorridaViva(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(corridaPath(root)), 0o755); err != nil {
		t.Fatal(err)
	}
	if otraCorridaViva(root) {
		t.Error("sin corrida.pid no hay otra corrida")
	}
	escribirPid := func(pid int) {
		if err := os.WriteFile(corridaPath(root), []byte(strconv.Itoa(pid)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	escribirPid(os.Getpid())
	if otraCorridaViva(root) {
		t.Error("esta misma corrida no es otra")
	}
	escribirPid(1 << 22) // por encima del pid máximo por defecto: no existe
	if otraCorridaViva(root) {
		t.Error("un pid muerto no es una corrida viva")
	}
}

// Un segundo run pisaba el pid del primero, se creía solo y retomaba
// sus tareas en_curso: dos agentes en el mismo cuarto.
func TestSegundaCorridaNoPisaALaPrimera(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(corridaPath(root)), 0o755); err != nil {
		t.Fatal(err)
	}
	otra := exec.Command("sleep", "30")
	otra.Args[0] = "loom-otra" // esLoom mira la línea de comando
	if err := otra.Start(); err != nil {
		t.Skip("sin sleep: ", err)
	}
	defer otra.Process.Kill()
	if err := os.WriteFile(corridaPath(root), []byte(strconv.Itoa(otra.Process.Pid)), 0o644); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100 && !esLoom(otra.Process.Pid); i++ {
		time.Sleep(10 * time.Millisecond) // la línea de comando tarda en aparecer
	}
	soltar := marcarCorrida(root)
	if !otraCorridaViva(root) {
		t.Fatal("la marca de esta corrida borró a la otra")
	}
	soltar()
	if pids := pidsDe(corridaPath(root)); len(pids) != 1 || pids[0] != otra.Process.Pid {
		t.Fatalf("al soltar quedó %v, quiero solo la otra", pids)
	}
}

// Dos corridas con la misma tarea pendiente la lanzaban las dos: mismo
// cuarto, mismo "intento 1" y el doble de tokens.
func TestReclamoDeTareaEsDeUnaSolaCorrida(t *testing.T) {
	root := t.TempDir()
	soltar, _ := reclamarTarea(root, "T-001")
	if soltar == nil {
		t.Fatal("sin dueño la tarea debe poder reclamarse")
	}
	marca := filepath.Join(root, ".loom", "runs", "T-001", "corriendo.pid")
	otra := exec.Command("sleep", "30")
	otra.Args[0] = "loom-otra"
	if err := otra.Start(); err != nil {
		t.Skip("sin sleep: ", err)
	}
	defer otra.Process.Kill()
	for i := 0; i < 100 && !esLoom(otra.Process.Pid); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if err := os.WriteFile(marca, []byte(strconv.Itoa(otra.Process.Pid)), 0o644); err != nil {
		t.Fatal(err)
	}
	if s, duena := reclamarTarea(root, "T-001"); s != nil || duena != otra.Process.Pid {
		t.Fatalf("otra corrida viva la tiene: quiero nil y su pid, dio %v", duena)
	}
	_ = otra.Process.Kill()
	_ = otra.Wait()
	s, _ := reclamarTarea(root, "T-001")
	if s == nil {
		t.Fatal("el reclamo de un proceso muerto se hereda")
	}
	s()
	if _, err := os.Stat(marca); !os.IsNotExist(err) {
		t.Error("al soltar la marca debe desaparecer")
	}
}
