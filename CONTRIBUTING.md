# Contributing

Start from `main`. Open a focused pull request with tests for behavioral changes. Use English for commit messages, code documentation, and CLI strings.

Run from the repository root with Go 1.25 or later:

```sh
gofmt -w cmd internal
go vet ./...
go test ./...
go test -race ./...
go build ./...
```

The race detector requires CGO and a supported C compiler. On Windows amd64, put a current MinGW-w64 GCC on PATH and set `CGO_ENABLED=1` for the race run. The tests use temporary files and local HTTP servers and do not query public package registries.

Keep parser and version rules separate from HTTP providers. Add synthetic fixtures for unsupported declarations and check that rejected or unapproved names never reach a provider.
