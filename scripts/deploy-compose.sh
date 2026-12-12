#!/bin/sh
set -eu

case "${1:-}" in
  dev|prod) environment=$1 ;;
  *) echo "Usage: sh scripts/deploy-compose.sh dev|prod" >&2; exit 2 ;;
esac

retry() {
  attempt=1
  while :; do
    if "$@"; then
      return 0
    else
      status=$?
    fi
    if [ "$attempt" -ge 3 ]; then
      echo "Command failed after $attempt attempts (exit $status): $*" >&2
      return "$status"
    fi
    delay=$((attempt * 10))
    echo "Command failed (exit $status); retrying in ${delay}s: $*" >&2
    sleep "$delay"
    attempt=$((attempt + 1))
  done
}

retry docker compose -f docker-compose.yml -f "docker-compose.$environment.yml" pull
retry docker compose -f docker-compose.yml -f "docker-compose.$environment.yml" build
docker compose -f docker-compose.yml -f "docker-compose.$environment.yml" up -d --no-build
