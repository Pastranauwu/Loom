# Arquitectura

loom es un CLI de Go con núcleo funcional: las decisiones son funciones puras en `internal/`, y los efectos (git, archivos, modelos, procesos) viven en los bordes, sobre todo en `cmd/loom`. El detalle de cada pieza está en `docs/ARQUITECTURA.md` (en inglés, `docs/ARCHITECTURE.md`). Este documento cubre los cambios recientes: **el arquetipo `modular-monolith` y su chequeo de fronteras**, y al final **el rediseño de la vista de tareas** (el que está en curso).

## Módulos del cambio

| Módulo | Archivo | Responsabilidad |
|---|---|---|
| `internal/fronteras` (nuevo) | `fronteras.go` | Función pura sobre el grafo de imports (`internal/graph`): violaciones de frontera, las que introduce un diff, lenguajes no cubiertos, acoplamiento por módulo y los textos (`idioma.T`). |
| `internal/dna` | `dna.go`, `modular.go` | El arquetipo incorporado `modular-monolith` (reglas como datos) y `MonolitoPorDefecto`, la decisión pura de activarlo en un proyecto nuevo. |
| `internal/config` | `config.go`, `claves.go` | `raiz_modulos` / `modules_root` (por defecto `modules`), `RaizDeModulos()`. |
| `internal/esqueleto` | `esqueleto.go` | `Pedido.Modular`: el prompt del arquitecto pide `modules/<nombre>/` con capas y puerta pública. |
| `cmd/loom` | `esqueleto.go` | Activa el arquetipo por defecto en un repo sin código (`plan.Contexto.EsVacio`, el mismo criterio del esqueleto) salvo spec de CLI o librería. Lo guarda en `.loom/config.yml` del proyecto. |
| `internal/loop` + `internal/state` | `loop.go`, `state.go` | `Options.Fronteras` (inyectada): un verde con violaciones nuevas se reintenta una vez con la lista como nota; si persisten, queda verde y se guardan en `State.Fronteras`. |
| `cmd/loom` | `fronteras.go`, `run.go` | `fronterasDe(cfg)`: arma el grafo del cuarto en un directorio temporal y filtra por el diff del intento. `run` la inyecta y guarda `Outcome.Fronteras`. |
| `internal/ship` | `fronteras.go`, `ship.go` | Paso consultivo `fronteras` (nunca rechaza) y sección del handoff: violaciones como pendientes, lenguajes sin verificar y la declaración de que la propiedad de los datos no se verifica. |
| `internal/topo` + `cmd/loom/map.go` | `topo.go`, `render.go`, `map.go` | `Modulo.Acoplamiento`: cuántos otros módulos importan la puerta, en árbol y json. |

## Dependencias permitidas

```
cmd/loom ──► loop, ship, topo, esqueleto, fronteras, dna, config, graph
loop     ──► (nada nuevo: recibe Fronteras como función)
ship     ──► fronteras, state
topo     ──► fronteras, graph
fronteras ─► graph, dna, idioma
dna      ──► stdlib
```

`loop` no importa `fronteras` ni `graph`: el chequeo se inyecta desde `cmd/loom`, igual que `Estricto`.

## Reglas de frontera (lo que `fronteras.Violaciones` decide)

- El módulo de una clave del grafo es su segundo segmento bajo la raíz (`modules/pedidos/app/x` → `pedidos`). Archivos fuera de la raíz o sueltos en ella no son de ningún módulo.
- La puerta de `m` es `raiz/m`. El grafo ya resuelve Go por directorio, el `index.*` de TS y el `__init__` de Python también por su directorio, así que la puerta es una sola clave en los tres lenguajes (`raiz/m/index` y `raiz/m/__init__` cuentan igual).
- Desde el mismo módulo: todo vale. Hacia `shared` desde otro módulo: todo vale. Desde `shared` hacia otro módulo: violación sin puerta posible. En cualquier otro caso, solo la puerta.
- Go, TS/JS y Python. Rust u otro lenguaje en el diff: aviso, se sigue.

## Flujo del caso principal

1. `loom up` sobre un repo vacío: `planearEsqueleto` ve `EsVacio`, `MonolitoPorDefecto` dice sí, se agrega `modular-monolith` a `dna` y se guarda; el bloque de DNA entra a la constitución y `Pedido.Modular` agrega el paso de módulos al prompt del arquitecto.
2. Cada intento verde pasa por `Options.Fronteras`: violaciones nuevas → un reintento con la nota; si siguen, verde con `Outcome.Fronteras` → `state.State.Fronteras`.
3. `ship` muestra el paso `fronteras` (aviso visible) y el handoff lista las violaciones como pendientes, más la declaración sobre los datos.
4. `loom map` muestra el acoplamiento de cada módulo.

