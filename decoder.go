package nanopack

// FieldID is a decoded field kept as its raw numeric ID, with no schema
// lookup and no name string. Generated UnmarshalBinID code switches on
// these IDs directly; they match the Go consts the generator emits.
//
// Data aliases the payload passed to DecodeID/UnmarshalID: it is not
// copied. Copy it yourself if you need to retain it beyond the payload's
// lifetime (e.g. if the payload buffer will be reused for the next
// packet).
type FieldID struct {
	ID   uint8
	Data []byte
}

// Field is a decoded field, resolved back to its name via a Schema.
// Data aliases the input payload; see the note on FieldID.Data.
type Field struct {
	Name string
	Data []byte
}

type hdrEntry struct {
	id  uint8
	len int
}

// parseHeader reads the [count][id,varint-length]* header shared by both
// wire formats and returns the parsed entries plus the offset where the
// field bodies begin.
func parseHeader(payload []byte) (entries []hdrEntry, bodyStart int, err error) {
	if len(payload) < 1 {
		return nil, 0, ErrShortHeader
	}
	count := int(payload[0])
	pos := 1

	entries = make([]hdrEntry, 0, count)
	for i := 0; i < count; i++ {
		if pos >= len(payload) {
			return nil, 0, ErrShortHeader
		}
		id := payload[pos]
		pos++
		length, n, err := readVarint(payload[pos:])
		if err != nil {
			return nil, 0, err
		}
		pos += n
		// A field can never legitimately be longer than the remaining
		// payload; reject absurd lengths here rather than risk an
		// int overflow/truncation on 32-bit platforms further down.
		if length > uint64(len(payload)) {
			return nil, 0, ErrShortBody
		}
		entries = append(entries, hdrEntry{id: id, len: int(length)})
	}
	return entries, pos, nil
}

// DecodeID parses a nanopack payload into raw (ID, Data) pairs without
// needing a Schema at all. This is the fastest decode path and what
// generated UnmarshalBinID code uses.
func DecodeID(payload []byte) ([]FieldID, error) {
	entries, offset, err := parseHeader(payload)
	if err != nil {
		return nil, err
	}

	fields := make([]FieldID, 0, len(entries))
	for _, ent := range entries {
		if ent.len < 0 || offset+ent.len > len(payload) {
			return nil, ErrShortBody
		}
		fields = append(fields, FieldID{ID: ent.id, Data: payload[offset : offset+ent.len]})
		offset += ent.len
	}
	if offset != len(payload) {
		return nil, ErrShortBody
	}
	return fields, nil
}

// Decode parses a nanopack payload into an ordered slice of Field, using
// schema to resolve each field's numeric ID back to its name.
func Decode(schema *Schema, payload []byte) ([]Field, error) {
	entries, offset, err := parseHeader(payload)
	if err != nil {
		return nil, err
	}

	fields := make([]Field, 0, len(entries))
	for _, ent := range entries {
		if ent.len < 0 || offset+ent.len > len(payload) {
			return nil, ErrShortBody
		}
		name, ok := schema.nameFor(ent.id)
		if !ok {
			return nil, ErrFieldIDNotFound
		}
		fields = append(fields, Field{Name: name, Data: payload[offset : offset+ent.len]})
		offset += ent.len
	}
	if offset != len(payload) {
		return nil, ErrShortBody
	}
	return fields, nil
}
