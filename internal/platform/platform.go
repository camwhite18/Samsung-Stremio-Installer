package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// GetSdbSearchPattern returns the glob pattern for finding sdb binaries on this platform.
func GetSdbSearchPattern() string {
	switch runtime.GOOS {
	case "windows":
		return "TizenSdb*.exe"
	case "darwin":
		return "TizenSdb*_macos"
	default:
		return "TizenSdb*_linux"
	}
}

// GetSdbAssetIdentifier returns the string to match in GitHub release asset names.
func GetSdbAssetIdentifier() string {
	switch runtime.GOOS {
	case "windows":
		return "exe"
	case "darwin":
		return "macos"
	default:
		return "linux"
	}
}

// GetSdbSuffix returns the filename suffix for the sdb binary.
func GetSdbSuffix() string {
	switch runtime.GOOS {
	case "windows":
		return ".exe"
	case "darwin":
		return "_macos"
	default:
		return "_linux"
	}
}

// GetArpArgs returns platform-specific arguments for the arp command.
func GetArpArgs(ip string) (string, []string) {
	switch runtime.GOOS {
	case "darwin":
		return "arp", []string{"-n", ip}
	case "windows":
		return "arp", []string{"-a", ip}
	default:
		return "ip", []string{"neigh", "show", ip}
	}
}

// DataDir returns the application data directory.
func DataDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("could not determine home directory: %w", err)
	}
	dir := filepath.Join(home, ".stremio2samsung")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("could not create data directory: %w", err)
	}
	return dir, nil
}

// SubDir returns a subdirectory within the data directory, creating it if needed.
func SubDir(name string) (string, error) {
	base, err := DataDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("could not create directory %s: %w", name, err)
	}
	return dir, nil
}

// IsWindows returns true if running on Windows.
func IsWindows() bool {
	return runtime.GOOS == "windows"
}
