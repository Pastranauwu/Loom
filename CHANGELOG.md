# Changelog

Qué trajo cada versión, en una línea. Lo anterior a v1.2.0 está contado en `docs/HISTORIA.md`.

## v2.17.0 (16 dic 2026)

- `loom ide`: F5 abre un chat nuevo con un resumen breve (qué se hace, qué ya funciona, qué falta), también al cambiar de CLI; el panel avisa cuando el contexto se llena. El tech lead responde en el idioma del humano.
- El tech lead delega por defecto cada arreglo como tarea ligera, en vez de editar él mismo.
- `apply` se detiene si quedan verdes de la versión anterior sin entregar; `--stack` sigue encima de ellos.
- `Obsoleto:` en las notas, con la ruta de una prueba vieja, la libera: el agente puede cambiarla o borrarla en vez de quedar detenido.
- Si la reparación no arregla la integración, la segunda vez la tarea se rehace desde cero: sus archivos vuelven al commit de arranque y la falla queda en las notas. `up` repara y entrega en bucle hasta ese tope.
- `ship --all` corre las pruebas ocultas una vez sobre lo integrado, no en la rama de cada tarea: antes frenaba por código que otra tarea ya había reemplazado.
- `loom reparar` (y la reparación sola de `up`) reabre la tarea más reciente dueña del código, no una anterior que otra ya reemplazó.
- `loom preview` (y `loom_preview` en MCP) abre la versión armada antes de entregar, para revisarla y seguir con tareas o hacer `ship`: web en segundo plano con su URL (y la semilla de las capturas), escritorio con `vista_previa:` en `config.yml`, TUI o lo demás en esta terminal o en una ventana de tmux. `--stop`, `loom stop` y `ship` la apagan; el panel de `loom ide` dice dónde está. El conductor la ofrece antes de `loom_ship`.
- Una tarea pesada sin `heavy_builder` corre con el modelo pesado, no con el medio. `loom board` y el tablero de MCP dicen qué modelo corrió cada tarea.
- El conductor nunca afloja una prueba, un tope o un `listo_cuando` para entregar (`manual.md`, `loom ide`).
- Un proveedor que responde `invalid credential` (401) se releva al instante: antes se esperaba 25 s como si fuera pasajero y cada tarea perdía su primer intento.
- Si el script de flujos se cae, se quedan las capturas que alcanzó y el revisor visual sabe dónde se cortó; antes se tiraban todas.
- El veredicto visual guarda el commit que revisó. `ship --all` con tareas de interfaz se niega si la versión armada no tiene un veredicto conforme (falta, `sin_juicio` o es de otra versión); `--no-visual` (`no_visual` en MCP) entrega igual y lo escribe al principio del PR.
- La aceptación textual que habla de cómo se ve (aspecto, colores, layout, «se ve como…») llega al revisor visual como criterio; antes solo la leía el planificador.
- Revisión visual temprana: la tarea de diseño se juzga en la oleada en que se integra, antes de que las pantallas que dependen de ella se construyan encima. Es una revisión de más por versión, no una por tarea.
- Si la revisión visual rechaza el diseño por segunda vez, la tarea de diseño se rehace de cero: sus archivos de interfaz vuelven a la base, sesión nueva y la crítica en las notas. `redo: true` en el contrato lo pide desde el primer rechazo.
- ATASCO se mide desde la última actividad del agente, no desde que entró a la fase: un modelo que razona lento y sigue dando turnos ya no sale como atascado. En el panel de `loom ide` el aviso y el tiempo quieto van primero y el modelo sin su proveedor, y la nota «hace…» del consumo sale entera o no sale.

## v2.16.0 (15 dic 2026)

- `apply --arquitecto` (y `architect: true` en `loom_apply`) salta el juez del tamaño y planea con el arquitecto: para rehacer trabajo que el humano rechazó.
- El panel de `loom ide` dice cuánto lleva la etapa actual («lleva 1m20s»): una instalación de pnpm o pip pasa minutos sin escribir y parecía colgada.
- El avance del panel de `loom ide` ya no lleva el tiempo desde el inicio («0s · …») ni las etapas de menos de un segundo, parte en filas las líneas largas (comandos, errores) en vez de cortarlas, y dice cuándo se toman las capturas de la interfaz actual y cuándo corre el script de flujos, que puede tardar minutos.
- Las capturas de la interfaz antes de planear ya no corren el script de flujos (minutos por plan): solo las rutas. La revisión visual final deja sus capturas como las de la base, y si lo entregado no cambió por fuera el siguiente plan las reusa sin levantar la app.
- El panel de `loom ide` muestra todo el `apply`: el juez del tamaño, la preparación del arquitecto (cuarto, dependencias, capturas, suite de la base) y lo que pasa entre correcciones. Antes quedaba en «sin tareas» hasta que el modelo arrancaba. `tui.AnotarAvance` se anida: al cerrar, devuelve la etapa de fuera.
- **`ARCHITECTURE.md` se edita en su lugar y tiene tope (`problemasDocumento`):** el arquitecto ya no puede agregar una sección por versión o registro de cambios, ni dejarlo pasar de 16 KB (o de su tamaño previo si ya era más grande). Cada agente lo relee por trozos; uno que acumulaba versiones llegó a 65 KB.
- `apply --dry-run` dice a qué vía iría el plan y por qué, sin gastar tokens (`viaPlan`): arquitecto, o que el juez del tamaño decide al aplicar.
- **El veredicto visual queda escrito (`runs/_visual/veredicto.json`):** conforme, cambios o sin_juicio con su motivo. Si nadie juzgó las pantallas o siguen pidiendo cambios, lo avisan `loom_status` al terminar la corrida y `loom ship`.
- **El revisor visual tiene respaldo (`respaldoVisual`):** si falla (sin saldo, caído), reintenta una vez con otro peso que vea imágenes.
- **`loom doctor` muestra la versión de loom y el modelo del revisor visual con su respaldo.**
- **Ruta de las capturas corregida en el manual MCP y el rol del IDE:** son `.loom/runs/_visual/final-1|final-2`, no `runs/<tarea>/visual-*`.
- **Arreglo: los eventos de más de 1 MiB ya no cortan la lectura del agente.** Leer una captura trae la imagen en base64 en una sola línea; el parser se detenía ahí y perdía el veredicto y los tokens, así que toda revisión visual con opencode quedaba sin juicio.

- **Cambio chico sin arquitecto (`cambioChico`, `juezDiceChico`, `planearDirecto`):** con `ARCHITECTURE.md` en la base y sin retirados, un modelo barato (liviana, esfuerzo bajo) juzga si el pedido es chico (1 a 3 tareas sobre lo existente) o complejo; mide el trabajo, no el largo del texto. Si es chico, planifica el modelo medio en una sola llamada: sin cuarto, capturas, suite base ni esqueleto. Red por código: si ese plan pide más de 3 tareas o más de 8 archivos (`planDemasiado`), se descarta y sigue el arquitecto. Si el juez no responde, decide el largo (1500 caracteres sin `Assumption:`). `arquitecto_economico: false` lo apaga.
- **Relevo de proveedor para el arquitecto (`relevoArquitecto`):** si su proveedor rechaza (429, tope de gasto, sin saldo), el esqueleto sigue con el modelo más fuerte de otro proveedor de `modelos:`, sobre lo ya escrito en el cuarto, en vez de morir.
- **Prueba vieja roja corta al primer intento (`pruebasViejasRojas`):** si el agente intentó cambiar una prueba que ya existía, fuera de su alcance, y la salida la nombra, la tarea se detiene con la pregunta para el humano en vez de repetir intentos.
- **Pruebas JS y pytest reconocidas como pruebas viejas (`pruebasConocidas`):** `*.test.js`, `*.spec.tsx`, `*_test.py` y similares vuelven si el agente las borra. No se vedan en la esclusa.

## v2.15.0 (14 dic 2026)

