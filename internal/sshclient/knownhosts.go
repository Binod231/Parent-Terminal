package sshclient

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

var knownHostsMu sync.Mutex

// defaultKnownHostsPath returns ~/.parent-terminal/known_hosts.
func defaultKnownHostsPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".parent-terminal", "known_hosts"), nil
}

// tofuHostKeyCallback implements Trust-On-First-Use (TOFU) host key verification
// backed by ~/.parent-terminal/known_hosts.
func tofuHostKeyCallback() (ssh.HostKeyCallback, error) {
	khPath, err := defaultKnownHostsPath()
	if err != nil {
		return nil, err
	}

	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		knownHostsMu.Lock()
		defer knownHostsMu.Unlock()

		if err := os.MkdirAll(filepath.Dir(khPath), 0o700); err != nil {
			return fmt.Errorf("creating known_hosts dir: %w", err)
		}
		if _, err := os.Stat(khPath); os.IsNotExist(err) {
			f, createErr := os.OpenFile(khPath, os.O_CREATE|os.O_WRONLY, 0o600)
			if createErr != nil {
				return fmt.Errorf("creating known_hosts: %w", createErr)
			}
			_ = f.Close()
		}

		cb, err := knownhosts.New(khPath)
		if err != nil {
			return fmt.Errorf("loading known_hosts: %w", err)
		}

		err = cb(hostname, remote, key)
		if err == nil {
			return nil
		}

		var keyErr *knownhosts.KeyError
		if errors.As(err, &keyErr) {
			// If Want is empty, the host is not yet known -> Trust On First Use.
			if len(keyErr.Want) == 0 {
				line := knownhosts.Line([]string{knownhosts.Normalize(hostname)}, key)
				f, openErr := os.OpenFile(khPath, os.O_APPEND|os.O_WRONLY, 0o600)
				if openErr != nil {
					return fmt.Errorf("opening known_hosts for append: %w", openErr)
				}
				defer f.Close()
				if _, writeErr := fmt.Fprintln(f, line); writeErr != nil {
					return fmt.Errorf("recording host key: %w", writeErr)
				}
				return nil
			}
			return fmt.Errorf("HOST KEY VERIFICATION FAILED for %s (possible MITM): %w", hostname, err)
		}

		return err
	}, nil
}

