package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Printf("Error getting user home directory: %v\n", err)
		os.Exit(1)
	}

	ti := textinput.New()
	ti.Focus()
	ti.CharLimit = 156
	ti.Width = 40

	m := &model{
		screen:         screenMain,
		sshDir:         filepath.Join(home, ".ssh"),
		sshConfig:      filepath.Join(home, ".ssh", "config"),
		authorizedKeys: filepath.Join(home, ".ssh", "authorized_keys"),
		knownHosts:     filepath.Join(home, ".ssh", "known_hosts"),
		textInput:      ti,
	}

	if err := m.ensureSSHFiles(); err != nil {
		fmt.Printf("Error initializing SSH files: %v\n", err)
		os.Exit(1)
	}
	m.reload()

	if !m.checkInstallation() {
		m.screen = screenInstallPrompt
	}

	p := tea.NewProgram(m, tea.WithAltScreen())

	if _, err := p.Run(); err != nil {
		fmt.Printf("Error running program: %v\n", err)
		os.Exit(1)
	}
}
