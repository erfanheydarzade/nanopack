package buildinfo

import (
	"strings"
	"testing"
)

// TestStringContainsAllFields guards the ldflags contract: the -X targets
// in .goreleaser.yaml stamp Version/Commit/Date, and String() must surface
// all three so `bingen version` output is traceable.
func TestStringContainsAllFields(t *testing.T) {
	s := String()
	for _, want := range []string{Version, Commit, Date} {
		if !strings.Contains(s, want) {
			t.Errorf("String() = %q, does not contain %q", s, want)
		}
	}
}

// TestStringShape pins the human-facing format so a change to it is a
// deliberate edit, not an accident.
func TestStringShape(t *testing.T) {
	s := String()
	if !strings.HasPrefix(s, Version+" (commit ") {
		t.Errorf("String() = %q, want prefix %q", s, Version+" (commit ")
	}
	if !strings.HasSuffix(s, ")") {
		t.Errorf("String() = %q, want it to end with ')'", s)
	}
}

// TestDefaultsAreSentinels documents that an un-stamped (plain `go build`)
// binary reports the dev placeholders rather than empty strings.
func TestDefaultsAreSentinels(t *testing.T) {
	if Version == "" || Commit == "" || Date == "" {
		t.Fatal("buildinfo defaults must be non-empty sentinels, not blank")
	}
}
