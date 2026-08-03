package nanopack

// LEB128-style unsigned varint helpers. Used for field-length prefixes in
// the header, not for the field IDs themselves (those are always a
// single byte).

func appendVarint(buf []byte, v uint64) []byte {
	for v >= 0x80 {
		buf = append(buf, byte(v)|0x80)
		v >>= 7
	}
	return append(buf, byte(v))
}

func readVarint(b []byte) (value uint64, n int, err error) {
	var shift uint
	for i := 0; i < len(b); i++ {
		bt := b[i]
		// A varint encoding a length can never need more than 10 bytes
		// (10*7 = 70 bits of shift room for a 64-bit value); reject
		// anything longer as malformed rather than looping until the
		// buffer runs out.
		if i == 10 {
			return 0, 0, ErrBadVarint
		}
		value |= uint64(bt&0x7f) << shift
		if bt&0x80 == 0 {
			return value, i + 1, nil
		}
		shift += 7
	}
	return 0, 0, ErrShortHeader
}
