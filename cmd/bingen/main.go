// Command bingen generates reflection-free MarshalBinID/UnmarshalBinID
// methods for structs tagged for the nanopack wire format.
//
// Given a struct like:
//
//	//nanopack:schema id=3
//	type SendPacket struct {
//	    Mailbox []byte `bin:"1"`
//	    Message []byte `bin:"2"`
//	    Time    uint64 `bin:"3"`
//	}
//
// bingen emits, in a sibling file named <source>_nanopack.go:
//
//   - a package-level const for each field ID (SendPacketFieldMailbox = 1, ...)
//   - func (p *SendPacket) MarshalBinID(e *nanopack.Encoder) error
//   - func (p *SendPacket) UnmarshalBinID(fields []nanopack.FieldID) error
//
// Supported field types: []byte, string, uint64, uint32, uint16, uint8/byte.
// Add more by extending fieldCodec below.
//
// Usage:
//
//	//go:generate go run github.com/erfanheydarzade/nanopack/cmd/bingen
//	bingen                    // scan the whole project from cwd, generate for every tagged struct found
//	bingen ./...              // same, explicit
//	bingen ./internal/proto   // scan just one directory tree
//	bingen -type=SendPacket input.go   // single-file mode, unchanged
//	bingen version            // print bingen's build info and exit
//
// With no arguments (or "./..."), bingen walks the project recursively,
// skipping hidden directories, "vendor", and previously generated
// "*_nanopack.go" files, and generates a sibling "<source>_nanopack.go"
// for every source file that has at least one `bin:"N"` tagged struct.
// Files with no tagged structs are silently skipped in this mode. Passing
// one or more explicit file paths keeps the original single-file
// behavior, including erroring if that file has no tagged structs.
//
// bingen does not walk imports or build the full package graph; it reads
// each file's own AST, so it stays fast and has no dependency on
// golang.org/x/tools.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	"github.com/erfanheydarzade/nanopack/internal/buildinfo"
)

func main() {
	// `bingen version` (or -version/--version/-v) prints the generator's
	// build info and exits, so a checked-in generated file can be traced
	// back to the exact bingen build that produced it. Handled before flag
	// parsing, and only when it's the sole argument, so it never shadows a
	// real path argument.
	if len(os.Args) == 2 {
		switch os.Args[1] {
		case "version", "-version", "--version", "-v":
			fmt.Println("bingen " + buildinfo.String())
			return
		}
	}

	var typeList string
	flag.StringVar(&typeList, "type", "", "comma-separated list of struct type names to generate for (default: all tagged types found)")
	flag.Parse()

	var wantTypes map[string]bool
	if typeList != "" {
		wantTypes = make(map[string]bool)
		for _, t := range strings.Split(typeList, ",") {
			wantTypes[strings.TrimSpace(t)] = true
		}
	}

	args := flag.Args()
	if len(args) == 0 {
		args = []string{"."}
	}

	// Explicit single file: preserve the original strict behavior (error
	// if it has no tagged structs).
	if len(args) == 1 {
		if info, err := os.Stat(args[0]); err == nil && !info.IsDir() {
			if err := run(args[0], wantTypes); err != nil {
				log.Fatalf("bingen: %v", err)
			}
			return
		}
	}

	// One or more directories (or "./..."): walk each tree and generate
	// for every tagged file found, skipping untagged files quietly.
	var files []string
	for _, arg := range args {
		root := strings.TrimSuffix(arg, "/...")
		if root == "" {
			root = "."
		}
		found, err := discoverGoFiles(root)
		if err != nil {
			log.Fatalf("bingen: %v", err)
		}
		files = append(files, found...)
	}

	written := 0
	totalTypes := 0
	for _, f := range files {
		n, err := generateForFile(f, wantTypes, false)
		if err != nil {
			log.Fatalf("bingen: %v", err)
		}
		if n > 0 {
			written++
			totalTypes += n
		}
	}
	fmt.Fprintf(os.Stderr, "bingen: generated %d file(s), %d type(s) total\n", written, totalTypes)
}

