package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
)

func discoveryFixture(t *testing.T, library, file, contents string) {
	t.Helper()
	apps := filepath.Join(library, "steamapps")
	if err := os.MkdirAll(filepath.Join(apps, "common"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(apps, file), []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestSteamLibraryDiscovery(t *testing.T) {
	root := t.TempDir()
	steam := filepath.Join(root, "Steam")
	secondary := filepath.Join(root, "Another Library")
	other := filepath.Join(root, "Library 十")
	discoveryFixture(t, steam, "libraryfolders.vdf", "\uFEFF"+fmt.Sprintf(`"libraryfolders"
{
    "0" { "path" %q "apps" { "1961460" "42" } }
    "2" %q
    "1" { "path" %q }  // prefer Steam order
    "3" { "path" %q }
    "4" { "path" "relative" }
}`, steam, other, secondary, secondary))
	if found := findLibraries(steam); !slices.Equal(found, []string{steam, secondary, other}) {
		t.Fatalf("library order: %v", found)
	}
	const file = "appmanifest_1961460.acf"
	discoveryFixture(t, steam, file, `"AppState" { "appid" "9999" "installdir" "Wrong" }`)
	discoveryFixture(t, secondary, file, `"AppState" { "AppID" "1961460" "StateFlags" "6"
        "Nested" { "installdir" "Wrong" } "InstallDir" "Poppy Playtime - Multiplayer" }`)
	expected := filepath.Join(secondary, "steamapps", "common", "Poppy Playtime - Multiplayer")
	if path, err := findInstall(steam); err != nil || path != expected {
		t.Fatalf("interrupted swap path = %q, %v", path, err)
	}
	if err := os.Mkdir(expected, 0700); err != nil {
		t.Fatal(err)
	}
	if path, err := findInstall(steam); err != nil || path != expected {
		t.Fatalf("installed path = %q, %v", path, err)
	}
}

func TestSteamInstallGuards(t *testing.T) {
	library := t.TempDir()
	const file = "appmanifest_1961460.acf"
	for _, name := range []string{"", ".", "..", "../Game", `..\Game`, `C:\Game`, "disk:stream", "Game.", "Game ", "Game*"} {
		discoveryFixture(t, library, file, `"AppState" { "appid" "1961460" "installdir" `+strconv.Quote(name)+` }`)
		if path, err := gameAt(library); err == nil {
			t.Errorf("accepted unsafe folder %q: %q", name, path)
		}
	}
	for _, contents := range []string{
		`"AppState" { "appid" "1961460" "installdir" "Game"`,
		`"AppState" { "appid" "1961460" "installdir" "Game" "InstallDir" "Other" }`,
		`"AppState" { "appid" "1234" "installdir" "Game" }`,
		`"AppState" { "nested" { "appid" "1961460" } "installdir" "Game" }`,
	} {
		discoveryFixture(t, library, file, contents)
		if _, err := gameAt(library); err == nil {
			t.Errorf("accepted invalid manifest %q", contents)
		}
	}
	discoveryFixture(t, library, file, `"AppState" { "appid" "1961460" "installdir" "Game" }`)
	if path, err := findInstall(library); err != nil || path != filepath.Join(library, "steamapps", "common", "Game") {
		t.Fatalf("primary library without VDF: %q, %v", path, err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(library, "steamapps", "common", "Game")); err == nil {
		if _, err := gameAt(library); err == nil {
			t.Error("accepted a symlink as game folder")
		}
	}
}
