package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

const (
	testInputINI = "[/Script/Engine.InputSettings]\r\nActionMappings=(ActionName=\"Jump\",Key=SpaceBar)\r\n"
	testSave     = "\x00\xffsynthetic save\x00"
)

// Never infer a profile or Steam path from the machine running the tests.
func profileFixture(t *testing.T) (profile, installation) {
	t.Helper()
	root := t.TempDir()
	p := userProfile(filepath.Join(root, "Local"))
	steam := filepath.Join(root, "Steam")
	g := installationFor(steam, filepath.Join(steam, "steamapps", "common", "Test Game"))
	cfg := filepath.Join(p.saved, "Config", "WindowsNoEditor")
	putFile(t, filepath.Join(cfg, "Input.ini"), testInputINI)
	putFile(t, filepath.Join(cfg, "GameUserSettings.ini"), "[Settings]\r\nVolume=80\r\n")
	putFile(t, filepath.Join(p.saved, "SaveGames", "slot.sav"), testSave)
	if err := os.Mkdir(filepath.Join(p.saved, "Empty"), 0700); err != nil {
		t.Fatal(err)
	}
	return p, g
}

func mustSnapshot(t *testing.T, p profile, g installation, purpose string) snapshot {
	t.Helper()
	s, err := p.backup(g, purpose)
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.readSnapshot(s.ID)
	if err != nil || got != s || got.UserPath != p.saved || got.InstallPath != g.live ||
		got.GameBackup != g.original || !strings.Contains(got.caption(), purpose) {
		t.Fatalf("snapshot did not round-trip: %+v, %v", got, err)
	}
	return s
}

func TestProfileEditAndRestore(t *testing.T) {
	p, g := profileFixture(t)
	f, err := p.loadINI("Input.ini")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.apply(g, f, f.Text); err != nil {
		t.Fatal(err)
	}
	requireAbsent(t, p.backups)
	edited := strings.Replace(f.Text, "SpaceBar", "MouseWheelUp", 1)
	if err := p.apply(g, f, edited); err != nil {
		t.Fatal(err)
	}
	requireFile(t, f.Path, edited)
	history, err := p.history()
	if err != nil || len(history) != 1 {
		t.Fatalf("expected a single pre-edit backup: %v, %v", history, err)
	}
	before := history[0]
	requireFile(t, filepath.Join(before.UserBackup, "Config", "WindowsNoEditor", "Input.ini"), testInputINI)
	requireFile(t, filepath.Join(before.UserBackup, "SaveGames", "slot.sav"), testSave)
	newFile := filepath.Join(p.saved, "SaveGames", "new.sav")
	putFile(t, newFile, "new progress")
	if err := p.restore(g, before.ID); err != nil {
		t.Fatal(err)
	}
	requireFile(t, f.Path, testInputINI)
	requireAbsent(t, newFile) // Restoration replaces the tree, never merges it.
	if err := plainDir(filepath.Join(p.saved, "Empty")); err != nil {
		t.Fatal(err)
	}
	history, err = p.history()
	if err != nil || len(history) != 2 || history[0].Created.Before(history[1].Created) {
		t.Fatalf("expected two snapshots, newest first: %v, %v", history, err)
	}
	recovery := history[0]
	if recovery.ID == before.ID {
		recovery = history[1] // Coarse Windows clocks can give equal timestamps.
	}
	if recovery.ID == before.ID || recovery.Fingerprint == before.Fingerprint {
		t.Fatal("restore lost the new profile or reused an existing backup")
	}
	requireFile(t, filepath.Join(recovery.UserBackup, "SaveGames", "new.sav"), "new progress")
	if err := p.restore(g, recovery.ID); err != nil {
		t.Fatal(err)
	}
	requireFile(t, f.Path, edited)
	requireFile(t, newFile, "new progress")
	requireFile(t, filepath.Join(before.UserBackup, "Config", "WindowsNoEditor", "Input.ini"), testInputINI)
}

func TestProfileMissingSaved(t *testing.T) {
	p, g := profileFixture(t)
	full := mustSnapshot(t, p, g, "Initial")
	if err := os.Rename(p.saved, filepath.Join(p.local, "Moved aside")); err != nil {
		t.Fatal(err)
	}
	empty := mustSnapshot(t, p, g, "Missing")
	if empty.HasFiles || empty.ID == full.ID {
		t.Fatal("missing profile overwrote the previous snapshot")
	}
	if history, err := p.history(); err != nil || len(history) != 1 || history[0].ID != full.ID {
		t.Fatalf("expected only the restorable snapshot: %v, %v", history, err)
	}
	if err := p.restore(g, empty.ID); err == nil {
		t.Fatal("restored a missing profile")
	}
	requireAbsent(t, p.saved)
	if err := p.restore(g, full.ID); err != nil {
		t.Fatal(err)
	}
	requireFile(t, filepath.Join(p.saved, "SaveGames", "slot.sav"), testSave)
}

