package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAtomicWriteFilePreservesOriginalOnRenameFailure(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "config")
	original := []byte("Host original\n")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}

	originalRename := renameFile
	renameFile = func(_, _ string) error {
		return errors.New("forced rename failure")
	}
	t.Cleanup(func() {
		renameFile = originalRename
	})

	if err := atomicWriteFile(path, []byte("Host replacement\n"), 0600); err == nil {
		t.Fatal("expected atomic write to fail")
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(original) {
		t.Fatalf("original file changed after failed atomic write: %q", got)
	}

	matches, err := filepath.Glob(filepath.Join(tmpDir, ".config.tmp-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Fatalf("temporary files were not cleaned up: %v", matches)
	}
}

func TestUpdateHostPreservesOriginalOnAtomicWriteFailure(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config")
	original := []byte("Host original\n    HostName example.com\n    User root\n")
	if err := os.WriteFile(configPath, original, 0600); err != nil {
		t.Fatal(err)
	}

	m := &model{sshConfig: configPath, sshDir: tmpDir}
	originalRename := renameFile
	renameFile = func(_, _ string) error {
		return errors.New("forced rename failure")
	}
	t.Cleanup(func() {
		renameFile = originalRename
	})

	err := m.updateHost("original", "updated", "updated.example.com", "admin", "")
	if err == nil {
		t.Fatal("expected update to fail")
	}

	got, readErr := os.ReadFile(configPath)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(got) != string(original) {
		t.Fatalf("original config changed after failed update:\n%s", got)
	}
}

func TestUpdateHostRejectsDuplicateAliasWithoutChangingConfig(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config")
	original := []byte(`Host first
    HostName first.example.com
    User root

Host second
    HostName second.example.com
    User root
`)
	if err := os.WriteFile(configPath, original, 0600); err != nil {
		t.Fatal(err)
	}

	m := &model{sshConfig: configPath, sshDir: tmpDir}
	if err := m.updateHost("first", "second", "updated.example.com", "admin", ""); err == nil {
		t.Fatal("expected duplicate alias error")
	}

	got, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(original) {
		t.Fatalf("config changed after rejected update:\n%s", got)
	}
}

func TestParseSSHConfig(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config")
	configContent := `
# A comment at the top

Host prod-server
    HostName 192.168.1.100
    User root
    IdentityFile ~/.ssh/prod_key

Host test-server
    HostName test.example.com
    User ubuntu
`
	if err := os.WriteFile(configPath, []byte(configContent), 0600); err != nil {
		t.Fatalf("failed to write config file: %v", err)
	}

	hosts := parseSSHConfig(configPath)
	if len(hosts) != 2 {
		t.Fatalf("expected 2 hosts, got %d", len(hosts))
	}

	if hosts[0].Alias != "prod-server" || hosts[0].HostName != "192.168.1.100" || hosts[0].User != "root" || hosts[0].Key != "~/.ssh/prod_key" {
		t.Errorf("unexpected first host content: %+v", hosts[0])
	}

	if hosts[1].Alias != "test-server" || hosts[1].HostName != "test.example.com" || hosts[1].User != "ubuntu" || hosts[1].Key != "" {
		t.Errorf("unexpected second host content: %+v", hosts[1])
	}
}

func TestDeleteHost(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config")
	configContent := `Host first-server
    HostName 1.1.1.1
    User root

Host second-server
    HostName 2.2.2.2
    User ubuntu

# Important global setting at the bottom
ServerAliveInterval 60
`
	if err := os.WriteFile(configPath, []byte(configContent), 0600); err != nil {
		t.Fatalf("failed to write config file: %v", err)
	}

	m := &model{
		sshConfig: configPath,
	}

	// Delete second-server (which is the last host)
	err := m.deleteHost("second-server")
	if err != nil {
		t.Fatalf("deleteHost failed: %v", err)
	}

	// Read updated content
	updatedContent, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("failed to read updated config: %v", err)
	}

	contentStr := string(updatedContent)

	// Verify first-server is still there
	if !strings.Contains(contentStr, "Host first-server") {
		t.Errorf("expected first-server to remain, but it was deleted")
	}

	// Verify second-server was deleted
	if strings.Contains(contentStr, "Host second-server") {
		t.Errorf("expected second-server to be deleted, but it is still there")
	}

	// Verify the important global setting at the bottom was NOT deleted! (This fixes the bug!)
	if !strings.Contains(contentStr, "ServerAliveInterval 60") {
		t.Errorf("CRITICAL BUG: global setting at the bottom was deleted!")
	}
}

