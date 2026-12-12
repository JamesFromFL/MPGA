//go:build linux

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// All discovery inputs, including HOME and both XDG roots, live here.
// Do not scan or open any real user's Steam or Proton data in these tests.
func discoveryLinuxHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_STATE_HOME", "")
	return home
}

func discoveryLinuxGame(t *testing.T, root string) string {
	t.Helper()
	dir := "Poppy Playtime - Multiplayer"
	discoveryFixture(t, root, "appmanifest_1961460.acf", fmt.Sprintf(`"AppState" { "appid" "1961460" "installdir" %q }`, dir))
	game := filepath.Join(root, "steamapps/common", dir)
	for _, file := range []string{launcher, shipping} {
		putFile(t, filepath.Join(game, file), "synthetic fixture")
	}
	return game
}

func discoveryLinuxSD(t *testing.T) (string, installation) {
	t.Helper()
	home := discoveryLinuxHome(t)
	steam := filepath.Join(home, ".local/share/Steam")
	sd := filepath.Join(home, "run/media/deck/Card with spaces/Steam Library")
	game := discoveryLinuxGame(t, sd)
	discoveryFixture(t, steam, "libraryfolders.vdf", fmt.Sprintf(`"libraryfolders" {
   "0" {"path" %q}
   "1" {"path" %q "apps" {"1961460" "1200"}}
   "2" {"path" %q}
   "3" {"path" "relative"}
 }`, steam, sd, filepath.Join(home, "unmounted")))
	return home, installationFor(steam, game)
}

func makeDiscoveryLocal(t *testing.T, lib string, saves bool) string {
	t.Helper()
	local := filepath.Join(lib, "steamapps/compatdata/1961460/pfx/drive_c/users/steamuser/AppData/Local")
	if err := os.MkdirAll(local, 0700); err != nil {
		t.Fatal(err)
	}
	if saves {
		putFile(t, filepath.Join(local, "Playtime_Multiplayer/Saved/SaveGames/a.sav"), "synthetic")
	}
	return local
}

func TestLinuxDiscoverySteamDeck(t *testing.T) {
	home, want := discoveryLinuxSD(t)
	dot := filepath.Join(home, ".steam")
	if err := os.Mkdir(dot, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"root", "steam"} {
		if err := os.Symlink(want.steam, filepath.Join(dot, name)); err != nil {
			t.Fatal(err)
		}
	}
	for _, selected := range []string{"", want.steam, filepath.Join(dot, "steam"), want.library, filepath.Join(want.library, "steamapps"), want.live} {
		g, err := linuxInstall(selected)
		if err != nil || g != want {
			t.Fatalf("selection %q: %+v, %v", selected, g, err)
		}
	}
	for _, invalid := range []string{filepath.Join(filepath.Dir(want.live), "Different Game"), "steamapps", filepath.Join(home, "no such library")} {
		if _, err := linuxInstall(invalid); err == nil {
			t.Fatalf("accepted %q", invalid)
		}
	}
}

func TestLinuxDiscoveryFlatpakAndLegacy(t *testing.T) {
	for _, suffix := range []string{".var/app/com.valvesoftware.Steam/.local/share/Steam", ".var/app/com.valvesoftware.Steam/data/steam", ".steam/debian-installation", ".local/share/steam", "xdg/Steam"} {
		t.Run(suffix, func(t *testing.T) {
			home := discoveryLinuxHome(t)
			t.Setenv("XDG_DATA_HOME", filepath.Join(home, "xdg"))
			root := filepath.Join(home, suffix)
			game := discoveryLinuxGame(t, root)
			g, err := linuxInstall("")
			if err != nil || g != installationFor(root, game) {
				t.Fatalf("got %+v / %v", g, err)
			}
		})
	}
}

func TestLinuxDiscoverySecondaryAlias(t *testing.T) {
	home := discoveryLinuxHome(t)
	client := filepath.Join(home, ".local/share/Steam")
	sd := filepath.Join(home, "SD Card")
	alias := filepath.Join(home, "SD alias")
	want := installationFor(client, discoveryLinuxGame(t, sd))
	if err := os.Symlink(sd, alias); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(client, "steamapps"), 0700); err != nil {
		t.Fatal(err)
	}
	putFile(t, filepath.Join(client, "config/libraryfolders.vdf"), fmt.Sprintf(`"LibraryFolders" {"1" %q "2" %q}`, alias, sd))
	for _, selected := range []string{"", alias, client} {
		g, err := linuxInstall(selected)
		if err != nil || g != want {
			t.Fatalf("selection %q: %+v / %v", selected, g, err)
		}
	}
}

