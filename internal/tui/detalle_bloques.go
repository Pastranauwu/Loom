package tui

import (
	"strconv"
	"strings"

	"github.com/Pastranauwu/loom/internal/idioma"
	"github.com/Pastranauwu/loom/internal/loop"

	xansi "github.com/charmbracelet/x/ansi"
)

// anchoEtiqueta: celdas de la columna de etiquetas del detalle.
const anchoEtiqueta = 16

func motivoFallo(a loop.Attempt) string {
	limpio := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	if f := limpio(a.Fallo); f != "" {
		return f
	}
	if e := limpio(a.ErrorAgente); e != "" {
		return e
	}
	if a.Revision != nil && !a.Revision.Aprobada {
		if c := limpio(a.Revision.Cambios); c != "" {
			return idioma.T("el revisor pidió cambios: ") + c
		}
	}
	if len(a.RevertidosFueraDeAlcance) > 0 {
		if r := limpio(strings.Join(a.RevertidosFueraDeAlcance, ", ")); r != "" {
			return idioma.T("salió de su alcance: ") + r
		}
	}
	return idioma.T("falló sin motivo registrado")
}

// intentoAprobado dice si un intento quedó verde: salida 0 y, si hubo
// revisor, aprobado. Salida sin medir (nil) nunca es verde.
func intentoAprobado(a loop.Attempt) bool {
	if a.SalidaCodigo == nil || *a.SalidaCodigo != 0 {
		return false
	}
	return a.Revision == nil || a.Revision.Aprobada
}

// marcaIntento es el marcador que abre la línea de un intento: '✓' si
// aprobado y '✗' si no; con plano (salida sin glifos) "ok" y "x".
func marcaIntento(aprobado, plano bool) string {
	switch {
	case aprobado && plano:
		return "ok"
	case aprobado:
		return "✓"
	case plano:
		return "x"
	default:
		return "✗"
	}
}

// resumenIntento es la línea debajo del motivo: modelo, duración y costo,
// con las partes vacías omitidas.
func resumenIntento(a loop.Attempt) string {
	var partes []string
	if a.Modelo != "" {
		partes = append(partes, a.Modelo)
	}
	if !a.Inicio.IsZero() && !a.Fin.IsZero() && !a.Fin.Before(a.Inicio) {
		partes = append(partes, Duracion(a.Fin.Sub(a.Inicio)))
	}
	switch {
	case a.Tokens.CostoUSD > 0 && a.Tokens.CostoUSD < 0.01:
		partes = append(partes, "<0.01 USD")
	case a.Tokens.CostoUSD > 0:
		partes = append(partes, strconv.FormatFloat(a.Tokens.CostoUSD, 'f', 2, 64)+" USD")
	case a.Tokens.Entrada > 0 || a.Tokens.Salida > 0:
		partes = append(partes, strconv.Itoa(a.Tokens.Entrada)+"↑/"+strconv.Itoa(a.Tokens.Salida)+"↓ tokens")
	}
	return strings.Join(partes, " · ")
}

// cortarCeldas deja s en a lo sumo ancho celdas, con "…" si sobra;
// ancho <= 0 significa sin límite.
func cortarCeldas(s string, ancho int) string {
	if ancho <= 0 {
		return s
	}
	return xansi.Truncate(s, ancho, "…")
}

func encajarDetalle(ls []lineaSticker, desplazado, alto int) ([]lineaSticker, int) {
	if alto <= 0 || len(ls) <= alto {
		return ls, 0
	}
	visibles := max(alto-2, 1)
	tope := max(len(ls)-visibles, 0)
	desplazado = max(0, min(desplazado, tope))

	arriba, abajo := lineaSticker{}, lineaSticker{}
	if n := desplazado; n > 0 {
		arriba = lineaSticker{texto: "↑ " + strconv.Itoa(n) + idioma.T(" líneas más arriba"), color: rgbApagado}
	}
	if n := len(ls) - (desplazado + visibles); n > 0 {
		abajo = lineaSticker{texto: "↓ " + strconv.Itoa(n) + idioma.T(" líneas más abajo"), color: rgbApagado}
	}
	out := make([]lineaSticker, 0, visibles+2)
	out = append(out, arriba)
	out = append(out, ls[desplazado:desplazado+visibles]...)
	out = append(out, abajo)
	return out, desplazado
}
