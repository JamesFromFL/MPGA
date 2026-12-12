package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Profile backups are per user and independent of the game slot.
// Never restore to a path supplied by the JSON. Re-derive each path from
// the active user's LocalAppData and the selected Steam installation.
type profile struct {
	local, saved, backups string
}

func userProfile(local string) profile {
	return profile{local, filepath.Join(local, "Playtime_Multiplayer", "Saved"), filepath.Join(local, "MPGA", "P2RT", "1961460", "Backups")}
}

type snapshot struct {
	ID, Purpose, UserPath, UserBackup, InstallPath, GameBackup, Fingerprint string
	Created                                                                 time.Time
	HasFiles                                                                bool
}

func (s snapshot) caption() string {
	name := s.Created.Local().Format("2006-01-02  15:04:05") + "    /    " + s.Purpose
	if !s.HasFiles {
		name += "    (empty profile)"
	}
	return name
}
func (p profile) validate(dir string, create bool) error {
	if !filepath.IsAbs(p.local) || !filepath.IsAbs(dir) {
		return errors.New("The local application data path is unavailable.")
	}
	path := p.local
	if !inside(p.local, dir) {
		// Linux backups live outside the Proton prefix. Check even the
		// ancestors of the state directory before creating anything there.
		if !filepath.IsAbs(p.backups) || !inside(p.backups, dir) {
			return errors.New("The selected path is outside this profile.")
		}
		path = filepath.VolumeName(dir) + string(filepath.Separator)
	}
	if err := plainDir(path); err != nil {
		return err
	}
	rel, _ := filepath.Rel(path, dir)
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		path = filepath.Join(path, part)
		if !exists(path) {
			if !create {
				return fs.ErrNotExist
			}
			if err := os.Mkdir(path, 0700); err != nil {
				return err
			}
		}
		if err := plainDir(path); err != nil {
			return err
		}
	}
	return nil
}

// Walk ordinary directories only. Copy to a fresh folder, never merge with
// existing settings. The digest includes names and empty folders.
func profileTree(root, to string) (string, error) {
	if err := plainDir(root); err != nil {
		return "", err
	}
	if to != "" {
		if err := os.Mkdir(to, 0700); err != nil {
			return "", err
		}
	}
	sum := sha256.New()
	buf := make([]byte, 256*1024)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		info, e := d.Info()
		if e != nil {
			return e
		}
		if linked(info) || (!info.IsDir() && !info.Mode().IsRegular()) {
			return fmt.Errorf("A linked or special file cannot be backed up safely. Check %s", path)
		}
		if path == root {
			return nil
		}
		rel, e := filepath.Rel(root, path)
		if e != nil || !filepath.IsLocal(rel) {
			return errors.New("Invalid file inside the Saved folder.")
		}
		fmt.Fprintf(sum, "%q ", filepath.ToSlash(rel))
		dst := ""
		if to != "" {
			dst = filepath.Join(to, rel)
		}
		if info.IsDir() {
			fmt.Fprintln(sum, "dir")
			if dst != "" {
				return os.Mkdir(dst, 0700)
			}
			return nil
		}
		in, e := os.Open(path)
		if e != nil {
			return e
		}
		defer in.Close()
		h := sha256.New()
		var sink io.Writer = h
		var out *os.File
		if dst != "" {
			out, e = os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if e != nil {
				return e
			}
			sink = io.MultiWriter(h, out)
		}
		n, e := io.CopyBuffer(sink, in, buf)
		if out != nil {
			if e == nil && info.Mode().Perm()&0222 == 0 {
				e = out.Chmod(0400)
			}
			if e == nil {
				e = out.Sync()
			}
			if closeErr := out.Close(); e == nil {
				e = closeErr
			}
		}
		if e != nil {
			return e
		}
		if n != info.Size() {
			return errors.New("A save file changed while being copied. Close the game and try again.")
		}
		fmt.Fprintf(sum, "%d %x\n", n, h.Sum(nil))
		return nil
	})
	return fmt.Sprintf("%x", sum.Sum(nil)), err
}
func writeNew(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if x := f.Close(); err == nil {
		err = x
	}
	return err
}

