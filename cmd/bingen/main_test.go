package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleSource = `package pkgtest

//nanopack:schema id=3
type SendPacket struct {
	Mailbox []byte ` + "`bin:\"1\"`" + `
	Message []byte ` + "`bin:\"2\"`" + `
	Time    uint64 ` + "`bin:\"3\"`" + `
	Unused  string
}

type NotTagged struct {
	Foo string
}
`

func writeTempSource(t *testing.T, content string) string {
	t.Helper()

	dir := t.TempDir()
	path := filepath.Join(dir, "input.go")

	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing temp source: %v", err)
	}

	return path
}

func readGenerated(t *testing.T, path string) string {
	t.Helper()

	outPath := strings.TrimSuffix(path, ".go") + "_nanopack.go"

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("reading generated file: %v", err)
	}

	return string(data)
}

func TestGenerateProducesExpectedSymbols(t *testing.T) {
	path := writeTempSource(t, sampleSource)

	if err := run(path, nil); err != nil {
		t.Fatalf("run: %v", err)
	}

	out := readGenerated(t, path)

	for _, want := range []string{
		"SendPacketFieldMailbox uint8 = 1",
		"SendPacketFieldMessage uint8 = 2",
		"SendPacketFieldTime",
		"uint8 = 3",
		"func (p *SendPacket) MarshalBinID(e *nanopack.Encoder) error",
		"func (p *SendPacket) UnmarshalBinID(fields []nanopack.FieldID) error",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("generated output missing %q\n--- got ---\n%s", want, out)
		}
	}

	if strings.Contains(out, "NotTagged") {
		t.Errorf("generated output unexpectedly mentions NotTagged")
	}

	if strings.Contains(out, "Unused") {
		t.Errorf("generated output unexpectedly mentions Unused")
	}
}

func TestGenerateFilterByTypeName(t *testing.T) {
	path := writeTempSource(t, sampleSource+`

//nanopack:schema id=4
type OtherPacket struct {
	ID uint32 `+"`bin:\"1\"`"+`
}
`)

	if err := run(path, map[string]bool{"OtherPacket": true}); err != nil {
		t.Fatalf("run: %v", err)
	}

	out := readGenerated(t, path)

	if strings.Contains(out, "SendPacket") {
		t.Errorf("-type filter did not exclude SendPacket:\n%s", out)
	}

	if !strings.Contains(out, "OtherPacketFieldID") {
		t.Errorf("expected OtherPacketFieldID in output:\n%s", out)
	}
}

func TestDuplicateBinIDRejected(t *testing.T) {
	path := writeTempSource(t, `package pkgtest

//nanopack:schema id=1
type Bad struct {
	A []byte `+"`bin:\"1\"`"+`
	B []byte `+"`bin:\"1\"`"+`
}
`)

	if err := run(path, nil); err == nil {
		t.Fatal("expected error for duplicate bin id, got nil")
	}
}

func TestUnsupportedFieldTypeRejected(t *testing.T) {
	path := writeTempSource(t, `package pkgtest

//nanopack:schema id=1
type Bad struct {
	A map[string]int `+"`bin:\"1\"`"+`
}
`)

	if err := run(path, nil); err == nil {
		t.Fatal("expected error for unsupported field type, got nil")
	}
}

func TestNoTaggedTypesIsError(t *testing.T) {
	path := writeTempSource(t, `package pkgtest

type Plain struct {
	A string
}
`)

	if err := run(path, nil); err == nil {
		t.Fatal("expected error when no bin-tagged types exist, got nil")
	}
}

func TestGeneratedFileCreated(t *testing.T) {
	path := writeTempSource(t, sampleSource)

	if err := run(path, nil); err != nil {
		t.Fatalf("run: %v", err)
	}

	outPath := strings.TrimSuffix(path, ".go") + "_nanopack.go"

	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("generated file missing: %v", err)
	}
}

func TestGeneratedDoesNotContainImportsForUnusedPackages(t *testing.T) {
	path := writeTempSource(t, sampleSource)

	if err := run(path, nil); err != nil {
		t.Fatalf("run: %v", err)
	}

	out := readGenerated(t, path)

	if strings.Contains(out, "encoding/json") {
		t.Errorf("unexpected json import in generated output")
	}
}

// TestMultipleNumericFieldsGetSeparateBuffers is a regression guard for a
// data-corruption bug: an earlier generator handed every fixed-width
// numeric field the SAME shared `scratch` array. Because Encoder.AddID
// keeps the slice by reference and only concatenates at Bytes() time, the
// second numeric field's PutUintN overwrote the first field's bytes before
// they were serialized — silently corrupting any struct with two or more
// numeric fields on the wire.
//
// The fix gives each numeric field its own `var b<Field> [N]byte`. This
// test asserts, at the source level, that (a) there is no shared `scratch`
// buffer and (b) each numeric field declares a distinct backing array.
func TestMultipleNumericFieldsGetSeparateBuffers(t *testing.T) {
	src := `package pkgtest

//nanopack:schema id=5
type Multi struct {
	A uint64 ` + "`bin:\"1\"`" + `
	B uint32 ` + "`bin:\"2\"`" + `
	C uint16 ` + "`bin:\"3\"`" + `
}
`
	path := writeTempSource(t, src)
	if err := run(path, nil); err != nil {
		t.Fatalf("run: %v", err)
	}
	out := readGenerated(t, path)

	if strings.Contains(out, "scratch") {
		t.Errorf("generated marshaller still uses a shared 'scratch' buffer:\n%s", out)
	}
	for _, want := range []string{"var bA [8]byte", "var bB [4]byte", "var bC [2]byte"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected each numeric field to get its own buffer %q; got:\n%s", want, out)
		}
	}
	// The three distinct arrays must each be added by reference.
	for _, want := range []string{"e.AddID(MultiFieldA, bA[:])", "e.AddID(MultiFieldB, bB[:])", "e.AddID(MultiFieldC, bC[:])"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in generated output; got:\n%s", want, out)
		}
	}
}
