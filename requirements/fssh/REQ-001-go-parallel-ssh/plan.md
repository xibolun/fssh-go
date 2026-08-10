# REQ-001: Go parallel SSH runner

## Goal

Build a Go CLI inspired by `xibolun/fssh` that concurrently executes commands and transfers files over SSH without a target-side agent. Preserve the familiar short flags while improving portability, bounded concurrency, cancellation, exit reporting, and secure host-key verification.

## Reference behavior

The Bash reference supports a host file (`-f`), inline command (`-i`) or `remote_cmd.txt`, gray execution on one host (`-g`), paired source/destination transfer flags (`-s/-d`), password or key authentication, one log per host, and a completion summary. Transfer precedes command execution and a transfer failure prevents that host's command.

## Decisions and assumptions

- Binary and command name: `fssh`; module path is provisionally `github.com/xibolun/fssh-go` and may be changed before publication.
- Support Linux, macOS, and Windows using native Go SSH/SFTP libraries; do not shell out to `ssh`, `scp`, or `sshpass`.
- Retain `-f`, `-i`, `-g`, `-s`, and `-d`. Add the unambiguous `--gray-first`; bare `-g` from the Bash script is documented but not reproduced because Go's standard flag parser requires a value.
- Accept blank lines and `#` comments in host files, preserve order, and deduplicate exact entries.
- Configuration precedence: flags > `FSSH_*` environment > `.fssh_env` > defaults. Parse `.fssh_env` as data, never source it as shell code.
- Default to SSH agent/default keys and strict known-host verification. Passwords are allowed through environment or an interactive prompt, never CLI arguments or logs.
- Default concurrency is 20 with a per-host timeout of 30 seconds. A context cancellation stops queued work and closes active sessions.
- Write sanitized logs under `tmp/`; use a collision-resistant filename derived from the full target rather than raw host text.
- Overall exit code is zero only when every selected host succeeds; usage/config errors are distinct from partial remote failures.

## Deliverables

- `cmd/fssh/main.go`: process entry point and exit-code mapping.
- `internal/app`: option validation and orchestration.
- `internal/config`: typed config, `.fssh_env` parsing, precedence, and validation.
- `internal/hosts`: host parsing, normalization, deduplication, and gray selection.
- `internal/sshclient`: connection/authentication, known-host checking, command streaming, and SFTP upload.
- `internal/runner`: bounded worker pool, per-host lifecycle, cancellation, results, and summary.
- `internal/logging`: safe per-host logs and synchronized terminal reporting.
- `README.md`, `.env.example`, `go.mod`, `.gitignore`, and focused unit/integration tests.

## Milestones

1. CLI/config: implement compatibility flags, command-file fallback, safe env parsing, validation, help, and exit codes.
2. Inventory: parse `host`, `host:port`, and optional `user@host`; add deterministic gray selection and filename-safe identity.
3. SSH core: add `golang.org/x/crypto/ssh`, agent/key/password auth, known-host verification, timeouts, and combined stdout/stderr capture.
4. Transfer: add an SFTP dependency, recursive upload, mode preservation where supported, and transfer-before-command semantics.
5. Parallel runner: implement bounded workers, signal cancellation, ordered result accounting, per-host logs, and a final summary.
6. Hardening: race tests, mock/in-process SSH integration tests, cross-platform builds, release metadata, and compatibility documentation.

## Acceptance criteria

- `fssh -i uptime -f hosts.txt` runs on every unique valid host with no more than the configured concurrency and produces one complete log per host.
- Inline and command-file modes preserve command bytes; a missing command is allowed only for transfer-only mode.
- `-g host` rejects a host absent from inventory; `--gray-first` selects the first effective host.
- `-s` and `-d` must appear together; files and directories upload recursively, and a failed upload skips that host's command.
- Key, SSH-agent, and password authentication work without exposing secrets in arguments, output, errors, or logs.
- Unknown or changed host keys fail by default; an explicit insecure override emits a prominent warning.
- SIGINT/SIGTERM stops scheduling, cancels active work, flushes logs, and returns nonzero.
- Summary counts success, failure, timeout, and cancellation correctly; any non-success host makes the process nonzero.
- `go test -race ./...`, `go vet ./...`, and cross-builds for Linux/macOS/Windows pass.

## Verification commands

```sh
gofmt -w cmd internal
go test ./...
go test -race ./...
go vet ./...
GOOS=linux go build ./cmd/fssh
GOOS=darwin go build ./cmd/fssh
GOOS=windows go build ./cmd/fssh
```

Integration tests will start an in-process SSH/SFTP server with ephemeral keys and temporary directories; they must not require public network access or real credentials.

## Risks and mitigations

- SSH key formats and agent availability vary: isolate authentication providers and cover encrypted/unencrypted keys.
- Remote shell behavior varies: send command-file content through an explicit shell contract and document quoting semantics.
- Unbounded output can exhaust memory: stream to capped terminal output and full per-host files with configurable limits/rotation.
- A hostile hostname could escape the log directory: hash or strictly sanitize log names and test traversal inputs.
- Recursive SFTP differs from `scp` for symlinks and metadata: reject symlinks initially and document mode/timestamp guarantees.

## Deferred

- Jump hosts, ProxyCommand, SSH config-file parity, retries, sudo helpers, downloads, rsync/delta transfer, structured JSON output, and a library API.
- Exact terminal color/layout compatibility with the Bash script.

## Out of scope

- Installing agents or services on target hosts.
- General orchestration features such as inventories with groups, playbooks, desired-state convergence, or secret storage.
- Automatically disabling host-key verification to match the reference's insecure default.
