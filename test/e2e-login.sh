#!/bin/bash
# Runs the browser tests of the login, for `task fe:test:e2e:login`, from the repository root: makes a deployment with
# a Keycloak of its own, runs test/e2e/login/ against it, and removes it with its volumes, also when a test fails.
# Usage: e2e-login.sh <DEPLOY_NAME of the deployment>
# Runs on the bash 3.2 macOS ships.
set -eu
name=$1
project="adventure-quest-$name"

clean_up() {
  local code=$?
  trap - EXIT
  if [ "$code" != 0 ]; then
    docker compose -p "$project" logs --no-color game-server bot-service keycloak > .compose-e2e-login.log 2>&1 || true
    echo "The logs of the deployment are in .compose-e2e-login.log" >&2
  fi
  task compose:down DEPLOY_NAME="$name" > /dev/null || code=1
  # The images too: they are only for these tests
  docker compose -p "$project" down -v --rmi local || code=1
  docker image rm "go-adventure-quest/game-server:$project" > /dev/null 2>&1 || true
  rm -f ".compose-deployments/$project.keycloak-admin-password"
  exit "$code"
}
trap clean_up EXIT
trap 'exit 1' INT TERM

task compose LOGIN=true DEPLOY_NAME="$name"
"$BASH" test/e2e.sh login
