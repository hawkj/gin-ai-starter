#!/bin/sh
# Run the API locally (foreground). Expects Postgres/Redis/Kafka already up (e.g. docker compose).
# Run from repository root: ./infra/deploy/rundev.sh

set -eu

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT/framework"

exec go run ./cmd/server
