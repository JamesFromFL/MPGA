//go:build linux

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Resolve the Steam client and library roots once. Native Steam commonly
// exposes the same directory through several ~/.steam symlinks, and an SD
// card can also have a legacy /run/media alias. Never resolve the live game
// or Saved directory itself into an arbitrary link target.
func linuxDirectory(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("Expected an absolute directory: %q", path)
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	if err = plainDir(real); err != nil {
		return "", err
	}
	return real, nil
}

func linuxSteamCandidates(home string) []string {
	flat := filepath.Join(home, ".var/app/com.valvesoftware.Steam")
	dirs := []string{
		filepath.Join(home, ".steam/steam"), filepath.Join(home, ".steam/root"),
		filepath.Join(home, ".steam/debian-installation"), filepath.Join(home, ".steam"),
		filepath.Join(flat, ".steam/steam"), filepath.Join(flat, ".steam/root"),
	}
	for _, base := range []string{os.Getenv("XDG_DATA_HOME"), filepath.Join(home, ".local/share"), filepath.Join(flat, ".local/share"), filepath.Join(flat, "data"), filepath.Join(home, "snap/steam/common/.local/share")} {
		if filepath.IsAbs(base) {
			dirs = append(dirs, filepath.Join(base, "Steam"), filepath.Join(base, "steam"))
		}
	}
	return dirs
}

func linuxSteamRoots(home string) []string {
	var roots []string
	for _, dir := range linuxSteamCandidates(home) {
		root, err := linuxDirectory(dir)
		if err == nil && !slices.Contains(roots, root) && plainDir(filepath.Join(root, "steamapps")) == nil {
			roots = append(roots, root)
		}
	}
	return roots
}

// Steam registers secondary drives in libraryfolders.vdf. Honor the actual
// installed mount path rather than assuming a Deck username or card label.
// Linux paths are case sensitive. Never treat two differently cased mount
// names as one library, or substitute an arbitrary unmounted drive.
func linuxLibraryPaths(root string) []string {
	var libs []string
	for _, sub := range []string{"steamapps", "config"} {
		path := filepath.Join(root, sub, "libraryfolders.vdf")
		st, err := os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil || !st.Mode().IsRegular() || linked(st) {
			break
		}
		records, err := readSteamSection(path, "libraryfolders")
		if err != nil {
			break
		}
		for key, record := range records {
			if _, err := strconv.ParseUint(key, 10, 32); err != nil {
				continue
			}
			path := record.text
			if record.fields != nil {
				path = record.fields["path"].text
			}
			path = strings.TrimRight(path, "/")
			if filepath.IsAbs(path) && filepath.Clean(path) == path {
				libs = append(libs, path)
			}
		}
		break
	}
	return libs
}

func linuxLibraries(root string) []string {
	libs := []string{root}
	for _, alias := range linuxLibraryPaths(root) {
		if lib, err := linuxDirectory(alias); err == nil && !slices.Contains(libs, lib) {
			libs = append(libs, lib)
		}
	}
	return libs
}

func linuxGame(root, lib string) (installation, error) {
	var zero installation
	apps := filepath.Join(lib, "steamapps")
	if err := plainDir(apps); err != nil {
		return zero, err
	}
	manifest := filepath.Join(apps, "appmanifest_1961460.acf")
	info, err := os.Lstat(manifest)
	if err != nil {
		return zero, err
	}
	if linked(info) || !info.Mode().IsRegular() {
		return zero, fmt.Errorf("Expected an ordinary Steam app manifest at %s", manifest)
	}
	game, err := gameAt(lib)
	if err != nil {
		return zero, err
	}
	g := installationFor(root, game)
	if _, err := g.state(); err != nil {
		return zero, err
	}
	return g, nil
}

