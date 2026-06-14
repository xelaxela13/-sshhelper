package main

import (
	"fmt"
	"os"
	"strings"
)

type authorizedKeyEntry struct {
	Line    int
	Type    string
	Key     string
	Comment string
	RawLine string
}

func parseAuthorizedKeysFile(path string) []authorizedKeyEntry {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}

	var entries []authorizedKeyEntry
	for lineIndex, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		fields := strings.Fields(trimmed)
		if len(fields) < 2 {
			entries = append(entries, authorizedKeyEntry{Line: lineIndex + 1, Type: "unknown", RawLine: line})
			continue
		}

		var keyType, keyData, comment string
		if isPublicKeyType(fields[0]) {
			keyType = fields[0]
			keyData = fields[1]
			if len(fields) > 2 {
				comment = strings.Join(fields[2:], " ")
			}
		} else {
			keyIndex := -1
			for index, field := range fields {
				if isPublicKeyType(field) {
					keyIndex = index
					break
				}
			}
			if keyIndex == -1 {
				keyType = "options"
				keyData = fields[0]
			} else {
				keyType = fields[keyIndex]
				if len(fields) > keyIndex+1 {
					keyData = fields[keyIndex+1]
				}
				if len(fields) > keyIndex+2 {
					comment = strings.Join(fields[keyIndex+2:], " ")
				}
			}
		}

		entries = append(entries, authorizedKeyEntry{
			Line:    lineIndex + 1,
			Type:    keyType,
			Key:     keyData,
			Comment: comment,
			RawLine: line,
		})
	}
	return entries
}

func isPublicKeyType(value string) bool {
	return strings.HasPrefix(value, "ssh-") || strings.HasPrefix(value, "ecdsa-")
}

func (m *model) renderAuthorizedKeys() string {
	entries := parseAuthorizedKeysFile(m.authorizedKeys)
	var b strings.Builder
	if len(entries) == 0 {
		return "authorized_keys is empty\n"
	}

	start, end := visibleRange(m.cursor, len(entries), 20)
	lineWidth := lineNumberWidth(entries[len(entries)-1].Line)
	b.WriteString(mutedStyle.Render(fmt.Sprintf("  %*s %-20s %-30s %s", lineWidth, "LINE", "TYPE", "COMMENT/OWNER", "KEY")) + "\n")
	b.WriteString(mutedStyle.Render("  "+strings.Repeat("-", lineWidth+80)) + "\n")

	for i := start; i < end; i++ {
		entry := entries[i]
		comment := entry.Comment
		if comment == "" {
			comment = "(no comment)"
		}
		key := truncateKey(entry.Key)
		if key == "" {
			key = "-"
		}

		line := fmt.Sprintf("%*d %-20s %-30s %s", lineWidth, entry.Line, truncateColumn(entry.Type, 18), truncateColumn(comment, 28), key)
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

func (m *model) addAuthorizedKey(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return fmt.Errorf("public key cannot be empty")
	}

	data, err := os.ReadFile(m.authorizedKeys)
	if err != nil {
		return err
	}
	if strings.Contains(string(data), key) {
		return fmt.Errorf("this public key is already authorized")
	}

	return atomicWriteFile(m.authorizedKeys, append(data, []byte("\n"+key+"\n")...), 0600)
}

func (m *model) deleteAuthorizedKey(rawLine string) error {
	if rawLine == "" {
		return fmt.Errorf("key to delete is empty")
	}

	data, err := os.ReadFile(m.authorizedKeys)
	if err != nil {
		return err
	}

	lines := strings.Split(string(data), "\n")
	result := make([]string, 0, len(lines))
	deleted := false
	for _, line := range lines {
		if strings.TrimSpace(line) == strings.TrimSpace(rawLine) && !deleted {
			deleted = true
			continue
		}
		result = append(result, line)
	}
	return atomicWriteFile(m.authorizedKeys, []byte(strings.Join(result, "\n")), 0600)
}
