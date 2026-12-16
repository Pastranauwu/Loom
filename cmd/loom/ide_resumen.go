package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/Pastranauwu/loom/internal/config"
	"github.com/Pastranauwu/loom/internal/idioma"
	"github.com/Pastranauwu/loom/internal/ship"
	"github.com/Pastranauwu/loom/internal/spec"
	"github.com/Pastranauwu/loom/internal/state"
	"github.com/Pastranauwu/loom/internal/task"
)

// ventanaChat es CLAUDE_CODE_AUTO_COMPACT_WINDOW de chatTechLead: el
// contexto al que claude compacta el chat del tech lead.
const ventanaChat = 120000

var noAlfanum = regexp.MustCompile(`[^a-zA-Z0-9]`)

// transcriptChat es la conversación más reciente de claude abierta en
// root (~/.claude/projects/<root con lo no alfanumérico como '-'>); ""
// si no hay. Los agentes corren en sus cuartos: aquí solo cae el chat.
func transcriptChat(root string) string {
	casa, _ := os.UserHomeDir()
	archivos, _ := filepath.Glob(filepath.Join(casa, ".claude", "projects", noAlfanum.ReplaceAllString(root, "-"), "*.jsonl"))
	mejor, cuando := "", int64(0)
	for _, a := range archivos {
		if fi, err := os.Stat(a); err == nil && fi.ModTime().UnixNano() > cuando {
			mejor, cuando = a, fi.ModTime().UnixNano()
		}
	}
	return mejor
}

// leerChat devuelve, del final del transcript, el contexto del último
// turno (entrada + caché) y los últimos mensajes del humano. Lee solo
// la cola: un chat largo pesa megas y la cabecera lo lee cada 2 s.
func leerChat(ruta string, cuantos int) (contexto int, humano []string) {
	f, err := os.Open(ruta)
	if err != nil {
		return 0, nil
	}
	defer f.Close()
	if fi, err := f.Stat(); err == nil && fi.Size() > 512<<10 {
		_, _ = f.Seek(fi.Size()-512<<10, io.SeekStart)
	}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 8<<20)
	for sc.Scan() {
		var l struct {
			Type    string `json:"type"`
			IsMeta  bool   `json:"isMeta"`
			Message struct {
				Content json.RawMessage `json:"content"`
				Usage   struct {
					In      int `json:"input_tokens"`
					Leida   int `json:"cache_read_input_tokens"`
					Escrita int `json:"cache_creation_input_tokens"`
				} `json:"usage"`
			} `json:"message"`
		}
		if json.Unmarshal(sc.Bytes(), &l) != nil || l.IsMeta {
			continue
		}
		switch l.Type {
		case "assistant":
			if u := l.Message.Usage; u.In+u.Leida+u.Escrita > 0 {
				contexto = u.In + u.Leida + u.Escrita
			}
		case "user":
			if t := textoHumano(l.Message.Content); t != "" {
				humano = append(humano, t)
			}
		}
	}
	if len(humano) > cuantos {
		humano = humano[len(humano)-cuantos:]
	}
	return contexto, humano
}

// textoHumano es lo que escribió el humano: sin resultados de
// herramientas ni las etiquetas que inyecta el CLI (<command-name>...).
func textoHumano(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		var partes []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		if json.Unmarshal(raw, &partes) != nil {
			return ""
		}
		for _, p := range partes {
			if p.Type == "text" {
				s += p.Text
			}
		}
	}
	s = strings.TrimSpace(s)
	if s == "" || strings.HasPrefix(s, "<") {
		return ""
	}
	return s
}

// avisoContexto es la derecha de la cabecera cuando al chat de claude
// le queda poco antes de compactar: ahí conviene uno nuevo con resumen
// (F5) en vez de cargar una compactación que lo vuelve a llenar.
func avisoContexto(root, cli string) string {
	if cli != "claude" {
		return ""
	}
	ruta := transcriptChat(root)
	if ruta == "" {
		return ""
	}
	n, _ := leerChat(ruta, 0)
	if pct := n * 100 / ventanaChat; pct >= 85 {
		return fmt.Sprintf(idioma.T("contexto %d%% · F5 chat nuevo con resumen"), pct)
	}
	return ""
}

func recortar(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// resumenSesion es el primer mensaje de un chat nuevo de loom ide (F5):
// qué se está haciendo, qué va y qué no, sacado de los artefactos y no
// de la memoria del chat anterior. Corto a propósito: reemplaza a una
// compactación de decenas de miles de tokens. Los últimos mensajes del
// humano solo salen si el chat que se cierra era claude (cli): es el único
// transcript que se sabe leer, y el de otro chat sería viejo.
func resumenSesion(root, cli string) string {
	var b strings.Builder
	b.WriteString("New loom ide chat; this is the state per loom, not a request. ")
	b.WriteString("Do not redo finished work; use loom_board and loom_map for detail. Greet the human in one line, in their language, and wait.\n")
	if specs := spec.FindAll(root); len(specs) > 0 {
		var rel []string
		for _, s := range specs {
			r, _ := filepath.Rel(root, s)
			rel = append(rel, r)
		}
		fmt.Fprintf(&b, "Spec: %s\n", strings.Join(rel, ", "))
	}
	if e, err := leerEstadoRepo(root); err == nil || e.Base != "" {
		fmt.Fprintf(&b, "Repo: %s\n", e.String())
	}
	if tareas, err := task.List(config.TasksDir(root)); err == nil && len(tareas) > 0 {
		sort.Slice(tareas, func(i, j int) bool { return tareas[i].ID < tareas[j].ID })
		if len(tareas) > 12 {
			fmt.Fprintf(&b, "Tasks (last 12 of %d):\n", len(tareas))
			tareas = tareas[len(tareas)-12:]
		} else {
			b.WriteString("Tasks:\n")
		}
		for _, t := range tareas {
			st, _ := state.Get(root, t.ID)
			linea := fmt.Sprintf("- %s %s: %s", t.ID, st.Estado, recortar(t.Titulo, 70))
			if st.Estado == state.Detenida {
				motivo := st.Pregunta
				if motivo == "" {
					motivo = st.UltimoError
				}
				linea += " · " + recortar(motivo, 120)
			}
			b.WriteString(linea + "\n")
		}
	}
	if a, ok := ship.LeerAceptacion(root); ok {
		if a.Aprobado {
			b.WriteString("Last ship --all: acceptance passed.\n")
		} else {
			fmt.Fprintf(&b, "Last ship --all: blocked · %s\n", recortar(a.Motivo, 160))
		}
	}
	if data, err := os.ReadFile(filepath.Join(root, ".loom", "avance.log")); err == nil {
		if l := strings.Split(strings.TrimSpace(string(data)), "\n"); l[len(l)-1] != "" {
			fmt.Fprintf(&b, "Last progress: %s\n", recortar(l[len(l)-1], 160))
		}
	}
	if ruta := transcriptChat(root); ruta != "" && cli == "claude" {
		if _, humano := leerChat(ruta, 3); len(humano) > 0 {
			b.WriteString("The human's last messages in the previous chat:\n")
			for _, h := range humano {
				b.WriteString("> " + recortar(h, 200) + "\n")
			}
		}
	}
	return b.String()
}
