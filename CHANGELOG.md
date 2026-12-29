# Changelog

## 1.0.0 — unreleased

- Added project discovery, multi-app environment checks and generation of consumer AGENTS.md instructions.
- Added screen plans, localized captures, appearance selection and optional Snapshot and Frameit support.
- Added App Store Connect team-key checks, duplicate detection, processing status, batch release plans, TestFlight groups and manual release requests. Fastlane handles listing updates and review requests when installed.
- Added the release runbook, CLI measurement script, Homebrew HEAD formula and a guided command builder.

- Added doctor, deterministic simulator selection, strict preflight, isolated run directories and a command builder.
- Verification now combines preflight, build and test outcomes. Multi-app runs return a sorted array and continue after individual failures.
- Swift packages report host execution. Skipped tests are explicit. Isolation verifies committed HEAD and fails if Git cannot create a checkout.
- Shipping uses Xcode export for local distribution and optional upload. Set ASC_API_KEY_PATH for uploads. Version increments are opt-in and apply only to the archive.
- Cleanup retains unrecognized paths and active runs. Reports now live under .apps-factory/run-*/.
