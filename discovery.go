package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Steam uses the same quoted KeyValues format for libraryfolders.vdf and
// appmanifest files. Keep nesting so an unrelated "path" or "appid" in a
// sub-section cannot accidentally select a different game directory.
type steamValue struct {
	text   string
	fields map[string]steamValue
}

var steamToken = regexp.MustCompile(`^(?://[^\n]*|[{}]|"(?:[^"\\]|\\.)*")`)
var steamUnescape = strings.NewReplacer(`\\`, `\`, `\"`, `"`)

func nextSteamToken(input *string) string {
	for {
		s := strings.TrimLeft(*input, " \t\r\n")
		token := steamToken.FindString(s)
		*input = s[len(token):]
		if !strings.HasPrefix(token, "//") {
			return token
		}
	}
}

func steamFields(input *string, depth int) (map[string]steamValue, error) {
	if depth > 32 {
		return nil, errors.New("Steam settings are nested too deeply")
	}
	fields := make(map[string]steamValue)
	for {
		key := nextSteamToken(input)
		if key == "}" && depth > 0 || key == "" && depth == 0 && *input == "" {
			return fields, nil
		}
		if !strings.HasPrefix(key, `"`) {
			return nil, errors.New("invalid key in Steam settings")
		}
		key = strings.ToLower(key[1 : len(key)-1])
		if _, exists := fields[key]; exists {
			return nil, fmt.Errorf("duplicate Steam setting %q", key)
		}
		value := nextSteamToken(input)
		switch {
		case value == "{":
			sub, err := steamFields(input, depth+1)
			if err != nil {
				return nil, err
			}
			fields[key] = steamValue{fields: sub}
		case strings.HasPrefix(value, `"`):
			fields[key] = steamValue{text: steamUnescape.Replace(value[1 : len(value)-1])}
		default:
			return nil, fmt.Errorf("invalid Steam setting %q", key)
		}
	}
}

func readSteamSection(path, section string) (map[string]steamValue, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	const maxSize = 16 << 20
	data, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxSize {
		return nil, errors.New("Steam settings file is too large")
	}
	input := strings.TrimPrefix(string(data), "\uFEFF")
	root, err := steamFields(&input, 0)
	if err != nil {
		return nil, err
	}
	if root[section].fields == nil {
		return nil, fmt.Errorf("missing %s in %s", section, path)
	}
	return root[section].fields, nil
}

func findLibraries(steam string) []string {
	if !filepath.IsAbs(steam) {
		return nil
	}
	result := []string{filepath.Clean(steam)}
	libraries, err := readSteamSection(filepath.Join(steam, "steamapps", "libraryfolders.vdf"), "libraryfolders")
	if err != nil {
		return result
	}
	// Prefer the Steam root, then additional libraries in Steam's order.
	var indexes []int
	for key := range libraries {
		if n, err := strconv.Atoi(key); err == nil && n >= 0 && strconv.Itoa(n) == key {
			indexes = append(indexes, n)
		}
	}
	sort.Ints(indexes)
	for _, index := range indexes {
		entry := libraries[strconv.Itoa(index)]
		path := entry.text // Older clients recorded each library as a string.
		if entry.fields != nil {
			path = entry.fields["path"].text
		}
		path = filepath.Clean(path)
		if filepath.IsAbs(path) && !slices.ContainsFunc(result, func(other string) bool { return samePath(path, other) }) {
			result = append(result, path)
		}
	}
	return result
}

func findInstall(steam string) (string, error) {
	var invalid error
	for _, library := range findLibraries(steam) {
		game, err := gameAt(library)
		if err == nil {
			return game, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			invalid = err
		}
	}
	if invalid != nil {
		return "", invalid
	}
	return "", errors.New("Project Playtime was not found. Select the Steam library containing the game")
}

func gameAt(library string) (string, error) {
	if !filepath.IsAbs(library) {
		return "", errors.New("choose an absolute Steam library path")
	}
	apps := filepath.Join(library, "steamapps")
	manifest := filepath.Join(apps, "appmanifest_1961460.acf")
	state, err := readSteamSection(manifest, "appstate")
	if err != nil {
		return "", err
	}
	if state["appid"].text != "1961460" {
		return "", fmt.Errorf("wrong game ID in %s", manifest)
	}
	dir := state["installdir"].text
	if !filepath.IsLocal(dir) || dir == "." || strings.TrimRight(dir, " .") != dir ||
		strings.ContainsAny(dir, `/\:*?"<>|`) || strings.IndexFunc(dir, func(r rune) bool { return r < 32 }) >= 0 {
		return "", fmt.Errorf("invalid installation folder in %s", manifest)
	}
	common := filepath.Join(apps, "common")
	if st, err := os.Stat(common); err != nil {
		return "", err
	} else if !st.IsDir() {
		return "", fmt.Errorf("%s is not a directory", common)
	}
	game := filepath.Join(common, dir)
	// An interrupted swap can leave only the backup. The manifest must
	// still resolve to the intended location so restore can finish.
	st, err := os.Lstat(game)
	if errors.Is(err, os.ErrNotExist) {
		return game, nil
	}
	if err != nil {
		return "", err
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("%s must be a normal game folder", game)
	}
	return game, nil
}
