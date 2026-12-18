//go:build windows

package sshclient

import "golang.org/x/crypto/ssh"

func watchWindowResize(_ int, _ *ssh.Session) func() {
	return func() {}
}

