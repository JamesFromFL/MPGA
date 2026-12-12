package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWholeRollbackAndRestore(t *testing.T) {
	g, src, receipt := switchFixture(t)
	p := userProfile(t.TempDir())
	save := filepath.Join(p.saved, "SaveGames", "One.sav")
	putFile(t, save, "save")
	acf := filepath.Join(g.library, "steamapps", "appmanifest_1961460.acf")
	raw, e := os.ReadFile(acf)
	if e != nil {
		t.Fatal(e)
	}
	if e := g.rollback(p, ready, src, receipt, quietProgress); e != nil {
		t.Fatal(e)
	}
	requireState(t, g, phaseActive)
	info, e := readSteamSection(acf, "appstate")
	if e != nil || info["autoupdatebehavior"].text != "1" || !g.updateGuarded() {
		t.Fatal(e, info)
	}
	history, e := p.history()
	if e != nil || len(history) != 1 || history[0].GameBackup != g.original || history[0].InstallPath != g.live {
		t.Fatal(history, e)
	}
	requireFile(t, filepath.Join(history[0].UserBackup, "SaveGames", "One.sav"), "save")
	putFile(t, save, "new save")
	if err := g.restoreGame(phaseActive, quietProgress); err != nil {
		t.Fatal(err)
	}
	requireFile(t, save, "new save")
	requireFile(t, acf, string(raw))
	requireState(t, g, cached)
	if err := p.restore(g, history[0].ID); err != nil {
		t.Fatal(err)
	}
	requireFile(t, save, "save")
	if err := g.rollback(p, cached, "", "", quietProgress); err != nil {
		t.Fatal(err)
	}
	if err := g.restoreGame(phaseActive, quietProgress); err != nil {
		t.Fatal(err)
	}
	requireState(t, g, cached)
}
func TestNoBackupNoSwitch(t *testing.T) {
	g, src, receipt := switchFixture(t)
	p := userProfile(t.TempDir())
	putFile(t, p.backups, "blocked")
	if err := g.rollback(p, ready, src, receipt, quietProgress); err == nil {
		t.Fatal("ignored failed backup")
	}
	requireState(t, g, ready)
	if g.updateGuarded() {
		t.Fatal("unexpected update change")
	}
	requireFile(t, filepath.Join(g.live, launcher), "installed")
}
func TestRecoverUpdatePreferenceAlone(t *testing.T) {
	g, _, _ := switchFixture(t)
	if err := g.protectUpdates(); err != nil {
		t.Fatal(err)
	}
	if err := g.restoreGame(ready, quietProgress); err != nil {
		t.Fatal(err)
	}
	if g.updateGuarded() {
		t.Fatal("orphaned update backup")
	}
}

func TestEditorReusesOnlyIntactBackup(t *testing.T) {
	p, g := profileFixture(t)
	if err := p.ensureEditorBackup(g, "Editor"); err != nil {
		t.Fatal(err)
	}
	old, _ := p.history()
	if len(old) != 1 {
		t.Fatal(old)
	}
	f, err := p.loadINI("Input.ini")
	if err != nil {
		t.Fatal(err)
	}
	if err = p.apply(g, f, f.Text+"; first edit\r\n"); err != nil {
		t.Fatal(err)
	}
	list, _ := p.history()
	if len(list) != 1 {
		t.Fatal("unexpected duplicate backup")
	}
	if err = p.ensureEditorBackup(g, "Next edit"); err != nil {
		t.Fatal(err)
	}
	list, _ = p.history()
	if len(list) != 2 {
		t.Fatal("lost new snapshot")
	}
	for _, s := range list {
		putFile(t, filepath.Join(s.UserBackup, "SaveGames", "slot.sav"), "corrupted")
	}
	if err = p.ensureEditorBackup(g, "After damage"); err != nil {
		t.Fatal(err)
	}
	list, _ = p.history()
	if len(list) != 3 {
		t.Fatal("reused a corrupted snapshot")
	}
}
