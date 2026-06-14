package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

type sshDirective struct {
	Keyword string
	Value   string
}

type sshHost struct {
	Line       int
	Alias      string
	Patterns   []string
	HostName   string
	User       string
	Key        string
	Directives []sshDirective

	startLine int
	endLine   int
}

type sshConfigDocument struct {
	lines           []string
	newline         string
	trailingNewline bool
	hosts           []sshHost
}

type parsedSSHLine struct {
	keyword      string
	value        string
	keywordStart int
	keywordEnd   int
	valueStart   int
}

func parseSSHConfig(path string) []sshHost {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return parseSSHConfigData(data)
}

func parseSSHConfigData(data []byte) []sshHost {
	document := parseSSHConfigDocument(data)
	hosts := make([]sshHost, 0, len(document.hosts))
	for _, host := range document.hosts {
		if host.Alias != "" {
			hosts = append(hosts, host)
		}
	}
	return hosts
}

func parseSSHConfigDocument(data []byte) sshConfigDocument {
	content := string(data)
	newline := "\n"
	if strings.Contains(content, "\r\n") {
		newline = "\r\n"
	}

	trailingNewline := strings.HasSuffix(content, newline)
	if trailingNewline {
		content = strings.TrimSuffix(content, newline)
	}

	var lines []string
	if content != "" {
		lines = strings.Split(content, newline)
	}

	document := sshConfigDocument{
		lines:           lines,
		newline:         newline,
		trailingNewline: trailingNewline,
	}
	document.reindex()
	return document
}

func (d *sshConfigDocument) reindex() {
	d.hosts = nil
	current := -1

	for lineIndex, rawLine := range d.lines {
		line, ok := parseSSHLine(rawLine)
		if !ok {
			continue
		}

		switch line.keyword {
		case "host":
			if current >= 0 {
				d.hosts[current].endLine = lineIndex
			}

			patterns := splitSSHWords(line.value)
			d.hosts = append(d.hosts, sshHost{
				Line:      lineIndex + 1,
				Alias:     displayAlias(patterns),
				Patterns:  patterns,
				startLine: lineIndex,
				endLine:   len(d.lines),
			})
			current = len(d.hosts) - 1
		case "match":
			if current >= 0 {
				d.hosts[current].endLine = lineIndex
				current = -1
			}
		default:
			if current < 0 {
				continue
			}

			directive := sshDirective{Keyword: line.keyword, Value: line.value}
			d.hosts[current].Directives = append(d.hosts[current].Directives, directive)

			switch line.keyword {
			case "hostname":
				if d.hosts[current].HostName == "" {
					d.hosts[current].HostName = line.value
				}
			case "user":
				if d.hosts[current].User == "" {
					d.hosts[current].User = line.value
				}
			case "identityfile":
				if d.hosts[current].Key == "" {
					d.hosts[current].Key = line.value
				}
			}
		}
	}
}

func parseSSHLine(rawLine string) (parsedSSHLine, bool) {
	line := strings.TrimSuffix(rawLine, "\r")
	index := 0
	for index < len(line) && isSSHSpace(line[index]) {
		index++
	}
	if index == len(line) || line[index] == '#' {
		return parsedSSHLine{}, false
	}

	keywordStart := index
	for index < len(line) && !isSSHSpace(line[index]) && line[index] != '=' {
		index++
	}
	if keywordStart == index {
		return parsedSSHLine{}, false
	}
	keywordEnd := index

	for index < len(line) && isSSHSpace(line[index]) {
		index++
	}
	if index < len(line) && line[index] == '=' {
		index++
		for index < len(line) && isSSHSpace(line[index]) {
			index++
		}
	}

	valueStart := index
	value := strings.TrimSpace(line[valueStart:])
	if value == "" {
		return parsedSSHLine{}, false
	}

	return parsedSSHLine{
		keyword:      strings.ToLower(line[keywordStart:keywordEnd]),
		value:        value,
		keywordStart: keywordStart,
		keywordEnd:   keywordEnd,
		valueStart:   valueStart,
	}, true
}

func isSSHSpace(value byte) bool {
	return value == ' ' || value == '\t'
}

