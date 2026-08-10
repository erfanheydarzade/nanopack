# Contributing to nanopack

Thanks for wanting to help! nanopack is small on purpose — a compact wire
format and one code generator — so every contribution should earn its
place. This guide keeps the repo as clean as it already is.

## Ground rules

- **Wire compatibility is sacred.** Field IDs (`bin:"N"` tags) and schema
  IDs are part of the deployed wire format. Never renumber, rename, or
  repurpose an existing ID in a way that breaks old binaries talking to
  new ones. Additive changes are fine — new fields get the next free ID.
- **Keep the hot path reflection-free and allocation-light.** The whole
  point of `MarshalBinID`/`UnmarshalBinID` is no `reflect` and no per-field
  allocation on microcontrollers. New code in `encoder.go`, `decoder.go`,
  `marshal.go` should stay in that spirit.
- **Zero external dependencies.** nanopack has an empty `go.mod` by
  design; it must keep building on bare Go with no `go.sum`. Adding a
  dependency is a big deal — discuss it in an issue first.
- **Small is a feature.** If a change adds more code than it removes, it
  had better add real capability.

## Development setup

```sh
git clone https://github.com/erfanheydarzade/nanopack
cd nanopack
go build ./...
go test ./...
```

No dependencies, no build steps, no code generation needed to work on the
library itself.

## Where things live

| Path                      | What it is                                        |
|---------------------------|---------------------------------------------------|
| `schema.go`               | `Schema` (name ⇄ ID map), sentinel errors, limits |
| `encoder.go`              | `Encoder` — the write side                        |
| `decoder.go`              | `Decode`/`DecodeID` — the read side               |
| `envelope.go`             | optional framing: magic, version, CRC16           |
| `varint.go`               | LEB128-style length prefixes                      |
| `marshal.go`              | the `BinMarshaler(ID)` interfaces + fast paths    |
| `cmd/bingen/`             | the code generator (parses `bin:"N"` tags)        |
| `examples/sendpacket/`    | worked example + checked-in generated file        |

## If you change bingen's output

The generator is tested by `cmd/bingen` unit tests, but the **checked-in
generated example** (`examples/sendpacket/sendpacket_nanopack.go`) must
stay in sync with whatever the generator emits — regenerate it and commit
it alongside:

```sh
go run ./cmd/bingen -type=SendPacket examples/sendpacket/sendpacket.go
```

If you add a supported field type, extend the example struct and its
`RelaySchema` to cover it, and regenerate.

## Commit messages

Conventional Commits, because the release workflow turns them into the
changelog automatically:

```
feat: support int32 fields in bingen
fix: reject varint lengths longer than 10 bytes
docs: clarify envelope resync behavior
test: cover multi-packet buffers with a trailing partial packet
ci: run tests on Go 1.21 and 1.25
perf: avoid alloc in AddUint64ID hot path
refactor: extract header parsing shared by Decode and DecodeID
```

`feat:`, `fix:`, `docs:`, `perf:`, `refactor:`, `build:`, `ci:`, `test:`,
`chore:` are the prefixes. Merge commits and `chore(deps):` are filtered
out of the changelog automatically.

## Testing

```sh
go test ./...        # unit + example tests
go test -race ./...  # race detector (needs cgo/gcc locally)
gofmt -l .           # must print nothing
go vet ./...
```

The library is exercised hard on malformed input — **any change to
parsing should come with a hostile-input test** (truncated buffers, absurd
lengths, wrong-width numerics, garbage that must never panic).

## Opening a PR

- One logical change per PR.
- Include tests for new behavior and hostile-input cases.
- Make sure `gofmt -l .` is clean and `go test ./...` passes before
  pushing.
- Reference the issue you're fixing, if any.

## Security issues

If you find a bug that could let an untrusted peer corrupt memory, panic a
parser, or bypass length limits, **don't open a public issue** — open a
[private security advisory](https://github.com/erfanheydarzade/nanopack/security/advisories/new)
instead, or email the maintainers privately.