- **Un agente bloqueado pregunta y continúa (`consultaDelAgente`, `loom answer T-00N "…"`):** si cierra un intento rojo con una línea `QUESTION:`, la tarea se detiene en ese intento. Con la respuesta vuelve a pendiente y `loom run` la sigue con el mismo cuarto y la misma sesión; si la sesión ya no sirve, va el prompt entero con la respuesta. En MCP es `loom_answer` con `task`.
- **La tecla `r` del tablero conserva la sesión del agente (`reintentarTarea`):** antes la borraba y el reintento reenviaba todo el prompt.
- **El mismo fallo dos veces corta la tarea (`loop.Run`, `sinTiempos`):** dos intentos seguidos con la misma salida roja terminan ahí aunque el código haya cambiado, sin contar duraciones ni horas. El motivo nombra la prueba que el agente no puede tocar y lo último que dijo.
- **Relanzar sin cambiar nada corta en el primer intento (`falloAnterior`):** con el mismo modelo, la misma base y el contrato sin editar, un intento que no deja cambios y vuelve al mismo rojo ya no abre otro.
- **El arquitecto no repite los mismos problemas (`planearEsqueleto`):** si una corrección devuelve la misma lista, sube al modelo de respaldo o termina.
- **Las capturas de la base se reusan (`capturasDeBase`):** replanear o retomar sobre el mismo commit y las mismas pantallas no vuelve a tomarlas.
- **Aviso de plan en fila (`serial_plan`, `spec.EnFila`):** un plan que es casi una cadena no aprovecha varios agentes. Se avisa, y el arquitecto recibe el plano una vez para separar lo que no depende entre sí.
- **Sugerencia de `loom_patch` (`planearRequirements`, MCP):** un solo requerimiento nuevo o cambiado avisa que un cambio de pocas líneas puede ir directo, sin arquitecto ni agentes.

- **El conductor ve todo esto por MCP (`boardDelta`, `alertasBoard`, `ultimasLineas`):** `loom_board` trae el motivo de cada tarea detenida y la pregunta de su agente con la llamada que la contesta; `loom_task_logs` suma `motivo` y `consulta`; al lanzar un comando pesado vuelve lo que ya dijo su log, y al terminar, los avisos del plan. En la terminal, `loom board` y `loom logs` muestran lo mismo.

## v2.14.1 (14 dic 2026)

- **Examinador ciego multi-archivo e invariante de pruebas nombradas (`examiner.Rutas`, `pruebasInalcanzables`):** cuando `listo_cuando` nombra varios archivos de prueba, el examinador genera y sella un par visible/oculta por archivo (con un reintento por ruta y un solo commit `exam: suite visible`), la veda y `ampliarPruebasPropias` cubren todas las rutas, `loom task seal` acepta `--visible`/`--hidden` repetibles, `ship` corre todas las suites ocultas selladas, y si una prueba nombrada queda faltando y vedada el bucle corta con cero intentos antes de gastar el constructor. Se registra además la etapa `examen` en `_etapas` y su avance en modo plano.
- **Esfuerzo adaptado por modelo en opencode y caché de suite base entre oleadas (`varianteOpenCode`, `mismosFallosQueLaBase`):** modelos sin variante `medium` (como DeepSeek, que solo declara `low/high/max`) bajan a `low` en vez de caer al razonamiento máximo por defecto; examinador ciego y revisor visual corren con `Effort: "low"`; y `suiteDeOla` cachea la corrida sobre el commit `base` para no repetirla en cada oleada.
- **Relanzar tras editar el contrato manda el prompt entero (`inicioDeSesion`):** la corrida retomaba la sesión vieja con el mensaje corto, que no trae el contrato, y el agente seguía pagando intentos con el alcance anterior.
- **La revisión visual ya no dice "conforme" sin haber juzgado (`veredictoVisual`):** sin capturas útiles, con el revisor caído o con respuesta ilegible avisa que la app queda sin revisión. Sigue sin frenar la entrega.

## v2.14.0 (10 dic 2026)

- **Arquetipo `modular-monolith`:** módulos con frontera declarada, raíz de módulos configurable y activo por defecto en proyecto nuevo. Un chequeo puro de fronteras corre en el bucle (un reintento si se rompen, violaciones guardadas en el estado), como paso consultivo en `ship`, en el handoff y como acoplamiento en `loom map`.
- **Vista Tareas rediseñada en la TUI:** lista en tres bloques ordenados, etiquetas en claro, motivos con ✗, modelo, tiempo y costo por tarea, detalle con desplazamiento e indicadores ↑/↓ y ayuda abajo.
- **La revisión visual arranca con `_visual` limpio (`visualFinal`):** `final-1`, `final-2` y `pendiente.md` de una corrida anterior se mezclaban con las capturas nuevas y confundían a quien las abría. El gasto se queda.
- **`loom usage` muestra la revisión visual como fila `_visual` (`anotarGastoVisual`, `gastoVisual`):** su costo se descontaba del presupuesto pero no aparecía en el reporte.
- **Un `listo_cuando` que no corre pruebas ya no pasa por verde de antemano en la esclusa:** y un filtro de pruebas vacío se lee como prueba aún sin escribir.
- **`ship --all` ya no reporta un PR mergeado como el de esta entrega (`prExistente`):** la rama de entrega se reusa y `gh pr view` devolvía el PR viejo; ahora solo cuenta uno abierto.
- **La entrega se registra desde `origin/<rama>` si la rama local ya no existe (`RegistrarEntrega`).**
- **Una TUI que muere al arrancar ya no da capturas "buenas":** el panel muerto de tmux se fotografiaba como pantalla; ahora el paso `capturas` dice que la app murió y apunta a `app.log`.

## v2.13.11 (9 dic 2026)

- **La revisión visual ciega ya no reabre tareas:** capturas de terminal en blanco o iguales en cada ruta (`terminalCiega`) se avisan y aprueban; si el revisor no ve lo pedido responde `unverifiable` y pide ajustes de captura, no de código. Antes reabría la tarea de diseño y el agente cambiaba código a ciegas.
- **`quieta` no fotografía una pantalla vacía:** la TUI que tarda en pintar daba dos lecturas en blanco iguales y se capturaba la nada.
- **El arquitecto de una TUI declara datos y rutas que lleguen a lo nuevo:** sin datos, las capturas solo mostraban el estado vacío.
- **El retoque visual se ve (`retoqueVisual`):** el tablero marca "retoque visual" en la tarea reabierta y `ship` lo nombra en "sin correr".

## v2.13.10 (9 dic 2026)

- **`tests_pasaron` ya no queda en null con todo verde (`ParseTestCounts`):** pytest, jest y vitest omiten "failed" cuando es cero y la regex exigía los dos; también cuenta `go test -v` (`--- PASS:` / `--- FAIL:` de primer nivel). `go test` sin `-v` sigue en null: no imprime cuántas pruebas corrió.

## v2.13.9 (9 dic 2026)

- **Una tarea la corre una sola corrida (`reclamarTarea`, `runs/<id>/corriendo.pid`):** cada corrida arma su lista de pendientes al arrancar; si otra tomaba una de ellas entretanto, las dos lanzaban agente en el mismo cuarto y una pisaba el log de la otra. Ahora `correrUno` la reclama en exclusiva antes de tocar el cuarto y, si otro loom vivo la tiene, la salta sin tocar su estado.
- **Un 429 del arquitecto ya no se lee como sesión muerta (`rechazoProveedor`):** cuota o tope de gasto llegan con cero turnos; antes se relanzaba el prompt entero y se pagaba el mismo rechazo.
- **Dos corridas ya no se pisan la marca (`marcarCorrida`, `pidsDe`):** `corrida.pid` guarda un pid por línea; antes la segunda corrida borraba la de la primera, la siguiente tomaba sus tareas `en_curso` por interrumpidas y dos agentes trabajaban el mismo cuarto. `loom stop` para todas.
- **El ruido que frena la entrega se ve en el intento (`ship.Estricto`):** comentario narrativo, código comentado, prints de depuración y marcas humanas son rojo en el intento verde y en el esqueleto, no solo en `ship`; recortar un comentario costaba una tarea pagada.
- **Panel de avance compacto:** título y pasos en una línea al ancho, el error en rojo con dos líneas; títulos del arquitecto cortos (`arquitecto · corrige 1/2 · <modelo sin proveedor>`).

## v2.13.8 (9 dic 2026)