// discoverGoFiles walks root looking for candidate source files: it skips
// hidden directories (leading "."), "vendor" and "node_modules" trees,
// and any file that is itself a test file or previously generated output
// (so re-running bingen never tries to parse its own output as input).
func discoverGoFiles(root string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if name != "." && (strings.HasPrefix(name, ".") || name == "vendor" || name == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		if strings.HasSuffix(path, "_test.go") || strings.HasSuffix(path, "_nanopack.go") {
			return nil
		}
		out = append(out, path)
		return nil
	})
	return out, err
}

type field struct {
	GoName string
	ID     uint8
	Type   string // one of the supported type strings
}

type target struct {
	Name   string
	Fields []field
}

// run generates <srcPath>_nanopack.go for a single explicitly named file,
// and errors out if it has no `bin:"N"` tagged structs. Kept as a thin
// wrapper around generateForFile for backward compatibility (tests call
// this directly).
func run(srcPath string, wantTypes map[string]bool) error {
	_, err := generateForFile(srcPath, wantTypes, true)
	return err
}

// generateForFile parses srcPath, extracts any bin-tagged struct targets,
// and writes the generated sibling file if there's at least one target.
// It returns the number of types generated. If errorIfEmpty is false, a
// file with no tagged structs is skipped quietly (returns 0, nil) instead
// of erroring — used when walking a whole project, where most files
// won't have any tagged structs.
func generateForFile(srcPath string, wantTypes map[string]bool, errorIfEmpty bool) (int, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, srcPath, nil, parser.ParseComments)
	if err != nil {
		return 0, fmt.Errorf("parsing %s: %w", srcPath, err)
	}

	var targets []target
	ast.Inspect(f, func(n ast.Node) bool {
		gd, ok := n.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			return true
		}
		for _, spec := range gd.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok {
				continue
			}
			st, ok := ts.Type.(*ast.StructType)
			if !ok {
				continue
			}
			name := ts.Name.Name
			if wantTypes != nil && !wantTypes[name] {
				continue
			}
			tg, ok, terr := extractTarget(name, st)
			if terr != nil {
				err = terr
				return false
			}
			if ok {
				targets = append(targets, tg)
			}
		}
		return true
	})
	if err != nil {
		return 0, err
	}
	if len(targets) == 0 {
		if !errorIfEmpty {
			return 0, nil
		}
		if wantTypes != nil {
			return 0, fmt.Errorf("no matching tagged struct types found in %s (looked for: %v)", srcPath, wantTypes)
		}
		return 0, fmt.Errorf("no `bin:\"N\"` tagged struct types found in %s", srcPath)
	}

	pkgName := f.Name.Name
	out, err := generate(pkgName, nanopackImportPath, targets)
	if err != nil {
		return 0, err
	}

	dir := filepath.Dir(srcPath)
	base := strings.TrimSuffix(filepath.Base(srcPath), ".go")
	outPath := filepath.Join(dir, base+"_nanopack.go")
	if err := os.WriteFile(outPath, out, 0o644); err != nil {
		return 0, fmt.Errorf("writing %s: %w", outPath, err)
	}
	fmt.Fprintf(os.Stderr, "bingen: wrote %s (%d type(s))\n", outPath, len(targets))
	return len(targets), nil
}

// nanopackImportPath is the published import path of the nanopack
// library itself. Generated code always imports this path so it can
// call into nanopack.Encoder / nanopack.FieldID / nanopack.ErrShortBody,
// regardless of what module the *calling* project (the one running
// bingen) happens to be named.
//
// This must never be derived from the caller's own go.mod — doing that
// was the bug that caused "import cycle not allowed" / "undefined:
// nanopack" errors when bingen ran inside a project whose own module
// path got mistakenly used as the import for the generated file.
const nanopackImportPath = "github.com/erfanheydarzade/nanopack"

