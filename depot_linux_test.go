//go:build linux

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func linuxReceiptFixture(alias string) string {
	return fmt.Sprintf(`[Console] Depot download complete : "%s" (13 files, manifest %d)`, depotPath(alias), phaseManifest)
}
func TestLinuxReceiptAliases(t *testing.T) {
	home, g := discoveryLinuxSD(t)
	for _, alias := range []string{".steam/root", ".steam/steam", "alias with spaces"} {
		path := filepath.Join(home, alias)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		root := g.steam
		if alias == "alias with spaces" {
			root = g.library
		}
		if err := os.Symlink(root, path); err != nil {
			t.Fatal(err)
		}
		if root == g.library {
			discoveryFixture(t, g.steam, "libraryfolders.vdf", fmt.Sprintf(`"libraryfolders" {"1" {"path" %q}}`, path))
		}
		for _, name := range []string{path, filepath.Join("~", alias), root} {
			raw := linuxReceiptFixture(name)
			got := linuxReceipt(g, raw)
			if got != linuxReceiptFixture(root) || !validReceipt(got, depotPath(root), 13) || validReceipt(got, depotPath(root), 14) {
				t.Fatalf("bad normalization: %q -> %q", raw, got)
			}
		}
	}
	// The mapped receipt also works with the shared Steam source checker.
	if err := os.MkdirAll(depotPath(g.library), 0700); err != nil {
		t.Fatal(err)
	}
	dir, err := g.source(linuxReceipt(g, linuxReceiptFixture(filepath.Join(home, "alias with spaces"))))
	if err != nil || dir != depotPath(g.library) {
		t.Fatal(dir, err)
	}
}

func TestLinuxReceiptFlatpak(t *testing.T) {
	home := discoveryLinuxHome(t)
	flat := filepath.Join(home, ".var/app/com.valvesoftware.Steam/.local/share/Steam")
	g := installationFor(flat, discoveryLinuxGame(t, flat))
	for _, alias := range []string{filepath.Join(home, ".local/share/Steam"), "~/.steam/root", "~/.steam/steam", flat} {
		raw := strings.Replace(linuxReceiptFixture(alias), "13 files, ", "", 1)
		if got := linuxReceipt(g, raw); !validReceipt(got, depotPath(flat), 13) {
			t.Errorf("not normalized: %s", got)
		}
	}
}

func TestLinuxReceiptNoForeignPaths(t *testing.T) {
	home, g := discoveryLinuxSD(t)
	unknown := filepath.Join(home, "unregistered")
	if err := os.Symlink(g.steam, unknown); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(home, "other Steam")
	discoveryLinuxGame(t, other)
	if err := os.MkdirAll(filepath.Join(home, ".steam"), 0700); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(home, ".steam/root")
	if err := os.Symlink(other, root); err != nil {
		t.Fatal(err)
	}
	wrong := linuxReceiptFixture(root)
	for _, raw := range []string{"", consoleCommand, linuxReceiptFixture(unknown), wrong,
		strings.Replace(wrong, "/steamapps/", "/wrong/steamapps/", 1),
		strings.Replace(wrong, "depot_1961461", "depot_1961460", 1),
		strings.Replace(wrong, "/steamapps/", "/bar/../steamapps/", 1),
		strings.Replace(wrong, fmt.Sprint(phaseManifest), "111", 1),
		linuxReceiptFixture("steam"), linuxReceiptFixture("/some/other/directory")} {
		if got := linuxReceipt(g, raw); got != raw {
			t.Fatalf("rewrote foreign receipt %q -> %q", raw, got)
		}
	}
}
