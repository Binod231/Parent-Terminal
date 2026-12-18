package vault

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// DefaultSSHConfigPath returns ~/.ssh/config.
func DefaultSSHConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".ssh", "config"), nil
}

// ImportSSHConfig parses an OpenSSH config file and imports concrete Host entries.
func (v *Vault) ImportSSHConfig(configPath string) (added int, skipped int, err error) {
	f, err := os.Open(configPath)
	if err != nil {
		return 0, 0, fmt.Errorf("opening ssh config: %w", err)
	}
	defer f.Close()

	var current *Server
	flush := func() {
		if current == nil || current.Name == "" || strings.ContainsAny(current.Name, "*?") {
			return
		}
		if current.Host == "" {
			current.Host = current.Name
		}
		if current.User == "" {
			current.User = "root"
		}
		if current.Port == 0 {
			current.Port = 22
		}
		if current.KeyPath == "" {
			current.KeyPath = "~/.ssh/id_ed25519"
		}
		current.AuthType = "key"
		if current.Group == "" {
			current.Group = "ssh-config"
		}
		if addErr := v.AddServer(*current); addErr != nil {
			skipped++
		} else {
			added++
		}
	}

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if idx := strings.Index(line, "#"); idx >= 0 {
			line = strings.TrimSpace(line[:idx])
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		key := strings.ToLower(fields[0])
		val := strings.Join(fields[1:], " ")

		switch key {
		case "host":
			flush()
			current = &Server{Name: fields[1]}
		case "hostname":
			if current != nil {
				current.Host = val
			}
		case "user":
			if current != nil {
				current.User = val
			}
		case "port":
			if current != nil {
				if p, convErr := strconv.Atoi(val); convErr == nil && p > 0 {
					current.Port = p
				}
			}
		case "identityfile":
			if current != nil {
				current.KeyPath = val
			}
		}
	}
	flush()

	if err := scanner.Err(); err != nil {
		return added, skipped, fmt.Errorf("reading ssh config: %w", err)
	}
	return added, skipped, nil
}

