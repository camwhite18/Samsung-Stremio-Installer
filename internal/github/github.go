package github

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/camwhite18/stremio2samsung/internal/config"
)

// Release represents a GitHub release.
type Release struct {
	TagName    string  `json:"tag_name"`
	Name       string  `json:"name"`
	CreatedAt  string  `json:"created_at"`
	Assets     []Asset `json:"assets"`
	Prerelease bool    `json:"prerelease"`
}

// Asset represents a GitHub release asset.
type Asset struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

// Client handles GitHub API interactions.
type Client struct {
	httpClient *http.Client
}

// NewClient creates a new GitHub API client.
func NewClient() *Client {
	return &Client{
		httpClient: &http.Client{
			Timeout: time.Duration(config.HTTPRequestTimeoutSecs) * time.Second,
		},
	}
}

// FetchStremioReleases fetches all releases from the stremio-tizen-builds repo.
func (c *Client) FetchStremioReleases() ([]Release, error) {
	return c.fetchReleases(config.StremioBuildsReleasesURL)
}

// FetchSdbReleases fetches all releases from the tizen-sdb repo.
func (c *Client) FetchSdbReleases() ([]Release, error) {
	return c.fetchReleases(config.TizenSdbReleasesURL)
}

func (c *Client) fetchReleases(url string) ([]Release, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github.v3+json")
	req.Header.Set("User-Agent", config.AppName+"/"+config.AppVersion)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetching releases: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("GitHub API returned %d: %s", resp.StatusCode, string(body))
	}

	var releases []Release
	if err := json.NewDecoder(resp.Body).Decode(&releases); err != nil {
		return nil, fmt.Errorf("decoding releases: %w", err)
	}
	return releases, nil
}

// DownloadAsset downloads a release asset to the specified directory.
// Returns the path to the downloaded file.
func (c *Client) DownloadAsset(asset Asset, destDir string, progressFn func(downloaded, total int64)) (string, error) {
	destPath := filepath.Join(destDir, asset.Name)

	// Skip if already downloaded
	if info, err := os.Stat(destPath); err == nil && info.Size() == asset.Size {
		return destPath, nil
	}

	resp, err := http.Get(asset.BrowserDownloadURL)
	if err != nil {
		return "", fmt.Errorf("downloading %s: %w", asset.Name, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download returned status %d", resp.StatusCode)
	}

	f, err := os.Create(destPath)
	if err != nil {
		return "", fmt.Errorf("creating file: %w", err)
	}
	defer f.Close()

	if progressFn == nil {
		if _, err := io.Copy(f, resp.Body); err != nil {
			os.Remove(destPath)
			return "", fmt.Errorf("writing file: %w", err)
		}
	} else {
		buf := make([]byte, 32*1024)
		var downloaded int64
		for {
			n, readErr := resp.Body.Read(buf)
			if n > 0 {
				if _, writeErr := f.Write(buf[:n]); writeErr != nil {
					os.Remove(destPath)
					return "", fmt.Errorf("writing file: %w", writeErr)
				}
				downloaded += int64(n)
				progressFn(downloaded, asset.Size)
			}
			if readErr != nil {
				if readErr == io.EOF {
					break
				}
				os.Remove(destPath)
				return "", fmt.Errorf("reading response: %w", readErr)
			}
		}
	}

	return destPath, nil
}