func splitSSHWords(value string) []string {
	var words []string
	var word strings.Builder
	var quote rune
	escaped := false

	flush := func() {
		if word.Len() > 0 {
			words = append(words, word.String())
			word.Reset()
		}
	}

	for _, char := range value {
		switch {
		case escaped:
			word.WriteRune(char)
			escaped = false
		case char == '\\':
			escaped = true
		case quote != 0:
			if char == quote {
				quote = 0
			} else {
				word.WriteRune(char)
			}
		case char == '"' || char == '\'':
			quote = char
		case unicode.IsSpace(char):
			flush()
		default:
			word.WriteRune(char)
		}
	}
	if escaped {
		word.WriteRune('\\')
	}
	flush()
	return words
}

func displayAlias(patterns []string) string {
	for _, pattern := range patterns {
		if pattern != "" && !strings.HasPrefix(pattern, "!") && !strings.ContainsAny(pattern, "*?") {
			return pattern
		}
	}
	return ""
}

func (d sshConfigDocument) bytes() []byte {
	if len(d.lines) == 0 {
		return nil
	}
	content := strings.Join(d.lines, d.newline)
	if d.trailingNewline {
		content += d.newline
	}
	return []byte(content)
}

func (d *sshConfigDocument) hostByAlias(alias string) (sshHost, bool) {
	for _, host := range d.hosts {
		for _, pattern := range host.Patterns {
			if strings.EqualFold(pattern, alias) {
				return host, true
			}
		}
		if strings.EqualFold(host.Alias, alias) {
			return host, true
		}
	}
	return sshHost{}, false
}

func (d *sshConfigDocument) aliasExists(alias, exceptAlias string) bool {
	for _, host := range d.hosts {
		for _, pattern := range host.Patterns {
			if strings.EqualFold(pattern, exceptAlias) {
				continue
			}
			if strings.EqualFold(pattern, alias) {
				return true
			}
		}
	}
	return false
}

func (d *sshConfigDocument) updateHost(oldAlias, alias, hostname, user, key string) error {
	host, found := d.hostByAlias(oldAlias)
	if !found {
		return fmt.Errorf("host not found: %s", oldAlias)
	}
	if d.aliasExists(alias, oldAlias) {
		return fmt.Errorf("host already exists: %s", alias)
	}

	d.lines[host.startLine] = replaceHostPattern(d.lines[host.startLine], oldAlias, alias)
	d.setDirective(&host, "hostname", hostname)
	d.setDirective(&host, "user", user)
	if key != "" {
		d.setDirective(&host, "identityfile", key)
	}
	d.reindex()
	return nil
}

func replaceHostPattern(rawLine, oldAlias, alias string) string {
	line, ok := parseSSHLine(rawLine)
	if !ok {
		return rawLine
	}

	value := rawLine[line.valueStart:]
	var result strings.Builder
	index := 0
	for index < len(value) {
		if isSSHSpace(value[index]) {
			result.WriteByte(value[index])
			index++
			continue
		}

		start := index
		for index < len(value) && !isSSHSpace(value[index]) {
			index++
		}
		token := value[start:index]
		unquoted := strings.Trim(token, `"'`)
		if strings.EqualFold(unquoted, oldAlias) {
			quotePrefix := token[:len(token)-len(strings.TrimLeft(token, `"'`))]
			quoteSuffix := token[len(strings.TrimRight(token, `"'`)):]
			result.WriteString(quotePrefix + alias + quoteSuffix)
		} else {
			result.WriteString(token)
		}
	}

	return rawLine[:line.valueStart] + result.String()
}

func (d *sshConfigDocument) setDirective(host *sshHost, keyword, value string) {
	for index := host.startLine + 1; index < host.endLine; index++ {
		line, ok := parseSSHLine(d.lines[index])
		if ok && line.keyword == keyword {
			d.lines[index] = replaceDirectiveValue(d.lines[index], line, value)
			return
		}
	}

	indent := d.hostIndent(*host)
	directiveName := canonicalDirectiveName(keyword)
	insertAt := host.endLine
	for insertAt > host.startLine+1 && strings.TrimSpace(d.lines[insertAt-1]) == "" {
		insertAt--
	}
	d.lines = append(d.lines, "")
	copy(d.lines[insertAt+1:], d.lines[insertAt:])
	d.lines[insertAt] = indent + directiveName + " " + value
	host.endLine++
}

func replaceDirectiveValue(rawLine string, line parsedSSHLine, value string) string {
	return rawLine[:line.valueStart] + value
}

