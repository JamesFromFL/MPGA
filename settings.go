package main

import "strings"

// Keep byte offsets into the unmodified buffer. A field edit replaces only
// the selected occurrence, even if Unreal repeats keys across sections.
type iniSetting struct {
	section, key string
	start, end   int
}

func parseSettings(s string) []iniSetting {
	var fields []iniSetting
	section := "General"
	offset := 0
	for _, line := range iniLines(s) {
		raw := line.body
		base := offset
		offset += len(raw) + len(line.end)
		clean := strings.TrimSpace(raw)
		if clean == "" || strings.HasPrefix(clean, ";") || strings.HasPrefix(clean, "#") || strings.HasPrefix(clean, "//") {
			continue
		}
		if strings.HasPrefix(clean, "[") {
			if i := strings.IndexByte(clean, ']'); i > 1 {
				section = clean[1:i]
			}
			continue
		}
		key, rest, ok := strings.Cut(raw, "=")
		if !ok || strings.TrimSpace(key) == "" {
			continue
		}
		value := strings.TrimLeft(rest, " \t")
		start := base + len(raw) - len(value)
		inQuotes := false
		for i := 0; i < len(value); i++ {
			if inQuotes && value[i] == '\\' {
				i++
				continue
			}
			if value[i] == '"' {
				inQuotes = !inQuotes
			}
			if !inQuotes && (value[i] == ';' || value[i] == '#') && i > 0 && (value[i-1] == ' ' || value[i-1] == '\t') {
				value = value[:i]
				break
			}
		}
		value = strings.TrimRight(value, " \t")
		fields = append(fields, iniSetting{section, strings.TrimSpace(key), start, start + len(value)})
		if len(fields) > 5000 {
			return nil
		} // Large lists stay available as full text.
	}
	return fields
}
func changeValue(text string, fields []iniSetting, index int, value string) string {
	f := fields[index]
	text = text[:f.start] + value + text[f.end:]
	delta := len(value) - (f.end - f.start)
	fields[index].end += delta
	for j := index + 1; j < len(fields); j++ {
		fields[j].start += delta
		fields[j].end += delta
	}
	return text
}
