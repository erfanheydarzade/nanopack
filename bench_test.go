package nanopack

import (
	"encoding/binary"
	"testing"
)

// benchPacket is a hand-written stand-in for what bingen generates, so the
// benchmarks below exercise the same reflection-free code path a generated
// type would, without depending on the generator at benchmark time.
type benchPacket struct {
	Mailbox []byte
	Message []byte
	Time    uint64
}

const (
	benchFieldMailbox uint8 = 1
	benchFieldMessage uint8 = 2
	benchFieldTime    uint8 = 3
)

func (p *benchPacket) MarshalBinID(e *Encoder) error {
	var scratch [8]byte
	e.AddID(benchFieldMailbox, p.Mailbox)
	e.AddID(benchFieldMessage, p.Message)
	_, err := e.AddUint64ID(benchFieldTime, p.Time, scratch[:])
	return err
}

func (p *benchPacket) UnmarshalBinID(fields []FieldID) error {
	for _, f := range fields {
		switch f.ID {
		case benchFieldMailbox:
			p.Mailbox = f.Data
		case benchFieldMessage:
			p.Message = f.Data
		case benchFieldTime:
			if len(f.Data) != 8 {
				return ErrShortBody
			}
			p.Time = binary.BigEndian.Uint64(f.Data)
		}
	}
	return nil
}

func BenchmarkMarshalFastID(b *testing.B) {
	pkt := &benchPacket{Mailbox: []byte("A1"), Message: []byte("hello wire"), Time: 1234567890}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := MarshalFastID(pkt); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkEncoderReuse is the steady-state embedded hot path: one Encoder
// reused via Reset() with numeric fields written into a caller-owned
// scratch buffer. The Encoder's internal id/data slices are reused across
// iterations; only the final Bytes() output slice is allocated per packet.
func BenchmarkEncoderReuse(b *testing.B) {
	enc := &Encoder{}
	var scratch [8]byte
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		enc.Reset()
		enc.AddID(benchFieldMailbox, []byte("A1"))
		enc.AddID(benchFieldMessage, []byte("hello wire"))
		if _, err := enc.AddUint64ID(benchFieldTime, 1234567890, scratch[:]); err != nil {
			b.Fatal(err)
		}
		if _, err := enc.Bytes(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkUnmarshalFastID(b *testing.B) {
	pkt := &benchPacket{Mailbox: []byte("A1"), Message: []byte("hello wire"), Time: 1234567890}
	payload, err := MarshalFastID(pkt)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var got benchPacket
		if err := UnmarshalFastID(payload, &got); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkWrapUnwrap(b *testing.B) {
	body := []byte("hello wire, a representative small packet body")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		framed := WrapPacket(3, body, 0)
		if _, _, _, _, _, _, err := UnwrapPacket(framed); err != nil {
			b.Fatal(err)
		}
	}
}
