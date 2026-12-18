package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/Binod231/Parent-Terminal/internal/repl"
	"github.com/Binod231/Parent-Terminal/internal/vault"
)

const version = "0.1.0"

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

	v := unlockOrCreateVault(*vaultPath)
	shell := repl.New(v)

	args := flag.Args()
	if len(args) > 0 {
		switch strings.ToLower(args[0]) {
		case "su", "use", "ssh":
			if len(args) < 2 {
				fmt.Fprintln(os.Stderr, "Usage: parent-terminal su <server-name-or-index>")
				os.Exit(1)
			}
			shell.SwitchServer(args[1])
			return
		case "run":
			runFS := flag.NewFlagSet("run", flag.ExitOnError)
			target := runFS.String("target", "all", "Target filter (all, @group, or server names)")
			_ = runFS.Parse(args[1:])
			cmdArgs := runFS.Args()
			if len(cmdArgs) == 0 {
				fmt.Fprintln(os.Stderr, "Usage: parent-terminal run [--target all|@group] <command>")
				os.Exit(1)
			}
			shell.ExecTarget(*target, strings.Join(cmdArgs, " "))
			return
		}
	}

	if err := shell.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func unlockOrCreateVault(vaultPath string) *vault.Vault {
	if !vault.Exists(vaultPath) {
		fmt.Printf("No vault found at %s. Creating a new encrypted vault.\n", vaultPath)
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
		fmt.Printf("Encrypted vault created at %s.\n", vaultPath)
		return v
	}

	pw := repl.ReadPassword("Master password: ")
	v, err := vault.Open(vaultPath, pw)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to open vault: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Vault unlocked (%d server(s) loaded).\n", len(v.Servers))
	return v
}
