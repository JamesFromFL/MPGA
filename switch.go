package main

import (
	"crypto/sha1" // Steam's depot format uses SHA-1.
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

const (
	phaseManifest  = 6133874248792856680
	depotID        = 1961461
	consoleCommand = "download_depot 1961460 1961461 6133874248792856680"
	manifestName   = "1961461_6133874248792856680.manifest"
	launcher       = "Playtime_Multiplayer.exe"
	shipping       = "Playtime_Multiplayer/Binaries/Win64/Playtime_Multiplayer-Win64-Shipping.exe"
	pack           = "Playtime_Multiplayer/Content/Paks/Playtime_Multiplayer-WindowsNoEditor.pak"
	phase3Movie    = "Playtime_Multiplayer/Content/Movies/IntroCinematic_Phase3.mp4"
)

var minPack int64 = 8 << 30

type installation struct {
	steam, library, live, vault, original, stored, record string
}

func installationFor(steam, game string) installation {
	live := filepath.Clean(game)
	apps := filepath.Dir(filepath.Dir(live))
	vault := filepath.Join(apps, "ProjectPlaytime-Rollback-1961460")
	return installation{steam, filepath.Dir(apps), live, vault, filepath.Join(vault, "Original"),
		filepath.Join(vault, "Phase2"), filepath.Join(vault, "switch.json")}
}

func depotPath(root string) string {
	return filepath.Join(root, "steamapps", "content", "app_1961460", "depot_1961461")
}

func (g installation) download() string {
	for _, root := range append([]string{g.steam, g.library}, findLibraries(g.steam)...) {
		if filepath.IsAbs(root) && exists(filepath.Join(depotPath(root), launcher)) {
			return depotPath(root)
		}
	}
	return depotPath(g.steam)
}

// Never probe an arbitrary network path or move an arbitrary directory based
// on pasted console text. Only the Steam libraries we already know qualify.
func (g installation) isDownload(dir string) bool {
	for _, root := range append(findLibraries(g.steam), g.library) {
		if filepath.IsAbs(root) && samePath(dir, depotPath(root)) {
			return true
		}
	}
	return false
}

func inside(parent, path string) bool {
	rel, err := filepath.Rel(parent, path)
	return err == nil && filepath.IsLocal(rel)
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return !errors.Is(err, fs.ErrNotExist)
}

func samePath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

func plainDir(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || linked(info) {
		return fmt.Errorf("Expected a regular folder, without a link or junction: %s", path)
	}
	return nil
}

func gameFiles(dir string) error {
	for _, name := range []string{launcher, shipping} {
		info, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil || !info.Mode().IsRegular() || linked(info) || info.Size() == 0 {
			return fmt.Errorf("Missing game file %s in %s. Check the Steam installation.", filepath.Base(name), dir)
		}
	}
	return nil
}

type switchState uint8

const (
	ready switchState = iota
	phaseActive
	interrupted
	cached
)

type record struct {
	Game        string
	Manifest    string
	Fingerprint string
}

// Physical folder names are the transaction log. If power fails between moves,
// Original is always recoverable even when Steam's live folder is missing.
func (g installation) state() (switchState, error) {
	expected, err := gameAt(g.library)
	if err != nil {
		return ready, err
	}
	if !samePath(expected, g.live) {
		return ready, errors.New("Steam's install location changed. Scan again.")
	}
	for _, p := range []string{filepath.Join(g.library, "steamapps"), filepath.Dir(g.live), g.vault, g.live, g.original, g.stored} {
		if exists(p) {
			if err := plainDir(p); err != nil {
				return ready, err
			}
		}
	}
	if exists(g.original) || exists(g.stored) {
		if _, err := g.readRecord(); err != nil {
			return ready, err
		}
	}
	if exists(g.original) {
		if err := gameFiles(g.original); err != nil {
			return ready, err
		}
		if !exists(g.live) {
			return interrupted, nil
		}
		if exists(g.stored) {
			return ready, fmt.Errorf("Both backup slots are occupied. All folders were kept in %s", g.vault)
		}
		return phaseActive, nil
	}
	if err := gameFiles(g.live); err != nil {
		return ready, err
	}
	if exists(g.stored) {
		return cached, nil
	}
	return ready, nil
}

func (g installation) readRecord() (record, error) {
	var r record
	info, err := os.Lstat(g.record)
	if err != nil || !info.Mode().IsRegular() || linked(info) || info.Size() > 8192 {
		return r, fmt.Errorf("Cannot read the backup record safely. Your files are still in %s", g.vault)
	}
	b, err := os.ReadFile(g.record)
	if err != nil || json.Unmarshal(b, &r) != nil || r.Manifest != fmt.Sprint(phaseManifest) ||
		r.Game != filepath.Base(r.Game) || !samePath(r.Game, filepath.Base(g.live)) || len(r.Fingerprint) != 64 {
		return r, fmt.Errorf("Backup metadata is missing or mismatched. Your files are still in %s", g.vault)
	}
	return r, nil
}

func (g installation) writeRecord(key string) error {
	r := record{filepath.Base(g.live), fmt.Sprint(phaseManifest), key}
	if exists(g.record) {
		if _, err := g.readRecord(); err != nil {
			return err
		}
	}
	f, err := os.CreateTemp(g.vault, "switch-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(r)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), g.record)
}

type progressFunc func(string, int)
type fileEntry struct {
	rel  string
	size int64
}
type inventory struct {
	files []fileEntry
	total int64
}

func examine(dir string) (inventory, error) {
	var inv inventory
	if err := plainDir(dir); err != nil {
		return inv, err
	}
	if err := gameFiles(dir); err != nil {
		return inv, err
	}
	if exists(filepath.Join(dir, filepath.FromSlash(phase3Movie))) {
		return inv, errors.New("This folder contains the Forsaken intro. Choose a clean Phase 2 depot, without files from the current installation.")
	}
	p, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(pack)))
	if err != nil || !p.Mode().IsRegular() || linked(p) || p.Size() < minPack {
		return inv, errors.New("The main Phase 2 data file is missing or incomplete. Wait for Steam to finish downloading.")
	}
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if linked(info) || (!info.Mode().IsRegular() && !d.IsDir()) {
			return fmt.Errorf("Unexpected link or special file: %s", path)
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil || !filepath.IsLocal(rel) {
			return errors.New("Unsafe depot path")
		}
		inv.files = append(inv.files, fileEntry{rel, info.Size()})
		inv.total += info.Size()
		return nil
	})
	return inv, err
}

