package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Steam's per-game "Only update when I launch it" preference. Launching,
// manual updates and verification can still replace files. Never falsify
// build IDs, alter StateFlags or make the ACF read-only.
const updateOnLaunch = "1"
const policyLimit = 2 << 20

func (g installation) policyBackup() string {
	return filepath.Join(g.vault, "steam-update-policy.acf.bak")
}

// A pending backup also covers a crash between its creation and the ACF edit.
func (g installation) updateGuarded() bool   { return exists(g.policyBackup()) }
func (g installation) protectUpdates() error { return g.setUpdatePolicy(true) }
func (g installation) restoreUpdates() error { return g.setUpdatePolicy(false) }

type policyField struct {
	value           string // empty means absent
	key, start, end int
}

// Parse the entire KeyValues document before locating the direct AppState
// field. Keep original whitespace, comments and nested settings intact.
func (g installation) locatePolicy(raw string) (policyField, error) {
	var field policyField
	input := strings.TrimPrefix(raw, "\uFEFF")
	tail := input
	root, err := steamFields(&tail, 0)
	if err != nil {
		return field, err
	}
	state := root["appstate"].fields
	if len(root) != 1 || state["appid"].text != "1961460" ||
		!strings.EqualFold(state["installdir"].text, filepath.Base(g.live)) {
		return field, errors.New("The Steam manifest does not match this Project Playtime installation.")
	}
	nextSteamToken(&input) // "AppState"
	nextSteamToken(&input) // {
	field.start = len(raw) - len(input)
	for {
		key := nextSteamToken(&input)
		if key == "}" {
			return field, nil
		}
		keyStart := len(raw) - len(input) - len(key)
		value := nextSteamToken(&input)
		if strings.EqualFold(key, `"AutoUpdateBehavior"`) {
			if !strings.HasPrefix(value, `"`) {
				return field, errors.New("Expected a numeric Steam update preference.")
			}
			v := value[1 : len(value)-1]
			if _, err := strconv.ParseUint(v, 10, 32); err != nil {
				return field, errors.New("Invalid Steam update preference. No settings changed.")
			}
			end := len(raw) - len(input) - 1
			return policyField{v, keyStart, end - len(v), end}, nil
		}
		if value == "{" {
			if _, err := steamFields(&input, 1); err != nil {
				return field, err
			}
		}
	}
}

func (p policyField) edit(raw, want string) string {
	if p.value == want {
		return raw
	}
	if want == "" {
		return raw[:p.key] + raw[p.end+1:]
	}
	if p.value == "" {
		nl := "\n"
		if strings.Contains(raw, "\r\n") {
			nl = "\r\n"
		}
		entry := nl + "\t\"AutoUpdateBehavior\"\t\t\"" + want + "\""
		if !strings.HasPrefix(raw[p.start:], nl) {
			entry += nl
		}
		return raw[:p.start] + entry + raw[p.start:]
	}
	return raw[:p.start] + want + raw[p.end:]
}

func readPolicyFile(path string) (string, os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", nil, err
	}
	if !info.Mode().IsRegular() || linked(info) || info.Size() > policyLimit {
		return "", nil, fmt.Errorf("Expected a small, regular Steam settings file at %s", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return "", nil, fmt.Errorf("Steam settings changed while opening %s", path)
	}
	data, err := io.ReadAll(io.LimitReader(f, policyLimit+1))
	if err != nil {
		return "", nil, err
	}
	if int64(len(data)) != info.Size() {
		return "", nil, errors.New("Steam settings changed while reading. Retry with Steam closed.")
	}
	return string(data), info, nil
}

func backedUpPolicy(raw string) string {
	return fmt.Sprintf("// MPGA update preference v1 %x\n", sha256.Sum256([]byte(raw))) + raw
}

