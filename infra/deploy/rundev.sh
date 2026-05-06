#!/usr/bin/env bash
# Local dev: Docker stack + DB migrations + optional framework/.env bootstrap.
#
# Usage (from repository root):
#   ./infra/deploy/rundev.sh           # up stack, wait for Postgres, run migrations, ensure framework/.env
#   ./infra/deploy/rundev.sh up        # same as default
#   ./infra/deploy/rundev.sh migrate   # only apply SQL migrations (Postgres must be up)
#   ./infra/deploy/rundev.sh server    # run API (foreground); expects stack + .env already
#   ./infra/deploy/rundev.sh down      # docker compose down
#
# Requires: Docker Desktop / docker compose, Go toolchain for `server`.

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"

COMPOSE=(docker compose -f infra/docker-compose.yml)
MIGRATIONS=(
  framework/migrations/0001_create_users.up.sql
  framework/migrations/0002_users_token_version.up.sql
)

ensure_env() {
  if [[ ! -f framework/.env ]]; then
    echo "[rundev] No framework/.env — copying framework/.env.example → framework/.env"
    cp framework/.env.example framework/.env
    echo "[rundev] Edit framework/.env (and optionally framework/.dev.env) before production use."
  else
    echo "[rundev] framework/.env already exists (not overwriting)."
  fi
}

wait_postgres() {
  echo "[rundev] Waiting for Postgres (pg_isready)…"
  local i
  for i in $(seq 1 60); do
    if "${COMPOSE[@]}" exec -T postgres pg_isready -U gin -d gin_dev &>/dev/null; then
      echo "[rundev] Postgres is ready."
      return 0
    fi
    sleep 1
  done
  echo "[rundev] ERROR: Postgres did not become ready in time." >&2
  return 1
}

run_migrations() {
  echo "[rundev] Applying migrations…"
  local f
  for f in "${MIGRATIONS[@]}"; do
    if [[ ! -f "$f" ]]; then
      echo "[rundev] ERROR: missing migration file: $f" >&2
      return 1
    fi
    "${COMPOSE[@]}" exec -T postgres psql -U gin -d gin_dev -v ON_ERROR_STOP=1 <"$f"
    echo "[rundev] Applied $f"
  done
}

cmd="${1:-up}"

case "$cmd" in
  up)
    echo "[rundev] Starting stack: ${COMPOSE[*]}"
    "${COMPOSE[@]}" up -d
    wait_postgres
    run_migrations
    ensure_env
    echo ""
    echo "[rundev] Stack is up. Start the API:"
    echo "    cd framework && go run ./cmd/server"
    echo "  Then: curl -s http://127.0.0.1:8080/health"
    echo "  (set APP_PORT in framework/.env if you use a port other than 8080)"
    ;;
  migrate)
    wait_postgres
    run_migrations
    ;;
  server)
    ensure_env
    echo "[rundev] Starting Go server (foreground)…"
    cd framework
    exec go run ./cmd/server
    ;;
  down)
    echo "[rundev] Stopping stack…"
    "${COMPOSE[@]}" down
    ;;
  -h|--help|help)
    sed -n '2,12p' "$0" | sed 's/^# \{0,1\}//'
    ;;
  *)
    echo "Unknown command: $cmd (try: up | migrate | server | down | --help)" >&2
    exit 1
    ;;
esac
