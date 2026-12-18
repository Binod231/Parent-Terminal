package sshclient

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Binod231/Parent-Terminal/internal/vault"
	"golang.org/x/crypto/ssh"
	"golang.org/x/term"
)

const (
	defaultDialTimeout = 10 * time.Second
	defaultConcurrency = 25
)

// Result holds the outcome of executing a command on a single server.
type Result struct {
	Server   vault.Server
	Stdout   string
	Stderr   string
	ExitCode int
	Err      error
	Duration time.Duration
}

// Connect establishes an authenticated SSH client to the target server.
func Connect(ctx context.Context, s vault.Server) (*ssh.Client, error) {
	cfg, err := buildClientConfig(s)
	if err != nil {
		return nil, err
	}

	addr := net.JoinHostPort(s.Host, fmt.Sprintf("%d", s.Port))
	dialer := net.Dialer{Timeout: defaultDialTimeout}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("dial %s: %w", addr, err)
	}

	c, chans, reqs, err := ssh.NewClientConn(conn, addr, cfg)
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("ssh handshake %s: %w", addr, err)
	}
	return ssh.NewClient(c, chans, reqs), nil
}

// InteractiveShell opens a full-screen interactive PTY session on the server
// and returns when the user exits the remote shell.
func InteractiveShell(ctx context.Context, s vault.Server) error {
	client, err := Connect(ctx, s)
	if err != nil {
		return err
	}
	defer client.Close()

	session, err := client.NewSession()
	if err != nil {
		return fmt.Errorf("new session: %w", err)
	}
	defer session.Close()

	fd := int(os.Stdin.Fd())
	width, height := 80, 24
	if term.IsTerminal(fd) {
		oldState, rawErr := term.MakeRaw(fd)
		if rawErr == nil {
			defer func() {
				_ = term.Restore(fd, oldState)
			}()
		}
		if w, h, sizeErr := term.GetSize(fd); sizeErr == nil {
			width, height = w, h
		}
	}

	modes := ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}
	if err := session.RequestPty("xterm-256color", height, width, modes); err != nil {
		return fmt.Errorf("request pty: %w", err)
	}

	stopResize := watchWindowResize(fd, session)
	defer stopResize()

	session.Stdin = os.Stdin
	session.Stdout = os.Stdout
	session.Stderr = os.Stderr

	if err := session.Shell(); err != nil {
		return fmt.Errorf("start shell: %w", err)
	}

	waitErr := session.Wait()
	if waitErr != nil {
		var exitErr *ssh.ExitError
		if errors.As(waitErr, &exitErr) {
			return nil
		}
	}
	return waitErr
}

// RunCommand executes a single non-interactive command on the server.
func RunCommand(ctx context.Context, s vault.Server, command string) Result {
	start := time.Now()
	res := Result{Server: s}

	client, err := Connect(ctx, s)
	if err != nil {
		res.Err = err
		res.ExitCode = -1
		res.Duration = time.Since(start)
		return res
	}
	defer client.Close()

	session, err := client.NewSession()
	if err != nil {
		res.Err = fmt.Errorf("new session: %w", err)
		res.ExitCode = -1
		res.Duration = time.Since(start)
		return res
	}
	defer session.Close()

	var stdoutBuf, stderrBuf bytes.Buffer
	session.Stdout = &stdoutBuf
	session.Stderr = &stderrBuf

	done := make(chan error, 1)
	go func() {
		done <- session.Run(command)
	}()

	select {
	case <-ctx.Done():
		_ = session.Signal(ssh.SIGKILL)
		res.Err = ctx.Err()
		res.ExitCode = -1
	case err := <-done:
		res.Stdout = stdoutBuf.String()
		res.Stderr = stderrBuf.String()
		if err != nil {
			var exitErr *ssh.ExitError
			if errors.As(err, &exitErr) {
				res.ExitCode = exitErr.ExitStatus()
			} else {
				res.ExitCode = -1
				res.Err = err
			}
		}
	}

	res.Duration = time.Since(start)
	return res
}

// RunParallel executes command concurrently across all servers using a worker pool.
func RunParallel(ctx context.Context, servers []vault.Server, command string, concurrency int) []Result {
	if concurrency <= 0 {
		concurrency = defaultConcurrency
	}
	if concurrency > len(servers) && len(servers) > 0 {
		concurrency = len(servers)
	}

	results := make([]Result, len(servers))
	jobs := make(chan int, len(servers))
	var wg sync.WaitGroup

	for w := 0; w < concurrency; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				results[idx] = RunCommand(ctx, servers[idx], command)
			}
		}()
	}

	for i := range servers {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	return results
}

func buildClientConfig(s vault.Server) (*ssh.ClientConfig, error) {
	var authMethods []ssh.AuthMethod

	if strings.EqualFold(s.AuthType, "key") && s.KeyPath != "" {
		signer, err := loadPrivateKey(s.KeyPath, s.Passphrase)
		if err != nil {
			return nil, err
		}
		authMethods = append(authMethods, ssh.PublicKeys(signer))
	}

	if s.Password != "" {
		authMethods = append(authMethods, ssh.Password(s.Password))
		authMethods = append(authMethods, ssh.KeyboardInteractive(
			func(_, _ string, questions []string, _ []bool) ([]string, error) {
				answers := make([]string, len(questions))
				for i := range questions {
					answers[i] = s.Password
				}
				return answers, nil
			},
		))
	}

	if len(authMethods) == 0 {
		return nil, fmt.Errorf("no authentication method configured for %s", s.Name)
	}

	hostKeyCB, err := tofuHostKeyCallback()
	if err != nil {
		return nil, fmt.Errorf("host key callback: %w", err)
	}

	return &ssh.ClientConfig{
		User:            s.User,
		Auth:            authMethods,
		HostKeyCallback: hostKeyCB,
		Timeout:         defaultDialTimeout,
	}, nil
}

func loadPrivateKey(keyPath, passphrase string) (ssh.Signer, error) {
	expanded := expandHome(keyPath)
	raw, err := os.ReadFile(expanded)
	if err != nil {
		return nil, fmt.Errorf("reading key %s: %w", expanded, err)
	}
	if passphrase != "" {
		return ssh.ParsePrivateKeyWithPassphrase(raw, []byte(passphrase))
	}
	return ssh.ParsePrivateKey(raw)
}

func expandHome(p string) string {
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[2:])
		}
	}
	return p
}

