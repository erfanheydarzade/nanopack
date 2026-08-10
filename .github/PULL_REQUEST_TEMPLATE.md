<!--
Thanks for contributing to nanopack! Please keep PRs to one logical change.
See .github/CONTRIBUTING.md for the full guide.
-->

## What does this change?

<!-- A short description of the change and why it's worth making. -->

## Type of change

- [ ] Bug fix (no wire-format change)
- [ ] New feature (new field type / API)
- [ ] Documentation only
- [ ] Build / CI / tooling
- [ ] Refactor (no behavior change)

## Wire compatibility

- [ ] This PR does **not** renumber, rename, or repurpose any existing
      `bin:"N"` field ID or schema ID.
- [ ] If it changes the envelope or wire layout, `ProtocolVersionMajor` /
      `ProtocolVersionMinor` are bumped appropriately (or N/A).

## Checklist

- [ ] `gofmt -l .` prints nothing
- [ ] `go vet ./...` is clean
- [ ] `go test ./...` passes (and `go test -race ./...` if parsing changed)
- [ ] New behavior has tests, including hostile/truncated-input cases where
      the code touches parsing
- [ ] If `bingen`'s output changed, I regenerated and committed
      `examples/sendpacket/sendpacket_nanopack.go`
