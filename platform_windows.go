package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func linked(info fs.FileInfo) bool {
	attrs, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return info.Mode()&os.ModeSymlink != 0 || (ok && attrs.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0)
}

func checkIdle() error {
	handle, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(handle)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	err = windows.Process32First(handle, &entry)
	for err == nil {
		name := strings.ToLower(windows.UTF16ToString(entry.ExeFile[:]))
		if name == "steam.exe" || strings.HasPrefix(name, "playtime_multiplayer") && strings.HasSuffix(name, ".exe") {
			return errors.New("Close Project: Playtime and choose Steam > Exit in the Steam client. Wait a few seconds, then try again.")
		}
		err = windows.Process32Next(handle, &entry)
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return err
	}
	return nil
}

func sameDrive(a, b string) bool {
	return strings.EqualFold(filepath.VolumeName(a), filepath.VolumeName(b))
}

func checkSpace(path string, size int64) error {
	var free uint64
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	if err = windows.GetDiskFreeSpaceEx(name, &free, nil, nil); err != nil {
		return err
	}
	if free < uint64(size)+64*1024*1024 {
		return fmt.Errorf("Free at least %.1f GiB on the game drive for the copy. You have %.1f GiB available.", float64(size)/(1<<30)+0.1, float64(free)/(1<<30))
	}
	return nil
}