func TestProfileDamagedBackup(t *testing.T) {
	for _, damage := range []string{"same size", "extra file", "removed empty folder"} {
		t.Run(damage, func(t *testing.T) {
			p, g := profileFixture(t)
			s := mustSnapshot(t, p, g, "Initial")
			switch damage {
			case "same size":
				putFile(t, filepath.Join(s.UserBackup, "SaveGames", "slot.sav"), strings.Repeat("x", len(testSave)))
			case "extra file":
				putFile(t, filepath.Join(s.UserBackup, "extra.sav"), "unlisted")
			case "removed empty folder":
				if err := os.Remove(filepath.Join(s.UserBackup, "Empty")); err != nil {
					t.Fatal(err)
				}
			}
			slot := filepath.Join(p.saved, "SaveGames", "slot.sav")
			putFile(t, slot, "new progress")
			if err := p.restore(g, s.ID); err == nil {
				t.Fatal("accepted a damaged backup")
			}
			requireFile(t, slot, "new progress")
			requireAbsent(t, filepath.Join(p.saved, "extra.sav"))
		})
	}
}

func TestProfileMetadataGuards(t *testing.T) {
	p, g := profileFixture(t)
	valid := mustSnapshot(t, p, g, "Keep")
	s := mustSnapshot(t, p, g, "Damaged")
	meta := filepath.Join(p.backups, s.ID, "locations.json")
	outside := t.TempDir()
	putFile(t, filepath.Join(outside, "protected"), "untouched")
	for _, kind := range []string{"user path", "backup path", "different ID", "bad digest", "truncated", "oversized"} {
		t.Run(kind, func(t *testing.T) {
			bad := s
			switch kind {
			case "user path":
				bad.UserPath = outside
			case "backup path":
				bad.UserBackup = valid.UserBackup
			case "different ID":
				bad.ID = valid.ID
			case "bad digest":
				bad.Fingerprint = "invalid"
			}
			raw, err := json.Marshal(bad)
			if err != nil {
				t.Fatal(err)
			}
			if kind == "truncated" {
				raw = raw[:len(raw)/2]
			} else if kind == "oversized" {
				raw = append(raw, strings.Repeat(" ", 32769)...)
			}
			putFile(t, meta, string(raw))
			if err := p.restore(g, s.ID); err == nil {
				t.Fatal("restored using untrusted metadata")
			}
			if history, err := p.history(); err == nil || len(history) != 1 || history[0].ID != valid.ID {
				t.Fatalf("expected valid history plus a warning: %v, %v", history, err)
			}
			requireFile(t, filepath.Join(outside, "protected"), "untouched")
			requireFile(t, filepath.Join(p.saved, "SaveGames", "slot.sav"), testSave)
		})
	}
}

func TestProfilePathGuards(t *testing.T) {
	p, g := profileFixture(t)
	s := mustSnapshot(t, p, g, "Initial")
	outside := filepath.Join(t.TempDir(), "other")
	if err := p.validate(outside, true); err == nil {
		t.Fatal("created a folder outside LocalAppData")
	}
	requireAbsent(t, outside)
	for _, id := range []string{"", ".", "..", ".pending-123", "../" + s.ID, "bogus/../" + s.ID,
		"abc\\" + s.ID, s.ID + ":stream", filepath.Dir(s.UserBackup)} {
		if _, err := p.readSnapshot(id); err == nil {
			t.Errorf("accepted backup ID %q", id)
		}
	}
	f, err := p.loadINI("Input.ini")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(f.Path)
	putFile(t, filepath.Join(dir, "ignore.txt"), "text")
	putFile(t, filepath.Join(dir, "Nested", "Input.ini"), testInputINI)
	putFile(t, filepath.Join(filepath.Dir(dir), "Input.ini"), testInputINI)
	for _, name := range []string{"", "ignore.txt", "Input.ini:extra.ini", "../Input.ini", `..\Input.ini`,
		"Nested/Input.ini", `Nested\Input.ini`, f.Path} {
		if _, err := p.loadINI(name); err == nil {
			t.Errorf("accepted INI name %q", name)
		}
	}
	// Forging an editor path must not redirect writes even when the filename
	// and original bytes exactly match a real file in the configuration folder.
	forged := f
	forged.Path = filepath.Join(outside, "Input.ini")
	putFile(t, forged.Path, testInputINI)
	if err := p.apply(g, forged, "changed"); err == nil {
		t.Fatal("wrote outside the configuration folder")
	}
	requireFile(t, forged.Path, testInputINI)
	requireFile(t, f.Path, testInputINI)
}

