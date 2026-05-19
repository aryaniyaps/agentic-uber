#!/usr/bin/env bash

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PELIAS_DIR="${PELIAS_DIR:-$ROOT_DIR/.local/pelias/docker}"
PELIAS_DATA_DIR="${PELIAS_DATA_DIR:-$ROOT_DIR/.local/pelias/data}"
PELIAS_DOCKER_CONFIG="${PELIAS_DOCKER_CONFIG:-$ROOT_DIR/.local/docker-config}"
PROJECT_NAME="${PELIAS_PROJECT_NAME:-portland-metro}"
PROJECT_DIR="$PELIAS_DIR/projects/$PROJECT_NAME"
PROJECT_TEMPLATE="${PELIAS_PROJECT_TEMPLATE:-portland-metro}"

require_cmd() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "error: missing required command: $1" >&2
    exit 1
  fi
}

ensure_clone() {
  if [[ -x "$PELIAS_DIR/pelias" ]]; then
    return
  fi

  require_cmd git
  mkdir -p "$(dirname "$PELIAS_DIR")"
  git clone "https://github.com/pelias/docker.git" "$PELIAS_DIR"
}

ensure_prereqs() {
  require_cmd docker
  if docker compose version >/dev/null 2>&1; then
    return
  fi

  echo "error: docker compose plugin is required" >&2
  exit 1
}

ensure_docker_config() {
  mkdir -p "$PELIAS_DOCKER_CONFIG"
  local cfg="$PELIAS_DOCKER_CONFIG/config.json"
  if [[ ! -f "$cfg" ]]; then
    cat >"$cfg" <<'EOF'
{}
EOF
  fi
}

ensure_config() {
  ensure_data_dir

  if [[ ! -d "$PROJECT_DIR" ]]; then
    local template_dir="$PELIAS_DIR/projects/$PROJECT_TEMPLATE"
    if [[ ! -d "$template_dir" ]]; then
      echo "error: template project '$PROJECT_TEMPLATE' not found in $PELIAS_DIR/projects" >&2
      exit 1
    fi
    cp -R "$template_dir" "$PROJECT_DIR"
  fi

  local env_file="$PROJECT_DIR/.env"
  if [[ ! -f "$env_file" ]]; then
    cat >"$env_file" <<EOF
COMPOSE_PROJECT_NAME=pelias
DATA_DIR=$PELIAS_DATA_DIR/$PROJECT_NAME
EOF
  fi
  mkdir -p "$PELIAS_DATA_DIR/$PROJECT_NAME"
  if grep -q "^DATA_DIR=" "$env_file"; then
    sed -i "s|^DATA_DIR=.*$|DATA_DIR=$PELIAS_DATA_DIR/$PROJECT_NAME|g" "$env_file"
  else
    printf '\nDATA_DIR=%s/%s\n' "$PELIAS_DATA_DIR" "$PROJECT_NAME" >>"$env_file"
  fi

  for required in docker-compose.yml pelias.json .env; do
    if [[ ! -f "$PROJECT_DIR/$required" ]]; then
      echo "error: project '$PROJECT_NAME' is missing required file: $required" >&2
      exit 1
    fi
  done
}

run_pelias() {
  ensure_data_dir
  ensure_docker_config
  (
    cd "$PROJECT_DIR"
    DATA_DIR="$PELIAS_DATA_DIR/$PROJECT_NAME" DOCKER_CONFIG="$PELIAS_DOCKER_CONFIG" "$PELIAS_DIR/pelias" "$@"
  )
}

ensure_data_dir() {
  mkdir -p "$PELIAS_DATA_DIR"
}

usage() {
  cat <<'EOF'
Usage: scripts/pelias.sh <command>

Commands:
  clone       Clone pelias/docker locally
  create      Ensure project config exists under pelias/projects
  bootstrap   Pull containers and start Elasticsearch
  import      Run full Pelias data import (can take a long time)
  up          Start Pelias API/services
  down        Stop Pelias API/services
  status      Print docker compose status
  test        Query Pelias /v1/search endpoint

Environment:
  PELIAS_DIR           Override clone location (default: .local/pelias/docker)
  PELIAS_DATA_DIR      Override Pelias data dir (default: .local/pelias/data)
  PELIAS_PROJECT_NAME  Override project name (default: portland-metro)
  PELIAS_PROJECT_TEMPLATE  Template project for new project creation (default: portland-metro)
  PELIAS_DOCKER_CONFIG  Docker config dir used for pulls (default: .local/docker-config)
EOF
}

main() {
  local cmd="${1:-}"
  if [[ -z "$cmd" ]]; then
    usage
    exit 1
  fi

  case "$cmd" in
    clone)
      ensure_clone
      ;;
    create)
      ensure_prereqs
      ensure_clone
      ensure_config
      ;;
    bootstrap)
      ensure_prereqs
      ensure_clone
      ensure_config
      run_pelias compose pull
      run_pelias elastic start
      run_pelias elastic wait
      ;;
    import)
      ensure_prereqs
      ensure_clone
      ensure_config
      run_pelias download all
      run_pelias prepare all
      run_pelias import all
      ;;
    up)
      ensure_prereqs
      ensure_clone
      ensure_config
      run_pelias compose up
      ;;
    down)
      ensure_prereqs
      ensure_clone
      ensure_config
      run_pelias compose down
      ;;
    status)
      ensure_prereqs
      ensure_clone
      ensure_config
      run_pelias compose ps
      ;;
    test)
      require_cmd curl
      local base="${PELIAS_BASE_URL:-http://localhost:4000}"
      curl -fsS "${base%/}/v1/search?text=Times%20Square&size=1" | head -c 500
      printf '\n'
      ;;
    *)
      usage
      exit 1
      ;;
  esac
}

main "$@"
