# REQ-002: Add `--version`

## Status

`completed`

## Issue

- Provider: GitHub
- Repository: `https://github.com/xibolun/fssh-go`
- Issue: `https://github.com/xibolun/fssh-go/issues/1`
- Required labels when created: `requirement`, `implementation`
- Requirement link: `requirements/fssh/REQ-002-version/plan.md`
- Close condition: all acceptance criteria pass and verification evidence is recorded

## Goal

Add a `--version` CLI flag that prints the fssh version and exits successfully without reading configuration, loading a host file, connecting over SSH, or performing file transfer.

## Deliverables

- `internal/version/version.go`: version metadata variables and a stable display formatter.
- `internal/version/version_test.go`: default and injected metadata formatting tests.
- `internal/app/app.go`: recognize `--version` before normal command and host validation.
- `internal/app/app_test.go`: verify output, exit behavior, and precedence.
- `cmd/fssh/main.go`: expose build-time metadata to the version package if required by the selected injection design.
- `README.md`: document `fssh --version` and release build flags.

## Decisions and assumptions

- Only the long flag `--version` is required; `-v` remains unassigned to avoid future ambiguity with verbose output.
- Output is a single line on stdout using `fssh <version>`, for example `fssh v0.1.0`.
- Development builds return `fssh dev`; the command must not display an empty version.
- `--version` exits with status 0 and takes precedence over flags that would otherwise require a host file or command.
- Version metadata is injected at build time with Go linker flags; the binary must remain buildable without linker flags.
- No runtime network request, Git invocation, generated source, or new third-party dependency is allowed.
- SemVer tags are the release source of truth. Optional commit and dirty-state metadata are deferred.

## Milestones

1. Introduce a small internal version package with a `dev` default and deterministic formatter.
2. Add early `--version` handling before execution-option validation and inventory loading.
3. Add focused tests for default output, injected version output, stdout/stderr placement, and ignored execution requirements.
4. Document local and release builds, including the linker variable path.

## Acceptance criteria

- Running `fssh --version` prints exactly `fssh dev` followed by one newline for a normal development build.
- A binary built with version `v0.1.0` injected through `-ldflags` prints exactly `fssh v0.1.0` followed by one newline.
- `fssh --version` exits with status 0 when `.fssh_env`, `ip_list_servers.txt`, and `remote_cmd.txt` are absent.
- Version output is written to stdout; stderr remains empty.
- `--version` does not create logs, open network connections, or inspect host and command files.
- `--version` takes precedence when combined with normal execution flags; no remote action is attempted.
- Existing help, argument validation, and host-selection tests continue to pass.
- Implementation adds no third-party dependency.

## Verification

```sh
gofmt -w cmd internal
go test ./internal/version ./internal/app
go test ./...
go vet ./...
go run ./cmd/fssh --version
go build -ldflags "-X github.com/xibolun/fssh-go/internal/version.Value=v0.1.0" -o /tmp/fssh-version ./cmd/fssh
/tmp/fssh-version --version
```

Expected smoke output:

```text
fssh dev
fssh v0.1.0
```

## Implementation evidence

Implemented locally on 2026-08-10. The following checks passed:

- `go test ./internal/version ./internal/app`
- `go test ./...`
- `go test -race ./...`
- `go vet ./...`
- Development smoke output: `fssh dev`
- Injected `v0.1.0` smoke output: `fssh v0.1.0`
- Combined execution flags with `--version` returned version output without reading the missing host file


## Risks

- Linker variable paths can silently drift after module renames. Keep the complete `-X` path in README and cover release build output in CI.
- Parsing `--version` inside the existing `flag.FlagSet` could allow normal validation to run first. Handle the terminal flag before host/config access and test the no-files case.
- Global mutable build metadata can leak between parallel tests. Tests should restore injected values with `t.Cleanup` or test a pure formatter.

## Deferred

- `--version=json`, build date, commit hash, dirty-tree state, and Go runtime details.
- Automated release workflows and package-manager publishing.
- A short `-v` alias.

## Out of scope

- Implementing SSH execution, file transfer, or other REQ-001 milestones.
- Reading the version from Git or a remote release API at runtime.
- Changing existing flags, configuration precedence, or exit codes unrelated to `--version`.
