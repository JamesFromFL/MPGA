package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Only accept encodings we can round-trip without guessing a system code page.
func iniEncoding(data []byte) (binary.ByteOrder, int) {
	switch {
	case bytes.HasPrefix(data, []byte{0xff, 0xfe}):
		return binary.LittleEndian, 2
	case bytes.HasPrefix(data, []byte{0xfe, 0xff}):
		return binary.BigEndian, 2
	case bytes.HasPrefix(data, []byte{0xef, 0xbb, 0xbf}):
		return nil, 3
	default:
		return nil, 0
	}
}

func checkINIText(text string) error {
	if !utf8.ValidString(text) {
		return errors.New("expected UTF-8 or UTF-16 with a byte order mark")
	}
	for _, r := range text {
		if r < ' ' && r != '\r' && r != '\n' && r != '\t' {
			return errors.New("this file contains binary or unsupported control characters")
		}
	}
	return nil
}

func decodeINI(input []byte) (string, error) {
	order, skip := iniEncoding(input)
	data := input[skip:]
	var text string
	if order == nil {
		text = string(data)
	} else {
		if len(data)%2 != 0 {
			return "", errors.New("incomplete UTF-16 character")
		}
		units := make([]uint16, len(data)/2)
		for i := range units {
			units[i] = order.Uint16(data[i*2:])
		}
		// utf16.Decode silently replaces unpaired surrogates with U+FFFD.
		for i := 0; i < len(units); i++ {
			if utf16.IsSurrogate(rune(units[i])) {
				if i+1 == len(units) || utf16.DecodeRune(rune(units[i]), rune(units[i+1])) == utf8.RuneError {
					return "", errors.New("invalid UTF-16 surrogate pair")
				}
				i++
			}
		}
		text = string(utf16.Decode(units))
	}
	if err := checkINIText(text); err != nil {
		return "", err
	}
	return text, nil
}

type iniLine struct{ body, end string }

func iniLines(text string) []iniLine {
	var lines []iniLine
	for len(text) > 0 {
		i := strings.IndexAny(text, "\r\n")
		if i < 0 {
			return append(lines, iniLine{text, ""})
		}
		j := i + 1
		if strings.HasPrefix(text[i:], "\r\n") {
			j++
		}
		lines = append(lines, iniLine{text[:i], text[i:j]})
		text = text[j:]
	}
	return lines
}

// The Windows text control uses CRLF. Keep the source's line endings, including
// mixed endings on the unchanged prefix and suffix around an inserted block.
func iniLineEndings(before, edited string) string {
	old, lines := iniLines(before), iniLines(edited)
	if len(old) == 0 || old[0].end == "" {
		return edited
	}
	tail, delta := len(lines), len(old)-len(lines)
	for tail > 0 && tail+delta > 0 && old[tail+delta-1].body == lines[tail-1].body {
		tail--
	}
	var out strings.Builder
	end := old[0].end
	for i, line := range lines {
		out.WriteString(line.body)
		if line.end != "" {
			j := i
			if i >= tail {
				j += delta
			}
			if j < len(old) && (delta == 0 || j < tail+delta || i >= tail) && old[j].end != "" {
				end = old[j].end
			}
			out.WriteString(end)
		}
	}
	return out.String()
}

func encodeINI(original []byte, edited string) ([]byte, error) {
	before, err := decodeINI(original)
	if err != nil {
		return nil, err
	}
	if err := checkINIText(edited); err != nil {
		return nil, err
	}
	edited = iniLineEndings(before, edited)
	if edited == before {
		return bytes.Clone(original), nil
	}
	order, skip := iniEncoding(original)
	data := bytes.Clone(original[:skip])
	if order == nil {
		return append(data, edited...), nil
	}
	units := utf16.Encode([]rune(edited))
	data = append(data, make([]byte, len(units)*2)...)
	for i, unit := range units {
		order.PutUint16(data[skip+i*2:], unit)
	}
	return data, nil
}

const iniInputSection = "[/Script/Engine.InputSettings]"

// Parse just the flat FInputActionKeyMapping fields, leaving the source text
// intact. Quoted names may contain spaces and commas.
var iniField = regexp.MustCompile(`^(\w+)\s*=\s*("(?:\\.|[^"\\])*"|[^,()"\s]+)\s*(,|\))`)

