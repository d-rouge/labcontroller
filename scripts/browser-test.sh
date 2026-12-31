#!/bin/sh
set -eu

: "${TEST_POSTGRES_URI:?Set TEST_POSTGRES_URI to the PostgreSQL instance for browser tests}"

cd "$(dirname "$0")/.."
run_dir="$(mktemp -d)"
export TEST_POSTGRES_SCHEMA="labcontroller_browser_$$_$(date +%s)"
BROWSER_TEST_PASSWORD="$(openssl rand -hex 24)"
export BROWSER_TEST_PASSWORD
api_pid=
controller_pid=
assistant_pid=
browser_port="${LABCONTROLLER_BROWSER_PORT:-8080}"
export LABCONTROLLER_BROWSER_PORT="$browser_port"

cleanup() {
  result=$?
  trap - EXIT INT TERM
  if [ -n "$api_pid" ]; then
    kill "$api_pid" 2>/dev/null || true
    wait "$api_pid" 2>/dev/null || true
  fi
  if [ -n "$controller_pid" ]; then
    kill "$controller_pid" 2>/dev/null || true
    wait "$controller_pid" 2>/dev/null || true
  fi
  if [ -n "$assistant_pid" ]; then
    kill "$assistant_pid" 2>/dev/null || true
    wait "$assistant_pid" 2>/dev/null || true
  fi
  if [ "$result" -ne 0 ]; then
    if [ -f "$run_dir/api.log" ]; then cat "$run_dir/api.log"; fi
  fi
  if [ -x "$run_dir/testdb" ] && ! "$run_dir/testdb" drop; then
    result=1
  fi
  rm -r "$run_dir"
  exit "$result"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

(cd frontend && npm run build)
(cd backend &&
  CGO_ENABLED=0 go build -o "$run_dir/api" ./cmd/api &&
  CGO_ENABLED=0 go build -o "$run_dir/testdb" ./cmd/testdb &&
  CGO_ENABLED=0 go build -o "$run_dir/testcontroller" ./cmd/testcontroller &&
  CGO_ENABLED=0 go build -o "$run_dir/testassistant" ./cmd/testassistant)
"$run_dir/testdb" seed
case "$TEST_POSTGRES_URI" in
  *\?*) browser_database_url="$TEST_POSTGRES_URI&search_path=$TEST_POSTGRES_SCHEMA" ;;
  *) browser_database_url="$TEST_POSTGRES_URI?search_path=$TEST_POSTGRES_SCHEMA" ;;
esac

wait_for() {
  process="$1"
  endpoint="$2"
  for attempt in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20; do
    kill -0 "$process" 2>/dev/null || return 1
    if curl --silent --fail --max-time 1 "$endpoint" >/dev/null; then return 0; fi
    sleep 0.25
  done
  echo "Timed out waiting for $endpoint" >&2
  return 1
}

"$run_dir/testcontroller" >"$run_dir/controller-url" 2>"$run_dir/controller.log" &
controller_pid=$!
"$run_dir/testassistant" >"$run_dir/assistant-url" 2>"$run_dir/assistant.log" &
assistant_pid=$!
for attempt in 1 2 3 4 5 6 7 8 9 10; do
  if [ -s "$run_dir/controller-url" ] && [ -s "$run_dir/assistant-url" ]; then break; fi
  sleep 0.1
done

CONTROLLER_URL="$(cat "$run_dir/controller-url")" CONTROLLER_TOKEN=fixture-controller-token-of-32-characters \
  ASSISTANT_TEST_URL="$(cat "$run_dir/assistant-url")" ASSISTANT_ENCRYPTION_KEY=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA= \
  APP_MODE=development LISTEN_ADDR="127.0.0.1:$browser_port" PUBLIC_ORIGIN="http://127.0.0.1:$browser_port" \
  DATABASE_URL="$browser_database_url" SPA_DIR="$PWD/frontend/dist" \
  SESSION_IDLE=2m SESSION_ABSOLUTE=30m "$run_dir/api" >"$run_dir/api.log" 2>&1 &
api_pid=$!
wait_for "$api_pid" "http://127.0.0.1:$browser_port/login"

(cd frontend && BROWSER_TEST_DB="$run_dir/testdb" npm run e2e)
