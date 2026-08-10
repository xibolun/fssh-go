# REQ-001: Implement the Go parallel SSH runner

## Status

`in-progress`

## Issue

- Provider: GitHub
- Repository: `https://github.com/xibolun/fssh-go`
- Issue: `https://github.com/xibolun/fssh-go/issues/2`
- Branch: `issue/2-go-parallel-ssh`
- Commit: `3fee264`
- Pull request: `https://github.com/xibolun/fssh-go/pull/3`
- Labels: `requirement`, `implementation`
- Requirement path: `requirements/fssh/REQ-001-go-parallel-ssh/plan.md`
- Reference repository: `https://github.com/xibolun/fssh`
- Reference revision: `efb1553bfaa94e7c45b3c0ff777c10da500159a7`

## PRD

### Background

The Bash `fssh` utility executes a command concurrently on a list of SSH hosts, optionally uploads a file or directory before execution, stores combined output in one log per host, and prints progress and final results. It requires only control-node tooling; targets need a standard SSH/SFTP service and no agent.

The Go version must preserve the small-tool experience and familiar flags while removing dependencies on Bash, `/proc`, `sshpass`, external `ssh`/`scp`, and unsafe shell-sourced configuration. It must add bounded concurrency, portable cancellation, stable exit behavior, and secure host-key verification.

### Problem statement

Operators need a single portable binary for fast, auditable one-to-many remote execution and file delivery. The current script has operational limitations:

- It starts one process per host without a concurrency bound.
- It monitors Linux `/proc`, so completion tracking is not portable.
- It sources `.fssh_env` as shell code and passes passwords to `sshpass`.
- It disables host-key checking and public-key authentication by default.
- Raw host strings become log filenames.
- Result reporting and exit semantics are not structured enough for automation.

### Users and use cases

- Operations engineers checking health or configuration across a fleet.
- Release engineers distributing an artifact and running a follow-up command.
- Administrators performing a gray run on one host before fleet execution.
- CI jobs requiring deterministic exit codes and per-host evidence.

Primary use cases:

1. Execute an inline command on all inventory hosts.
2. Execute an exact multi-line command file on all inventory hosts.
3. Select one explicit host or the first host for a gray run.
4. Upload one local file or directory to every selected host.
5. Upload first, then execute only when upload succeeds for that host.
6. Observe progress, inspect per-host logs, and consume a reliable final status.

### Goals

- Deliver one cross-platform Go CLI named `fssh` with no target-side agent.
- Preserve the reference tool's core CLI workflows and transfer-before-command behavior.
- Support SSH agent, private-key, and password authentication without leaking secrets.
- Execute with bounded concurrency, timeouts, signal cancellation, and accurate aggregation.
- Verify server host keys securely by default.
- Produce safe, complete per-host logs and a readable deterministic summary.
- Provide testable internal boundaries and offline integration tests.

### Non-goals

- Configuration management, desired-state convergence, playbooks, or host groups.
- Interactive remote shells, terminal emulation, port forwarding, or tunneling.
- Downloads, remote-to-remote copy, rsync/delta transfer, or resume.
- Jump hosts, ProxyCommand, full OpenSSH config compatibility, or sudo orchestration.
- Secret storage, credential brokering, or target-side software installation.

### Scope

The first production-ready release covers inventory parsing, CLI/config resolution, authentication, known-host validation, command execution, recursive upload, bounded parallel orchestration, logs, progress, cancellation, exit codes, tests, and operator documentation.

The previously delivered `--version` behavior remains unchanged and takes precedence over execution validation.

## Functional requirements

### FR-1 CLI modes and compatibility

The CLI must support:

- `-f <path>`: inventory file; default `ip_list_servers.txt`.
- `-i <command>`: inline command.
- `--command-file <path>`: explicit command file; default fallback `remote_cmd.txt` when no inline command is supplied.
- `-g <target>`: run on exactly one inventory target.
- `--gray-first`: run on the first effective inventory target.
- `-s <path>` and `-d <remote-path>`: paired upload source/destination.
- `--config <path>`: config file; default `.fssh_env`.
- `--concurrency <n>`: bounded worker count; default 20.
- `--timeout <duration>`: per-host operation timeout; default 30s.
- `--connect-timeout <duration>`: SSH connection timeout; default 10s.
- `--log-dir <path>`: per-host log directory; default `tmp`.
- `--known-hosts <path>`: known-hosts file override.
- `--identity <path>`: private-key override.
- `--insecure-ignore-host-key`: explicit unsafe opt-out with a warning.
- Existing `--version` and help behavior.

Rules:

