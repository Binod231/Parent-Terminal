# Parent-Terminal

[![CI](https://github.com/Binod231/Parent-Terminal/actions/workflows/ci.yml/badge.svg)](https://github.com/Binod231/Parent-Terminal/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

A standalone, zero-dependency, open-source **Parent Terminal** CLI that turns your **own Ubuntu/Linux/macOS terminal or Windows PowerShell** into a single control plane for 100+ servers—without losing any of your normal OS terminal commands (`git`, `vim`, `docker`, pipes, history, etc.).

- **No cloud, no web UI, no third-party platform or agent required.**
- **100% Native Terminal**: All normal Ubuntu/Linux/PowerShell commands work as usual.
- **1 master password** unlocks your local **Argon2id + AES-256-GCM** encrypted server vault (`~/.parent-terminal/vault.enc`) for your terminal session.
- **Smart `su <server>`**: Type `su web-01` right in your Ubuntu terminal to jump into `web-01`'s interactive SSH shell (`exit` returns to your terminal); `su root` still falls back to normal local `su`.
- **Root-level fleet broadcast**: Run `pt run <cmd>`, `pt install <pkg>`, `pt schedule "<cron>" "<cmd>"`, or toggle `pt broadcast on` to execute commands across all 100+ servers in parallel.
- **TOFU Host Key Verification**: Verifies SSH host keys against `~/.parent-terminal/known_hosts` (Trust On First Use).

---

## Install / Build

### From Source (Go 1.22+)

```bash
git clone https://github.com/Binod231/Parent-Terminal.git
cd Parent-Terminal

# Linux / macOS
go build -o parent-terminal ./cmd/parent-terminal
sudo install -m 755 parent-terminal /usr/local/bin/parent-terminal

# Windows (PowerShell)
GOOS=windows GOARCH=amd64 go build -o parent-terminal.exe ./cmd/parent-terminal
```

---

## Use Your Own Ubuntu / PowerShell Terminal as Parent-Terminal (Recommended)

1. Install the shell hook once:
   ```bash
   parent-terminal install-shell
   source ~/.bashrc   # or restart your terminal
   ```
   *(For PowerShell, run `parent-terminal install-shell powershell` and restart PowerShell.)*

2. Unlock once per terminal session:
   ```bash
   pt unlock
   ```

3. Use **all** normal Ubuntu commands (`ls -la`, `git`, `vim`, `apt`, pipes, etc.) **plus** fleet commands from the exact same terminal:
   - `pt ls` — list all servers
   - `pt add` / `pt import servers.example.csv` / `pt import-ssh` — add or bulk-import 100+ servers
   - `su web-01` — switch into `web-01` interactively (`exit` returns to your Ubuntu terminal)
   - `pt cd @web` / `pt cd all` — scope commands to a group or all servers
   - `pt ping` — test SSH connectivity across all targeted servers
   - `pt run "uptime"` — run a command across all targeted servers
   - `pt install htop curl` — install packages across all targeted servers (`apt`, `dnf`, `yum`, `apk`, `pacman`)
   - `pt schedule "0 2 * * *" "/usr/local/bin/backup.sh"` — schedule a cron job on all targeted servers
   - `pt broadcast on` / `pt broadcast off` — toggle live broadcast mode so every command you type runs across all targeted servers

---

## Standalone Mode

You can also run `parent-terminal` directly without installing the shell hook. By default it runs in `local` mode (full OS commands work directly), and you can use `mode fleet` to toggle broadcast or `run <cmd>` / `! <cmd>` to execute on your servers.

---

## Contributing

Contributions are welcome! See [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines.
