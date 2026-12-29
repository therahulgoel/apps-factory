#!/bin/bash
set -eu
platform=${1:?choose ios or tvos}
case "$platform" in ios|tvos) ;; *) exit 2 ;; esac
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cp -R testdata/Orbit "$work/Orbit"
args=(verify --dir "$work/Orbit" --scheme Orbit --platform "$platform" --json)
./apps-factory "${args[@]}" --ci > "$work/pass.json"
python3 - "$work/pass.json" <<'PY'
import json, sys
r = json.load(open(sys.argv[1]))
assert r['success'] and r['tests'] == 'passed' and r['parsed']['passed_tests'] > 0, r
assert r.get('screenshot_path'), r
PY
shot=$(plutil -extract screenshot_path raw -o - "$work/pass.json")
mkdir -p simulator-results
cp "$shot" "simulator-results/$platform.png"
cp "$work/pass.json" simulator-results/
swift testdata/check-screenshot.swift "$shot"
# Exercise a real failure without changing the checkout or uploading a failed CI summary.
sed -i '' 's/dev.appsfactory.Orbit/dev.appsfactory.IntentionalMismatch/' "$work/Orbit/OrbitTests.swift"
if ./apps-factory "${args[@]}" --skip-sim > simulator-results/failure.json; then
  echo 'An intentionally failing assertion was reported as passing' >&2
  exit 1
fi
python3 - <<'PY'
import json
r = json.load(open('simulator-results/failure.json'))
assert not r['success'] and r['build_ok'] and r['tests'] == 'failed', r
assert any('testHost' in name for name in r['parsed']['failed_tests']), r
PY
