package installer

import (
	"fmt"
	"strings"

	"github.com/camwhite18/stremio2samsung/internal/certificate"
	"github.com/camwhite18/stremio2samsung/internal/config"
	"github.com/camwhite18/stremio2samsung/internal/sdb"
)

// Options controls the installation behavior.
type Options struct {
	TVIP                  string
	PackagePath           string
	DeletePreviousInstall bool
	TryOverwrite          bool
	ForceSamsungLogin     bool
	OpenAfterInstall      bool
	CertName              string
}

// Result describes the outcome of an installation.
type Result struct {
	Success bool
	Message string
}

// Install performs the full installation flow for a .wgt package onto a Samsung TV.
func Install(opts Options) (*Result, error) {
	sdbClient := sdb.NewClient()

	// Step 1: Ensure sdb is available
	fmt.Println("\n[1/7] Checking TizenSdb...")
	if err := sdbClient.EnsureAvailable(); err != nil {
		return nil, fmt.Errorf("sdb setup: %w", err)
	}

	// Always disconnect when done
	defer sdbClient.Disconnect(opts.TVIP)

	// Step 2: Prepare device - check existing install
	fmt.Println("[2/7] Preparing device...")
	appID, err := ReadWgtAppID(opts.PackagePath)
	if err != nil {
		fmt.Printf("  Warning: could not read app ID from wgt: %v\n", err)
	}

	appsOutput, _ := sdbClient.ListApps(opts.TVIP)
	alreadyInstalled := appID != "" && strings.Contains(appsOutput, appID)

	if alreadyInstalled {
		diagOutput, _ := sdbClient.Diagnose(opts.TVIP)
		canUninstall := !strings.Contains(diagOutput, "cannot")

		if opts.DeletePreviousInstall && canUninstall {
			fmt.Println("  Uninstalling previous version...")
			pkgID, _ := ReadWgtPackageID(opts.PackagePath)
			if pkgID != "" {
				if err := sdbClient.Uninstall(opts.TVIP, pkgID); err != nil {
					fmt.Printf("  Warning: uninstall failed: %v\n", err)
				}
			}
		} else if !canUninstall {
			return &Result{Success: false, Message: "App is already installed and cannot be uninstalled on this device"}, nil
		}
	}

	// Step 3: Get device info
	fmt.Println("[3/7] Getting device info...")
	tvName, _ := sdbClient.GetDeviceName(opts.TVIP)
	if tvName != "" {
		fmt.Printf("  TV: %s\n", tvName)
	}

	duid, err := sdbClient.GetDUID(opts.TVIP)
	if err != nil {
		return nil, fmt.Errorf("getting DUID: %w", err)
	}
	fmt.Printf("  DUID: %s\n", duid)

	caps, err := sdbClient.GetCapabilities(opts.TVIP)
	if err != nil {
		fmt.Printf("  Warning: could not get capabilities: %v\n", err)
		caps = &sdb.DeviceCapabilities{
			TizenVersion: config.DefaultTizenVersion,
			SDKToolPath:  config.DefaultSDKToolPath,
		}
	}
	fmt.Printf("  Tizen: %s\n", caps.TizenVersion)

	// Step 4: Version compatibility check
	fmt.Println("[4/7] Checking compatibility...")
	requiredVersion, err := ReadWgtTizenVersion(opts.PackagePath)
	if err != nil {
		fmt.Printf("  Warning: could not read required Tizen version: %v\n", err)
	} else {
		if compareVersions(caps.TizenVersion, requiredVersion) < 0 {
			return &Result{
				Success: false,
				Message: fmt.Sprintf("TV Tizen version %s is older than required %s", caps.TizenVersion, requiredVersion),
			}, nil
		}
		fmt.Printf("  Compatible (requires %s, TV has %s)\n", requiredVersion, caps.TizenVersion)
	}

	// Step 5: Certificate handling
	fmt.Println("[5/7] Handling certificates...")
	needsResign := compareVersions(caps.TizenVersion, config.TizenCertRequiredVersion) >= 0 ||
		compareVersions(caps.TizenVersion, config.TizenPushInstallVersion) <= 0 ||
		opts.ForceSamsungLogin

	var certSet *certificate.CertificateSet

	if needsResign {
		certSet, err = handleCertificate(opts, duid)
		if err != nil {
			return nil, fmt.Errorf("certificate handling: %w", err)
		}

		// For older Tizen, push device profile
		if compareVersions(caps.TizenVersion, config.TizenPushInstallVersion) <= 0 && certSet.DeviceProfile != "" {
			targetPath := caps.SDKToolPath
			if compareVersions(caps.TizenVersion, config.TizenOldDevPath) < 0 {
				targetPath = "/home/developer"
			}
			if err := sdbClient.PermitInstall(opts.TVIP, certSet.DeviceProfile, targetPath); err != nil {
				fmt.Printf("  Warning: permit-install failed: %v\n", err)
			}
		}
	} else {
		fmt.Println("  No certificate needed for this Tizen version.")
	}

	// Step 6: Resign package
	if certSet != nil {
		fmt.Println("[6/7] Resigning package...")
		if err := sdbClient.Resign(opts.PackagePath, certSet.AuthorP12, certSet.DistributorP12, certSet.Password); err != nil {
			return nil, fmt.Errorf("resign: %w", err)
		}
		fmt.Println("  Package resigned successfully.")
	} else {
		fmt.Println("[6/7] Skipping resign (not needed).")
	}

	// Step 7: Install
	fmt.Println("[7/7] Installing package...")
	result, err := sdbClient.Install(opts.TVIP, opts.PackagePath, caps.SDKToolPath)
	if err != nil {
		return nil, fmt.Errorf("install command: %w", err)
	}

	// Handle install result
	installResult := handleInstallResult(result, opts, sdbClient, caps, certSet, duid)

	// Launch if requested
	if installResult.Success && opts.OpenAfterInstall && appID != "" {
		fmt.Println("  Launching app...")
		sdbClient.Launch(opts.TVIP, appID)
	}

	return installResult, nil
}

