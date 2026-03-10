package sdb

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/camwhite18/stremio2samsung/internal/config"
	"github.com/camwhite18/stremio2samsung/internal/github"
	"github.com/camwhite18/stremio2samsung/internal/platform"
)

var (
	versionRegex  = regexp.MustCompile(`v[\d]+\.[\d]+\.[\d]+`)
	platformVerRe = regexp.MustCompile(`platform_version:([\d.]+)`)
	sdkToolPathRe = regexp.MustCompile(`sdk_toolpath:(.+)`)
)

// Client wraps the TizenSdb binary for TV communication.
type Client struct {
	sdbPath  string
	ghClient *github.Client
}

// CommandResult holds the output of an sdb command.
type CommandResult struct {
	ExitCode int
	Output   string
}

// DeviceCapabilities holds device info from capability command.
type DeviceCapabilities struct {
	TizenVersion string
	SDKToolPath  string
}

// NewClient creates a new SDB client.
func NewClient() *Client {
	return &Client{
		ghClient: github.NewClient(),
	}
}

// EnsureAvailable downloads or updates the TizenSdb binary if needed.
func (c *Client) EnsureAvailable() error {
	sdbDir, err := platform.SubDir("sdb")
	if err != nil {
		return err
	}

	// Check for existing binary
	pattern := filepath.Join(sdbDir, platform.GetSdbSearchPattern())
	matches, _ := filepath.Glob(pattern)

	// Fetch latest release
	releases, err := c.ghClient.FetchSdbReleases()
	if err != nil {
		// If we have an existing binary, use it even if we can't check for updates
		if len(matches) > 0 {
			c.sdbPath = matches[0]
			return nil
		}
		return fmt.Errorf("fetching sdb releases: %w", err)
	}
	if len(releases) == 0 {
		return fmt.Errorf("no sdb releases found")
	}

	latest := releases[0]
	latestVersion := latest.TagName

	// Check if current version is up to date
	if len(matches) > 0 {
		currentVersion := versionRegex.FindString(filepath.Base(matches[0]))
		if currentVersion == latestVersion {
			c.sdbPath = matches[0]
			return nil
		}
		// Remove old version
		for _, m := range matches {
			os.Remove(m)
		}
	}

	// Find platform-specific asset
	platformID := platform.GetSdbAssetIdentifier()
	var targetAsset *github.Asset
	for _, a := range latest.Assets {
		if strings.Contains(strings.ToLower(a.Name), platformID) {
			targetAsset = &a
			break
		}
	}
	if targetAsset == nil {
		return fmt.Errorf("no sdb binary found for platform %s", platformID)
	}

	// Download
	fmt.Printf("Downloading TizenSdb %s...\n", latestVersion)
	dlPath, err := c.ghClient.DownloadAsset(*targetAsset, sdbDir, nil)
	if err != nil {
		return fmt.Errorf("downloading sdb: %w", err)
	}

	// Rename to versioned name
	newName := fmt.Sprintf("TizenSdb_%s%s", latestVersion, platform.GetSdbSuffix())
	newPath := filepath.Join(sdbDir, newName)
	if err := os.Rename(dlPath, newPath); err != nil {
		return fmt.Errorf("renaming sdb binary: %w", err)
	}

	// Make executable on Unix
	if !platform.IsWindows() {
		if err := os.Chmod(newPath, 0o755); err != nil {
			return fmt.Errorf("chmod sdb: %w", err)
		}
	}

	c.sdbPath = newPath
	fmt.Printf("TizenSdb %s ready.\n", latestVersion)
	return nil
}

// Run executes an sdb command and returns the result.
func (c *Client) Run(args ...string) (*CommandResult, error) {
	if c.sdbPath == "" {
		return nil, fmt.Errorf("sdb not initialized; call EnsureAvailable first")
	}

	cmd := exec.Command(c.sdbPath, args...)
	out, err := cmd.CombinedOutput()
	exitCode := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			return &CommandResult{ExitCode: -1, Output: err.Error()}, nil
		}
	}

	return &CommandResult{
		ExitCode: exitCode,
		Output:   string(out),
	}, nil
}

