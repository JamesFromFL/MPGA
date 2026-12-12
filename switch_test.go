package main

import (
	"crypto/sha1"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Keep both builds entirely inside a temporary Steam library. Only the size
// threshold changes for these tests. The real scan, hash and moves still run.
func switchFixture(t *testing.T) (installation, string, string) {
	t.Helper()
	prev := minPack
	minPack = 8
	t.Cleanup(func() { minPack = prev })
	root := filepath.Join(t.TempDir(), "Steam Library")
	live := filepath.Join(root, "steamapps", "common", "Project Playtime")
	g := installationFor(root, live)
	src := depotPath(root)
	putFile(t, filepath.Join(root, "steamapps", "appmanifest_1961460.acf"),
		`"AppState" { "appid" "1961460" "installdir" "Project Playtime" }`)
	for _, name := range []string{launcher, shipping, pack} {
		putFile(t, filepath.Join(live, name), "installed")
		putFile(t, filepath.Join(src, name), "previous")
	}
	putFile(t, filepath.Join(live, phase3Movie), "unique to current build")
	receipt := fmt.Sprintf(`Depot download complete : "%s" (3 files, manifest %d)`, src, phaseManifest)
	requireState(t, g, ready)
	return g, src, receipt
}

func putFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
}

func requireFile(t *testing.T, path, contents string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil || string(b) != contents {
		t.Fatalf("%s: got %q, %v, want %q", path, b, err, contents)
	}
}

func requireAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected %s to be absent, got %v", path, err)
	}
}

func requireState(t *testing.T, g installation, want switchState) {
	t.Helper()
	if got, err := g.state(); err != nil || got != want {
		t.Fatalf("got state %d, %v, want %d", got, err, want)
	}
}

func quietProgress(string, int) {}

func TestSwitchAndRestore(t *testing.T) {
	g, src, receipt := switchFixture(t)
	if err := g.change(ready, src, receipt, quietProgress); err != nil {
		t.Fatal(err)
	}
	requireState(t, g, phaseActive)
	requireAbsent(t, src)
	requireAbsent(t, filepath.Join(g.live, phase3Movie))
	requireFile(t, filepath.Join(g.live, launcher), "previous")
	requireFile(t, filepath.Join(g.original, phase3Movie), "unique to current build")

	if err := g.change(phaseActive, "", "", quietProgress); err != nil {
		t.Fatal(err)
	}
	requireState(t, g, cached)
	requireFile(t, filepath.Join(g.stored, launcher), "previous")
	requireFile(t, filepath.Join(g.live, launcher), "installed")
	requireFile(t, filepath.Join(g.live, phase3Movie), "unique to current build")

	// A newer current installation must also survive a cached switch.
	putFile(t, filepath.Join(g.live, shipping), "updated")
	if err := g.change(cached, "", "", quietProgress); err != nil {
		t.Fatal(err)
	}
	requireState(t, g, phaseActive)
	requireFile(t, filepath.Join(g.original, shipping), "updated")
	requireFile(t, filepath.Join(g.live, shipping), "previous")
	if err := g.change(phaseActive, "", "", quietProgress); err != nil {
		t.Fatal(err)
	}
	requireFile(t, filepath.Join(g.live, shipping), "updated")

	// Editing even a single byte with no size change invalidates the cache.
	putFile(t, filepath.Join(g.stored, pack), "Previous")
	if err := g.change(cached, "", "", quietProgress); err == nil {
		t.Fatal("reused a modified cache")
	}
	requireState(t, g, cached)
	requireFile(t, filepath.Join(g.live, shipping), "updated")
	requireFile(t, filepath.Join(g.stored, pack), "Previous")
}

