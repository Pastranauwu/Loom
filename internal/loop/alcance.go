package loop

import (
	"os/exec"
	"strings"

	"github.com/Pastranauwu/loom/internal/config"
	"github.com/Pastranauwu/loom/internal/esqueleto"
	"github.com/Pastranauwu/loom/internal/task"
)

// topeListaArchivos: un repo más grande que esto no se lista entero; sale
// más caro mandarlo en cada turno que dejar que el agente busque.
const topeListaArchivos = 200

// alcancePara pega al final del prompt la lista de archivos del cuarto.
// Sin ella el agente abría cada intento explorando: en una corrida real, una
// mediana de 6 llamadas (ls, find, ARCHITECTURE.md) antes de la primera
// edición, y cada llamada es un turno que reenvía todo el contexto. El
// contenido de sus archivos no se pega: Edit exige haberlos leído con
// Read, así que se pagaría dos veces. Va al final: cambia entre intentos
// y no puede entrar en el prefijo común del caché.
func alcancePara(dir string) string {
	cmd := exec.Command("git", "ls-files", "-co", "--exclude-standard")
	cmd.Dir = dir
	out, err := cmd.Output()
	archivos := strings.Fields(string(out))
	if err != nil || len(archivos) == 0 || len(archivos) > topeListaArchivos {
		return ""
	}
	return "\nArchivos del repositorio (es todo lo que hay: no lo listes ni lo recorras):\n" + strings.Join(archivos, "\n") +
		"\nLee tus archivos y solo los de otros módulos que tu código llama. La arquitectura ya está resumida arriba.\n"
}

// stubsPendientes son los archivos del alcance (no de prueba) que todavía
// lanzan esqueleto.Marca: una prueba débil sale verde con el stub vivo
// y la app se cae recién al integrar. Sin tocar_solo no opina.
func stubsPendientes(dir string, tocarSolo []string) []string {
	if len(tocarSolo) == 0 {
		return nil
	}
	c := exec.Command("git", "grep", "-l", "-F", "--untracked", esqueleto.Marca)
	c.Dir = dir
	out, _ := c.Output() // sale 1 si no hay coincidencias
	var quedan []string
	for _, f := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if f != "" && !task.EsArchivoDePrueba(f) && config.MatchesAny(tocarSolo, f) {
			quedan = append(quedan, f)
		}
	}
	return quedan
}
