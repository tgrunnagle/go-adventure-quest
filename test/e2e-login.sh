#!/bin/bash
# Runs the browser tests of the login, for `task fe:test:e2e:login`, from the repository root: makes a deployment with
# a Keycloak of its own, runs test/e2e/login/ against it, and removes it with its volumes, also when a test fails.
# After a pass it also checks that compose:down keeps the volumes of the fixed deployment (which this one stands in for,
# as the real one is shared) and with KEEP_VOLUMES=true, and deletes them else.
# Usage: e2e-login.sh <DEPLOY_NAME of the deployment>
# Runs on the bash 3.2 macOS ships.
set -eu
name=$1
project="adventure-quest-$name"

# Fails unless the deployment has $1 volumes
has_volumes() {
  local found
  found=$(docker volume ls -q --filter "label=com.docker.compose.project=$project" | wc -l | tr -d ' \r')
  [ "$found" = "$1" ] || { echo "$project has $found volumes, want $1" >&2; return 1; }
}

clean_up() {
  local code=$?
  trap - EXIT
  if [ "$code" != 0 ]; then
    docker compose -p "$project" logs --no-color game-server bot-service database keycloak > .compose-e2e-login.log 2>&1 || true
    echo "The logs of the deployment are in .compose-e2e-login.log" >&2
  fi
  if [ "$code" = 0 ]; then
    task compose:down DEPLOY_NAME="$name" COMPOSE_FIXED_PROJECT="$project" > /dev/null || code=1
    has_volumes 2 || code=1
    task compose:down DEPLOY_NAME="$name" KEEP_VOLUMES=true > /dev/null || code=1
    has_volumes 2 || code=1
  fi
  task compose:down DEPLOY_NAME="$name" KEEP_VOLUMES=false > /dev/null || code=1
  has_volumes 0 || code=1
  # They are only for these tests. A failed build leaves some out
  for image in "go-adventure-quest/game-server:$project" "$project-bot-service" "$project-frontend"; do
    docker image rm "$image" > /dev/null 2>&1 || true
  done
  exit "$code"
}
trap clean_up EXIT
trap 'exit 1' INT TERM

task compose LOGIN=true DEPLOY_NAME="$name"
"$BASH" test/e2e.sh login
