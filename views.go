package main

import (
	"fmt"
	"strings"
)

func (m *model) View() string {
	if m.screen == screenInstallPrompt {
		return m.renderInstallPrompt()
	}
	if m.screen == screenHelp {
		return m.renderHelp()
	}

	var b strings.Builder
	b.WriteString(titleStyle.Render("SSH Manager"))
	b.WriteString("\n\n")

	switch m.screen {
	case screenMain:
		b.WriteString(m.renderMenu([]string{"SSH config", "Keys", "Authorized keys", "Known hosts", "Fix permissions", "Exit"}))
	case screenConfig:
		b.WriteString(m.renderConfig())
	case screenKeys:
		b.WriteString(m.renderKeys())
	case screenAuthorizedKeys:
		b.WriteString(m.renderAuthorizedKeys())
	case screenKnownHosts:
		b.WriteString(m.renderKnownHosts())
	case screenInput:
		b.WriteString(m.renderInput())
	case screenHelp, screenInstallPrompt:
		return b.String()
	}

	b.WriteString("\n\n")
	switch m.screen {
	case screenMain:
		b.WriteString(mutedStyle.Render("↑/↓ or j/k — navigate | enter — select | h — help | q — quit"))
	case screenConfig:
		b.WriteString(mutedStyle.Render("↑/↓ or j/k — navigate | enter — connect via SSH | a — add | e — edit | d — delete | h — help | esc — back | q — quit"))
	case screenKeys:
		b.WriteString(mutedStyle.Render("↑/↓ or j/k — navigate | c/C — copy public/private key | g — generate | h — help | esc — back | q — quit"))
	case screenAuthorizedKeys:
		b.WriteString(mutedStyle.Render("↑/↓ or j/k — navigate | a — add key | d — delete | h — help | esc — back | q — quit"))
	case screenKnownHosts:
		b.WriteString(mutedStyle.Render("↑/↓ or j/k — navigate | s — scan & add | d — delete | h — help | esc — back | q — quit"))
	case screenInput:
		b.WriteString(mutedStyle.Render("enter — submit | esc — cancel"))
	case screenHelp, screenInstallPrompt:
		// These screens return before the shared footer is rendered.
	}

	if m.status != "" {
		b.WriteString("\n\n")
		b.WriteString(m.status)
	}
	return b.String()
}