func TestRecoverInterruptedMove(t *testing.T) {
	for _, tc := range []struct {
		name string
		want switchState
	}{
		{"activation", ready},
		{"restore", cached},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, src, receipt := switchFixture(t)
			if err := g.change(ready, src, receipt, quietProgress); err != nil {
				t.Fatal(err)
			}
			// Recreate the on-disk state between the two renames, as if the
			// process exited with no opportunity to run cleanup handlers.
			phase := src
			if tc.want == cached {
				phase = g.stored
			}
			if err := os.Rename(g.live, phase); err != nil {
				t.Fatal(err)
			}
			requireState(t, g, interrupted)
			if err := g.change(interrupted, "", "", quietProgress); err != nil {
				t.Fatal(err)
			}
			requireState(t, g, tc.want)
			requireFile(t, filepath.Join(g.live, launcher), "installed")
			requireFile(t, filepath.Join(phase, launcher), "previous")
			requireAbsent(t, g.original)
		})
	}
}

func TestSwapFailures(t *testing.T) {
	for _, tc := range []struct {
		name  string
		calls int
	}{
		{"locked game", 1},
		{"undo succeeds", 3},
		{"undo fails", 3},
		{"another program recreates live", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, src, _ := switchFixture(t)
			if err := os.Mkdir(g.vault, 0700); err != nil {
				t.Fatal(err)
			}
			calls := 0
			err := swapFolders(g.live, g.original, src, func(a, b string) error {
				calls++
				if calls == 2 && tc.calls == 2 {
					putFile(t, filepath.Join(g.live, launcher), "concurrent install")
				}
				if calls == 2 || tc.calls == 1 || calls == 3 && tc.name == "undo fails" {
					return os.ErrPermission
				}
				return os.Rename(a, b)
			})
			if err == nil || calls != tc.calls {
				t.Fatalf("got %d rename attempts, %v, want %d and an error", calls, err, tc.calls)
			}
			requireFile(t, filepath.Join(src, launcher), "previous")
			switch tc.name {
			case "another program recreates live":
				requireFile(t, filepath.Join(g.live, launcher), "concurrent install")
				requireFile(t, filepath.Join(g.original, launcher), "installed")
			case "undo fails":
				requireAbsent(t, g.live)
				requireFile(t, filepath.Join(g.original, launcher), "installed")
			default:
				requireAbsent(t, g.original)
				requireFile(t, filepath.Join(g.live, launcher), "installed")
			}
		})
	}
}

func TestRefuseUnverifiedDepot(t *testing.T) {
	g, src, receipt := switchFixture(t)
	if err := g.change(ready, src, "", quietProgress); !errors.Is(err, needReceipt) {
		t.Fatalf("missing proof: %v", err)
	}
	for _, invalid := range []string{
		consoleCommand,
		strings.Replace(receipt, src, src+"-other", 1),
		strings.Replace(receipt, "3 files", "2 files", 1),
		strings.Replace(receipt, fmt.Sprint(phaseManifest), "1234", 1),
	} {
		if err := g.change(ready, src, invalid, quietProgress); err == nil {
			t.Fatalf("accepted invalid receipt %q", invalid)
		}
	}
	// A receipt must never override a present but damaged manifest.
	putFile(t, filepath.Join(g.steam, "depotcache", manifestName), "broken")
	if err := g.change(ready, src, receipt, quietProgress); err == nil {
		t.Fatal("ignored corrupt manifest")
	}
	requireState(t, g, ready)
	requireAbsent(t, g.original)
	requireFile(t, filepath.Join(src, launcher), "previous")
	requireFile(t, filepath.Join(g.live, launcher), "installed")
}

func TestBadDepotFiles(t *testing.T) {
	for _, tc := range []struct{ name, file, contents string }{
		{"empty launcher", launcher, ""},
		{"empty executable", shipping, ""},
		{"short pack", pack, "short"},
		{"mixed builds", phase3Movie, "newer intro"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, src, receipt := switchFixture(t)
			putFile(t, filepath.Join(src, tc.file), tc.contents)
			if _, err := examine(src); err == nil {
				t.Fatal("invalid source passed inspection")
			}
			if err := g.change(ready, src, receipt, quietProgress); err == nil {
				t.Fatal("switched to an invalid source")
			}
			requireFile(t, filepath.Join(g.live, launcher), "installed")
			requireFile(t, filepath.Join(src, tc.file), tc.contents)
			requireAbsent(t, g.original)
		})
	}
}

