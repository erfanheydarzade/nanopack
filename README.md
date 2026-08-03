# nanopack

NanoPack serializes Go structs into a compact binary format optimized
for embedded devices and low-bandwidth links, plus a code generator so
the reflection-free hot path is never hand-written.

## Why NanoPack?

|                    | JSON | NanoPack |
|--------------------|:----:|:--------:|
| Human readable     |  ✅  |    ❌    |
| Compact binary     |  ❌  |    ✅    |
| Reflection-free    |  ❌  |    ✅    |
| Embedded friendly  |  ❌  |    ✅    |
| Code generation    |  ❌  |    ✅    |

Designed for, but not limited to, microcontrollers (TinyGo / ESP32 /
STM32) talking over UART, BLE, or low-power radio, where every byte and
every allocation costs something.

## Install

```sh
go get github.com/erfanheydarzade/nanopack
```

## Quick start

Tag your struct and generate the marshal code:

```go
//nanopack:schema id=3
type SendPacket struct {
    Mailbox []byte `bin:"1"`
    Message []byte `bin:"2"`
    Time    uint64 `bin:"3"`
}
```

```sh
go run github.com/erfanheydarzade/nanopack/cmd/bingen -type=SendPacket sendpacket.go
# writes sendpacket_nanopack.go alongside it
```

> **Note:** The `-type` and file argument are optional. If you run `bingen`
> with no arguments, it scans the **entire project** for `//nanopack:schema`
> tags and regenerates the matching `_nanopack.go` file for every tagged
> struct it finds — existing generated files are overwritten in place.
>
> ```sh
> go run github.com/erfanheydarzade/nanopack/cmd/bingen
> ```

Use it:

```go
pkt := &SendPacket{Mailbox: []byte("A1"), Message: []byte("hi"), Time: 1234}

body, err := nanopack.MarshalFastID(pkt)

var got SendPacket
err = nanopack.UnmarshalFastID(body, &got)
```

See `examples/sendpacket` for the full runnable version, including the
generated file so you can read it without running the tool yourself.

## Using envelopes

For noisy transports where a receiver needs to resync after corruption
and read multiple packets off one buffer, wrap the body with
`WrapPacket`/`UnwrapPacket`: it adds a magic byte, version, schema ID,
length, and CRC16. Skip it entirely on transports that already frame
reliably (a single HTTP body, a length-prefixed TCP stream).

```go
framed := nanopack.WrapPacket(relaySchema.ID, body, 0 /* flags */)

// ... send framed over the wire ...

_, _, schemaID, _, recvBody, _, err := nanopack.UnwrapPacket(framed)
```

## Manual encoding

You can also use the name-based path directly with a `Schema`, no
generated code required — useful for ad-hoc tools, debugging, or a
packet type you haven't wired up a struct for yet:

```go
schema := nanopack.MustSchema(3, "mailbox", "message", "time")

enc := nanopack.NewEncoder(schema)
enc.Add("mailbox", []byte("A1"))
enc.Add("message", []byte("hi"))
enc.AddUint64("time", 1234)
payload, err := enc.Bytes()

fields, err := nanopack.Decode(schema, payload)
```

## Features

- **Small wire size** — 1-byte field IDs instead of name strings; binary
  integers instead of ASCII digits.
- **Reflection-free hot path** — implement `BinMarshalerID` /
  `BinUnmarshalerID` (or let `bingen` generate them).
- **Low / zero allocation** — reuse an `Encoder` across packets with
  `Reset()`, or write numeric fields into a caller-owned scratch buffer
  with `AddUint64Into`/`AddUint32Into`.
- **Optional framing** — see [Using envelopes](#using-envelopes) above.
- **Immutable schemas** — `Schema` has no exported setters, so nothing
  can desync a wire protocol that's already deployed in the field.
- **Code generation** — `cmd/bingen` reads `bin:"N"` struct tags and
  emits `MarshalBinID`/`UnmarshalBinID` with no field-name string and no
  reflection anywhere in the generated code.

## Supported field types (bingen)

`[]byte`, `string`, `uint64`, `uint32`, `uint16`, `uint8`/`byte`. Add more
by extending `fieldCodec`/`typeString` in `cmd/bingen/main.go`.

## Wire format

Field **names** live only in your Go code. On the **wire**, each field is
a 1-byte numeric ID plus a varint length — no field-name strings, no
text parsing, no `strconv`. Integers travel as raw big-endian bytes.

```
[fieldCount byte]
( [fieldID byte][varint length] ) * fieldCount
<raw field data, concatenated, in Add order>
```

## Wire compatibility notes

- Field ID assignment is driven entirely by the `bin:"N"` tags (or the
  name order passed to `NewSchema`) — keep IDs stable across releases if
  old and new binaries need to talk to each other.
- `ProtocolVersionMajor` in the envelope should bump on any breaking wire
  change; a receiver on a different major refuses to parse.
  `ProtocolVersionMinor` bumps for additive, backward-compatible changes.
- `nanopack.MaxPacketLen` (default 1 MiB) bounds the length `UnwrapPacket`
  will accept from an untrusted buffer, so a corrupted length field can't
  trigger an oversized allocation. Raise it at init time if you need
  larger packets on a transport where that's safe.

## Testing

```sh
go test ./...
```

Tests cover encode/decode round-trips, the envelope (wrap/unwrap,
multi-packet buffers, bad magic/CRC/version, truncated buffers), varint
edge cases, adversarial/malformed payloads, and the generator itself.

## License

Apache — see [LICENSE](LICENSE).