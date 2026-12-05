#!/usr/bin/env bash
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
DEPLOY_ENV_FILE="${DEPLOY_ENV_FILE:-.env.deploy}"
umask 077

usage() {
  echo "Usage: bash scripts/deploy.sh {init|up|update|stop|down|status|logs|credentials|backup|check}"
}

initialize() {
  if [[ -f "$DEPLOY_ENV_FILE" ]]; then
    echo "Keeping existing deployment settings: $DEPLOY_ENV_FILE"
    return
  fi
  local jwt_key imagor_key
  # Read keys from the OS random source; do not print or rotate existing keys.
  jwt_key="$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')"
  imagor_key="$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')"
  (set -o noclobber; sed -e 's/\r$//' -e "s/^JWT_SECRET=$/JWT_SECRET=$jwt_key/" \
    -e "s/^IMAGOR_SECRET=$/IMAGOR_SECRET=$imagor_key/" \
    .env.deploy.example > "$DEPLOY_ENV_FILE")
  echo "Created $DEPLOY_ENV_FILE with random secrets. Edit ports/domain here before deployment."
}

compose() {
  docker compose --env-file "$DEPLOY_ENV_FILE" -f docker-compose.deploy.yml "$@"
}

backup() {
  mkdir -p backups
  local stamp running archive
  stamp="$(date -u +%Y%m%dT%H%M%SZ)-$$"
  archive="catalog-$stamp.tar.gz"
  running="$(compose ps --status running -q app)"
  # Pull the backup tool before stopping the writer.
  compose pull backup
  if [[ -n "$running" ]]; then compose stop app; fi
  # Always bring an originally running app back, including on backup failure.
  local result=0
  compose run --rm --no-deps -e "BACKUP_FILE=$archive" -e "BACKUP_UID=$(id -u)" -e "BACKUP_GID=$(id -g)" backup || result=$?
  if [[ -n "$running" ]]; then compose start --wait --wait-timeout 90 app; fi
  if [[ $result -ne 0 ]]; then return "$result"; fi
  cp -- "$DEPLOY_ENV_FILE" "backups/settings-$stamp.env"
  echo "Backup saved: backups/$archive and backups/settings-$stamp.env"
}

command="${1:-up}"
case "$command" in
  help|-h|--help) usage; exit 0 ;;
  init) initialize; exit 0 ;;
  up) initialize ;;
  update|stop|down|status|logs|credentials|backup|check) ;;
  *) usage >&2; exit 2 ;;
esac
if ! command -v docker >/dev/null 2>&1 || ! docker compose version >/dev/null 2>&1; then
  echo "Docker with Compose v2 is required. Install/start Docker, then retry." >&2
  exit 1
fi
if [[ ! -f "$DEPLOY_ENV_FILE" ]]; then
  echo "Deployment settings missing. Run: bash scripts/deploy.sh init" >&2
  exit 1
fi
compose config --quiet
case "$command" in
  up)
    compose up --build --detach --remove-orphans --wait --wait-timeout 180
    echo "Ready. Default console: http://localhost:8080/console/; images: http://localhost:8080/"
    echo "Use your configured ports/server address. View the initial login with: bash scripts/deploy.sh credentials"
    ;;
  update)
    backup
    compose pull imagor
    compose up --build --detach --remove-orphans --wait --wait-timeout 180
    ;;
  stop) compose stop ;;
  down) compose down ;;
  status) compose ps ;;
  logs) compose logs --follow --tail 100 ;;
  credentials)
    compose logs --no-color app | sed -n '/初始管理员账号:/p; /初始管理员密码:/p'
    echo "Credentials appear only on first initialization; existing accounts are preserved."
    ;;
  backup) backup ;;
  check) echo "Deployment Compose configuration is valid." ;;
esac
