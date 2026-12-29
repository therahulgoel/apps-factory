# Release checklist

## v1.0.0 candidate

- [x] Local CLI, manifest support, doctor, offline checks and per-run reports
- [x] Regression coverage for verification, isolation and simulated delivery failures
- [x] Website, contributor documentation, MIT license and release packaging workflow
- [ ] Verify the website on desktop and mobile browsers, including keyboard and clipboard behavior.
- [ ] Run the macOS CI workflow from a clean checkout and inspect the Swift, iOS and tvOS results.
- [ ] Exercise a real shared scheme with passing and failing XCTest targets on both simulators. Confirm the screenshots show the app.
- [ ] Archive and export signed iOS and tvOS apps. Verify team, bundle, build number and distribution profiles.
- [ ] Confirm a permitted TestFlight upload with a test app and check processing and build identity in App Store Connect.
- [x] Verify both local package checksums and launch the extracted Apple Silicon binary.
- [ ] Run the Intel binary on a compatible Mac and recheck the final release checksums before publishing.

## Later

Consider Homebrew, screenshot comparison, tvOS focus traversal, dependency inspection and an MCP adapter after feedback from v1 users.
