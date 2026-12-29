#!/bin/bash
# Opt-in smoke test for a signed app in a trusted checkout.
set -euo pipefail
if [ "$#" -lt 2 ] || [ "$#" -gt 3 ]; then
  echo "Usage: bash scripts/validate-release.sh MANIFEST_DIR APP [--upload]" >&2
  exit 2
fi
target=(--dir "$1" --app "$2")
apps-factory doctor "${target[@]}" --release
apps-factory auth "${target[@]}"
apps-factory ship "${target[@]}" --testflight --bump --wait
case "${3:-}" in
  '') apps-factory ship "${target[@]}" --execute --bump --json ;;
  --upload) apps-factory ship "${target[@]}" --execute --testflight --bump --wait --timeout 60m --json ;;
  *) exit 2 ;;
esac
