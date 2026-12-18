package repl

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/Binod231/Parent-Terminal/internal/sshclient"
	"github.com/Binod231/Parent-Terminal/internal/vault"
	"golang.org/x/term"
)

// REPL runs the interactive parent-terminal shell.
type REPL struct {
	vault       *vault.Vault
	target      string
	mode        string // "local" (default: normal OS shell) or "fleet" (broadcast)
	concurrency int
	timeout     time.Duration
	confirm     bool
	reader      *bufio.Reader
}

// New creates a new interactive REPL bound to the unlocked vault.
func New(v *vault.Vault) *REPL {
	return &REPL{
		vault:       v,
		target:      "all",
		mode:        "local",
		concurrency: 25,
		timeout:     60 * time.Second,
		confirm:     true,
		reader:      bufio.NewReader(os.Stdin),
	}
}

// Run starts the interactive command loop until the user exits.
func (r *REPL) Run() error {
	fmt.Println("Parent-Terminal ready. Type 'help' for commands, 'ls' to list servers.")
	for {
		targets := r.vault.Filter(r.target)
		fmt.Printf("\nparent[%s (%d)]> ", r.target, len(targets))

		line, err := r.reader.ReadString('\n')
		if err != nil {
			fmt.Println()
			return nil
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		if strings.HasPrefix(line, "!") {
			cmd := strings.TrimSpace(strings.TrimPrefix(line, "!"))
			if cmd != "" {
				r.execFleet(cmd, false)
			}
			continue
		}

		fields := splitArgs(line)
		if len(fields) == 0 {
			continue
		}
		verb := strings.ToLower(fields[0])
		args := fields[1:]

		switch verb {
		case "exit", "quit":
			fmt.Println("Goodbye.")
			return nil
		case "help", "?":
			r.printHelp()
		case "ls", "servers":
			filter := ""
			if len(args) > 0 {
				filter = args[0]
			}
			r.listServers(filter)
		case "add":
			r.addServerInteractive()
		case "rm", "remove":
			if len(args) == 0 {
				fmt.Println("Usage: rm <server-name>")
				continue
			}
			if err := r.vault.RemoveServer(args[0]); err != nil {
				fmt.Printf("Error: %v\n", err)
			} else {
				fmt.Printf("Removed server '%s'.\n", args[0])
			}
		case "import":
			if len(args) == 0 {
				fmt.Println("Usage: import <servers.csv>")
				continue
			}
			added, updated, skipped, err := r.vault.ImportCSV(args[0])
			if err != nil {
				fmt.Printf("Import failed: %v\n", err)
			} else {
				fmt.Printf("Imported %d server(s), updated %d (%d unchanged/skipped).\n", added, updated, skipped)
			}
		case "import-ssh":
			cfgPath := ""
			if len(args) > 0 {
				cfgPath = args[0]
			} else {
				var pErr error
				cfgPath, pErr = vault.DefaultSSHConfigPath()
				if pErr != nil {
					fmt.Printf("Error: %v\n", pErr)
					continue
				}
			}
			added, skipped, err := r.vault.ImportSSHConfig(cfgPath)
			if err != nil {
				fmt.Printf("Import failed: %v\n", err)
			} else {
				fmt.Printf("Imported %d server(s) from %s (%d skipped).\n", added, cfgPath, skipped)
			}
		case "cd", "use-group", "scope":
			if len(args) == 0 {
				r.target = "all"
			} else {
				r.target = args[0]
			}
			fmt.Printf("Target scope set to '%s' (%d server(s)).\n", r.target, len(r.vault.Filter(r.target)))
		case "lcd":
			dir := ""
			if len(args) == 0 {
				dir, _ = os.UserHomeDir()
			} else {
				dir = args[0]
			}
			if err := os.Chdir(dir); err != nil {
				fmt.Printf("lcd: %v\n", err)
			}
		case "shell":
			r.InteractiveLocalShell()
		case "local":
			if len(args) == 0 {
				r.InteractiveLocalShell()
				continue
			}
			rawCmd := strings.TrimSpace(strings.TrimPrefix(line, fields[0]))
			r.RunLocal(rawCmd)
		case "mode":
			if len(args) == 0 {
				fmt.Printf("Current mode: %s (local = full OS terminal, fleet = broadcast)\n", r.mode)
				continue
			}
			m := strings.ToLower(args[0])
			if m == "local" || m == "fleet" {
				r.mode = m
				fmt.Printf("Mode set to '%s'.\n", r.mode)
			} else {
				fmt.Println("Usage: mode <local|fleet>")
			}
		case "su", "use", "ssh":
			if len(args) == 0 {
				fmt.Println("Usage: su <server-name-or-index>")
				continue
			}
			r.switchServer(args[0])
		case "ping", "check":
			r.execFleet("echo ok", false)
		case "install":
			if len(args) == 0 {
				fmt.Println("Usage: install <pkg1> [pkg2 ...]")
				continue
			}
			r.installPackages(args)
		case "schedule":
			if len(args) < 2 {
				fmt.Println(`Usage: schedule "<cron-expr>" "<command>"`)
				fmt.Println(`Example: schedule "0 2 * * *" "/usr/local/bin/backup.sh"`)
				continue
			}
			r.scheduleCron(args[0], strings.Join(args[1:], " "))
		case "run":
			if len(args) == 0 {
				fmt.Println("Usage: run <shell-command>")
				continue
			}
			rawCmd := strings.TrimSpace(strings.TrimPrefix(line, fields[0]))
			r.execFleet(rawCmd, false)
		case "set":
			r.handleSet(args)
		default:
			if r.mode == "fleet" {
				r.execFleet(line, r.confirm)
			} else {
				r.RunLocal(line)
			}
		}
	}
}

func (r *REPL) printHelp() {
	fmt.Print(`
Commands:
  ls [filter]                 List servers (all, @group, or name)
  add                         Add a new server to the encrypted vault
  rm <name>                   Remove a server from the vault
  import <file.csv>           Bulk-import servers (name,host,port,user,auth_type,secret,group)
  import-ssh [path]           Import servers from ~/.ssh/config (or custom path)
  su <name|#>                 Switch into a server's interactive shell ('exit' returns here)
  cd <all|@group|name>        Scope commands to all servers, a @group, or specific servers
  ping                        Test SSH connectivity to all targeted servers
  run <cmd>  (or !<cmd>)      Run a shell command across all targeted servers
  install <pkg...>            Install package(s) across all targeted servers (apt/dnf/yum/apk)
  schedule "<cron>" "<cmd>"   Add a cron job across all targeted servers
  mode <local|fleet>          Default 'local' runs normal OS commands; 'fleet' broadcasts
  local <cmd> / shell         Run local OS command or open full interactive OS shell
  lcd <dir>                   Change local working directory
  set concurrency <N>         Set parallel SSH worker count (default 25)
  set timeout <sec>           Set per-server command timeout in seconds (default 60)
  set confirm <on|off>        Toggle confirmation for direct commands (default on)
  exit                        Quit parent-terminal
`)
}

func (r *REPL) listServers(filter string) {
	var servers []vault.Server
	if filter == "" {
		servers = r.vault.Servers
	} else {
		servers = r.vault.Filter(filter)
	}
	if len(servers) == 0 {
		fmt.Println("No servers found. Use 'add' or 'import <file.csv>' to add servers.")
		return
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "#\tNAME\tGROUP\tTARGET\tAUTH")
	for i, s := range servers {
		fmt.Fprintf(w, "%d\t%s\t%s\t%s@%s:%d\t%s\n", i+1, s.Name, s.Group, s.User, s.Host, s.Port, s.AuthType)
	}
	_ = w.Flush()
}

func (r *REPL) addServerInteractive() {
	name := r.promptLine("Server name (alias): ")
	host := r.promptLine("Host / IP: ")
	portStr := r.promptLine("Port [22]: ")
	port := 22
	if portStr != "" {
		if p, err := strconv.Atoi(portStr); err == nil && p > 0 {
			port = p
		}
	}
	user := r.promptLine("Username [root]: ")
	if user == "" {
		user = "root"
	}
	group := r.promptLine("Group [default]: ")
	if group == "" {
		group = "default"
	}
	authType := strings.ToLower(r.promptLine("Auth type (password/key) [key]: "))
	if authType == "" {
		authType = "key"
	}

	s := vault.Server{
		Name:     name,
		Host:     host,
		Port:     port,
		User:     user,
		Group:    group,
		AuthType: authType,
	}

	if authType == "password" {
		s.Password = ReadPassword("SSH Password: ")
	} else {
		s.KeyPath = r.promptLine("Private key path [~/.ssh/id_ed25519]: ")
		if s.KeyPath == "" {
			s.KeyPath = "~/.ssh/id_ed25519"
		}
		s.Passphrase = ReadPassword("Key passphrase (leave empty if none): ")
	}

	if err := r.vault.AddServer(s); err != nil {
		fmt.Printf("Failed to add server: %v\n", err)
		return
	}
	fmt.Printf("Added server '%s' (%s@%s:%d).\n", s.Name, s.User, s.Host, s.Port)
}

// SwitchServer opens an interactive SSH session on the given server name or index.
func (r *REPL) SwitchServer(ref string) {
	r.switchServer(ref)
}

// ExecTarget runs a command across the given target filter without confirmation.
func (r *REPL) ExecTarget(target, command string) {
	r.target = target
	r.execFleet(command, false)
}

func (r *REPL) switchServer(ref string) {
	s, err := r.vault.GetServer(ref)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}
	fmt.Printf("Switching to %s (%s@%s:%d)... Type 'exit' to return to parent-terminal.\n", s.Name, s.User, s.Host, s.Port)
	if err := sshclient.InteractiveShell(context.Background(), s); err != nil {
		fmt.Printf("Session error: %v\n", err)
	}
	fmt.Printf("Returned to parent-terminal from %s.\n", s.Name)
}

