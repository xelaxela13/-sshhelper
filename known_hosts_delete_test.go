package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/textinput"
)

func TestDeleteKnownHostRemovesSelectedHashedLineSix(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "known_hosts")
	hashedLine := "|1|hash1|hash2 ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABAQtest"
	originalLines := []string{
		"# generated entries",
		"",
		"first.example ssh-ed25519 AAAAfirst",
		"# old server below",
		"fifth.example ssh-ed25519 AAAAfifth",
		hashedLine,
		"seventh.example ssh-ed25519 AAAAseventh",
	}
	if err := os.WriteFile(path, []byte(strings.Join(originalLines, "\n")+"\n"), 0600); err != nil {
		t.Fatal(err)
	}

	model := &model{knownHosts: path}
	if err := model.deleteKnownHostLine(6, hashedLine); err != nil {
		t.Fatal(err)
	}

	actual, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	expectedLines := append(append([]string{}, originalLines[:5]...), originalLines[6:]...)
	expected := strings.Join(expectedLines, "\n") + "\n"
	if string(actual) != expected {
		t.Fatalf("wrong known_hosts content after deleting line 6:\n--- expected ---\n%s--- actual ---\n%s", expected, actual)
	}
}

func TestDeleteKnownHostPreservesCRLF(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "known_hosts")
	target := "second.example ssh-rsa AAAAsecond"
	original := "first.example ssh-ed25519 AAAAfirst\r\n" + target + "\r\nthird.example ssh-ed25519 AAAAthird\r\n"
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}

	model := &model{knownHosts: path}
	if err := model.deleteKnownHostLine(2, target); err != nil {
		t.Fatal(err)
	}

	actual, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	expected := "first.example ssh-ed25519 AAAAfirst\r\nthird.example ssh-ed25519 AAAAthird\r\n"
	if string(actual) != expected {
		t.Fatalf("CRLF content changed unexpectedly: %q", actual)
	}
}

func TestDeleteKnownHostRejectsStaleSelection(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "known_hosts")
	current := "changed.example ssh-ed25519 AAAAchanged\n"
	if err := os.WriteFile(path, []byte(current), 0600); err != nil {
		t.Fatal(err)
	}

	model := &model{knownHosts: path}
	err := model.deleteKnownHostLine(1, "old.example ssh-ed25519 AAAAold")
	if err == nil {
		t.Fatal("expected stale selection error")
	}

	actual, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(actual) != current {
		t.Fatalf("stale deletion changed the file: %q", actual)
	}
}

func TestKnownHostsDeleteActionStoresPhysicalLine(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "known_hosts")
	target := "|1|hash1|hash2 ssh-rsa AAAAtarget"
	content := "# one\n\n# three\nfirst ssh-ed25519 AAAAfirst\n# five\n" + target + "\n"
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}

	input := textinput.New()
	model := &model{
		screen:     screenKnownHosts,
		cursor:     1,
		knownHosts: path,
		textInput:  input,
	}
	model.startDeleteInput()

	if model.deleteTargetLine != 6 {
		t.Fatalf("expected selected physical line 6, got %d", model.deleteTargetLine)
	}
	if model.deleteTargetRaw != target {
		t.Fatalf("unexpected selected raw line: %q", model.deleteTargetRaw)
	}
	if model.inputAction != actionDeleteKnownHost {
		t.Fatalf("unexpected input action: %v", model.inputAction)
	}
}
