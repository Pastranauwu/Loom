package tui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Pastranauwu/loom/internal/idioma"
)

func rgbColor(c [3]int) lipgloss.Color { return lipgloss.Color(mezclar(c, c, 0)) }

func pintar(ls []lineaSticker, ancho int) []string {
	out := make([]string, len(ls))
	for i, l := range ls {
		l.texto = cortarCeldas(l.texto, ancho)
		out[i] = lipgloss.NewStyle().Foreground(rgbColor(l.color)).MaxWidth(ancho).Render(l.texto)
	}
	return out
}

type (
	panelTick struct{}
	panelMapa string
	panelGit  string
)

// Panel is the browsable pane of loom ide: task board and repo map in one
// view, plus the git history (graph of every branch, with tags and merges).
// tab switches, j/k scroll, enter opens a task, esc goes back.
func Panel(root string, mapa func(ancho int) string, git func() string) error {
	m := panelModel{root: root, mapa: mapa, git: git}
	m.cargar()
	_, err := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion()).Run()
	return err
}

type panelModel struct {
	root        string
	mapa        func(ancho int) string
	git         func() string
	tab         int // 0 tareas, 1 mapa, 2 git
	gitTexto    []string
	filas       []Fila
	cursor      int
	detalleID   string
	detalle     []lineaSticker
	archivos    bool
	mapaTexto   []string
	offset      int
	ancho, alto int
}

func (m panelModel) Init() tea.Cmd { return tea.Batch(panelPulso(), m.pedirMapa(), m.pedirGit()) }

func (m panelModel) pedirGit() tea.Cmd {
	git := m.git
	if git == nil {
		return nil
	}
	return func() tea.Msg { return panelGit(git()) }
}

// reConvencional separa tipo, alcance, ruptura y asunto de un Conventional Commit.
var reConvencional = regexp.MustCompile(`^(feat|fix|perf|refactor|docs|test|build|ci|chore|style|revert|wip)(\(([^)]*)\))?(!)?: (.*)$`)

// tipoGit pinta el tipo con ancho fijo y color por peso: feat en el acento,
// fix en alerta, perf y test en espera, wip apagado, mantenimiento en la mezcla de
// alerta y espera, revert en tinta. Sin tipo, un punto.
func tipoGit(asunto string) string {
	m := reConvencional.FindStringSubmatch(asunto)
	if m == nil {
		return estiloApagado.Render(fmt.Sprintf("%-9s", "·")) + lipgloss.NewStyle().Foreground(tinta).Render(asunto)
	}
	color := tinta
	switch m[1] {
	case "feat":
		color = presion
	case "fix":
		color = alerta
	case "perf", "test":
		color = espera
	case "wip":
		color = apagado
	case "chore", "docs", "refactor", "build", "ci", "style":
		// el tema trae tres colores y los usan feat, fix y test: mantenimiento
		// va en la mezcla de alerta y espera para no confundirse con ellos
		color = lipgloss.Color(mezclar(rgb(temaActual.Alerta), rgb(temaActual.Espera), 0.5))
	}
	s := lipgloss.NewStyle().Foreground(color).Bold(m[1] == "feat" || m[1] == "fix").Render(fmt.Sprintf("%-9s", m[1]))
	if m[4] != "" {
		s += lipgloss.NewStyle().Foreground(alerta).Bold(true).Render("! ")
	}
	if m[3] != "" {
		s += estiloApagado.Render(m[3] + " ")
	}
	return s + lipgloss.NewStyle().Foreground(tinta).Render(m[5])
}