func (r *REPL) installPackages(pkgs []string) {
	pkgList := strings.Join(pkgs, " ")
	cmd := fmt.Sprintf(
		`if command -v apt-get >/dev/null 2>&1; then DEBIAN_FRONTEND=noninteractive apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y %s; `+
			`elif command -v dnf >/dev/null 2>&1; then dnf install -y %s; `+
			`elif command -v yum >/dev/null 2>&1; then yum install -y %s; `+
			`elif command -v apk >/dev/null 2>&1; then apk add --no-cache %s; `+
			`elif command -v pacman >/dev/null 2>&1; then pacman -Sy --noconfirm %s; `+
			`else echo "No supported package manager found" >&2; exit 1; fi`,
		pkgList, pkgList, pkgList, pkgList, pkgList,
	)
	r.execFleet(cmd, r.confirm)
}

func (r *REPL) scheduleCron(cronExpr, jobCmd string) {
	entry := fmt.Sprintf("%s %s", cronExpr, jobCmd)
	escaped := strings.ReplaceAll(entry, `'`, `'\''`)
	cmd := fmt.Sprintf(`(crontab -l 2>/dev/null | grep -Fv '%s'; echo '%s') | crontab -`, escaped, escaped)
	r.execFleet(cmd, r.confirm)
}

