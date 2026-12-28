## Summary

Describe what changed and why.

## Verification

- [ ] `gofmt -l .` is empty
- [ ] `go vet ./...` passes
- [ ] `go test -race -count=1 ./...` passes
- [ ] `go.mod` has no external dependencies
- [ ] Changes keep steady-state benchmarks at `0 B/op, 0 allocs/op` (if rendering or widgets changed)

## AI Usage Disclosure

See [AI_POLICY.md](../AI_POLICY.md).

- [ ] No AI tools were used
- [ ] AI tools were used (briefly note which parts and confirm human review)
