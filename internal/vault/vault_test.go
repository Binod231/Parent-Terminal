package vault

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVaultCreateOpenAndWrongPassword(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "vault.enc")

	v, err := Create(path, "super-secret-master")
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	if err := v.AddServer(Server{
		Name:     "web-01",
		Host:     "10.0.0.1",
		Port:     22,
		User:     "root",
		AuthType: "password",
		Password: "srv-password",
		Group:    "web",
	}); err != nil {
		t.Fatalf("AddServer failed: %v", err)
	}

	if _, err := Open(path, "wrong-password"); err == nil {
		t.Fatal("expected error opening vault with wrong password")
	}

	reopened, err := Open(path, "super-secret-master")
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	if len(reopened.Servers) != 1 || reopened.Servers[0].Password != "srv-password" {
		t.Fatalf("unexpected reopened servers: %+v", reopened.Servers)
	}

	reopenedKey, err := OpenWithKey(path, reopened.KeyHex())
	if err != nil {
		t.Fatalf("OpenWithKey failed: %v", err)
	}
	if len(reopenedKey.Servers) != 1 || reopenedKey.Servers[0].Name != "web-01" {
		t.Fatalf("unexpected reopenedKey servers: %+v", reopenedKey.Servers)
	}
}

func TestVaultFilterGetAndRemove(t *testing.T) {
	dir := t.TempDir()
	v, err := Create(filepath.Join(dir, "vault.enc"), "pw")
	if err != nil {
		t.Fatal(err)
	}

	for _, s := range []Server{
		{Name: "web-01", Host: "10.0.0.1", User: "root", AuthType: "key", KeyPath: "~/.ssh/id_ed25519", Group: "web"},
		{Name: "web-02", Host: "10.0.0.2", User: "root", AuthType: "key", KeyPath: "~/.ssh/id_ed25519", Group: "web"},
		{Name: "db-01", Host: "10.0.0.3", User: "postgres", AuthType: "password", Password: "p", Group: "db"},
	} {
		if err := v.AddServer(s); err != nil {
			t.Fatal(err)
		}
	}

	if got := len(v.Filter("all")); got != 3 {
		t.Fatalf("expected 3 servers for all, got %d", got)
	}
	if got := len(v.Filter("@web")); got != 2 {
		t.Fatalf("expected 2 servers for @web, got %d", got)
	}
	if got := len(v.Filter("web-01,@db")); got != 2 {
		t.Fatalf("expected 2 servers for web-01,@db, got %d", got)
	}

	srv, err := v.GetServer("2")
	if err != nil || srv.Name != "web-02" {
		t.Fatalf("GetServer by index failed: %+v, err=%v", srv, err)
	}

	if err := v.RemoveServer("web-01"); err != nil {
		t.Fatalf("RemoveServer failed: %v", err)
	}
	if len(v.Servers) != 2 {
		t.Fatalf("expected 2 servers after removal, got %d", len(v.Servers))
	}
}

func TestImportCSV100Servers(t *testing.T) {
	dir := t.TempDir()
	v, err := Create(filepath.Join(dir, "vault.enc"), "pw")
	if err != nil {
		t.Fatal(err)
	}

	var b strings.Builder
	b.WriteString("name,host,port,user,auth_type,secret,group\n")
	for i := 1; i <= 105; i++ {
		grp := "web"
		if i > 70 {
			grp = "db"
		}
		b.WriteString(fmt.Sprintf("srv-%03d,10.0.1.%d,22,root,password,pass%d,%s\n", i, i, i, grp))
	}

	csvPath := filepath.Join(dir, "servers.csv")
	if err := os.WriteFile(csvPath, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}

	added, updated, skipped, err := v.ImportCSV(csvPath)
	if err != nil {
		t.Fatalf("ImportCSV failed: %v", err)
	}
	if added != 105 || updated != 0 || skipped != 0 {
		t.Fatalf("expected 105 added, 0 updated, 0 skipped; got %d added, %d updated, %d skipped", added, updated, skipped)
	}
	if got := len(v.Filter("@db")); got != 35 {
		t.Fatalf("expected 35 @db servers, got %d", got)
	}

	// Re-import with an updated password and an unchanged row.
	updatedCSV := "name,host,port,user,auth_type,secret,group\n" +
		"srv-001,10.0.1.1,22,root,password,new-secret-pw,web\n" +
		"srv-002,10.0.1.2,22,root,password,pass2,web\n"
	if err := os.WriteFile(csvPath, []byte(updatedCSV), 0o600); err != nil {
		t.Fatal(err)
	}
	added, updated, skipped, err = v.ImportCSV(csvPath)
	if err != nil {
		t.Fatalf("second ImportCSV failed: %v", err)
	}
	if added != 0 || updated != 1 || skipped != 1 {
		t.Fatalf("expected 0 added, 1 updated, 1 skipped; got %d added, %d updated, %d skipped", added, updated, skipped)
	}
	reopened, err := Open(filepath.Join(dir, "vault.enc"), "pw")
	if err != nil {
		t.Fatal(err)
	}
	srv, err := reopened.GetServer("srv-001")
	if err != nil {
		t.Fatal(err)
	}
	if srv.Password != "new-secret-pw" {
		t.Fatalf("expected updated password 'new-secret-pw', got %q", srv.Password)
	}
}

func TestImportSSHConfig(t *testing.T) {
	dir := t.TempDir()
	v, err := Create(filepath.Join(dir, "vault.enc"), "pw")
	if err != nil {
		t.Fatal(err)
	}

	cfg := `
Host *
  ServerAliveInterval 60

Host prod-web-01
  HostName 10.20.30.40
  User ubuntu
  Port 2222
  IdentityFile ~/.ssh/prod_key

Host prod-db-01
  HostName 10.20.30.50
`
	cfgPath := filepath.Join(dir, "ssh_config")
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}

	added, skipped, err := v.ImportSSHConfig(cfgPath)
	if err != nil {
		t.Fatalf("ImportSSHConfig failed: %v", err)
	}
	if added != 2 || skipped != 0 {
		t.Fatalf("expected 2 added, 0 skipped; got %d, %d", added, skipped)
	}

	s, err := v.GetServer("prod-web-01")
	if err != nil || s.Host != "10.20.30.40" || s.Port != 2222 || s.User != "ubuntu" {
		t.Fatalf("unexpected imported server: %+v, err=%v", s, err)
	}
}

