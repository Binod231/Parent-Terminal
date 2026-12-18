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

## Switching Between Servers

Once your vault is unlocked (`pt unlock`), you can jump into any server's interactive SSH shell and switch to another server in seconds:

1. **Enter a server** by name (or by its index from `pt ls` using `pt su <index>`):
   ```bash
   su web-01
   # or: pt su web-01
   # or: pt su 1
   ```
2. **Return to your local terminal** when you're done on `web-01`:
   ```bash
   exit
   ```
3. **Switch to another server**:
   ```bash
   su db-01
   ```

> **Note:** `su root` (or any username not in your vault) automatically falls back to your normal local OS `su` command.

---

## Run Commands Across All Servers (Fleet & Broadcast)

Right after `pt unlock`, your target scope defaults to `all` servers. From your normal terminal, you can run commands across all servers (or a specific `@group`) in two ways:

### Option 1: One-off Fleet Commands (`pt run`, `pt install`, `pt schedule`)

```bash
pt cd all                 # target all servers (default)
pt ping                   # test SSH connectivity across all servers
pt run "uptime"           # run any command on all servers in parallel
pt run "df -h"            # check disk usage on all servers
pt install htop curl      # install packages across all servers (apt, dnf, yum, apk, pacman)
pt schedule "0 2 * * *" "/usr/local/bin/backup.sh"   # add a cron job on all servers
```

To target only a specific group or list of servers:

```bash
pt cd @web                # scope all future fleet commands to group "web"
pt run "systemctl status nginx"

# Or override per command with --target:
pt run --target @db "pg_isready"
pt run --target web-01,db-01 "whoami"
```

### Option 2: Live Broadcast Mode (`pt broadcast on`)

Turn on broadcast mode so **every** command you type in your terminal runs across all targeted servers automatically:

```bash
pt cd all                 # or: pt cd @web
pt broadcast on
uptime                    # runs on all targeted servers
ls -la /var/log           # runs on all targeted servers
pt broadcast off          # return to normal local terminal
```

*(Note: `pt`, `su`, `exit`, and `clear` stay local even when broadcast mode is on.)*

---

## Standalone Mode

You can also run `parent-terminal` directly without installing the shell hook. By default it runs in `local` mode (full OS commands work directly), and you can use `mode fleet` to toggle broadcast or `run <cmd>` / `! <cmd>` to execute on your servers.

---

## Contributing

Contributions are welcome! See [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines.
