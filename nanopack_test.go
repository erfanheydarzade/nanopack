package nanopack

import (
	"bytes"
	"testing"
)

func testSchema(t *testing.T) *Schema {
	t.Helper()
	s, err := NewSchema(7, "mailbox", "message", "time")
	if err != nil {
		t.Fatalf("NewSchema: %v", err)
	}
	return s
}

func TestEncodeDecodeRoundTrip(t *testing.T) {
	schema := testSchema(t)
	enc := NewEncoder(schema)

	if _, err := enc.Add("mailbox", []byte("A1")); err != nil {
		t.Fatalf("Add mailbox: %v", err)
	}
	if _, err := enc.Add("message", []byte("hello world")); err != nil {
		t.Fatalf("Add message: %v", err)
	}
	if _, err := enc.AddUint64("time", 1234567890123); err != nil {
		t.Fatalf("AddUint64: %v", err)
	}

	payload, err := enc.Bytes()
	if err != nil {
		t.Fatalf("Bytes: %v", err)
	}

	fields, err := Decode(schema, payload)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if len(fields) != 3 {
		t.Fatalf("got %d fields, want 3", len(fields))
	}
	want := map[string][]byte{
		"mailbox": []byte("A1"),
		"message": []byte("hello world"),
	}
	for _, f := range fields {
		if wb, ok := want[f.Name]; ok {
			if !bytes.Equal(f.Data, wb) {
				t.Errorf("field %s: got %q, want %q", f.Name, f.Data, wb)
			}
		}
	}
}

func TestAddUnknownField(t *testing.T) {
	schema := testSchema(t)
	enc := NewEncoder(schema)
	if _, err := enc.Add("nope", []byte("x")); err != ErrUnknownField {
		t.Fatalf("got err %v, want ErrUnknownField", err)
	}
}

func TestDecodeUnknownFieldID(t *testing.T) {
	schema := testSchema(t)
	enc := NewEncoder(schema)
	enc.AddID(200, []byte("x")) // ID not present in schema
	payload, err := enc.Bytes()
	if err != nil {
		t.Fatalf("Bytes: %v", err)
	}
	if _, err := Decode(schema, payload); err != ErrFieldIDNotFound {
		t.Fatalf("got err %v, want ErrFieldIDNotFound", err)
	}
}

func TestDecodeIDNoSchema(t *testing.T) {
	enc := &Encoder{}
	enc.AddID(1, []byte("a"))
	enc.AddID(2, []byte("bb"))
	payload, err := enc.Bytes()
	if err != nil {
		t.Fatalf("Bytes: %v", err)
	}
	fields, err := DecodeID(payload)
	if err != nil {
		t.Fatalf("DecodeID: %v", err)
	}
	if len(fields) != 2 || fields[0].ID != 1 || fields[1].ID != 2 {
		t.Fatalf("unexpected fields: %+v", fields)
	}
	if !bytes.Equal(fields[0].Data, []byte("a")) || !bytes.Equal(fields[1].Data, []byte("bb")) {
		t.Fatalf("unexpected field data: %+v", fields)
	}
}

func TestEncoderReset(t *testing.T) {
	enc := &Encoder{}
	enc.AddID(1, []byte("a"))
	enc.Reset()
	if enc.NumFields() != 0 {
		t.Fatalf("NumFields after Reset = %d, want 0", enc.NumFields())
	}
	payload, err := enc.Bytes()
	if err != nil {
		t.Fatalf("Bytes: %v", err)
	}
	if len(payload) != 1 || payload[0] != 0 {
		t.Fatalf("empty encoder payload = %x, want [0x00]", payload)
	}
}

func TestUint64IntoNoAlloc(t *testing.T) {
	schema, err := NewSchema(1, "time")
	if err != nil {
		t.Fatalf("NewSchema: %v", err)
	}
	enc := NewEncoder(schema)
	var scratch [8]byte
	if _, err := enc.AddUint64Into("time", 42, scratch[:]); err != nil {
		t.Fatalf("AddUint64Into: %v", err)
	}
	payload, err := enc.Bytes()
	if err != nil {
		t.Fatalf("Bytes: %v", err)
	}
	fields, err := Decode(schema, payload)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if len(fields) != 1 {
		t.Fatalf("got %d fields, want 1", len(fields))
	}
	got := uint64(0)
	for _, b := range fields[0].Data {
		got = got<<8 | uint64(b)
	}
	if got != 42 {
		t.Fatalf("got %d, want 42", got)
	}
}

