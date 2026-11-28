package security

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// EnsureSelfSignedCertificate creates a self-signed TLS certificate when the
// configured files are missing. This lets the API serve HTTPS and HTTP/2
// without depending on an external reverse proxy.
func EnsureSelfSignedCertificate(certFile, keyFile, host string) error {
	if fileExists(certFile) && fileExists(keyFile) {
		return nil
	}

	if err := os.MkdirAll(filepath.Dir(certFile), 0o755); err != nil {
		return fmt.Errorf("create cert directory: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(keyFile), 0o755); err != nil {
		return fmt.Errorf("create key directory: %w", err)
	}

	cert, key, err := generateSelfSignedCertificate(host)
	if err != nil {
		return err
	}

	if err := os.WriteFile(certFile, cert, 0o644); err != nil {
		return fmt.Errorf("write certificate: %w", err)
	}
	if err := os.WriteFile(keyFile, key, 0o600); err != nil {
		return fmt.Errorf("write private key: %w", err)
	}

	return nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Size() > 0
}

func generateSelfSignedCertificate(host string) ([]byte, []byte, error) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, nil, fmt.Errorf("generate private key: %w", err)
	}

	serialNumberLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serialNumber, err := rand.Int(rand.Reader, serialNumberLimit)
	if err != nil {
		return nil, nil, fmt.Errorf("generate serial number: %w", err)
	}

	now := time.Now()
	template := x509.Certificate{
		SerialNumber: serialNumber,
		Subject: pkix.Name{
			Organization: []string{"Astronomican"},
			CommonName:   host,
		},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(10 * 365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}

	sans := buildSubjectAltNames(host)
	template.DNSNames = sans.dnsNames
	template.IPAddresses = sans.ipAddresses

	derBytes, err := x509.CreateCertificate(rand.Reader, &template, &template, &privateKey.PublicKey, privateKey)
	if err != nil {
		return nil, nil, fmt.Errorf("create certificate: %w", err)
	}

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: derBytes})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(privateKey)})

	return certPEM, keyPEM, nil
}

type subjectAltNames struct {
	dnsNames    []string
	ipAddresses []net.IP
}

func buildSubjectAltNames(host string) subjectAltNames {
	values := []string{host, "localhost", "127.0.0.1", "::1"}
	seenDNS := map[string]struct{}{}
	seenIP := map[string]struct{}{}
	sans := subjectAltNames{
		dnsNames:    []string{},
		ipAddresses: []net.IP{},
	}

	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}

		if ip := net.ParseIP(value); ip != nil {
			key := ip.String()
			if _, ok := seenIP[key]; ok {
				continue
			}
			seenIP[key] = struct{}{}
			sans.ipAddresses = append(sans.ipAddresses, ip)
			continue
		}

		if _, ok := seenDNS[value]; ok {
			continue
		}
		seenDNS[value] = struct{}{}
		sans.dnsNames = append(sans.dnsNames, value)
	}

	return sans
}
