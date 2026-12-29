# Contributing

Use Go 1.22 or later on macOS with Xcode selected. Run the following from the checkout.

```sh
gofmt -w *.go
go vet ./...
go test -race -cover ./...
node --test website/app.test.js
```

Use temporary fixtures for failure paths. The integration suite substitutes local tools for Xcode signing and upload. Never put real credentials in tests. Include a CLI example and update the website for changed flags.

## Developer guide

Edit website/index.html and its adjacent assets. Run `node website/build.js --standalone` to refresh the root page for branch-based Pages and create the offline preview in dist. Commit the generated root index.html alongside website changes. The Pages workflow serves the same guide from website directly. Run `node website/build.js --check` to detect drift.

With an installed simulator runtime on macOS, build the CLI and run `bash testdata/check-simulator.sh ios` or `bash testdata/check-simulator.sh tvos`. The script copies the fixture to a temporary directory and checks a passing test, screenshot text and an intentional assertion failure. It writes diagnostic files to simulator-results.

## App showcase

Use the [public submission form](https://github.com/therahulgoel/apps-factory/issues/new?template=showcase.yml) for apps you maintain or have permission to share. To correct or remove an entry, comment on its original issue or open a new issue linking to the listing.

Before publishing, check the public HTTPS destination, the app’s use of Apps Factory and permission. Add a linked app icon and name inside the app list in the Wall of Apps in `website/index.html`. Only use artwork with permission. Keep Orbit labeled as a sample. Never embed user-provided HTML or tracking assets. Regenerate the site with `node website/build.js --standalone` and run `node --test website/app.test.js`.
