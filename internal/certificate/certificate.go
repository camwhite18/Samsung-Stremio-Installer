package certificate

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"github.com/camwhite18/stremio2samsung/internal/config"
	"github.com/camwhite18/stremio2samsung/internal/platform"

	"software.sslmate.com/src/go-pkcs12"
)

// CertificateSet represents a set of certificates for a device.
type CertificateSet struct {
	AuthorP12      string
	DistributorP12 string
	Password       string
	DeviceProfile  string
	DUID           string
	CertDir        string
}

// GenerateProfile performs the full certificate generation flow:
// 1. Generate RSA keypair
// 2. Create author and distributor CSRs
// 3. Submit to Samsung signing servers
// 4. Build .p12 files
func GenerateProfile(accessToken, userID, email, duid, certName string) (*CertificateSet, error) {
	certDir, err := platform.SubDir(filepath.Join("certificates", certName))
	if err != nil {
		return nil, fmt.Errorf("creating cert directory: %w", err)
	}

	// Generate RSA keypair
	privateKey, err := rsa.GenerateKey(rand.Reader, config.CertKeySize)
	if err != nil {
		return nil, fmt.Errorf("generating RSA keypair: %w", err)
	}

	// Generate random password
	password := generateRandomPassword(12)
	if err := os.WriteFile(filepath.Join(certDir, "password.txt"), []byte(password), 0o600); err != nil {
		return nil, fmt.Errorf("saving password: %w", err)
	}

	// Create and sign author certificate
	fmt.Println("  Requesting author certificate...")
	authorP12, err := createAuthorCert(privateKey, accessToken, userID, password, certDir)
	if err != nil {
		return nil, fmt.Errorf("creating author certificate: %w", err)
	}

	// Create and sign distributor certificate
	fmt.Println("  Requesting distributor certificate...")
	distP12, deviceProfile, err := createDistributorCert(privateKey, accessToken, userID, email, duid, password, certDir)
	if err != nil {
		return nil, fmt.Errorf("creating distributor certificate: %w", err)
	}

	return &CertificateSet{
		AuthorP12:      authorP12,
		DistributorP12: distP12,
		Password:       password,
		DeviceProfile:  deviceProfile,
		DUID:           duid,
		CertDir:        certDir,
	}, nil
}

// LoadExisting loads an existing certificate set from disk.
func LoadExisting(certName string) (*CertificateSet, error) {
	certDir, err := platform.SubDir(filepath.Join("certificates", certName))
	if err != nil {
		return nil, err
	}

	authorP12 := filepath.Join(certDir, "author.p12")
	distP12 := filepath.Join(certDir, "distributor.p12")
	passFile := filepath.Join(certDir, "password.txt")
	deviceProfile := filepath.Join(certDir, "device-profile.xml")

	for _, f := range []string{authorP12, distP12, passFile} {
		if _, err := os.Stat(f); os.IsNotExist(err) {
			return nil, fmt.Errorf("certificate file missing: %s", filepath.Base(f))
		}
	}

	passBytes, err := os.ReadFile(passFile)
	if err != nil {
		return nil, fmt.Errorf("reading password: %w", err)
	}

	// Extract DUID from distributor certificate
	duid, _ := extractDUIDFromP12(distP12, string(passBytes))

	cs := &CertificateSet{
		AuthorP12:      authorP12,
		DistributorP12: distP12,
		Password:       string(passBytes),
		DUID:           duid,
		CertDir:        certDir,
	}

	if _, err := os.Stat(deviceProfile); err == nil {
		cs.DeviceProfile = deviceProfile
	}

	return cs, nil
}

// ListCertificates returns available certificate sets.
func ListCertificates() ([]CertificateSet, error) {
	certsDir, err := platform.SubDir("certificates")
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(certsDir)
	if err != nil {
		return nil, err
	}

	var certs []CertificateSet
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		cs, err := LoadExisting(entry.Name())
		if err != nil {
			continue
		}
		certs = append(certs, *cs)
	}
	return certs, nil
}

func createAuthorCert(key *rsa.PrivateKey, accessToken, userID, password, certDir string) (string, error) {
	// Create CSR
	csrTemplate := &x509.CertificateRequest{
		Subject: pkix.Name{
			CommonName: config.AuthorCSRCN,
		},
		SignatureAlgorithm: x509.SHA256WithRSA,
	}

	csrDER, err := x509.CreateCertificateRequest(rand.Reader, csrTemplate, key)
	if err != nil {
		return "", fmt.Errorf("creating author CSR: %w", err)
	}

	csrPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csrDER})
	csrPath := filepath.Join(certDir, "author.csr")
	if err := os.WriteFile(csrPath, csrPEM, 0o600); err != nil {
		return "", err
	}

	// Submit to Samsung
	signedCert, err := submitAuthorCSR(accessToken, userID, csrPath)
	if err != nil {
		return "", err
	}

	// Save signed cert
	signedPath := filepath.Join(certDir, "signed_author.cer")
	if err := os.WriteFile(signedPath, signedCert, 0o600); err != nil {
		return "", err
	}

	// Build .p12
	p12Path := filepath.Join(certDir, "author.p12")
	if err := buildP12(key, signedCert, "vd_tizen_dev_author_ca.cer", password, p12Path); err != nil {
		return "", fmt.Errorf("building author .p12: %w", err)
	}

	return p12Path, nil
}