func TestLinuxDiscoveryAmbiguousAndInterrupted(t *testing.T) {
	home := discoveryLinuxHome(t)
	native := filepath.Join(home, ".local/share/Steam")
	flat := filepath.Join(home, ".var/app/com.valvesoftware.Steam/.local/share/Steam")
	one := installationFor(native, discoveryLinuxGame(t, native))
	two := installationFor(flat, discoveryLinuxGame(t, flat))
	if _, err := linuxInstall(""); err == nil {
		t.Fatal("guessed between separate games")
	}
	for _, g := range []installation{one, two} {
		if got, err := linuxInstall(g.live); err != nil || got != g {
			t.Fatalf("manual selection: %+v / %v", got, err)
		}
	}
	if err := os.Mkdir(one.vault, 0700); err != nil {
		t.Fatal(err)
	}
	if err := one.writeRecord(strings.Repeat("0", 64)); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(one.live, one.original); err != nil {
		t.Fatal(err)
	}
	got, err := linuxInstall(one.steam)
	if err != nil || got != one {
		t.Fatalf("lost recovery: %+v / %v", got, err)
	}
	if state, err := got.state(); err != nil || state != interrupted {
		t.Fatal(state, err)
	}
}

func TestLinuxDiscoveryProton(t *testing.T) {
	for _, primary := range []bool{false, true} {
		home, g := discoveryLinuxSD(t)
		if _, err := linuxProfile(g); err == nil || !strings.Contains(err.Error(), "Proton") {
			t.Fatal("missing prefix", err)
		}
		lib, other := g.library, g.steam
		if primary {
			lib, other = other, lib
		}
		local := makeDiscoveryLocal(t, lib, false)
		p, err := linuxProfile(g)
		if err != nil || p.local != local || exists(p.saved) {
			t.Fatalf("empty prefix: %+v / %v", p, err)
		}
		makeDiscoveryLocal(t, lib, true)
		p, err = linuxProfile(g)
		if err != nil || p.local != local || p.saved != filepath.Join(local, "Playtime_Multiplayer/Saved") {
			t.Fatalf("actual prefix: %+v / %v", p, err)
		}
		if p.backups != filepath.Join(home, ".local/state/mpga/p2rt/1961460/Backups") || exists(p.backups) {
			t.Fatal("unexpected backups", p.backups)
		}
		t.Setenv("XDG_STATE_HOME", filepath.Join(home, "User state"))
		p, err = linuxProfile(g)
		if err != nil || p.backups != filepath.Join(home, "User state/mpga/p2rt/1961460/Backups") {
			t.Fatalf("XDG: %+v / %v", p, err)
		}
		t.Setenv("XDG_STATE_HOME", local)
		if _, err := linuxProfile(g); err == nil {
			t.Fatal("allowed backups in Proton")
		}
		t.Setenv("XDG_STATE_HOME", "relative")
		makeDiscoveryLocal(t, other, true)
		if _, err := linuxProfile(g); err == nil || !strings.Contains(err.Error(), "Two") {
			t.Fatal("guessed between profiles", err)
		}
	}
}

func TestLinuxDiscoveryRejectsRedirects(t *testing.T) {
	for _, target := range []string{"steamapps/appmanifest_1961460.acf", "steamapps/common/Poppy Playtime - Multiplayer", "steamapps/compatdata/1961460/pfx", "steamapps/compatdata/1961460/pfx/drive_c/users/steamuser/AppData/Local/Playtime_Multiplayer/Saved"} {
		home, g := discoveryLinuxSD(t)
		makeDiscoveryLocal(t, g.library, true)
		other := filepath.Join(home, "unauthorized")
		file := filepath.Join(g.library, target)
		if err := os.Rename(file, other); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(other, file); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(target, "compatdata") {
			if _, err := linuxProfile(g); err == nil {
				t.Fatalf("accepted %s", target)
			}
		} else if _, err := linuxInstall(""); err == nil {
			t.Fatalf("accepted %s", target)
		}
	}
}

func TestLinuxDiscoveryExternalBackup(t *testing.T) {
	home, g := discoveryLinuxSD(t)
	local := makeDiscoveryLocal(t, g.steam, true)
	// A removable drive may point its compatdata at the internal library.
	if err := os.Symlink(filepath.Join(g.steam, "steamapps/compatdata"), filepath.Join(g.library, "steamapps/compatdata")); err != nil {
		t.Fatal(err)
	}
	p, err := linuxProfile(g)
	if err != nil || p.local != local {
		t.Fatalf("primary prefix alias: %+v / %v", p, err)
	}
	s, err := p.backup(g, "Synthetic test")
	if err != nil {
		t.Fatal(err)
	}
	if !inside(filepath.Join(home, ".local/state"), s.UserBackup) || inside(local, s.UserBackup) {
		t.Fatal(s.UserBackup)
	}
	requireFile(t, filepath.Join(s.UserBackup, "SaveGames/a.sav"), "synthetic")
	if history, err := p.history(); err != nil || len(history) != 1 || history[0].ID != s.ID {
		t.Fatalf("history: %+v / %v", history, err)
	}
}

func TestLinuxDiscoveryRedirectedState(t *testing.T) {
	home, g := discoveryLinuxSD(t)
	local := makeDiscoveryLocal(t, g.library, true)
	bad := filepath.Join(home, "state symlink")
	if err := os.Symlink(local, bad); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_STATE_HOME", bad)
	if p, err := linuxProfile(g); err == nil {
		if _, err = p.backup(g, "must fail"); err == nil {
			t.Fatal("created backup through a symlink")
		}
	}
	requireAbsent(t, filepath.Join(local, "mpga"))
}
