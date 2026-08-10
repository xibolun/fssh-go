# fssh-go

`fssh` is a portable Go command-line tool for running commands and uploading files across SSH hosts concurrently. It is inspired by [xibolun/fssh](https://github.com/xibolun/fssh), requires no target-side agent, and replaces Bash, `sshpass`, external `ssh`, and `scp` with native Go SSH/SFTP clients.

## Features

- Bounded parallel execution with per-host timeouts
- Inline commands or exact multi-line command files
- One-host gray execution before a fleet run
- File and recursive directory upload before command execution
- SSH agent, private-key, and password authentication
- Strict known-host verification by default
- Restrictive per-host logs and categorized summaries
- Signal-aware cancellation and automation-friendly exit codes

## Requirements

- Go 1.22 or newer to build
- SSH and SFTP services on target hosts
- A populated `known_hosts` file unless the explicit insecure override is used

## Build and test

```sh
go build -o bin/fssh ./cmd/fssh
go test ./...
go test -race ./...
go vet ./...
```

## Quick start

```sh
cp .env.example .fssh_env
printf 'server-a\nroot@server-b:2222\n' > ip_list_servers.txt
./bin/fssh -i 'uptime' -f ip_list_servers.txt
```

Inventory accepts `host`, `host:port`, `user@host`, `user@host:port`, and bracketed IPv6. Blank lines and lines beginning with `#` are ignored. Exact normalized duplicates are removed while first-seen order is preserved.

## Common workflows

```sh
# Inline command
fssh -f hosts.txt -i 'uname -a'

# Multi-line command file (remote_cmd.txt is the default fallback)
fssh -f hosts.txt --command-file deploy.sh

# One explicit host or the first inventory host
fssh -f hosts.txt -g root@server-a:22 -i 'uptime'
fssh -f hosts.txt --gray-first -i 'uptime'

# Upload only
fssh -f hosts.txt -s ./artifact.tar.gz -d /tmp/

# Upload, then execute only after a successful upload
fssh -f hosts.txt -s ./release -d /opt/releases -i 'ls -la /opt/releases'
```

## Configuration

Precedence is command-line flags, `FSSH_*` environment variables, `.fssh_env`, then defaults. The config file is parsed as inert `KEY=VALUE` data and is never sourced as shell code.

```dotenv
FSSH_USER=root
FSSH_PASSWORD=
FSSH_PORT=22
FSSH_IDENTITY=~/.ssh/id_ed25519
FSSH_KNOWN_HOSTS=~/.ssh/known_hosts
FSSH_CONCURRENCY=20
FSSH_TIMEOUT=30s
FSSH_CONNECT_TIMEOUT=10s
FSSH_LOG_DIR=tmp
```

The legacy keys `remote_ssh_user` and `remote_ssh_user_pass` are accepted. Arbitrary `remote_ssh_options` are intentionally unsupported because native Go SSH uses typed options.

Relevant flags:

```text
-f, -i, -g, -s, -d
--command-file
--config
--gray-first
--concurrency
--timeout
--connect-timeout
--log-dir
--known-hosts
--identity
--insecure-ignore-host-key
--version
```

## Host-key security

Unknown and changed host keys fail by default. Enroll hosts in `~/.ssh/known_hosts` through your normal trusted process. `--insecure-ignore-host-key` is available only for explicitly accepted risk and emits a warning.

## Logs and exit codes

Logs default to `tmp/` and use sanitized target names plus a hash. Files are created with mode `0600` and contain phase, timing, remote output, status, and exit code.

- `0`: every selected host succeeded
- `1`: at least one host failed, timed out, or was cancelled
- `2`: CLI, config, inventory, or local preflight error
- `130`: interrupted by SIGINT

## Version builds

Development builds print `fssh dev`. Inject a release version with:

```sh
go build -ldflags "-X github.com/xibolun/fssh-go/internal/version.Value=v0.1.0" -o bin/fssh ./cmd/fssh
./bin/fssh --version
# fssh v0.1.0
```

The implementation contract is in `requirements/fssh/REQ-001-go-parallel-ssh/plan.md`. There are no migrations or generated sources; dependency checksums are committed in `go.sum`.
