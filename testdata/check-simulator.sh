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
./apps-factory screenshots --dir "$work/Orbit" --scheme Orbit --platform "$platform" --plan screens.json --delay 3s --json > simulator-results/screens.json
python3 - "$platform" <<'PYTHON'
import json, pathlib, shutil, sys
r = json.load(open("simulator-results/screens.json"))
assert r["success"] and len(r["screenshot_paths"]) == 2, r
home, stats = map(pathlib.Path, r["screenshot_paths"])
assert home.read_bytes() != stats.read_bytes(), "Both Orbit screens were identical"
for name, source in [("home", home), ("stats", stats)]:
    shutil.copyfile(source, f"simulator-results/{sys.argv[1]}-{name}.png")
PYTHON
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