- Inline command takes precedence over a command file.
- Transfer-only mode is valid when `-s` and `-d` are present without a command.
- `-s` and `-d` must be provided together; local source must exist before any connection.
- `-g` and `--gray-first` are mutually exclusive.
- `--version` exits zero before config, inventory, or filesystem execution validation.

### FR-2 Configuration

Configuration precedence must be CLI flags, `FSSH_*` environment variables, `.fssh_env`, then documented defaults.

The config parser must treat files as key/value data and never execute shell syntax. It must accept canonical keys and legacy aliases:

- `FSSH_USER` / `remote_ssh_user`
- `FSSH_PASSWORD` / `remote_ssh_user_pass`
- `FSSH_PORT`
- `FSSH_IDENTITY`
- `FSSH_KNOWN_HOSTS`
- `FSSH_CONCURRENCY`
- `FSSH_TIMEOUT`
- `FSSH_CONNECT_TIMEOUT`
- `FSSH_LOG_DIR`

Quoted scalar values may be unquoted safely. Command substitution, variable expansion, shell operators, and unknown malformed lines must never execute. Unknown keys should produce a clear validation error unless explicitly documented as ignored legacy data.

### FR-3 Inventory

- Accept blank lines and `#` comments.
- Accept `host`, `host:port`, `user@host`, `user@host:port`, and bracketed IPv6 forms.
- Apply global user/port defaults only when absent from the target.
- Preserve first-seen order and remove exact normalized duplicates.
- Reject malformed or empty inventories before opening connections.
- Match `-g` against normalized inventory identity and fail if absent.
- Produce a filesystem-safe stable log identity; raw targets must never escape the log directory.

### FR-4 Authentication and host verification

Authentication priority must be explicit identity, SSH agent, default private keys, then configured password. Trying multiple available methods is allowed; errors must not contain private-key material or passwords.

- Support unencrypted OpenSSH/PEM private keys in the initial release.
- Encrypted-key prompting may be deferred, but failure must explain the unsupported input without exposing it.
- Default known-hosts path is the platform-appropriate user SSH path.
- Unknown or changed host keys must fail closed.
- `--insecure-ignore-host-key` must be explicit and print a prominent stderr warning once.
- No password may appear in process arguments, logs, summaries, or returned errors.

### FR-5 Remote command execution

- Execute inline commands as the remote user's shell command without local shell interpolation.
- Send command-file bytes through `sh -s` so multi-line content and quoting are preserved.
- Capture stdout and stderr into the same per-host log in arrival order as closely as the SSH stream permits.
- Preserve remote exit status and distinguish it from connection, timeout, transfer, and cancellation failures.
- Never start a command for a host whose preceding transfer failed.

### FR-6 File and directory upload

- Use SFTP over the established SSH connection rather than external `scp`.
- Upload a regular file to the requested remote path.
- Recursively upload directories, creating missing directories.
- Preserve regular-file permission bits where supported; document that ownership and timestamps are not guaranteed.
- Reject local symbolic links in the initial release to prevent traversal and ambiguous semantics.
- Close all local/remote handles and remove no remote content on partial failure.

### FR-7 Parallel orchestration

- Run at most `concurrency` selected hosts simultaneously.
- Preserve one independent result per host.
- Apply the per-host timeout across connect, transfer, and command phases; a connect timeout may end earlier.
- On SIGINT or SIGTERM, stop scheduling queued hosts, cancel active hosts, flush logs, print a summary, and exit nonzero.
- One host failure must not cancel unrelated hosts unless global cancellation occurs.
- Avoid goroutine leaks and data races.

### FR-8 Logs and reporting

- Create the log directory before scheduling work.
- Write one file per selected normalized target using a sanitized name plus a short hash.
- Include target, start time, phase transitions, command/transfer output, end time, duration, and terminal status.
- Never include credentials or private-key content.
- Print synchronized progress so concurrent goroutines cannot interleave report records.
- Print a final summary with total, success, remote failure, connection failure, transfer failure, timeout, and cancelled counts.
- Human output may use color only on a terminal; `NO_COLOR` disables color.

### FR-9 Exit codes

- `0`: every selected host succeeded.
- `1`: one or more hosts failed, timed out, or were cancelled.
- `2`: CLI, configuration, inventory, or local preflight error prevented execution.
- `130`: interrupted by SIGINT after cancellation and summary handling.

## Non-functional requirements

- Go 1.22 or newer; Linux, macOS, and Windows builds.
- No runtime dependency on Bash, OpenSSH clients, `scp`, or `sshpass`.
- Use bounded memory for terminal reporting; stream full output directly to per-host logs.
- Handle at least 1,000 inventory targets with concurrency 100 without data races or goroutine leaks in tests.
- Secrets must be redacted from every error and log path.
- Unit and integration tests must not require public network access or real credentials.
- Public package surface should remain minimal; implementation belongs under `internal/`.

