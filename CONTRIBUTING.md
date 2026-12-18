# Contributing to Parent-Terminal

Thank you for your interest in contributing to **Parent-Terminal**!

## Development Setup

1. Install **Go 1.22+** (built with Go 1.26).
2. Clone the repository:
   ```bash
   git clone https://github.com/Binod231/Parent-Terminal.git
   cd Parent-Terminal
   ```
3. Run tests:
   ```bash
   go test -v ./...
   ```
4. Build locally:
   ```bash
   # Linux / macOS
   go build -o parent-terminal ./cmd/parent-terminal

   # Windows
   GOOS=windows GOARCH=amd64 go build -o parent-terminal.exe ./cmd/parent-terminal
   ```

## Project Structure

- `cmd/parent-terminal/` — CLI entry point and flag/subcommand routing
- `internal/vault/` — Encrypted local server vault (Argon2id + AES-256-GCM) and CSV/SSH-config importers
- `internal/sshclient/` — Native SSH client, PTY interactive shell (`su`), and parallel worker pool
- `internal/repl/` — Interactive `parent>` shell and fleet commands (`install`, `schedule`, `run`)

## Pull Request Guidelines

- Keep dependencies minimal and pure-Go where possible (no external runtime dependencies).
- Add unit tests for any new vault, parser, or CLI behavior.
- Ensure `go test ./...` and `go vet ./...` pass before opening a PR.
- Never commit real server IPs, passwords, SSH keys, or `.enc` vault files.

