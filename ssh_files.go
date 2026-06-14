package main

import (
	"fmt"
	"os"
)

func (m *model) ensureSSHFiles() error {
	if err := os.MkdirAll(m.sshDir, 0700); err != nil {
		return fmt.Errorf("failed to create SSH directory: %w", err)
	}
	if err := touch(m.sshConfig, 0600); err != nil {
		return fmt.Errorf("failed to create SSH config: %w", err)
	}
	if err := touch(m.authorizedKeys, 0600); err != nil {
		return fmt.Errorf("failed to create authorized_keys: %w", err)
	}
	if err := touch(m.knownHosts, 0644); err != nil {
		return fmt.Errorf("failed to create known_hosts: %w", err)
	}
	return nil
}

func touch(path string, perm os.FileMode) error {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		if err := atomicWriteFile(path, nil, perm); err != nil {
			return err
		}
	}
	return os.Chmod(path, perm)
}

func (m *model) reload() {
	m.hosts = parseSSHConfig(m.sshConfig)
	m.keys = listKeys(m.sshDir)
}