// pintarGit dibuja `git log --graph` con campos separados por \x1f
// (grafo, hash, fecha, refs %D, asunto): grafo con trazo de caja, un
// separador por día, hash corto, tipo del commit, asunto, ramas y tags.
func pintarGit(crudo string) []string {
	trazo := strings.NewReplacer("*", "●", "|", "│", "_", "─")
	var out []string
	dia := ""
	for _, l := range strings.Split(strings.TrimRight(crudo, "\n"), "\n") {
		c := strings.Split(l, "\x1f")
		g := trazo.Replace(c[0])
		if len(c) < 5 {
			out = append(out, estiloApagado.Render(g))
			continue
		}
		if c[2] != dia {
			dia = c[2]
			out = append(out, estiloApagado.Render(strings.ReplaceAll(g, "●", "│")+"── "+dia+" ──"))
		}
		g = estiloApagado.Render(strings.ReplaceAll(g, "●", estiloPresion.Render("●")))
		hash := c[1]
		if len(hash) > 4 {
			hash = hash[:4]
		}
		var refs string
		todas := strings.Split(strings.ReplaceAll(c[3], "HEAD -> ", ""), ", ")
		for _, r := range todas {
			_, local, remota := strings.Cut(r, "/")
			switch {
			case r == "" || r == "HEAD" || strings.HasSuffix(r, "/HEAD"):
			case remota && slices.Contains(todas, local): // origin/main junto a main
			case strings.HasPrefix(r, "tag: "):
				refs += " " + lipgloss.NewStyle().Foreground(fondo).Background(presion).Bold(true).Render(" "+strings.TrimPrefix(r, "tag: ")+" ")
			default:
				refs += " " + lipgloss.NewStyle().Foreground(espera).Render("‹"+r+"›")
			}
		}
		out = append(out, g+estiloApagado.Render(hash)+"  "+tipoGit(c[4])+refs)
	}
	return out
}

// pestanasPanel son las pestañas en orden; su índice es panelModel.tab.
func pestanasPanel() []string {
	return []string{conIcono(ic().Tareas, idioma.T("tareas")), conIcono(ic().Mapa, idioma.T("mapa")), conIcono(ic().Git, "git")}
}

func panelPulso() tea.Cmd {
	return tea.Tick(2*time.Second, func(time.Time) tea.Msg { return panelTick{} })
}

func (m panelModel) pedirMapa() tea.Cmd {
	ancho := max(m.ancho, 30)
	mapa := m.mapa
	return func() tea.Msg { return panelMapa(mapa(ancho)) }
}

func (m *panelModel) cargar() {
	if filas, err := Tablero(m.root); err == nil {
		m.filas = filas
		m.cursor = max(0, min(m.cursor, len(planas(filas))-1))
	}
	if m.detalleID != "" {
		m.detalle = detalleTarea(m.root, m.detalleID, m.ancho, m.archivos)
	}
}

// planas lists the selectable tasks in the order the board draws them.
func planas(filas []Fila) []Fila {
	var out []Fila
	for _, col := range columnas {
		for _, f := range filas {
			if f.Estado == col.estado {
				out = append(out, f)
			}
		}
	}
	return out
}

func (m panelModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch k := msg.(type) {
	case tea.WindowSizeMsg:
		m.ancho, m.alto = k.Width, k.Height
		return m, m.pedirMapa()
	case panelTick:
		m.cargar()
		return m, tea.Batch(panelPulso(), m.pedirMapa(), m.pedirGit())
	case panelMapa:
		m.mapaTexto = strings.Split(string(k), "\n")
	case panelGit:
		m.gitTexto = pintarGit(string(k))
	case tea.KeyMsg:
		return m.tecla(k.String()), nil
	case tea.MouseMsg:
		if k.Button == tea.MouseButtonWheelUp || k.Type == tea.MouseWheelUp {
			return m.tecla("rueda-arriba"), nil
		}
		if k.Button == tea.MouseButtonWheelDown || k.Type == tea.MouseWheelDown {
			return m.tecla("rueda-abajo"), nil
		}
		if (k.Button == tea.MouseButtonLeft && k.Action == tea.MouseActionPress) || k.Type == tea.MouseLeft {
			if k.Y == 0 {
				// "[" y luego cada pestaña con su relleno y un separador
				fin := 1
				for i, n := range pestanasPanel() {
					if fin += lipgloss.Width(n) + 3; k.X < fin || i == 2 {
						return m.tecla(fmt.Sprint(i + 1)), nil
					}
				}
			}
		}
	}
	return m, nil
}

