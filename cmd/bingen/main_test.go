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