// Manual selection accepts a client root, Steam library, steamapps folder
// or this exact game's install folder. An explicit selection never silently
// falls back to another installation or to a similarly named game.
func linuxInstall(selected string) (installation, error) {
	var zero installation
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return zero, errors.New("Cannot find your Linux home directory.")
	}
	roots := linuxSteamRoots(home)
	var direct, requested string
	if selected != "" {
		dir := filepath.Clean(selected)
		if !filepath.IsAbs(dir) {
			return zero, errors.New("Select an absolute Steam directory.")
		}
		if filepath.Base(filepath.Dir(dir)) == "common" && filepath.Base(filepath.Dir(filepath.Dir(dir))) == "steamapps" {
			requested = filepath.Base(dir)
			dir = filepath.Dir(filepath.Dir(dir))
		}
		if filepath.Base(dir) == "steamapps" {
			dir = filepath.Dir(dir)
		}
		direct, err = linuxDirectory(dir)
		if err != nil {
			return zero, err
		}
		if requested != "" || exists(filepath.Join(direct, "steamapps", "appmanifest_1961460.acf")) {
			// A selected secondary drive still needs the owning client for its
			// console download and the possible internal-storage Proton prefix.
			owners := []string{}
			if !slices.Contains(roots, direct) {
				for _, root := range roots {
					if slices.Contains(linuxLibraries(root), direct) {
						owners = append(owners, root)
					}
				}
			}
			owner := direct
			if len(owners) > 1 {
				return zero, errors.New("Several Steam clients list this library. Select the Steam client folder you use.")
			}
			if len(owners) == 1 {
				owner = owners[0]
			}
			g, err := linuxGame(owner, direct)
			if err != nil {
				return zero, err
			}
			if requested != "" && requested != filepath.Base(g.live) {
				return zero, errors.New("That folder is not the Project Playtime folder recorded by Steam.")
			}
			return g, nil
		}
		roots = []string{direct}
	}
	var found installation
	var problem error
	for _, root := range roots {
		for _, lib := range linuxLibraries(root) {
			g, err := linuxGame(root, lib)
			if err != nil {
				if !errors.Is(err, fs.ErrNotExist) {
					problem = err
				}
				continue
			}
			if found.live != "" && (g.live != found.live || g.steam != found.steam) {
				return zero, errors.New("Several Steam installations can access Project Playtime. Select the game’s library or the Steam client that owns it.")
			}
			found = g
		}
	}
	if found.live != "" {
		return found, nil
	}
	if problem != nil {
		return zero, problem
	}
	return zero, errors.New("Project Playtime was not found. Mount the game drive and select its Steam library.")
}

// Check every component below the library boundary. In particular a dangling
// link is not a missing prefix. Never create a second prefix for the player.
func linuxProtonLocal(lib, other string) (string, error) {
	path, counterpart := lib, other
	for i, part := range []string{"steamapps", "compatdata", "1961460", "pfx", "drive_c", "users", "steamuser", "AppData", "Local"} {
		path = filepath.Join(path, part)
		counterpart = filepath.Join(counterpart, part)
		if err := plainDir(path); err != nil {
			// A card can point its compatdata (or just this app ID) back to
			// the internal library. Both known roots are checked separately.
			// Never follow a link into an unknown prefix or a redirected save.
			if lib != other && (i == 1 || i == 2) && !errors.Is(err, fs.ErrNotExist) {
				if real, e := linuxDirectory(path); e == nil && real == counterpart {
					path = real
					continue
				}
			}
			return "", err
		}
	}
	return path, nil
}

func linuxProfile(g installation) (profile, error) {
	var zero profile
	var locals, populated []string
	libs := []string{g.library, g.steam}
	for i, lib := range libs {
		if !filepath.IsAbs(lib) {
			return zero, errors.New("Select a valid Steam library before opening the Proton profile.")
		}
		local, err := linuxProtonLocal(lib, libs[1-i])
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return zero, err
		}
		if slices.Contains(locals, local) {
			continue
		}
		locals = append(locals, local)
		p := userProfile(local)
		if err = p.validate(p.saved, false); err == nil {
			populated = append(populated, local)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return zero, err
		}
	}
	if len(populated) > 0 {
		locals = populated
	}
	switch len(locals) {
	case 0:
		return zero, errors.New("No Proton profile was found for Project Playtime. Launch it once with Proton, then close the game and exit Steam.")
	case 1:
	default:
		return zero, fmt.Errorf("Two Project Playtime Proton profiles were found. Check which one Steam uses before changing player files.\n%s\n%s", locals[0], locals[1])
	}
	state := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(state) {
		home, err := os.UserHomeDir()
		if err != nil || !filepath.IsAbs(home) {
			return zero, errors.New("Cannot locate your home directory for player backups.")
		}
		state = filepath.Join(home, ".local/state")
	}
	p := userProfile(locals[0])
	p.backups = filepath.Join(state, "mpga/p2rt/1961460/Backups")
	for _, root := range []string{g.library, g.steam} {
		if inside(filepath.Join(root, "steamapps"), p.backups) {
			return zero, errors.New("Choose an XDG_STATE_HOME outside the Steam library to keep backups independent of Proton.")
		}
	}
	return p, nil
}
