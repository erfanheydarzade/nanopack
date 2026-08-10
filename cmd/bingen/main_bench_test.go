package main

import (
	"os"
	"path/filepath"
	"testing"
)

func BenchmarkGenerate(b *testing.B) {
	source := `package pkgtest

//nanopack:schema id=3
type SendPacket struct {
	Mailbox []byte ` + "`bin:\"1\"`" + `
	Message []byte ` + "`bin:\"2\"`" + `
	Time uint64 ` + "`bin:\"3\"`" + `
}
`

	dir := b.TempDir()
	path := filepath.Join(dir, "input.go")

	if err := os.WriteFile(path, []byte(source), 0644); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		if err := run(path, nil); err != nil {
			b.Fatal(err)
		}
	}
}