func (m panelModel) tecla(t string) panelModel {
	if t == "ctrl+c" {
		return m
	}
	scroll := m.tab != 0 || m.detalleID != ""
	mover := func(d int) {
		if scroll {
			m.offset += d
		} else {
			m.cursor += d
		}
	}
	switch t {
	case "tab", "right", "l":
		m.tab, m.detalleID, m.offset = (m.tab+1)%3, "", 0
	case "left", "h":
		m.tab, m.detalleID, m.offset = (m.tab+2)%3, "", 0
	case "3":
		m.tab, m.detalleID, m.offset = 2, "", 0
	case "1":
		m.tab, m.detalleID, m.offset = 0, "", 0
	case "2":
		m.tab, m.detalleID, m.offset = 1, "", 0
	case "down", "j":
		mover(1)
	case "up", "k":
		mover(-1)
	case "rueda-abajo":
		mover(3)
	case "rueda-arriba":
		mover(-3)
	case "pgdown", " ":
		mover(max(m.alto-3, 1))
	case "pgup":
		mover(-max(m.alto-3, 1))
	case "g", "home":
		m.offset, m.cursor = 0, 0
	case "G", "end":
		m.offset, m.cursor = 1<<30, 1<<30
	case "enter":
		if m.tab == 0 && m.detalleID == "" {
			if ps := planas(m.filas); len(ps) > 0 {
				m.detalleID, m.offset, m.archivos = ps[m.cursor].ID, 0, false
				m.detalle = detalleTarea(m.root, m.detalleID, m.ancho, m.archivos)
			}
		}
	case "a":
		if m.detalleID != "" {
			m.archivos = !m.archivos
			m.detalle = detalleTarea(m.root, m.detalleID, m.ancho, m.archivos)
			m.offset = 0
		}
	case "esc", "backspace":
		m.detalleID, m.offset = "", 0
	}
	m.cursor = max(0, min(m.cursor, len(planas(m.filas))-1))
	// el tope va en el modelo: View recorta una copia, y un offset pasado
	// del final hacía que subir tardara tantas teclas como se bajó de más
	if m.detalleID != "" {
		_, m.offset = encajarDetalle(m.detalle, m.offset, max(m.alto-3, 1))
	} else if scroll {
		total := len(m.mapaTexto)
		if m.tab == 2 {
			total = len(m.gitTexto)
		}
		m.offset = max(0, min(m.offset, total-max(m.alto-3, 1)))
	}
	return m
}

func (m panelModel) View() string {
	ancho, cuerpoAlto := max(m.ancho, 20), max(m.alto-3, 1)
	pestana := func(n int, nombre string) string {
		nombre = strings.ToUpper(nombre)
		if m.tab == n {
			return lipgloss.NewStyle().Background(presion).Foreground(lipgloss.Color(temaActual.Fondo)).Bold(true).Padding(0, 1).Render(nombre)
		}
		return estiloApagado.Padding(0, 1).Render(nombre)
	}
	cab := estiloApagado.Render("[")
	for i, n := range pestanasPanel() {
		if i > 0 {
			cab += estiloApagado.Render("│")
		}
		cab += pestana(i, n)
	}
	cab += estiloApagado.Render("]")

	var lineas []string
	pie := idioma.T("tab cambia · j/k · enter detalle · esc")
	switch {
	case m.detalleID != "":
		ventana, _ := encajarDetalle(m.detalle, m.offset, cuerpoAlto)
		lineas = pintar(ventana, ancho)
		pie = idioma.T("j/k desplaza · a archivos · esc vuelve")
	case m.tab == 1:
		lineas = m.mapaTexto
		pie = idioma.T("tab cambia · j/k o rueda desplaza · g/G inicio/fin")
	case m.tab == 2:
		lineas = m.gitTexto
		pie = idioma.T("tab cambia · j/k o rueda desplaza · g/G inicio/fin")
		if len(lineas) == 0 {
			lineas = []string{estiloApagado.Render(idioma.T("sin historial de git"))}
		}
	default:
		lineas, m.offset = m.listaTareas(cuerpoAlto)
	}
	if m.detalleID != "" || m.tab != 0 {
		m.offset = max(0, min(m.offset, max(len(lineas)-cuerpoAlto, 0)))
	}
	fin := min(m.offset+cuerpoAlto, len(lineas))
	visibles := lineas[min(m.offset, fin):fin]
	for len(visibles) < cuerpoAlto {
		visibles = append(visibles, "")
	}
	cuerpo := lipgloss.NewStyle().MaxWidth(ancho).Render(strings.Join(visibles, "\n"))
	pie = cortarCeldas(pie, ancho)
	return cab + "\n\n" + cuerpo + "\n" + estiloApagado.MaxWidth(ancho).Render(pie)
}

