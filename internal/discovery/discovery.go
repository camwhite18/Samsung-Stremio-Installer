package discovery

import (
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/camwhite18/stremio2samsung/internal/config"
	"github.com/camwhite18/stremio2samsung/internal/platform"
	"github.com/camwhite18/stremio2samsung/internal/tvapi"
)

// Device represents a discovered Samsung TV.
type Device struct {
	IP            string
	DeviceName    string
	ModelName     string
	Manufacturer  string
	DeveloperMode string
	DeveloperIP   string
}

// DisplayString returns a human-readable string for the device.
func (d Device) DisplayString() string {
	parts := []string{d.IP}
	if d.ModelName != "" {
		parts = append(parts, d.ModelName)
	}
	if d.DeviceName != "" {
		parts = append(parts, d.DeviceName)
	}
	return strings.Join(parts, " | ")
}

var macRegex = regexp.MustCompile(`([0-9a-fA-F]{2}[:-]){5}[0-9a-fA-F]{2}`)

// ScanForDevices scans the local network for Samsung TVs with developer mode enabled.
func ScanForDevices(progressFn func(current, total int)) ([]Device, error) {
	subnets, err := getLocalSubnets()
	if err != nil {
		return nil, fmt.Errorf("getting local subnets: %w", err)
	}

	if len(subnets) == 0 {
		return nil, fmt.Errorf("no active network interfaces found")
	}

	// Deduplicate subnets
	seen := make(map[string]bool)
	var uniqueSubnets []string
	for _, s := range subnets {
		if !seen[s] {
			seen[s] = true
			uniqueSubnets = append(uniqueSubnets, s)
		}
	}

	totalIPs := len(uniqueSubnets) * 254
	scanned := 0

	var mu sync.Mutex
	var devices []Device
	var wg sync.WaitGroup

	for _, subnet := range uniqueSubnets {
		for i := 1; i <= 254; i++ {
			ip := fmt.Sprintf("%s.%d", subnet, i)
			wg.Add(1)
			go func(ip string) {
				defer wg.Done()
				if checkPort(ip, config.TizenDevPort) {
					dev := probeDevice(ip)
					if dev != nil {
						mu.Lock()
						devices = append(devices, *dev)
						mu.Unlock()
					}
				}
				mu.Lock()
				scanned++
				if progressFn != nil {
					progressFn(scanned, totalIPs)
				}
				mu.Unlock()
			}(ip)
		}
	}

	wg.Wait()
	return devices, nil
}

// ValidateAddress checks if the given IP has the Tizen dev port open.
func ValidateAddress(ip string) bool {
	return checkPort(ip, config.TizenDevPort)
}

func checkPort(ip string, port int) bool {
	addr := net.JoinHostPort(ip, strconv.Itoa(port))
	conn, err := net.DialTimeout("tcp", addr, time.Duration(config.NetworkScanTimeoutMs)*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

func probeDevice(ip string) *Device {
	dev := &Device{IP: ip}

	// Try to get full info from Samsung TV API
	if checkPort(ip, config.SamsungTVAPIPort) {
		info, err := tvapi.GetDeviceInfo(ip)
		if err == nil && info.DeviceName != "" {
			dev.DeviceName = info.DeviceName
			dev.ModelName = info.ModelName
			dev.Manufacturer = info.Type
			dev.DeveloperMode = info.DeveloperMode
			dev.DeveloperIP = info.DeveloperIP
			return dev
		}
	}

	// Fallback: check MAC address for Samsung manufacturer
	if isSamsung(ip) {
		dev.DeveloperMode = "1"
		return dev
	}

	// Port 26101 is open but can't confirm Samsung - still return it
	dev.DeveloperMode = "1"
	return dev
}

func isSamsung(ip string) bool {
	mac := getMacAddress(ip)
	if mac == "" {
		return false
	}
	manufacturer := getManufacturer(mac)
	return strings.Contains(strings.ToLower(manufacturer), "samsung")
}

func getMacAddress(ip string) string {
	cmd, args := platform.GetArpArgs(ip)
	out, err := exec.Command(cmd, args...).Output()
	if err != nil {
		return ""
	}
	match := macRegex.FindString(string(out))
	return match
}

func getManufacturer(mac string) string {
	// Extract OUI (first 6 hex chars without separators)
	clean := strings.ReplaceAll(strings.ReplaceAll(mac, ":", ""), "-", "")
	if len(clean) < 6 {
		return ""
	}
	oui := clean[:6]

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(fmt.Sprintf("https://api.macvendors.com/%s", oui))
	if err != nil {
		return ""
	}
	defer resp.Body.Close()

	buf := make([]byte, 256)
	n, _ := resp.Body.Read(buf)
	return string(buf[:n])
}

func getLocalSubnets() ([]string, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}

	var subnets []string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}

		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}

		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil {
				continue
			}
			// Extract /24 subnet prefix
			subnet := fmt.Sprintf("%d.%d.%d", ip4[0], ip4[1], ip4[2])
			subnets = append(subnets, subnet)
		}
	}

	return subnets, nil
}
