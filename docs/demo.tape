# Tape de vhs para grabar el GIF de loom ide, el espacio de trabajo.
#   vhs docs/demo.tape
#
# Graba loom ide: el conductor (claude falso de demo-env.sh) recibe el
# pedido, planea y lanza un loom run de verdad; el tablero, el mapa, el
# grafo de git y el consumo del panel derecho cambian en vivo, y entrega
# con la esclusa de ship sin salir del ide.
#
# La preparacion va entre Hide/Show: compilar, entrar al repo de demo y
# exportar el entorno no le dicen nada a quien mira el GIF.
#
# HOME apunta al home falso que crea demo-env.sh: el ledger de consumo vive
# en $HOME/.loom y sin aislarlo el GIF publica el gasto real de quien
# graba. TMUX_TMPDIR levanta un servidor tmux nuevo: uno ya abierto por
# quien graba hereda su PATH y abriria el claude real.
#
# Las esperas son Wait+Screen sobre lo que el comando imprime, no Sleep a
# ojo: un Sleep corto cortaba la corrida a la mitad en una maquina lenta y
# uno largo dejaba segundos muertos.
#
# OJO: en vhs, Type manda los caracteres literal (no escapa $). Escribir
# \$PATH rompe el PATH. Aqui va $PATH tal cual.
# En vhs, Width y Height son PIXELES (tamano de la imagen final).

Output docs/demo.gif

Set Shell bash
Set FontFamily "JetBrainsMono Nerd Font Mono"
Set FontSize 16
Set Width 1400
Set Height 800
Set Padding 16
Set Framerate 24
Set TypingSpeed 40ms
Set WaitTimeout 180s

# ---------- preparacion: fuera del GIF ----------
Hide
Type "sh scripts/demo-env.sh"
Enter
Wait+Screen /demo ready/
Type "cd /tmp/loom-demo"
Enter
Type "export PATH=/tmp/fakebin:$PATH HOME=/tmp/loom-demo-home OPENCODE_API_KEY=demo TMUX_TMPDIR=/tmp/loom-demo-tmux"
Enter
Type "mkdir -p $TMUX_TMPDIR && clear"
Enter
Show

# ---------- ide: conductor a la izquierda, tablero, mapa, git y consumo a la derecha ----------
# El conductor falso recorre el panel (detalle, mapa, grafo de git, F3, F1)
# y entrega con la esclusa de ship dentro del mismo ide
Type "loom ide"
Enter
Wait+Screen /Shipped/
Sleep 4s
# ctrl+b d suelta la sesion; el trabajo sigue en tmux
Ctrl+B
Type "d"
Sleep 2s

Hide
Type "tmux kill-server; clear"
Enter
