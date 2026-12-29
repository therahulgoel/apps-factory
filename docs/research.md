# Where Apps Factory helps an Apple developer

Research note · 29 December 2026 · v1 candidate

## Decision

Use the CLI for the parts of a release that should work the same way from Terminal, CI and an IDE agent. Keep a human in charge of signing, group selection, review and public release. For a single compiler error, a direct question with a small log excerpt may be the shortest path. A team with a working Fastlane setup should trial Apps Factory alongside its current lanes before considering a migration.

The practical test is whether another developer can check the right scheme, reproduce a failure and identify the next safe action without reconstructing a prompt or knowing the layout of every app.

## What the alternatives actually do

| Task | Chat without tools | Codex with shell and Xcode access | Apps Factory | Existing Fastlane setup |
|---|---|---|---|---|
| Interpret a new compiler failure | Explains supplied evidence | Can inspect source and propose a patch | Extracts diagnostics and saves the log | Can run tooling and pass logs to an agent |
| Verify several apps | Suggests commands | Can discover schemes or write a script | Reuses a manifest and returns per-app JSON | Reuses configured lanes |
| Test uncommitted edits | Needs evidence supplied by the developer | Can run locally with permission | Default verify uses the current checkout | Depends on the lane |
| Reproduce committed HEAD | Can explain Git worktrees | Can create a worktree | Built into verify --isolate | Requires a lane or CI checkout |
| Make store screenshots | Can propose screen flows | Can implement UI tests | Launch arguments, locales, appearance and deep links | Snapshot drives app-specific UI tests and localization |
| Release | Explains steps | Can use configured tools with permission | Xcode archive and upload, Apple API checks, optional Fastlane listing and review actions | Established tools for builds, screenshots, listing and distribution |

An agent can build an equivalent script. The reason to adopt a CLI is to share and test the script once. A JSON summary still costs tokens when an agent reads it, and an agent can already filter Xcode output. The most useful combination is a narrow verify command, a structured failure and a coding agent that opens the source and reruns just the affected check.

## What we verified locally

Two builds used the same Orbit fixture with different platform destinations. Each used fresh DerivedData, skipped tests and screenshots, and enabled offline preflight. These runs exercise real Xcode compilation. They do not test five independent apps, simulator behavior, signing or TestFlight.

| Run | Raw log lines | Raw log bytes | CLI JSON bytes | Saved formatted report bytes | Wall time |
|---|---:|---:|---:|---:|---:|
| iOS | 640 | 119,974 | 1,204 | 1,539 | 5.866 s |
| tvOS | 625 | 117,832 | 1,202 | 1,537 | 5.079 s |

Each build succeeded with two warnings. The fixture had no explicit encryption declaration and no privacy manifest. These warnings require a developer to assess the app's actual behavior. The report correctly indicated skipped tests. The parser's line reduction estimate counts diagnostic entries, not the bytes sent to an agent. The numbers in this table measure bytes and elapsed time for one run per platform. They are not a speedup, a cost estimate or a token benchmark.

Reproduce from the checkout after building the CLI. Node is used only for measurement.

```sh
go build -o apps-factory .
export APPS_FACTORY="$PWD/apps-factory"
node scripts/measure.mjs --dir testdata/Orbit --platform ios --preflight --skip-tests --skip-sim
node scripts/measure.mjs --dir testdata/Orbit --platform tvos --preflight --skip-tests --skip-sim
```

## Uber comparison

[Uber Engineering, Running a Software Factory Efficiently at Uber Scale](https://www.uber.com/in/en/blog/efficient-software-factory/) describes managed agents for reviews, CI repair, maintenance and visual validation. Uber also routes workloads to different models, measures cache behavior, resolves tools via CLI and tracks outcomes such as cost per successful review.

Uber reported more than 70% of pull requests attributed to agents, over 3,600 skills and more than 30,000 skill executions per day. From February to mid-August 2026, weekly active users rose sevenfold and agent requests grew 9.4 times. In a fixed-model analysis, cost per thousand requests fell nearly 34% from peak and cost per session fell 52% from its June peak. These are Uber's aggregate results across several optimization strategies. They cannot be used as a savings claim for Apps Factory.

| Uber idea | Local application | Evidence still needed |
|---|---|---|
| Expose focused tools to agents | An agent calls verify instead of pasting a complete build transcript | Count tool calls, tokens and follow-up log reads |
| Measure end results | Use exit status, actual tests run and independently checked fixes | Track missed failures and regressions |
| Benchmark on real work | Use representative app and test failures | Repeat across actual apps and checkout conditions |
| Managed CI recovery and model routing | Outside v1 scope | Avoid claiming parity with an enterprise agent platform |

## A fair follow-up experiment

1. Select a set of real, sanitized tasks across an iOS app, a tvOS app and a Swift package. Include a compile failure, an assertion failure, missing permissions metadata, an ambiguous scheme, a passing change and an intentionally skipped test.
2. Compare direct Codex prompting, Codex with documented project scripts, and Codex with Apps Factory. Let each approach use normal log filters. Keep the app revision, hardware, model, reasoning setting, Xcode and simulator runtime fixed.
3. Randomize order and repeat with equivalent warm and cold caches. Separate first-time setup from repeated verification. Never benchmark by sending production builds.
4. Record duration, tool calls, actual input and output token counts where available, retries, manual interventions, missed failures, incorrect passes and whether an independent test confirms the fix. Record unknown fields as unavailable.
5. Compare median time and actual cost per correctly completed task. Report failures and sample sizes alongside savings. If maintained scripts perform as well, prefer the simpler workflow.

## Release workflow and constraints

- Use [the release guide](release.md) for discovery, local credentials, screenshots, export, TestFlight, App Review and manual release.
- The CLI checks team-key access to a matching app. Successful reads do not establish permission to upload, change groups or release. A cold signing machine still needs certificates and profiles.
- Build-number checks use Apple's visible history. Two machines uploading concurrently can choose the same number. Serialize writes per app and platform.
- A simulator image can contain the wrong screen or real personal data. A valid PNG and supported dimensions cannot establish that the screenshot is ready for the store.
- Team keys span apps. Keep release jobs separate from untrusted pull requests. UI test automation, marketing captions and device frames remain app-specific work.

## Primary references

- [Apple — request access, team keys and roles](https://developer.apple.com/help/app-store-connect/get-started/app-store-connect-api/)
- [Apple — API token requirements](https://developer.apple.com/documentation/appstoreconnectapi/generating-tokens-for-api-requests)
- [Apple — uploading builds and processing](https://developer.apple.com/help/app-store-connect/manage-builds/upload-builds/)
- [Apple — screenshot specifications](https://developer.apple.com/help/app-store-connect/reference/app-information/screenshot-specifications/)
- [Apple — internal testing](https://developer.apple.com/help/app-store-connect/test-a-beta-version/add-internal-testers/) and [external testing](https://developer.apple.com/help/app-store-connect/test-a-beta-version/invite-external-testers/)
- [Apple — App Review submission](https://developer.apple.com/help/app-store-connect/manage-submissions-to-app-review/submit-an-app/) and [manual release](https://developer.apple.com/documentation/appstoreconnectapi/post-v1-appstoreversionreleaserequests)
- [Fastlane — snapshot](https://docs.fastlane.tools/actions/snapshot/), [deliver](https://docs.fastlane.tools/actions/deliver/) and [API key action](https://docs.fastlane.tools/actions/app_store_connect_api_key/)
- [OpenAI — using repository instructions and repeatable development workflows](https://developers.openai.com/cookbook/examples/codex/iterating-development-workflows-with-codex)