func TestRefuseLinks(t *testing.T) {
	for _, name := range []string{"extra file", "extra directory", "backup directory"} {
		t.Run(name, func(t *testing.T) {
			g, src, receipt := switchFixture(t)
			link, target := filepath.Join(src, "extra"), g.live
			if name == "extra file" {
				target = filepath.Join(g.live, launcher)
			}
			if name == "backup directory" {
				link = g.vault
			}
			if err := os.Symlink(target, link); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			if st, err := os.Lstat(link); err != nil || st.Mode()&os.ModeSymlink == 0 {
				t.Skip("filesystem did not create a symbolic link")
			}
			if link != g.vault {
				if _, err := examine(src); err == nil {
					t.Fatal("inspection allowed an extra symlink")
				}
			}
			if err := g.change(ready, src, receipt, quietProgress); err == nil {
				t.Fatal("switched through a symlink")
			}
			requireFile(t, filepath.Join(g.live, launcher), "installed")
			requireFile(t, filepath.Join(src, launcher), "previous")
		})
	}
}

func TestRestoreGuards(t *testing.T) {
	for _, name := range []string{"missing metadata", "invalid metadata", "both slots occupied"} {
		t.Run(name, func(t *testing.T) {
			g, src, receipt := switchFixture(t)
			if err := g.change(ready, src, receipt, quietProgress); err != nil {
				t.Fatal(err)
			}
			switch name {
			case "missing metadata":
				if err := os.Remove(g.record); err != nil {
					t.Fatal(err)
				}
			case "invalid metadata":
				putFile(t, g.record, `{"Manifest":"wrong"}`)
			case "both slots occupied":
				putFile(t, filepath.Join(g.stored, launcher), "unrelated")
			}
			if err := g.change(phaseActive, "", "", quietProgress); err == nil {
				t.Fatal("restored from ambiguous state")
			}
			requireFile(t, filepath.Join(g.live, launcher), "previous")
			requireFile(t, filepath.Join(g.original, launcher), "installed")
			if name == "both slots occupied" {
				requireFile(t, filepath.Join(g.stored, launcher), "unrelated")
			}
		})
	}
}

func TestVerifyAndCopy(t *testing.T) {
	_, src, _ := switchFixture(t)
	inv, err := examine(src)
	if err != nil {
		t.Fatal(err)
	}
	var expected []manifestFile
	for _, name := range []string{launcher, shipping, pack} {
		expected = append(expected, manifestFile{name, 8, sha1.Sum([]byte("previous"))})
	}
	dst := t.TempDir()
	last := -1
	key, err := inv.verify(src, dst, expected, func(label string, percent int) {
		if label == "" || percent < last || percent > 100 {
			t.Fatalf("unexpected progress: %q %d after %d", label, percent, last)
		}
		last = percent
	})
	if err != nil || len(key) != 64 || last != 100 {
		t.Fatalf("copy: fingerprint %q, progress %d, error %v", key, last, err)
	}
	for _, f := range expected {
		requireFile(t, filepath.Join(dst, f.Name), "previous")
	}
	if _, err := inv.verify(src, dst, expected, quietProgress); err == nil {
		t.Fatal("overwrote a staged file")
	}
	if _, err := inv.verify(src, "", expected[:2], quietProgress); err == nil {
		t.Fatal("accepted an extra file")
	}
	expected[0].SHA1[0] ^= 1
	if _, err := inv.verify(src, "", expected, quietProgress); err == nil {
		t.Fatal("accepted a bad SHA-1")
	}
	for i := range expected {
		expected[i].Name = "" // encrypted manifest with duplicate content
	}
	if _, err := inv.verify(src, "", expected, quietProgress); err == nil {
		t.Fatal("reused a matching SHA-1 more times than listed")
	}
	expected[0].SHA1[0] ^= 1
	if got, err := inv.verify(src, "", expected, quietProgress); err != nil || got != key {
		t.Fatalf("encrypted manifest: got %q, %v, want %q", got, err, key)
	}
	putFile(t, filepath.Join(src, pack), "changed length")
	if _, err := inv.verify(src, "", nil, quietProgress); err == nil {
		t.Fatal("accepted a file that grew after inventory")
	}
}