## Technical design

### Architecture and paths

- `cmd/fssh/main.go`: signal-aware entry point and exit-code mapping.
- `internal/app`: CLI definition, terminal actions (`--help`, `--version`), dependency assembly, and orchestration.
- `internal/config`: typed config, precedence, safe `.fssh_env` parsing, duration/path validation.
- `internal/inventory`: target grammar, normalization, deduplication, gray selection, safe log identity.
- `internal/auth`: SSH agent, private-key, and password method construction and secret-safe errors.
- `internal/sshclient`: dial, host-key verification, sessions, command execution, exit classification.
- `internal/transfer`: SFTP recursive upload and local input validation.
- `internal/runner`: bounded worker pool, context cancellation, per-host state machine, aggregation.
- `internal/logging`: per-host streaming logs and synchronized console reporter.
- `internal/version`: retain current build-time version behavior.

Expected external modules:

- `golang.org/x/crypto/ssh` and subpackages for SSH, agent, and known-host support.
- `github.com/pkg/sftp` for SFTP.

No dependency may replace the orchestration, config, inventory, or reporting layers with an opaque framework.

### Core domain model

The design should center on explicit types equivalent to:

```text
Config          global defaults, auth, timeouts, concurrency, log settings
Target          original text, user, host, port, normalized identity, log identity
Job             target, optional upload, command mode and payload
Phase           queued | connecting | transferring | executing | completed
Result          target, timestamps, phase, status category, remote exit code, log path, error
Summary         categorized counts and overall exit code
```

Errors crossing package boundaries must be classifiable without string matching. Use typed/sentinel errors for config, inventory, host key, connect, transfer, remote exit, timeout, and cancellation.

### Configuration flow

1. Recognize terminal flags before execution validation.
2. Parse CLI values while tracking which flags were explicitly set.
3. Parse environment and config file as inert values.
4. Merge in precedence order.
5. Validate paired options, positive concurrency, durations, paths, and authentication availability.
6. Load and normalize inventory.
7. Select gray targets.
8. Construct jobs and start runner only after all local preflight checks pass.

### Per-host state machine

```text
queued
  -> connecting
  -> transferring (optional)
  -> executing (optional)
  -> success

Any active phase -> categorized failure | timeout | cancelled
```

Transfer and execution share one host-scoped context and may reuse one SSH connection. Cleanup is idempotent and occurs on every terminal path.

### Concurrency model

Use a fixed worker pool or semaphore with a producer that stops on global cancellation. Each scheduled host owns its result and log writer. Send immutable terminal results to one aggregator goroutine, which updates counts and console output. Never poll `/proc`, share mutable result slices without synchronization, or buffer complete remote output in memory.

### SSH and command interface

Define narrow interfaces so integration tests can substitute an in-process server or fakes:

```text
ClientFactory.Connect(ctx, Target, AuthConfig) -> Client
Client.Upload(ctx, source, destination) -> error
Client.Run(ctx, Command) -> RemoteResult
Client.Close() -> error
Reporter.Start/Progress/Complete/Summary
```

Context cancellation must close the underlying connection/session to unblock network I/O.

### Logging and observability

Use a host-scoped writer for streamed stdout/stderr and structured lifecycle headers. Console reporting consumes result events rather than writing from workers. Durations should use monotonic time internally. A verbose/debug mode is deferred; errors must still include target and phase context.

### Security design

- Use `knownhosts.New` by default; reject unknown and changed keys.
- Resolve and validate all log paths under the selected log directory.
- Use `0600` for logs that may contain command output; create config examples without secrets.
- Do not retain password bytes longer than needed to construct auth; never format config with `%+v`.
- Do not follow symlinks during recursive upload.
- Do not invoke a local shell to parse config, commands, hosts, or paths.
- Treat remote command text as intentionally executable only on selected remote hosts.

### Compatibility decisions

- Preserve `-f`, `-i`, `-g`, `-s`, and `-d`.
- Replace ambiguous bare `-g` with explicit `--gray-first` while retaining `-g <target>`.
- Preserve working-directory defaults, with fallback to executable-directory files only where documented for compatibility.
- Preserve transfer-before-command semantics and combined per-host logs.
- Intentionally do not preserve the reference's insecure `StrictHostKeyChecking=no` and `PubkeyAuthentication=no` defaults.

### Rollout and migration