- **Contratos como recursos MCP (`mcp.Recursos`, `recursosLoom`):** `loom mcp` sirve cada tarea como `loom://task/T-00N` (contrato + estado). `resources/list` y `resources/read`; tras una llamada que agrega o quita tareas avisa con `notifications/resources/list_changed`. Sin `subscribe`: lo que cambia una corrida en segundo plano se ve al releer.
- **Estimación antes de pagar (`metrics.Estimar`, `avisarEstimacion`):** `plan` y `apply` dicen minutos de agente y dólares del lote, con la mediana por peso de las tareas previas del repo, archivadas incluidas.
- **Por qué se reintentó, en `loom report` (`metrics.Reintentos`, `Attempt.Fallo`):** cada tarea con dos o más intentos lista sus causas sin repetir: línea del fallo de `listo_cuando`, revisor, agente o fuera de alcance. También en `--json` (`reintentos`).

## v2.13.7 (9 dic 2026)
- **Un 429 a media tarea no gasta intento (`infraCuota`):** aunque el agente ya haya gastado tokens, espera 1, 5 y 15 min y el siguiente intento continúa el `wip:`; antes solo se repetía si el agente no había llegado al modelo.
- **Tope de gasto temporal no es sin saldo (`executor.SinSaldo`):** "temporarily rate-limited … wait before retrying" se espera; antes cortaba la corrida con "recarga la cuenta".

## v2.13.6 (8 dic 2026)
- **Intentos de la vida entera en estado y resumen (`correrUno`):** se cuentan desde `attempts.jsonl`, como el historial; antes solo los del último `loop.Run` y una tarea escalada con 5 intentos decía 1. El tope por corrida sigue siendo `limite_intentos` por `loop.Run`; escalar, reanudar y reparar suman.
- **Capturas de interfaces de terminal, en texto (`pantallas.terminal`, `CapturarTerminal`):** el arquitecto declara el comando de la TUI y, por pantalla, las teclas desde cero; loom la corre en un tmux propio a 80x24 y 120x40 y guarda `capture-pane` en .txt. El revisor visual las lee en el prompt (sin imágenes, sin navegador), el PR las trae en bloques de código y el arquitecto las ve antes de planear. Una tarea cuenta como interfaz si sus archivos importan una librería de TUI (`skills.TocaTUI`). Sin tmux, se avisa y se sigue.

## v2.13.5 (8 dic 2026)
- **Ámbar para la probable responsable (`marcarAviso`, `state.Aviso`):** si la suite del conjunto falla y no hay una sola responsable que reparar sola, las tareas señaladas quedan listas pero en ámbar en el tablero (TUI, `loom board`, MCP) con el fallo y `loom reparar <id>`; antes se veían verdes. La suite verde o volver a correrla quita la marca.

## v2.13.4 (8 dic 2026)
- **Verde con stubs vivos es rojo (`stubsPendientes`):** un archivo del alcance que todavía lanza `loom: sin implementar` tumba el intento aunque `listo_cuando` pase; antes una prueba débil dejaba en verde una interfaz con stubs que tumbaban la app al integrar.
- **Límite de cuota en más formas (`infraCuota`):** rate-limited, RESOURCE_EXHAUSTED, throttling, overloaded y variantes de 429 esperan 1, 5 y 15 min sin gastar intento.
- **Arquitecto pesado en cambios grandes (`cambiosGrandes`):** con 4 o más requerimientos nuevos o cambiados el esqueleto va al planificador aunque haya `ARCHITECTURE.md`; los cambios chicos siguen en el modelo medio.

## v2.13.3 (8 dic 2026)
- **`listo_cuando` mal escrito se detecta (`task.ComandoRoto`):** un error de uso de grep, sed o sh (p. ej. patrón que empieza con `-` sin `-e`) ya no pasa la esclusa como "falla hoy", y en el bucle detiene la tarea sin reintentar ni escalar.
- **F5 cambia el CLI del chat dentro de `loom ide`:** elige con el número; reinicia el panel del chat.
- **chore, docs, refactor, build, ci y style con color propio en GIT.**
- **Avance del planificador sin desbordes:** el título se parte al ancho y quedan 3 pasos de una línea.

## v2.13.2 (8 dic 2026)
- **Detalle de tarea legible:** el "porque" sale en frases cortas, una por línea (el planificador y el arquitecto ahora las piden así), y `listo_cuando` se lee como "pasa TestX en ./pkg" con el comando real debajo, sin el prefijo de `verificar`.
- **Avance mientras planea:** el planificador, el arquitecto y demás esperas dejan su avance en `.loom/avance.log` y el panel de tareas de `loom ide` lo muestra.
- **Colores por tipo de commit en GIT:** test y perf en ámbar, wip apagado; chore y docs en tinta normal.
- **`ALERT` solo si una tarea se detiene:** terminar o aparecer una tarea es `UPDATE`.
- **`.loom/.gitignore` completo:** `init` y `apply` agregan lo que falte (pr, logs, `*-crudo.json`, pids).
- **`loom ide --cli`** elige claude, opencode o codex; la rueda del ratón llega directa al chat cuando éste pide el ratón.

## v2.13.1 (8 dic 2026)
- **Capturas de escritorio más baratas:** se toman a escala 0.75 (`escala`): la página se acomoda a 1280 px y la imagen sale de 960x600, ~45% menos tokens por foto sin cambiar el diseño.
- **Sin agent-browser:** capturas y script de flujos usan solo chrome-headless-shell de Playwright (el motor, sin interfaz); `install.sh` lo baja con `npx playwright install chromium-headless-shell`.

