package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/atotto/clipboard"
)

var writeClipboard = clipboard.WriteAll

func listKeys(sshDir string) []string {
	entries, err := os.ReadDir(sshDir)
	if err != nil {
		return nil
	}

	var keys []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || strings.HasSuffix(name, ".pub") {
			continue
		}
		if isPrivateKey(filepath.Join(sshDir, name)) {
			keys = append(keys, name)
		}
	}
	return keys
}

func isPrivateKey(path string) bool {
	content, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	if len(content) > 256 {
		content = content[:256]
	}
	header := string(content)
	return strings.Contains(header, "-----BEGIN") && strings.Contains(header, "PRIVATE KEY-----")
}

func (m *model) copyKeyToClipboard(keyName string, isPublic bool) error {
	fileName := keyName
	if isPublic {
		fileName += ".pub"
	}

	data, err := os.ReadFile(filepath.Join(m.sshDir, fileName))
	if err != nil {
		return fmt.Errorf("failed to read key file: %w", err)
	}
	if err := writeClipboard(strings.TrimSpace(string(data))); err != nil {
		return fmt.Errorf("failed to copy to clipboard: %w", err)
	}
	return nil
}

func (m *model) checkKeyExists(key string) error {
	if key == "" {
		return nil
	}

	var fullPath string
	if strings.HasPrefix(key, "~") {
		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("could not get home dir to resolve key: %w", err)
		}
		trimmed := strings.TrimPrefix(key, "~")
		if strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "\\") {
			trimmed = trimmed[1:]
		}
		fullPath = filepath.Join(home, trimmed)
	} else if filepath.IsAbs(key) {
		fullPath = key
	} else {
		fullPath = filepath.Join(m.sshDir, key)
		if _, err := os.Stat(fullPath); os.IsNotExist(err) {
			fullPath = key
		}
	}

	if _, err := os.Stat(fullPath); os.IsNotExist(err) {
		return fmt.Errorf("key file does not exist: %s", key)
	}
	return nil
}

func (m *model) generateKey(name string) error {
	if name == "" {
		return fmt.Errorf("key name is required")
	}
	for _, char := range name {
		if !((char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || char == '-' || char == '_') {
			return fmt.Errorf("invalid key name: only alphanumeric, hyphens, and underscores are allowed")
		}
	}

	path := filepath.Join(m.sshDir, name)
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("key already exists: %s", path)
	}

	cmd := exec.Command("ssh-keygen", "-t", "ed25519", "-f", path, "-N", "")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}

	if err := os.Chmod(path, 0600); err != nil {
		return fmt.Errorf("set private key permissions: %w", err)
	}
	if err := os.Chmod(path+".pub", 0644); err != nil {
		return fmt.Errorf("set public key permissions: %w", err)
	}
	return nil
}

func (m *model) fixPermissions() error {
	if err := os.Chmod(m.sshDir, 0700); err != nil {
		return err
	}
	if err := os.Chmod(m.sshConfig, 0600); err != nil {
		return err
	}
	if err := os.Chmod(m.authorizedKeys, 0600); err != nil {
		return err
	}
	if err := os.Chmod(m.knownHosts, 0644); err != nil {
		return err
	}

	entries, err := os.ReadDir(m.sshDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		path := filepath.Join(m.sshDir, entry.Name())
		if strings.HasSuffix(entry.Name(), ".pub") {
			err = os.Chmod(path, 0644)
		} else if entry.Name() != "known_hosts" && entry.Name() != "config" {
			err = os.Chmod(path, 0600)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