func TestUint64IntoShortScratch(t *testing.T) {
	schema := testSchema(t)
	enc := NewEncoder(schema)
	shortBuf := make([]byte, 4)
	if _, err := enc.AddUint64Into("time", 1, shortBuf); err != ErrShortBody {
		t.Fatalf("got err %v, want ErrShortBody", err)
	}
}

func TestTooManyFieldsSchema(t *testing.T) {
	names := make([]string, 256)
	for i := range names {
		names[i] = string(rune('a' + i%26))
	}
	if _, err := NewSchema(1, names...); err != ErrTooManyFields {
		t.Fatalf("got err %v, want ErrTooManyFields", err)
	}
}

func TestMustSchemaPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("MustSchema did not panic on too many fields")
		}
	}()
	names := make([]string, 256)
	MustSchema(1, names...)
}

// --- Envelope tests ---

func TestWrapUnwrapRoundTrip(t *testing.T) {
	body := []byte("hello, wire")
	framed := WrapPacket(7, body, 0x02)

	major, minor, schemaID, flags, gotBody, n, err := UnwrapPacket(framed)
	if err != nil {
		t.Fatalf("UnwrapPacket: %v", err)
	}
	if major != ProtocolVersionMajor || minor != ProtocolVersionMinor {
		t.Fatalf("version = %d.%d, want %d.%d", major, minor, ProtocolVersionMajor, ProtocolVersionMinor)
	}
	if schemaID != 7 {
		t.Fatalf("schemaID = %d, want 7", schemaID)
	}
	if flags != 0x02 {
		t.Fatalf("flags = %d, want 2", flags)
	}
	if !bytes.Equal(gotBody, body) {
		t.Fatalf("body = %q, want %q", gotBody, body)
	}
	if n != len(framed) {
		t.Fatalf("n = %d, want %d", n, len(framed))
	}
}

func TestUnwrapMultiplePacketsInBuffer(t *testing.T) {
	p1 := WrapPacket(1, []byte("first"), 0)
	p2 := WrapPacket(2, []byte("second!"), 0)
	buf := append(append([]byte{}, p1...), p2...)

	_, _, schemaID1, _, body1, n1, err := UnwrapPacket(buf)
	if err != nil {
		t.Fatalf("first UnwrapPacket: %v", err)
	}
	if schemaID1 != 1 || string(body1) != "first" {
		t.Fatalf("first packet = schema %d body %q", schemaID1, body1)
	}

	_, _, schemaID2, _, body2, n2, err := UnwrapPacket(buf[n1:])
	if err != nil {
		t.Fatalf("second UnwrapPacket: %v", err)
	}
	if schemaID2 != 2 || string(body2) != "second!" {
		t.Fatalf("second packet = schema %d body %q", schemaID2, body2)
	}
	if n1+n2 != len(buf) {
		t.Fatalf("consumed %d+%d, want %d total", n1, n2, len(buf))
	}
}

func TestUnwrapBadMagic(t *testing.T) {
	framed := WrapPacket(1, []byte("x"), 0)
	framed[0] = 0xFF
	if _, _, _, _, _, _, err := UnwrapPacket(framed); err != ErrBadMagic {
		t.Fatalf("got err %v, want ErrBadMagic", err)
	}
}

func TestUnwrapBadCRC(t *testing.T) {
	framed := WrapPacket(1, []byte("hello"), 0)
	framed[len(framed)-1] ^= 0xFF // corrupt one CRC byte
	if _, _, _, _, _, _, err := UnwrapPacket(framed); err != ErrBadCRC {
		t.Fatalf("got err %v, want ErrBadCRC", err)
	}
}

