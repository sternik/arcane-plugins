#!/usr/bin/env bash
# Runs a command in every plugin, e.g. `scripts/each-plugin.sh go vet ./...`.
# Plugins without a go.mod get a temporary one, because arcane-cli only supplies the SDK at build time.
set -uo pipefail

status=0
for dir in "$(dirname "$0")"/../plugins/*/; do
  echo "== $(basename "$dir"): $*"
  (
    cd "$dir" || exit 1
    if [ ! -f go.mod ]; then
      trap 'rm -f go.mod go.sum' EXIT
      setup=$({ go mod init arcane.local/plugin && go get getarcane.dev/types/v3@main && go mod tidy; } 2>&1) || { echo "$setup"; exit 1; }
    fi
    "$@"
  ) || status=1
done
exit "$status"
