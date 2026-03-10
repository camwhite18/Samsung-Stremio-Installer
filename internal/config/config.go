package config

const (
	AppName    = "Stremio2Samsung"
	AppVersion = "v0.1.0"

	// GitHub repos
	StremioBuildsReleasesURL = "https://api.github.com/repos/camwhite18/stremio-tizen-builds/releases"
	TizenSdbReleasesURL      = "https://api.github.com/repos/PatrickSt1991/tizen-sdb/releases"

	// Ports
	TizenDevPort             = 26101
	SamsungTVAPIPort         = 8001
	SamsungLoginCallbackPort = 4794

	// Samsung OAuth
	SamsungSignInURL = "https://account.samsung.com/accounts/be1dce529476c1a6d407c4c7578c31bd/signInGate"
	OAuthClientID    = "v285zxnl3h"
	OAuthState       = "accountcheckdogeneratedstatetext"

	// Samsung Certificate API
	CertBaseURL          = "https://svdca.samsungqbe.com"
	AuthorEndpointV3     = "/apis/v3/authors"
	DistributorEndpointV1 = "/apis/v1/distributors"
	DistributorEndpointV3 = "/apis/v3/distributors"

	// Tizen version thresholds
	TizenCertRequiredVersion = "7.0"
	TizenPushInstallVersion  = "4.0"
	TizenOldDevPath          = "3.0"

	// Defaults
	DefaultSDKToolPath     = "/opt/usr/apps/tmp"
	DefaultTizenVersion    = "7.0"
	DefaultCertName        = "Stremio2Samsung"
	NetworkScanTimeoutMs   = 1000
	HTTPRequestTimeoutSecs = 15
	CertKeySize            = 2048

	// SDB error strings
	ErrDownloadFailed116   = "download failed[116]"
	ErrInstallFailed118012 = "install failed[118012]"
	ErrInstallFailed118M12 = "install failed[118, -12]"
	ErrInstallFailed118    = "install failed[118]"
	ErrInstalling100       = "installing[100]"
	ErrInstallCompleted    = "install completed"
	ErrResignFailed        = "Re-sign failed"
	ErrFailed              = "failed"
	ErrNotInstalled        = "uninstall failed[132]"

	// Certificate constants
	AuthorCSRCN      = "Stremio2Sams"
	DistributorCSRCN = "TizenSDK"
	P12KeyAlias      = "usercertificate"
	CertPlatform     = "VD"

	// TripleDES key for password encryption
	TripleDESKey = "KYANINYLhijklmnopqrstuvwx"
)
