package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Pastranauwu/loom/internal/capturas"
	"github.com/Pastranauwu/loom/internal/config"
	"github.com/Pastranauwu/loom/internal/idioma"
	"github.com/Pastranauwu/loom/internal/room"
	"github.com/Pastranauwu/loom/internal/state"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"
)

// vistaPrevia es lo que queda abierto para que el humano vea la versión
// armada antes de entregar. Se guarda en .loom/preview.json para
// apagarla desde otro proceso (loom preview --stop, loom stop, ship).
type vistaPrevia struct {
	Modo    string `json:"modo"` // web | comando | terminal | shell
	Dir     string `json:"dir"`
	URL     string `json:"url,omitempty"`
	Pid     int    `json:"pid,omitempty"`
	Ventana string `json:"ventana,omitempty"` // ventana de tmux
	Log     string `json:"log,omitempty"`
}

func previewPath(root string) string { return filepath.Join(config.Dir(root), "preview.json") }

// modoVista elige cómo abrir la app: el comando propio de config manda
// (escritorio, juego), luego la TUI y la web declaradas; sin nada, una
// shell en la carpeta (CLI, librería).
func modoVista(cfg config.Config) (modo, comando string) {
	switch {
	case strings.TrimSpace(cfg.VistaPrevia) != "":
		return "comando", cfg.VistaPrevia
	case cfg.Pantallas.EsTerminal():
		return "terminal", cfg.Pantallas.Terminal
	case strings.TrimSpace(cfg.Pantallas.Levantar) != "" && strings.TrimSpace(cfg.Pantallas.URL) != "":
		// sin Rutas no hay capturas, pero la app se puede abrir igual
		return "web", cfg.Pantallas.Levantar
	}
	sh := os.Getenv("SHELL")
	if sh == "" {
		sh = "sh"
		if runtime.GOOS == "windows" {
			sh = "cmd"
		}
	}
	return "shell", sh
}

// carpetaArmada es lo que se entregaría hoy: _integra si existe; si no,
// el cuarto de la única tarea lista; si no hay nada sin entregar, la base.
func carpetaArmada(root string) (dir string, base bool, err error) {
	integra := filepath.Join(room.Dir(root), "_integra")
	if fi, err := os.Stat(integra); err == nil && fi.IsDir() {
		return integra, false, nil
	}
	var cuartos []string
	estados, _ := state.List(root)
	for _, s := range estados {
		c := filepath.Join(room.Dir(root), s.ID)
		if fi, err := os.Stat(c); s.Estado == state.Lista && err == nil && fi.IsDir() {
			cuartos = append(cuartos, c)
		}
	}
	switch len(cuartos) {
	case 0:
		return root, true, nil
	case 1:
		return cuartos[0], false, nil
	}
	return "", false, errors.New(idioma.T("varias tareas listas sin integrar · corre loom run para armarlas"))
}

func comandoShell(cmd string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		return exec.Command("cmd", "/c", cmd)
	}
	return exec.Command("sh", "-c", cmd)
}

// abrirVista abre la versión armada. Web y comando quedan vivos en
// segundo plano (fuera de la sesión de loom: no mueren con él); terminal
// y shell van en la terminal actual si la hay, o en una ventana de tmux.
func abrirVista(ctx context.Context, root string, cfg config.Config, interactiva bool) (vistaPrevia, error) {
	apagarVista(root)
	dir, base, err := carpetaArmada(root)
	if err != nil {
		return vistaPrevia{}, err
	}
	if base {
		out.Line(idioma.T("sin versión armada sin entregar · se abre la base"))
	}
	if !base {
		if err := room.InstalarDependencias(ctx, dir); err != nil {
			out.Line(idioma.T("aviso · dependencias sin instalar · %v"), err)
		}
	}
	modo, comando := modoVista(cfg)
	v := vistaPrevia{Modo: modo, Dir: dir}
	env := append(os.Environ(), room.Entorno(dir)...)

	if modo == "terminal" || modo == "shell" {
		if interactiva {
			c := comandoShell(comando)
			if modo == "shell" {
				c = exec.Command(comando)
				out.Line(idioma.T("estás en la versión armada · %s · sal con exit"), dir)
			}
			c.Dir, c.Env, c.Stdin, c.Stdout, c.Stderr = dir, env, os.Stdin, os.Stdout, os.Stderr
			_ = c.Run()
			return v, nil
		}
		if os.Getenv("TMUX") == "" {
			return v, fmt.Errorf(idioma.T("sin terminal ni tmux · abre una terminal y corre: cd %s && %s"), dir, comando)
		}
		args := []string{"new-window", "-P", "-F", "#{window_id}", "-n", "vista", "-c", dir}
		for _, e := range room.Entorno(dir) {
			args = append(args, "-e", e)
		}
		o, err := exec.Command("tmux", append(args, comando)...).Output()
		if err != nil {
			return v, fmt.Errorf(idioma.T("tmux no abrió la ventana · %v"), err)
		}
		v.Ventana = strings.TrimSpace(string(o))
		return v, guardarVista(root, v)
	}

	puerto, err := room.FreePort()
	if err != nil {
		return v, err
	}
	v.Log = filepath.Join(config.Dir(root), "preview.log")
	log, err := os.Create(v.Log)
	if err != nil {
		return v, err
	}
	defer log.Close()
	app := comandoShell(comando)
	app.Dir, app.Stdout, app.Stderr = dir, log, log
	app.Env = append(env, "PORT="+strconv.Itoa(puerto))
	app.SysProcAttr = desprender()
	if err := app.Start(); err != nil {
		return v, fmt.Errorf(idioma.T("no se pudo levantar la app · %w"), err)
	}
	v.Pid = app.Process.Pid
	// esperarla aquí la recoge si muere: suelta quedaba zombi y pasaba por viva
	murio := make(chan struct{})
	go func() { _ = app.Wait(); close(murio) }()
	if err := guardarVista(root, v); err != nil {
		return v, err
	}
	if modo == "comando" {
		// una app de escritorio no responde por http: basta con que siga viva
		select {
		case <-murio:
			apagarVista(root)
			return v, fmt.Errorf(idioma.T("la app se cerró al abrir · detalle en %s"), v.Log)
		case <-time.After(2 * time.Second):
		}
		return v, nil
	}
	v.URL = strings.ReplaceAll(cfg.Pantallas.URL, "$PORT", strconv.Itoa(puerto))
	if err := capturas.Esperar(ctx, v.URL); err != nil {
		apagarVista(root)
		return v, fmt.Errorf(idioma.T("la app no respondió en %s · %v · detalle en %s"), v.URL, err, v.Log)
	}
	// sin datos la app se ve vacía: la semilla de las capturas, si hay
	if s := strings.TrimSpace(cfg.Pantallas.Semilla); s != "" {
		sctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		c := exec.CommandContext(sctx, "sh", "-c", s)
		c.Dir, c.Stdout, c.Stderr = dir, log, log
		c.Env = append(append(app.Env, "BASE_URL="+v.URL), cfg.Pantallas.Credenciales()...)
		if err := c.Run(); err != nil {
			out.Line(idioma.T("aviso · la semilla falló · detalle en %s"), v.Log)
		}
		cancel()
	}
	return v, guardarVista(root, v)
}

