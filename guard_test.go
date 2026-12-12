package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOnlyKnownSteamDepots(t *testing.T) {
	g, src, receipt := switchFixture(t)
	if !g.isDownload(src) {
		t.Fatal("Steam's own depot was rejected")
	}
	other := depotPath(t.TempDir())
	if g.isDownload(other) || g.isDownload(filepath.Join(g.live, "app_1961460", "depot_1961461")) {
		t.Fatal("accepted unknown root")
	}
	if err := os.MkdirAll(filepath.Dir(other), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(src, other); err != nil {
		t.Fatal(err)
	}
	if err := g.change(ready, other, strings.Replace(receipt, src, other, 1), quietProgress); err == nil {
		t.Fatal("moved a non-Steam folder")
	}
	requireFile(t, filepath.Join(g.live, launcher), "installed")
	requireFile(t, filepath.Join(other, launcher), "previous")
	if !inside(g.live, filepath.Join(g.live, "bin", "tool.exe")) || inside(g.live, g.live+" backup") {
		t.Fatal("bad containment test")
	}
}

func TestLocalSavesAndLogs(t *testing.T) {
	g, src, receipt := switchFixture(t)
	if err := g.change(ready, src, receipt, quietProgress); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Logs/Playtime.log", "Config/WindowsNoEditor/Game.ini", "SaveGames/slot.sav"} {
		putFile(t, filepath.Join(g.live, "Playtime_Multiplayer", "Saved", name), "user data")
	}
	if err := g.change(phaseActive, "", "", quietProgress); err != nil {
		t.Fatal(err)
	}
	if err := g.change(cached, "", "", quietProgress); err != nil {
		t.Fatal(err)
	}
	requireFile(t, filepath.Join(g.live, "Playtime_Multiplayer/Saved/SaveGames/slot.sav"), "user data")
	if err := g.change(phaseActive, "", "", quietProgress); err != nil {
		t.Fatal(err)
	}
	putFile(t, filepath.Join(g.stored, "Playtime_Multiplayer/Saved/Config/bad.dll"), "unknown")
	if err := g.change(cached, "", "", quietProgress); err == nil {
		t.Fatal("ignored a modified binary")
	}
	requireState(t, g, cached)
}

func TestReceiptWithoutCount(t *testing.T) {
	g, src, _ := switchFixture(t)
	line := fmt.Sprintf("Depot download complete : \"%s\" (manifest %d)", src, phaseManifest)
	if err := g.change(ready, src, line, quietProgress); err != nil {
		t.Fatal(err)
	}
	requireState(t, g, phaseActive)
	putFile(t, g.record, strings.Repeat("a", 8193))
	if _, err := g.state(); err == nil {
		t.Fatal("accepted oversized metadata")
	}
}

func TestDirectoryCannotStandInForPack(t *testing.T) {
	g, src, receipt := switchFixture(t)
	name := filepath.Join(src, pack)
	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(name, 0700); err != nil {
		t.Fatal(err)
	}
	if err := g.change(ready, src, receipt, quietProgress); err == nil {
		t.Fatal("accepted a directory as main data file")
	}
	requireState(t, g, ready)
}