func TestUnwrapCorruptedBody(t *testing.T) {
	framed := WrapPacket(1, []byte("hello"), 0)
	framed[envelopeFixedLen] ^= 0xFF // flip a body byte; CRC should catch it
	if _, _, _, _, _, _, err := UnwrapPacket(framed); err != ErrBadCRC {
		t.Fatalf("got err %v, want ErrBadCRC", err)
	}
}

func TestUnwrapIncompletePacket(t *testing.T) {
	framed := WrapPacket(1, []byte("hello world"), 0)
	truncated := framed[:len(framed)-3]
	if _, _, _, _, _, _, err := UnwrapPacket(truncated); err != ErrIncompletePacket {
		t.Fatalf("got err %v, want ErrIncompletePacket", err)
	}
}

func TestUnwrapShortHeader(t *testing.T) {
	if _, _, _, _, _, _, err := UnwrapPacket([]byte{0xB2, 0x01}); err != ErrShortHeader {
		t.Fatalf("got err %v, want ErrShortHeader", err)
	}
}

func TestUnwrapUnsupportedVersion(t *testing.T) {
	framed := WrapPacket(1, []byte("hello"), 0)
	framed[1] = ProtocolVersionMajor + 1
	// bumping major invalidates the CRC too, but version is checked first
	if _, _, _, _, _, _, err := UnwrapPacket(framed); err != ErrUnsupportedVersion {
		t.Fatalf("got err %v, want ErrUnsupportedVersion", err)
	}
}

func TestUnwrapDeclaredLengthTooLarge(t *testing.T) {
	orig := MaxPacketLen
	MaxPacketLen = 4
	defer func() { MaxPacketLen = orig }()

	framed := WrapPacket(1, []byte("hello"), 0) // body is 5 bytes > MaxPacketLen
	if _, _, _, _, _, _, err := UnwrapPacket(framed); err != ErrPacketTooLarge {
		t.Fatalf("got err %v, want ErrPacketTooLarge", err)
	}
}

// --- Fuzz-style / adversarial decode tests ---

func TestDecodeMalformedPayloads(t *testing.T) {
	schema := testSchema(t)
	cases := [][]byte{
		{},                          // empty
		{5},                        // count says 5 fields, nothing follows
		{1, 1},                     // id present, varint length missing
		{1, 1, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80}, // varint too long
		{1, 1, 200},                // length 200, way more than remaining
	}
	for i, c := range cases {
		if _, err := Decode(schema, c); err == nil {
			t.Errorf("case %d: Decode(%v) succeeded, want error", i, c)
		}
		if _, err := DecodeID(c); err == nil {
			t.Errorf("case %d: DecodeID(%v) succeeded, want error", i, c)
		}
	}
}

func TestUnwrapRandomGarbageNeverPanics(t *testing.T) {
	// Not a real fuzz test, but walks a range of malformed buffers to
	// make sure UnwrapPacket fails cleanly (error, not panic) instead of
	// e.g. slicing out of range on attacker-controlled length fields.
	seed := []byte{0xB2, 1, 0, 1, 0, 0xFF, 0xFF, 0xFF, 0xFF}
	for extra := 0; extra < 20; extra++ {
		buf := append(append([]byte{}, seed...), make([]byte, extra)...)
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("UnwrapPacket panicked on len=%d buffer: %v", len(buf), r)
				}
			}()
			_, _, _, _, _, _, _ = UnwrapPacket(buf)
		}()
	}
}

// --- Varint tests ---

func TestVarintRoundTrip(t *testing.T) {
	values := []uint64{0, 1, 127, 128, 300, 16384, 1 << 32, ^uint64(0)}
	for _, v := range values {
		buf := appendVarint(nil, v)
		got, n, err := readVarint(buf)
		if err != nil {
			t.Fatalf("readVarint(%d): %v", v, err)
		}
		if got != v {
			t.Fatalf("readVarint round trip: got %d, want %d", got, v)
		}
		if n != len(buf) {
			t.Fatalf("readVarint consumed %d bytes, want %d", n, len(buf))
		}
	}
}

func TestReadVarintTruncated(t *testing.T) {
	// A continuation byte with nothing after it.
	if _, _, err := readVarint([]byte{0x80}); err != ErrShortHeader {
		t.Fatalf("got err %v, want ErrShortHeader", err)
	}
}