1. Ship development builds with `--version` already supported.
2. Document legacy-to-canonical config key mapping and secure known-host enrollment.
3. Provide side-by-side examples matching each Bash workflow.
4. Mark unsupported raw `remote_ssh_options` with an actionable error; do not pass arbitrary OpenSSH option strings into a native Go client.
5. Release only after cross-platform builds and offline SSH/SFTP integration tests pass.

## Implementation milestones

1. CLI/config and inventory, including compatibility defaults and unit tests.
2. Authentication, known-host verification, connection lifecycle, and in-process SSH tests.
3. Command execution, remote exit classification, streaming logs, and timeout/cancellation tests.
4. SFTP file/directory upload and transfer-before-command tests.
5. Bounded runner, synchronized progress, summary, signals, and race/stress tests.
6. Documentation, cross-platform builds, migration examples, and release readiness.

Milestones are implementation sequencing guidance for `m-build`; they are not separate requirements unless the issue is later split.

## Acceptance criteria

1. `fssh -i uptime -f hosts.txt` executes on every unique valid target with no more than configured concurrency and creates one complete safe log per target.
2. Inline and command-file modes preserve command content; inline wins when both are provided.
3. `-g <target>` rejects absent targets and `--gray-first` selects the first effective target.
4. Transfer-only mode works; missing either `-s` or `-d` fails before connecting.
5. Recursive upload rejects symlinks, creates missing directories, and skips command execution for a host when upload fails.
6. SSH agent, explicit/default key, and password authentication are covered without secret exposure.
7. Unknown or changed host keys fail by default; the insecure override works only when explicit and emits a warning.
8. Worker count never exceeds the configured bound under a 1,000-host stress test.
9. Per-host timeout and SIGINT/SIGTERM cancellation terminate active I/O, stop queued scheduling, flush logs, and produce accurate categories.
10. Overall exit codes match the documented `0`, `1`, `2`, and `130` contract.
11. Logs cannot escape the log directory for hostile host strings and are created with restrictive permissions.
12. Unit, offline SSH/SFTP integration, race, vet, and Linux/macOS/Windows build checks pass.
13. Existing `--version` behavior and tests remain unchanged.
14. No runtime call to external `ssh`, `scp`, `sshpass`, Bash, or `/proc` is present.

## Verification commands for m-build

```sh
gofmt -w cmd internal
go test ./...
go test -race ./...
go vet ./...
GOOS=linux GOARCH=amd64 go build -o /tmp/fssh-linux ./cmd/fssh
GOOS=darwin GOARCH=amd64 go build -o /tmp/fssh-darwin ./cmd/fssh
GOOS=windows GOARCH=amd64 go build -o /tmp/fssh-windows.exe ./cmd/fssh
go run ./cmd/fssh --version
```

Additional required automated scenarios:

- Safe config parser rejects executable shell constructs without executing them.
- Inventory fuzz/property tests cover IPv4, DNS, bracketed IPv6, user/port overrides, duplicates, comments, and traversal strings.
- In-process test server covers agent/key/password outcomes, host-key mismatch, command output and exit status, upload, timeout, and cancellation.
- Runner instrumentation proves the concurrency ceiling and complete result accounting.
- Secret canary values do not appear in captured stdout, stderr, errors, or logs.

## Dependencies and assumptions

- Targets expose compatible SSH and SFTP subsystems.
- The control machine can reach targets and has a known-hosts file or explicit insecure override.
- Go module resolution is available during development; runtime remains a single binary.
- The current repository module remains `github.com/xibolun/fssh-go`.

## Risks and mitigations

- Native Go SSH differs from OpenSSH option behavior: expose typed options only and document unsupported legacy options.
- Remote shells vary: define command-file execution through `sh -s` and document the POSIX shell expectation.
- Cancellation can leave blocked I/O: close connections on context cancellation and test goroutine cleanup.
- Large output can exhaust memory: stream to disk and cap terminal rendering.
- Recursive upload can cross trust boundaries: reject symlinks and validate every derived remote path.
- Concurrent output can become unreadable: serialize console events through one reporter.
- Password handling can leak through diagnostics: centralize redaction and use canary tests.

## Deferred work

- Jump hosts, ProxyCommand, OpenSSH config parsing, encrypted private-key prompts, retries/backoff, JSON output, downloads, resumable transfer, remote-to-remote copy, and library API stability.
- Host groups, batching strategies, canary percentage rollout, and retry policies.
- Exact color/layout compatibility with Bash output.

## Out of scope

- Any target-side agent or daemon.
- General-purpose orchestration or configuration management.
- Secret persistence or credential distribution.
- Automatic host-key enrollment or insecure behavior without explicit operator action.
- Implementation in this planning task; all code changes belong to `m-build`.
