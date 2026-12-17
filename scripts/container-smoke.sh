#!/bin/sh
set -eu
umask 077

image="${1:?Pass the LabController image tag}"
mongo_image='mongo:8.0.40@sha256:409c6c0c62512e19f2b24460e17d5114ed147d555ef4b782d72c902cb816c81c'
work_dir="$(mktemp -d "${TMPDIR:-/tmp}/labcontroller-smoke.XXXXXX")"
work_dir="$(cd "$work_dir" && pwd -P)"
name="$(basename "$work_dir")"
mongo_container="$name-mongo"
api_container="$name-api"

cleanup() {
  result=$?
  trap - EXIT INT TERM
  if [ "$result" -ne 0 ]; then
    docker logs --tail 20 "$api_container" >&2 2>/dev/null || true
    docker inspect --format 'MongoDB fixture state: {{.State.Status}} ({{.State.ExitCode}})' \
      "$mongo_container" >&2 2>/dev/null || true
    docker logs --tail 20 "$mongo_container" 2>&1 |
      sed "s/${MONGO_INITDB_ROOT_PASSWORD:-dummy-password}/[redacted]/g" >&2
  fi
  docker rm -fv "$api_container" "$mongo_container" >/dev/null 2>&1 || true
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
openssl req -new -newkey rsa:2048 -nodes -subj '/CN=mongodb' \
  -keyout "$work_dir/mongodb.key" -out "$work_dir/mongodb.csr" >/dev/null 2>&1
printf '%s\n' 'subjectAltName=DNS:mongodb' 'extendedKeyUsage=serverAuth' > "$work_dir/mongodb.ext"
openssl x509 -req -days 1 -in "$work_dir/mongodb.csr" -extfile "$work_dir/mongodb.ext" \
  -CA "$work_dir/tls/ca.crt" -CAkey "$work_dir/ca.key" -CAcreateserial \
  -CAserial "$work_dir/ca.srl" -out "$work_dir/mongodb.crt" >/dev/null 2>&1
cat "$work_dir/mongodb.key" "$work_dir/mongodb.crt" > "$work_dir/tls/mongodb.pem"
chmod 755 "$work_dir/tls"
chmod 644 "$work_dir/tls/ca.crt" "$work_dir/tls/mongodb.pem"

MONGO_INITDB_ROOT_PASSWORD="$(openssl rand -hex 24)"
export MONGO_INITDB_ROOT_PASSWORD
export MONGODB_URI="mongodb://smoke:$MONGO_INITDB_ROOT_PASSWORD@mongodb:27017/?authSource=admin&tls=true&tlsCAFile=/tls/ca.crt"
export MONGODB_MIGRATION_URI="$MONGODB_URI"
export MONGODB_ACCOUNT_URI="$MONGODB_URI"
password="$(openssl rand -hex 24)"

docker network create "$name" >/dev/null
docker run --detach --name "$mongo_container" --network "$name" --network-alias mongodb \
  --mount "type=bind,src=$work_dir/tls,dst=/tls,readonly" \
  --env MONGO_INITDB_ROOT_USERNAME=smoke --env MONGO_INITDB_ROOT_PASSWORD \
  "$mongo_image" --tlsMode requireTLS --tlsCertificateKeyFile /tls/mongodb.pem \
  --tlsCAFile /tls/ca.crt --tlsAllowConnectionsWithoutCertificates >/dev/null

ready=false
for attempt in $(seq 1 20); do
  if [ "$(docker inspect --format '{{.State.Running}}' "$mongo_container")" != true ]; then
    break
  fi
  if docker exec "$mongo_container" mongosh 'mongodb://mongodb:27017/admin?serverSelectionTimeoutMS=1000' \
    --tls --tlsCAFile /tls/ca.crt --quiet --eval 'quit(db.adminCommand({ping: 1}).ok ? 0 : 1)' >/dev/null 2>&1; then
    ready=true
    break
  fi
  sleep 1
done
if [ "$ready" != true ]; then
  printf '%s\n' 'MongoDB did not become ready over TLS.' >&2
  exit 1
fi

run_with_database() {
  docker run --read-only --network "$name" \
    --mount "type=bind,src=$work_dir/tls/ca.crt,dst=/tls/ca.crt,readonly" \
    --env MONGODB_DATABASE=labcontroller_smoke "$@"
}
run_with_database --rm --env MONGODB_MIGRATION_URI --entrypoint /app/migrate "$image"
printf '%s\n' "$password" |
  run_with_database --rm --interactive --env MONGODB_ACCOUNT_URI --entrypoint /app/account "$image" create operator

public_origin='https://panel.labcontroller.test'
run_with_database --detach --name "$api_container" --publish 127.0.0.1::8080 \
  --env MONGODB_URI --env "PUBLIC_ORIGIN=$public_origin" "$image" >/dev/null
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
