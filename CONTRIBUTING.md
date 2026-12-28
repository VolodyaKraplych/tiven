# Contributing

Thank you for contributing to [tiven](https://github.com/VolodyaKraplych/tiven).

## Design Invariants

- Keep `go.mod` free of external Go dependencies.
- Keep C backends self-contained: load system libraries dynamically with `dlopen` instead of requiring `-dev` header packages.
- Preserve the 40-byte `DrawCmd` / `tiven_draw_cmd` ABI layout verified by `pkg/render/abi_test.go`.
- Keep steady-state render and widget benchmarks at `0 B/op, 0 allocs/op`.
- Read [AI_POLICY.md](AI_POLICY.md) before submitting AI-assisted changes.

## Local Checks

Run these before opening a pull request:

```sh
gofmt -l .
go vet ./...
go test -race -count=1 ./...
go test -bench=. -benchmem ./pkg/...
CGO_ENABLED=0 go build ./pkg/... ./internal/...
```

For C changes, verify clean compilation with `-Wall -Wextra -Werror` (see `.github/workflows/ci.yml`) and run `clangd --check` on touched entrypoints when available.

## Pull Requests

- Keep each PR scoped to a single fix or feature.
- Include test results and note any visual impact if golden images under `pkg/widgets/testdata/golden/` change.
- Fill out the checklist in `.github/pull_request_template.md`.
