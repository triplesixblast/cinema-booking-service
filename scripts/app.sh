#!/usr/bin/env bash
# бэкенд и фронтенд в фоне для локальной разработки: make app-up, app-logs, app-down
set -euo pipefail

cd "$(dirname "$0")/.."
run=.run
mkdir -p "$run"

# переменные из .env, но заданные при запуске важнее, как в make run
saved="$(export -p)"
set -a
[ -f .env ] && . ./.env
set +a
eval "$saved"

addr="${HTTP_ADDR:-:8080}"
backend_port="${addr##*:}"
web_port="${WEB_PORT:-5173}"

alive() {
  [ -f "$run/$1.pid" ] && kill -0 "$(cat "$run/$1.pid")" 2>/dev/null
}

# setsid отвязывает процесс от терминала: он переживёт закрытие окна и не получит Ctrl+C
start() {
  local name=$1
  shift
  setsid "$@" >"$run/$name.log" 2>&1 </dev/null &
  echo $! >"$run/$name.pid"
}

stop() {
  local name=$1 pid
  if ! alive "$name"; then
    rm -f "$run/$name.pid"
    return
  fi
  pid=$(cat "$run/$name.pid")
  # вся группа процессов: у vite есть дочерние процессы
  kill -TERM -- "-$pid" 2>/dev/null || true
  for _ in $(seq 75); do
    kill -0 "$pid" 2>/dev/null || break
    sleep 0.2
  done
  kill -KILL -- "-$pid" 2>/dev/null || true
  rm -f "$run/$name.pid"
  echo "$name остановлен"
}

wait_ready() {
  local name=$1 url=$2
  for _ in $(seq 100); do
    curl -sf -o /dev/null "$url" && return
    if ! alive "$name"; then
      break
    fi
    sleep 0.2
  done
  echo "$name не запустился, последние строки $run/$name.log:" >&2
  tail -n 20 "$run/$name.log" >&2
  return 1
}

summary() {
  cat <<MSG
  сайт      http://localhost:$web_port
  API       http://localhost:$backend_port/api/v1, документация http://localhost:$backend_port/docs
  графики   http://localhost:3000 (Grafana), http://localhost:9090 (Prometheus)
логи: make app-logs, остановить: make app-down
MSG
  if [ "$backend_port" != 8080 ]; then
    echo "Prometheus опрашивает бэкенд на порту 8080, данных с порта $backend_port на графиках не будет" >&2
  fi
}

up() {
  if alive backend || alive frontend; then
    echo "уже запущено"
    summary
    return
  fi
  [ -d frontend/node_modules ] || (cd frontend && npm ci --no-fund --no-audit)
  local out
  out=$(./backend/bin/migrate up 2>&1 && ./backend/bin/migrate seed 2>&1) || {
    echo "$out" >&2
    return 1
  }

  start backend ./backend/bin/server
  wait_ready backend "http://127.0.0.1:$backend_port/readyz" || { stop backend >/dev/null; return 1; }

  start frontend env BACKEND_URL="http://127.0.0.1:$backend_port" \
    bash -c "cd frontend && exec ./node_modules/.bin/vite --port $web_port --strictPort"
  wait_ready frontend "http://localhost:$web_port/" || { stop frontend >/dev/null; stop backend >/dev/null; return 1; }

  echo "Кинотеатр запущен"
  summary
}

case "${1:-}" in
  up) up ;;
  down)
    stop frontend
    stop backend
    ;;
  logs)
    if [ ! -f "$run/backend.log" ]; then
      echo "логов нет, сначала make app-up" >&2
      exit 1
    fi
    trap 'exit 0' INT
    tail -n 30 -F "$run/backend.log" "$run/frontend.log"
    ;;
  *)
    echo "usage: $0 up|down|logs" >&2
    exit 2
    ;;
esac
