package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"golang.org/x/sys/unix"
)

func linked(info fs.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return info.Mode()&os.ModeSymlink != 0 || (ok && info.Mode().IsRegular() && st.Nlink > 1)
}

// Only tests substitute a synthetic procfs. Production never accepts a process
// list, a path to one or a skip flag from the environment or command line.
var linuxProc fs.FS = os.DirFS("/proc")

func checkIdle() error { return checkLinuxProcesses(linuxProc) }

var linuxBusy = errors.New("Close Project: Playtime and choose Steam > Exit. On Steam Deck, use Desktop Mode and open P2RT outside Steam. Wait a few seconds, then retry.")

func checkLinuxProcesses(proc fs.FS) error {
	if _, err := fs.Stat(proc, "self/comm"); err != nil {
		return fmt.Errorf("Cannot verify running processes in /proc: %w", err)
	}
	entries, err := fs.ReadDir(proc, ".")
	if err != nil {
		return fmt.Errorf("Cannot list running processes: %w", err)
	}
	vanished := func(err error) bool {
		return errors.Is(err, fs.ErrNotExist) || errors.Is(err, unix.ESRCH)
	}
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || !entry.IsDir() || pid <= 0 || pid == os.Getpid() {
			continue
		}
		info, err := entry.Info()
		if vanished(err) {
			continue
		}
		if err != nil {
			return fmt.Errorf("Cannot inspect process %d: %w", pid, err)
		}
		if st, ok := info.Sys().(*syscall.Stat_t); ok && st.Uid != uint32(os.Geteuid()) {
			continue // Do not inspect another user's command line.
		}
		comm, err := fs.ReadFile(proc, entry.Name()+"/comm")
		if vanished(err) {
			continue
		}
		if err != nil {
			return fmt.Errorf("Cannot identify process %d: %w", pid, err)
		}
		cmd, err := fs.ReadFile(proc, entry.Name()+"/cmdline")
		if vanished(err) {
			continue
		}
		if err != nil {
			return fmt.Errorf("Cannot check process %d: %w", pid, err)
		}
		// An exited, not-yet-reaped process has an empty command line.
		if len(cmd) > 0 && linuxProcessBusy(strings.TrimSuffix(string(comm), "\n"), strings.Split(strings.TrimSuffix(string(cmd), "\x00"), "\x00")) {
			return linuxBusy
		}
	}
	return nil
}

func linuxProgram(arg string) string {
	arg = strings.Trim(arg, "\"")
	return strings.ToLower(arg[strings.LastIndexAny(arg, "/\\")+1:])
}

func linuxSteamProgram(name string) bool {
	switch name {
	case "steam", "steam.sh", "steam.exe", "steam-wrapper", "bin_steam.sh", "steamwebhelper", "steamwebhelper.exe":
		return true
	}
	return false
}

func linuxGameProgram(name string) bool {
	return name == "playtime_multiplayer.exe" || name == "playtime_multiplayer-win64-shipping.exe"
}

// Match executable names and actual launch arguments. A shell command,
// search, log viewer or test merely mentioning these paths must not block.
func linuxProcessBusy(comm string, argv []string) bool {
	if len(argv) == 0 {
		return false
	}
	name := linuxProgram(argv[0])
	task := strings.ToLower(comm)
	if linuxSteamProgram(name) || linuxSteamProgram(task) || linuxGameProgram(name) || linuxGameProgram(task) {
		return true
	}
	if len(argv) < 2 {
		return false
	}
	switch name {
	case "bash", "sh", "dash", "zsh":
		return linuxSteamProgram(linuxProgram(argv[1]))
	case "flatpak":
		running := false
		for _, arg := range argv[1:] {
			if strings.HasPrefix(arg, "-") {
				continue
			}
			if !running {
				if arg != "run" {
					return false
				}
				running = true
				continue
			}
			ref := strings.TrimPrefix(arg, "app/")
			return ref == "com.valvesoftware.Steam" || strings.HasPrefix(ref, "com.valvesoftware.Steam/")
		}
		return false
	}
	// Linux truncates comm at 15 bytes. In particular, do not trust the
	// Playtime_Multip prefix alone. Check the full Proton/Wine executable.
	if strings.HasPrefix(name, "python") && linuxProgram(argv[1]) == "proton" {
		name, argv = "proton", argv[1:]
	}
	switch name {
	case "wine", "wine64", "wine-preloader", "wine64-preloader", "start.exe", "proton",
		"reaper", "steam-launch-wrapper", "pressure-vessel-wrap", "bwrap":
		for _, arg := range argv[1:] {
			exe := linuxProgram(arg)
			if linuxGameProgram(exe) || (name == "bwrap" && (arg == "/app/bin/steam" || arg == "/app/bin/steam-wrapper")) {
				return true
			}
		}
	}
	return false
}