func handleInstallResult(result *sdb.CommandResult, opts Options, sdbClient *sdb.Client, caps *sdb.DeviceCapabilities, certSet *certificate.CertificateSet, duid string) *Result {
	output := strings.ToLower(result.Output)

	if strings.Contains(output, config.ErrInstalling100) || strings.Contains(output, config.ErrInstallCompleted) {
		return &Result{Success: true, Message: "Installation completed successfully!"}
	}

	if !opts.TryOverwrite {
		return &Result{Success: false, Message: fmt.Sprintf("Installation failed: %s", result.Output)}
	}

	// Error 116: insufficient storage
	if strings.Contains(output, config.ErrDownloadFailed116) {
		fmt.Println("  Insufficient storage. Retrying with delete...")
		retryOpts := opts
		retryOpts.DeletePreviousInstall = true
		retryOpts.TryOverwrite = false
		retryResult, err := Install(retryOpts)
		if err != nil {
			return &Result{Success: false, Message: fmt.Sprintf("Retry failed: %v", err)}
		}
		return retryResult
	}

	// Error 118012: author certificate mismatch
	if strings.Contains(output, config.ErrInstallFailed118012) || strings.Contains(output, config.ErrInstallFailed118M12) {
		fmt.Println("  Certificate mismatch. Retrying with new Samsung login...")
		retryOpts := opts
		retryOpts.ForceSamsungLogin = true
		retryOpts.DeletePreviousInstall = true
		retryOpts.TryOverwrite = false
		retryResult, err := Install(retryOpts)
		if err != nil {
			return &Result{Success: false, Message: fmt.Sprintf("Retry failed: %v", err)}
		}
		return retryResult
	}

	// Error 118: package ID conflict
	if strings.Contains(output, config.ErrInstallFailed118) {
		fmt.Println("  Package ID conflict. Modifying package ID and retrying...")
		if err := ModifyWgtPackageID(opts.PackagePath); err != nil {
			return &Result{Success: false, Message: fmt.Sprintf("Failed to modify package ID: %v", err)}
		}
		retryOpts := opts
		retryOpts.TryOverwrite = false
		retryResult, err := Install(retryOpts)
		if err != nil {
			return &Result{Success: false, Message: fmt.Sprintf("Retry failed: %v", err)}
		}
		return retryResult
	}

	return &Result{Success: false, Message: fmt.Sprintf("Installation failed: %s", result.Output)}
}

func handleCertificate(opts Options, duid string) (*certificate.CertificateSet, error) {
	certName := opts.CertName
	if certName == "" {
		certName = config.DefaultCertName
	}

	// Try to load existing certificate
	if !opts.ForceSamsungLogin {
		existing, err := certificate.LoadExisting(certName)
		if err == nil && existing.DUID == duid {
			fmt.Printf("  Using existing certificate for DUID %s\n", duid)
			return existing, nil
		}
		if err == nil && existing.DUID != "" {
			fmt.Printf("  Existing cert DUID (%s) doesn't match TV DUID (%s)\n", existing.DUID, duid)
		}
	}

	// Need Samsung login
	fmt.Println("  Samsung login required for certificate generation...")
	auth, err := certificate.PerformSamsungLogin()
	if err != nil {
		return nil, fmt.Errorf("Samsung login: %w", err)
	}

	fmt.Println("  Generating certificates...")
	return certificate.GenerateProfile(auth.AccessToken, auth.UserID, auth.Email, duid, certName)
}

// compareVersions compares two version strings (e.g., "7.0" vs "4.0").
// Returns -1 if a < b, 0 if equal, 1 if a > b.
func compareVersions(a, b string) int {
	aParts := strings.Split(a, ".")
	bParts := strings.Split(b, ".")

	maxLen := len(aParts)
	if len(bParts) > maxLen {
		maxLen = len(bParts)
	}

	for i := 0; i < maxLen; i++ {
		var aVal, bVal int
		if i < len(aParts) {
			fmt.Sscanf(aParts[i], "%d", &aVal)
		}
		if i < len(bParts) {
			fmt.Sscanf(bParts[i], "%d", &bVal)
		}
		if aVal < bVal {
			return -1
		}
		if aVal > bVal {
			return 1
		}
	}
	return 0
}
