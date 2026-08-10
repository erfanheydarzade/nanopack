# nanopack security policy

nanopack parses byte buffers that may come from untrusted, lossy, or
hostile transports (UART, BLE, radio, the public internet). Parser safety
is therefore a first-class concern: the decode and unwrap paths are
written to reject malformed input with an error and to never panic,
over-read, or allocate unbounded memory from an attacker-controlled length
field.

## Supported versions

nanopack is pre-1.0. Security fixes land on `main` and in the next tagged
release. There is no long-term-support branch; upgrade to the latest tag.

## Reporting a vulnerability

Please **do not** open a public issue for anything that could be exploited
(a parser panic, out-of-bounds read, unbounded allocation, CRC/length
bypass, etc.).

Instead, open a private
[GitHub Security Advisory](https://github.com/erfanheydarzade/nanopack/security/advisories/new).
That keeps the report confidential until a fix is available.

Please include:

- the affected version or commit,
- a minimal input buffer or code snippet that triggers the issue,
- what you observed (panic stack trace, hang, excessive allocation) and
  what you expected.

## Scope

In scope: anything in the library parsing paths — `Decode`, `DecodeID`,
`UnwrapPacket`, `readVarint`, `parseHeader` — and the `bingen` generator
mishandling input source files.

A crafted buffer that makes any of these **panic** rather than return an
error is always considered a bug worth reporting.
