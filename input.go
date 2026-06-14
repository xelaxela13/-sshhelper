package main

import (
	"fmt"
	"os/exec"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *model) updateInput(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok {
		switch key.String() {
		case "esc":
			m.screen = screenMain
			m.textInput.Blur()
			m.inputAction = actionNone
			m.deleteTargetLine = 0
			m.deleteTargetRaw = ""
			m.status = ""
			return m, nil
		case "enter":
			return m.handleInputSubmit()
		}
	}

	var cmd tea.Cmd
	m.textInput, cmd = m.textInput.Update(msg)
	return m, cmd
}

func (m *model) handleEnter() (tea.Model, tea.Cmd) {
	switch m.screen {
	case screenMain:
		switch m.cursor {
		case 0:
			m.screen = screenConfig
		case 1:
			m.screen = screenKeys
		case 2:
			m.screen = screenAuthorizedKeys
		case 3:
			m.screen = screenKnownHosts
		case 4:
			m.afterPermissionFix()
		case 5:
			return m, tea.Quit
		}
		m.cursor = 0
	case screenConfig:
		if len(m.hosts) > 0 && m.cursor < len(m.hosts) {
			cmd := exec.Command("ssh", m.hosts[m.cursor].Alias)
			return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
				return sshFinishedMsg{err: err}
			})
		}
	case screenKeys, screenAuthorizedKeys, screenKnownHosts, screenInput, screenHelp, screenInstallPrompt:
		return m, nil
	}
	return m, nil
}

func (m *model) handleInputSubmit() (tea.Model, tea.Cmd) {
	value := strings.TrimSpace(m.textInput.Value())

	switch m.inputAction {
	case actionAddHostAlias:
		if value == "" {
			m.afterAction(fmt.Errorf("alias cannot be empty"), "")
			return m, nil
		}
		if m.hostExists(value) {
			m.afterAction(fmt.Errorf("host alias already exists: %s", value), "")
			return m, nil
		}
		m.tmpAlias = value
		m.startInput("HostName or IP address (e.g. 192.168.1.50)", actionAddHostHostName)
	case actionAddHostHostName:
		if value == "" {
			m.afterAction(fmt.Errorf("hostname/IP cannot be empty"), "")
			return m, nil
		}
		m.tmpHost = value
		m.startInput("User (e.g. root)", actionAddHostUser)
	case actionAddHostUser:
		if value == "" {
			m.afterAction(fmt.Errorf("user cannot be empty"), "")
			return m, nil
		}
		m.tmpUser = value
		m.startInput("IdentityFile (optional, name of key or full path)", actionAddHostKey)
	case actionAddHostKey:
		m.tmpKey = value
		if err := m.checkKeyExists(value); err != nil {
			m.afterAction(err, "")
			return m, nil
		}
		m.afterAction(m.addHost(m.tmpAlias, m.tmpHost, m.tmpUser, m.tmpKey), successStyle.Render("Host added successfully"))
	case actionEditHostAlias:
		if value == "" {
			m.afterAction(fmt.Errorf("alias cannot be empty"), "")
			return m, nil
		}
		if value != m.editTargetAlias && m.hostExists(value) {
			m.afterAction(fmt.Errorf("host alias already exists: %s", value), "")
			return m, nil
		}
		m.tmpAlias = value
		host := m.hostByAlias(m.editTargetAlias)
		m.startInputWithDefault("HostName or IP address (e.g. 192.168.1.50)", host.HostName, actionEditHostHostName)
	case actionEditHostHostName:
		if value == "" {
			m.afterAction(fmt.Errorf("hostname/IP cannot be empty"), "")
			return m, nil
		}
		m.tmpHost = value
		host := m.hostByAlias(m.editTargetAlias)
		m.startInputWithDefault("User (e.g. root)", host.User, actionEditHostUser)
	case actionEditHostUser:
		if value == "" {
			m.afterAction(fmt.Errorf("user cannot be empty"), "")
			return m, nil
		}
		m.tmpUser = value
		host := m.hostByAlias(m.editTargetAlias)
		m.startInputWithDefault("IdentityFile (optional, name of key or full path)", host.Key, actionEditHostKey)
	case actionEditHostKey:
		m.tmpKey = value
		if err := m.checkKeyExists(value); err != nil {
			m.afterAction(err, "")
			return m, nil
		}
		m.afterAction(m.updateHost(m.editTargetAlias, m.tmpAlias, m.tmpHost, m.tmpUser, m.tmpKey), successStyle.Render("Host updated successfully"))
	case actionAddAuthorizedKey:
		m.afterAction(m.addAuthorizedKey(value), successStyle.Render("Public key authorized successfully"))
	case actionDeleteAuthorizedKey:
		m.afterAction(m.deleteAuthorizedKey(m.deleteTargetRaw), successStyle.Render("Authorized key deleted successfully"))
	case actionDeleteHost:
		m.afterAction(m.deleteHost(value), successStyle.Render("Host deleted successfully"))
	case actionGenerateKey:
		m.afterAction(m.generateKey(value), successStyle.Render("SSH Key generated successfully"))
	case actionScanKnownHost:
		m.afterAction(m.scanKnownHost(value), successStyle.Render("Host scanned & added successfully"))
	case actionDeleteKnownHost:
		m.afterAction(
			m.deleteKnownHostLine(m.deleteTargetLine, m.deleteTargetRaw),
			successStyle.Render(fmt.Sprintf("Line %d deleted from known_hosts", m.deleteTargetLine)),
		)
	case actionNone:
		return m, nil
	}
	return m, nil
}

func (m *model) hostByAlias(alias string) sshHost {
	for _, host := range m.hosts {
		if host.Alias == alias {
			return host
		}
	}
	return sshHost{}
}

func (m *model) startInputWithDefault(label, value string, action inputAction) {
	m.screen = screenInput
	m.textInput.Placeholder = label
	m.textInput.SetValue(value)
	m.textInput.Focus()
	m.inputAction = action
}

func (m *model) startInput(label string, action inputAction) {
	m.startInputWithDefault(label, "", action)
}

func (m *model) afterAction(err error, success string) {
	if err != nil {
		m.status = errorStyle.Render(err.Error())
	} else {
		m.status = success
	}
	m.screen = screenMain
	m.cursor = 0
	m.inputAction = actionNone
	m.deleteTargetLine = 0
	m.deleteTargetRaw = ""
	m.textInput.Blur()
	m.reload()
}

func (m *model) currentItemsCount() int {
	switch m.screen {
	case screenMain:
		return 6
	case screenConfig:
		return max(1, len(m.hosts))
	case screenKeys:
		return max(1, len(m.keys))
	case screenAuthorizedKeys:
		return max(1, len(parseAuthorizedKeysFile(m.authorizedKeys)))
	case screenKnownHosts:
		return max(1, len(parseKnownHostsFile(m.knownHosts)))
	case screenInput, screenHelp, screenInstallPrompt:
		return 1
	}
	return 1
}

func (m *model) afterPermissionFix() {
	if err := m.fixPermissions(); err != nil {
		m.status = errorStyle.Render(fmt.Sprintf("Failed to fix permissions: %v", err))
		return
	}
	m.status = successStyle.Render("Permissions fixed successfully")
}
