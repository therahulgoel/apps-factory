# apps-factory

**One command to check every app you maintain.**

Apps Factory is a local software factory for independent developers. Discover projects, run tests, capture screenshots, investigate failures and coordinate releases across your Apple apps.

After installation, run `apps-factory init --discover` once in a trusted folder containing your projects. Review the generated `apps-factory.json`, then run this from the same folder.

```sh
apps-factory verify --all
```

Xcode builds and tests your apps. Each app gets its own report. Codex can use the reports to investigate failures. Fastlane is optional for verification and required for listing sync and review submission.

[Release checklist](PLAN.md) · [MIT license](LICENSE) · [Changes](CHANGELOG.md)

[Developer guide](https://therahulgoel.github.io/apps-factory/) · [Apple release runbook](docs/release.md) · [Research and measurements](docs/research.md) · [Agent instructions](AGENTS.md)

## App showcase

To join the [Wall of Apps](https://therahulgoel.github.io/apps-factory/#showcase), replace APP_ID with your numeric App Store ID. Preview locally with the following command.

```sh
apps-factory apps wall submit --app "APP_ID"
```

Add `--confirm` to open a public review issue using your signed-in GitHub CLI account. This confirms you have permission to list the app. Only the public app link, ID and permission statement are sent. You can also use the [web form](https://github.com/therahulgoel/apps-factory/issues/new?template=showcase.yml). A maintainer reviews submissions before listing.

## Choose a starting point

| Goal | Command |
|---|---|
| Compile the included sample from this checkout | `apps-factory verify --dir testdata/Orbit --skip-tests --skip-sim --preflight` |
| Find existing Apple projects | `apps-factory init --discover` |
| Check development tools and runtimes | `apps-factory doctor --all` |
| Build and test all configured apps | `apps-factory verify --all` |
| Set up agent instructions | `apps-factory agents` |
| Capture sample screens | `apps-factory screenshots --dir testdata/Orbit --plan screens.json` |
| Check team key access | `apps-factory auth --app mobile` |
| Preview a TestFlight upload | `apps-factory ship --app mobile --testflight --bump --wait` |
| Look up the latest build | `apps-factory status --app mobile` |

Replace mobile with an app key from your manifest. Upload, distribution, listing sync, review submission and manual release are separate operations. All are previews unless you add --execute. Apple write paths have been exercised with test doubles. Validate on a test app before relying on production delivery.

## Install from this checkout

Use macOS, Go 1.22+ and full Xcode selected with its command line tools. Install the simulator runtime for your target in Xcode. Git is needed for isolation. Start in the apps-factory source directory.

```sh
mkdir -p "$HOME/.local/bin"
go build -o "$HOME/.local/bin/apps-factory" .
export PATH="$HOME/.local/bin:$PATH"
apps-factory version
```

Add the PATH line to your shell profile for future sessions. Open website/index.html for the offline guide and command builder.

The [Homebrew formula](Formula/apps-factory.rb) builds HEAD from the repository. After the formula lands on main, use `brew tap therahulgoel/apps-factory https://github.com/therahulgoel/apps-factory.git` followed by `brew install --HEAD therahulgoel/apps-factory/apps-factory`. This is a source build, not a published stable bottle. Optional Fastlane features include XCUITest screenshots, framing, listing sync and review submission.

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
apps-factory init --discover
# Review apps-factory.json and use a real app key from the next command.
apps-factory apps
apps-factory verify --app Orbit-ios --isolate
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

Read [the release runbook](docs/release.md) for credentials, signing, optional provisioning updates and exact commands. For a local archive with optional export, run `apps-factory ship --app mobile --execute`. Add --testflight only to transmit a build. With an upload, --bump checks Apple’s visible build history and overrides the version for this archive. Use --wait to follow processing. Check status before retrying an upload.

- distribute assigns an existing processed build to a named TestFlight group.
- sync stages localized metadata, release notes and reviewed screenshots via Fastlane.
- submit requests review for an exact build via Fastlane with automatic release disabled.
- release only requests publication for an approved version tied to that exact build.

See [security notes](SECURITY.md), [contributor checks](CONTRIBUTING.md) and [the open release checks](PLAN.md).
