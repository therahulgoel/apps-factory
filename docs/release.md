# Apple release runbook

Run these examples from a trusted checkout on macOS with Xcode selected. The example manifest key is mobile. Replace it with the name printed by apps-factory apps. Keep release credentials out of automated pull-request jobs. Nothing in this guide requires pasting a private key into a prompt.

## 1. Bring existing apps or create a new project

Create a new project in Xcode with a test target or use existing projects. Share the schemes. Select a parent directory containing only trusted projects, including sibling Git repositories if needed.

```sh
apps-factory init --discover
apps-factory apps
apps-factory doctor --all
apps-factory verify --all --preflight --skip-sim --json
```

Discovery reads project settings and writes a manifest. Existing manifests are preserved unless --force is explicit. Review every entry, especially when bundle identifiers differ per platform. Remove library-only entries before batch shipping. Swift packages use the macOS host. A directory containing multiple independent workspaces should be split into distinct app directories.

For one project, verify can run without a manifest. Store commands use a manifest. A minimal entry is shown below.

```json
{
  "apps": {
    "mobile": {
      "dir": "./Orbit",
      "platform": "ios",
      "scheme": "Orbit",
      "bundle_id": "com.example.orbit",
      "team_id": "YOURTEAMID",
      "export_options": "ExportOptions.plist",
      "metadata_file": "metadata.json"
    }
  }
}
```

Copy [ExportOptions.plist](../templates/ExportOptions.plist) into the app folder and adapt it to your distribution and signing setup. Copy the generated metadata.example.json to that folder as metadata.json. Replace all example text. Omit metadata_file until the file exists. Commit app changes before shipping.

## 2. Capture meaningful screens

Use a dedicated iOS or tvOS simulator. The sample includes [a screen plan](../testdata/Orbit/screens.json) and an app that recognizes the -ShowStats argument. From the apps-factory checkout run the following.

```sh
apps-factory screenshots --dir testdata/Orbit --platform ios --plan screens.json --locale en-US --appearance light,dark --delay 2s --store --json
```

For your own app, create a plan in the app directory. Arguments and routes must be implemented by your application.

```json
{
  "screens": [
    {"name": "home", "args": ["-DemoData"]},
    {"name": "history", "url": "myapp://history", "args": ["-DemoData"]}
  ]
}
```

```sh
apps-factory screenshots --app mobile --plan screens.json --locale en-US,de-DE --appearance light,dark --all-devices --store
```

Each shot relaunches the app. A custom URL goes through the simulator's URL handler. Use trusted registered links. The delay is a fixed wait. A screen plan does not bypass login or automatically translate the app. Screenshot runs skip tests. Check output in the run directory under screenshots/LOCALE. Review visibility, data, permissions, language, copy, sizes and Apple requirements. Copy selected PNGs into a separate listing folder with locale subfolders. Avoid uploading every raw simulator screenshot. For flows requiring taps and assertions, configure [XCUITest with Fastlane snapshot](https://docs.fastlane.tools/actions/snapshot/). For marketing frames and localized text, use [frameit](https://docs.fastlane.tools/actions/frameit/) on reviewed copies.

For projects with a trusted fastlane/Snapfile and SnapshotHelper in XCUITests, use the optional integration below. Set the scheme and device list in the Snapfile. Use the app’s own UI tests for onboarding, sign-in, navigation, fixtures and accessibility waits. Install Fastlane and Frameit dependencies first. Place an optional Framefile.json, background assets and localized title strings under fastlane/framing. The CLI copies that directory into the run before framing. A Snapfile executes code. Inspect it and use dedicated devices.

```sh
apps-factory screenshots --app mobile --snapshot --locale en-US,de-DE
apps-factory screenshots --app mobile --snapshot --frame
```

The second command runs Snapshot again, then Frameit. Frameit can require additional device artwork and ImageMagick. Copy only finished PNGs into your separate upload folder.

## 3. Local authentication

