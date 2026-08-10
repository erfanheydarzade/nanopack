// Package nanopack implements a compact, embedded-friendly binary wire
// format for tagged key/value style packets.
//
// Design goals, in order of priority:
//
//  1. Small wire size. Field names never travel on the wire — only a
//     1-byte numeric field ID per field, resolved against a Schema that
//     both sides already know. Integers travel as raw big-endian bytes,
//     never as ASCII digits.
//
//  2. Zero or near-zero allocation on the hot path. Encoder can be reused
//     across packets via Reset(). Numeric fields can be written into a
//     caller-owned scratch buffer with AddUint64Into/AddUint32Into.
//
//  3. Reflection-free operation. Types that implement BinMarshalerID /
//     BinUnmarshalerID skip the reflect package entirely, which matters
//     on TinyGo targets (ESP32, STM32, ...) where reflect is slow, absent,
//     or too big for flash. See the bingen subcommand, which generates
//     these methods from struct tags.
//
//  4. Optional framing. WrapPacket/UnwrapPacket add a small envelope
//     (magic byte, version, schema ID, length, CRC16) for noisy
//     transports such as UART or BLE, where a receiver needs to
//     resynchronize after corruption and read multiple packets off one
//     buffer. TCP/HTTP callers that already have reliable framing can
//     skip the envelope and call Encoder/Decode directly.
//
// A Schema is built once (typically in an init or package-level var) and
// shared read-only across every Encode/Decode call for that packet type;
// it has no exported setters, so nothing can desync a wire protocol that
// is already deployed in the field.
package nanopack

import "errors"

// Sentinel errors returned by this package. Callers can compare with
// errors.Is.
var (
	ErrUnknownField       = errors.New("nanopack: unknown field name in schema")
	ErrTooManyFields      = errors.New("nanopack: schema supports at most 255 fields")
	ErrShortHeader        = errors.New("nanopack: truncated header")
	ErrShortBody          = errors.New("nanopack: truncated body")
	ErrBadVarint          = errors.New("nanopack: malformed varint length")
	ErrFieldIDNotFound    = errors.New("nanopack: field id not present in schema")
	ErrBadMagic           = errors.New("nanopack: bad magic byte, out of sync")
	ErrBadCRC             = errors.New("nanopack: CRC mismatch, packet corrupted")
	ErrUnsupportedVersion = errors.New("nanopack: unsupported protocol major version")
	ErrIncompletePacket   = errors.New("nanopack: buffer holds less than one full packet")
	ErrPacketTooLarge     = errors.New("nanopack: declared packet length exceeds MaxPacketLen")
)

// MaxPacketLen bounds the body length UnwrapPacket will accept, to keep a
// corrupted or hostile length field from causing an oversized allocation.
// Override at package init time if your application legitimately needs
// larger packets (e.g. over a reliable, non-embedded transport).
var MaxPacketLen uint32 = 1 << 20 // 1 MiB

// Schema maps field names to small numeric IDs so the wire format never
// has to send the name itself. Build one Schema per packet type, once
// (e.g. via MustSchema in a package-level var), and share it across every
// Encode/Decode call for that type.
//
// Schema is immutable once built: its internal maps are unexported and
// there are no setters, so nothing outside this package can mutate a live
// Schema and desync a wire protocol that's already deployed. To change
// field IDs, build a new Schema — and bump ProtocolVersionMajor if
// already-deployed receivers depend on the old layout.
//
// ID identifies the *packet type* itself (e.g. SendPacket = 1,
// AckPacket = 2), distinct from the per-field IDs inside it. It travels
// in the envelope (see WrapPacket) so a receiver holding several Schemas
// can dispatch on a single byte with a plain switch, no lookup and no
// reflection required.
type Schema struct {
	ID       uint8
	nameToID map[string]uint8
	idToName []string // index 0 unused; IDs start at 1
}

// NewSchema builds a Schema from an ordered list of field names, tagged
// with a packet-type id (see Schema.ID). The name order determines the
// assigned field IDs (1-based, in order), so keep it stable across
// versions of your program/firmware if wire compatibility matters.
func NewSchema(id uint8, names ...string) (*Schema, error) {
	if len(names) > 255 {
		return nil, ErrTooManyFields
	}
	s := &Schema{
		ID:       id,
		nameToID: make(map[string]uint8, len(names)),
		idToName: make([]string, len(names)+1),
	}
	for i, n := range names {
		fid := uint8(i + 1)
		s.nameToID[n] = fid
		s.idToName[fid] = n
	}
	return s, nil
}

// MustSchema is NewSchema for package-init-time use, where a construction
// error means a programming mistake (too many fields) that should fail
// fast rather than be handled at runtime. Generated code (see cmd/bingen)
// uses this for its package-level Schema vars.
func MustSchema(id uint8, names ...string) *Schema {
	s, err := NewSchema(id, names...)
	if err != nil {
		panic(err)
	}
	return s
}

func (s *Schema) idFor(name string) (uint8, bool) {
	id, ok := s.nameToID[name]
	return id, ok
}

func (s *Schema) nameFor(id uint8) (string, bool) {
	if int(id) >= len(s.idToName) || id == 0 {
		return "", false
	}
	n := s.idToName[id]
	return n, n != ""
}