func (r *REPL) execFleet(command string, askConfirm bool) {
	servers := r.vault.Filter(r.target)
	if len(servers) == 0 {
		fmt.Printf("No servers match target '%s'.\n", r.target)
		return
	}

	if askConfirm {
		ans := strings.ToLower(r.promptLine(fmt.Sprintf("Run '%s' on %d server(s) [%s]? [y/N]: ", command, len(servers), r.target)))
		if ans != "y" && ans != "yes" {
			fmt.Println("Cancelled.")
			return
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), r.timeout)
	defer cancel()

	fmt.Printf("Executing on %d server(s) (concurrency=%d)...\n", len(servers), r.concurrency)
	results := sshclient.RunParallel(ctx, servers, command, r.concurrency)

	okCount, failCount := 0, 0
	for _, res := range results {
		if res.Err == nil && res.ExitCode == 0 {
			okCount++
			fmt.Printf("\n[OK] %s (%s)\n", res.Server.Name, res.Duration.Round(time.Millisecond))
		} else {
			failCount++
			errDetail := fmt.Sprintf("exit %d", res.ExitCode)
			if res.Err != nil {
				errDetail = res.Err.Error()
			}
			fmt.Printf("\n[FAIL] %s (%s): %s\n", res.Server.Name, res.Duration.Round(time.Millisecond), errDetail)
		}
		if out := strings.TrimSpace(res.Stdout); out != "" {
			fmt.Println(out)
		}
		if errOut := strings.TrimSpace(res.Stderr); errOut != "" {
			fmt.Fprintf(os.Stderr, "stderr: %s\n", errOut)
		}
	}
	fmt.Printf("\n--- Summary: %d succeeded, %d failed (total %d) ---\n", okCount, failCount, len(results))
}