func guardarVista(root string, v vistaPrevia) error {
	b, _ := json.Marshal(v)
	return os.WriteFile(previewPath(root), b, 0o644)
}

func leerVista(root string) (vistaPrevia, bool) {
	var v vistaPrevia
	b, err := os.ReadFile(previewPath(root))
	return v, err == nil && json.Unmarshal(b, &v) == nil
}

// vivaEn dice si pid sigue vivo y, en Linux, corriendo en dir: un pid
// viejo puede haberlo reusado otro proceso que no es nuestro.
func vivaEn(pid int, dir string) bool {
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	if p.Signal(syscall.Signal(0)) != nil {
		return false
	}
	if cwd, err := os.Readlink("/proc/" + strconv.Itoa(pid) + "/cwd"); err == nil {
		return cwd == dir
	}
	return true
}

// apagarVista cierra la vista previa abierta, si hay, y borra su marca.
// Devuelve si había algo que apagar.
func apagarVista(root string) bool {
	v, ok := leerVista(root)
	if !ok {
		return false
	}
	_ = os.Remove(previewPath(root))
	if v.Ventana != "" {
		return exec.Command("tmux", "kill-window", "-t", v.Ventana).Run() == nil
	}
	if v.Pid > 0 && vivaEn(v.Pid, v.Dir) {
		return pararProceso(v.Pid) == nil
	}
	return false
}

func newPreviewCmd() *cobra.Command {
	var parar bool
	cmd := &cobra.Command{
		Use:   "preview",
		Short: "abre la versión armada para revisarla antes de entregar",
		Long: "Abre lo que se entregaría hoy (_integra, o el cuarto de la única tarea lista).\n" +
			"Web (pantallas_levantar): queda en segundo plano y da la URL.\n" +
			"Escritorio u otro (vista_previa en config.yml): queda abierta en segundo plano.\n" +
			"TUI (pantallas_terminal) o nada declarado (una shell): en esta terminal, o en una ventana de tmux.\n" +
			"Si no convence, agrega tareas y corre loom run; si sí, loom ship --all. ship y loom stop la apagan.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := projectRoot()
			if err != nil {
				return err
			}
			if parar {
				if apagarVista(root) {
					out.Line(idioma.T("vista previa apagada"))
				} else {
					out.Line(idioma.T("no hay vista previa abierta"))
				}
				return nil
			}
			cfg, err := config.Load(root)
			if err != nil {
				return err
			}
			interactiva := term.IsTerminal(os.Stdin.Fd())
			v, err := abrirVista(cmd.Context(), root, cfg, interactiva)
			if err != nil {
				return err
			}
			switch {
			case v.URL != "":
				out.Line(idioma.T("vista previa en %s · apágala con loom preview --stop"), v.URL)
				if u := cfg.Pantallas.Usuario; u != "" {
					out.Line(idioma.T("usuario %s · clave %s"), u, cfg.Pantallas.Clave)
				}
			case v.Ventana != "":
				out.Line(idioma.T("vista previa en la ventana de tmux «vista» · %s"), v.Dir)
			case v.Pid > 0:
				out.Line(idioma.T("vista previa abierta · %s · apágala con loom preview --stop"), v.Dir)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&parar, "stop", false, "apaga la vista previa abierta")
	return cmd
}