// st_dev alone is insufficient for a bind mount: Linux rejects rename(2)
// across different mounts of the same filesystem with EXDEV.
func linuxMount(path string) (dev, mount uint64, err error) {
	var st unix.Statx_t
	err = unix.Statx(unix.AT_FDCWD, path, unix.AT_SYMLINK_NOFOLLOW, unix.STATX_BASIC_STATS|unix.STATX_MNT_ID, &st)
	if err == nil {
		if st.Mode&unix.S_IFMT == unix.S_IFLNK {
			return 0, 0, unix.ELOOP
		}
		return unix.Mkdev(st.Dev_major, st.Dev_minor), st.Mnt_id, nil
	}
	if !errors.Is(err, unix.ENOSYS) && !errors.Is(err, unix.EINVAL) {
		return 0, 0, err
	}
	// Pre-statx kernels can still identify separate filesystems.
	var legacy unix.Stat_t
	if err = unix.Lstat(path, &legacy); err != nil {
		return 0, 0, err
	}
	if legacy.Mode&unix.S_IFMT == unix.S_IFLNK {
		return 0, 0, unix.ELOOP
	}
	return uint64(legacy.Dev), 0, nil
}

func sameDrive(a, b string) bool {
	devA, mountA, errA := linuxMount(a)
	devB, mountB, errB := linuxMount(b)
	return errA == nil && errB == nil && devA == devB && mountA == mountB
}

func checkSpace(path string, size int64) error {
	if size < 0 {
		return errors.New("Invalid size for the game copy.")
	}
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return fmt.Errorf("Cannot check free space on the game drive: %w", err)
	}
	unit := st.Frsize
	if unit <= 0 {
		unit = st.Bsize
	}
	if unit <= 0 || st.Bavail > st.Blocks {
		return errors.New("The game drive reported invalid free space.")
	}
	// Use unprivileged blocks and leave room for directory entries and metadata.
	required := uint64(size) + (64 << 20)
	if st.Bavail < 1+(required-1)/uint64(unit) {
		return fmt.Errorf("The copy needs %.2f GiB on the game drive including a 64 MiB margin. Only %.2f GiB is available.", float64(required)/(1<<30), float64(st.Bavail)*float64(unit)/(1<<30))
	}
	return nil
}

// Keep the file in place. Unlinking a held lock would let another process
// create and lock a different inode. A crash automatically releases flock.
func acquireLinuxLock() (func(), error) {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			return nil, err
		}
		dir = filepath.Join(cache, "mpga-p2rt")
		if err = os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
	}
	if !filepath.IsAbs(dir) {
		return nil, errors.New("A private absolute path is required for the P2RT lock.")
	}
	parent, err := unix.Open(dir, unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_RDONLY, 0)
	if err != nil {
		return nil, fmt.Errorf("Cannot open the P2RT lock directory: %w", err)
	}
	defer unix.Close(parent)
	var st unix.Stat_t
	if err = unix.Fstat(parent, &st); err != nil {
		return nil, err
	}
	if st.Uid != uint32(os.Geteuid()) || st.Mode&0077 != 0 {
		return nil, errors.New("P2RT requires a private lock directory owned by your account.")
	}
	fd, err := unix.Openat(parent, "mpga-p2rt.lock", unix.O_RDWR|unix.O_CREAT|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK, 0600)
	if err != nil {
		return nil, fmt.Errorf("Cannot open the P2RT lock: %w", err)
	}
	release := sync.OnceFunc(func() { unix.Close(fd) })
	if err = unix.Fstat(fd, &st); err != nil || st.Mode&unix.S_IFMT != unix.S_IFREG || st.Nlink != 1 || st.Uid != uint32(os.Geteuid()) {
		release()
		return nil, errors.New("The P2RT lock must be a regular file owned by your account.")
	}
	if err = unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		release()
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil, errors.New("P2RT is already open. Close the other window and try again.")
		}
		return nil, fmt.Errorf("Cannot acquire the P2RT lock: %w", err)
	}
	return release, nil
}