Use [Users and Access → Integrations → Team Keys](https://appstoreconnect.apple.com/access/integrations/api). The Account Holder first requests API access when necessary. An Account Holder or Admin generates the team key. Choose the least role that covers the action. Developer supports uploading builds. Distribution and submission may require more access. Team keys apply across apps. Download the .p8 once and store it securely. The issuer UUID and the signing team ID are different. Individual keys are not supported by this CLI.

Run the following in a trusted release shell, replacing placeholders first. Keep backups in secure storage. Do not commit these values.

```sh
export ASC_API_KEY_ID="YOUR_KEY_ID"
export ASC_API_ISSUER_ID="YOUR_ISSUER_UUID"
export ASC_API_KEY_PATH="$HOME/.config/apps-factory/keys/AuthKey_${ASC_API_KEY_ID}.p8"
mkdir -p "$HOME/.config/apps-factory/keys"
chmod 700 "$HOME/.config/apps-factory/keys"
mv -n "$HOME/Downloads/AuthKey_${ASC_API_KEY_ID}.p8" "$ASC_API_KEY_PATH"
chmod 600 "$ASC_API_KEY_PATH"
apps-factory doctor --app mobile --release
apps-factory auth login --app mobile
```

Auth reads the configured bundle's app record using a short-lived signed token. It does not save a login or confirm write permissions. Configure the matching App Store Connect app, Xcode Release signing, certificates, profiles and test action separately. The optional ship flag --allow-provisioning-updates lets Xcode update provisioning resources. Use it only when intended.

## 4. Plan, export and upload

```sh
apps-factory verify --app mobile --preflight --skip-sim
apps-factory ship --app mobile --testflight --bump --wait
```

The second command is a preview. Review all warnings. Add --strict to require metadata and treat warnings as errors. For a signed local export use the following with the export plist configured.

```sh
apps-factory ship --app mobile --execute
```

Only when authorized to upload, run the following.

```sh
apps-factory ship --app mobile --execute --testflight --bump --wait --timeout 60m --json
```

--testflight aliases --upload. With upload, --bump selects one above the highest visible integer build number and local CURRENT_PROJECT_VERSION for this platform. Without upload, it only increments the local build setting for the archive. Neither changes source files. Use --build 42 for an explicit single-app override. Keep releases serialized. Another machine or an upload still invisible to Apple can race this check.

Use ship --all to preview each configured application in sorted order. Execution checks batch plans first and stops at the first failure. Completed uploads cannot be rolled back. Use one team per batch. Prefer a single app for the first real upload.

## 5. Check processing and distribute

Replace 1.0 and 42 with the actual version and build selected above. On a timeout, query status before uploading again.

```sh
apps-factory status --app mobile
apps-factory status --app mobile --version 1.0 --build 42 --wait
apps-factory distribute --app mobile --version 1.0 --build 42 --group "Internal QA"
```

The last line previews assignment to an existing group. Add --execute after verifying the group and build. Apple may require external Beta App Review. A successful group assignment does not prove tester acceptance.

## 6. Sync the listing, submit and release

Install Fastlane for sync and submit only, for example with brew install fastlane. These actions use a temporary Fastfile and the original .p8 path. They do not require a checked-in Fastfile. Use the following commands one at a time. Each line is a preview until --execute is explicitly added.

```sh
apps-factory sync --app mobile --version 1.0 --locale en-US --metadata metadata.json --screenshots listing
apps-factory submit --app mobile --version 1.0 --build 42
apps-factory release --app mobile --version 1.0 --build 42
```

Sync sends nonempty title, subtitle, keywords, description, promotional text, release notes and privacy URL when configured. The locale applies to text. The screenshot directory must contain only locale folders and reviewed PNGs, for example listing/en-US/01-home.png. Existing screenshots are not automatically deleted. Respect Apple's size and quantity limits. Release notes are App Store listing text, separate from TestFlight beta instructions.

Before submission, verify the listing, app privacy, export compliance, pricing, rights, review credentials and review contact in App Store Connect. Submit targets the named processed build with automatic release disabled. Release requests publication only when Apple reports the exact build is awaiting manual release. Verify the outcome in App Store Connect. Store changes are not transactional.

## Validation status

Go regression tests use mock Apple responses, an ephemeral P-256 test key and stand-in release tools. Local Xcode builds verify compilation. For a trusted signed project the optional scripts/validate-release.sh runs a local signed export by default and requires a separate --upload flag to transmit a build. Production delivery, tester access, listing updates and review decisions still require validation on your team.
