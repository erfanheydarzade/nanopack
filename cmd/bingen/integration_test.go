package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestGeneratedCodeCompilesAndRoundTrips is an end-to-end check that the
// code bingen emits for every supported field type actually compiles and
// preserves values through a marshal/unmarshal round-trip — not just that
// the output contains the right identifiers (that's covered elsewhere).
//
// It builds a throwaway module in a temp dir that `replace`s nanopack back
// to this checkout, drops a tagged struct using all supported types, runs
// bingen over it via the same generateForFile entry point the CLI uses,
// then `go run`s a tiny main that round-trips a value and prints the
// result. If the generated code is malformed, the compile fails and this
// test catches it.
func TestGeneratedCodeCompilesAndRoundTrips(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping generate+compile round-trip in -short mode")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not on PATH")
	}

	// Locate this repo's root (two levels up from cmd/bingen) so the
	// throwaway module can `replace` the nanopack import back to it.
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolving repo root: %v", err)
	}
	// go.mod `replace` directives want forward slashes even on Windows.
	replacePath := filepath.ToSlash(repoRoot)

	dir := t.TempDir()

	// A struct covering every type bingen supports.
	src := `package roundtrip

//nanopack:schema id=9
type AllTypes struct {
	Blob []byte ` + "`bin:\"1\"`" + `
	Text string ` + "`bin:\"2\"`" + `
	U64  uint64 ` + "`bin:\"3\"`" + `
	U32  uint32 ` + "`bin:\"4\"`" + `
	U16  uint16 ` + "`bin:\"5\"`" + `
	U8   uint8  ` + "`bin:\"6\"`" + `
	B    byte   ` + "`bin:\"7\"`" + `
}
`
	srcPath := filepath.Join(dir, "types.go")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("writing source: %v", err)
	}

	// Generate types_nanopack.go next to it, via the real generator path.
	if _, err := generateForFile(srcPath, nil, true); err != nil {
		t.Fatalf("generateForFile: %v", err)
	}

	mainSrc := `package roundtrip

import (
	"fmt"

	"github.com/erfanheydarzade/nanopack"
)

func Run() string {
	in := &AllTypes{
		Blob: []byte{0xDE, 0xAD},
		Text: "hello",
		U64:  1 << 40,
		U32:  70000,
		U16:  600,
		U8:   7,
		B:    9,
	}
	body, err := nanopack.MarshalFastID(in)
	if err != nil {
		return "marshal error: " + err.Error()
	}
	var out AllTypes
	if err := nanopack.UnmarshalFastID(body, &out); err != nil {
		return "unmarshal error: " + err.Error()
	}
	return fmt.Sprintf("%x|%s|%d|%d|%d|%d|%d",
		out.Blob, out.Text, out.U64, out.U32, out.U16, out.U8, out.B)
}
`
	if err := os.WriteFile(filepath.Join(dir, "run.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatalf("writing run.go: %v", err)
	}

	entry := `package main

import (
	"fmt"

	"roundtrip"
)

func main() { fmt.Print(roundtrip.Run()) }
`
	mainDir := filepath.Join(dir, "cmd", "rt")
	if err := os.MkdirAll(mainDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(mainDir, "main.go"), []byte(entry), 0o644); err != nil {
		t.Fatalf("writing main.go: %v", err)
	}

	goMod := "module roundtrip\n\ngo 1.21\n\nrequire github.com/erfanheydarzade/nanopack v0.0.0\n\nreplace github.com/erfanheydarzade/nanopack => " + replacePath + "\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatalf("writing go.mod: %v", err)
	}

	runCmd := func(name string, args ...string) string {
		cmd := exec.Command(name, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %s failed: %v\n%s", name, strings.Join(args, " "), err, out)
		}
		return string(out)
	}

	runCmd("go", "mod", "tidy")
	got := strings.TrimSpace(runCmd("go", "run", "./cmd/rt"))

	const want = "dead|hello|1099511627776|70000|600|7|9"
	if got != want {
		t.Fatalf("round-trip through generated code:\n got: %q\nwant: %q", got, want)
	}
}