type iniBinding struct {
	action, key string
	modified    bool
}

func parseINIBinding(value string) (iniBinding, error) {
	var b iniBinding
	bad := errors.New("unrecognized ActionMappings entry in Input.ini")
	rest, ok := strings.CutPrefix(strings.TrimSpace(value), "(")
	if !ok {
		return b, bad
	}
	seen := make(map[string]bool)
	for {
		rest = strings.TrimSpace(rest)
		match := iniField.FindStringSubmatch(rest)
		if match == nil {
			return b, bad
		}
		name := strings.ToLower(match[1])
		if seen[name] {
			return b, bad
		}
		seen[name] = true
		v := strings.ToLower(strings.Trim(match[2], `"`))
		switch name {
		case "actionname":
			b.action = v
		case "key":
			b.key = v
		case "bshift", "bctrl", "balt", "bcmd":
			switch v {
			case "true", "1":
				b.modified = true
			case "false", "0":
			default:
				return b, bad
			}
		}
		rest = rest[len(match[0]):]
		if match[3] == ")" {
			rest = strings.TrimSpace(rest)
			if b.action == "" || b.key == "" || (rest != "" && !strings.HasPrefix(rest, ";") && !strings.HasPrefix(rest, "#")) {
				return b, bad
			}
			return b, nil
		}
	}
}

// Saved Input.ini uses repeated ActionMappings. Preserve the additive style
// too if the player already uses Unreal's +ActionMappings form.
func enableWheelJump(input string) (string, error) {
	if err := checkINIText(input); err != nil {
		return input, err
	}
	active := make(map[iniBinding]bool)
	inSection, seenSection := false, false
	offset, insert := 0, 0
	end, prefix := "\r\n", ""
	for _, line := range iniLines(input) {
		offset += len(line.body) + len(line.end)
		s := strings.TrimSpace(line.body)
		if strings.HasPrefix(s, "[") {
			header, _, closed := strings.Cut(s, "]")
			inSection = closed && strings.EqualFold(header+"]", iniInputSection)
			if inSection && seenSection {
				return input, errors.New("multiple InputSettings sections found. Review Input.ini before applying the preset")
			}
			seenSection = seenSection || inSection
		}
		if !inSection {
			continue
		}
		if line.end != "" && insert == 0 {
			end = line.end
		}
		name, value, ok := strings.Cut(s, "=")
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			continue
		}
		op := name[0]
		if strings.ContainsRune("+-!.", rune(op)) {
			name = strings.TrimSpace(name[1:])
		} else {
			op = 0
		}
		if !strings.EqualFold(name, "ActionMappings") {
			continue
		}
		if op == '!' {
			clear(active)
		} else {
			b, err := parseINIBinding(value)
			if err != nil {
				return input, err
			}
			if op == '-' {
				delete(active, b)
			} else {
				active[b] = true
			}
		}
		insert = offset - len(line.end)
		if line.end != "" {
			end = line.end
		}
		prefix = line.body[:len(line.body)-len(strings.TrimLeft(line.body, " \t"))]
		if op != 0 {
			prefix += "+"
		}
	}
	if len(active) == 0 {
		// Writing only Jump into a blank generated file can shadow other
		// game defaults. Let the game serialize its full bindings first.
		return input, errors.New("no saved controls found. Change a key binding in the game, apply it, close the game and reopen Input.ini")
	}
	var add strings.Builder
	for _, key := range []string{"SpaceBar", "MouseScrollDown"} {
		if active[iniBinding{"jump", strings.ToLower(key), false}] {
			continue
		}
		for b := range active {
			if !b.modified && strings.EqualFold(b.key, key) {
				return input, fmt.Errorf("%s is already assigned to %q. Review that binding before adding Jump", key, b.action)
			}
		}
		add.WriteString(end + prefix + `ActionMappings=(ActionName="Jump",bShift=False,bCtrl=False,bAlt=False,bCmd=False,Key=` + key + ")")
	}
	return input[:insert] + add.String() + input[insert:], nil
}

func wheelJumpEnabled(input string) bool {
	edited, err := enableWheelJump(input)
	return err == nil && edited == input
}
