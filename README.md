# apps-factory

A local Go CLI for Xcode projects, workspaces and Swift packages. Verify Apple apps, inspect compact diagnostics, check submission metadata and prepare signed releases. [Release checklist](PLAN.md) · [MIT license](LICENSE) · [Changes](CHANGELOG.md)

## Install from this checkout

Use macOS, Go 1.22+ and full Xcode selected with its command line tools. Install the simulator runtime for your target in Xcode. Git is needed for isolation. Start in the apps-factory source directory.

```sh
mkdir -p "$HOME/.local/bin"
go build -o "$HOME/.local/bin/apps-factory" .
export PATH="$HOME/.local/bin:$PATH"
apps-factory version
```

Add the PATH line to your shell profile for future sessions. Open website/index.html for the offline guide and command builder.

## First verification

For a new app, create an iOS, tvOS or macOS App target in Xcode and include tests. For an existing app, keep your current project layout. Share the scheme and make sure the selected project builds in Xcode. Replace the example path and scheme below.

```sh
cd ~/Developer/Orbit
apps-factory doctor
apps-factory detect --json
apps-factory verify --scheme Orbit
```

Point --dir at a directory with one workspace, project or Package.swift. Workspaces take precedence. Pass --scheme if multiple schemes exist. Use --platform tvos or --platform macos for those platforms. Swift packages use swift test on the Mac host. A first app without a test action can use --skip-tests.

```sh
apps-factory verify --scheme Orbit --device 'iPhone 16' --os latest
apps-factory verify --platform tvos --scheme OrbitTV --skip-sim
apps-factory verify --platform macos --json --timeout 15m
```

Use --udid for an exact device. --all-devices captures screenshots on matching simulators after one build and test run. Select a dedicated simulator. The CLI installs and launches the built app and waits two seconds before checking the PNG. Simulator UI readiness is app-specific. Use --skip-sim to skip screenshots. Simulator tests still need a runtime.

## Existing monorepos

```sh
apps-factory init
# Edit apps-factory.json with real app directories and shared schemes.
apps-factory apps
apps-factory verify --app ios-app --isolate
apps-factory verify --all --preflight --ci --json
```

Init creates a starter manifest and metadata.example.json. It does not generate an Xcode project. Start with [the example](apps-factory.example.json), removing optional fields until needed. Directories resolve relative to the manifest. Metadata and export settings resolve relative to the app. Set bundle_id for schemes producing multiple apps.

Isolation creates a detached worktree of committed HEAD. Commit the configuration, metadata and any required dependencies first. Ignored files and uncommitted edits are absent. Worktrees do not isolate simulator state. Use different simulator UDIDs for parallel UI runs.

## Reports and CI

Each verification writes raw.log, report.json, factory-report.md and available PNGs to a unique .apps-factory/run-* directory inside the app. Check the exit code and each result's success, tests and optional preflight fields. The JSON schema version for verification is 1.0. With --all the result is a sorted array. Command errors can return an error object. The default deadline is 30 minutes per invocation.

Use [the macOS workflow](templates/github-actions-verify.yml) after the pinned version is published. --ci appends the Markdown summary to GITHUB_STEP_SUMMARY when set. Review output before sharing. Copy archives and reports you need before running apps-factory clean or clean --all. Cleanup removes completed owned runs, including signed archives.

## Offline checks

```sh
apps-factory preflight --app ios-app --metadata metadata.json
apps-factory verify --app ios-app --strict --metadata metadata.json --json
```

Copy metadata.example.json and replace the sample fields. Strict checks require title, description, keywords and a valid HTTPS privacy URL and turn all warnings into errors. The offline scanner reads plist dictionaries and scans Swift text. Multiple targets, generated plist keys and code in dependencies require manual review. The scanner cannot guarantee App Review acceptance.

## Release from a trusted checkout

Choose a single shared application scheme with Release signing configured. Commit changes. The dry run describes the intended operations. Actual verification and signing checks happen with --execute.

```sh
apps-factory ship --app ios-app
apps-factory ship --app ios-app --execute
```

Without an export plist the second command creates a signed archive only. Supply --export-options ExportOptions.plist for a local export, or put ExportOptions.plist in the app directory. Xcode's export method must match your distribution choice. A plist requesting upload is rejected unless --upload is present. Build numbers are preserved by default. --bump overrides an integer CURRENT_PROJECT_VERSION for that archive only. Persist the next version yourself before another release.

For TestFlight set the app's bundle_id and team_id in the manifest, configure an App Store Connect export plist and provide ASC_API_KEY_ID, ASC_API_ISSUER_ID and an absolute ASC_API_KEY_PATH to a private .p8 outside the checkout. Run doctor --release in the app directory to check common prerequisites. Only when ready to transmit the build, run the following.

```sh
apps-factory ship --app ios-app --execute --export-options ExportOptions.plist --upload
```

Confirm processing and build identity in App Store Connect. This does not submit an app for review. See [security notes](SECURITY.md) and [contributor checks](CONTRIBUTING.md).
