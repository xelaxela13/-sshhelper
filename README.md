# SSH Helper

SSH Helper is an interactive terminal application for managing common OpenSSH
files under `~/.ssh`.

It provides a Bubble Tea interface for:

- viewing, adding, editing, deleting, and connecting to SSH host aliases;
- listing and generating Ed25519 keys;
- copying public or private keys to the clipboard;
- managing `authorized_keys`;
- scanning and removing `known_hosts` entries;
- repairing standard SSH file permissions.

File-backed tables show physical source line numbers. For example, an OpenSSH
error referencing `~/.ssh/known_hosts:106` can be matched directly to line
`106` in the Known Hosts table without manually counting entries.

## Safety

Changes to SSH configuration files use atomic replacement: data is written to a
temporary file in the same directory, synchronized, and renamed over the
original file. A failed replacement leaves the original file unchanged.

SSH config editing is lossless for unrelated lines. The parser indexes every
directive inside `Host` blocks, recognizes `Host` and `Match` section
boundaries, and preserves global options, `Include`, comments, whitespace,
additional aliases, repeated directives, unknown directives, and LF/CRLF line
endings. Editing a host changes only its selected alias, first `HostName`,
first `User`, and first `IdentityFile`; missing managed directives are inserted
without rebuilding the block.

Important limitations:

- The UI edits the primary connection fields. Other OpenSSH options remain
  available for manual editing and are preserved verbatim.
- `ssh-keyscan` retrieves a host key but does not prove its authenticity.
  Verify fingerprints through a trusted channel.
- Copying a private key places sensitive material in the system clipboard.
  Clipboard history and synchronization tools may retain it.

## Requirements

- Go 1.26 or later
- OpenSSH client tools: `ssh`, `ssh-keygen`, and `ssh-keyscan`
- A terminal with clipboard support for copy operations

The application currently targets POSIX-style SSH permissions and installation
paths. It is primarily intended for macOS and Linux.

## Build

```sh
git clone <repository-url>
cd sshhelper
go build -o sshhelper .
./sshhelper
```

On first launch, the application can install itself to
`~/.local/bin` and configure the active shell profile. The original executable
name is preserved and `sshhelper` is created as a symlink to it. For example:

```text
~/.local/bin/sshhelper-linux-amd64
~/.local/bin/sshhelper -> sshhelper-linux-amd64
```

This allows the installed binary to retain its platform-specific release name
while remaining available as the `sshhelper` command.

## Cross-compile for Linux

Check the architecture of the target Linux host:

```sh
ssh user@server 'uname -m'
```

Use the corresponding Go architecture:

| `uname -m` output | Go architecture |
| --- | --- |
| `x86_64` | `amd64` |
| `aarch64`, `arm64` | `arm64` |
| `armv7l` | `arm` with `GOARM=7` |

Build a static Linux binary on macOS or another development host.

Linux x86-64:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
  go build -trimpath -ldflags="-s -w" -o sshhelper-linux-amd64 .
```

Linux ARM64:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 \
  go build -trimpath -ldflags="-s -w" -o sshhelper-linux-arm64 .
```

Linux ARMv7:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 \
  go build -trimpath -ldflags="-s -w" -o sshhelper-linux-armv7 .
```

Verify and copy the matching binary to the target:

```sh
file sshhelper-linux-amd64
scp sshhelper-linux-amd64 user@server:/tmp/sshhelper
ssh user@server 'chmod +x /tmp/sshhelper && /tmp/sshhelper'
```

`CGO_ENABLED=0` avoids a runtime dependency on the target system's C library,
which makes the binary portable across most current Linux distributions using
the same CPU architecture.

## Development

```sh
gofmt -w .
go vet ./...
go test ./...
go test -race ./...
go build ./...
```

Tests run directly on the host. This project does not use Docker.

## Project Layout

- `main.go`: application entry point
- `model.go`: Bubble Tea model and event handling
- `input.go`: interactive input workflows
- `views.go`: terminal rendering
- `filesystem.go`: atomic file replacement
- `ssh_config.go`: SSH config parsing and modification
- `keys.go`: SSH key and permission operations
- `authorized_keys.go`: authorized key management
- `known_hosts.go`: known host management
- `install.go`: local installation

## License

MIT. See [LICENSE](LICENSE).
