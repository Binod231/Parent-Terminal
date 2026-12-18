package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/Binod231/Parent-Terminal/internal/repl"
	"github.com/Binod231/Parent-Terminal/internal/shell"
	"github.com/Binod231/Parent-Terminal/internal/vault"
)

const version = "0.2.0"

func main() {
	defaultPath, err := vault.DefaultPath()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	vaultPath := flag.String("vault", defaultPath, "Path to encrypted server vault")
	showVersion := flag.Bool("version", false, "Print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("parent-terminal v%s\n", version)
		return
	}

	args := flag.Args()
	if len(args) > 0 {
		switch strings.ToLower(args[0]) {
		case "init":
			sh := "bash"
			if len(args) > 1 {
				sh = args[1]
			}
			script, err := shell.InitScript(sh, "")
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", err)
				os.Exit(1)
			}
			fmt.Print(script)
			return
		case "install-shell":
			sh := ""
			if len(args) > 1 {
				sh = args[1]
			}
			rcPath, err := shell.InstallHook(sh)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", err)
				os.Exit(1)
			}
			fmt.Printf("Installed Parent-Terminal shell integration in %s\n", rcPath)
			fmt.Println("Restart your terminal (or source the file), then run 'pt unlock' once per session.")
			return
		case "names", "groups":
			keyHex := strings.TrimSpace(os.Getenv("PT_SESSION_KEY"))
			if keyHex == "" || !vault.Exists(*vaultPath) {
				return
			}
			v, err := vault.OpenWithKey(*vaultPath, keyHex)
			if err != nil {
				return
			}
			if strings.EqualFold(args[0], "names") {
				for _, s := range v.Servers {
					fmt.Println(s.Name)
				}
				return
			}
			seen := make(map[string]bool)
			for _, s := range v.Servers {
				if s.Group != "" && !seen[s.Group] {
					seen[s.Group] = true
					fmt.Println("@" + s.Group)
				}
			}
			return
		}
	}

	v := unlockOrCreateVault(*vaultPath, len(args) > 0 && strings.EqualFold(args[0], "unlock"))
	r := repl.New(v)

	if len(args) > 0 {
		if handled := handleSubcommand(v, r, args); handled {
			return
		}
	}

	if err := r.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func handleSubcommand(v *vault.Vault, r *repl.REPL, args []string) bool {
	verb := strings.ToLower(args[0])
	rest := args[1:]

	switch verb {
	case "unlock":
		fs := flag.NewFlagSet("unlock", flag.ExitOnError)
		shMode := fs.String("shell", "posix", "Shell output format (posix or powershell)")
		_ = fs.Parse(rest)
		if strings.EqualFold(*shMode, "powershell") {
			fmt.Printf("$env:PT_SESSION_KEY = %q\n", v.KeyHex())
		} else {
			fmt.Printf("export PT_SESSION_KEY=%q\n", v.KeyHex())
		}
		fmt.Fprintf(os.Stderr, "Parent-Terminal unlocked (%d server(s) loaded).\n", len(v.Servers))
		return true

	case "has":
		if len(rest) == 0 {
			os.Exit(1)
		}
		if _, err := v.GetServer(rest[0]); err != nil {
			os.Exit(1)
		}
		return true

	case "ls", "servers":
		filter := ""
		if len(rest) > 0 {
			filter = rest[0]
		}
		r.ListServers(filter)
		return true

	case "add":
		r.AddServerInteractive()
		return true

	case "rm", "remove":
		if len(rest) == 0 {
			fmt.Fprintln(os.Stderr, "Usage: parent-terminal rm <server-name>")
			os.Exit(1)
		}
		if err := v.RemoveServer(rest[0]); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Removed server '%s'.\n", rest[0])
		return true

	case "import":
		if len(rest) == 0 {
			fmt.Fprintln(os.Stderr, "Usage: parent-terminal import <servers.csv>")
			os.Exit(1)
		}
		added, updated, skipped, err := v.ImportCSV(rest[0])
		if err != nil {
			fmt.Fprintf(os.Stderr, "Import failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Imported %d server(s), updated %d (%d unchanged/skipped).\n", added, updated, skipped)
		return true

	case "import-ssh":
		cfgPath := ""
		if len(rest) > 0 {
			cfgPath = rest[0]
		} else {
			var pErr error
			cfgPath, pErr = vault.DefaultSSHConfigPath()
			if pErr != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", pErr)
				os.Exit(1)
			}
		}
		added, skipped, err := v.ImportSSHConfig(cfgPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Import failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Imported %d server(s) from %s (%d skipped).\n", added, cfgPath, skipped)
		return true

	case "su", "use", "ssh":
		if len(rest) == 0 {
			fmt.Fprintln(os.Stderr, "Usage: parent-terminal su <server-name-or-index>")
			os.Exit(1)
		}
		r.SwitchServer(rest[0])
		return true

	case "ping", "check":
		fs := flag.NewFlagSet("ping", flag.ExitOnError)
		target := fs.String("target", defaultTarget(), "Target filter (all, @group, or server names)")
		_ = fs.Parse(rest)
		r.ExecTarget(*target, "echo ok")
		return true

	case "run":
		fs := flag.NewFlagSet("run", flag.ExitOnError)
		target := fs.String("target", defaultTarget(), "Target filter (all, @group, or server names)")
		_ = fs.Parse(rest)
		cmdArgs := fs.Args()
		if len(cmdArgs) == 0 {
			fmt.Fprintln(os.Stderr, "Usage: parent-terminal run [--target all|@group] <command>")
			os.Exit(1)
		}
		r.ExecTarget(*target, strings.Join(cmdArgs, " "))
		return true

	case "install":
		fs := flag.NewFlagSet("install", flag.ExitOnError)
		target := fs.String("target", defaultTarget(), "Target filter (all, @group, or server names)")
		_ = fs.Parse(rest)
		pkgs := fs.Args()
		if len(pkgs) == 0 {
			fmt.Fprintln(os.Stderr, "Usage: parent-terminal install [--target all|@group] <pkg1> [pkg2 ...]")
			os.Exit(1)
		}
		r.InstallPackages(*target, pkgs)
		return true

	case "schedule":
		fs := flag.NewFlagSet("schedule", flag.ExitOnError)
		target := fs.String("target", defaultTarget(), "Target filter (all, @group, or server names)")
		_ = fs.Parse(rest)
		sArgs := fs.Args()
		if len(sArgs) < 2 {
			fmt.Fprintln(os.Stderr, `Usage: parent-terminal schedule [--target all|@group] "<cron>" "<command>"`)
			os.Exit(1)
		}
		r.ScheduleCron(*target, sArgs[0], strings.Join(sArgs[1:], " "))
		return true
	}

	return false
}

func defaultTarget() string {
	if t := strings.TrimSpace(os.Getenv("PT_TARGET")); t != "" {
		return t
	}
	return "all"
}

func unlockOrCreateVault(vaultPath string, quiet bool) *vault.Vault {
	if !vault.Exists(vaultPath) {
		fmt.Fprintf(os.Stderr, "No vault found at %s. Creating a new encrypted vault.\n", vaultPath)
		pw1 := repl.ReadPassword("Create master password: ")
		pw2 := repl.ReadPassword("Confirm master password: ")
		if pw1 == "" || pw1 != pw2 {
			fmt.Fprintln(os.Stderr, "Passwords did not match or were empty.")
			os.Exit(1)
		}
		v, err := vault.Create(vaultPath, pw1)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to create vault: %v\n", err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "Encrypted vault created at %s.\n", vaultPath)
		return v
	}

	if sessionKey := strings.TrimSpace(os.Getenv("PT_SESSION_KEY")); sessionKey != "" {
		if v, err := vault.OpenWithKey(vaultPath, sessionKey); err == nil {
			return v
		}
	}

	pw := repl.ReadPassword("Master password: ")
	v, err := vault.Open(vaultPath, pw)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to open vault: %v\n", err)
		os.Exit(1)
	}
	if !quiet {
		fmt.Fprintf(os.Stderr, "Vault unlocked (%d server(s) loaded).\n", len(v.Servers))
	}
	return v
}
