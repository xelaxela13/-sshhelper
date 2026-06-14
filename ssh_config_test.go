package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSSHConfigDocumentRoundTripIsByteExact(t *testing.T) {
	original := []byte("# header\r\nInclude conf.d/*\r\n\r\nHost = \"server\" backup\r\n\tHostName = example.com\r\n\tProxyCommand ssh -W %h:%p jump\r\n\tUnknownFutureOption value with spaces\r\n")
	document := parseSSHConfigDocument(original)
	if !bytes.Equal(document.bytes(), original) {
		t.Fatalf("parse and serialize changed the untouched document:\nwant: %q\ngot:  %q", original, document.bytes())
	}
}

func TestParseSSHConfigIndexesAllDirectives(t *testing.T) {
	config := []byte(`Include ~/.ssh/conf.d/*

Host prod prod-backup *.internal !blocked
    HostName prod.example.com
    User deploy
    Port 2222
    IdentityFile ~/.ssh/prod
    IdentityFile ~/.ssh/fallback
    CertificateFile ~/.ssh/prod-cert.pub
    ProxyJump bastion
    ProxyCommand ssh -W %h:%p gateway
    LocalForward 127.0.0.1:5432 db:5432
    RemoteForward 8022 localhost:22
    DynamicForward 1080
    AddKeysToAgent confirm
    SetEnv FOO=bar BAZ=qux
`)

	hosts := parseSSHConfigData(config)
	if len(hosts) != 1 {
		t.Fatalf("expected one host, got %d", len(hosts))
	}

	host := hosts[0]
	if host.Alias != "prod" {
		t.Fatalf("expected display alias prod, got %q", host.Alias)
	}
	expectedPatterns := []string{"prod", "prod-backup", "*.internal", "!blocked"}
	if !slices.Equal(host.Patterns, expectedPatterns) {
		t.Fatalf("unexpected host patterns: %#v", host.Patterns)
	}
	if host.HostName != "prod.example.com" || host.User != "deploy" || host.Key != "~/.ssh/prod" {
		t.Fatalf("unexpected primary host values: %+v", host)
	}

	expectedDirectives := []string{
		"hostname", "user", "port", "identityfile", "identityfile",
		"certificatefile", "proxyjump", "proxycommand", "localforward",
		"remoteforward", "dynamicforward", "addkeystoagent", "setenv",
	}
	var actualDirectives []string
	for _, directive := range host.Directives {
		actualDirectives = append(actualDirectives, directive.Keyword)
	}
	if !slices.Equal(actualDirectives, expectedDirectives) {
		t.Fatalf("unexpected directives:\nwant: %#v\ngot:  %#v", expectedDirectives, actualDirectives)
	}
}

func TestUpdateHostPreservesUnknownDirectivesCommentsAndSections(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config")
	original := `# Global configuration
Include ~/.ssh/conf.d/*

Host old backup *.internal !blocked
	HostName = old.example.com
    User old-user
    Port 2222
    IdentityFile ~/.ssh/old
    IdentityFile ~/.ssh/fallback
    CertificateFile ~/.ssh/old-cert.pub
    ProxyJump bastion
    ProxyCommand ssh -W %h:%p gateway
    LocalForward 127.0.0.1:5432 db:5432
    RemoteForward 8022 localhost:22
    DynamicForward 1080
    AddKeysToAgent confirm
    SetEnv FOO=bar BAZ=qux
    # This comment must remain exactly here.

Match host *.internal exec "test -f ~/.ssh/enabled"
    User match-user
`
	if err := os.WriteFile(configPath, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}

	model := &model{sshConfig: configPath, sshDir: tmpDir}
	if err := model.updateHost("old", "new", "new.example.com", "new-user", "~/.ssh/new"); err != nil {
		t.Fatal(err)
	}

	expected := strings.Replace(original, "Host old backup", "Host new backup", 1)
	expected = strings.Replace(expected, "HostName = old.example.com", "HostName = new.example.com", 1)
	expected = strings.Replace(expected, "User old-user", "User new-user", 1)
	expected = strings.Replace(expected, "IdentityFile ~/.ssh/old", "IdentityFile ~/.ssh/new", 1)

	actual, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(actual) != expected {
		t.Fatalf("lossless update changed unrelated config lines:\n--- expected ---\n%s--- actual ---\n%s", expected, actual)
	}
}