var receiptPattern = regexp.MustCompile("(?i)depot download complete\\s*:\\s*\"([^\"]+)\"\\s*\\(\\s*(?:(\\d+)\\s+files?,\\s*)?manifest\\s+(\\d+)\\s*\\)")

func validReceipt(receipt, dir string, count int) bool {
	match := receiptPattern.FindStringSubmatch(receipt)
	return match != nil && samePath(dir, match[1]) && (match[2] == "" || match[2] == fmt.Sprint(count)) && match[3] == fmt.Sprint(phaseManifest)
}

var needReceipt = errors.New("Steam did not leave a usable manifest. Paste its full “Depot download complete” line, including the folder and manifest number.")

func (g installation) proof(dir, receipt string, count int) ([]manifestFile, error) {
	stagingLibrary := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(dir))))
	for _, root := range []string{g.steam, g.library, stagingLibrary} {
		if !filepath.IsAbs(root) {
			continue
		}
		for _, cache := range []string{"depotcache", filepath.Join("steamapps", "depotcache")} {
			path := filepath.Join(root, cache, manifestName)
			if !exists(path) {
				continue
			}
			list, err := readManifest(path, depotID, phaseManifest)
			if err != nil && !errors.Is(err, errEncryptedManifest) {
				return nil, fmt.Errorf("Steam manifest: %w", err)
			}
			if len(list) > 0 {
				return list, nil
			}
		}
	}
	if strings.TrimSpace(receipt) == "" {
		return nil, needReceipt
	}
	if !validReceipt(receipt, dir, count) {
		return nil, fmt.Errorf("Steam's completion line must match this folder and manifest %d. Check the download path and the number.", phaseManifest)
	}
	return nil, nil
}