func (p profile) backup(g installation, purpose string) (snapshot, error) {
	var s snapshot
	if err := p.validate(p.backups, true); err != nil {
		return s, err
	}
	now := time.Now().UTC()
	tmp, err := os.MkdirTemp(p.backups, ".pending-")
	if err != nil {
		return s, err
	}
	defer os.RemoveAll(tmp)
	id := now.Format("20060102-150405.000000000") + "-" + strings.TrimPrefix(filepath.Base(tmp), ".pending-")
	dest := filepath.Join(p.backups, id)
	s = snapshot{ID: id, Created: now, Purpose: purpose, UserPath: p.saved, UserBackup: filepath.Join(dest, "Saved"), InstallPath: g.live, GameBackup: g.original}
	if err = p.validate(p.saved, false); err == nil {
		s.HasFiles = true
		s.Fingerprint, err = profileTree(p.saved, filepath.Join(tmp, "Saved"))
		if err != nil {
			return s, err
		}
		check, e := profileTree(filepath.Join(tmp, "Saved"), "")
		if e != nil || check != s.Fingerprint {
			return s, errors.New("The player backup could not be verified. No files were replaced.")
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return s, err
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return s, err
	}
	if err = writeNew(filepath.Join(tmp, "locations.json"), raw); err != nil {
		return s, err
	}
	return s, os.Rename(tmp, dest)
}

func readPlain(path string, maxSize int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if linked(info) || !info.Mode().IsRegular() || info.Size() > maxSize {
		return nil, fmt.Errorf("Unexpected file type or size for %s", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if int64(len(raw)) != info.Size() {
		return nil, errors.New("The file changed while being read. Reopen it and retry.")
	}
	return raw, err
}

// A single Linux user can have more than one Steam library. Their backups
// share an XDG directory, but only the selected prefix may be restored.
var otherProtonProfile = errors.New("This backup belongs to another Proton profile.")

func (p profile) readSnapshot(id string) (snapshot, error) {
	var s snapshot
	if !filepath.IsLocal(id) || id != filepath.Base(id) || strings.HasPrefix(id, ".") || strings.ContainsAny(id, "\\/:\x00") {
		return s, errors.New("Invalid backup name.")
	}
	dir := filepath.Join(p.backups, id)
	if err := p.validate(dir, false); err != nil {
		return s, err
	}
	data, err := readPlain(filepath.Join(dir, "locations.json"), 32768)
	if err != nil {
		return s, err
	}
	if json.Unmarshal(data, &s) != nil || s.ID != id || s.Created.IsZero() || !samePath(s.UserBackup, filepath.Join(dir, "Saved")) || strings.ContainsRune(s.Purpose, 0) || (s.HasFiles && len(s.Fingerprint) != 64) {
		return s, errors.New("Backup metadata does not match this player profile.")
	}
	if !samePath(s.UserPath, p.saved) {
		const suffix = "/steamapps/compatdata/1961460/pfx/drive_c/users/steamuser/AppData/Local/Playtime_Multiplayer/Saved"
		if !inside(p.local, p.backups) && strings.HasSuffix(p.saved, suffix) &&
			filepath.IsAbs(s.UserPath) && strings.HasSuffix(s.UserPath, suffix) {
			return s, otherProtonProfile
		}
		return s, errors.New("The backup does not match this player profile.")
	}
	s.UserBackup = filepath.Join(dir, "Saved")
	return s, nil
}
func (p profile) history() ([]snapshot, error) {
	if err := p.validate(p.backups, false); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	items, err := os.ReadDir(p.backups)
	if err != nil {
		return nil, err
	}
	var list []snapshot
	var invalid int
	for _, item := range items {
		if !item.IsDir() || strings.HasPrefix(item.Name(), ".") {
			continue
		}
		s, e := p.readSnapshot(item.Name())
		if errors.Is(e, otherProtonProfile) {
			continue
		}
		if e != nil {
			invalid++
			continue
		}
		if s.HasFiles {
			list = append(list, s)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Created.After(list[j].Created) })
	if invalid != 0 {
		return list, fmt.Errorf("%d damaged or incompatible backups were skipped.", invalid)
	}
	return list, nil
}
func (p profile) restore(g installation, id string) error {
	if err := checkIdle(); err != nil {
		return err
	}
	s, err := p.readSnapshot(id)
	if err != nil {
		return err
	}
	if !s.HasFiles {
		return errors.New("There are no saved files in this snapshot.")
	}
	if err = p.validate(filepath.Dir(p.saved), true); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(p.saved), ".P2RT-restore-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp) // A nonempty recovery folder must never be deleted.
	stage := filepath.Join(tmp, "Incoming")
	old := filepath.Join(tmp, "Previous")
	defer os.RemoveAll(stage)
	digest, err := profileTree(s.UserBackup, stage)
	if err != nil {
		return err
	}
	staged, e := profileTree(stage, "")
	if e != nil || digest != s.Fingerprint || staged != digest {
		return errors.New("This backup has changed or could not be copied safely. The current player files are untouched.")
	}
	before, err := p.backup(g, "Before user restore")
	if err != nil {
		return err
	}
	if err = checkIdle(); err != nil {
		return err
	}
	if !before.HasFiles {
		if exists(p.saved) {
			return errors.New("Saved files appeared during restore. Please retry.")
		}
		if err = checkIdle(); err != nil {
			return err
		}
		return os.Rename(stage, p.saved)
	}
	now, err := profileTree(p.saved, "")
	if err != nil || now != before.Fingerprint {
		return errors.New("Player files changed during restore. Close the game and try again.")
	}
	if err = checkIdle(); err != nil {
		return err
	}
	if err = swapFolders(p.saved, old, stage, os.Rename); err != nil {
		return err
	}
	// A verified, separately restorable snapshot now exists. Only clear
	// the displaced duplicate after checking it still matches that snapshot.
	if again, e := profileTree(old, ""); e == nil && again == before.Fingerprint {
		_ = os.RemoveAll(old)
	}
	return nil
}

const maxINI = 4 << 20

type iniFile struct {
	Path     string
	Original []byte
	Text     string
}

func (p profile) configPath() (string, error) {
	for _, version := range []string{"WindowsNoEditor", "Windows"} {
		dir := filepath.Join(p.saved, "Config", version)
		if err := p.validate(dir, false); err == nil {
			return dir, nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
	}
	return "", errors.New("Start Project: Playtime once and close it to create your local settings. To populate Input.ini, change a key binding in the game first.")
}
func (p profile) iniFiles() ([]string, error) {
	dir, err := p.configPath()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".ini") {
			info, e2 := e.Info()
			if e2 != nil || !info.Mode().IsRegular() || linked(info) {
				continue
			}
			names = append(names, e.Name())
		}
	}
	rank := func(name string) int {
		switch strings.ToLower(name) {
		case "gameusersettings.ini":
			return 0
		case "input.ini":
			return 1
		case "engine.ini":
			return 2
		}
		return 3
	}
	sort.SliceStable(names, func(i, j int) bool { return rank(names[i]) < rank(names[j]) })
	if len(names) == 0 {
		return nil, errors.New("No INI files found. Run the game once and close it before editing.")
	}
	return names, nil
}
func (p profile) loadINI(name string) (iniFile, error) {
	var f iniFile
	if !filepath.IsLocal(name) || filepath.Base(name) != name || !strings.EqualFold(filepath.Ext(name), ".ini") || strings.ContainsAny(name, "/\\:") {
		return f, errors.New("Select an INI file in this profile.")
	}
	dir, err := p.configPath()
	if err != nil {
		return f, err
	}
	f.Path = filepath.Join(dir, name)
	f.Original, err = readPlain(f.Path, maxINI)
	if err != nil {
		return f, err
	}
	f.Text, err = decodeINI(f.Original)
	return f, err
}

// Reuse a pre-editor backup only if both its contents and the current
// profile still hash to the exact same snapshot for this installation.
func (p profile) ensureEditorBackup(g installation, purpose string) error {
	if err := p.validate(p.saved, false); err != nil {
		return err
	}
	if history, err := p.history(); err == nil && len(history) > 0 {
		last := history[0]
		if samePath(last.InstallPath, g.live) {
			current, e := profileTree(p.saved, "")
			if e != nil {
				return e
			}
			if current == last.Fingerprint {
				if previous, e := profileTree(last.UserBackup, ""); e == nil && previous == current {
					return nil
				}
			}
		}
	}
	_, err := p.backup(g, purpose)
	return err
}

func (p profile) apply(g installation, f iniFile, edited string) error {
	if err := checkIdle(); err != nil {
		return err
	}
	updated, err := encodeINI(f.Original, edited)
	if err != nil {
		return err
	}
	if len(updated) > maxINI {
		return errors.New("The edited settings exceed 4 MiB.")
	}
	if bytes.Equal(f.Original, updated) {
		return nil
	}
	check := func() error {
		current, e := p.loadINI(filepath.Base(f.Path))
		if e != nil {
			return e
		}
		if !samePath(current.Path, f.Path) || !bytes.Equal(current.Original, f.Original) {
			return errors.New("Another program changed this file. Reopen the editor before applying.")
		}
		return nil
	}
	if err = check(); err != nil {
		return err
	}
	if info, e := os.Lstat(f.Path); e != nil {
		return e
	} else if info.Mode().Perm()&0222 == 0 {
		return errors.New("This INI is read-only. P2RT has left its permissions unchanged.")
	}
	if err = p.ensureEditorBackup(g, "Before editing "+filepath.Base(f.Path)); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(f.Path), ".P2RT-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(updated); err == nil {
		err = tmp.Sync()
	}
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if err = checkIdle(); err != nil {
		return err
	}
	if err = check(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), f.Path)
}
