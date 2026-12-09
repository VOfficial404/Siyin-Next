package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	// EnvAppRoot overrides the resolved Siyin-Next application data root.
	EnvAppRoot = "SIYIN_APP_ROOT"
	// PortableFlagFile enables portable mode when present next to the executable.
	PortableFlagFile = "portable.flag"
)

// DefaultAppDataDir returns the OS-standard per-user data directory for Siyin-Next:
//   - Windows: %LocalAppData%\Siyin-Next
//   - macOS:   ~/Library/Application Support/Siyin-Next
//   - Linux:   ~/.local/share/siyin-next (or $XDG_DATA_HOME/siyin-next)
func DefaultAppDataDir() string {
	return defaultAppDataDirFor(runtime.GOOS, os.Getenv, os.UserHomeDir)
}

func defaultAppDataDirFor(goos string, getenv func(string) string, userHomeDir func() (string, error)) string {
	switch goos {
	case "windows":
		if local := strings.TrimSpace(getenv("LocalAppData")); local != "" {
			return filepath.Clean(filepath.Join(local, "Siyin-Next"))
		}
		if home, err := userHomeDir(); err == nil && strings.TrimSpace(home) != "" {
			return filepath.Clean(filepath.Join(home, "AppData", "Local", "Siyin-Next"))
		}
		if dir, err := os.UserConfigDir(); err == nil && strings.TrimSpace(dir) != "" {
			return filepath.Clean(filepath.Join(dir, "Siyin-Next"))
		}
		return filepath.Clean(filepath.Join(".", "Siyin-Next"))
	case "darwin":
		if home, err := userHomeDir(); err == nil && strings.TrimSpace(home) != "" {
			return filepath.Clean(filepath.Join(home, "Library", "Application Support", "Siyin-Next"))
		}
		if dir, err := os.UserConfigDir(); err == nil && strings.TrimSpace(dir) != "" {
			return filepath.Clean(filepath.Join(dir, "Siyin-Next"))
		}
		return filepath.Clean(filepath.Join(".", "Siyin-Next"))
	default:
		if xdg := strings.TrimSpace(getenv("XDG_DATA_HOME")); xdg != "" {
			return filepath.Clean(filepath.Join(xdg, "siyin-next"))
		}
		if home, err := userHomeDir(); err == nil && strings.TrimSpace(home) != "" {
			return filepath.Clean(filepath.Join(home, ".local", "share", "siyin-next"))
		}
		return filepath.Clean(filepath.Join(".", "siyin-next"))
	}
}

// ResolveAppRoot determines the effective data/runtime root for desktop hosts:
//  1. SIYIN_APP_ROOT environment variable, if set.
//  2. Portable mode: if portable.flag exists next to the executable, uses <exeDir>/data.
//  3. Default OS AppData directory (DefaultAppDataDir).
func ResolveAppRoot() string {
	exePath, _ := os.Executable()
	return ResolveAppRootFor(runtime.GOOS, exePath, os.Getenv, os.UserHomeDir)
}

// ResolveAppRootFor is the deterministic, testable implementation of ResolveAppRoot.
func ResolveAppRootFor(goos, exePath string, getenv func(string) string, userHomeDir func() (string, error)) string {
	if getenv != nil {
		if env := strings.TrimSpace(getenv(EnvAppRoot)); env != "" {
			return filepath.Clean(env)
		}
	}
	if strings.TrimSpace(exePath) != "" {
		exeDir := filepath.Dir(exePath)
		if info, err := os.Stat(filepath.Join(exeDir, PortableFlagFile)); err == nil && !info.IsDir() {
			return filepath.Clean(filepath.Join(exeDir, "data"))
		}
	}
	return defaultAppDataDirFor(goos, getenv, userHomeDir)
}

// ResolveConfigPath returns the config file path inside appRoot, preserving
// compatibility with upstream Siyin's services/config.json layout when present.
func ResolveConfigPath(appRoot string) string {
	legacy := filepath.Join(appRoot, "services", "config.json")
	if info, err := os.Stat(legacy); err == nil && !info.IsDir() {
		return legacy
	}
	return filepath.Join(appRoot, "siyin.json")
}

// LocateSidecarDir searches standard locations for the Python text sidecar
// directory containing text_sidecar.py:
//  1. <appRoot>/sidecar
//  2. <appRoot>/frontend (upstream Siyin layout)
//  3. <exeDir>/sidecar (next to executable: Windows installer & portable bundles)
//  4. <exeDir>/../Resources/sidecar (macOS .app bundle)
//  5. <exeDir>/../share/siyin-next/sidecar (Linux .deb / prefix install)
//  6. <exeDir>/../sidecar (parent directory of executable, e.g. dist/ or bin/)
func LocateSidecarDir(appRoot string) string {
	exePath, _ := os.Executable()
	return LocateSidecarDirWith(appRoot, exePath)
}

// LocateSidecarDirWith is the deterministic, testable implementation of LocateSidecarDir.
func LocateSidecarDirWith(appRoot, exePath string) string {
	var candidates []string
	if strings.TrimSpace(appRoot) != "" {
		candidates = append(candidates,
			filepath.Join(appRoot, "sidecar"),
			filepath.Join(appRoot, "frontend"),
		)
	}
	if strings.TrimSpace(exePath) != "" {
		exeDir := filepath.Dir(exePath)
		parentDir := filepath.Dir(exeDir)
		candidates = append(candidates,
			filepath.Join(exeDir, "sidecar"),
			filepath.Join(parentDir, "Resources", "sidecar"),
			filepath.Join(parentDir, "share", "siyin-next", "sidecar"),
			filepath.Join(parentDir, "sidecar"),
		)
	}
	for _, dir := range candidates {
		script := filepath.Join(dir, "text_sidecar.py")
		if info, err := os.Stat(script); err == nil && !info.IsDir() {
			return filepath.Clean(dir)
		}
	}
	return ""
}
