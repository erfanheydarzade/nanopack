// Package sendpacket is a worked example of a nanopack packet type. The
// struct below is what you'd hand-write and tag; sendpacket_nanopack.go
// in this same directory is what `bingen -type=SendPacket sendpacket.go`
// generates from it. Both are checked in so you can compare them without
// needing to run the generator yourself.
package sendpacket

import "github.com/erfanheydarzade/nanopack"

// RelaySchema identifies this packet type on the wire (for WrapPacket's
// schemaID) and would be used if you preferred the name-based
// Encoder/Decode path instead of the generated ID-based one.
var RelaySchema = nanopack.MustSchema(3, "mailbox", "message", "time")

//nanopack:schema id=3
type SendPacket struct {
	Mailbox []byte `bin:"1"`
	Message []byte `bin:"2"`
	Time    uint64 `bin:"3"`
}
