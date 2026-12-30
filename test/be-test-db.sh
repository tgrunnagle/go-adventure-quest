#!/bin/bash
# Runs the backend tests that need a database, for `task be:test:db`, from backend/. Starts the Postgres of
# docker-compose.yaml, without its volume, in a container of its own on a free port, and removes it.
# Usage: be-test-db.sh <start of the container's name>. RACE=true turns the race detector on.
# Runs on the bash 3.2 macOS ships.
set -eu

image=$(awk '$1 == "image:" && $2 ~ /^postgres:/ { print $2 }' ../docker-compose.yaml | tr -d '\r')
[ -n "$image" ] || { echo "docker-compose.yaml has no Postgres image" >&2; exit 1; }
name="$1-$$-$(date +%s)"
trap 'docker rm -f -v "$name" > /dev/null 2>&1 || true' EXIT
trap 'exit 1' INT TERM
docker run -d --name "$name" -e POSTGRES_HOST_AUTH_METHOD=trust -p 127.0.0.1::5432 "$image" > /dev/null

# Over TCP, not the socket, which the server of the image's setup listens on before the real one
tries=0
until docker exec "$name" pg_isready -q -h 127.0.0.1 -U postgres; do
  tries=$((tries + 1))
  [ "$tries" -lt 60 ] || { echo "the database did not start" >&2; docker logs "$name" >&2; exit 1; }
  sleep 1
done
port=$(docker port "$name" 5432/tcp | head -n 1 | tr -d '\r')
export TEST_DATABASE_URL="postgres://postgres@127.0.0.1:${port##*:}/postgres?sslmode=disable"

race=""
if [ "${RACE:-}" = true ]; then race=-race; fi
# The pattern is that of databaseTests in pkg/store/storetest, which fails a test that it leaves out
go test $race -count=1 -v -run '^Test(World|Zones|Store|NewServer_Database|RoomCode_NotOfSleepingWorld)' ./...