func (d sshConfigDocument) hostIndent(host sshHost) string {
	for index := host.startLine + 1; index < host.endLine; index++ {
		line, ok := parseSSHLine(d.lines[index])
		if ok {
			return d.lines[index][:line.keywordStart]
		}
	}
	return "    "
}

func canonicalDirectiveName(keyword string) string {
	switch keyword {
	case "hostname":
		return "HostName"
	case "identityfile":
		return "IdentityFile"
	case "user":
		return "User"
	default:
		return keyword
	}
}

func (m *model) hostExists(alias string) bool {
	for _, host := range m.hosts {
		for _, pattern := range host.Patterns {
			if strings.EqualFold(pattern, alias) {
				return true
			}
		}
		if strings.EqualFold(host.Alias, alias) {
			return true
		}
	}
	return false
}

func (m *model) updateHost(oldAlias, alias, hostname, user, key string) error {
	if oldAlias == "" {
		return fmt.Errorf("old alias is required")
	}
	if alias == "" || hostname == "" || user == "" {
		return fmt.Errorf("alias, hostname and user are required")
	}

	data, err := os.ReadFile(m.sshConfig)
	if err != nil {
		return err
	}

	document := parseSSHConfigDocument(data)
	if key != "" {
		key = m.resolveKeyPath(key)
	}
	if err := document.updateHost(oldAlias, alias, hostname, user, key); err != nil {
		return err
	}
	return atomicWriteFile(m.sshConfig, document.bytes(), 0600)
}

func (m *model) addHost(alias, hostname, user, key string) error {
	if alias == "" || hostname == "" || user == "" {
		return fmt.Errorf("alias, hostname and user are required")
	}
	if m.hostExists(alias) {
		return fmt.Errorf("host already exists: %s", alias)
	}

	block, err := m.buildHostBlock(alias, hostname, user, key)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(m.sshConfig)
	if err != nil {
		return err
	}

	document := parseSSHConfigDocument(data)
	if len(document.lines) > 0 && document.lines[len(document.lines)-1] != "" {
		document.lines = append(document.lines, "")
	}
	document.lines = append(document.lines, strings.Split(strings.TrimSuffix(block, "\n"), "\n")...)
	document.trailingNewline = true
	return atomicWriteFile(m.sshConfig, document.bytes(), 0600)
}

func (m *model) buildHostBlock(alias, hostname, user, key string) (string, error) {
	if alias == "" || hostname == "" || user == "" {
		return "", fmt.Errorf("alias, hostname and user are required")
	}

	block := "Host " + alias + "\n" +
		"    HostName " + hostname + "\n" +
		"    User " + user + "\n" +
		"    Port 22\n" +
		"    IdentitiesOnly yes\n" +
		"    StrictHostKeyChecking accept-new\n"

	if key != "" {
		block += "    IdentityFile " + m.resolveKeyPath(key) + "\n"
	}
	return block, nil
}

func (m *model) resolveKeyPath(key string) string {
	if strings.Contains(key, "/") || strings.Contains(key, "\\") || strings.HasPrefix(key, "~") {
		return key
	}
	if _, err := os.Stat(filepath.Join(m.sshDir, key)); err == nil {
		return filepath.Join("~", ".ssh", key)
	}
	return key
}

func (m *model) deleteHost(alias string) error {
	if alias == "" {
		return fmt.Errorf("alias is required")
	}

	data, err := os.ReadFile(m.sshConfig)
	if err != nil {
		return err
	}
	document := parseSSHConfigDocument(data)
	host, found := document.hostByAlias(alias)
	if !found {
		return fmt.Errorf("host not found: %s", alias)
	}

	deleteEnd := document.conservativeDeleteEnd(host)
	document.lines = append(document.lines[:host.startLine], document.lines[deleteEnd:]...)
	for len(document.lines) > 0 && document.lines[len(document.lines)-1] == "" {
		document.lines = document.lines[:len(document.lines)-1]
	}
	document.trailingNewline = true
	return atomicWriteFile(m.sshConfig, document.bytes(), 0600)
}

func (d sshConfigDocument) conservativeDeleteEnd(host sshHost) int {
	for index := host.startLine + 1; index < host.endLine; index++ {
		line, ok := parseSSHLine(d.lines[index])
		if !ok || line.keywordStart != 0 {
			continue
		}

		end := index
		for end > host.startLine+1 {
			trimmed := strings.TrimSpace(d.lines[end-1])
			if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
				break
			}
			end--
		}
		return end
	}
	return host.endLine
}