## v2.13.0 (8 dic 2026)
- **agent-browser para capturas y flujos:** `Navegador` usa el Chrome que baja `agent-browser install`, `Instalar` lo prefiere a Playwright, el arquitecto escribe el script de flujos con agent-browser si está, `doctor` muestra el navegador y `install.sh` instala agent-browser si hay npm (`LOOM_SIN_NAVEGADOR=1` lo salta)
- **`loom ide` sin Claude Code:** si `claude` no está, el chat del conductor arranca con opencode (agente `loom-techlead`, permisos por herramienta) o codex, ambos con el MCP de loom y el mismo prompt de rol.
- **Capacidades por CLI (`executor.Caps`):** el orquestador ya no compara nombres de CLI para decidir sesión, consulta previa del arquitecto, imágenes o modelo por defecto; la ayuda de `--executor` lista los CLIs reales.
- **Docker solo a pedido:** el arquitecto ya no escribe `compose.yaml`, Dockerfiles ni `.dockerignore` salvo que el spec diga "con docker" o "with docker" (antes era por defecto en un repo vacío y "with docker" en inglés no se reconocía). Una app chica, un CLI o una librería no los necesitan y costaban rondas.
- **El arquitecto no paga rondas por formato ni por entorno:** los bloques `/** */` y las variantes de `Idea:`/`Casos:` se normalizan en disco antes de verificar, y un script de flujos que falla por falta de navegador se avisa en vez de devolverse.
- **Fallos de proveedor más finos:** un modelo inexistente, una key inválida o un CLI sin login cortan al instante y relevan de proveedor (antes esperaban 25 s); un límite de cuota de codex u opencode espera 1, 5 y 15 min sin gastar intento.
- **Tiempo por etapa:** cada corrida anota en `.loom/runs/_etapas/<id>.jsonl` cuánto tardó cada etapa: del arquitecto (cuarto, capturas, suite base, consulta, cada vuelta del modelo, dependencias, verificación, flujos, estricto) y de cada tarea (cuarto, dependencias, agente, `listo_cuando`, revisor) y la suite de cada oleada. `loom report` muestra la etapa más lenta y `--json` trae todas (`etapas`).
- **GIF del README sobre `loom ide`:** recorre el ide entero: conductor, tablero en vivo con dos agentes, detalle de una tarea, mapa con las tareas en obra, `ship --all` dentro del ide, grafo de git, tablero completo (F3), ayuda (F1) y consumo.
- **`loom ide` en inglés de punta a punta:** los pasos y detalles de `ship` (esclusa, rama de entrega, integradas, aceptación…), las ventanas de consumo (semanal, mensual), los campos y el estado del detalle de una tarea y la fecha del grafo de git (ahora `AAAA-MM-DD`, sin depender del locale) salían en español. La cabecera ya no muestra el hostname mientras claude no pone su título.
- **El detalle de una tarea en curso dice que corre:** con el primer intento en marcha mostraba "la tarea todavía no corre" (el intento se anota al terminar).
- **Textos cortados con "…":** las líneas y el pie del panel de `loom ide` se cortaban a media palabra sin aviso; las vistas inline de bubbletea perdían el borde inferior.
- **Menos cuota de claude:** el implementador manda `--effort` según el peso (liviana low, media medium), las tareas livianas se saltan el revisor, `arquitecto_economico` viene encendido (`arquitecto_economico: false` lo apaga) y el conductor de `loom ide` corre con esfuerzo medio.
- **`loom ship --todas` desbloquea `archive` tras un merge a mano:** si ya no quedan tareas por entregar porque todas están en la base y el registro de aceptación sigue fallido (o es de otro spec), prueba la base (suite y aceptación) y reescribe `.loom/aceptacion.json`. Antes salía con "ninguna tarea está lista" y `archive` quedaba bloqueado para siempre.
- **Historial de git en `loom ide`:** tercera pestaña del panel derecho (`3`, tab o clic) con el grafo de todas las ramas: qué se fusionó, de dónde, y cada versión (tag) resaltada. Hash de 4 caracteres, un separador por día y el tipo de cada commit (feat, fix, chore…) con color propio.
- **El panel de `loom ide` dice qué hace cada agente:** bajo cada tarea en curso sale lo último del latido (comando, archivo leído, turno); antes solo lo mostraba `loom run`. La pestaña git lleva su icono.
- **`loom up --ship` repara sola una vez:** si el conjunto falla (integradas o aceptación) y hay una única tarea responsable, se reabre con el fallo y la prueba vieja en su contrato y se entrega de nuevo, sin esperar a `loom repair`. Con varias responsables, ninguna, o si ya se reparó, decide el humano como antes.
- **`loom run` repara dentro de la corrida el fallo de conjunto:** si al cerrar una oleada la suite falla y hay una única tarea responsable, se reabre con el fallo, se corre de nuevo en su cuarto, se reintegra y se vuelve a probar, una sola vez. Si no queda verde o hay varias candidatas, avisa y queda `loom repair`. Un cuarto ya integrado no se rebasea sobre su propio merge.
- **`loom run` prueba el conjunto al cerrar cada oleada:** con `pruebas` en config corre la suite sobre lo integrado y avisa de los fallos que la base no tenía, con la probable responsable, sin esperar a `ship --all`. Solo avisa; reabrirla sigue siendo `loom repair`.
- **Capturas que no llegan a la pantalla ya no son rechazo:** si todas las rutas salen iguales (redirigen al login) y ningún flujo dejó capturas, la revisión visual se salta con aviso en vez de juzgar el login y gastar un intento.
- **Las capturas de rutas entran con la cuenta de capturas:** un solo navegador (DevTools por pipe, sin dependencias) inicia sesión con `$SCREENS_USER`/`$SCREENS_PASSWORD` y fotografía todas las rutas con esa sesión; antes solo salía el login y dependía de que el script de flujos entrara. Si no entra, lo anota en `app.log` y sigue.
- **La revisión visual corre una vez, al final:** ya no juzga cada tarea de interfaz a medio hacer; al cerrar la última oleada levanta la app integrada, toma un solo juego de capturas y la compara con las reglas del spec. Si pide cambios, reabre una vez la tarea de diseño con la crítica en sus notas y vuelve a mirar; lo que siga pendiente queda en `.loom/runs/_visual/pendiente.md` sin frenar la entrega.
- **Commits de loom en Conventional Commits:** integrar una tarea queda `chore(loom): integra T-00N` y archivar `chore(loom): archiva <nombre>`.

## v2.12.0 (11 nov 2026)
**Skills por necesidad:** ningún rol recibe ya `ponytail` completa (la regla de tres líneas va en el prompt base; eran 3,5 KB por intento en cada tarea del esqueleto) y `codebase-design` solo entra a la tarea backend o refactor que expone una interfaz. El conductor de `loom ide` se queda con la entrevista (`grill-with-docs`) y las herramientas MCP: `caveman` y `find-skills` salen del diccionario y todos los plugins del usuario se apagan en esa sesión.
**Un proveedor caído no gasta intentos:** un 401 de credencial, un 429 de un momento o la red caída (el agente no llegó al modelo) se repiten tras 5 s y 20 s sin contar como intento; si el proveedor no vuelve, la tarea sigue con el modelo de otro proveedor o queda pendiente para `loom up`, no detenida. En una corrida de 26 tareas, 4 intentos se perdían así.
**`loom_patch`, la vía rápida:** el modelo conectado al MCP hace él mismo un cambio chico (hasta 5 ediciones y 6 KB) en una sola llamada: reemplazos exactos, corre el `check` y hace commit con trailer `Agent: conductor` solo si sale verde; en rojo deshace todo y devuelve la salida. Sin planificador, cuartos ni constructores. Se niega mientras haya tareas verdes sin entregar.
**La suite oculta omitida deja rastro:** si el examinador no selló el examen oculto, el paso `suite_oculta` de la esclusa sale como omitido con el motivo, en vez de desaparecer.

- **El arquitecto ya no agota sus correcciones por un login que no existe:** capturas idénticas se tomaban como redirección al login y el problema se repetía en cada ronda. Ahora se pide una vez; si el arquitecto no pone sesión, se avisa y se sigue.

## v2.11.1 (10 nov 2026)
**v2.11.0 no se publicó:** su CI falló en una prueba que dependía de tener `claude` instalado. Esta versión trae lo mismo más el arreglo: el relevo de proveedor salta los modelos cuyo CLI no está instalado, en vez de lanzarlos en otro que no los conoce.
**opencode continúa su sesión:** las correcciones del arquitecto y los reintentos de una tarea siguen la conversación (`--session`) en vez de releer el repo; una corrida con gemini hacía 71, 42 y 53 turnos en tres vueltas del mismo plano. La ventana de contexto sale del catálogo real de opencode y la sesión del agente se guarda en el estado para `run --retry`. codex no continúa sesión (corre `--ephemeral`).
**Sin saldo o sin cupo, la tarea sigue con otro proveedor:** el 429 de tope de gasto o cuota del mes corta el intento en el acto, y la tarea continúa sobre el mismo cuarto con el modelo más barato de otro proveedor de `modelos:`; las siguientes de la corrida arrancan ya en el relevo. Antes quedaban detenidas con sus dependientes bloqueadas.
**La esclusa de salida se adelanta:** el paso `estricto` (Python sin tipos, `any`, `unsafe`) corre en cada intento verde y sobre el esqueleto, con todos los hallazgos juntos; las migraciones quedan exentas. Antes se descubría al entregar, una falta por vez.
**Esqueleto más barato:** una migración nunca es stub, un `only_touch` en zona vedada vuelve al arquitecto (que ahora recibe las zonas) y un plano de más de 8 tareas se devuelve una vez para fusionar.
**Rust:** los cuartos con stubs corren cargo con los lints de stub permitidos (`cargo clippy -- -D warnings` no podía pasar), `cargo test` con un filtro vacío ya no es verde y `tests/*.rs` cuenta como prueba. Validado con cargo real.
**Intentos más baratos:** claude topa la salida de cada comando a 12000 caracteres y el prompt base prohíbe correr la suite entera (una salida de 40k tokens se releía en cada turno). El gasto y el tiempo del revisor quedan en cada intento, cuentan en presupuestos y métricas y salen en `loom usage` como filas `T-00N/rev`.
**El conductor duerme hasta una alerta:** `loom_board wait` ya no despierta por cada intento o fase; vuelve cuando una tarea termina o se detiene (con la pista de sus logs), aparece o se quita una, o acaba la corrida. `loom ide` apaga siempre los conectores de claude.ai. El latido guarda lo último que hizo el agente.

## v2.10.4 (9 nov 2026)
**Rueda en el chat de `loom ide`:** Claude Code recibe PgUp/PgDn al girar la rueda, que es su desplazamiento propio; antes recibía flechas (abrían el historial de mensajes) y el intento de usar el búfer de tmux mostraba `[0/0]` en la pantalla alterna.

