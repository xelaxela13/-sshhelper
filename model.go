package main

import (
	"fmt"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type screen int

const (
	screenMain screen = iota
	screenConfig
	screenKeys
	screenAuthorizedKeys
	screenKnownHosts
	screenInput
	screenHelp
	screenInstallPrompt
)

type inputAction int

const (
	actionNone inputAction = iota
	actionAddHostAlias
	actionAddHostHostName
	actionAddHostUser
	actionAddHostKey
	actionEditHostAlias
	actionEditHostHostName
	actionEditHostUser
	actionEditHostKey
	actionAddAuthorizedKey
	actionDeleteAuthorizedKey
	actionDeleteHost
	actionGenerateKey
	actionScanKnownHost
	actionDeleteKnownHost
)

type model struct {
	screen screen
	cursor int
	status string

	textInput   textinput.Model
	inputAction inputAction

	tmpAlias         string
	tmpHost          string
	tmpUser          string
	tmpKey           string
	editTargetAlias  string
	deleteTargetRaw  string
	deleteTargetLine int
	previousScreen   screen
	helpMainCursor   int

	sshDir         string
	sshConfig      string
	authorizedKeys string
	knownHosts     string

	hosts []sshHost
	keys  []string
}

type sshFinishedMsg struct {
	err error
}

var titleStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))
var selectedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("212")).Bold(true)
var mutedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
var errorStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
var successStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("46"))

func (m *model) Init() tea.Cmd {
	return nil
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.screen == screenInput {
		return m.updateInput(msg)
	}
	if m.screen == screenInstallPrompt {
		return m.updateInstallPrompt(msg)
	}
	if m.screen == screenHelp {
		return m.updateHelp(msg)
	}

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "esc":
			m.screen = screenMain
			m.cursor = 0
			m.status = ""
		case "h":
			m.previousScreen = m.screen
			if m.screen == screenMain {
				m.helpMainCursor = m.cursor
			}
			m.screen = screenHelp
			m.status = ""
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if itemCount := m.currentItemsCount(); m.cursor < itemCount-1 {
				m.cursor++
			}
		case "enter":
			return m.handleEnter()
		case "a":
			if m.screen == screenConfig {
				m.startInput("Alias name (e.g. prod-server)", actionAddHostAlias)
			} else if m.screen == screenAuthorizedKeys {
				m.startInput("Paste public key to authorize", actionAddAuthorizedKey)
			}
		case "e":
			if m.screen == screenConfig && m.cursor < len(m.hosts) {
				host := m.hosts[m.cursor]
				m.editTargetAlias = host.Alias
				m.startInputWithDefault("Alias name (e.g. prod-server)", host.Alias, actionEditHostAlias)
			}
		case "d":
			m.startDeleteInput()
		case "g":
			if m.screen == screenKeys {
				m.startInput("Key name (only alphanumeric, hyphens, underscores)", actionGenerateKey)
			}
		case "c":
			m.copySelectedKey(true)
		case "C":
			m.copySelectedKey(false)
		case "s":
			if m.screen == screenKnownHosts {
				m.startInput("Host/IP to scan & add", actionScanKnownHost)
			}
		case "f":
			m.afterPermissionFix()
		}
	case sshFinishedMsg:
		if msg.err != nil {
			m.status = errorStyle.Render(fmt.Sprintf("SSH connection failed: %v", msg.err))
		} else {
			m.status = successStyle.Render("SSH session closed")
		}
		return m, tea.ClearScreen
	}
	return m, nil
}

func (m *model) updateInstallPrompt(msg tea.Msg) (tea.Model, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}

	switch key.String() {
	case "ctrl+c", "q", "Q":
		return m, tea.Quit
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < 2 {
			m.cursor++
		}
	case "enter":
		switch m.cursor {
		case 0:
			if err := m.runInstallation(); err != nil {
				m.status = errorStyle.Render(err.Error())
			} else {
				m.status = successStyle.Render("Installed to ~/.local/bin with the sshhelper alias. Please restart terminal to apply PATH changes!")
			}
			m.screen = screenMain
			m.cursor = 0
		case 1:
			if err := m.skipInstallation(); err != nil {
				m.status = errorStyle.Render(err.Error())
			} else {
				m.status = successStyle.Render("Installation skipped. We won't ask again.")
			}
			m.screen = screenMain
			m.cursor = 0
		case 2:
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m *model) updateHelp(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok {
		if key.String() == "ctrl+c" {
			return m, tea.Quit
		}
		m.screen = m.previousScreen
		m.status = ""
	}
	return m, nil
}

func (m *model) startDeleteInput() {
	switch m.screen {
	case screenConfig:
		if m.cursor < len(m.hosts) {
			m.startInputWithDefault("Confirm alias to delete", m.hosts[m.cursor].Alias, actionDeleteHost)
		}
	case screenAuthorizedKeys:
		entries := parseAuthorizedKeysFile(m.authorizedKeys)
		if m.cursor < len(entries) {
			entry := entries[m.cursor]
			m.deleteTargetRaw = entry.RawLine
			label := entry.Comment
			if label == "" {
				label = entry.Type
			}
			m.startInputWithDefault("Confirm deletion of this key (press Enter)", label, actionDeleteAuthorizedKey)
		}
	case screenKnownHosts:
		entries := parseKnownHostsFile(m.knownHosts)
		if m.cursor < len(entries) {
			entry := entries[m.cursor]
			m.deleteTargetLine = entry.Line
			m.deleteTargetRaw = entry.RawLine
			m.startInputWithDefault(
				fmt.Sprintf("Confirm deletion of known_hosts line %d (press Enter)", entry.Line),
				fmt.Sprintf("%d", entry.Line),
				actionDeleteKnownHost,
			)
		}
	case screenMain, screenKeys, screenInput, screenHelp, screenInstallPrompt:
		return
	}
}

func (m *model) copySelectedKey(public bool) {
	if m.screen != screenKeys || m.cursor >= len(m.keys) {
		return
	}

	keyName := m.keys[m.cursor]
	if err := m.copyKeyToClipboard(keyName, public); err != nil {
		m.status = errorStyle.Render(err.Error())
		return
	}
	keyType := "Private"
	if public {
		keyType = "Public"
	}
	m.status = successStyle.Render(fmt.Sprintf("%s key for '%s' copied to clipboard", keyType, keyName))
}