func (r *REPL) handleSet(args []string) {
	if len(args) < 2 {
		fmt.Printf("Current settings: concurrency=%d, timeout=%s, confirm=%v\n", r.concurrency, r.timeout, r.confirm)
		return
	}
	switch strings.ToLower(args[0]) {
	case "concurrency":
		if n, err := strconv.Atoi(args[1]); err == nil && n > 0 {
			r.concurrency = n
			fmt.Printf("concurrency = %d\n", n)
		} else {
			fmt.Println("Invalid concurrency value.")
		}
	case "timeout":
		if sec, err := strconv.Atoi(args[1]); err == nil && sec > 0 {
			r.timeout = time.Duration(sec) * time.Second
			fmt.Printf("timeout = %s\n", r.timeout)
		} else {
			fmt.Println("Invalid timeout value (seconds).")
		}
	case "confirm":
		val := strings.ToLower(args[1])
		r.confirm = val == "on" || val == "true" || val == "1"
		fmt.Printf("confirm = %v\n", r.confirm)
	default:
		fmt.Println("Unknown setting. Valid: concurrency, timeout, confirm")
	}
}

func (r *REPL) promptLine(label string) string {
	fmt.Print(label)
	s, _ := r.reader.ReadString('\n')
	return strings.TrimSpace(s)
}

// ListServers prints the server table filtered by target.
func (r *REPL) ListServers(filter string) {
	r.listServers(filter)
}

// AddServerInteractive prompts to add a new server to the vault.
func (r *REPL) AddServerInteractive() {
	r.addServerInteractive()
}

// InstallPackages installs packages on the given target filter without confirmation.
func (r *REPL) InstallPackages(target string, pkgs []string) {
	r.target = target
	prev := r.confirm
	r.confirm = false
	r.installPackages(pkgs)
	r.confirm = prev
}

// ScheduleCron schedules a cron job on the given target filter without confirmation.
func (r *REPL) ScheduleCron(target, cronExpr, jobCmd string) {
	r.target = target
	prev := r.confirm
	r.confirm = false
	r.scheduleCron(cronExpr, jobCmd)
	r.confirm = prev
}

// RunLocal executes a command in the local OS shell (bash/sh on Unix, PowerShell on Windows).
func (r *REPL) RunLocal(command string) {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("powershell", "-NoProfile", "-Command", command)
	} else {
		sh := os.Getenv("SHELL")
		if sh == "" {
			sh = "/bin/bash"
		}
		cmd = exec.Command(sh, "-c", command)
	}
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			_ = exitErr
			return
		}
		fmt.Fprintf(os.Stderr, "local shell error: %v\n", err)
	}
}

// InteractiveLocalShell launches a full interactive local OS shell with PT_SESSION_KEY exported.
func (r *REPL) InteractiveLocalShell() {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("powershell", "-NoProfile")
	} else {
		sh := os.Getenv("SHELL")
		if sh == "" {
			sh = "/bin/bash"
		}
		cmd = exec.Command(sh)
	}
	cmd.Env = append(os.Environ(),
		"PT_SESSION_KEY="+r.vault.KeyHex(),
		"PT_TARGET="+r.target,
	)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	fmt.Println("Entering local shell with Parent-Terminal session unlocked. Type 'exit' to return.")
	_ = cmd.Run()
}

// ReadPassword reads a password without echoing characters to the terminal.
func ReadPassword(prompt string) string {
	fmt.Fprint(os.Stderr, prompt)
	fd := int(os.Stdin.Fd())
	if term.IsTerminal(fd) {
		b, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		if err == nil {
			return string(b)
		}
	}
	r := bufio.NewReader(os.Stdin)
	s, _ := r.ReadString('\n')
	return strings.TrimSpace(s)
}

// splitArgs splits a command line respecting single and double quotes.
func splitArgs(input string) []string {
	var args []string
	var cur strings.Builder
	var quote rune

	for _, ch := range input {
		switch {
		case quote != 0:
			if ch == quote {
				quote = 0
			} else {
				cur.WriteRune(ch)
			}
		case ch == '\'' || ch == '"':
			quote = ch
		case ch == ' ' || ch == '\t':
			if cur.Len() > 0 {
				args = append(args, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(ch)
		}
	}
	if cur.Len() > 0 {
		args = append(args, cur.String())
	}
	return args
}

