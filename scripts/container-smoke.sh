#!/bin/sh
set -eu
umask 077

image="${1:?Pass the LabController image tag}"
postgres_image='timescale/timescaledb-ha:pg17@sha256:0f5a2d0c410414491308858bf32eac11eb5d19a0aa2ef55d6cd6f0d486648b4f'
work_dir="$(mktemp -d "${TMPDIR:-/tmp}/labcontroller-smoke.XXXXXX")"
work_dir="$(cd "$work_dir" && pwd -P)"
name="$(basename "$work_dir")"
postgres_container="$name-postgres"
cert_volume="$name-certs"
api_container="$name-api"

cleanup() {
  result=$?
  trap - EXIT INT TERM
  if [ "$result" -ne 0 ]; then
    docker logs --tail 20 "$api_container" >&2 2>/dev/null || true
    docker inspect --format 'PostgreSQL fixture state: {{.State.Status}} ({{.State.ExitCode}})' \
      "$postgres_container" >&2 2>/dev/null || true
    docker logs --tail 20 "$postgres_container" 2>&1 |
      sed "s/${POSTGRES_PASSWORD:-dummy-password}/[redacted]/g" >&2
  fi
  docker rm -fv "$api_container" "$postgres_container" >/dev/null 2>&1 || true
  docker volume rm "$cert_volume" >/dev/null 2>&1 || true
  docker network rm "$name" >/dev/null 2>&1 || true
  rm -r "$work_dir"
  exit "$result"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# Only disposable TLS fixtures and credentials are mounted or passed at runtime.
mkdir "$work_dir/tls"
openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj '/CN=LabController smoke test CA' \
  -keyout "$work_dir/ca.key" -out "$work_dir/tls/ca.crt" >/dev/null 2>&1
openssl req -new -newkey rsa:2048 -nodes -subj '/CN=postgres' \
  -keyout "$work_dir/postgres.key" -out "$work_dir/postgres.csr" >/dev/null 2>&1
printf '%s\n' 'subjectAltName=DNS:postgres' 'extendedKeyUsage=serverAuth' > "$work_dir/postgres.ext"
openssl x509 -req -days 1 -in "$work_dir/postgres.csr" -extfile "$work_dir/postgres.ext" \
  -CA "$work_dir/tls/ca.crt" -CAkey "$work_dir/ca.key" -CAcreateserial \
  -CAserial "$work_dir/ca.srl" -out "$work_dir/postgres.crt" >/dev/null 2>&1
chmod 755 "$work_dir/tls"
chmod 644 "$work_dir/tls/ca.crt" "$work_dir/postgres.crt" "$work_dir/postgres.key"
POSTGRES_PASSWORD="$(openssl rand -hex 24)"
export POSTGRES_PASSWORD
export DATABASE_URL="postgres://smoke:$POSTGRES_PASSWORD@postgres:5432/labcontroller_smoke?sslmode=verify-full&sslrootcert=/tls/ca.crt"
export DATABASE_MIGRATION_URL="$DATABASE_URL"
export DATABASE_ACCOUNT_URL="$DATABASE_URL"
password="$(openssl rand -hex 24)"

docker network create "$name" >/dev/null
docker volume create "$cert_volume" >/dev/null
docker run --rm --user 0:0 --entrypoint /bin/bash \
  --mount "type=volume,src=$cert_volume,dst=/pgcert" \
  --mount "type=bind,src=$work_dir,dst=/fixture,readonly" "$postgres_image" -c \
  'cp /fixture/postgres.key /pgcert/server.key && cp /fixture/postgres.crt /pgcert/server.crt && chown 1000:1000 /pgcert/server.key /pgcert/server.crt && chmod 600 /pgcert/server.key'
docker run --detach --name "$postgres_container" --network "$name" --network-alias postgres \
  --mount "type=volume,src=$cert_volume,dst=/pgcert,readonly" \
  --env POSTGRES_USER=smoke --env POSTGRES_PASSWORD --env POSTGRES_DB=labcontroller_smoke \
  "$postgres_image" -c ssl=on -c ssl_cert_file=/pgcert/server.crt -c ssl_key_file=/pgcert/server.key >/dev/null

ready=false
for attempt in $(seq 1 30); do
  if [ "$(docker inspect --format '{{.State.Running}}' "$postgres_container")" != true ]; then break; fi
  if docker exec --env "PGPASSWORD=$POSTGRES_PASSWORD" --env PGSSLMODE=require "$postgres_container" \
    psql -h postgres -U smoke -d labcontroller_smoke -c 'SELECT 1' >/dev/null 2>&1; then ready=true; break; fi
  sleep 1
done
if [ "$ready" != true ]; then
  printf '%s\n' 'PostgreSQL did not become ready.' >&2
  exit 1
fi

run_with_database() {
  docker run --read-only --network "$name" \
    --mount "type=bind,src=$work_dir/tls/ca.crt,dst=/tls/ca.crt,readonly" \
    "$@"
}
run_with_database --rm --env DATABASE_MIGRATION_URL --entrypoint /app/migrate "$image"
printf '%s\n' "$password" |
  run_with_database --rm --interactive --env DATABASE_ACCOUNT_URL --entrypoint /app/account "$image" create operator

public_origin='https://panel.labcontroller.test'
run_with_database --detach --name "$api_container" --publish 127.0.0.1::8080 \
  --env DATABASE_URL --env "PUBLIC_ORIGIN=$public_origin" "$image" >/dev/null
base_url="http://$(docker port "$api_container" 8080/tcp)"
# Docker can publish the port before the API starts listening.
curl --silent --show-error --fail --max-time 3 --retry 8 --retry-all-errors \
  --retry-max-time 15 --output "$work_dir/login.html" "$base_url/login"
asset="$(sed -n 's/.*src="\(\/assets\/[^"]*\.js\)".*/\1/p' "$work_dir/login.html")"
test -n "$asset"
curl --silent --show-error --fail --max-time 5 "$base_url$asset" >/dev/null

expect_status() {
  expected="$1"
  shift
  status="$(curl --silent --show-error --max-time 10 --output /dev/null --write-out '%{http_code}' "$@")"
  if [ "$status" != "$expected" ]; then
    printf 'Expected HTTP %s, received %s.\n' "$expected" "$status" >&2
    return 1
  fi
}
expect_status 401 "$base_url/api/auth/session"
printf '{"username":"operator","password":"%s"}' "$password" |
  expect_status 204 --dump-header "$work_dir/login.headers" \
    --header "Origin: $public_origin" --header 'Content-Type: application/json' --data-binary @- "$base_url/api/auth/login"
grep -qi '^Set-Cookie: __Host-lc_session=.*; Secure;' "$work_dir/login.headers"
cookie="$(awk -F '[; ]' 'tolower($1) == "set-cookie:" {print $2}' "$work_dir/login.headers")"
printf 'Cookie: %s\n' "$cookie" > "$work_dir/session.header"
expect_status 200 --header "@$work_dir/session.header" "$base_url/api/auth/session"
expect_status 204 --request POST --header "Origin: $public_origin" --header "@$work_dir/session.header" "$base_url/api/auth/logout"
expect_status 401 --header "@$work_dir/session.header" "$base_url/api/auth/session"
printf '%s\n' 'Container smoke test passed.'