func createDistributorCert(key *rsa.PrivateKey, accessToken, userID, email, duid, password, certDir string) (string, string, error) {
	// Build SAN extension with DUID
	sanURIs := fmt.Sprintf("URN:tizen:packageid=,URN:tizen:deviceid=%s", duid)
	sanExtValue, err := buildSANExtension(sanURIs)
	if err != nil {
		return "", "", fmt.Errorf("building SAN extension: %w", err)
	}

	csrTemplate := &x509.CertificateRequest{
		Subject: pkix.Name{
			CommonName: config.DistributorCSRCN,
		},
		SignatureAlgorithm: x509.SHA256WithRSA,
		ExtraExtensions: []pkix.Extension{
			{
				Id:    asn1.ObjectIdentifier{2, 5, 29, 17}, // Subject Alternative Name
				Value: sanExtValue,
			},
		},
	}

	if email != "" {
		csrTemplate.EmailAddresses = []string{email}
	}

	csrDER, err := x509.CreateCertificateRequest(rand.Reader, csrTemplate, key)
	if err != nil {
		return "", "", fmt.Errorf("creating distributor CSR: %w", err)
	}

	csrPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csrDER})
	csrPath := filepath.Join(certDir, "distributor.csr")
	if err := os.WriteFile(csrPath, csrPEM, 0o600); err != nil {
		return "", "", err
	}

	// Submit to Samsung V1 (device-profile.xml) and V3 (signed cert) endpoints
	deviceProfileBytes, err := submitDistributorCSR(accessToken, userID, csrPath, config.CertBaseURL+config.DistributorEndpointV1)
	if err != nil {
		return "", "", fmt.Errorf("distributor V1 request: %w", err)
	}

	deviceProfilePath := filepath.Join(certDir, "device-profile.xml")
	if err := os.WriteFile(deviceProfilePath, deviceProfileBytes, 0o600); err != nil {
		return "", "", err
	}

	signedCert, err := submitDistributorCSR(accessToken, userID, csrPath, config.CertBaseURL+config.DistributorEndpointV3)
	if err != nil {
		return "", "", fmt.Errorf("distributor V3 request: %w", err)
	}

	signedPath := filepath.Join(certDir, "signed_distributor.cer")
	if err := os.WriteFile(signedPath, signedCert, 0o600); err != nil {
		return "", "", err
	}

	// Build .p12
	p12Path := filepath.Join(certDir, "distributor.p12")
	if err := buildP12(key, signedCert, "vd_tizen_dev_public2.crt", password, p12Path); err != nil {
		return "", "", fmt.Errorf("building distributor .p12: %w", err)
	}

	return p12Path, deviceProfilePath, nil
}

