package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKnownHostsTableShowsPhysicalLine106(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "known_hosts")

	lines := make([]string, 105)
	for index := range lines {
		lines[index] = fmt.Sprintf("# comment %d", index+1)
	}
	lines = append(lines, "example.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAITest")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0600); err != nil {
		t.Fatal(err)
	}

	model := &model{knownHosts: path}
	output := model.renderKnownHosts()
	if !strings.Contains(output, " 106 example.com") {
		t.Fatalf("known_hosts table does not show physical line 106:\n%s", output)
	}
}

func TestAuthorizedKeysTableShowsPhysicalLineNumbers(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "authorized_keys")
	content := "\n# owner\n\nssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAITest user@example\n"
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}

	model := &model{authorizedKeys: path}
	output := model.renderAuthorizedKeys()
	if !strings.Contains(output, "   4 ssh-ed25519") {
		t.Fatalf("authorized_keys table does not show physical line 4:\n%s", output)
	}
}

func TestSSHConfigTableShowsHostHeaderLineNumbers(t *testing.T) {
	model := &model{
		hosts: []sshHost{{
			Line:     106,
			Alias:    "production",
			HostName: "prod.example.com",
			User:     "deploy",
		}},
	}

	output := model.renderConfig()
	if !strings.Contains(output, " 106 production") {
		t.Fatalf("SSH config table does not show Host header line 106:\n%s", output)
	}
}

func TestLineNumberWidthSupportsLargeFiles(t *testing.T) {
	if width := lineNumberWidth(9); width != 4 {
		t.Fatalf("expected minimum LINE width 4, got %d", width)
	}
	if width := lineNumberWidth(100000); width != 6 {
		t.Fatalf("expected six-column width, got %d", width)
	}
}