func TestProfileINISelection(t *testing.T) {
	p, _ := profileFixture(t)
	base := filepath.Join(p.saved, "Config")
	cfg := filepath.Join(base, "WindowsNoEditor")
	putFile(t, filepath.Join(base, "Windows", "Input.ini"), "fallback")
	putFile(t, filepath.Join(cfg, "Other.INI"), "misc")
	putFile(t, filepath.Join(cfg, "Engine.ini"), "engine")
	putFile(t, filepath.Join(cfg, "notes.txt"), "not settings")
	putFile(t, filepath.Join(cfg, "Folder.ini", "inside.ini"), "nested")
	want := []string{"GameUserSettings.ini", "Input.ini", "Engine.ini", "Other.INI"}
	if got, err := p.iniFiles(); err != nil || !slices.Equal(got, want) {
		t.Fatalf("wrong INI selection or order: %v, %v", got, err)
	}
	if err := os.Rename(cfg, filepath.Join(base, "Old")); err != nil {
		t.Fatal(err)
	}
	if f, err := p.loadINI("Input.ini"); err != nil || f.Text != "fallback" {
		t.Fatalf("Windows fallback: %+v, %v", f, err)
	}
}

func TestProfileEditGuards(t *testing.T) {
	p, g := profileFixture(t)
	f, err := p.loadINI("Input.ini")
	if err != nil {
		t.Fatal(err)
	}
	tooLarge := strings.Repeat("x", maxINI+1)
	if err := p.apply(g, f, tooLarge); err == nil {
		t.Fatal("accepted an oversized edit")
	}
	requireFile(t, f.Path, testInputINI)
	changed := strings.Replace(testInputINI, "SpaceBar", "LeftCtrl", 1)
	putFile(t, f.Path, changed)
	if err := p.apply(g, f, "stale edit"); err == nil {
		t.Fatal("overwrote a concurrent change of the same length")
	}
	requireFile(t, f.Path, changed)
	putFile(t, f.Path, tooLarge)
	if _, err := p.loadINI("Input.ini"); err == nil {
		t.Fatal("loaded an oversized file")
	}
	requireAbsent(t, p.backups)
}

func TestProfileLinks(t *testing.T) {
	for _, kind := range []string{"INI", "backup root", "snapshot data", "snapshot metadata"} {
		t.Run(kind, func(t *testing.T) {
			p, g := profileFixture(t)
			var id, path string
			switch kind {
			case "INI":
				path = filepath.Join(p.saved, "Config", "WindowsNoEditor", "Input.ini")
			case "backup root":
				path = filepath.Join(p.local, "MPGA")
			default:
				s := mustSnapshot(t, p, g, "Initial")
				id, path = s.ID, s.UserBackup
				if kind == "snapshot metadata" {
					path = filepath.Join(filepath.Dir(path), "locations.json")
				}
			}
			target := t.TempDir()
			if kind != "backup root" {
				target = filepath.Join(target, "external")
				if err := os.Rename(path, target); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Symlink(target, path); err != nil {
				t.Skipf("symbolic links unavailable: %v", err)
			}
			if info, err := os.Lstat(path); err != nil || info.Mode()&os.ModeSymlink == 0 {
				t.Skip("filesystem did not create a symbolic link")
			}
			if kind == "INI" {
				if _, err := p.loadINI("Input.ini"); err == nil {
					t.Fatal("read a linked INI")
				}
			}
			if id != "" {
				if err := p.restore(g, id); err == nil {
					t.Fatal("restored through a link")
				}
			} else if _, err := p.backup(g, "unsafe"); err == nil {
				t.Fatal("backed up through a link")
			}
			requireFile(t, filepath.Join(p.saved, "SaveGames", "slot.sav"), testSave)
		})
	}
}

func TestProfileWindowsJunction(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows junctions only")
	}
	p, g := profileFixture(t)
	// Use fixed relative names inside the fixture so cmd never parses a user path.
	cmd := exec.Command("cmd.exe", "/d", "/c", "mklink", "/J", "MPGA", "Playtime_Multiplayer")
	cmd.Dir = p.local
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("junction creation unavailable: %v %s", err, out)
	}
	if _, err := os.Lstat(filepath.Join(p.local, "MPGA")); err != nil {
		t.Skipf("junction not created: %v", err)
	}
	if _, err := p.backup(g, "unsafe"); err == nil {
		t.Fatal("accepted a junction in the backup path")
	}
	requireAbsent(t, filepath.Join(p.local, "Playtime_Multiplayer", "P2RT"))
}
