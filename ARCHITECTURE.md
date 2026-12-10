# Arquitectura

loom es un CLI de Go con núcleo funcional: las decisiones son funciones puras en `internal/`, y los efectos (git, archivos, modelos, procesos) viven en los bordes, sobre todo en `cmd/loom`. El detalle de cada pieza está en `docs/ARQUITECTURA.md` (en inglés, `docs/ARCHITECTURE.md`). Este documento cubre el cambio en curso: **el arquetipo `modular-monolith` y su chequeo de fronteras**.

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