## v2.10.3 (9 nov 2026)
**Desplazamiento con rueda del ratón en `loom ide`:** navegación fluida en tareas y mapa (`panel nav`), emulación de flechas Up/Down para la ventana de modelos (Claude Code, OpenCode, Codex) en pantalla alterna, e historial con salida automática al fondo en terminal normal; soporte de rueda en `board` y `mapa`, y clic de selección de pestaña en `nav`.
**Modelos Google Gemini en opencode:** reconocimiento de `gemini-3.8-flash` (y familia Gemini 3.x/2.5) en los preferidos (`media`, `pesada`, `liviana`), enrutamiento automático a opencode con o sin prefijo `google/`, ventana de contexto de 1M tokens y cómputo de tokens de razonamiento en la salida.

## v2.10.2 (5 nov 2026)
**El examinador ve lo que ve el implementador:** requisitos, aceptación, arquitectura recortada, notas y las líneas `usa` de quien consume lo que expone, más `listo_cuando` y los manifiestos más cercanos (package.json, go.mod, pyproject, requirements, Cargo.toml) en todo lenguaje. La suite oculta prueba solo comportamiento declarado y puede usar las dependencias del manifiesto; antes probaba en el vacío y chocaba con la integración.
**Suite que no llega al código, liberada:** `listo_cuando` corre una vez antes del implementador; si pasa sin nada implementado o su rojo no nombra el stub ni lo expuesto (runner equivocado, paquete que falta, import roto), la prueba pasa al implementador y el motivo va al primer prompt. Sin examen, las pruebas se liberan en cualquier lenguaje.
**TS/JS sin esqueleto se examina:** si tiene `expone` y `listo_cuando` nombra su archivo de prueba; solo se vedan las dos suites del examinador.
**Examinador y revisor en sonnet:** sin `modelos:` corrían con el modelo por defecto de la cuenta (podía ser opus); ahora toman `media` (o `liviana`) y, con claude y nada declarado, `claude-sonnet-5-5`. Nunca `pesada`.
**El tech lead arregla a mano si se lo piden** y borra tareas y cuartos él mismo (`loom task rm`, `loom clean` por MCP); `loom_task_show/set` dice quién escribe las pruebas. `peso` acepta S/M/L.
**Una versión abandonada ya no se cuela en la siguiente:** los ids nuevos saltan todo `T-00N` que ya implementó algo (intentos en `runs/`), no solo los archivados, y un cuarto viejo que no parte de la base actual se descarta. Borrar las tareas sin archivar y replanear reusaba `T-001` con la rama de la versión vieja y `run` frenaba por un choque con la base. Los ids del esqueleto ya no se corren mientras el arquitecto planea.

## v2.10.1 (4 nov 2026)
**`main` solo con versiones:** con `release: main` en `.loom/config.yml` (y `base: dev`), `loom archive` deja en `main` un solo commit por versión con el árbol de la base, su tag `vX.Y.Z` (minor si hubo `feat`, patch si solo `fix`, major con `!`) y un resumen de mejoras y reparaciones sacado de los Conventional Commits. `dev` guarda todo el historial de loom; no se sube nada.
**Sin merge a mano tras entregar:** sin remoto, `archive` avanza la base hasta `loom/_entrega` en línea recta antes de su commit; antes quedaba un merge por versión.
**Un arreglo de backend ya no paga el script de capturas:** el arquitecto solo tiene que hacer funcionar `pantallas.script` (sesión y prueba contra la app levantada) si alguna tarea toca la interfaz; un arreglo de backend gastaba sus dos correcciones reparando capturas.
**El planificador parte del mapa:** además de los archivos que coinciden con el pedido, recibe el `loom map <módulo>` de los dos módulos más relevantes, con qué hace cada archivo, su API y qué pruebas lo importan (`probado en`). Una firma de Python partida en varias líneas se ve completa.
**El mismo rechazo dos veces para la tarea:** si el revisor señala el mismo `archivo:línea` en dos intentos seguidos, la tarea pasa al humano sin escalar (es un choque con el contrato, no falta de modelo). Antes podía dar decenas de vueltas pagadas para el mismo veredicto.

## v2.10.0 (4 nov 2026)
**El mapa dice qué hace cada módulo:** el grafo guarda la primera frase del comentario del paquete o archivo (Go, Python, JS/TS) y `loom map` la muestra en el árbol, las tarjetas y Mermaid. El árbol va agrupado por capas (entradas arriba, cimientos abajo) con una leyenda que explica la abstracción; la API muestra tipos y funciones antes que constantes.
**`loom map <módulo>` explica uno:** propósito, capa, de quién depende y quién lo usa (cada vecino con su propósito) y cada archivo con su API completa. `loom_map` con `module` le da lo mismo al modelo para responder sin leer código. El resumen del planificador también lleva el propósito por archivo. El tech lead, el MCP y el manual le dicen al modelo que pregunte al mapa antes de leer código y explique la arquitectura desde ahí; el detalle separa quién usa el módulo de qué pruebas lo cubren.
**Dependencias reales en el mapa:** los imports externos de Python (`os`, `django`) ya no se guardan en el grafo; uno de un segmento caía en el módulo raíz y todo parecía depender de él. `from . import x` apunta al propio paquete, no al padre.
**Diagrama de arquitectura en `loom ide`:** con todo listo, una franja por capa unida por flechas; cada módulo es una tarjeta ajustada al ancho del panel con qué hace, qué contiene (tipos y funciones principales) y de qué depende. Las pruebas y migraciones ya no empujan módulos hacia abajo en las capas.
**Qué hay en cada módulo:** cada tarjeta y el árbol listan sus archivos con la línea de su encabezado (también `#` en Python); el propósito del módulo sale solo de lo que habla por él entero (comentario de paquete, `__init__.py`, `index.*` o un módulo de un archivo). Con menos de 80 columnas, una tarjeta por fila.
**Iconos en `loom ide`:** con una Nerd Font (kitty y WezTerm la traen; si no, `loom ide` instala una vez Symbols Nerd Font Mono, solo símbolos, que la terminal usa de respaldo sin cambiar tu fuente) el panel muestra el lenguaje de cada módulo y archivo, estados de tarea, capas y pestañas con iconos. Sin ella, los símbolos Unicode de siempre; `LOOM_ICONS=nerd|plain` lo fuerza. tmux cuenta esos glifos de una celda (`codepoint-widths`) para no correr los bordes. Los renglones partidos de cada archivo conservan su color.
**Todo módulo nuevo dice para qué es:** el arquitecto abre cada carpeta de código nueva con un encabezado de una línea (comentario de paquete en Go, docstring en Python, primera línea `//` en TS/JS) y `esqueleto.Problemas` le devuelve el plano si falta. Es lo que muestra el mapa y lo que lee el siguiente agente.
**Desplazarse en el panel de `loom ide`:** subir después de llegar al final responde de inmediato (el tope vivía en una copia y cada tecla de más se acumulaba); la rueda del mouse desplaza.

## v2.9.2 (31 oct 2026)
**Base que avanzó por fuera de loom, antes de gastar:** `run` se frena si la rama base choca con lo verde sin entregar (commits a mano o de subagentes del conductor con una spec abierta), y `loom status`/`loom_status` lo avisan con los archivos; lo calcula `git merge-tree` sin tocar nada. Antes solo se veía en `ship`, con el trabajo pagado. `ship` nombra la causa en el conflicto de rebase.
**El conductor no hace commits a la base con una spec abierta:** lo dicen su rol y el manual; las reparaciones van por loom. `loom_task_set` sobre una tarea ya verde avisa que el contrato nuevo solo vale si vuelve a correr.

## v2.9.1 (31 oct 2026)
Corrige la compilación en Windows (`SIGWINCH` del fondo de `loom ide`), que frenó el release de v2.9.0.

