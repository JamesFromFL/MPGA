package main

import (
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// All tests (including the cross-platform transaction fixtures) use a fake
// process table. Do not probe or ask an actual Steam client to exit.
func init() {
	linuxProc = linuxProcFixture("p2rt.test", "p2rt.test", "-test.run=Steam")
}

func linuxProcFixture(comm string, argv ...string) fstest.MapFS {
	return fstest.MapFS{
		"self/comm":       {Data: []byte("p2rt.test\n")},
		"7000000/comm":    {Data: []byte(comm + "\n")},
		"7000000/cmdline": {Data: []byte(strings.Join(argv, "\x00") + "\x00")},
	}
}

func TestLinuxProcessGuard(t *testing.T) {
	const game = "/run/media/deck/Card/steamapps/common/Project Playtime/Playtime_Multiplayer.exe"
	const ship = "Z:\\Steam Library\\Playtime_Multiplayer-Win64-Shipping.exe"
	for _, tc := range []struct {
		comm string
		argv []string
		busy bool
	}{
		{"steam", []string{"/home/deck/.steam/root/ubuntu12_32/steam", "-gamepadui"}, true},
		{"steam", []string{"./renamed-client"}, true},
		{"steamwebhelper", []string{"/app/steamwebhelper", "--type=zygote"}, true},
		{"flatpak", []string{"flatpak", "run", "--branch=stable", "--command=/app/bin/steam-wrapper", "com.valvesoftware.Steam"}, true},
		{"flatpak", []string{"/usr/bin/flatpak", "--user", "run", "app/com.valvesoftware.Steam/x86_64/stable"}, true},
		{"bwrap", []string{"/usr/bin/bwrap", "--args", "23", "--", "/app/bin/steam"}, true},
		{"bash", []string{"/usr/bin/bash", "/home/deck/.local/share/Steam/steam.sh"}, true},
		{"bash", []string{"bash", "/app/bin/steam-wrapper"}, true},
		{"Playtime_Multip", []string{game}, true},
		{"GameThread", []string{"\"" + strings.ToUpper(ship) + "\""}, true},
		{"wine64", []string{"wine64", ship}, true},
		{"wine-preloader", []string{"wine64-preloader", "/usr/bin/wine64", game}, true},
		{"proton", []string{"/usr/bin/python3", "/home/deck/Proton Experimental/proton", "waitforexitandrun", game}, true},
		{"reaper", []string{"reaper", "SteamLaunch", "AppId=1961460", "--", "proton", "run", game}, true},
		{"bash", []string{"bash", "-c", "echo steam", game}, false},
		{"sh", []string{"/bin/sh", "-c", "flatpak run com.valvesoftware.Steam"}, false},
		{"python3", []string{"python3", "tests.py", game}, false},
		{"p2rt.test", []string{"p2rt.test", "-test.run=Steam", game, ship}, false},
		{"grep", []string{"grep", "steam", ship}, false},
		{"flatpak", []string{"flatpak", "info", "com.valvesoftware.Steam"}, false},
		{"flatpak", []string{"flatpak", "run", "com.valvesoftware.SteamLink"}, false},
		{"Playtime_Multip", []string{game + ".bak"}, false},
		{"steam-runtime", []string{"steam-runtime-launcher-service"}, false},
		{"gamescope", []string{"gamescope", "-w", "1280"}, false},
		{"wine64", []string{"wine64", "C:\\Other\\AnotherGame.exe"}, false},
		{"proton", []string{"proton", "run", "OtherGame.exe", "--log=" + ship + ".txt"}, false},
	} {
		err := checkLinuxProcesses(linuxProcFixture(tc.comm, tc.argv...))
		if tc.busy && !errors.Is(err, linuxBusy) || !tc.busy && err != nil {
			t.Errorf("comm=%q, argv=%q: %v, expected busy=%v", tc.comm, tc.argv, err, tc.busy)
		}
	}
}

func TestLinuxProcErrorsAndExit(t *testing.T) {
	if err := checkLinuxProcesses(fstest.MapFS{}); err == nil {
		t.Fatal("missing /proc was considered idle")
	}
	proc := linuxProcFixture("steam", "steam")
	proc["7000000/cmdline"].Data = nil
	if err := checkLinuxProcesses(proc); err != nil {
		t.Fatalf("zombie blocked the switch: %v", err)
	}
	delete(proc, "7000000/cmdline")
	if err := checkLinuxProcesses(proc); err != nil {
		t.Fatalf("process exiting during scan: %v", err)
	}
	proc["7000000/cmdline"] = &fstest.MapFile{Mode: fs.ModeDir}
	if err := checkLinuxProcesses(proc); err == nil {
		t.Fatal("unexpected procfs read failure was ignored")
	}
	previous := linuxProc
	t.Cleanup(func() { linuxProc = previous })
	linuxProc = linuxProcFixture("steam", "steam")
	if !errors.Is(checkIdle(), linuxBusy) {
		t.Fatal("production entry point missed a running client")
	}
}

func TestLinuxFilesystemChecks(t *testing.T) {
	dir := t.TempDir()
	other := filepath.Join(dir, "real")
	if err := os.Mkdir(other, 0700); err != nil {
		t.Fatal(err)
	}
	if !sameDrive(dir, other) || sameDrive(dir, "/proc") || sameDrive(dir, filepath.Join(dir, "missing")) {
		t.Fatal("incorrect filesystem comparison")
	}
	if err := checkSpace(dir, 0); err != nil {
		t.Fatalf("expected a writable test filesystem with 64 MiB free: %v", err)
	}
	if checkSpace(dir, -1) == nil || checkSpace(dir, math.MaxInt64) == nil || checkSpace(filepath.Join(dir, "missing"), 1) == nil {
		t.Fatal("accepted an invalid or impossible disk request")
	}
	link := filepath.Join(dir, "linked")
	if err := os.Symlink(other, link); err != nil {
		t.Fatal(err)
	}
	if sameDrive(dir, link) {
		t.Fatal("followed a redirected folder")
	}
	check := func(path string, want bool) {
		t.Helper()
		st, err := os.Lstat(path)
		if err != nil || linked(st) != want {
			t.Fatalf("unexpected link status for %s: %v", path, err)
		}
	}
	check(link, true)
	check(other, false)
	file := filepath.Join(other, "a")
	if err := os.WriteFile(file, []byte("regular"), 0600); err != nil {
		t.Fatal(err)
	}
	check(file, false)
	if err := os.Link(file, filepath.Join(other, "b")); err != nil {
		t.Fatal(err)
	}
	check(file, true)
}

func TestLinuxLock(t *testing.T) {
	for _, runtime := range []bool{true, false} {
		dir := t.TempDir()
		if err := os.Chmod(dir, 0700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("XDG_CACHE_HOME", dir)
		t.Setenv("XDG_RUNTIME_DIR", "")
		if runtime {
			t.Setenv("XDG_RUNTIME_DIR", dir)
		}
		first, err := acquireLinuxLock()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(first)
		if second, err := acquireLinuxLock(); err == nil {
			second()
			t.Fatal("second window acquired an active lock")
		}
		first()
		third, err := acquireLinuxLock()
		if err != nil {
			t.Fatal(err)
		}
		first() // A repeated cleanup must not close the new owner's descriptor.
		if fourth, err := acquireLinuxLock(); err == nil {
			fourth()
			t.Fatal("stale release closed a different owner's lock")
		}
		third()
	}
}

func TestLinuxLockRejectsRedirects(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "untouched")
	if err := os.WriteFile(target, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "mpga-p2rt.lock")); err != nil {
		t.Fatal(err)
	}
	if release, err := acquireLinuxLock(); err == nil {
		release()
		t.Fatal("followed a lock symlink")
	}
	if b, err := os.ReadFile(target); err != nil || string(b) != "original" {
		t.Fatal("lock changed target")
	}
	other := t.TempDir()
	if err := os.Chmod(other, 0777); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_RUNTIME_DIR", other)
	if release, err := acquireLinuxLock(); err == nil {
		release()
		t.Fatal("accepted a shared runtime directory")
	}
}