func (m *model) renderMenu(items []string) string {
	var b strings.Builder
	for i, item := range items {
		if i == m.cursor {
			b.WriteString(selectedStyle.Render("> " + item))
		} else {
			b.WriteString("  " + item)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func (m *model) renderConfig() string {
	var b strings.Builder
	b.WriteString(mutedStyle.Render("a — add host | e — edit host | d — delete host | enter — connect via SSH"))
	b.WriteString("\n\n")

	if len(m.hosts) == 0 {
		return b.String() + "No SSH hosts found in ~/.ssh/config\n"
	}

	lineWidth := lineNumberWidth(m.hosts[len(m.hosts)-1].Line)
	b.WriteString(mutedStyle.Render(fmt.Sprintf("  %*s %-20s %-30s %-15s %s", lineWidth, "LINE", "ALIAS", "HOSTNAME/IP", "USER", "KEY")) + "\n")
	b.WriteString(mutedStyle.Render("  "+strings.Repeat("-", lineWidth+80)) + "\n")
	for i, host := range m.hosts {
		keyName := host.Key
		if keyName == "" {
			keyName = "(default)"
		}
		line := fmt.Sprintf("%*d %-20s %-30s %-15s %s", lineWidth, host.Line, host.Alias, host.HostName, host.User, keyName)
		if i == m.cursor {
			b.WriteString(selectedStyle.Render("> " + line))
		} else {
			b.WriteString("  " + line)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func (m *model) renderKeys() string {
	var b strings.Builder
	b.WriteString(mutedStyle.Render("g — generate ed25519 key | c — copy public key | C — copy private key"))
	b.WriteString("\n\n")
	if len(m.keys) == 0 {
		return b.String() + "No private keys found in ~/.ssh\n"
	}

	for i, key := range m.keys {
		if i == m.cursor {
			b.WriteString(selectedStyle.Render("> " + key))
		} else {
			b.WriteString("  " + key)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func (m *model) renderHelp() string {
	title, body := m.helpContent()
	var b strings.Builder
	b.WriteString(titleStyle.Render("HELP: "+title) + "\n")
	b.WriteString(mutedStyle.Render(strings.Repeat("=", 78)) + "\n\n")
	b.WriteString(body + "\n\n")
	b.WriteString(mutedStyle.Render(strings.Repeat("=", 78)) + "\n")
	b.WriteString(selectedStyle.Render("[ Press any key to return ]") + "\n")
	return b.String()
}

func (m *model) helpContent() (string, string) {
	topic := m.previousScreen
	cursor := m.cursor
	if m.previousScreen == screenMain {
		cursor = m.helpMainCursor
		switch cursor {
		case 0:
			topic = screenConfig
		case 1:
			topic = screenKeys
		case 2:
			topic = screenAuthorizedKeys
		case 3:
			topic = screenKnownHosts
		}
	}

	switch topic {
	case screenConfig:
		return "SSH Client Configuration (~/.ssh/config)", `This section allows you to manage server profiles and connection settings.
SSH client configuration allows you to connect using aliases instead of typing long command parameters.

What you can do here:
  - a: Add a new SSH host profile (requires alias, IP/Host, user, and optional key).
  - e: Edit an existing host profile (pre-filled with its current settings).
  - d: Delete a host profile safely.
  - Enter: Instantly connect via SSH to the selected server profile.

When you select and connect to a host, this tool starts the ssh process,
takes care of the terminal, and resumes when you exit the remote shell.`
	case screenKeys:
		return "SSH Key Management (~/.ssh/)", `This section lists and manages your cryptographic SSH keypairs.
Only valid private key files are displayed (verified by inspecting BEGIN/END headers).
Public key files (.pub) are filtered out to keep the workspace clean.

What you can do here:
  - g: Generate a secure modern ed25519 keypair without a password (by default).
  - c: Read and copy the selected public key content (.pub) to your clipboard.
  - C (Shift+C): Read and copy the selected private key content to your clipboard.
    Note: Private key content is never shown on screen for maximum security.`
	case screenAuthorizedKeys:
		return "Authorized Keys (~/.ssh/authorized_keys)", `This file contains public keys of remote users allowed to log into YOUR machine.
It is the gateway to your system; keep it secure and regularly audit its entries.

What you can do here:
  - a: Paste and authorize a new public key.
  - d: Revoke access by removing the selected public key line from the file.

Entries are rendered as an aligned table showing the key type,
owner/comment, and a safely truncated public key signature.`
	case screenKnownHosts:
		return "Known Hosts Fingerprints (~/.ssh/known_hosts)", `This file stores the public key fingerprints of all remote servers you have connected to.
It prevents Man-in-the-Middle (MITM) attacks by warning you if a server's identity changes.

What you can do here:
  - s: Scan & Add host. Runs ssh-keyscan to cache a server's fingerprint.
    Verify the displayed fingerprint through a trusted channel before relying on it.
  - d: Remove cached fingerprint. If a server is reinstalled, its key will change,
    blocking connections. Delete its old fingerprint here to restore access.`
	case screenMain, screenInput, screenHelp, screenInstallPrompt:
		// The main-menu topics below depend on the saved cursor position.
	}

	if m.previousScreen == screenMain && cursor == 4 {
		return "Fix POSIX Permissions (SSH Security)", `SSH daemon has strict security mandates. If your config files or keys
are readable or writable by other users, SSH will fail to connect or allow access.

What this feature does:
  - Fixes permissions in your ~/.ssh directory to correct standard POSIX values:
    - ~/.ssh folder is restricted to 0700 (drwx------)
    - config and authorized_keys are secured to 0600 (-rw-------)
    - known_hosts is set to 0644 (-rw-r--r--)
    - All private keys are set to 0600 (-rw-------)
    - All public (.pub) keys are set to 0644 (-rw-r--r--)`
	}
	if m.previousScreen == screenMain && cursor == 5 {
		return "Exit Program", "Closes this interactive TUI utility.\nYour terminal shell state is fully restored upon exit."
	}
	return "Help & Information", "Select any menu item or section and press 'h' to read how to use it."
}

func (m *model) renderInstallPrompt() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("SSH Helper Setup Wizard") + "\n")
	b.WriteString(mutedStyle.Render(strings.Repeat("=", 78)) + "\n\n")
	b.WriteString("It looks like SSH Helper is not installed in ~/.local/bin/\n")
	b.WriteString("Installation keeps the current file name and creates the 'sshhelper' command alias.\n\n")
	b.WriteString("Would you like to install it now?\n\n")

	choices := []string{
		"Yes, install binary, create sshhelper alias, and configure PATH",
		"No, run without installing (and do not ask again)",
		"Exit",
	}
	for i, choice := range choices {
		if i == m.cursor {
			b.WriteString(selectedStyle.Render("> " + choice))
		} else {
			b.WriteString("  " + choice)
		}
		b.WriteString("\n")
	}
	b.WriteString("\n" + mutedStyle.Render("↑/↓ or j/k — navigate | enter — select | ctrl+c or q — quit") + "\n")
	return b.String()
}

func (m *model) renderInput() string {
	return fmt.Sprintf("%s:\n\n%s", titleStyle.Render(m.textInput.Placeholder), m.textInput.View())
}
