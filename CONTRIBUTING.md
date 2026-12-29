# Contributing

Use Go 1.22 or later on macOS with Xcode selected. Run the following from the checkout.

```sh
gofmt -w *.go
go vet ./...
go test -race -cover ./...
node --test website/app.test.js
```

Use temporary fixtures for failure paths. The integration suite substitutes local tools for Xcode signing and upload. Never put real credentials in tests. Include a CLI example and update the website for changed flags.
