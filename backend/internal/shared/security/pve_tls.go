package security

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"
)

// ErrPVECertificateMismatch is returned when a Proxmox server presents a
// certificate that neither matches the pinned fingerprint nor chains to a
// trusted CA.
var ErrPVECertificateMismatch = errors.New("proxmox certificate does not match pinned fingerprint and is not CA-trusted")

// NormalizeFingerprint turns a SHA-256 certificate fingerprint as shown by
// Proxmox ("AB:CD:...") into lowercase hex. ok is false when the input is not
// a SHA-256 fingerprint.
func NormalizeFingerprint(fp string) (string, bool) {
	cleaned := strings.ToLower(strings.NewReplacer(":", "", " ", "", "-", "").Replace(strings.TrimSpace(fp)))
	if len(cleaned) != sha256.Size*2 {
		return "", false
	}
	if _, err := hex.DecodeString(cleaned); err != nil {
		return "", false
	}
	return cleaned, true
}

// PVETLSConfig builds the TLS client config for a Proxmox API endpoint. TLS
// is always authenticated:
//
//   - With a valid SHA-256 fingerprint, the server is accepted when its leaf
//     certificate matches the pin (the normal case for PVE's self-signed
//     certificates) or when its chain is trusted by the system roots.
//   - Otherwise standard CA verification applies.
func PVETLSConfig(serverName, fingerprint string) *tls.Config {
	cfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
		ServerName: serverName,
	}
	if pin, ok := NormalizeFingerprint(fingerprint); ok {
		// Go's built-in verification would reject self-signed certificates, so
		// it is replaced by VerifyConnection, which runs on every handshake
		// (including resumed sessions).
		cfg.InsecureSkipVerify = true
		cfg.VerifyConnection = func(cs tls.ConnectionState) error {
			return verifyPinnedOrTrusted(cs, serverName, pin)
		}
	}
	return cfg
}

func verifyPinnedOrTrusted(cs tls.ConnectionState, serverName, pin string) error {
	if len(cs.PeerCertificates) == 0 {
		return ErrPVECertificateMismatch
	}
	leaf := cs.PeerCertificates[0]
	sum := sha256.Sum256(leaf.Raw)
	if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(pin)) == 1 {
		return nil
	}

	intermediates := x509.NewCertPool()
	for _, c := range cs.PeerCertificates[1:] {
		intermediates.AddCert(c)
	}
	if _, err := leaf.Verify(x509.VerifyOptions{DNSName: serverName, Intermediates: intermediates}); err == nil {
		return nil
	}
	return fmt.Errorf("%w (got sha256 %s)", ErrPVECertificateMismatch, formatFingerprint(sum[:]))
}

// PeerCertificate describes the certificate a server presents.
type PeerCertificate struct {
	Fingerprint string    `json:"fingerprint"`
	Subject     string    `json:"subject"`
	Issuer      string    `json:"issuer"`
	DNSNames    []string  `json:"dns_names,omitempty"`
	IPAddresses []string  `json:"ip_addresses,omitempty"`
	NotBefore   time.Time `json:"not_before"`
	NotAfter    time.Time `json:"not_after"`
	SelfSigned  bool      `json:"self_signed"`
	CATrusted   bool      `json:"ca_trusted"`
}

// FetchPeerCertificate performs a TLS handshake with host:port and returns the
// leaf certificate. No HTTP request is made and no credentials are sent. The
// result must be confirmed by a human (compare with `pvenode cert info`)
// before it is stored as a pin.
func FetchPeerCertificate(ctx context.Context, hostport, serverName string) (*PeerCertificate, error) {
	dialer := &tls.Dialer{
		NetDialer: &net.Dialer{Timeout: 5 * time.Second},
		Config: &tls.Config{
			MinVersion:         tls.VersionTLS12,
			ServerName:         serverName,
			InsecureSkipVerify: true, // inspection only; nothing is trusted here
		},
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	conn, err := dialer.DialContext(ctx, "tcp", hostport)
	if err != nil {
		return nil, fmt.Errorf("tls handshake with %s: %w", hostport, err)
	}
	defer conn.Close()

	state := conn.(*tls.Conn).ConnectionState()
	if len(state.PeerCertificates) == 0 {
		return nil, errors.New("server presented no certificate")
	}
	leaf := state.PeerCertificates[0]
	sum := sha256.Sum256(leaf.Raw)

	intermediates := x509.NewCertPool()
	for _, c := range state.PeerCertificates[1:] {
		intermediates.AddCert(c)
	}
	_, verifyErr := leaf.Verify(x509.VerifyOptions{DNSName: serverName, Intermediates: intermediates})

	pc := &PeerCertificate{
		Fingerprint: formatFingerprint(sum[:]),
		Subject:     leaf.Subject.String(),
		Issuer:      leaf.Issuer.String(),
		DNSNames:    leaf.DNSNames,
		NotBefore:   leaf.NotBefore,
		NotAfter:    leaf.NotAfter,
		SelfSigned:  leaf.Subject.String() == leaf.Issuer.String(),
		CATrusted:   verifyErr == nil,
	}
	for _, ip := range leaf.IPAddresses {
		pc.IPAddresses = append(pc.IPAddresses, ip.String())
	}
	return pc, nil
}

// ExplainPVETLSError rewrites certificate verification failures into an
// actionable message; other errors are returned unchanged.
func ExplainPVETLSError(err error) error {
	if err == nil {
		return nil
	}
	var unknownAuthority x509.UnknownAuthorityError
	var hostname x509.HostnameError
	var invalid x509.CertificateInvalidError
	if errors.Is(err, ErrPVECertificateMismatch) || errors.As(err, &unknownAuthority) ||
		errors.As(err, &hostname) || errors.As(err, &invalid) ||
		strings.Contains(err.Error(), "certificate signed by unknown authority") {
		return fmt.Errorf("certificado TLS do Proxmox não confiável: informe o fingerprint SHA-256 da conexão "+
			"(em um nó: pvenode cert info) ou use um certificado emitido por uma CA confiável: %w", err)
	}
	return err
}

func formatFingerprint(sum []byte) string {
	parts := make([]string, len(sum))
	for i, b := range sum {
		parts[i] = fmt.Sprintf("%02X", b)
	}
	return strings.Join(parts, ":")
}