// listaTareas draws the tasks grouped by state; the window follows the cursor.
func (m panelModel) listaTareas(alto int) ([]string, int) {
	// todo en una línea al ancho: los largos desbordaban la caja. Un
	// error es la causa de que se pare: va en rojo y con dos líneas
	var avance []string
	w := max(m.ancho, 20)
	lineas := leerAvance(m.root, 3)
	// la última línea dice cuánto lleva: pnpm o pip pasan minutos sin
	// escribir y su "0s ·" parecía colgado
	if fi, err := os.Stat(rutaAvance(m.root)); err == nil && len(lineas) > 1 && time.Since(fi.ModTime()) >= 5*time.Second {
		lineas[len(lineas)-1] += " · " + idioma.T("lleva") + " " + Duracion(time.Since(fi.ModTime()))
	}
	for i, l := range lineas {
		estilo := estiloApagado
		switch {
		case i == 0:
			avance = append(avance, lipgloss.NewStyle().Foreground(espera).Bold(true).Render(cortarCeldas(l, w)))
			continue
		case strings.Contains(l, "error ·"):
			estilo = lipgloss.NewStyle().Foreground(alerta)
		}
		// partida en filas y no cortada: el comando o el error largo es
		// justo lo que hay que leer
		ps := strings.Split(lipgloss.NewStyle().Width(w-2).Render(l), "\n")
		if len(ps) > 4 {
			ps = append(ps[:3], cortarCeldas(strings.Join(ps[3:], " "), w-2))
		}
		for _, p := range ps {
			avance = append(avance, estilo.Render("  "+strings.TrimRight(p, " ")))
		}
	}
	// ponytail: no valida que el pid siga vivo; preview --stop, stop y
	// ship borran la marca, una app que se cayó sola la deja
	var vista struct{ URL, Dir string }
	if b, err := os.ReadFile(filepath.Join(m.root, ".loom", "preview.json")); err == nil && json.Unmarshal(b, &vista) == nil {
		donde := vista.URL
		if donde == "" {
			donde = vista.Dir
		}
		avance = append(avance, lipgloss.NewStyle().Foreground(presion).Render(cortarCeldas(idioma.T("vista previa en")+" "+donde, w)))
	}
	if len(avance) > 0 {
		avance = append(avance, "")
	}
	if len(m.filas) == 0 {
		if len(avance) > 0 {
			return avance, 0
		}
		return []string{estiloApagado.Render(idioma.T("sin tareas · pídele a Claude un spec"))}, 0
	}
	sel := ""
	if ps := planas(m.filas); len(ps) > 0 {
		sel = ps[m.cursor].ID
	}
	var ls []lineaSticker
	lineaSel := 0
	for _, col := range columnas {
		var suyos []Fila
		for _, f := range m.filas {
			if f.Estado == col.estado {
				suyos = append(suyos, f)
			}
		}
		if len(suyos) == 0 {
			continue
		}
		ls = append(ls, lineaSticker{texto: fmt.Sprintf("%s %s · %d", glifoColumna(col.estado, col.glifo), idioma.T(col.nombre), len(suyos)), color: col.color})
		for _, f := range suyos {
			if f.ID == sel {
				lineaSel = len(ls)
			}
			ls = append(ls, filaConHijos(f, 0, sel)...)
		}
		ls = append(ls, lineaSticker{})
	}
	desde, hasta := ventana(lineaSel, len(ls), max(alto-len(avance), 1))
	return append(avance, pintar(ls[desde:hasta], max(m.ancho, 20))...), 0
}
