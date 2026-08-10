# Releasing nanopack

Releases are cut on demand, not on a schedule — there is no weekly/nightly
job. Everything is driven by [`.github/workflows/release.yml`](../.github/workflows/release.yml).

nanopack is a library first: consumers pull a version with `go get`, and Go
module resolution reads the git tag directly, so **the tag itself is the
release** as far as the library is concerned. The workflow additionally
ships prebuilt `bingen` (the code generator) binaries for people who want
the tool without a Go toolchain.

## Cutting a release (the normal way)

1. Go to **Actions → Release → Run workflow** on GitHub.
2. Fill in:
   - **version** — a semver tag, e.g. `v1.4.0` (or `v1.4.0-rc.1` for a
     pre-release candidate). Must start with `v`.
   - **prerelease** — check this for a beta/RC you don't want showing up
     as "Latest release".
3. Click **Run workflow**.

That single button:

1. Validates the version string and creates+pushes the git tag (skipped
   if the tag already exists — re-running for the same version is safe).
2. Runs `gofmt -l .`, `go vet ./...`, and `go test ./...` against that tag.
3. Runs [GoReleaser](https://goreleaser.com) (`.goreleaser.yaml`) to
   cross-compile the `bingen` generator for:

   | OS      | Architectures       |
   |---------|---------------------|
   | Linux   | amd64, arm64, armv7 |
   | macOS   | amd64, arm64        |
   | Windows | amd64               |

   packaging each as `.tar.gz` (`.zip` on Windows), plus a raw unpacked
   binary and a `checksums.txt`.
4. Publishes one GitHub Release with all of the above attached and a
   changelog generated from commit messages since the previous tag
   (grouped into Features / Fixes / Documentation / Build & tooling /
   Other — see `changelog:` in `.goreleaser.yaml` for the exact rules;
   conventional commit prefixes like `feat:`, `fix:`, `docs:` sort into
   their group, everything else lands in "Other").

Writing commits as `feat: ...`, `fix: ...`, `docs: ...` when they matter
for the changelog is enough — no changelog file to hand-maintain.

## What consumers do with a release

**Library users** don't touch the release assets at all:

```sh
go get github.com/erfanheydarzade/nanopack@v1.4.0
```

**Generator users** either install with Go:

```sh
go install github.com/erfanheydarzade/nanopack/cmd/bingen@v1.4.0
```

…or download a prebuilt `bingen_<version>_<os>_<arch>` archive/binary from
the release page — no Go toolchain required.

## Alternative: a plain git tag

If you'd rather not use the Actions UI, the workflow also triggers on a
normal tag push:

```bash
git tag -a v1.4.0 -m "Release v1.4.0"
git push origin v1.4.0
```

This runs the exact same build/publish steps as the button above.

## Version stamping

The tag becomes `bingen version`'s output (`internal/buildinfo.Version`,
stamped via `-ldflags` in `.goreleaser.yaml`). A local `go build` or
`go install` outside this workflow reports `dev (commit none, built
unknown)` — that's expected and means "not a release build".

Check a binary with:

```sh
bingen version
# bingen v1.4.0 (commit 1a2b3c4, built 2026-08-10T11:23:09Z)
```

## Local dry run

To sanity-check the archives without publishing anything:

```bash
go install github.com/goreleaser/goreleaser/v2@latest
goreleaser release --snapshot --clean
```

Output lands in `dist/` (gitignored) and nothing is pushed or uploaded.
Validate just the config with `goreleaser check`.

## Prerequisites (already in place, noted for completeness)

- The workflow uses the default `GITHUB_TOKEN` — no extra secrets to
  configure.
- `permissions: contents: write` is set at the workflow level so the tag
  push, release creation, and asset upload all succeed without a PAT.
