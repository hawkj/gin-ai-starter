#!/usr/bin/env bash
# Start local dev dependencies (Postgres, Redis, Kafka) via Docker Compose.
# Run from repository root: ./infra/deploy/rundev.sh

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"

exec docker compose -f infra/docker-compose.yml up -d
