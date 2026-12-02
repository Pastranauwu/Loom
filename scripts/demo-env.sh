#!/bin/sh
# Prepara el entorno para grabar la TUI de loom: agente falso con pausa
# (para que se vea la animación) y un repo de demo en /tmp/loom-demo.
# No corre ningún comando de loom; eso lo hace el tape con la TUI.
set -e

raiz="$(cd "$(dirname "$0")/.." && pwd)"
bin="${LOOM_BIN:-$raiz/loom}"
# siempre recompila: go build es incremental y un binario viejo grababa
# una demo que ya no corresponde al código del repo
if [ -z "$LOOM_BIN" ]; then
  echo "building loom..."
  (cd "$raiz" && go build -o loom ./cmd/loom) || exit 1
fi

# un ide de una grabación anterior sigue vivo si vhs falló a la mitad: su
# loom tiene ocupado el binario y el cp de abajo falla
pkill -f '^/tmp/fakebin/' 2>/dev/null || true
pkill -f 'tmux.*loom-loom-demo' 2>/dev/null || true

# agente falso
mkdir -p /tmp/fakebin
cat > /tmp/fakebin/opencode <<'EOF'
#!/bin/sh
if [ "$1" = "--version" ]; then echo "0.1.0"; exit 0; fi
# catalogo de modelos: sin esto init guardaba la salida JSON del agente
# como id de modelo y la corrida lo imprimia como nombre
if [ "$1" = "models" ]; then
  printf '%s\n' anthropic/claude-haiku-4-5 anthropic/claude-sonnet-4-5 anthropic/claude-opus-4-1
  exit 0
fi
dir="."; prev=""
for a in "$@"; do [ "$prev" = "--dir" ] && dir="$a"; prev="$a"; done
case "$2" in
  *"loom's planner"*)
    printf '%s\n' '{"type":"message","part":{"type":"text","text":"[{\"title\":\"CSV exporter\",\"done_when\":\"test -f src/csv/export.go\",\"only_touch\":[\"src/csv/**\"]},{\"title\":\"JSON exporter\",\"done_when\":\"test -f src/json/export.go\",\"only_touch\":[\"src/json/**\"]}]"}}'
    printf '%s\n' '{"type":"step_finish","tokens":{"input":10,"output":5}}'
    ;;
  *)
    for path in $(printf '%s' "$2" | grep -o 'test -f [^ ]*' | awk '{print $3}'); do
      mkdir -p "$dir/$(dirname "$path")"
      echo "demo" > "$dir/$path"
      printf '%s\n' "{\"type\":\"message\",\"part\":{\"type\":\"text\",\"text\":\"escribiendo $path\"}}"
    done
    sleep 12
    printf '%s\n' '{"type":"step_finish","tokens":{"input":100,"output":20}}'
    ;;
esac
EOF
chmod +x /tmp/fakebin/opencode
cp "$bin" /tmp/fakebin/loom

# claude falso para `loom ide`: simula al conductor, lanza un loom run y
# un ship de verdad y recorre el panel derecho con tmux (detalle de una
# tarea, mapa, grafo de git, F1 y F3) para que el GIF muestre el ide entero.
# Sin tokens: lo que importa del GIF es el espacio de trabajo
cat > /tmp/fakebin/claude <<'EOF'
#!/bin/sh
# solo el conductor de loom ide (lleva --mcp-config) se queda abierto;
# init y doctor lo sondean y no deben colgarse
case "$*" in *--mcp-config*) ;; *) echo "2.0.0"; exit 0;; esac
acento='\033[38;2;79;179;162m'; tenue='\033[2m'; fin='\033[0m'
escribe() {
  printf "${acento}> ${fin}"
  printf '%s\n' "$1" | fold -w1 | while IFS= read -r c; do printf '%s' "${c:- }"; sleep 0.05; done
  printf '\n\n'
}
herramienta() { printf "${acento}●${fin} %s ${tenue}%s${fin}\n" "$1" "$2"; sleep "${3:-1}"; }
# teclas al navegador del panel derecho, como si las tocara quien mira
nav=$(tmux list-panes -s -F '#{pane_id} #{pane_start_command}' | awk '/panel nav/{print $1; exit}')
tecla() { tmux send-keys -t "$nav" "$1"; sleep "${2:-2}"; }
# F1/F3 pasan por las teclas de la sesión (popups), no por un panel
# display-popup retiene al cliente que lo pidió hasta cerrarse: en segundo plano
funcion() { tmux send-keys -K "$1" &  sleep "${2:-3}"; tmux send-keys -K "${3:-q}"; sleep 1; }
printf '\033]2;Claude Code\007'
clear
sleep 1
escribe "add a CSV and a JSON exporter"
herramienta loom_map "reading the repo"
herramienta loom_spec_write "loom.spec.yml"
herramienta loom_apply "2 tasks · T-001 export module · T-002 API docs"
printf '\nTwo independent tasks with no shared files: they run in parallel,\neach in its own worktree.\n\n'
sleep 2
herramienta loom_run "2 agents" 0
loom run --agents 2 --executor opencode --plain >/dev/null 2>&1 &
herramienta loom_board "wait" 0
sleep 3
tecla Enter 4   # detalle de T-001: contrato y lo que hace el agente
tecla Escape 1
tecla 2 4       # mapa del repo con las tareas en obra
tecla 1 1
wait
printf '\nBoth green. done_when decided that, not me.\n\n'
sleep 2
herramienta loom_ship "--all" 0
loom ship --all
printf "\n"
tecla 3 5       # grafo de git: las ramas de cada tarea fusionadas
tecla 1 1
funcion F3 5    # tablero completo
funcion F1 4 Escape
printf 'Shipped. Nothing reached main without passing the gates.\n\n'
exec sleep 600
EOF
chmod +x /tmp/fakebin/claude

# npx falso: loom ide trae las skills del orquestador con npx; en la demo
# no hace falta red
printf '#!/bin/sh\nexit 0\n' > /tmp/fakebin/npx
chmod +x /tmp/fakebin/npx

# HOME aislado: el ledger de consumo vive en $HOME/.loom, y sin esto
# el GIF grabaria el gasto real de quien graba. El tape exporta este HOME.
casa=/tmp/loom-demo-home
rm -rf "$casa"
mkdir -p "$casa/.loom"
# sin la marca, loom ide instala la Nerd Font en el home falso
touch "$casa/.loom/fuente-nerd"
cat > "$casa/.gitconfig" <<'GITCFG'
[user]
	name = loom demo
	email = demo@loom.local
[init]
	defaultBranch = main
GITCFG

# repo de demo en ruta fija
rm -rf /tmp/loom-demo
mkdir /tmp/loom-demo
cd /tmp/loom-demo
git init -b main -q
git -c user.email=t@t -c user.name=t commit --allow-empty -m init -q
HOME="$casa" PATH="/tmp/fakebin:$PATH" /tmp/fakebin/loom init --pruebas true --plain >/dev/null

cat > .loom/tasks/T-001.md <<'EOF'
---
version: 1
id: T-001
title: create the export module
done_when: test -f src/export.go
only_touch: ["src/**"]
max_retries: 3
max_lines: 200
---
EOF
cat > .loom/tasks/T-002.md <<'EOF'
---
version: 1
id: T-002
title: document the API
done_when: test -f docs/api.md
only_touch: ["docs/**"]
max_retries: 3
max_lines: 200
---
EOF

echo "demo ready in /tmp/loom-demo"