func TestRenderConfig(t *testing.T) {
	m := &model{
		hosts: []sshHost{
			{Alias: "prod-server", HostName: "192.168.1.100", User: "root", Key: "~/.ssh/id_ed25519"},
			{Alias: "test-server", HostName: "192.168.1.101", User: "ubuntu", Key: ""},
		},
		cursor: 0,
	}
	out := m.renderConfig()
	t.Logf("Rendered config output:\n%s", out)
}

func TestRenderHelp(t *testing.T) {
	// 1. Help from main menu with cursor 0 (SSH Config)
	m := &model{
		previousScreen: screenMain,
		helpMainCursor: 0,
	}
	out := m.renderHelp()
	if !strings.Contains(out, "SSH Client Configuration") {
		t.Errorf("expected SSH Config help, got:\n%s", out)
	}

	// 2. Help from sub-screen (Keys)
	m = &model{
		previousScreen: screenKeys,
	}
	out = m.renderHelp()
	if !strings.Contains(out, "SSH Key Management") {
		t.Errorf("expected Keys help, got:\n%s", out)
	}

	// 3. Help for Fix Permissions (cursor 4 on Main Menu)
	m = &model{
		previousScreen: screenMain,
		helpMainCursor: 4,
	}
	out = m.renderHelp()
	if !strings.Contains(out, "Fix POSIX Permissions") {
		t.Errorf("expected Fix Permissions help, got:\n%s", out)
	}
}

func TestGenerateKey_Validation(t *testing.T) {
	m := &model{
		sshDir: "/tmp",
	}

	// Test invalid key names
	invalidNames := []string{
		"../../hack",
		"key.name",
		"key/name",
		"key;name",
		"key name",
	}

	for _, name := range invalidNames {
		err := m.generateKey(name)
		if err == nil {
			t.Errorf("expected error for invalid key name %q, but got nil", name)
		}
	}
}

func TestUpdateHost(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config")
	configContent := `Host first-server
    HostName 1.1.1.1
    User root
`
	if err := os.WriteFile(configPath, []byte(configContent), 0600); err != nil {
		t.Fatalf("failed to write config file: %v", err)
	}

	m := &model{
		sshConfig: configPath,
		sshDir:    tmpDir,
	}
	m.reload()

	// Update host (rename alias and change values)
	err := m.updateHost("first-server", "updated-server", "8.8.8.8", "admin", "id_rsa")
	if err != nil {
		t.Fatalf("updateHost failed: %v", err)
	}

	m.reload()
	if len(m.hosts) != 1 {
		t.Fatalf("expected 1 host, got %d", len(m.hosts))
	}

	h := m.hosts[0]
	if h.Alias != "updated-server" || h.HostName != "8.8.8.8" || h.User != "admin" || h.Key != "id_rsa" {
		t.Errorf("unexpected updated host values: %+v", h)
	}
}

func TestCheckKeyExists(t *testing.T) {
	tmpDir := t.TempDir()
	m := &model{
		sshDir: tmpDir,
	}

	// 1. Empty key should pass
	if err := m.checkKeyExists(""); err != nil {
		t.Errorf("expected empty key to pass, got: %v", err)
	}

	// 2. Non-existent key should fail
	if err := m.checkKeyExists("nonexistent_key"); err == nil {
		t.Errorf("expected nonexistent key to fail, but it passed")
	}

	// 3. Existing key in sshDir should pass
	keyPath := filepath.Join(tmpDir, "my_key")
	if err := os.WriteFile(keyPath, []byte(""), 0600); err != nil {
		t.Fatalf("failed to create dummy key: %v", err)
	}

	if err := m.checkKeyExists("my_key"); err != nil {
		t.Errorf("expected existing key in sshDir to pass, got: %v", err)
	}

	// 4. Absolute path to existing key should pass
	if err := m.checkKeyExists(keyPath); err != nil {
		t.Errorf("expected absolute path to existing key to pass, got: %v", err)
	}
}

