package main

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

func steamRoot() string {
	var candidates []string
	for _, location := range []struct {
		key   registry.Key
		view  uint32
		value string
	}{
		{registry.CURRENT_USER, 0, "SteamPath"},
		{registry.LOCAL_MACHINE, registry.WOW64_32KEY, "InstallPath"},
		{registry.LOCAL_MACHINE, registry.WOW64_64KEY, "InstallPath"},
	} {
		key, err := registry.OpenKey(location.key, `Software\Valve\Steam`, registry.QUERY_VALUE|location.view)
		if err != nil {
			continue
		}
		value, kind, err := key.GetStringValue(location.value)
		key.Close()
		if err == nil && kind == registry.EXPAND_SZ {
			value, err = registry.ExpandString(value)
		}
		if err == nil {
			candidates = append(candidates, value)
		}
	}
	for _, variable := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
		if root := os.Getenv(variable); root != "" {
			candidates = append(candidates, filepath.Join(root, "Steam"))
		}
	}
	for _, path := range candidates {
		if !filepath.IsAbs(path) {
			continue
		}
		if st, err := os.Stat(filepath.Join(path, "steam.exe")); err == nil && st.Mode().IsRegular() {
			return filepath.Clean(path)
		}
	}
	return ""
}
