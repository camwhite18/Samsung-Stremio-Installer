package tvapi

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"time"

	"github.com/camwhite18/stremio2samsung/internal/config"
)

// DeviceInfo holds information retrieved from the Samsung TV REST API.
type DeviceInfo struct {
	IP            string
	DeviceName    string
	ModelName     string
	Type          string
	DeveloperMode string
	DeveloperIP   string
}

type apiResponse struct {
	Device struct {
		IP            string `json:"ip"`
		Name          string `json:"name"`
		ModelName     string `json:"modelName"`
		Type          string `json:"type"`
		DeveloperMode string `json:"developerMode"`
		DeveloperIP   string `json:"developerIP"`
	} `json:"device"`
}

// GetDeviceInfo queries the Samsung TV REST API at port 8001 for device details.
func GetDeviceInfo(ip string) (*DeviceInfo, error) {
	url := fmt.Sprintf("http://%s:%d/api/v2/", ip, config.SamsungTVAPIPort)

	client := &http.Client{
		Timeout: time.Duration(config.HTTPRequestTimeoutSecs) * time.Second,
	}

	resp, err := client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("querying TV API: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("TV API returned status %d", resp.StatusCode)
	}

	var apiResp apiResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("decoding TV API response: %w", err)
	}

	d := apiResp.Device
	deviceIP := d.IP
	if deviceIP == "" {
		deviceIP = ip
	}

	return &DeviceInfo{
		IP:            deviceIP,
		DeviceName:    html.UnescapeString(d.Name),
		ModelName:     d.ModelName,
		Type:          d.Type,
		DeveloperMode: d.DeveloperMode,
		DeveloperIP:   d.DeveloperIP,
	}, nil
}