## v2.9.0 (31 oct 2026)
**Tech lead de `loom ide` más barato:** arranca sin Chrome, sin los MCP del usuario y con sus plugins apagados salvo caveman (de 47k a ~22k tokens de base), y se compacta solo a los 120k; una sesión real llegó a 308k sin compactar y el 77% de su gasto fue releer contexto.
**Deepseek piensa lo que se le pide:** el esfuerzo de loom llega a opencode como `--variant`; el revisor corre en `low` (con flash: 32 s y 5k tokens razonando en vez de 96 s y 15k).
**Menos tareas, más grandes:** planificador y arquitecto parten por funcionalidad o módulo, no por archivo (2 a 6 tareas por feature): cada tarea paga arranque, revisor y reintentos en cada intento.
**ponytail para todos:** la regla "lo mínimo que funciona, reusa lo que hay, stdlib antes que dependencias" entra a todo constructor, al planificador y al arquitecto.
**`loom logs` muestra el gasto real:** entrada, caché leída y escrita, salida, turnos y costo por intento; antes "17477 de entrada" escondía 968k de caché.
**Revisión visual con 3 capturas** por defecto (antes 5; `screens_max` lo cambia).
**loom ide como ventana:** marco doble alrededor de toda la pantalla, cajas cerradas e independientes para Claude, tareas/mapa y uso donde solo la activa se ilumina (con tmux 3.8, cajas flotantes; antes, mosaico); cabecera con el título de Claude y los agentes de loom activos, y una base con loom y las teclas. Un clic en el marco devuelve el foco a Claude. F1 ayuda, F2 agranda el panel, F3 tablero, F4 tema, F12 oculta (también `ctrl+b ctrl+d`). El consumo cabe en 6 filas con su título y el diseño se reacomoda al cambiar el tamaño de la terminal.
**Temas:** `loom theme` (`tema`) elige entre loom, nord, gruvbox, tokyo-night, catppuccin y rose-pine; vale para todos tus proyectos (`~/.loom/theme`) y repinta `loom ide` abierto. `loom theme add` (y `loom_theme_add` por MCP, para pedírselo al agente) guarda temas propios en `~/.loom/themes/`. El plasma del tablero toma los colores del tema y `loom board --still` (el de F3) lo deja quieto.
**Mapa de arquitectura:** con todo entregado, el mapa muestra los bloques del proyecto por capa y de qué depende cada uno en forma de árbol, sin pruebas ni migraciones.

## v2.8.0 (30 oct 2026)
**Spec reescrito sin archivar:** `run` suma a la integración todo lo verde sin entregar, aunque ninguna tarea nueva dependa de ello, y `apply` lo avisa; antes la integración salía de la base y ese trabajo se perdía.
**Ruido juzgado sobre lo integrado:** en `ship --all` el ruido de una tarea se busca en el conjunto ya integrado; si una tarea posterior lo corrigió, ya no la frena para siempre.
**Menos falsos positivos en `ruido`:** las variables CSS (`--sombra-1: …;`) no son comentarios y lo que va entre comillas no es código (`assertNotIn("debugger", js)`).
**Ids únicos entre versiones:** los ids nuevos siguen después de los archivados y `clean` borra las ramas `loom/T-*` sin contrato.
**Login en capturas:** el arquitecto recibe las rutas que salen iguales a otra pantalla (redirect al login) y debe capturarlas con sesión en el script de flujos.
**Revisor que lee `Obsolete:`:** el revisor del bucle y el de la entrega reciben lo que el contrato declara obsoleto.
**Mensajes y control:** "listo_cuando ya pasa" dice qué hacer; `loom stop` para también `apply` y `ship`; `task rm` acepta varios ids; un `:` sin comillas en el spec lo explica.
**`loom status` (`loom_status`):** una línea con la rama base y su punta, la punta de `_integra` y cuánto va por delante, lo verde sin entregar, lo pendiente y lo detenido.
**Capturas con sesión por defecto:** semilla y script reciben `$SCREENS_USER`/`$SCREENS_PASSWORD` (`loom@example.com` / `loom-capturas-1`, o `screens_user`/`screens_password`); el arquitecto siembra ese usuario y el script entra con él. Si las rutas redirigen al login y el script no lo usa, el plano vuelve al arquitecto.
**Tope por tarea:** `tope_tokens_tarea` (`task_token_cap`) detiene una tarea que gastó eso en toda su vida.

## v2.7.1 (30 oct 2026)
Corrige la prueba de `restaurarPruebasBorradas`, que fallaba en CI sin identidad de git y frenó el release de v2.7.0.

## v2.7.0 (30 oct 2026)
**El arquitecto consulta antes de escribir:** paso 1 en la misma sesión: dice en hasta 3 líneas qué hará y, solo si un mal supuesto tiraría el trabajo, hasta 3 preguntas con su default. `apply` se detiene con ellas; el conductor contesta lo que el spec ya resuelve con `loom_answer` (`loom answer`) y pregunta al humano solo el resto. En terminal se preguntan ahí mismo.
**Sin sondeo durante la planeación:** `loom_board` con `wait` ya no vuelve al instante con "no tasks" mientras el arquitecto trabaja, y vuelve en cuanto termina el comando pesado, con la cola de su log.
**Techo total de intentos:** editar el contrato reinicia el tope, pero al doble de intentos pagados la tarea se detiene y pide una decisión del humano.
**Versiones cerradas por MCP:** `loom_archive` cierra la versión después de un `ship --all` verde; el manual y el rol del conductor explican el ciclo spec → ship → archive y prohíben archivar moviendo `.loom/` a mano. `archive` aparta contrato, estado y runs de las tareas entregadas en `.loom/archivo/NNNN-<feature>/`: el siguiente spec arranca con el tablero limpio y un id repetido ya no hereda intentos viejos. Sale `loom_task_get`, duplicado de `loom_task_show`.
**Revisión visual que ve:** el revisor visual no corre en un modelo sin visión (deepseek y demás de opencode fuera de claude/gpt/gemini): busca otro peso que vea o se apaga con aviso. Las capturas idénticas a otra pantalla (una ruta que redirige al login) salen de la revisión con aviso y el revisor no las pide.
**Pruebas viejas protegidas sin modelo:** un intento que borra entero un archivo de prueba que ya existía, sin ruta exacta en `only_touch` ni `Obsolete:`, lo recupera antes de verificar. Era el rechazo más común del revisor.
**Arquitecto más barato:** una corrección que solo arregla el disco contesta `{"unchanged": true}` y se reusa el JSON anterior; reescribirlo costaba hasta 126k tokens de salida por vuelta. Plantillas, estilos y datos (`.html`, `.css`, `.json`…) ya no exigen stub con la marca: su contrato va en `how`, y el arquitecto dejó de rebotar en cada rediseño.
**Revisión visual una vez, con dirección:** solo la última tarea de interfaz de cada cadena pasa por la revisión visual (las intermedias se juzgaban a medio hacer y cada una levantaba la app). El revisor recibe las reglas del spec; la guía del spec pide al conductor una dirección de diseño concreta (tokens, escala tipográfica, elemento distintivo) en vez de adjetivos.
**Liviano de API solo para lo liviano:** con `light` en opencode (`deepseek/...`) y `medium` en claude, el ahorro ya no arranca las tareas medias en el liviano.

## v2.6.0 (29 oct 2026)
**Diccionario de skills:** cada skill dice para qué sirve y qué roles la reciben, y entra solo a la tarea que la usa: implementadores `ponytail`; backend `ponytail` + `codebase-design` (sale `create-a-backend`, que era un catálogo de productos Vercel); interfaz `impeccable`, ahora sin su instalación ni su tabla de comandos y con su piso de calidad en línea; tester `tdd` de mattpocock (sale la de 9,5 KB). El planificador ve el diccionario entero y la skill se instala la primera vez que una tarea la pide; `agent-browser` queda para tareas que manejan un navegador. El orquestador tiene las suyas (`caveman`, `grill-with-docs`, `find-skills`), que `loom ide` instala para Claude Code; `loom_skills` lista el diccionario y `loom_task_set` acepta `skills`.