func TestUpdateHostAddsMissingManagedDirectivesBeforeSectionBoundary(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config")
	original := `Host minimal
    ProxyJump bastion

Match all
    ForwardAgent no
`
	if err := os.WriteFile(configPath, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}

	model := &model{sshConfig: configPath, sshDir: tmpDir}
	if err := model.updateHost("minimal", "minimal", "minimal.example.com", "deploy", ""); err != nil {
		t.Fatal(err)
	}

	expected := `Host minimal
    ProxyJump bastion
    HostName minimal.example.com
    User deploy

Match all
    ForwardAgent no
`
	actual, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(actual) != expected {
		t.Fatalf("unexpected config after adding missing directives:\n--- expected ---\n%s--- actual ---\n%s", expected, actual)
	}
}

func TestUpdateHostPreservesCRLF(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config")
	original := "Host windows\r\n\tHostName old.example.com\r\n\tUser root\r\n\tPort 2200\r\n"
	if err := os.WriteFile(configPath, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}

	model := &model{sshConfig: configPath, sshDir: tmpDir}
	if err := model.updateHost("windows", "windows", "new.example.com", "admin", ""); err != nil {
		t.Fatal(err)
	}

	actual, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	expected := "Host windows\r\n\tHostName new.example.com\r\n\tUser admin\r\n\tPort 2200\r\n"
	if string(actual) != expected {
		t.Fatalf("CRLF formatting was not preserved: %q", actual)
	}
}

func TestUpdateHostPreservesAdditionalAliases(t *testing.T) {
	document := parseSSHConfigDocument([]byte("Host primary secondary *.example !blocked\n    HostName old\n    User root\n"))
	if err := document.updateHost("primary", "renamed", "new", "admin", ""); err != nil {
		t.Fatal(err)
	}

	expected := "Host renamed secondary *.example !blocked\n    HostName new\n    User admin\n"
	if string(document.bytes()) != expected {
		t.Fatalf("unexpected multi-pattern update:\n%s", document.bytes())
	}
}

func TestParseSSHConfigHidesWildcardOnlyBlocksFromHostList(t *testing.T) {
	config := []byte(`Host *
    ServerAliveInterval 30
    ForwardAgent no

Host concrete *.example
    HostName concrete.example.com
    User deploy
`)

	hosts := parseSSHConfigData(config)
	if len(hosts) != 1 {
		t.Fatalf("expected only the concrete host in the UI list, got %#v", hosts)
	}
	if hosts[0].Alias != "concrete" {
		t.Fatalf("unexpected concrete alias: %q", hosts[0].Alias)
	}
	if hosts[0].Line != 5 {
		t.Fatalf("expected concrete Host header on physical line 5, got %d", hosts[0].Line)
	}

	document := parseSSHConfigDocument(config)
	if len(document.hosts) != 2 {
		t.Fatalf("wildcard block must remain indexed for lossless writes, got %d blocks", len(document.hosts))
	}
}

func TestUpdateHostWithEmptyKeyPreservesExistingIdentityFiles(t *testing.T) {
	document := parseSSHConfigDocument([]byte(`Host server
    HostName old.example.com
    User root
    IdentityFile ~/.ssh/primary
    IdentityFile ~/.ssh/fallback
`))

	if err := document.updateHost("server", "server", "new.example.com", "admin", ""); err != nil {
		t.Fatal(err)
	}

	actual := string(document.bytes())
	if !strings.Contains(actual, "    IdentityFile ~/.ssh/primary\n") ||
		!strings.Contains(actual, "    IdentityFile ~/.ssh/fallback\n") {
		t.Fatalf("empty key input removed manually configured identities:\n%s", actual)
	}
}