// extractTarget pulls the bin:"N" tagged fields out of a struct type. A
// struct with no bin-tagged fields is not a target and ok is returned
// false with no error, so unrelated structs in the same file are quietly
// skipped.
func extractTarget(name string, st *ast.StructType) (tg target, ok bool, err error) {
	tg.Name = name
	seenIDs := make(map[uint8]string)

	for _, f := range st.Fields.List {
		if f.Tag == nil {
			continue
		}
		tagVal, terr := strconv.Unquote(f.Tag.Value)
		if terr != nil {
			continue
		}
		structTag := reflect.StructTag(tagVal)
		binTag, present := structTag.Lookup("bin")
		if !present {
			continue
		}
		id64, perr := strconv.ParseUint(binTag, 10, 8)
		if perr != nil {
			return tg, false, fmt.Errorf("%s: invalid bin tag %q: %w", name, binTag, perr)
		}
		id := uint8(id64)
		if id == 0 {
			return tg, false, fmt.Errorf("%s: bin tag 0 is reserved (IDs start at 1)", name)
		}
		if prev, dup := seenIDs[id]; dup {
			return tg, false, fmt.Errorf("%s: bin id %d used by both %s and field(s) below", name, id, prev)
		}
		seenIDs[id] = ""

		if len(f.Names) == 0 {
			return tg, false, fmt.Errorf("%s: embedded fields are not supported with bin tags", name)
		}

		typeStr, terr := typeString(f.Type)
		if terr != nil {
			return tg, false, fmt.Errorf("%s.%s: %w", name, f.Names[0].Name, terr)
		}

		for _, n := range f.Names {
			tg.Fields = append(tg.Fields, field{GoName: n.Name, ID: id, Type: typeStr})
		}
	}

	return tg, len(tg.Fields) > 0, nil
}

// typeString maps a supported Go field type to the internal codec key
// used by the generate templates.
func typeString(expr ast.Expr) (string, error) {
	switch t := expr.(type) {
	case *ast.Ident:
		switch t.Name {
		case "string", "uint64", "uint32", "uint16", "uint8", "byte":
			return t.Name, nil
		}
	case *ast.ArrayType:
		if t.Len == nil {
			if id, ok := t.Elt.(*ast.Ident); ok && (id.Name == "byte" || id.Name == "uint8") {
				return "[]byte", nil
			}
		}
	}
	return "", fmt.Errorf("unsupported field type for bingen (supported: []byte, string, uint64, uint32, uint16, uint8/byte)")
}

func generate(pkgName, modulePath string, targets []target) ([]byte, error) {
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "// Code generated by bingen. DO NOT EDIT.\n\n")
	fmt.Fprintf(&buf, "package %s\n\n", pkgName)

	if needsBinaryImport(targets) {
		fmt.Fprintf(&buf, "import (\n\t\"encoding/binary\"\n\n\t%q\n)\n\n", modulePath)
	} else {
		fmt.Fprintf(&buf, "import (\n\t%q\n)\n\n", modulePath)
	}

	for _, tg := range targets {
		writeTarget(&buf, tg)
	}

	formatted, err := format.Source(buf.Bytes())
	if err != nil {
		// Emit the unformatted source alongside the error so a bug in
		// the generator is still debuggable instead of only reporting
		// "invalid AST" with no visibility into what was produced.
		return buf.Bytes(), fmt.Errorf("formatting generated code: %w", err)
	}
	return formatted, nil
}

// needsBinaryImport reports whether any target has a fixed-width numeric
// field, which is the only case generated code calls into
// encoding/binary. Generating an unconditional import would fail to
// compile for structs that only use []byte/string/uint8 fields.
func needsBinaryImport(targets []target) bool {
	for _, tg := range targets {
		for _, f := range tg.Fields {
			switch f.Type {
			case "uint64", "uint32", "uint16":
				return true
			}
		}
	}
	return false
}

