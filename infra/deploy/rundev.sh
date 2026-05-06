#!/usr/bin/env bash
# Run the API locally (foreground). Expects Postgres/Redis/Kafka already up (e.g. docker compose).
# Run from repository root: ./infra/deploy/rundev.sh

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT/framework"

exec go run ./cmd/server