## v2.5.0 (29 oct 2026)
**Ahorro de cuota por defecto:** una tarea `weight: medium` arranca en el modelo liviano (haiku), tiene 2 intentos y, si deja trabajo y sigue roja, sube al medio con los intentos del contrato; `escalate_after: N` cambia los intentos del barato y `escalate_after: off` vuelve al comportamiento anterior. `heavy` sigue en el medio. El revisor visual corre en el modelo medio (antes el pesado; `agents: { revisor_visual: { model: ... } }` lo cambia) y ve como mucho 5 capturas (`screens_max`): primero la hoja de componentes (`screens_sample`, la ruta que el arquitecto escribe con la identidad visual y un maquetado básico) y el resto repartido entre las pantallas.
**Manual para modelos:** `loom_manual` (y `loom manual`) explica a quien orqueste —claude, codex u opencode con cualquier modelo— el flujo, cada herramienta MCP, cómo convertir una app en herramientas con `loom_wrap` y cómo elegir modelos y proveedores; el `initialize` del MCP trae un resumen en `instructions`, así el orquestador lo recibe sin pedirlo. Una prueba falla si una herramienta nueva no está en el manual.
**Uso de sesión:** `loom usage` ya no manda un mensaje real a `/v1/messages` cuando falla la consulta de la cuenta (gastaba tokens y con API key no traía datos); la consulta de uso de claude se cachea 5 min, respeta el `Retry-After` de un 429 aunque se pase `--probe` y conserva la última lectura buena con su hora. `loom_board` acepta `wait` (hasta 600 s) y espera dentro del servidor a que cambie una tarea: el modelo que orquesta ya no sondea, y cada sondeo le costaba un turno con todo su contexto. Un intento reanudado de claude cuenta solo su gasto: antes sumaba otra vez el de toda la sesión (4 intentos: $2,87 registrados, $0,34 reales) y llenaba antes de tiempo presupuesto y ventanas. **Diseño en UI:** toda tarea de interfaz recibe la skill de diseño aunque el contrato no la pida y el revisor visual rechaza pantallas con cara de plantilla. **Modelos:** `loom models` y `doctor` leen el catálogo de cada CLI instalado, no solo el de `cli:`, y la elección automática prefiere las keys propias del usuario. **MCP:** la guía del spec pone `dont_touch` bajo `constraints` y las herramientas rápidas nunca responden vacío.

## v2.4.0 (28 oct 2026)
**Paridad de contrato en MCP:** `loom_task_set` fija `exposes`, `network`, `weight` (enum `light|medium|heavy`) y `max_retries` (entero); `loom_task_get` es alias de `loom_task_show` y ambos responden con las mismas llaves que `set`; `board --json` trae `weight`, `exposes` y `max_retries`. **Red team políglota:** ataca tareas TypeScript (vitest o jest del proyecto, con `tsc` previo sobre el archivo del ataque) y Rust (pruebas de integración compiladas con `cargo test --no-run`; un pánico en `src/` que se repite es confirmado); el lenguaje sale de los archivos de la tarea y viaja al `--reopen`. **Sandbox bwrap:** todo `listo_cuando`, suite, aceptación y ataque corre con la raíz en solo lectura, `/tmp` limpio, solo el cuarto (y su `.git` común) en escritura, cachés del usuario montadas y sin red salvo `network: true` en la tarea; sin bwrap o con user namespaces bloqueados cae a ejecución nativa con un aviso; `sandbox: off` lo apaga y `doctor` dice el estado. **Docker solo en release:** el esqueleto ya no agrega `docker compose build` a la aceptación; `loom ship --all --release` (o `--tag <versión>`, que además deja un tag anotado local) suma el paso `docker`, y fuera de un release una aceptación `docker ...` de specs viejos se omite. **Scaffolding limpio:** los prompts del arquitecto prohíben comandos de depuración embebidos, bloques `/** */` narrativos en stubs y `moduleResolution` node/node10; el esqueleto y el nuevo paso `tsconfig` de la esclusa lo frenan por código.

## v2.3.0 (28 oct 2026)
`loom wrap` convierte un CLI local (`--cli`, con su `--help` o `man`), una llamada cURL (`--curl`), una captura HAR (`--har`) o un spec OpenAPI/Swagger (`--openapi`, por código y sin modelo) en un puente `.loom/bridges/<nombre>.json`; `loom mcp` sirve cada herramienta como `bridge_<nombre>_<herramienta>`, relee los puentes en cada petición y avisa al cliente con `notifications/tools/list_changed`. La compuerta (`wrap.Verify`) rechaza shells e intérpretes, variables que no sean propiedades requeridas del `inputSchema` y binarios fuera del PATH; los argumentos viajan como elementos del argv, nunca por una shell, un valor que abre su token no puede empezar con `-` (salvo tras `=` en la plantilla o con `allow_leading_dash: true`) y los secretos de encabezados no llegan al modelo. `wrap list|show|rm`. MCP: nuevas `loom_wrap`, `loom_wrap_list`, `loom_wrap_show`, `loom_wrap_rm` y `loom_dna`; `loom_redteam` acepta `reopen`, `keep_tests` y `dry_run`, `loom_heal` acepta `dry_run` y `loom_map` acepta `format: tree|mermaid`.

El examinador ciego cubre Rust: pruebas de integración en `<crate>/tests/loom_blind_<id>.rs` que importan el crate por su nombre (`[lib]` o `[package]`, `-` → `_`), validadas con `cargo test --test <objetivo> --no-run` en un target temporal; solo se aceptan los errores de lo que la tarea todavía no implementa. Un crate sin biblioteca no se examina. El constructor recibe la directiva de código como IR de máquina: diseño guiado por tipos (estados inválidos irrepresentables), eficiencia y determinismo sobre estética, cero comentarios explicativos, código muerto o envoltorios. La esclusa `estricto` frena también `any` en las firmas `expone` de tareas TypeScript, y el comando de pruebas Go detectado y las plantillas de `listo_cuando` corren `go vet` antes de `go test`.

El panel de uso de `loom ide` y `loom usage` muestran el uso real de las cuentas: claude con las mismas ventanas que su `/usage` (5 h, semana y, si el plan las tiene, opus y sonnet), con barra, porcentaje y cuánto falta para el reinicio, leídas con la sesión del CLI; codex con los límites de su última sesión; opencode no tiene medidor. Debajo, las tareas y los tokens que gastó loom.

## v2.2.0 (27 oct 2026)
Modelos por rol: el pesado solo lo usan el arquitecto, el planificador y `heal`; el chat de `loom ide` corre en el medio (`--model`, nunca Opus) y un constructor de tarea `weight: heavy` usa el medio salvo que `heavy_builder:` en `config.yml` diga otra cosa. `loom_board` y `loom_log` del MCP devuelven solo lo que cambió desde la última llamada. Cuatro lenguajes de primera clase en la esclusa: nuevo paso `estricto` que frena `@ts-ignore`, `@ts-nocheck` y `any` en TypeScript, `unsafe` en Rust si el contrato no lo justifica (`risks`, `notes` o `exposes` lo nombran) y funciones Python sin tipos completos en argumentos y retorno; las plantillas de pruebas pasan a la forma estricta (`go vet`, `cargo check` + `clippy -D warnings`, `tsc --noEmit --strict` + vitest, `mypy --strict` + `ruff` + pytest) y el arquitecto recibe esas formas para `verify`. El examinador ciego sigue sin cubrir Rust.

## v2.1.0 (27 oct 2026)
`loom mcp` sirve loom a un cliente MCP por stdio, sin dependencias nuevas: las herramientas rápidas (`loom_map`, `loom_board`, `loom_check`, `loom_apply_dry_run`...) responden en vivo y las pesadas (`loom_up`, `loom_run`, `loom_ship`, `loom_redteam`, `loom_heal`) arrancan desprendidas y devuelven pid y registro. El modelo del chat entrevista al humano, escribe el spec (`loom_spec_write`) y fija los permisos de cada tarea (`loom_task_set`: `only_touch`, `dont_touch`, peso, intentos); el código revierte lo que se salga. `loom ide` abre una sesión de tmux con Claude ya conectado a loom a la izquierda (2/3) y, a la derecha (1/3), tablero, mapa y consumo en vivo; se oculta con ctrl+b d y se retoma con `loom ide`. `loom doctor` revisa tmux y claude.

`loom redteam`: un saboteur escribe pruebas hostiles contra lo que una tarea expone, en un worktree efímero que siempre se borra, con una sola llamada al modelo por tarea. Solo ataca invariantes reales (ids del spec, reglas, aceptación, ADN activo o clases de robustez) y el código decide qué prueba: un crash o carrera dentro del código de la tarea que se reproduce dos veces es *confirmado*, una aserción inventada es solo una *afirmación* y un test que no compila se descarta. `--reopen` mete el test reproductor en el contrato de la tarea dueña de la firma y la reabre; `--keep-tests` lo conserva en `.loom/redteam/`. `redteam: off|warn|block` en `config.yml` (o `loom ship --redteam`) lo suma a la esclusa de salida como paso `redteam`; con `block` solo frena un crash confirmado. Mensajes de los paquetes internos (esclusa, bucle, spec, contratos) también en inglés o español según el idioma elegido.

