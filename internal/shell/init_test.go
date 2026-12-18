package shell

import (
	"strings"
	"testing"
)

func TestInitScript(t *testing.T) {
	for _, sh := range []string{"bash", "zsh", "powershell"} {
		out, err := InitScript(sh, "/usr/local/bin/parent-terminal")
		if err != nil {
			t.Fatalf("InitScript(%q) error: %v", sh, err)
		}
		if !strings.Contains(out, "PT_SESSION_KEY") {
			t.Fatalf("InitScript(%q) missing PT_SESSION_KEY", sh)
		}
	}

	if _, err := InitScript("fish", "parent-terminal"); err == nil {
		t.Fatal("expected error for unsupported shell")
	}
}
