#!/bin/bash
# ---------------------------------------------------------------------------
# v0.3 CLI Test
# Verifies the stable CLI surface for automation:
#   - stable top-level command groups
#   - configure plan/apply command group
#   - backup/restore command group
#   - JSON and dry-run behavior for CI
#   - destructive uninstall confirmation guard
# ---------------------------------------------------------------------------
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(dirname "$SCRIPT_DIR")"

CONTAINER_ENGINE="${CONTAINER_ENGINE:-docker}"
IMAGE_NAME="${IMAGE_NAME:-ldappy:v0.3.0-rc}"
STATE_DIR="$(mktemp -d "${TMPDIR:-/tmp}/ldappy-v03-cli.XXXXXX")"

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

info() {
  echo -e "${YELLOW}[v0.3-cli-test]${NC} $*"
}

success() {
  echo -e "${GREEN}[v0.3-cli-test]${NC} $*"
}

fail() {
  echo -e "${RED}[v0.3-cli-test]${NC} $*" >&2
}

cleanup() {
  rm -rf "$STATE_DIR" 2>/dev/null || true
}

trap cleanup EXIT

ensure_image() {
  if ! "$CONTAINER_ENGINE" image inspect "$IMAGE_NAME" >/dev/null 2>&1; then
    info "Building image: $IMAGE_NAME"
    cd "$PROJECT_DIR"
    "$CONTAINER_ENGINE" build -t "$IMAGE_NAME" -f docker/Dockerfile .
  fi
}

ldappy() {
  "$CONTAINER_ENGINE" run --rm \
    --entrypoint /usr/local/bin/ldappy \
    -v "$STATE_DIR:/tmp/ldappy-cli:Z" \
    "$IMAGE_NAME" "$@"
}

assert_contains() {
  haystack="$1"
  needle="$2"
  if ! grep -F -- "$needle" <<<"$haystack" >/dev/null; then
    fail "expected output to contain: $needle"
    return 1
  fi
}

ensure_image

info "Checking stable top-level command groups"
help="$(ldappy --help)"
for command in install uninstall purge init configure verify status backup restore replication doctor; do
  assert_contains "$help" "$command"
done

success "Stable command groups are advertised"

info "Checking configure, backup, and restore subcommands"
configure_help="$(ldappy configure --help)"
assert_contains "$configure_help" "plan"
assert_contains "$configure_help" "apply"

backup_help="$(ldappy backup --help)"
assert_contains "$backup_help" "config"
assert_contains "$backup_help" "data"
assert_contains "$backup_help" "full"

restore_help="$(ldappy restore --help)"
assert_contains "$restore_help" "--file"
success "CLI groups expose expected subcommands"

info "Checking machine-readable and dry-run behavior"
ldappy status --json | grep '"service"' >/dev/null
ldappy --dry-run --json backup config | grep '"dry_run":true' >/dev/null
printf 'dn: dc=example,dc=com\n' > "$STATE_DIR/backup.ldif"
ldappy --dry-run --json restore --file /tmp/ldappy-cli/backup.ldif | grep '"dry_run":true' >/dev/null
success "JSON and dry-run commands are automation-friendly"

info "Checking destructive uninstall guard"
if ldappy --json --no-interactive uninstall >/tmp/ldappy-v03-uninstall.out 2>&1; then
  fail "uninstall should require --yes or --force in non-interactive mode"
  exit 1
fi
grep 'uninstall removes software' /tmp/ldappy-v03-uninstall.out >/dev/null
success "Destructive uninstall requires explicit confirmation"

info "Checking destructive purge guard"
if ldappy --json --no-interactive purge >/tmp/ldappy-v03-purge.out 2>&1; then
  fail "purge should require --yes or --force in non-interactive mode"
  exit 1
fi
grep 'purge is destructive' /tmp/ldappy-v03-purge.out >/dev/null
success "Destructive purge requires explicit confirmation"

success "v0.3 CLI test PASSED"
