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