func TestCopyKeyToClipboard(t *testing.T) {
	tmpDir := t.TempDir()
	m := &model{
		sshDir: tmpDir,
	}
	originalWriter := writeClipboard
	writeClipboard = func(string) error { return nil }
	t.Cleanup(func() {
		writeClipboard = originalWriter
	})

	// Create a dummy private and public key
	privKeyContent := "ssh-ed25519-private-content"
	pubKeyContent := "ssh-ed25519-public-content user@machine"

	if err := os.WriteFile(filepath.Join(tmpDir, "test_key"), []byte(privKeyContent), 0600); err != nil {
		t.Fatalf("failed to write private key: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "test_key.pub"), []byte(pubKeyContent), 0644); err != nil {
		t.Fatalf("failed to write public key: %v", err)
	}

	// Test public copy
	err := m.copyKeyToClipboard("test_key", true)
	if err != nil {
		t.Errorf("expected public key copy to pass, got: %v", err)
	}

	// Test private copy
	err = m.copyKeyToClipboard("test_key", false)
	if err != nil {
		t.Errorf("expected private key copy to pass, got: %v", err)
	}

	// Test copying non-existent key should fail
	err = m.copyKeyToClipboard("nonexistent", true)
	if err == nil {
		t.Errorf("expected copy of non-existent key to fail, but got nil")
	}
}

func TestKnownHostsParsingAndTruncating(t *testing.T) {
	// 1. Test truncateKey
	if res := truncateKey("ABC"); res != "ABC" {
		t.Errorf("expected small key to remain unchanged, got %q", res)
	}

	longKey := "AAAAABBBBBCCCCCDDDDD"
	res := truncateKey(longKey)
	if res != "AAAAABBB....CCCDDDDD" {
		t.Errorf("unexpected truncation result: %q", res)
	}

	// 2. Test parseKnownHostsFile
	tmpDir := t.TempDir()
	khPath := filepath.Join(tmpDir, "known_hosts")
	khContent := `
# A comment in known hosts
192.168.1.1 ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPxelaLaptopComment xela@laptop
|1|hash1|hash2 ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYAAAAIbmlzdHAyNTYAAABBBE=
`
	if err := os.WriteFile(khPath, []byte(khContent), 0600); err != nil {
		t.Fatalf("failed to write known hosts file: %v", err)
	}

	entries := parseKnownHostsFile(khPath)
	if len(entries) != 2 {
		t.Fatalf("expected 2 parsed entries, got %d", len(entries))
	}

	if entries[0].Host != "192.168.1.1" || entries[0].Type != "ssh-ed25519" || entries[0].Key != "AAAAC3NzaC1lZDI1NTE5AAAAIPxelaLaptopComment" || entries[0].Comment != "xela@laptop" {
		t.Errorf("unexpected first entry: %+v", entries[0])
	}
	if entries[0].Line != 3 {
		t.Errorf("expected first known_hosts entry on physical line 3, got %d", entries[0].Line)
	}

	if entries[1].Host != "|1|hash1|hash2" || entries[1].Type != "ecdsa-sha2-nistp256" || entries[1].Key != "AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYAAAAIbmlzdHAyNTYAAABBBE=" || entries[1].Comment != "" {
		t.Errorf("unexpected second entry: %+v", entries[1])
	}
	if entries[1].Line != 4 {
		t.Errorf("expected second known_hosts entry on physical line 4, got %d", entries[1].Line)
	}
}

func TestAuthorizedKeysParsingAndManagement(t *testing.T) {
	tmpDir := t.TempDir()
	akPath := filepath.Join(tmpDir, "authorized_keys")
	akContent := `
# A comment in authorized keys
ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABAQCx xela@laptop
command="echo hello" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPxela test@server
`
	if err := os.WriteFile(akPath, []byte(akContent), 0600); err != nil {
		t.Fatalf("failed to write authorized keys file: %v", err)
	}

	m := &model{
		authorizedKeys: akPath,
	}

	// 1. Test parsing
	entries := parseAuthorizedKeysFile(akPath)
	if len(entries) != 2 {
		t.Fatalf("expected 2 parsed entries, got %d", len(entries))
	}

	if entries[0].Type != "ssh-rsa" || entries[0].Key != "AAAAB3NzaC1yc2EAAAADAQABAAABAQCx" || entries[0].Comment != "xela@laptop" {
		t.Errorf("unexpected first entry: %+v", entries[0])
	}
	if entries[0].Line != 3 {
		t.Errorf("expected first authorized key on physical line 3, got %d", entries[0].Line)
	}

	if entries[1].Type != "ssh-ed25519" || entries[1].Key != "AAAAC3NzaC1lZDI1NTE5AAAAIPxela" || entries[1].Comment != "test@server" {
		t.Errorf("unexpected second entry: %+v", entries[1])
	}
	if entries[1].Line != 4 {
		t.Errorf("expected second authorized key on physical line 4, got %d", entries[1].Line)
	}

	// 2. Test adding key
	newKey := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPnewKey user@newhost"
	err := m.addAuthorizedKey(newKey)
	if err != nil {
		t.Fatalf("addAuthorizedKey failed: %v", err)
	}

	// Verify duplicate prevention
	err = m.addAuthorizedKey(newKey)
	if err == nil {
		t.Errorf("expected duplicate key error, but got nil")
	}

	// 3. Test deleting key
	err = m.deleteAuthorizedKey(newKey)
	if err != nil {
		t.Fatalf("deleteAuthorizedKey failed: %v", err)
	}

	// Read updated content and verify it was deleted
	entries = parseAuthorizedKeysFile(akPath)
	if len(entries) != 2 {
		t.Errorf("expected key to be deleted, but still found %d entries", len(entries))
	}
}

func TestListKeys_FiltersOnlyPrivateKeys(t *testing.T) {
	tmpDir := t.TempDir()
	// Write a valid private key
	validKeyContent := "-----BEGIN OPENSSH PRIVATE KEY-----\nbase64\n-----END OPENSSH PRIVATE KEY-----"
	if err := os.WriteFile(filepath.Join(tmpDir, "id_ed25519"), []byte(validKeyContent), 0600); err != nil {
		t.Fatalf("failed to write key: %v", err)
	}

	// Write a public key (should be excluded)
	if err := os.WriteFile(filepath.Join(tmpDir, "id_ed25519.pub"), []byte("ssh-ed25519 AAA..."), 0644); err != nil {
		t.Fatalf("failed to write key: %v", err)
	}

	// Write a non-key file (should be excluded)
	if err := os.WriteFile(filepath.Join(tmpDir, "some_text.txt"), []byte("This is just some text file."), 0644); err != nil {
		t.Fatalf("failed to write file: %v", err)
	}

	keys := listKeys(tmpDir)
	if len(keys) != 1 {
		t.Fatalf("expected 1 key, got %d", len(keys))
	}

	if keys[0] != "id_ed25519" {
		t.Errorf("expected key to be 'id_ed25519', got %q", keys[0])
	}
}

func TestInstallationWizard(t *testing.T) {
	tmpDir := t.TempDir()
	m := &model{
		sshDir: tmpDir,
	}

	// 1. checkInstallation should return false initially if not in ~/.local/bin
	// and skip file doesn't exist
	if m.checkInstallation() {
		// If running in some CI where it is actually installed, this might return true.
		// So we only test that skipInstallation works and forces it to true.
	}

	// 2. Test skipInstallation
	err := m.skipInstallation()
	if err != nil {
		t.Fatalf("skipInstallation failed: %v", err)
	}

	// 3. Now checkInstallation must return true
	if !m.checkInstallation() {
		t.Errorf("expected checkInstallation to be true after skip file created")
	}

	// 4. Test renderInstallPrompt
	prompt := m.renderInstallPrompt()
	if !strings.Contains(prompt, "SSH Helper Setup Wizard") {
		t.Errorf("expected wizard title in prompt, got:\n%s", prompt)
	}
}
