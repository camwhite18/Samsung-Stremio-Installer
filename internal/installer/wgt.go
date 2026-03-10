package installer

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"math/rand"
	"os"
	"regexp"
	"strings"
)

var packageIDRegex = regexp.MustCompile(`id="([^"]+)"`)

// ReadWgtTizenVersion extracts the required Tizen API version from a .wgt's config.xml.
func ReadWgtTizenVersion(wgtPath string) (string, error) {
	configXML, err := readFileFromZip(wgtPath, "config.xml")
	if err != nil {
		return "", fmt.Errorf("reading config.xml from wgt: %w", err)
	}

	re := regexp.MustCompile(`required_version="([^"]+)"`)
	m := re.FindStringSubmatch(string(configXML))
	if len(m) < 2 {
		return "", fmt.Errorf("required_version not found in config.xml")
	}
	return m[1], nil
}

// ReadWgtAppID extracts the application ID from a .wgt's config.xml.
func ReadWgtAppID(wgtPath string) (string, error) {
	configXML, err := readFileFromZip(wgtPath, "config.xml")
	if err != nil {
		return "", fmt.Errorf("reading config.xml from wgt: %w", err)
	}

	re := regexp.MustCompile(`<tizen:application[^>]+id="([^"]+)"`)
	m := re.FindStringSubmatch(string(configXML))
	if len(m) < 2 {
		return "", fmt.Errorf("application id not found in config.xml")
	}
	return m[1], nil
}

// ReadWgtPackageID extracts the package/widget ID from a .wgt's config.xml.
func ReadWgtPackageID(wgtPath string) (string, error) {
	configXML, err := readFileFromZip(wgtPath, "config.xml")
	if err != nil {
		return "", fmt.Errorf("reading config.xml from wgt: %w", err)
	}

	re := regexp.MustCompile(`<widget[^>]+id="([^"]+)"`)
	m := re.FindStringSubmatch(string(configXML))
	if len(m) < 2 {
		return "", fmt.Errorf("widget id not found in config.xml")
	}
	return m[1], nil
}

// ModifyWgtPackageID changes the package ID in a .wgt file to resolve conflicts.
func ModifyWgtPackageID(wgtPath string) error {
	// Read the zip
	zipData, err := os.ReadFile(wgtPath)
	if err != nil {
		return err
	}

	reader, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	if err != nil {
		return err
	}

	// Create new zip
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)

	for _, f := range reader.File {
		rc, err := f.Open()
		if err != nil {
			return err
		}

		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return err
		}

		if f.Name == "config.xml" {
			// Replace package ID with random string of same length
			data = packageIDRegex.ReplaceAllFunc(data, func(match []byte) []byte {
				m := packageIDRegex.FindSubmatch(match)
				if len(m) < 2 {
					return match
				}
				oldID := string(m[1])
				newID := randomString(len(oldID))
				return []byte(strings.Replace(string(match), oldID, newID, 1))
			})
		}

		w, err := writer.Create(f.Name)
		if err != nil {
			return err
		}
		if _, err := w.Write(data); err != nil {
			return err
		}
	}

	if err := writer.Close(); err != nil {
		return err
	}

	return os.WriteFile(wgtPath, buf.Bytes(), 0o644)
}

func readFileFromZip(zipPath, fileName string) ([]byte, error) {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, err
	}
	defer r.Close()

	for _, f := range r.File {
		if f.Name == fileName {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(rc)
		}
	}
	return nil, fmt.Errorf("%s not found in archive", fileName)
}

func randomString(length int) string {
	const chars = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, length)
	for i := range b {
		b[i] = chars[rand.Intn(len(chars))]
	}
	return string(b)
}
