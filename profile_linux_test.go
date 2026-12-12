package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSeparateLinuxState(t *testing.T) {
	p, g := profileFixture(t)
	base := t.TempDir()
	p.backups = filepath.Join(base, ".local/state/mpga/p2rt/1961460/Backups")
	if err := p.validate(filepath.Dir(p.backups), true); err == nil {
		t.Fatal("accepted writes above backup directory")
	}
	s := mustSnapshot(t, p, g, "External Linux state")
	save := filepath.Join(p.saved, "SaveGames/slot.sav")
	putFile(t, save, "modified")
	if err := p.restore(g, s.ID); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(save)
	if err != nil || string(data) != testSave {
		t.Fatal("external restore failed", err)
	}
	p.backups = filepath.Join(base, "via-link/Backups")
	if err := os.Symlink(t.TempDir(), filepath.Join(base, "via-link")); err != nil {
		t.Fatal(err)
	}
	if _, err := p.backup(g, "must fail"); err == nil {
		t.Fatal("followed state directory symlink")
	}
	if samePath("/home/Deck/test", "/home/deck/test") {
		t.Fatal("Linux paths must be case sensitive")
	}
}

func TestLinuxHistoryFiltersOnlyOtherProtonProfiles(t *testing.T) {
	_, g := discoveryLinuxSD(t)
	a := userProfile(makeDiscoveryLocal(t, g.steam, true))
	b := userProfile(makeDiscoveryLocal(t, g.library, true))
	a.backups = filepath.Join(t.TempDir(), "P2RT/Backups")
	b.backups = a.backups
	first := mustSnapshot(t, a, g, "First prefix")
	second := mustSnapshot(t, b, g, "Second prefix")
	if err := b.restore(g, first.ID); err == nil {
		t.Fatal("cross-prefix restore was allowed")
	}
	got, err := b.history()
	if err != nil || len(got) != 1 || got[0].ID != second.ID {
		t.Fatalf("wrong prefix history: %v %v", got, err)
	}
	putFile(t, filepath.Join(a.backups, first.ID, "locations.json"), "{")
	if _, err := b.history(); err == nil {
		t.Fatal("corrupt metadata went unnoticed")
	}
}
