# Parent-Terminal

[![CI](https://github.com/Binod231/Parent-Terminal/actions/workflows/ci.yml/badge.svg)](https://github.com/Binod231/Parent-Terminal/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

A standalone, zero-dependency, open-source **Parent Terminal** CLI that turns your own PC terminal (Linux bash/zsh, macOS, or Windows PowerShell) into a single control plane for 100+ servers.

- **No cloud, no web UI, no third-party platform or agent required.**
- **1 master password** unlocks your local **Argon2id + AES-256-GCM** encrypted server vault (`~/.parent-terminal/vault.enc`).
- **`su <server>`** switches your terminal straight into any server's interactive SSH shell (`exit` returns you to `parent>`).
- **Root-level fleet broadcast**: run a command, `install` packages, or `schedule` cron jobs from `parent>` across all 100+ servers in parallel.
- **TOFU Host Key Verification**: verifies SSH host keys against `~/.parent-terminal/known_hosts` (Trust On First Use).

---

## Install / Build

### From Source (Go 1.22+)

```bash
git clone https://github.com/Binod231/Parent-Terminal.git
cd Parent-Terminal

# Linux / macOS
go build -o parent-terminal ./cmd/parent-terminal

# Windows (PowerShell)
GOOS=windows GOARCH=amd64 go build -o parent-terminal.exe ./cmd/parent-terminal
```

---

## Quick Start

1. Launch `./parent-terminal` (or `.\parent-terminal.exe` in Windows PowerShell).
2. Create a master password on first launch (this encrypts your local vault).
3. Add servers interactively with `add`, import from `~/.ssh/config` with `import-ssh`, or bulk-import 100+ servers from CSV:
   ```text
   parent[all (0)]> import servers.example.csv
   ```
4. Manage your fleet from one terminal:
   - `ls` — list all servers
   - `su web-01` — switch into `web-01` interactively (`exit` returns to `parent>`)
   - `cd @web` / `cd all` — scope commands to a group or all servers
   - `ping` — check SSH connectivity across all targeted servers
   - `run uptime` (or `!uptime`) — run a shell command across all targeted servers
   - `install htop curl` — install packages across all targeted servers (`apt`, `dnf`, `yum`, `apk`, `pacman`)
   - `schedule "0 2 * * *" "/usr/local/bin/backup.sh"` — schedule a cron job on all targeted servers

### Direct CLI Subcommands

You can also invoke commands directly without entering the interactive shell:

```bash
# Jump straight into a server
parent-terminal su web-01

# Run a command across all servers (or @group)
parent-terminal run --target @web "systemctl status nginx"
```

---

## Contributing

Contributions are welcome! See [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines.
