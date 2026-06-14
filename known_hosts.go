package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

type knownHostEntry struct {
	Line    int
	Host    string
	Type    string
	Key     string
	Comment string
	RawLine string
}

func parseKnownHostsFile(path string) []knownHostEntry {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}

	var entries []knownHostEntry
	for lineIndex, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		fields := strings.Fields(trimmed)
		if len(fields) < 3 {
			entries = append(entries, knownHostEntry{
				Line:    lineIndex + 1,
				Host:    trimmed,
				RawLine: line,
			})
			continue
		}

		entry := knownHostEntry{
			Line:    lineIndex + 1,
			Host:    fields[0],
			Type:    fields[1],
			Key:     fields[2],
			RawLine: line,
		}
		if len(fields) > 3 {
			entry.Comment = strings.Join(fields[3:], " ")
		}
		entries = append(entries, entry)
	}
	return entries
}

func truncateKey(key string) string {
	if len(key) <= 16 {
		return key
	}
	return key[:8] + "...." + key[len(key)-8:]
}

func (m *model) renderKnownHosts() string {
	entries := parseKnownHostsFile(m.knownHosts)
	var b strings.Builder
	if len(entries) == 0 {
		return "known_hosts is empty\n"
	}

	start, end := visibleRange(m.cursor, len(entries), 20)
	lineWidth := lineNumberWidth(entries[len(entries)-1].Line)
	b.WriteString(mutedStyle.Render(fmt.Sprintf("  %*s %-30s %-25s %s", lineWidth, "LINE", "IP/HOST", "TYPE/OWNER", "KEY")) + "\n")
	b.WriteString(mutedStyle.Render("  "+strings.Repeat("-", lineWidth+80)) + "\n")

	for i := start; i < end; i++ {
		entry := entries[i]
		owner := entry.Comment
		if owner == "" {
			owner = entry.Type
		}
		if owner == "" {
			owner = "(unknown)"
		}

		truncatedKey := truncateKey(entry.Key)
		if truncatedKey == "" {
			truncatedKey = "-"
		}
		owner = truncateColumn(owner, 23)
		host := truncateColumn(entry.Host, 28)
		line := fmt.Sprintf("%*d %-30s %-25s %s", lineWidth, entry.Line, host, owner, truncatedKey)
		if i == m.cursor {
			b.WriteString(selectedStyle.Render("> " + line))
		} else {
			b.WriteString("  " + line)
		}
		b.WriteString("\n")
	}

	if len(entries) > 20 {
		b.WriteString("\n")
		b.WriteString(mutedStyle.Render(fmt.Sprintf("  --- Showing entries %d-%d of %d (scroll with ↑/↓ or j/k) ---", start+1, end, len(entries))) + "\n")
	}
	return b.String()
}

func (m *model) scanKnownHost(host string) error {
	if host == "" {
		return fmt.Errorf("host is required")
	}

	out, err := exec.Command("ssh-keyscan", "-H", host).Output()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(m.knownHosts)
	if err != nil {
		return err
	}
	if len(data) > 0 && data[len(data)-1] != '\n' {
		data = append(data, '\n')
	}
	return atomicWriteFile(m.knownHosts, append(data, out...), 0644)
}

func (m *model) deleteKnownHostLine(lineNumber int, expectedLine string) error {
	if lineNumber < 1 {
		return fmt.Errorf("known_hosts line number must be positive")
	}

	data, err := os.ReadFile(m.knownHosts)
	if err != nil {
		return err
	}
	updated, err := removePhysicalLine(data, lineNumber, expectedLine)
	if err != nil {
		return err
	}
	return atomicWriteFile(m.knownHosts, updated, 0644)
}

func removePhysicalLine(data []byte, lineNumber int, expectedLine string) ([]byte, error) {
	lineStart := 0
	currentLine := 1

	for index := 0; index <= len(data); index++ {
		atEnd := index == len(data)
		if !atEnd && data[index] != '\n' {
			continue
		}

		if currentLine == lineNumber {
			lineEnd := index
			if lineEnd > lineStart && data[lineEnd-1] == '\r' {
				lineEnd--
			}
			actualLine := string(data[lineStart:lineEnd])
			if actualLine != expectedLine {
				return nil, fmt.Errorf(
					"known_hosts line %d changed; reload the list before deleting",
					lineNumber,
				)
			}

			removeEnd := index
			if !atEnd {
				removeEnd++
			}
			updated := make([]byte, 0, len(data)-(removeEnd-lineStart))
			updated = append(updated, data[:lineStart]...)
			updated = append(updated, data[removeEnd:]...)
			return updated, nil
		}

		if atEnd {
			break
		}
		lineStart = index + 1
		currentLine++
	}

	return nil, fmt.Errorf("known_hosts line %d no longer exists; reload the list", lineNumber)
}