// Stage and sync a complete file next to its destination. Check Steam and
// re-read the previous snapshot just before replacing it. Never truncate the
// original in place or override a user's existing read-only attribute.
func writePolicyFile(path, data, previous string, before os.FileInfo) error {
	if len(data) > policyLimit {
		return errors.New("Steam update settings are too large to save safely.")
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".mpga-updates-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if before != nil {
		err = f.Chmod(before.Mode().Perm())
	}
	if err == nil {
		_, err = io.WriteString(f, data)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		return errors.Join(err, closeErr)
	}
	if err = checkIdle(); err != nil {
		return err
	}
	if before == nil {
		if exists(path) {
			return errors.New("An update preference backup already exists. Reopen MPGA.")
		}
	} else {
		current, info, err := readPolicyFile(path)
		if err != nil {
			return err
		}
		if current != previous || !os.SameFile(info, before) || info.Mode() != before.Mode() {
			return errors.New("Steam changed the game settings. Close Steam and retry.")
		}
	}
	return os.Rename(f.Name(), path)
}

func (g installation) setUpdatePolicy(protect bool) error {
	if !protect && !g.updateGuarded() {
		return nil
	}
	if err := checkIdle(); err != nil {
		return err
	}
	apps := filepath.Join(g.library, "steamapps")
	if !filepath.IsAbs(g.library) || !samePath(filepath.Dir(g.vault), apps) ||
		!samePath(filepath.Dir(g.live), filepath.Join(apps, "common")) {
		return errors.New("Choose the original Steam library before changing update settings.")
	}
	if err := plainDir(apps); err != nil {
		return err
	}
	path := filepath.Join(apps, "appmanifest_1961460.acf")
	raw, info, err := readPolicyFile(path)
	if err != nil {
		return err
	}
	cur, err := g.locatePolicy(raw)
	if err != nil {
		return err
	}
	if protect && !exists(g.vault) {
		if err = os.Mkdir(g.vault, 0700); err != nil {
			return err
		}
	}
	if err = plainDir(g.vault); err != nil {
		return err
	}
	backup := g.policyBackup()
	original, prior := raw, cur
	saved := g.updateGuarded()
	if saved {
		data, _, err := readPolicyFile(backup)
		if err != nil {
			return err
		}
		_, original, _ = strings.Cut(data, "\n")
		if original == "" || data != backedUpPolicy(original) {
			return fmt.Errorf("Cannot validate the original Steam preferences in %s. No settings changed.", backup)
		}
		prior, err = g.locatePolicy(original)
		if err != nil {
			return err
		}
		if cur.value != updateOnLaunch && cur.value != prior.value {
			return errors.New("Steam's update preference changed separately. Set this game to update only on launch, exit Steam and retry, or keep your new setting and move steam-update-policy.acf.bak aside.")
		}
	}
	want := updateOnLaunch
	if !protect {
		want = prior.value
	}
	next := cur.edit(raw, want)
	if !protect && raw == prior.edit(original, updateOnLaunch) {
		// No intervening Steam changes. Restore even the original whitespace.
		next = original
	}
	if next != raw {
		if info.Mode().Perm()&0222 == 0 {
			return errors.New("The Steam app manifest is read-only. MPGA will not change its permissions.")
		}
		if field, err := g.locatePolicy(next); err != nil || field.value != want {
			return errors.New("Could not validate the new Steam update setting. No changes made.")
		}
	}
	if protect && !saved {
		if err = writePolicyFile(backup, backedUpPolicy(raw), "", nil); err != nil {
			return err
		}
	}
	if next != raw {
		if err = writePolicyFile(path, next, raw, info); err != nil {
			return err
		}
	}
	if !protect {
		// Retire only our own recovery file after successful restoration.
		data, _, err := readPolicyFile(backup)
		if err != nil {
			return err
		}
		if data != backedUpPolicy(original) {
			return errors.New("The Steam update backup changed during restoration. It has been kept.")
		}
		return os.Remove(backup)
	}
	return nil
}
