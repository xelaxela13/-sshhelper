package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstallExecutablePreservesNameAndCreatesAlias(t *testing.T) {
	home := t.TempDir()
	sourceDir := t.TempDir()
	source := filepath.Join(sourceDir, "sshhelper-linux-amd64")
	content := []byte("linux binary")
	if err := os.WriteFile(source, content, 0755); err != nil {
		t.Fatal(err)
	}

	if err := installExecutable(home, source); err != nil {
		t.Fatal(err)
	}

	binDir := filepath.Join(home, ".local", "bin")
	installed := filepath.Join(binDir, "sshhelper-linux-amd64")
	assertFileContent(t, installed, content)

	alias := filepath.Join(binDir, "sshhelper")
	target, err := os.Readlink(alias)
	if err != nil {
		t.Fatalf("sshhelper is not a symlink: %v", err)
	}
	if target != "sshhelper-linux-amd64" {
		t.Fatalf("unexpected symlink target: %q", target)
	}

	resolved, err := filepath.EvalSymlinks(alias)
	if err != nil {
		t.Fatal(err)
	}
	resolvedInfo, err := os.Stat(resolved)
	if err != nil {
		t.Fatal(err)
	}
	installedInfo, err := os.Stat(installed)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(resolvedInfo, installedInfo) {
		t.Fatalf("alias resolves to %q, expected %q", resolved, installed)
	}
	if !isInstalledExecutable(home, installed) || !isInstalledExecutable(home, alias) {
		t.Fatal("installed executable or alias was not recognized")
	}
}

func TestInstallExecutableUpdatesExistingBinaryAndAlias(t *testing.T) {
	home := t.TempDir()
	sourceDir := t.TempDir()
	source := filepath.Join(sourceDir, "sshhelper-linux-amd64")
	if err := os.WriteFile(source, []byte("version one"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := installExecutable(home, source); err != nil {
		t.Fatal(err)
	}

	alias := filepath.Join(home, ".local", "bin", "sshhelper")
	if err := os.Remove(alias); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(alias, []byte("old installer output"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("version two"), 0755); err != nil {
		t.Fatal(err)
	}

	if err := installExecutable(home, source); err != nil {
		t.Fatal(err)
	}

	installed := filepath.Join(home, ".local", "bin", "sshhelper-linux-amd64")
	assertFileContent(t, installed, []byte("version two"))
	target, err := os.Readlink(alias)
	if err != nil {
		t.Fatalf("old regular alias was not replaced with a symlink: %v", err)
	}
	if target != "sshhelper-linux-amd64" {
		t.Fatalf("unexpected updated symlink target: %q", target)
	}
}

func TestInstallExecutableNamedSSHHelperDoesNotCreateSelfSymlink(t *testing.T) {
	home := t.TempDir()
	sourceDir := t.TempDir()
	source := filepath.Join(sourceDir, "sshhelper")
	content := []byte("native binary")
	if err := os.WriteFile(source, content, 0755); err != nil {
		t.Fatal(err)
	}

	if err := installExecutable(home, source); err != nil {
		t.Fatal(err)
	}

	installed := filepath.Join(home, ".local", "bin", "sshhelper")
	info, err := os.Lstat(installed)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		t.Fatal("sshhelper binary must not be a symlink to itself")
	}
	assertFileContent(t, installed, content)
}

func TestIsInstalledExecutableRejectsUnrelatedLocalBinFile(t *testing.T) {
	home := t.TempDir()
	binDir := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(binDir, 0755); err != nil {
		t.Fatal(err)
	}
	unrelated := filepath.Join(binDir, "other-tool")
	if err := os.WriteFile(unrelated, []byte("other"), 0755); err != nil {
		t.Fatal(err)
	}

	if isInstalledExecutable(home, unrelated) {
		t.Fatal("unrelated executable must not be treated as installed sshhelper")
	}
}

func assertFileContent(t *testing.T, path string, expected []byte) {
	t.Helper()
	actual, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(actual) != string(expected) {
		t.Fatalf("unexpected content in %s: %q", path, actual)
	}
}
