// Package buildinfo holds version metadata stamped in at build time via
// -ldflags (see .goreleaser.yaml and .github/workflows/release.yml). Every
// value defaults to a "dev" placeholder so a plain `go build`, `go install`,
// or `go run` with no ldflags still produces a usable, self-describing
// binary instead of an empty version string.
//
// nanopack is a library first; the only thing that links this package is
// the bingen code generator (cmd/bingen), whose `version` subcommand prints
// String() so a checked-in generated file can be traced back to the exact
// generator build that produced it.
package buildinfo

// These are intentionally plain vars, not consts: the release build
// overrides them with `-ldflags "-X ...=<value>"`. Keep the fully-qualified
// -X paths in .goreleaser.yaml in sync with the variable names here.
var (
	// Version is the release tag (e.g. "v1.4.0"), or "dev" for a build
	// made outside the release workflow.
	Version = "dev"
	// Commit is the short git commit hash the build was made from.
	Commit = "none"
	// Date is the build timestamp in RFC3339, or "unknown" for a local
	// build.
	Date = "unknown"
)

// String renders a single-line "version (commit <c>, built <d>)" summary,
// the exact shape `bingen version` prints.
func String() string {
	return Version + " (commit " + Commit + ", built " + Date + ")"
}
