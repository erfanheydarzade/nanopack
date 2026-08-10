package nanopack

import (
	"bytes"
	"testing"
)

// TestEncoderBytesTooManyFields covers the encoder-level guard (distinct
// from the schema-level one): 256 added fields must be refused at Bytes().
func TestEncoderBytesTooManyFields(t *testing.T) {
	enc := &Encoder{}
	for i := 0; i < 256; i++ {
		enc.AddID(uint8(i%255+1), []byte{0x01})
	}
	if _, err := enc.Bytes(); err != ErrTooManyFields {
		t.Fatalf("got %v, want ErrTooManyFields", err)
	}
}

// TestExactly255FieldsOK is the boundary just under the limit.
func TestExactly255FieldsOK(t *testing.T) {
	enc := &Encoder{}
	for i := 0; i < 255; i++ {
		enc.AddID(uint8(i+1), []byte{0x01})
	}
	if _, err := enc.Bytes(); err != nil {
		t.Fatalf("255 fields should encode fine, got %v", err)
	}
}

// TestIDAndNameEncodingEquivalent proves the two encode paths are wire
// identical: name lookups resolve to exactly the IDs the schema assigns.
func TestIDAndNameEncodingEquivalent(t *testing.T) {
	schema := MustSchema(3, "mailbox", "message", "time")

	byName := NewEncoder(schema)
	if _, err := byName.Add("mailbox", []byte("A1")); err != nil {
		t.Fatal(err)
	}
	if _, err := byName.Add("message", []byte("hi")); err != nil {
		t.Fatal(err)
	}
	nameBytes, err := byName.Bytes()
	if err != nil {
		t.Fatal(err)
	}

	byID := &Encoder{}
	byID.AddID(1, []byte("A1")) // mailbox is field 1 in the schema order
	byID.AddID(2, []byte("hi")) // message is field 2
	idBytes, err := byID.Bytes()
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(nameBytes, idBytes) {
		t.Fatalf("name-based %x != id-based %x", nameBytes, idBytes)
	}
}

// TestEnvelopeFlagsRoundTrip checks flags survive framing for a spread of
// bit patterns, including the high bit and all-ones.
func TestEnvelopeFlagsRoundTrip(t *testing.T) {
	for _, flags := range []byte{0x00, 0x01, 0x02, 0x80, 0xFF} {
		framed := WrapPacket(42, []byte("body"), flags)
		_, _, _, gotFlags, _, _, err := UnwrapPacket(framed)
		if err != nil {
			t.Fatalf("flags=%#x: %v", flags, err)
		}
		if gotFlags != flags {
			t.Fatalf("flags=%#x round-tripped to %#x", flags, gotFlags)
		}
	}
}

// TestUnwrapMultiPacketWithTrailingPartial reads two complete packets off
// one buffer, then confirms a trailing partial third packet is reported as
// incomplete rather than misparsed or panicking.
func TestUnwrapMultiPacketWithTrailingPartial(t *testing.T) {
	p1 := WrapPacket(1, []byte("first"), 0)
	p2 := WrapPacket(2, []byte("second"), 0)
	partial := WrapPacket(3, []byte("third"), 0)
	partial = partial[:len(partial)-2] // chop the CRC -> incomplete

	buf := append(append(append([]byte{}, p1...), p2...), partial...)

	_, _, s1, _, b1, n1, err := UnwrapPacket(buf)
	if err != nil || s1 != 1 || string(b1) != "first" {
		t.Fatalf("packet 1: schema=%d body=%q err=%v", s1, b1, err)
	}
	_, _, s2, _, b2, n2, err := UnwrapPacket(buf[n1:])
	if err != nil || s2 != 2 || string(b2) != "second" {
		t.Fatalf("packet 2: schema=%d body=%q err=%v", s2, b2, err)
	}
	if _, _, _, _, _, _, err := UnwrapPacket(buf[n1+n2:]); err != ErrIncompletePacket {
		t.Fatalf("trailing partial: got %v, want ErrIncompletePacket", err)
	}
}

// TestMaxPacketLenBoundary checks the exact accept/reject edge of the
// anti-DoS length cap.
func TestMaxPacketLenBoundary(t *testing.T) {
	orig := MaxPacketLen
	MaxPacketLen = 16
	defer func() { MaxPacketLen = orig }()

	atLimit := WrapPacket(1, make([]byte, 16), 0)
	if _, _, _, _, _, _, err := UnwrapPacket(atLimit); err != nil {
		t.Fatalf("body exactly at MaxPacketLen should decode, got %v", err)
	}
	over := WrapPacket(1, make([]byte, 17), 0)
	if _, _, _, _, _, _, err := UnwrapPacket(over); err != ErrPacketTooLarge {
		t.Fatalf("body one over MaxPacketLen: got %v, want ErrPacketTooLarge", err)
	}
}

// TestEncoderReuseNoBleed makes sure Reset() fully clears prior state so a
// reused Encoder can't leak a previous packet's fields into the next one.
func TestEncoderReuseNoBleed(t *testing.T) {
	schema := MustSchema(1, "a", "b")
	enc := NewEncoder(schema)
	if _, err := enc.Add("a", []byte("first-a")); err != nil {
		t.Fatal(err)
	}
	if _, err := enc.Add("b", []byte("first-b")); err != nil {
		t.Fatal(err)
	}
	if _, err := enc.Bytes(); err != nil {
		t.Fatal(err)
	}

	enc.Reset()
	if _, err := enc.Add("a", []byte("second-a")); err != nil {
		t.Fatal(err)
	}
	payload, err := enc.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	fields, err := Decode(schema, payload)
	if err != nil {
		t.Fatal(err)
	}
	if len(fields) != 1 || fields[0].Name != "a" || string(fields[0].Data) != "second-a" {
		t.Fatalf("Reset() bled prior state through: %+v", fields)
	}
}