func submitAuthorCSR(accessToken, userID, csrPath string) ([]byte, error) {
	url := config.CertBaseURL + config.AuthorEndpointV3

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	writer.WriteField("access_token", accessToken)
	writer.WriteField("user_id", userID)
	writer.WriteField("platform", config.CertPlatform)

	csrFile, err := os.Open(csrPath)
	if err != nil {
		return nil, err
	}
	defer csrFile.Close()

	part, err := writer.CreateFormFile("csr", filepath.Base(csrPath))
	if err != nil {
		return nil, err
	}
	io.Copy(part, csrFile)
	writer.Close()

	req, err := http.NewRequest("POST", url, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("submitting author CSR: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("author signing failed (status %d): %s", resp.StatusCode, string(respBody))
	}

	return io.ReadAll(resp.Body)
}

func submitDistributorCSR(accessToken, userID, csrPath, url string) ([]byte, error) {
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	writer.WriteField("access_token", accessToken)
	writer.WriteField("user_id", userID)
	writer.WriteField("privilege_level", "Public")
	writer.WriteField("developer_type", "Individual")
	writer.WriteField("platform", config.CertPlatform)

	csrFile, err := os.Open(csrPath)
	if err != nil {
		return nil, err
	}
	defer csrFile.Close()

	part, err := writer.CreateFormFile("csr", filepath.Base(csrPath))
	if err != nil {
		return nil, err
	}
	io.Copy(part, csrFile)
	writer.Close()

	req, err := http.NewRequest("POST", url, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("submitting distributor CSR: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("distributor signing failed (status %d): %s", resp.StatusCode, string(respBody))
	}

	return io.ReadAll(resp.Body)
}

func buildP12(privateKey *rsa.PrivateKey, signedCertBytes []byte, caCertName, password, outputPath string) error {
	// Parse signed certificate
	leaf, err := x509.ParseCertificate(signedCertBytes)
	if err != nil {
		// Try PEM decode first
		block, _ := pem.Decode(signedCertBytes)
		if block != nil {
			leaf, err = x509.ParseCertificate(block.Bytes)
		}
		if err != nil {
			return fmt.Errorf("parsing signed certificate: %w", err)
		}
	}

	// Load CA certificate from embedded assets
	caCert, err := loadCACert(caCertName, leaf)
	if err != nil {
		return fmt.Errorf("loading CA cert: %w", err)
	}

	// Build certificate chain
	var caCerts []*x509.Certificate
	if caCert != nil {
		caCerts = []*x509.Certificate{caCert}
	}

	// Encode to PKCS#12
	p12Data, err := pkcs12.Modern.Encode(privateKey, leaf, caCerts, password)
	if err != nil {
		return fmt.Errorf("encoding PKCS#12: %w", err)
	}

	return os.WriteFile(outputPath, p12Data, 0o600)
}

func loadCACert(name string, leaf *x509.Certificate) (*x509.Certificate, error) {
	// Look in the bundled assets directory
	exePath, err := os.Executable()
	if err != nil {
		return nil, err
	}
	caDir := filepath.Join(filepath.Dir(exePath), "assets", "ca")

	// Also check relative to working directory
	if _, err := os.Stat(caDir); os.IsNotExist(err) {
		caDir = filepath.Join("assets", "ca")
	}

	// Also check in the data directory
	if _, err := os.Stat(caDir); os.IsNotExist(err) {
		dataDir, _ := platform.SubDir("ca")
		caDir = dataDir
	}

	caPath := filepath.Join(caDir, name)
	caBytes, err := os.ReadFile(caPath)
	if err != nil {
		// Try to find any matching CA in the directory
		return findMatchingCA(caDir, leaf)
	}

	return parseCertFile(caBytes)
}

func findMatchingCA(caDir string, leaf *x509.Certificate) (*x509.Certificate, error) {
	entries, err := os.ReadDir(caDir)
	if err != nil {
		return nil, fmt.Errorf("reading CA directory: %w", err)
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext != ".cer" && ext != ".crt" && ext != ".pem" {
			continue
		}

		caBytes, err := os.ReadFile(filepath.Join(caDir, entry.Name()))
		if err != nil {
			continue
		}

		ca, err := parseCertFile(caBytes)
		if err != nil {
			continue
		}

		// Check if this CA issued the leaf cert (and is not self-signed)
		if ca.Subject.String() == leaf.Issuer.String() && ca.Subject.String() != ca.Issuer.String() {
			return ca, nil
		}
	}

	return nil, nil
}

func parseCertFile(data []byte) (*x509.Certificate, error) {
	block, _ := pem.Decode(data)
	if block != nil {
		return x509.ParseCertificate(block.Bytes)
	}
	return x509.ParseCertificate(data)
}

func buildSANExtension(uris string) ([]byte, error) {
	// Build ASN.1 GeneralNames with uniformResourceIdentifier (tag 6)
	parts := strings.Split(uris, ",")
	var rawValues []asn1.RawValue
	for _, uri := range parts {
		rawValues = append(rawValues, asn1.RawValue{
			Tag:   6, // uniformResourceIdentifier
			Class: asn1.ClassContextSpecific,
			Bytes: []byte(strings.TrimSpace(uri)),
		})
	}
	return asn1.Marshal(rawValues)
}

func extractDUIDFromP12(p12Path, password string) (string, error) {
	p12Bytes, err := os.ReadFile(p12Path)
	if err != nil {
		return "", err
	}

	_, cert, _, err := pkcs12.DecodeChain(p12Bytes, password)
	if err != nil {
		return "", err
	}

	// Look for DUID in SAN extension
	for _, ext := range cert.Extensions {
		if ext.Id.Equal(asn1.ObjectIdentifier{2, 5, 29, 17}) {
			sanStr := string(ext.Value)
			if idx := strings.Index(sanStr, "URN:tizen:deviceid="); idx >= 0 {
				duid := sanStr[idx+len("URN:tizen:deviceid="):]
				if end := strings.IndexAny(duid, ",\x00"); end >= 0 {
					duid = duid[:end]
				}
				return duid, nil
			}
		}
	}

	return "", fmt.Errorf("DUID not found in certificate")
}

func generateRandomPassword(length int) string {
	const (
		upper  = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
		lower  = "abcdefghijklmnopqrstuvwxyz"
		digits = "0123456789"
		all    = upper + lower + digits
	)

	b := make([]byte, length)

	// Ensure at least one of each required type
	b[0] = upper[randByte()%byte(len(upper))]
	b[1] = lower[randByte()%byte(len(lower))]
	b[2] = digits[randByte()%byte(len(digits))]

	for i := 3; i < length; i++ {
		b[i] = all[randByte()%byte(len(all))]
	}

	// Shuffle
	for i := length - 1; i > 0; i-- {
		j := int(randByte()) % (i + 1)
		b[i], b[j] = b[j], b[i]
	}

	return string(b)
}

func randByte() byte {
	b := make([]byte, 1)
	rand.Read(b)
	return b[0]
}

// Needed for big.Int in certificate serial numbers
var _ = big.NewInt