func writeTarget(buf *bytes.Buffer, tg target) {
	fmt.Fprintf(buf, "// Field ID constants for %s, matching its `bin:\"N\"` struct tags.\n", tg.Name)
	fmt.Fprintf(buf, "const (\n")
	for _, f := range tg.Fields {
		fmt.Fprintf(buf, "\t%sField%s uint8 = %d\n", tg.Name, f.GoName, f.ID)
	}
	fmt.Fprintf(buf, ")\n\n")

	// MarshalBinID. Each fixed-width numeric field gets its OWN scratch
	// array, never a shared one. The Encoder stores whatever slice we hand
	// it by reference and only concatenates the bodies at Bytes() time, so
	// a single shared buffer would let a later numeric field overwrite an
	// earlier field's bytes before they were ever serialized. Distinct
	// per-field arrays make that aliasing impossible.
	fmt.Fprintf(buf, "// MarshalBinID implements nanopack.BinMarshalerID.\n")
	fmt.Fprintf(buf, "func (p *%s) MarshalBinID(e *nanopack.Encoder) error {\n", tg.Name)
	for _, f := range tg.Fields {
		switch f.Type {
		case "[]byte":
			fmt.Fprintf(buf, "\te.AddID(%sField%s, p.%s)\n", tg.Name, f.GoName, f.GoName)
		case "string":
			fmt.Fprintf(buf, "\te.AddID(%sField%s, []byte(p.%s))\n", tg.Name, f.GoName, f.GoName)
		case "uint64":
			fmt.Fprintf(buf, "\tvar b%s [8]byte\n\tbinary.BigEndian.PutUint64(b%s[:], p.%s)\n\te.AddID(%sField%s, b%s[:])\n",
				f.GoName, f.GoName, f.GoName, tg.Name, f.GoName, f.GoName)
		case "uint32":
			fmt.Fprintf(buf, "\tvar b%s [4]byte\n\tbinary.BigEndian.PutUint32(b%s[:], p.%s)\n\te.AddID(%sField%s, b%s[:])\n",
				f.GoName, f.GoName, f.GoName, tg.Name, f.GoName, f.GoName)
		case "uint16":
			fmt.Fprintf(buf, "\tvar b%s [2]byte\n\tbinary.BigEndian.PutUint16(b%s[:], p.%s)\n\te.AddID(%sField%s, b%s[:])\n",
				f.GoName, f.GoName, f.GoName, tg.Name, f.GoName, f.GoName)
		case "uint8", "byte":
			fmt.Fprintf(buf, "\te.AddID(%sField%s, []byte{p.%s})\n", tg.Name, f.GoName, f.GoName)
		}
	}
	fmt.Fprintf(buf, "\treturn nil\n}\n\n")

	// UnmarshalBinID
	fmt.Fprintf(buf, "// UnmarshalBinID implements nanopack.BinUnmarshalerID.\n")
	fmt.Fprintf(buf, "func (p *%s) UnmarshalBinID(fields []nanopack.FieldID) error {\n", tg.Name)
	fmt.Fprintf(buf, "\tfor _, f := range fields {\n\t\tswitch f.ID {\n")
	for _, f := range tg.Fields {
		fmt.Fprintf(buf, "\t\tcase %sField%s:\n", tg.Name, f.GoName)
		switch f.Type {
		case "[]byte":
			fmt.Fprintf(buf, "\t\t\tp.%s = f.Data\n", f.GoName)
		case "string":
			fmt.Fprintf(buf, "\t\t\tp.%s = string(f.Data)\n", f.GoName)
		case "uint64":
			fmt.Fprintf(buf, "\t\t\tif len(f.Data) != 8 {\n\t\t\t\treturn nanopack.ErrShortBody\n\t\t\t}\n\t\t\tp.%s = binary.BigEndian.Uint64(f.Data)\n", f.GoName)
		case "uint32":
			fmt.Fprintf(buf, "\t\t\tif len(f.Data) != 4 {\n\t\t\t\treturn nanopack.ErrShortBody\n\t\t\t}\n\t\t\tp.%s = binary.BigEndian.Uint32(f.Data)\n", f.GoName)
		case "uint16":
			fmt.Fprintf(buf, "\t\t\tif len(f.Data) != 2 {\n\t\t\t\treturn nanopack.ErrShortBody\n\t\t\t}\n\t\t\tp.%s = binary.BigEndian.Uint16(f.Data)\n", f.GoName)
		case "uint8", "byte":
			fmt.Fprintf(buf, "\t\t\tif len(f.Data) != 1 {\n\t\t\t\treturn nanopack.ErrShortBody\n\t\t\t}\n\t\t\tp.%s = f.Data[0]\n", f.GoName)
		}
	}
	fmt.Fprintf(buf, "\t\t}\n\t}\n\treturn nil\n}\n\n")
}
