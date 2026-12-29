# Working on apps-factory

This repository builds the Apple development CLI and its static developer guide. Treat it as a Go project. To generate instructions for an app that consumes the CLI, run apps-factory agents inside that app's repository. The generator preserves an existing AGENTS.md.

## Product direction

Build a local software factory for independent developers managing multiple Apple apps. Keep discovery, verification, failure diagnosis and release planning usable from one manifest. Keep the core workflow independent of third-party distribution CLIs. Codex can consume reports and Fastlane supports optional workflows. Preserve direct Apple API access for existing commands.

## Start here

- Read README.md, PLAN.md and docs/release.md before changing a release command. Read docs/research.md before making comparisons or performance claims.
- Check git status first. Keep existing user changes. Work in the root checkout and avoid committing dist, local binaries, simulator artifacts, keys and provisioning material.
- The core CLI uses Go 1.22+ and its standard library. Use Xcode on macOS for real builds. Fastlane is an optional dependency for store listing sync and submission.
- Keep CLI flags, JSON, help, example manifests, site controls and regression fixtures aligned. Relative app paths resolve from the manifest. App resources resolve from the selected app.

## Checks

Run relevant commands from the repo root.

```sh
gofmt -l *.go
go vet ./...
go test -race -cover ./...
go build -o apps-factory .
node --test website/app.test.js
node website/build.js --check
```

For CLI changes, run an unsigned compile on each affected Apple platform. Report skipped tests explicitly.

```sh
./apps-factory verify --dir testdata/Orbit --platform ios --skip-tests --skip-sim --preflight --json
./apps-factory verify --dir testdata/Orbit --platform tvos --skip-tests --skip-sim --preflight --json
```

Use testdata/check-simulator.sh with ios or tvos on a Mac with an available runtime. The fixture exercises a real pass and intentional failure. Verify the PNG, test status, JSON success and CLI exit code together. Use mocked Apple API responses and temporary directories in automated tests.

## Website

Edit website/index.html, website/app.js and website/styles.css. Run node website/build.js --standalone after edits and include the regenerated root index.html. Never hand-edit the generated page. Check narrow mobile widths, keyboard navigation, clipboard fallback, shell escaping and preset switching. The builder must never generate --execute or request credentials.

## Release boundaries

- Treat project build phases, Fastfiles and logs as untrusted unless explicitly reviewed. Isolation uses committed HEAD and does not sandbox processes. Test current edits without --isolate.
- Use dedicated test devices. Avoid parallel work on the same simulator or simultaneous releases to the same app. Never clean archives, push, tag or publish without authorization.
- Never display, commit or paste private keys, bearer tokens, credentials or unsanitized logs. Do not load production credentials for routine tests.
- Keep every store write a dry run by default. Require explicit authorization for signing changes, uploads, distribution, listing changes, submission and release. Confirm the intended team, app, platform, version and build before acting.
- If an upload times out, query status before retrying. Distinguish uploaded, processed, distributed, submitted and released in user-facing summaries.
- Report simulated results separately from live evidence. Never claim reduced model costs based on line counts or byte sizes.
