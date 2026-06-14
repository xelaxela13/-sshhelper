package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func (m *model) checkInstallation() bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return true
	}
	execPath, err := os.Executable()
	if err != nil {
		return true
	}

	if filepath.Clean(execPath) == filepath.Join(home, ".local", "bin", "sshhelper") {
		return true
	}
	if _, err := os.Stat(filepath.Join(m.sshDir, ".sshhelper_skip_install")); err == nil {
		return true
	}
	return false
}

func (m *model) runInstallation() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("failed to get home directory: %w", err)
	}
	execPath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("failed to get current executable path: %w", err)
	}

	binDir := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(binDir, 0755); err != nil {
		return fmt.Errorf("failed to create destination directory: %w", err)
	}

	input, err := os.ReadFile(execPath)
	if err != nil {
		return fmt.Errorf("failed to read current executable: %w", err)
	}
	if err := atomicWriteFile(filepath.Join(binDir, "sshhelper"), input, 0755); err != nil {
		return fmt.Errorf("failed to write installed executable: %w", err)
	}

	if pathContainsDirectory(os.Getenv("PATH"), binDir) {
		return nil
	}

	exportLine := `export PATH="$HOME/.local/bin:$PATH"`
	profiles := []string{
		filepath.Join(home, ".zshrc"),
		filepath.Join(home, ".bashrc"),
		filepath.Join(home, ".bash_profile"),
	}

	configured := false
	for _, profile := range profiles {
		isActiveZsh := strings.Contains(os.Getenv("SHELL"), "zsh") && strings.HasSuffix(profile, ".zshrc")
		info, statErr := os.Stat(profile)
		if statErr != nil && !isActiveZsh {
			continue
		}

		var content []byte
		var perm os.FileMode = 0644
		if statErr == nil {
			content, err = os.ReadFile(profile)
			if err != nil {
				continue
			}
			perm = info.Mode().Perm()
		}

		if strings.Contains(string(content), ".local/bin") {
			configured = true
			continue
		}
		content = append(content, []byte("\n# Added by sshhelper installer\n"+exportLine+"\n")...)
		if err := atomicWriteFile(profile, content, perm); err == nil {
			configured = true
		}
	}

	if !configured {
		return fmt.Errorf("installed binary to ~/.local/bin/sshhelper, but could not configure PATH; add manually: %s", exportLine)
	}
	return nil
}

func pathContainsDirectory(pathValue, directory string) bool {
	for _, entry := range filepath.SplitList(pathValue) {
		if filepath.Clean(entry) == filepath.Clean(directory) {
			return true
		}
	}
	return false
}

func (m *model) skipInstallation() error {
	return atomicWriteFile(filepath.Join(m.sshDir, ".sshhelper_skip_install"), nil, 0600)
}