## v2.0.1 (26 oct 2026)
`config.yml` se escribe con llaves en inglés (`tests`, `models: light|medium|heavy`, `agent_timeout`...) y las españolas se siguen leyendo; `resume_below_pct: 0` ya no apaga `--resume` (0 es el default, `off` lo apaga). Los comandos `limpiar`, `modelos` y `reparar` pasan a `clean`, `models` y `repair`, con los nombres viejos como alias. El idioma se elige en `loom init`, con `loom language [en|es]` o en el instalador; la ayuda, los mensajes, el mapa y el tutorial lo siguen y los prompts siguen en inglés. `loom tutorial`: recorrido paginado para quien llega nuevo.

## v2.0.0 (26 oct 2026)
**devclean pasa a llamarse loom**, por el telar de Jacquard: el humano diseña el patrón y la máquina teje el código. Binario `loom`, carpeta `.loom/` (un `.devclean/` existente se migra solo la primera vez), `loom.spec.yml` (`devclean.spec.yml` se sigue leyendo), ramas `loom/<id>` y variables `LOOM_*`. Inglés primero y contexto bajo control. **Migración desde 1.x:** los contratos y specs que escribe devclean ahora usan llaves en inglés (`title`, `done_when`, `only_touch`, `weight: light|medium|heavy`...), así que un binario 1.x no los lee; el 2.0 sigue leyendo todo lo escrito en español y las banderas en español (`--agentes`, `--revisar`, `--integrar`, `--fondo`, `--reintentar`, `--todas`) siguen funcionando como alias. Los prompts de todos los roles y el JSON que devuelve el modelo pasan a inglés (se aceptan también las llaves en español); `language: es` en `config.yml` pide en español solo la prosa para el humano. Contador de contexto por sesión: con claude, el siguiente intento continúa la sesión (`--resume`) con un mensaje corto mientras use menos del `resume_below_pct` (70 %) de la ventana, y arranca de cero por encima; `usage` muestra el pico de contexto y las reanudaciones. Código para agentes: los prompts piden código denso sin comentarios para humanos y el paso `ruido` frena código comentado, `TODO`/`FIXME`/`HACK`/`NOTE`/`NO TOCAR` y rachas de más de 2 líneas de comentario. Grafo incremental del repo (`devclean graph`, `.devclean/repo-graph.json`) que leen el planificador y el arquitecto. El spec es estado vivo: `.devclean/state.json` guarda un hash por requirement, regla, aceptación y restricción, `apply --dry-run` muestra el delta, el planificador recibe solo lo que cambió y se admiten varios specs (`specs/*.yml`). `README.md` en inglés y el español en `README.es.md`. Nuevos comandos: `loom dna` (arquetipos de diseño `hexagonal`, `zero-deps`, `crash-early`, `functional-core` que entran a cada prompt, y la esclusa `dna` que bloquea dependencias nuevas en manifiestos con `zero-deps` y que el dominio importe infraestructura con `hexagonal`/`functional-core`), `loom sketch` (entrevista de cuatro preguntas que termina en un spec) y `loom heal --from crash.log` (diagnostica un fallo, agrega al spec la regla y el criterio que faltaban y corre la tarea correctiva). Logo y encabezado de la TUI de loom. `loom map` (alias `view`) dibuja el sistema sin abrir código: módulos, contratos `expone` con quién los consume, imports, ADN activo y estado de las compuertas, como árbol en terminal, `--mermaid` o `--json`.

## v1.11.5 (8 oct 2026)
El tope de intentos no cuenta los que se gastaron contra otra base: arreglarla y reintentar ya no pide tocar el contrato; aviso, al aplicar el plan y al fallar la aceptación, del comando que nombra una prueba que no existe (y dónde está si solo cambia el prefijo); `doctor` y `ship --todas` avisan antes de empezar si la cuenta activa de gh no puede subir a origin; comentarios y datos de prueba sin nombres de proyectos.

## v1.11.4 (8 oct 2026)
Una entrega conjunta cortada (Ctrl+C, kill) ya no deja las ramas de los cuartos aplanadas: sus puntas se guardan en `.devclean/puntas.json` y el `ship --todas` o `run` siguiente las devuelve (`RestaurarPuntas`); el fallo del conjunto nombra la prueba que falló y `reparar` encuentra sola a la tarea que la escribió, con unittest/Django, pytest y jest/vitest; ningún git de la entrega pregunta credenciales, tampoco por el askpass de un IDE, y el `fetch` tiene tope de tiempo; el paso `ruido` deja imprimir al archivo que declara un `main` aunque no viva en `cmd/` o `scripts/`.

## v1.11.3 (8 oct 2026)
Docker solo se exige en proyectos generados desde cero (sobre código existente se pide con "con docker"); entrega local aunque haya remoto (`--local` en `ship` y `up`, o `entrega: local` en `config.yml`); cuartos y ramas de otra corrida se descartan en vez de reusarse (`soltarSinRastro`); `run` se frena si el trabajo verde del que depende una tarea ya no existe; aviso cuando la rama actual no es la base; la respuesta del arquitecto con prosa antes del JSON ya no cuesta una ronda de corrección (`plan.CuerpoJSON`); Django detecta `python manage.py test`; con claude, la corrección del arquitecto continúa su sesión en vez de releer el repo (`--resume`) y `tope_arquitecto_usd` corta cada invocación (`--max-budget-usd`); los cuartos heredan el entorno de Python del repo y del cuarto del que parten en vez de reinstalar de cero; la suite se corre en la base antes de planear y, si ya falla, se avisa; lo que un agente arregla fuera de su alcance se revierte pero queda como parche aplicable; la base por defecto es la rama actual, no `main`; `claude-sonnet-5-5` y `claude-haiku-5-5` en el catálogo de claude y como preferidos; los `.env*` que nombran un ambiente real (`prod`, `production`, `staging`, `stage`, `live`) no se copian a los cuartos; un cuarto reusado cuyo rebase choca en commits intermedios se aplana sobre la base nueva, y si no puede, avisa; con entrega local la esclusa no toca la red y el `fetch` nunca pregunta credenciales; la rama de entrega hereda el entorno de Python de los cuartos que integra.

## v1.11.2 (1 oct 2026)
`arquitecto_economico` arranca cambios incrementales con el modelo medio; el parser de contratos tolera campos desconocidos (aviso en lugar de fallo); modificadores y genéricos de TypeScript en la verificación de firmas (`NombreDeFirma`, `FirmaVerificable`).

## v1.11.1
Libera los cuartos al archivar (`devclean limpiar`) y rechaza la prueba del agente que pasa sin su implementación.

## v1.11.0
Examinador ciego conectado a las tareas del esqueleto y extendido a TypeScript/JavaScript (y a Python en monorepos); `devclean reparar`; la entrega ya no reescribe las ramas de los cuartos.

## v1.10.0
Codex como tercer CLI; tablero que cabe en la terminal (filtro, detalle, entrega conjunta); `devclean archive` (historial tipo ADR de los features probados); arreglos de entrega: dry-run que reescribía la rama, "ya pasa" falso y pruebas viejas que nadie podía actualizar.

## v1.9.0
Cuartos fuera del árbol del proyecto (`room.Dir`); lo pensado por el arquitecto viaja como `Idea:` en cada stub (una tarea es un módulo entero); menos contexto por turno: prompt de sistema propio para claude y lista de archivos al final del prompt.

## v1.8.0
Mantenimiento incremental por spec (un `up` sobre el mismo spec no replanea; uno editado solo manda lo que cambió, `spec.IntencionFile`; ids de requerimiento con `cubre`); evolución de código existente con docker compose; revisión visual con capturas de flujos.

## v1.7.0
Esqueleto plano (cada tarea escribe su prueba desde `Casos:`); presupuesto que cuenta la caché; modelos gratis de opencode mezclados con claude; tope de 3 agentes pagados; escalera sin opus.

## v1.1.0 (18 sep 2026)
Requirements as Code: `devclean.spec.yml` declara requirements, reglas, aceptación y restricciones; los contratos de tarea quedan como IR; el grafo se valida antes de ejecutar y la aceptación global corre sobre el conjunto integrado.
