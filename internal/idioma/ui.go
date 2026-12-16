package idioma

// T translates a user-facing text written in Spanish into English unless the
// language is Spanish. An unknown text comes back unchanged, so a message
// nobody translated yet still reads in Spanish instead of breaking.
func T(es string) string {
	if Es() {
		return es
	}
	if en, ok := textos[es]; ok {
		return en
	}
	return es
}

// textos maps each Spanish UI text to its English version. Keep the printf
// verbs in the same order.
var textos = map[string]string{
	"varias tareas listas sin integrar · corre loom run para armarlas": "several ready tasks not integrated · run loom run to build them",
	"sin versión armada sin entregar · se abre la base":                "no built version left to ship · opening the base",
	"aviso · dependencias sin instalar · %v":                           "warning · dependencies not installed · %v",
	"estás en la versión armada · %s · sal con exit":                   "you are in the built version · %s · leave with exit",
	"sin terminal ni tmux · abre una terminal y corre: cd %s && %s":    "no terminal or tmux · open a terminal and run: cd %s && %s",
	"tmux no abrió la ventana · %v":                                    "tmux did not open the window · %v",
	"no se pudo levantar la app · %w":                                  "could not start the app · %w",
	"la app se cerró al abrir · detalle en %s":                         "the app closed on start · details in %s",
	"la app no respondió en %s · %v · detalle en %s":                   "the app did not answer at %s · %v · details in %s",
	"aviso · la semilla falló · detalle en %s":                         "warning · the seed failed · details in %s",
	"vista previa apagada":                                             "preview turned off",
	"no hay vista previa abierta":                                      "no preview open",
	"vista previa en %s · apágala con loom preview --stop":             "preview at %s · turn it off with loom preview --stop",
	"usuario %s · clave %s":                                            "user %s · password %s",
	"vista previa en la ventana de tmux «vista» · %s":                  "preview in the tmux window «vista» · %s",
	"vista previa abierta · %s · apágala con loom preview --stop":      "preview open · %s · turn it off with loom preview --stop",
	"vista previa en":             "preview at",
	"· vía del plan: %s":          "· plan route: %s",
	"arquitecto · sin config: %v": "architect · no config: %v",
	"un modelo barato juzga el tamaño al aplicar · chico sin arquitecto, complejo con arquitecto · %d requerimientos, %d caracteres": "a cheap model judges the size on apply · small goes without architect, complex goes to the architect · %d requirements, %d characters",
	"· el juez del tamaño no respondió · %v · decide el largo: %d de %d caracteres":                                                  "· the size judge did not answer · %v · length decides: %d of %d characters",
	"· juez del tamaño: chico · %s":                          "· size judge: small · %s",
	"· juez del tamaño: complejo · %s · sigue el arquitecto": "· size judge: complex · %s · the architect takes it",
	"respuesta sin JSON":                                     "answer without JSON",
	"respuesta sin veredicto":                                "answer without a verdict",
	"el plan pide %d tareas, más de %d":                      "the plan asks for %d tasks, more than %d",
	"el plan toca %d archivos, más de %d":                    "the plan touches %d files, more than %d",
	"arquitecto_economico apagado":                           "arquitecto_economico off",
	"forzado con --arquitecto":                               "forced with --arquitecto",
	"lleva":                                                  "running for",
	"capturas de la interfaz actual":                         "screenshots of the current interface",
	"script de flujos":                                       "flow script",
	"la base no tiene %s":                                    "the base has no %s",
	"%d requerimientos quitados":                             "%d requirements removed",
	"solo supuestos o sin requerimientos nuevos":             "only assumptions or no new requirements",
	"arquitecto · ":                                          "architect · ",
	"%d intentos pagados sin verde, contando ediciones del contrato · la tarea necesita una decisión del humano: dividirla, cambiar el spec o quitarla": "%d paid attempts without green, counting contract edits · the task needs a human decision: split it, change the spec or remove it",
	"· el arquitecto no dio su resumen · sigue sin consulta": "· the architect gave no summary · continuing without the check-in",
	"· el arquitecto hará: %s":                               "· the architect will build: %s",
	"el arquitecto tiene preguntas antes de escribir · contesta con loom answer \"<r1>\" \"<r2>\" (vacío = su default) y vuelve a correr apply": "the architect has questions before writing · answer with loom answer \"<a1>\" \"<a2>\" (empty = its default) and run apply again",
	"✓ respuestas guardadas · vuelve a correr apply: el arquitecto sigue su misma sesión":                                                       "✓ answers saved · run apply again: the architect continues its same session",
	"el agente pregunta: %s · contesta con loom answer %s \"<respuesta>\" y loom run la continúa":                                               "the agent asks: %s · answer with loom answer %s \"<answer>\" and loom run continues it",
	"✓ respuesta guardada · loom run continúa %s donde quedó":                                                                                   "✓ answer saved · loom run continues %s where it left off",
	"%s no tiene una pregunta pendiente · mira por qué paró con loom logs %s":                                                                   "%s has no pending question · see why it stopped with loom logs %s",
	"no hay preguntas pendientes del arquitecto":                                                                                                "the architect has no pending questions",
	"· revisión visual apagada · %s no ve imágenes y ningún peso de modelos: ve · pon un modelo claude en el rol revisor_visual":                "· visual review off · %s cannot see images and no models: weight can · set a claude model for the revisor_visual role",
	"· revisión visual con %s · %s no ve imágenes":                                                                                              "· visual review with %s · %s cannot see images",
	"· %s · %d capturas iguales a otra pantalla (¿redirige al login?) · fuera de la revisión · captura con sesión en screens_script":            "· %s · %d screenshots identical to another screen (login redirect?) · left out of the review · capture with a session in screens_script",
	"· no se pudieron apartar las tareas entregadas · %v · muévelas con loom task rm":                                                           "· could not set the shipped tasks aside · %v · remove them with loom task rm",
	"· %d tareas apartadas en %s":                                    "· %d tasks set aside in %s",
	"tú diseñas el patrón · loom teje el código":                     "you design the pattern · loom weaves the code",
	"✓ idioma: %s":                                                   "✓ language: %s",
	"← → navegar · enter siguiente · q salir":                        "← → navigate · enter next · q quit",
	"← atrás · enter o q para salir":                                 "← back · enter or q to exit",
	"tutorial":                                                       "tutorial",
	"· nuevo en loom · corre loom tutorial para un recorrido guiado": "· new to loom · run loom tutorial for a guided tour",
	// run view
	"CORRIDA": "RUN", "pendiente": "pending", "pendientes": "pending", "verdes": "green",
	"verde en ": "green in ", "la corre otra corrida · pid": "another run has it · pid", "sin saldo · queda pendiente": "out of credit · stays pending",
	"detenida": "stopped", "intento %d": "attempt %d", "1 intento": "1 attempt", " intentos": " attempts",
	"ATASCO · ": "STUCK · ", " sin señal": " no signal",
	// attempt phases
	"agente": "agent", "examen": "exam", "verificando": "verifying", "revision": "review", "trabajando": "working",
	// board
	"LISTO PARA ENTREGAR": "READY TO SHIP", "EN CURSO": "RUNNING", "DETENIDO": "STOPPED", "PENDIENTE": "PENDING",
	"INTERRUMPIDA · sin señal hace ": "INTERRUPTED · no signal for ", " · run --reintentar": " · run --retry",
	"presupuesto ": "budget ", " tareas": " tasks", " líneas más arriba": " lines above", " líneas más abajo": " lines below",
	"sin tareas · empieza con loom plan \"lo que necesitas\"":                 "no tasks · start with loom plan \"what you need\"",
	"j/k · / filtra · d detalle · s entrega · S todas · r reintenta · q sale": "j/k · / filter · d detail · s ship · S all · r retry · q quit",
	"j/k · / · d · s · S · r · q sale":                                        "j/k · / · d · s · S · r · q quit",
	// exit gate
	"ESCLUSA DE SALIDA · ": "EXIT GATE · ",
	"historial":            "history", "ruido": "noise", "secretos": "secrets", "presupuesto": "budget",
	"dependencias": "dependencies", "suite_oculta": "hidden suite",
	"hist": "hist", "secr": "secrets", "presu": "budget", "iface": "iface", "deps": "deps", "bisec": "bisect", "oculta": "hidden", "hand": "handoff",
	"dry-run · sin PR": "dry-run · no PR", "entregable · --dry-run, sin PR": "deliverable · --dry-run, no PR",
	"entregable · %d tareas en la rama %s · --dry-run, sin PR": "deliverable · %d tasks on branch %s · --dry-run, no PR",
	"sin ruido": "no noise", "expone lo prometido": "exposes what was promised",
	// lists and spinner
	"j/k mueve · enter elige · q cancela":                                          "j/k move · enter pick · q cancel",
	"j/k mueve · espacio marca · a todas · n ninguna · enter confirma · q cancela": "j/k move · space mark · a all · n none · enter confirm · q cancel",
	" más arriba": " above", " más abajo": " below", "interrumpido": "interrupted",
	// task detail
	"  la tarea todavía no corre":        "  the task has not run yet",
	"Qué hace y por qué":                 "What it does and why",
	"Cómo se verifica y qué puede tocar": "How it is checked and what it may touch",
	"Estado":                             "Status", "Por qué": "Why", "Termina cuando": "Done when", "Puede tocar": "May touch",
	"Espera a": "Waits for", "Peso": "Weight", "Pregunta": "Question",
	"Intentos": "Attempts", " archivos": " files", " · a despliega": " · a expands",
	"falló sin motivo registrado":                   "failed with no recorded reason",
	"salió de su alcance: ":                         "went out of scope: ",
	"el revisor pidió cambios: ":                    "the reviewer asked for changes: ",
	"intento ":                                      "attempt ",
	"j/k desplaza · a archivos · d vuelve · q sale": "j/k scroll · a files · d back · q quit",
	"j/k desplaza · a archivos · esc vuelve":        "j/k scroll · a files · esc back",
	// commands
	"✓ dna activo: %s": "✓ active dna: %s", "· sin dna · loom dna add <nombre>": "· no dna · loom dna add <name>",
	"cancelado · no se escribió nada": "cancelled · nothing was written", "descartado · no se escribió nada": "discarded · nothing was written",
	"¿escribir %s? [s/n]": "write %s? [y/n]",
	"✓ spec escrito en %s · siguiente: loom apply --dry-run · loom up": "✓ spec written to %s · next: loom apply --dry-run · loom up",
	"sketch · buscando lo que no pensaste":                             "sketch · finding what you did not think of", "sketch · armando el spec": "sketch · writing the spec",
	"¿Qué quieres construir?": "What do you want to build?", "una línea · enter envía · esc cancela": "one line · enter sends · esc cancels",
	"enter sin escribir = que decida loom · esc cancela": "enter with no text = let loom decide · esc cancels",
	"heal · buscando qué le faltaba al spec":             "heal · finding what the spec was missing",
	"causa      %s": "cause      %s", "regla      %s": "rule       %s", "criterio   %s": "criterion  %s", "reproduce  %s": "reproduces %s", "tocar      %s": "touches    %s",
}
