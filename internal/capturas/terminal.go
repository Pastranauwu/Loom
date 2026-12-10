package capturas

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Pastranauwu/loom/internal/idioma"
)

// TamaniosTerminal son las terminales en que se captura una TUI: la
// mínima clásica y una holgada.
var TamaniosTerminal = []struct{ Ancho, Alto int }{{80, 24}, {120, 40}}

// CapturarTerminal corre p.Terminal en un tmux propio a cada tamaño y
// guarda la pantalla en texto: la inicial y, por cada ruta, la que queda
// tras mandarle esas teclas desde cero. Texto y no imagen: el revisor lo
// lee barato y ve el recorte o el desborde carácter por carácter.
//
// ponytail: si loom muere a mitad, el servidor tmux privado queda vivo
// hasta que su app termine; matarlo con el padre si molesta.
func CapturarTerminal(ctx context.Context, dir string, p Pantallas, env []string, outDir string) ([]string, error) {
	if _, err := exec.LookPath("tmux"); err != nil {
		return nil, errors.New(idioma.T("sin tmux · instálalo para capturar la interfaz de terminal"))
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}
	registro, err := os.Create(filepath.Join(outDir, "app.log"))
	if err != nil {
		return nil, err
	}
	defer registro.Close()
	envApp := append(append(append([]string{}, os.Environ()...), env...), p.Credenciales()...)
	if strings.TrimSpace(p.Semilla) != "" {
		_ = auxiliar(ctx, dir, p.Semilla, envApp, registro, 2*time.Minute)
	}
	// sin barra de estado: la pantalla es la de la app, fila por fila
	conf := filepath.Join(outDir, "tmux.conf")
	if err := os.WriteFile(conf, []byte("set -g status off\nset -g remain-on-exit on\n"), 0o644); err != nil {
		return nil, err
	}
	sock := fmt.Sprintf("loom-cap-%d", os.Getpid())
	tmux := func(args ...string) (string, error) {
		c := exec.CommandContext(ctx, "tmux", append([]string{"-L", sock, "-f", conf}, args...)...)
		b, err := c.CombinedOutput()
		return string(b), err
	}
	defer tmux("kill-server")

	pantallas := append([]string{""}, p.Rutas...)
	var fotos []string
	for i, teclas := range pantallas {
		for _, t := range TamaniosTerminal {
			s := fmt.Sprintf("c%d-%dx%d", i, t.Ancho, t.Alto)
			args := []string{"new-session", "-d", "-s", s, "-x", fmt.Sprint(t.Ancho), "-y", fmt.Sprint(t.Alto), "-c", dir}
			for _, e := range env {
				args = append(args, "-e", e)
			}
			for _, e := range p.Credenciales() {
				args = append(args, "-e", e)
			}
			if o, err := tmux(append(args, p.Terminal)...); err != nil {
				return fotos, fmt.Errorf(idioma.T("no se pudo abrir la terminal · %s"), strings.TrimSpace(o))
			}
			pantalla := quieta(ctx, tmux, s)
			if f := strings.Fields(teclas); len(f) > 0 {
				if o, err := tmux(append([]string{"send-keys", "-t", s}, f...)...); err != nil {
					fmt.Fprintf(registro, "loom: teclas %q · %s\n", teclas, o)
				}
				pantalla = quieta(ctx, tmux, s)
			}
			tmux("kill-session", "-t", s)
			if strings.Contains(pantalla, "Pane is dead") {
				return fotos, fmt.Errorf(idioma.T("la app murió al arrancar · revisa %s"), registro.Name())
			}
			foto := filepath.Join(outDir, fmt.Sprintf("%02d-%s-%dx%d.txt", i, nombre(teclas), t.Ancho, t.Alto))
			if err := os.WriteFile(foto, []byte(pantalla), 0o644); err != nil {
				return fotos, err
			}
			fotos = append(fotos, foto)
		}
	}
	return fotos, nil
}

// quieta espera a que la pantalla deje de cambiar (dos lecturas iguales
// tras al menos un segundo, diez como mucho) y la devuelve. Una pantalla
// en blanco no cuenta como quieta: la app que tarda en pintar daba dos
// lecturas vacías iguales y se fotografiaba la nada.
func quieta(ctx context.Context, tmux func(...string) (string, error), s string) string {
	var antes string
	inicio := time.Now()
	for {
		time.Sleep(300 * time.Millisecond)
		ahora, _ := tmux("capture-pane", "-p", "-t", s)
		if (ahora == antes && strings.TrimSpace(ahora) != "" && time.Since(inicio) > time.Second) || time.Since(inicio) > 10*time.Second || ctx.Err() != nil {
			return ahora
		}
		antes = ahora
	}
}
