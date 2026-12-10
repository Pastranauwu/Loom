package tui

import (
	"github.com/Pastranauwu/loom/internal/loop"
)

// anchoEtiqueta: celdas de la columna de etiquetas del detalle.
const anchoEtiqueta = 16

// motivoFallo es la primera línea de un intento fallido: por qué falló,
// en palabras, sin el marcador (quien dibuja antepone '✗' o 'x').
// Recibe el intento tal como viene de attempts.jsonl; nunca falla.
// La usa detalleTarea (detalle.go) por cada intento no aprobado.
// Idea:
// - orden de preferencia: Fallo, ErrorAgente, Revision.Cambios (si
//   Revision != nil y no aprobada), RevertidosFueraDeAlcance
// - cada candidato con strings.TrimSpace y espacios internos colapsados
//   (strings.Fields + Join); vacío tras recortar = no cuenta
// - revertidos: idioma.T("salió de su alcance: ") + rutas unidas por ", "
// - revisor: idioma.T("el revisor pidió cambios: ") + Cambios
// - sin ninguno: idioma.T("falló sin motivo registrado")
// - no envuelve ni recorta: eso lo hace quien dibuja (envolver)
// Casos:
// - Fallo "  --- FAIL: TestX  " y ErrorAgente "boom" → "--- FAIL: TestX"
// - Fallo "", ErrorAgente "exit 1: modelo no existe" → "exit 1: modelo no existe"
// - solo Revision{Aprobada:false, Cambios:"falta el caso vacío"} → "el revisor pidió cambios: falta el caso vacío"
// - solo RevertidosFueraDeAlcance ["a.go","b.go"] → "salió de su alcance: a.go, b.go"
// - nada (Revision aprobada, listas vacías) → "falló sin motivo registrado"
func motivoFallo(a loop.Attempt) string {
	panic("loom: sin implementar")
}

// intentoAprobado dice si un intento quedó verde: salida 0 y, si hubo
// revisor, aprobado. Decide el marcador ('✓' presion o '✗' alerta) y si
// se dibuja motivoFallo. La usa detalleTarea.
// Idea:
// - SalidaCodigo nil (no se pudo medir) = no aprobado
// - Revision nil = sin revisor = aprobado si salió 0
// Casos:
// - SalidaCodigo 0, Revision nil → true
// - SalidaCodigo 0, Revision{Aprobada:false} → false
// - SalidaCodigo 1 → false
// - SalidaCodigo nil → false
func intentoAprobado(a loop.Attempt) bool {
	panic("loom: sin implementar")
}

// marcaIntento es el marcador que abre la línea de un intento: '✓' si
// aprobado y '✗' si no; con plano (salida sin glifos) "ok" y "x".
// La usa detalleTarea; el color (presion/alerta) lo pone quien dibuja.
// Idea:
// - tabla de cuatro salidas; nada de iconos Nerd aquí: el spec fija estos
// Casos:
// - (true, false) → "✓"
// - (false, false) → "✗"
// - (true, true) → "ok"
// - (false, true) → "x"
func marcaIntento(aprobado, plano bool) string {
	panic("loom: sin implementar")
}

// resumenIntento es la línea debajo del motivo: modelo, duración y costo.
// Formato: "<modelo> · <duración> · <costo> USD", partes vacías omitidas.
// La usa detalleTarea.
// Idea:
// - duración = Fin.Sub(Inicio) con Duracion (spinner.go); si Inicio o
//   Fin es cero o Fin < Inicio, se omite
// - costo: a.Tokens.CostoUSD > 0 → strconv.FormatFloat(c,'f',2,64)+" USD"
//   (menor a 0.01 → "<0.01 USD"); sin costo y con tokens (Entrada o
//   Salida > 0) → "<entrada>↑/<salida>↓ tokens"; sin nada, se omite
// - modelo vacío se omite; todo vacío → ""
// - separador " · " solo entre partes presentes
// Casos:
// - Modelo "sonnet", 2m05s, CostoUSD 0.4234 → "sonnet · 2m05s · 0.42 USD" (la duración tal como la da Duracion)
// - Modelo "sonnet", 30s, CostoUSD 0, Tokens{Entrada:1200, Salida:300} → "sonnet · 30s · 1200↑/300↓ tokens"
// - Modelo "", Inicio cero, CostoUSD 0.004 → "<0.01 USD"
// - todo vacío → ""
func resumenIntento(a loop.Attempt) string {
	panic("loom: sin implementar")
}

// cortarCeldas deja s en a lo sumo ancho celdas de pantalla, con "…" al
// final si sobraba. Mide como la terminal: un acento ocupa 1, un CJK o
// un emoji 2, un escape ANSI 0. Reemplaza el corte por runas de
// recortarAncho (board.go), pintar y cortar (panel.go).
// Idea:
// - ansi.Truncate(s, ancho, "…") de github.com/charmbracelet/x/ansi (ya
//   está en go.mod, lo trae lipgloss): respeta escapes y anchos
// - ancho <= 0 → s sin tocar (sin límite, como recortarAncho hoy)
// - ancho == 1 y no cabe → "…"
// - nunca deja un carácter ancho partido: si el último no cabe entero,
//   se cae y queda una celda menos
// Casos:
// - ("hola", 10) → "hola"
// - ("árbol de módulos", 8) → "árbol d…" (8 celdas, no 8 bytes)
// - ("任务列表测试", 5) → "任务…" (2+2+1 = 5 celdas)
// - ("abc", 0) → "abc"
// - ("abcdef", 1) → "…"
func cortarCeldas(s string, ancho int) string {
	panic("loom: sin implementar")
}

// encajarDetalle es la ventana del detalle para una terminal: deja
// exactamente las líneas visibles desde desplazado, con indicadores
// "↑ N líneas más arriba" arriba y "↓ N líneas más abajo" abajo cuando
// hay contenido fuera, en alto líneas como máximo. El pie (ayuda, aviso)
// no entra aquí: alto ya viene sin él, así nunca se le encima.
// Devuelve también el desplazado ajustado a [0, tope] para guardarlo en
// el modelo. La usan boardModel.View/desplazar (board.go) y
// panelModel.View/tecla (panel.go).
// Idea:
// - alto <= 0 o len(ls) <= alto → (ls, 0): cabe entero, sin indicadores
// - si no cabe: dos líneas fijas para los indicadores (vacías si no
//   aplican, para que el texto no salte al desplazar); visibles =
//   max(alto-2, 1)
// - tope = len(ls) - visibles; desplazado = clamp(desplazado, 0, tope)
// - arriba: N = desplazado; abajo: N = len(ls) - (desplazado+visibles)
// - textos con idioma.T(" líneas más arriba") / (" líneas más abajo"),
//   ya traducidos en internal/idioma; color rgbApagado
// - no modifica ls (copia la porción)
// Casos:
// - 5 líneas, alto 10 → las 5 tal cual, desplazado 0
// - 30 líneas, alto 10, desplazado 0 → 10 líneas: "" + líneas 0..7 + "↓ 22 líneas más abajo"
// - 30 líneas, alto 10, desplazado 99 → desplazado 22; "↑ 22 líneas más arriba" + líneas 22..29 + ""
// - 30 líneas, alto 10, desplazado 5 → "↑ 5 líneas más arriba" + líneas 5..12 + "↓ 17 líneas más abajo"
// - 30 líneas, alto 0 → las 30, desplazado 0
func encajarDetalle(ls []lineaSticker, desplazado, alto int) ([]lineaSticker, int) {
	panic("loom: sin implementar")
}
