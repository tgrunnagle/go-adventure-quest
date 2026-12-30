#!/bin/bash
# Runs the browser tests against the deployment that `task compose` made last from this checkout, for
# `task fe:test:e2e`, from the repository root. With the argument "login" it runs those of test/e2e/login/, for
# test/e2e-login.sh: they need a deployment with login, and the others one without.
# Runs on the bash 3.2 macOS ships.
set -eu
suite=${1:-}

if [ -f .compose-deployment.env ]; then . ./.compose-deployment.env; fi
if [ -z "${DEPLOY_BACKEND_PORT:-}" ] || [ -z "${DEPLOY_FRONTEND_PORT:-}" ]; then
  echo "No compose deployment recorded for this checkout. Run 'task compose LOGIN=false' first." >&2
  exit 1
fi
if [ -z "$suite" ] && [ -n "${DEPLOY_KEYCLOAK_PORT:-}" ]; then
  echo "$DEPLOY_PROJECT requires login, and these tests do not sign in. Run 'task compose LOGIN=false' first," >&2
  echo "or 'task fe:test:e2e:login' for the tests of the login." >&2
  exit 1
fi
export ADVENTURE_QUEST_FRONTEND_URL="http://localhost:$DEPLOY_FRONTEND_PORT"

# wait_for <seconds> <url>: the containers may still be starting
wait_for() {
  curl -fs --max-time 5 --retry "$1" --retry-delay 1 --retry-max-time "$1" --retry-all-errors "$2" > /dev/null ||
    { echo "$2 did not respond within $1 seconds" >&2; exit 1; }
}
wait_for 30 "http://localhost:$DEPLOY_BACKEND_PORT/health"
wait_for 30 "$ADVENTURE_QUEST_FRONTEND_URL"
if [ -n "$suite" ]; then
  export ADVENTURE_QUEST_KEYCLOAK_URL="http://localhost:$DEPLOY_KEYCLOAK_PORT"
  export ADVENTURE_QUEST_KEYCLOAK_PASSWORD_FILE="$PWD/.compose-deployments/$DEPLOY_PROJECT.keycloak-admin-password"
  wait_for 120 "$ADVENTURE_QUEST_KEYCLOAK_URL/realms/quest/.well-known/openid-configuration"
fi
# It has no host port
deadline=$((SECONDS + 60))
until docker compose -p "$DEPLOY_PROJECT" ps bot-service --format '{{.Health}}' | tr -d '\r' | grep -qx healthy; do
  if [ "$SECONDS" -ge "$deadline" ]; then
    echo "bot-service was not healthy within 60 seconds" >&2
    exit 1
  fi
  sleep 1
done

cd test/e2e
npm ci
npx playwright install --only-shell chromium
npx playwright test --config "./${suite:+$suite/}playwright.config.js"
