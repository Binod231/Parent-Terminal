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

# Linux / macOS (builds the binary and installs it to /usr/local/bin/)
go build -o parent-terminal ./cmd/parent-terminal
sudo install -m 755 parent-terminal /usr/local/bin/parent-terminal

# Windows (PowerShell)
GOOS=windows GOARCH=amd64 go build -o parent-terminal.exe ./cmd/parent-terminal
```

> **Note:** Make sure you install only the compiled `parent-terminal` binary into `/usr/local/bin/parent-terminal`, not the `Parent-Terminal/` repository folder itself.

---

## Quick Start (Recommended)

1. **Install the shell hook once:**
   ```bash
   parent-terminal install-shell
   source ~/.bashrc   # or restart your terminal
   ```
   *(For Zsh: `parent-terminal install-shell zsh && source ~/.zshrc`. For PowerShell: `parent-terminal install-shell powershell` and restart PowerShell.)*

2. **Create / unlock your encrypted vault (once per terminal session):**
   ```bash
   pt unlock
   ```
   On first run, this creates `~/.parent-terminal/vault.enc` and asks you to set a master password. To lock the session again, run `pt lock`.

3. **Add your servers** (single or bulk — see below), then check them:
   ```bash
   pt ls
   pt ping
   ```

---

## Managing Servers (Add, Bulk Import, List, Remove)

### Add a Single Server

```bash
pt add
```

This runs an interactive prompt asking for:
- **Name** (server alias, e.g. `web-01`)
- **Host** (IP address or hostname, e.g. `192.168.1.10`)
- **Port** (default: `22`)
- **User** (default: `root`)
- **Auth type** (`key` for SSH private key path such as `~/.ssh/id_ed25519`, or `password`)
- **Group** (optional tag for targeting, e.g. `web`, `db`; default: `default`)

### Add Servers in Bulk (CSV File)

```bash
pt import servers.example.csv
```

#### CSV File Format

The CSV file uses 7 columns (see [`servers.example.csv`](servers.example.csv)):

```csv
name,host,port,user,auth_type,secret,group
web-01,192.168.1.10,22,root,key,~/.ssh/id_ed25519,web
web-02,192.168.1.11,22,root,key,~/.ssh/id_ed25519,web
db-01,192.168.1.20,22,root,password,your-ssh-password,db
```

| Column | Required | Default | Description |
| :--- | :--- | :--- | :--- |
| `name` | Yes | — | Unique server alias (used by `su <name>`, `pt rm <name>`, etc.) |
| `host` | Yes | — | IP address or hostname |
| `port` | No | `22` | SSH port |
| `user` | No | `root` | SSH username |
| `auth_type` | No | `password` | `key` or `password` |
| `secret` | No | `""` | Path to private key (when `auth_type=key`) or password (when `auth_type=password`) |
| `group` | No | `default` | Group name for `@group` targeting (e.g. `pt cd @web`) |

- The header row (`name,host,...`) is optional.
- Existing or invalid rows are skipped, and the command prints how many servers were imported and skipped.

### Add Servers in Bulk (from `~/.ssh/config`)

```bash
pt import-ssh
# or specify a custom SSH config file:
pt import-ssh /path/to/ssh_config
```

### List Servers

```bash
pt ls          # list all servers
pt ls @web     # list servers in group "web"
```

### Remove a Server (or Multiple Servers)

Remove a single server by name (`rm` and `remove` are aliases):

```bash
pt rm web-01
# or
pt remove web-01
```

To remove multiple servers in bulk from bash:

```bash
for s in web-01 web-02 db-01; do pt rm "$s"; done
```

To wipe all servers and reset the vault completely, delete `~/.parent-terminal/vault.enc` and run `pt unlock` again.

---

## Fleet & SSH Commands

Use **all** normal OS commands (`ls -la`, `git`, `vim`, `apt`, pipes, etc.) **plus** fleet commands from the exact same terminal:

- `su web-01` — switch into `web-01` interactively (`exit` returns to your Ubuntu terminal; `su root` still runs local `su`)
- `pt cd @web` / `pt cd all` — scope fleet commands to a group, comma-separated server names, or `all`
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
