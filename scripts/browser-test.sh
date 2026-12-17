#!/bin/sh
set -eu

: "${TEST_MONGODB_URI:?Set TEST_MONGODB_URI to the MongoDB instance for browser tests}"

cd "$(dirname "$0")/.."
run_dir="$(mktemp -d)"
export TEST_MONGODB_DATABASE="labcontroller_browser_$$_$(date +%s)"
BROWSER_TEST_PASSWORD="$(openssl rand -hex 24)"
export BROWSER_TEST_PASSWORD
api_pid=

cleanup() {
  result=$?
  trap - EXIT INT TERM
  if [ -n "$api_pid" ]; then
    kill "$api_pid" 2>/dev/null || true
    wait "$api_pid" 2>/dev/null || true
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
  CGO_ENABLED=0 go build -o "$run_dir/testdb" ./cmd/testdb)
"$run_dir/testdb" seed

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

APP_MODE=development LISTEN_ADDR=127.0.0.1:8080 PUBLIC_ORIGIN=http://127.0.0.1:8080 \
  MONGODB_URI="$TEST_MONGODB_URI" MONGODB_DATABASE="$TEST_MONGODB_DATABASE" SPA_DIR="$PWD/frontend/dist" \
  SESSION_IDLE=2m SESSION_ABSOLUTE=30m "$run_dir/api" >"$run_dir/api.log" 2>&1 &
api_pid=$!
wait_for "$api_pid" http://127.0.0.1:8080/login

(cd frontend && BROWSER_TEST_DB="$run_dir/testdb" npm run e2e)
