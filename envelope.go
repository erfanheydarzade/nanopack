package nanopack

import "encoding/binary"

// Packet envelope: magic byte + major.minor version + schema ID + flags +
// length + CRC16, wrapped around an Encoder.Bytes() body. Optional —
// callers on a reliable, already-framed transport (a single HTTP body, a
// length-prefixed TCP stream) can skip this and call Encoder/Decode
// directly. Callers on UART/BLE/WiFi get resync-after-corruption and the
// ability to read multiple packets back-to-back off one buffer.

const (
	// PacketMagic marks the start of a framed packet, so a receiver that
	// loses byte alignment (common on UART/BLE) can scan forward for
	// this byte and resynchronize instead of having to parse a whole
	// header to discover it was garbage.
	PacketMagic byte = 0xB2

	// ProtocolVersionMajor bumps on a breaking wire-format change; a
	// receiver on a different Major should refuse to parse.
	// ProtocolVersionMinor bumps on an additive, backward-compatible
	// change (new optional field, new flag bit); a receiver can accept
	// any Minor at its Major.
	ProtocolVersionMajor byte = 1
	ProtocolVersionMinor byte = 0
)

// envelopeFixedLen is magic(1) + major(1) + minor(1) + schemaID(1) +
// flags(1) + length(4) — everything before the body.
const envelopeFixedLen = 9

// WrapPacket frames a body (typically Encoder.Bytes()) as:
//
//	[magic 0xB2][major][minor][schemaID][flags][length uint32 BE][body...][crc16 lo][crc16 hi]
//
// schemaID should be the Schema.ID of whatever Schema produced body, so a
// receiver holding multiple Schemas can dispatch on that one byte with a
// plain switch, no lookup and no reflection. flags is caller-defined
// (e.g. bit 0 = "compressed", bit 1 = "encrypted"); pass 0 if unused.
func WrapPacket(schemaID byte, body []byte, flags byte) []byte {
	out := make([]byte, 0, envelopeFixedLen+len(body)+2)
	out = append(out, PacketMagic, ProtocolVersionMajor, ProtocolVersionMinor, schemaID, flags)
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(body)))
	out = append(out, lenBuf[:]...)
	out = append(out, body...)
	crc := crc16CCITT(out)
	out = append(out, byte(crc), byte(crc>>8))
	return out
}

// UnwrapPacket validates and strips the envelope from the front of buf,
// returning the version, schema ID, flags, inner body, and how many
// bytes of buf the packet consumed (so a stream reader can slice
// buf[n:] to read the next packet). buf only needs to contain *at
// least* one full packet, not exactly one; trailing bytes are left for
// the caller.
//
// The returned body aliases buf; copy it if you need it to outlive the
// buffer (e.g. before reusing buf for the next read).
func UnwrapPacket(buf []byte) (major, minor, schemaID, flags byte, body []byte, n int, err error) {
	if len(buf) < envelopeFixedLen+2 {
		return 0, 0, 0, 0, nil, 0, ErrShortHeader
	}
	if buf[0] != PacketMagic {
		return 0, 0, 0, 0, nil, 0, ErrBadMagic
	}
	major, minor, schemaID, flags = buf[1], buf[2], buf[3], buf[4]
	if major != ProtocolVersionMajor {
		return 0, 0, 0, 0, nil, 0, ErrUnsupportedVersion
	}

	length := binary.BigEndian.Uint32(buf[5:9])
	if length > MaxPacketLen {
		return 0, 0, 0, 0, nil, 0, ErrPacketTooLarge
	}
	total := envelopeFixedLen + int(length) + 2
	if total > len(buf) {
		return 0, 0, 0, 0, nil, 0, ErrIncompletePacket
	}

	framed := buf[:total]
	payload := framed[:total-2]
	wantCRC := uint16(framed[total-2]) | uint16(framed[total-1])<<8
	if crc16CCITT(payload) != wantCRC {
		return 0, 0, 0, 0, nil, 0, ErrBadCRC
	}

	return major, minor, schemaID, flags, framed[envelopeFixedLen : total-2], total, nil
}

// crc16CCITT computes CRC-16/CCITT-FALSE (poly 0x1021, init 0xFFFF) —
// cheap enough for a microcontroller and standard enough that most
// UART/BLE stacks already have a hardware or library implementation to
// cross-check against.
func crc16CCITT(data []byte) uint16 {
	var crc uint16 = 0xFFFF
	for _, b := range data {
		crc ^= uint16(b) << 8
		for i := 0; i < 8; i++ {
			if crc&0x8000 != 0 {
				crc = (crc << 1) ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}