func keyFor(name string, size int64, sum [20]byte, anonymous bool) string {
	if anonymous {
		name = ""
	}
	return fmt.Sprintf("%x:%d:%s", sum, size, strings.ToLower(filepath.ToSlash(name)))
}

// The initial manifest check includes all files. On a later swap, allow
// Unreal to have written settings, logs and player data in its Saved tree.
func playerData(name string) bool {
	name = strings.ToLower(filepath.ToSlash(name))
	base := "playtime_multiplayer/saved/"
	switch filepath.Ext(name) {
	case ".log", ".txt":
		return strings.HasPrefix(name, base+"logs/")
	case ".ini":
		return strings.HasPrefix(name, base+"config/")
	case ".sav":
		return strings.HasPrefix(name, base+"savegames/")
	}
	return false
}

func (inv inventory) verify(src, dst string, expected []manifestFile, progress progressFunc) (string, error) {
	// Steam may keep the filenames encrypted. In that case match the complete
	// multiset of content hashes and sizes, including any duplicate files.
	if len(expected) > 0 && len(expected) != len(inv.files) {
		return "", errors.New("The download has missing or extra files. Use an empty depot folder for a fresh download.")
	}
	anon := len(expected) > 0 && expected[0].Name == ""
	remaining := make(map[string]int)
	for _, f := range expected {
		remaining[keyFor(f.Name, f.Size, f.SHA1, anon)]++
	}
	buf := make([]byte, 1024*1024)
	var done int64
	last := -1
	label := "Checking Phase 2 files"
	if dst != "" {
		label = "Copying and checking files"
	}
	update := func(n int) {
		done += int64(n)
		percent := int(100 * done / inv.total)
		if percent != last {
			progress(label, percent)
			last = percent
		}
	}
	var keys []string
	for _, f := range inv.files {
		to := ""
		if dst != "" {
			to = filepath.Join(dst, f.rel)
		}
		sum, err := hashFile(filepath.Join(src, f.rel), to, f.size, buf, update)
		if err != nil {
			return "", err
		}
		if len(expected) > 0 {
			key := keyFor(f.rel, f.size, sum, anon)
			if remaining[key] == 0 {
				return "", fmt.Errorf("%s does not match Steam's July 25 manifest. Download Phase 2 again.", f.rel)
			}
			remaining[key]--
		}
		if !playerData(f.rel) {
			keys = append(keys, keyFor(f.rel, f.size, sum, false))
		}
	}
	sort.Strings(keys)
	digest := sha256.Sum256([]byte(strings.Join(keys, "\n")))
	return hex.EncodeToString(digest[:]), nil
}

func hashFile(src, dst string, size int64, buf []byte, update func(int)) ([20]byte, error) {
	var sum [20]byte
	in, err := os.Open(src)
	if err != nil {
		return sum, err
	}
	defer in.Close()
	var out *os.File
	if dst != "" {
		if err = os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			return sum, err
		}
		out, err = os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if err != nil {
			return sum, err
		}
		defer func() {
			if out != nil {
				out.Close()
			}
		}()
	}
	h := sha1.New()
	var bytes int64
	for {
		n, readErr := in.Read(buf)
		if n > 0 {
			if out != nil {
				if _, err = out.Write(buf[:n]); err != nil {
					return sum, err
				}
			}
			h.Write(buf[:n])
			update(n)
			bytes += int64(n)
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return sum, readErr
		}
	}
	if bytes != size {
		return sum, fmt.Errorf("The file changed during verification: %s", src)
	}
	if out != nil {
		if err = out.Sync(); err != nil {
			return sum, err
		}
		if err = out.Close(); err != nil {
			return sum, err
		}
		out = nil
	}
	copy(sum[:], h.Sum(nil))
	return sum, nil
}

