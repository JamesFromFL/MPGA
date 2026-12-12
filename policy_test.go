package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const policyExample = "\uFEFF\"AppState\"\r\n{\r\n" +
	"\t\"appid\"\t\t\"1961460\"\r\n" +
	"\t\"installdir\"\t\t\"Poppy Playtime - Multiplayer\"\r\n" +
	"\t// \"AutoUpdateBehavior\" \"765\"\r\n" +
	"\t\"UserConfig\" { \"AutoUpdateBehavior\" \"2\" }\r\n" +
	"\t\"LastPlayed\"\t\t\"234\"\r\n" +
	"\t\"AutoUpdateBehavior\"\t\t\"0\"\r\n}\r\n"

func policySandbox(t *testing.T, raw string) (installation, string) {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, "steamapps", "appmanifest_1961460.acf")
	live := filepath.Join(root, "steamapps", "common", "Poppy Playtime - Multiplayer")
	if err := os.MkdirAll(live, 0700); err != nil {
		t.Fatal(err)
	}
	putFile(t, path, raw)
	return installationFor(root, live), path
}

func mustPolicy(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestPolicyRoundTrip(t *testing.T) {
	for name, raw := range map[string]string{
		"default":  policyExample,
		"existing": strings.Replace(policyExample, `"0"`, `"1"`, 1),
		"priority": strings.Replace(policyExample, `"0"`, `"2"`, 1),
		"missing":  strings.Replace(policyExample, "\t\"AutoUpdateBehavior\"\t\t\"0\"\r\n", "", 1),
		"compact":  `"AppState" {"appid" "1961460" "installdir" "Poppy Playtime - Multiplayer"}`,
		"case":     strings.ReplaceAll(policyExample, "AutoUpdateBehavior", "autoupdatebehavior"),
	} {
		t.Run(name, func(t *testing.T) {
			g, path := policySandbox(t, raw)
			mustPolicy(t, g.restoreUpdates())
			if g.updateGuarded() {
				t.Fatal("guard before protect")
			}
			mustPolicy(t, g.protectUpdates())
			if !g.updateGuarded() {
				t.Fatal("missing backup")
			}
			requireFile(t, g.policyBackup(), backedUpPolicy(raw))
			mustPolicy(t, g.protectUpdates())
			requireFile(t, g.policyBackup(), backedUpPolicy(raw))
			state, err := readSteamSection(path, "appstate")
			mustPolicy(t, err)
			if state["autoupdatebehavior"].text != "1" {
				t.Fatal("launch-only policy missing")
			}
			if u, ok := state["userconfig"]; ok && u.fields["autoupdatebehavior"].text != "2" {
				t.Fatal("nested key changed")
			}
			mustPolicy(t, g.restoreUpdates())
			mustPolicy(t, g.restoreUpdates())
			requireFile(t, path, raw)
			requireAbsent(t, g.policyBackup())
		})
	}
}

func TestPolicyPreservesNewSteamMetadata(t *testing.T) {
	for _, missing := range []bool{false, true} {
		raw := policyExample
		if missing {
			raw = strings.Replace(raw, "\t\"AutoUpdateBehavior\"\t\t\"0\"\r\n", "", 1)
		}
		g, path := policySandbox(t, raw)
		mustPolicy(t, g.protectUpdates())
		changed, err := os.ReadFile(path)
		mustPolicy(t, err)
		putFile(t, path, strings.Replace(string(changed), `"234"`, `"567"`, 1))
		mustPolicy(t, g.restoreUpdates())
		state, err := readSteamSection(path, "appstate")
		mustPolicy(t, err)
		if state["lastplayed"].text != "567" {
			t.Fatal("overwrote new Steam fields")
		}
		v, ok := state["autoupdatebehavior"]
		if ok == missing || ok && v.text != "0" {
			t.Fatal("did not restore prior key/absence")
		}
	}
}

func TestPolicyRefusesInvalidAndForeignFiles(t *testing.T) {
	for _, raw := range []string{
		strings.Replace(policyExample, "1961460", "4000", 1),
		strings.Replace(policyExample, "Poppy Playtime", "Another game", 1),
		strings.Replace(policyExample, `"0"`, `"0" "AutoUpdateBehavior" "1"`, 1),
		strings.Replace(policyExample, `"0"`, `"bad"`, 1),
		strings.Replace(policyExample, `"0"`, `{"foo" "1"}`, 1),
		policyExample + "{", strings.Repeat(" ", policyLimit+1),
	} {
		g, path := policySandbox(t, raw)
		if g.protectUpdates() == nil {
			t.Fatal("accepted invalid ACF")
		}
		requireFile(t, path, raw)
		requireAbsent(t, g.policyBackup())
	}
}

func TestPolicyRecovery(t *testing.T) {
	g, path := policySandbox(t, policyExample)
	// Simulate termination between the backup and the live ACF replacement.
	putFile(t, g.policyBackup(), backedUpPolicy(policyExample))
	mustPolicy(t, g.protectUpdates())
	guarded := strings.Replace(policyExample, `"0"`, `"1"`, 1)
	requireFile(t, path, guarded)
	manual := strings.Replace(guarded, "\t\t\"1\"", "\t\t\"2\"", 1)
	putFile(t, path, manual)
	if g.restoreUpdates() == nil {
		t.Fatal("overrode later preference")
	}
	requireFile(t, path, manual)
	requireFile(t, g.policyBackup(), backedUpPolicy(policyExample))
	putFile(t, path, guarded)
	putFile(t, g.policyBackup(), "not a backup")
	if g.restoreUpdates() == nil || g.protectUpdates() == nil {
		t.Fatal("accepted foreign backup")
	}
	requireFile(t, path, guarded)
	requireFile(t, g.policyBackup(), "not a backup")
	putFile(t, g.policyBackup(), backedUpPolicy(policyExample))
	putFile(t, path, policyExample) // changed back, backup retirement interrupted
	mustPolicy(t, g.restoreUpdates())
	requireAbsent(t, g.policyBackup())
	requireFile(t, path, policyExample)
}

func TestPolicyStaleWritesAndReadOnly(t *testing.T) {
	g, path := policySandbox(t, policyExample)
	_, info, err := readPolicyFile(path)
	mustPolicy(t, err)
	putFile(t, path, policyExample+"\n")
	if writePolicyFile(path, "wrong", policyExample, info) == nil {
		t.Fatal("accepted a stale snapshot")
	}
	requireFile(t, path, policyExample+"\n")
	mustPolicy(t, os.Chmod(path, 0400))
	t.Cleanup(func() { os.Chmod(path, 0600) })
	if g.protectUpdates() == nil {
		t.Fatal("changed a read-only ACF")
	}
	requireFile(t, path, policyExample+"\n")
	requireAbsent(t, g.policyBackup())
}

func TestPolicyRejectsLinks(t *testing.T) {
	for _, linkBackup := range []bool{false, true} {
		g, path := policySandbox(t, policyExample)
		link, other := path, filepath.Join(t.TempDir(), "other")
		if linkBackup {
			mustPolicy(t, os.Mkdir(g.vault, 0700))
			link = g.policyBackup()
		} else {
			mustPolicy(t, os.Remove(path))
		}
		putFile(t, other, policyExample)
		if err := os.Symlink(other, link); err != nil {
			t.Skip(err)
		}
		if g.protectUpdates() == nil {
			t.Fatal("accepted link")
		}
		requireFile(t, other, policyExample)
		requireFile(t, path, policyExample)
	}
}
