package nanopack

import "encoding/binary"

// Encoder builds a compact binary payload:
//
//	[fieldCount byte]
//	( [fieldID byte][varint length] ) * fieldCount
//	<raw field data, concatenated, in Add order>
//
// Reuse one Encoder across many packets via Reset() to avoid allocating
// per packet. The zero value is not usable for name-based Add/AddUint64;
// use NewEncoder. The ID-based methods (AddID, AddUint64ID, ...) work on
// the zero value, since they need no Schema.
type Encoder struct {
	schema *Schema
	ids    []uint8
	data   [][]byte
	bodyLn int
}

// NewEncoder creates an encoder bound to a schema, for use with the
// name-based Add/AddUint64/AddUint32 methods.
func NewEncoder(schema *Schema) *Encoder {
	return &Encoder{schema: schema}
}

// Add appends a field by name, looked up in the encoder's schema. data is
// kept by reference, not copied; do not mutate it before calling Bytes.
func (e *Encoder) Add(name string, data []byte) (*Encoder, error) {
	if e.schema == nil {
		return e, ErrUnknownField
	}
	id, ok := e.schema.idFor(name)
	if !ok {
		return e, ErrUnknownField
	}
	return e.AddID(id, data), nil
}

// AddID appends a field by its raw numeric ID, with no schema lookup and
// no field-name string anywhere in the call. Generated MarshalBinID code
// calls this: field IDs become Go consts, so the hot path never touches
// a string.
func (e *Encoder) AddID(id uint8, data []byte) *Encoder {
	e.ids = append(e.ids, id)
	e.data = append(e.data, data)
	e.bodyLn += len(data)
	return e
}

// AddUint64 appends a field as 8 raw big-endian bytes instead of ASCII
// digits.
//
// Note on allocation: the local [8]byte array escapes to the heap here
// because e.data keeps a reference to it after return, so this call does
// allocate. For a zero-allocation numeric hot path (e.g. building tens of
// thousands of packets per second on a microcontroller), use
// AddUint64Into with a caller-owned, reused scratch buffer instead.
func (e *Encoder) AddUint64(name string, v uint64) (*Encoder, error) {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], v)
	return e.Add(name, buf[:])
}

// AddUint32 is the 4-byte equivalent of AddUint64.
func (e *Encoder) AddUint32(name string, v uint32) (*Encoder, error) {
	var buf [4]byte
	binary.BigEndian.PutUint32(buf[:], v)
	return e.Add(name, buf[:])
}

// AddUint64Into writes v as 8 big-endian bytes into scratch[:8] and adds
// that slice as the field's data. scratch must have length >= 8. Give it
// a caller-owned buffer that outlives the call to Bytes (e.g. held
// alongside the Encoder) and this path never allocates.
func (e *Encoder) AddUint64Into(name string, v uint64, scratch []byte) (*Encoder, error) {
	if len(scratch) < 8 {
		return e, ErrShortBody
	}
	binary.BigEndian.PutUint64(scratch[:8], v)
	return e.Add(name, scratch[:8])
}

// AddUint32Into is the 4-byte equivalent of AddUint64Into.
func (e *Encoder) AddUint32Into(name string, v uint32, scratch []byte) (*Encoder, error) {
	if len(scratch) < 4 {
		return e, ErrShortBody
	}
	binary.BigEndian.PutUint32(scratch[:4], v)
	return e.Add(name, scratch[:4])
}

// AddUint64ID and AddUint32ID are the AddID equivalents of AddUint64Into /
// AddUint32Into: numeric fields addressed by raw ID, with no field-name
// string and no Schema needed. This is what generated MarshalBinID code
// calls.
func (e *Encoder) AddUint64ID(id uint8, v uint64, scratch []byte) (*Encoder, error) {
	if len(scratch) < 8 {
		return e, ErrShortBody
	}
	binary.BigEndian.PutUint64(scratch[:8], v)
	return e.AddID(id, scratch[:8]), nil
}

// AddUint32ID is the 4-byte equivalent of AddUint64ID.
func (e *Encoder) AddUint32ID(id uint8, v uint32, scratch []byte) (*Encoder, error) {
	if len(scratch) < 4 {
		return e, ErrShortBody
	}
	binary.BigEndian.PutUint32(scratch[:4], v)
	return e.AddID(id, scratch[:4]), nil
}

// NumFields reports how many fields have been added since the last Reset.
func (e *Encoder) NumFields() int { return len(e.ids) }

// Bytes serializes the header and body added so far into the final wire
// payload. It does not reset the encoder; call Reset explicitly before
// reuse.
func (e *Encoder) Bytes() ([]byte, error) {
	if len(e.ids) > 255 {
		return nil, ErrTooManyFields
	}

	// Worst case per field: 1 id byte + up to 5 varint bytes (a uint32
	// length never needs more than 5 varint bytes; lengths in this
	// package are always len(int) which fits uint32 in practice).
	headerEstimate := 1 + len(e.ids)*6
	out := make([]byte, 0, headerEstimate+e.bodyLn)

	out = append(out, byte(len(e.ids)))
	for i, id := range e.ids {
		out = append(out, id)
		out = appendVarint(out, uint64(len(e.data[i])))
	}
	for _, d := range e.data {
		out = append(out, d...)
	}
	return out, nil
}

// Reset clears the encoder for reuse, retaining the underlying slice
// capacity so repeated use across many packets does not reallocate in
// steady state.
func (e *Encoder) Reset() {
	e.ids = e.ids[:0]
	e.data = e.data[:0]
	e.bodyLn = 0
}
