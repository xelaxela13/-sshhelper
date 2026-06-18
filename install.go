package main

import (
	"errors"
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

	if isInstalledExecutable(home, execPath) {
		return true
	}
	if _, err := os.Stat(filepath.Join(m.sshDir, ".sshhelper_skip_install")); err == nil {
		return true
	}
	return false
}

func isInstalledExecutable(home, execPath string) bool {
	binDir := filepath.Join(home, ".local", "bin")
	cleanExecPath := filepath.Clean(execPath)
	if filepath.Dir(cleanExecPath) != filepath.Clean(binDir) {
		return false
	}

	executableName := filepath.Base(cleanExecPath)
	if executableName == "sshhelper" {
		return true
	}

	aliasTarget, err := os.Readlink(filepath.Join(binDir, "sshhelper"))
	if err != nil {
		return false
	}
	if !filepath.IsAbs(aliasTarget) {
		aliasTarget = filepath.Join(binDir, aliasTarget)
	}
	return filepath.Clean(aliasTarget) == cleanExecPath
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

	if err := installExecutable(home, execPath); err != nil {
		return err
	}

	binDir := filepath.Join(home, ".local", "bin")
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

func installExecutable(home, execPath string) error {
	binDir := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(binDir, 0755); err != nil {
		return fmt.Errorf("failed to create destination directory: %w", err)
	}

	executableName := filepath.Base(filepath.Clean(execPath))
	if executableName == "." || executableName == string(filepath.Separator) || executableName == "" {
		return fmt.Errorf("failed to determine executable file name")
	}

	input, err := os.ReadFile(execPath)
	if err != nil {
		return fmt.Errorf("failed to read current executable: %w", err)
	}

	destination := filepath.Join(binDir, executableName)
	if err := atomicWriteFile(destination, input, 0755); err != nil {
		return fmt.Errorf("failed to write installed executable: %w", err)
	}

	if executableName == "sshhelper" {
		return nil
	}
	if err := replaceSymlink(filepath.Join(binDir, "sshhelper"), executableName); err != nil {
		return fmt.Errorf("failed to create sshhelper alias: %w", err)
	}
	return nil
}

func replaceSymlink(path, target string) (err error) {
	dir := filepath.Dir(path)
	tempPath := filepath.Join(dir, "."+filepath.Base(path)+".link-tmp")
	if removeErr := os.Remove(tempPath); removeErr != nil && !os.IsNotExist(removeErr) {
		return removeErr
	}
	defer func() {
		removeErr := os.Remove(tempPath)
		if removeErr != nil && !os.IsNotExist(removeErr) {
			err = errors.Join(err, removeErr)
		}
	}()

	if err := os.Symlink(target, tempPath); err != nil {
		return err
	}
	if err := os.Rename(tempPath, path); err != nil {
		return err
	}

	dirHandle, err := os.Open(dir)
	if err != nil {
		return err
	}
	if err := dirHandle.Sync(); err != nil {
		return errors.Join(err, dirHandle.Close())
	}
	return dirHandle.Close()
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