## Cómo se prueba

- `internal/fronteras`, `internal/dna`: pruebas de tabla sobre grafos y textos armados a mano.
- `internal/config`: ida y vuelta de `raiz_modulos` / `modules_root`.
- `internal/loop`: agente falso y `Options.Fronteras` falsa (como la de `Estricto`).
- `internal/ship`, `internal/topo`: funciones puras.
- `cmd/loom/fronteras_e2e_test.go`: repo git temporal con módulos Go, el grafo real y el recorrido violación → mensaje → paso → handoff → acoplamiento.

## Cambio en curso: rediseño de la vista de tareas

Es solo de la TUI (`internal/tui`) y sus textos (`internal/idioma`). Las salidas `--plain` y `--json` de los comandos no cambian. No hay dependencias nuevas: el ancho se mide con `github.com/charmbracelet/x/ansi`, que ya llega con lipgloss.

| Archivo | Responsabilidad |
|---|---|
| `internal/tui/detalle_bloques.go` (nuevo) | Funciones puras del detalle: `motivoFallo`, `intentoAprobado`, `marcaIntento`, `resumenIntento`, `cortarCeldas` (corta por celdas de pantalla) y `encajarDetalle` (la ventana desplazable con «↑/↓ N líneas más»). |
| `internal/tui/detalle.go` | `detalleTarea(root, id, ancho, archivos)` arma tres bloques con título: «Qué hace y por qué», «Cómo se verifica y qué puede tocar» e «Intentos». Lo que no puede leer lo omite, igual que antes. |
| `internal/tui/board.go` | Lista y detalle del tablero: las filas se cortan con `cortarCeldas`, la ayuda y los avisos tienen sus líneas reservadas y el detalle pasa por `encajarDetalle`. La tecla `a` pliega o despliega los archivos. |
| `internal/tui/panel.go` | Lo mismo en la pestaña de tareas de `loom ide`: `pintar` y `cortar` miden por celdas y el detalle usa `encajarDetalle`. |
| `internal/idioma/ui.go` | La versión en inglés de cada etiqueta nueva. |

### Cómo se ve el detalle

```
T-012  título completo, partido en varias líneas
       si no cabe en una

Qué hace y por qué                       ← presion, mayúscula inicial
Estado          en curso                 ← etiqueta en apagado y de ancho fijo (anchoEtiqueta), valor en tinta
Por qué         · paso uno
                · paso dos

Cómo se verifica y qué puede tocar
Termina cuando  pasa TestX en ./internal/x
                go test -run '^TestX$' ./internal/x   ← apagado
Puede tocar     internal/x/x.go, internal/x/x_test.go
Espera a        T-010
Peso            medium

Intentos · 2
✗ --- FAIL: TestX (motivo)               ← alerta; con plano, "x"
  sonnet · 2m05s · 0.42 USD               ← apagado; los tokens solo aparecen si no hay costo
  3 archivos (a despliega)                ← apagado
  .loom/logs/T-012-1.log                  ← apagado
✓ intento 2                              ← presion; con plano, "ok"
  sonnet · 1m10s · 0.20 USD
```

- Etiquetas en lenguaje llano y a través de `idioma.T`: Estado, Por qué, Termina cuando, Puede tocar, Espera a, Peso. Los nombres técnicos (`listo_cuando`, `tocar_solo`, `depende_de`) quedan solo en `--plain`/`--json`.
- Un campo vacío no se dibuja. Un bloque sin campos tampoco, salvo «Intentos», que siempre muestra su línea de estado («el intento 1 está corriendo», «la tarea todavía no corre»).
- Los colores salen del tema: `rgbPresion`, `rgbApagado`, `rgbAlerta`, `rgbEspera` y `rgbTinta`. No hay cajas, hex sueltos ni emojis.

### Flujo

`boardModel`/`panelModel` → `detalleTarea(..., archivos)` → `[]lineaSticker` completo → `encajarDetalle(ls, desplazado, alto - pie)` → `cortarCeldas` en cada línea → pie (avisos y ayuda) debajo, siempre visible.

### Cómo se prueba

- `internal/tui/detalle_bloques_test.go`: pruebas de tabla sobre las funciones puras.
- `internal/tui/detalle_vista_test.go`: un repo temporal con contrato, estado y `attempts.jsonl` escritos a mano. Recorre el tablero con teclas (d, j/k, a) a 80x24 y comprueba bloques, orden, motivo, plegado, indicadores y que ninguna línea pase del ancho ni tape la ayuda.