// The caller holds the per-user lock. Move only into empty slots; never merge
// different builds. Failure of the second move triggers immediate recovery.
func swapFolders(live, backup, incoming string, rename func(string, string) error) error {
	if exists(backup) || !exists(live) || !exists(incoming) {
		return errors.New("The game folders changed. Scan again.")
	}
	if err := rename(live, backup); err != nil {
		return fmt.Errorf("Cannot move the current game. Close open game files and retry. %w", err)
	}
	if err := rename(incoming, live); err != nil {
		if exists(live) {
			return fmt.Errorf("Another program recreated the game folder. Your previous installation is at %s", backup)
		}
		if undo := rename(backup, live); undo != nil {
			return fmt.Errorf("The switch was interrupted. Reopen the tool to recover. Your previous files are at %s. %w", backup, undo)
		}
		return fmt.Errorf("Could not switch folders. The previous installation was put back. %w", err)
	}
	return nil
}

func (g installation) change(want switchState, src, receipt string, progress progressFunc) error {
	return g.switchFiles(want, src, receipt, progress, nil)
}

func (g installation) switchFiles(want switchState, src, receipt string, progress progressFunc, beforeSwap func() error) error {
	check := func() error {
		if err := checkIdle(); err != nil {
			return err
		}
		state, err := g.state()
		if err != nil {
			return err
		}
		if state != want {
			return errors.New("The installation changed. Reopen the tool to scan again.")
		}
		return nil
	}
	if err := check(); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	inSlot := func(path string) bool {
		return inside(g.live, path) || inside(g.vault, path) || (want == ready && inside(src, path))
	}
	// An AppImage's real executable runs from a temporary mount.
	if inSlot(exe) || (runtime.GOOS == "linux" && inSlot(os.Getenv("APPIMAGE"))) {
		return errors.New("Move this tool outside the Steam game, download and backup folders before switching.")
	}
	switch want {
	case interrupted:
		return os.Rename(g.original, g.live)
	case phaseActive:
		return swapFolders(g.live, g.stored, g.original, os.Rename)
	case cached:
		src = g.stored
	case ready:
		if !g.isDownload(src) {
			return errors.New("The download must be in a known Steam library under steamapps/content/app_1961460/depot_1961461.")
		}
		// Reject redirections through the parent directories of the depot.
		dir := src
		for i := 0; i < 4; i++ {
			if err := plainDir(dir); err != nil {
				return err
			}
			dir = filepath.Dir(dir)
		}
	}
	inv, err := examine(src)
	if err != nil {
		return err
	}
	var expected []manifestFile
	if want == ready {
		expected, err = g.proof(src, receipt, len(inv.files))
		if err != nil {
			return err
		}
	}
	if err = os.MkdirAll(g.vault, 0755); err != nil {
		return err
	}
	if err = plainDir(g.vault); err != nil {
		return err
	}
	stage := ""
	if !sameDrive(src, g.vault) {
		if err = checkSpace(g.vault, inv.total); err != nil {
			return err
		}
		stage, err = os.MkdirTemp(g.vault, "incoming-")
		if err != nil {
			return err
		}
		defer func() {
			if stage != "" {
				os.RemoveAll(stage)
			}
		}()
	}
	key, err := inv.verify(src, stage, expected, progress)
	if err != nil {
		return err
	}
	if err = check(); err != nil {
		return err
	}
	if want == cached {
		r, err := g.readRecord()
		if err != nil {
			return err
		}
		if r.Fingerprint != key {
			return fmt.Errorf("The saved Phase 2 copy has changed. To use a fresh Steam download, move this folder aside first: %s", g.stored)
		}
	} else if err = g.writeRecord(key); err != nil {
		return err
	}
	incoming := src
	if stage != "" {
		incoming = stage
	}
	if beforeSwap != nil {
		if err = beforeSwap(); err != nil {
			return err
		}
		if err = check(); err != nil {
			return err
		}
	}
	progress("Switching folders", 100)
	if err = swapFolders(g.live, g.original, incoming, os.Rename); err != nil {
		return err
	}
	stage = ""
	return nil
}
