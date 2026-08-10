# fssh-go

`fssh-go` is a planned Go reimplementation of [xibolun/fssh](https://github.com/xibolun/fssh): run commands and optionally copy files to many SSH hosts concurrently, without installing an agent on target machines.

This repository currently contains the executable project baseline and the implementation plan. The scaffold validates arguments and host selection; real SSH/SFTP execution is the next milestone.

## Requirements

- Go 1.22 or newer
- An SSH server on each target host

## Quick start

```sh
cp .env.example .fssh_env
printf '192.168.0.1\n192.168.0.2\n' > ip_list_servers.txt
go run ./cmd/fssh -i 'uptime' -f ip_list_servers.txt
```

The scaffold prints the selected execution plan and deliberately exits before connecting. See `requirements/fssh/REQ-001-go-parallel-ssh/plan.md` for the implementation contract.

## Commands

```sh
go run ./cmd/fssh -h
go run ./cmd/fssh --version
go build -o bin/fssh ./cmd/fssh
go test ./...
go vet ./...
gofmt -w cmd internal
```

Development builds print `fssh dev`. Release builds can inject a semantic version:

```sh
go build -ldflags "-X github.com/xibolun/fssh-go/internal/version.Value=v0.1.0" -o bin/fssh ./cmd/fssh
./bin/fssh --version
# fssh v0.1.0
```

There are no migrations or generated sources. This module intentionally has no lockfile: Go records dependencies in `go.mod` and, once external modules are added, checksums in `go.sum`.

