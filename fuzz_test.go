package nanopack

import (
	"bytes"
	"testing"
)

// These use Go's native fuzzing (go test -fuzz=...). Even without -fuzz the
// seed corpus runs as ordinary test cases in `go test ./...`, so they add
// coverage on every CI run. Their core contract mirrors SECURITY.md: no
// input, however malformed, may make a parser panic — it must return an
// error instead.

// FuzzDecodeID feeds arbitrary bytes to the schema-less decode path. On
// success it also asserts a canonical round-trip: re-encoding the decoded
// fields and decoding again yields the identical field set.
func FuzzDecodeID(f *testing.F) {
	enc := &Encoder{}
	enc.AddID(1, []byte("hello"))
	enc.AddID(2, []byte{})
	enc.AddID(200, []byte("world"))
	if b, err := enc.Bytes(); err == nil {
		f.Add(b)
	}
	f.Add([]byte{})
	f.Add([]byte{0})
	f.Add([]byte{5})
	f.Add([]byte{1, 1})
	f.Add([]byte{1, 1, 200})
	f.Add([]byte{1, 1, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80})

	f.Fuzz(func(t *testing.T, data []byte) {
		fields, err := DecodeID(data) // must never panic
		if err != nil {
			return
		}
		for _, fld := range fields {
			if len(fld.Data) > len(data) {
				t.Fatalf("decoded field data (%d) longer than input (%d)", len(fld.Data), len(data))
			}
		}
		re := &Encoder{}
		for _, fld := range fields {
			re.AddID(fld.ID, fld.Data)
		}
		reBytes, err := re.Bytes()
		if err != nil {
			t.Fatalf("re-encoding decoded fields failed: %v", err)
		}
		fields2, err := DecodeID(reBytes)
		if err != nil {
			t.Fatalf("re-decoding canonical bytes failed: %v", err)
		}
		if len(fields2) != len(fields) {
			t.Fatalf("re-decode field count %d != original %d", len(fields2), len(fields))
		}
		for i := range fields {
			if fields[i].ID != fields2[i].ID || !bytes.Equal(fields[i].Data, fields2[i].Data) {
				t.Fatalf("re-decode mismatch at field %d", i)
			}
		}
	})
}

// FuzzUnwrapPacket feeds arbitrary bytes to the envelope parser. It must
// never panic (out-of-range slice, unbounded alloc) on attacker-controlled
// magic/length/CRC bytes; on success the reported consumption and body must
// stay within the input.
func FuzzUnwrapPacket(f *testing.F) {
	f.Add(WrapPacket(1, []byte("hello"), 0))
	f.Add(WrapPacket(200, []byte{}, 0xFF))
	f.Add([]byte{})
	f.Add([]byte{PacketMagic, 1, 0, 1, 0, 0xFF, 0xFF, 0xFF, 0xFF})

	f.Fuzz(func(t *testing.T, data []byte) {
		major, _, _, _, body, n, err := UnwrapPacket(data) // must never panic
		if err != nil {
			return
		}
		if major != ProtocolVersionMajor {
			t.Fatalf("accepted wrong protocol major %d", major)
		}
		if n < 0 || n > len(data) {
			t.Fatalf("consumed %d bytes of a %d-byte buffer", n, len(data))
		}
		if len(body) > len(data) {
			t.Fatalf("body (%d) longer than input (%d)", len(body), len(data))
		}
	})
}

// FuzzWrapUnwrapRoundTrip is the positive property: any body wrapped and
// then unwrapped comes back byte-for-byte with its schema ID and flags
// intact.
func FuzzWrapUnwrapRoundTrip(f *testing.F) {
	f.Add(uint8(1), []byte("hello"), uint8(0))
	f.Add(uint8(255), []byte{}, uint8(0xFF))
	f.Add(uint8(42), []byte{0, 1, 2, 3, 0xFF}, uint8(0x80))

	f.Fuzz(func(t *testing.T, schemaID uint8, body []byte, flags uint8) {
		if uint32(len(body)) > MaxPacketLen {
			return // WrapPacket doesn't bound length; UnwrapPacket would reject it.
		}
		framed := WrapPacket(schemaID, body, flags)
		gotMajor, gotMinor, gotSchema, gotFlags, gotBody, n, err := UnwrapPacket(framed)
		if err != nil {
			t.Fatalf("round-trip unwrap failed: %v", err)
		}
		if gotMajor != ProtocolVersionMajor || gotMinor != ProtocolVersionMinor {
			t.Fatalf("version changed across round-trip: %d.%d", gotMajor, gotMinor)
		}
		if gotSchema != schemaID {
			t.Fatalf("schemaID %d != %d", gotSchema, schemaID)
		}
		if gotFlags != flags {
			t.Fatalf("flags %#x != %#x", gotFlags, flags)
		}
		if !bytes.Equal(gotBody, body) {
			t.Fatalf("body mismatch: got %x want %x", gotBody, body)
		}
		if n != len(framed) {
			t.Fatalf("consumed %d of %d framed bytes", n, len(framed))
		}
	})
}
