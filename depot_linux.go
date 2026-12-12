//go:build linux

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Never stat or resolve a path from pasted text. Compare the expected depot
// suffix against independently discovered names, then resolve only the known
// Steam alias. Preserve the original manifest ID, file count and all other
// receipt text so the normal verification and folder checks still apply.
func linuxReceipt(g installation, receipt string) string {
	m := receiptPattern.FindStringSubmatchIndex(receipt)
	if m == nil || receipt[m[6]:m[7]] != fmt.Sprint(phaseManifest) || !filepath.IsAbs(g.steam) || !filepath.IsAbs(g.library) {
		return receipt
	}
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return receipt
	}
	path := strings.TrimRight(receipt[m[2]:m[3]], "/")
	if strings.HasPrefix(path, "~/") {
		path = home + path[1:]
	}
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return receipt
	}
	replace := func(root string) string { return receipt[:m[2]] + depotPath(root) + receipt[m[3]:] }
	for _, root := range []string{g.steam, g.library} {
		if path == depotPath(root) {
			return replace(root)
		}
	}

	// Flatpak can report the sandbox's home instead of the host's persistent
	// directory. Accept that translation only for the selected Flatpak client.
	flat := filepath.Join(home, ".var/app/com.valvesoftware.Steam")
	candidates := linuxSteamCandidates(home)
	for _, alias := range candidates {
		if !inside(flat, alias) {
			continue
		}
		if actual, err := linuxDirectory(alias); err != nil || actual != g.steam {
			continue
		}
		for _, sub := range []string{".steam/root", ".steam/steam", ".local/share/Steam", ".local/share/steam"} {
			if path == depotPath(filepath.Join(home, sub)) {
				return replace(g.steam)
			}
		}
		break
	}

	candidates = append(candidates, linuxLibraryPaths(g.steam)...)
	if strings.HasPrefix(g.library, "/run/media/") {
		// SteamOS kept this legacy alias on some named microSD mounts. A name
		// alone is never sufficient. It must resolve to the selected library.
		candidates = append(candidates, "/run/media/mmcblk0p1")
	}
	for _, alias := range candidates {
		if path != depotPath(alias) {
			continue
		}
		real, err := linuxDirectory(alias)
		if err == nil && (real == g.steam || real == g.library) {
			return replace(real)
		}
	}
	return receipt
}