// Connect connects to a TV.
func (c *Client) Connect(ip string) error {
	result, err := c.Run("connect", ip)
	if err != nil {
		return err
	}
	if result.ExitCode != 0 {
		return fmt.Errorf("connect failed: %s", result.Output)
	}
	return nil
}

// Disconnect disconnects from a TV.
func (c *Client) Disconnect(ip string) {
	c.Run("disconnect", ip)
}

// GetDeviceName returns the TV's name.
func (c *Client) GetDeviceName(ip string) (string, error) {
	result, err := c.Run("devices", ip)
	if err != nil {
		return "", err
	}
	lines := strings.Split(strings.TrimSpace(result.Output), "\n")
	if len(lines) > 0 {
		return strings.TrimSpace(lines[0]), nil
	}
	return "", nil
}

// GetDUID returns the device unique ID.
func (c *Client) GetDUID(ip string) (string, error) {
	result, err := c.Run("duid", ip)
	if err != nil {
		return "", err
	}
	lines := strings.Split(strings.TrimSpace(result.Output), "\n")
	if len(lines) > 0 {
		return strings.TrimSpace(lines[0]), nil
	}
	return "", fmt.Errorf("no DUID returned")
}

// GetCapabilities returns the device's Tizen version and SDK tool path.
func (c *Client) GetCapabilities(ip string) (*DeviceCapabilities, error) {
	result, err := c.Run("capability", ip)
	if err != nil {
		return nil, err
	}

	caps := &DeviceCapabilities{
		TizenVersion: config.DefaultTizenVersion,
		SDKToolPath:  config.DefaultSDKToolPath,
	}

	if m := platformVerRe.FindStringSubmatch(result.Output); len(m) > 1 {
		caps.TizenVersion = m[1]
	}
	if m := sdkToolPathRe.FindStringSubmatch(result.Output); len(m) > 1 {
		caps.SDKToolPath = strings.TrimSpace(m[1])
	}

	return caps, nil
}

// Diagnose checks if app uninstall is possible on the device.
func (c *Client) Diagnose(ip string) (string, error) {
	result, err := c.Run("diagnose", ip)
	if err != nil {
		return "", err
	}
	return result.Output, nil
}

// ListApps returns the list of installed apps on the device.
func (c *Client) ListApps(ip string) (string, error) {
	result, err := c.Run("apps", ip)
	if err != nil {
		return "", err
	}
	return result.Output, nil
}

// Install installs a .wgt package on the TV.
func (c *Client) Install(ip, packagePath, sdkToolPath string) (*CommandResult, error) {
	return c.Run("install", ip, packagePath, sdkToolPath)
}

// Uninstall removes an app from the TV.
func (c *Client) Uninstall(ip, packageID string) error {
	result, err := c.Run("uninstall", ip, packageID)
	if err != nil {
		return err
	}
	if strings.Contains(result.Output, config.ErrFailed) && !strings.Contains(result.Output, config.ErrNotInstalled) {
		return fmt.Errorf("uninstall failed: %s", result.Output)
	}
	return nil
}

// Resign re-signs a package with the given certificates.
func (c *Client) Resign(packagePath, authorP12, distributorP12, password string) error {
	result, err := c.Run("resign", packagePath, authorP12, distributorP12, password)
	if err != nil {
		return fmt.Errorf("resign command failed: %w", err)
	}
	if strings.Contains(result.Output, config.ErrResignFailed) {
		return fmt.Errorf("resign failed: %s", result.Output)
	}
	return nil
}

// PermitInstall pushes the device profile for older Tizen versions.
func (c *Client) PermitInstall(ip, deviceXMLPath, sdkToolPath string) error {
	result, err := c.Run("permit-install", ip, deviceXMLPath, sdkToolPath)
	if err != nil {
		return err
	}
	if result.ExitCode != 0 {
		return fmt.Errorf("permit-install failed: %s", result.Output)
	}
	return nil
}

// Launch launches an app on the TV.
func (c *Client) Launch(ip, appID string) {
	// Fire and forget
	go c.Run("launch", ip, appID)
}

// KillSdbServers kills any running sdb server processes.
func KillSdbServers() {
	exec.Command("pkill", "-f", "sdb").Run()
}
